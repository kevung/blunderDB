package ingest

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/kevung/bgfparser"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/xgparser/xgparser"
)

// PositionGraph is a single stored position with its analysis fragments — the
// unit of a single-position import (XGP, and later BGF text). Unlike a
// MatchGraph it has no game/move context.
type PositionGraph struct {
	Position *domain.Position
	Analyses []*domain.PositionAnalysis
}

// MapXGPPosition parses an eXtreme Gammon .xgp single-position file into one or
// two PositionGraphs (the decision position, plus the following checker
// position when the file also carries it), reusing the XG match mappers.
func MapXGPPosition(path string) ([]PositionGraph, error) {
	if err := checkXGHeader(path); err != nil {
		return nil, err
	}
	segments, err := xgparser.NewImport(path).GetFileSegments()
	if err != nil {
		return nil, xgParseError(path, "parse xgp file", err)
	}
	match, err := xgparser.ParseXG(segments)
	if err != nil {
		return nil, xgParseError(path, "parse xgp file", err)
	}
	if len(match.Games) == 0 || len(match.Games[0].Moves) == 0 {
		return nil, fmt.Errorf("ingest: xgp file contains no position data")
	}

	game := &match.Games[0]
	move := &game.Moves[0]
	matchLen := match.Metadata.MatchLength
	// A single-position file is one game standing alone: it is the Crawford
	// game only if it starts at match point, and there is no earlier game
	// that could already have been one.
	crawford := isCrawfordGame(matchLen, 0, match.Games)

	var out []PositionGraph

	switch {
	case move.MoveType == "checker" && move.CheckerMove != nil:
		cm := move.CheckerMove
		pos, err := createPositionFromXG(cm.Position, game, matchLen, cm.ActivePlayer, crawford)
		if err != nil {
			return nil, fmt.Errorf("ingest: create xgp position: %w", err)
		}
		pos.PlayerOnRoll = convertXGPlayerToBlunderDB(cm.ActivePlayer)
		pos.DecisionType = domain.CheckerAction
		pos.Dice = [2]int{int(cm.Dice[0]), int(cm.Dice[1])}
		var an []*domain.PositionAnalysis
		if len(cm.Analysis) > 0 {
			if a := buildCheckerAnalysis(cm.Analysis, &cm.Position, &cm.PlayedMove); a != nil {
				an = append(an, a)
			}
		}
		out = append(out, PositionGraph{Position: pos, Analyses: an})

	case move.MoveType == "cube" && move.CubeMove != nil:
		cube := move.CubeMove
		pos, err := createPositionFromXG(cube.Position, game, matchLen, cube.ActivePlayer, crawford)
		if err != nil {
			return nil, fmt.Errorf("ingest: create xgp position: %w", err)
		}
		pos.PlayerOnRoll = convertXGPlayerToBlunderDB(cube.ActivePlayer)
		pos.DecisionType = domain.CubeAction
		pos.Dice = [2]int{0, 0}
		var an []*domain.PositionAnalysis
		if cube.Analysis != nil {
			if a := buildCubeAnalysisFromText(cube.Analysis, convertCubeAction(cube.CubeAction)); a != nil {
				// The file holds one game, whose first move this is.
				setXGCubelessDouble(a, pos, parseRawCubeInfo(segments)[fmt.Sprintf("%d_0", game.GameNumber)].doubled())
				an = append(an, a)
			}
		}
		out = append(out, PositionGraph{Position: pos, Analyses: an})

	default:
		return nil, fmt.Errorf("ingest: xgp file contains unsupported move type: %s", move.MoveType)
	}

	// A following checker move (e.g. after a cube decision) is stored as its
	// own position.
	if len(game.Moves) > 1 {
		sm := &game.Moves[1]
		if sm.MoveType == "checker" && sm.CheckerMove != nil && len(sm.CheckerMove.Analysis) > 0 {
			cm := sm.CheckerMove
			if checkerPos, err := createPositionFromXG(cm.Position, game, matchLen, cm.ActivePlayer, crawford); err == nil {
				checkerPos.PlayerOnRoll = convertXGPlayerToBlunderDB(cm.ActivePlayer)
				checkerPos.DecisionType = domain.CheckerAction
				checkerPos.Dice = [2]int{int(cm.Dice[0]), int(cm.Dice[1])}
				var an []*domain.PositionAnalysis
				if a := buildCheckerAnalysis(cm.Analysis, &cm.Position, &cm.PlayedMove); a != nil {
					an = append(an, a)
				}
				out = append(out, PositionGraph{Position: checkerPos, Analyses: an})
			}
		}
	}

	return out, nil
}

// ErrNoPosition is returned for a BGBlitz text file in which no checker was
// found: the parser accepts any text and yields an empty board.
var ErrNoPosition = fmt.Errorf("%w: no position found in text", storage.ErrInvalid)

// MapBGFTextPosition parses a BGBlitz text single-position export (.txt) into a
// PositionGraph. A BGBlitz text position carries either move evaluations (checker) or cube
// decisions, never both, so it yields a single analysis fragment.
func MapBGFTextPosition(path string) ([]PositionGraph, error) {
	bgfPos, err := guardParse(func() (*bgfparser.Position, error) { return bgfparser.ParseTXT(path) })
	if err != nil {
		return nil, fmt.Errorf("ingest: parse bgf text position: %w", err)
	}
	if !hasBGFTextChecker(bgfPos) {
		return nil, ErrNoPosition
	}
	return mapBGFTextPosition(bgfPos), nil
}

// MapBGFTextPositionText maps a BGBlitz text position from string content (e.g.
// a clipboard paste) into a PositionGraph, mirroring MapBGFTextPosition.
func MapBGFTextPositionText(content string) ([]PositionGraph, error) {
	bgfPos, err := guardParse(func() (*bgfparser.Position, error) {
		return bgfparser.ParseTXTFromReader(strings.NewReader(content))
	})
	if err != nil {
		return nil, fmt.Errorf("ingest: parse bgf text position: %w", err)
	}
	if !hasBGFTextChecker(bgfPos) {
		return nil, ErrNoPosition
	}
	return mapBGFTextPosition(bgfPos), nil
}

// hasBGFTextChecker reports whether the parser found at least one checker,
// on a point or on the bar: the only sign that the text was a position.
func hasBGFTextChecker(p *bgfparser.Position) bool {
	for i := 1; i <= 24; i++ {
		if p.Board[i] != 0 {
			return true
		}
	}
	return p.OnBar["X"] > 0 || p.OnBar["O"] > 0
}

func mapBGFTextPosition(bgfPos *bgfparser.Position) []PositionGraph {
	pos := convertBGFTextPosition(bgfPos)

	var an []*domain.PositionAnalysis
	if a := buildBGFTextCheckerAnalysis(bgfPos); a != nil {
		an = append(an, a)
	}
	if a := buildBGFTextCubeAnalysis(bgfPos); a != nil {
		an = append(an, a)
	}
	return []PositionGraph{{Position: pos, Analyses: an}}
}

// WritePosition persists a single mapped position (with its analysis fragments)
// through tx and returns the stored position id, and whether it is a new row.
// Positions dedup by Zobrist
// hash inside the store, so re-importing the same position returns its existing
// id rather than creating a duplicate.
//
// This is the single-position sink, so it is where provenance is recorded: the
// position arrived on its own, not inside a match (ADR-0001). The flag is
// sticky, so it is raised even when the position is already stored — a match
// may well have brought it in first.
func WritePosition(ctx context.Context, tx storage.Tx, scope string, g *PositionGraph) (id int64, created bool, err error) {
	if g == nil || g.Position == nil {
		return 0, false, fmt.Errorf("ingest: nil position graph")
	}
	g.Position.IndividuallyImported = true
	return savePositionCreated(ctx, tx, scope, g.Position, nil, g.Analyses, nil, domain.CommentOriginUnknown, nil)
}

// PositionImporter implements Importer for single-position files. It dispatches
// on the upload's extension: .xgp uses the XG parser, .txt the BGBlitz text
// parser.
type PositionImporter struct{ S storage.Storage }

func (im PositionImporter) Import(ctx context.Context, scope string, src Source, prog func(Progress)) (Summary, error) {
	if src.Path == "" {
		return Summary{}, fmt.Errorf("ingest: position import requires a file path")
	}

	var graphs []PositionGraph
	var err error
	switch strings.ToLower(filepath.Ext(src.Path)) {
	case ".xgp":
		graphs, err = MapXGPPosition(src.Path)
	case ".txt":
		graphs, err = MapBGFTextPosition(src.Path)
	default:
		return Summary{}, fmt.Errorf("ingest: unsupported position file format: %s", filepath.Ext(src.Path))
	}
	if err != nil {
		return Summary{}, err
	}

	tx, err := im.S.BeginTx(ctx)
	if err != nil {
		return Summary{}, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var sum Summary
	for i := range graphs {
		g := &graphs[i]
		if g.Position == nil {
			continue
		}
		_, created, err := WritePosition(ctx, tx, scope, g)
		if err != nil {
			return sum, err
		}
		if created {
			sum.SavedPositions++
		}
		if prog != nil {
			prog(Progress{Positions: sum.SavedPositions})
		}
	}

	if err := ctx.Err(); err != nil {
		return sum, err
	}
	if err := tx.Commit(); err != nil {
		return sum, err
	}
	committed = true
	return sum, nil
}
