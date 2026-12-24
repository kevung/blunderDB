package ingest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/gnubgparser"
)

// ErrIncompleteMatch is returned for a .mat whose last game has no result
// line: the file was cut, and importing the games
// before the cut would silently store a partial match.
var ErrIncompleteMatch = fmt.Errorf("%w: incomplete match file", storage.ErrInvalid)

// MapGnuBG parses a GnuBG file (.sgf with analysis, or .mat/.txt moves-only)
// into a backend-independent MatchGraph. Like MapXG it always produces the
// full graph; duplicates and enrichment are WriteMatch's.
func MapGnuBG(path string) (*MatchGraph, error) {
	ext := strings.ToLower(filepath.Ext(path))
	isSGF := ext == ".sgf"

	var match *gnubgparser.Match
	var err error
	switch ext {
	case ".sgf":
		match, err = gnubgparser.ParseSGFFile(path)
	case ".mat", ".txt":
		match, err = gnubgparser.ParseMATFile(path)
	default:
		return nil, fmt.Errorf("ingest: unsupported gnubg file format: %s", ext)
	}
	if err != nil {
		return nil, fmt.Errorf("ingest: parse gnubg file: %w", wrapInvalid(err))
	}
	if !isSGF {
		if err := checkMATComplete(match); err != nil {
			return nil, fmt.Errorf("ingest: %s: %w", filepath.Base(path), err)
		}
	}

	return mapGnuBGMatch(match, isSGF, path)
}

// MapGnuBGText maps GnuBG .mat match text (e.g. a clipboard paste) into a
// backend-independent MatchGraph. It mirrors MapGnuBG for the no-file path: the
// text is always MAT (player-relative coords, isSGF=false) and the source name
// is "clipboard".
func MapGnuBGText(content string) (*MatchGraph, error) {
	match, err := gnubgparser.ParseMAT(strings.NewReader(content))
	if err != nil {
		return nil, fmt.Errorf("ingest: parse gnubg text: %w", wrapInvalid(err))
	}
	if err := checkMATComplete(match); err != nil {
		return nil, fmt.Errorf("ingest: clipboard: %w", err)
	}
	return mapGnuBGMatch(match, false, "clipboard")
}

// checkMATComplete refuses a MAT match whose last game never reached its
// "Wins N points" line. The MAT parser stops quietly at end of input, so this
// is the only trace a truncated file leaves. A cut falling exactly between two
// games is indistinguishable from an unfinished match and is accepted.
func checkMATComplete(match *gnubgparser.Match) error {
	if len(match.Games) == 0 {
		return ErrIncompleteMatch
	}
	if last := match.Games[len(match.Games)-1]; last.Winner < 0 {
		return fmt.Errorf("%w: last game (%d) has no result — file truncated or exported mid-game", ErrIncompleteMatch, len(match.Games))
	}
	return nil
}

// mapGnuBGMatch builds the MatchGraph from an already-parsed gnubgparser.Match.
// isSGF selects the move-coordinate system; filePath is recorded as the match's
// source.
func mapGnuBGMatch(match *gnubgparser.Match, isSGF bool, filePath string) (*MatchGraph, error) {
	graph := &MatchGraph{
		CommentOrigin: domain.CommentOriginGnuBG,
		Match: domain.Match{
			Player1Name:   match.Metadata.Player1,
			Player2Name:   match.Metadata.Player2,
			Event:         match.Metadata.Event,
			Location:      match.Metadata.Place,
			Round:         match.Metadata.Round,
			MatchLength:   int32(match.Metadata.MatchLength),
			MatchDate:     parseMatchDate(match.Metadata.Date),
			FilePath:      filePath,
			GameCount:     len(match.Games),
			MatchHash:     computeGnuBGMatchHash(match),
			CanonicalHash: computeCanonicalMatchHashFromGnuBG(match),
		},
	}

	for gameIdx := range match.Games {
		game := match.Games[gameIdx]
		game.GameNumber = gameIdx + 1
		moves, err := mapGnuBGGameMoves(&game, match.Metadata.MatchLength, isSGF)
		if err != nil {
			return nil, fmt.Errorf("ingest: %s: %w", filepath.Base(filePath), err)
		}
		graph.Games = append(graph.Games, GameGraph{
			Game: domain.Game{
				GameNumber:   int32(game.GameNumber),
				InitialScore: [2]int32{int32(game.Score[0]), int32(game.Score[1])},
				Winner:       gnuBGWinner(game),
				PointsWon:    int32(game.Points),
				MoveCount:    len(game.Moves),
			},
			Moves: moves,
		})
	}

	return graph, nil
}

// mapGnuBGGameMoves replays one game's move records, reconstructing the board
// state (setboard/setcube/setcubepos/setdice events plus checker moves) and
// emitting a MoveGraph per checker move and per cube decision.
func mapGnuBGGameMoves(game *gnubgparser.Game, matchLength int, isSGF bool) ([]MoveGraph, error) {
	var out []MoveGraph
	currentBoard := initStandardGnuBGPosition()
	moveNumber := int32(0)

	for i := range game.Moves {
		moveRec := &game.Moves[i]

		switch string(moveRec.Type) {
		case "setboard":
			if moveRec.Position != nil {
				currentBoard = *moveRec.Position
			}
			continue
		case "setdice":
			continue
		case "setcube":
			currentBoard.CubeValue = moveRec.CubeValue
			continue
		case "setcubepos":
			currentBoard.CubeOwner = moveRec.CubeOwner
			continue
		}

		// Snapshot the current board for this move if the parser didn't supply one.
		posPtr := moveRec.Position
		if posPtr == nil {
			c := currentBoard
			posPtr = &c
		}

		switch moveRec.Type {
		case "move", "double":
			var mg MoveGraph
			var err error
			if moveRec.Type == "move" {
				mg, err = mapGnuBGCheckerMove(moveNumber, moveRec, posPtr, game, matchLength, isSGF)
			} else {
				mg, err = mapGnuBGCubeMove(moveNumber, moveRec, posPtr, game, matchLength, i)
			}
			if err != nil {
				return nil, fmt.Errorf("game %d, move %d: %w", game.GameNumber, moveNumber+1, err)
			}
			out = append(out, mg)
		}

		// Advance the board.
		switch string(moveRec.Type) {
		case "move":
			applyGnuBGCheckerMove(&currentBoard, moveRec, isSGF)
		case "take":
			applyGnuBGTake(&currentBoard, moveRec.Player)
		case "double":
			// A take the transcript lost still turned the cube: the positions
			// played after it stand on the doubled cube, owned by the taker.
			if gnuBGImpliedTake(game, i) {
				applyGnuBGTake(&currentBoard, 1-moveRec.Player)
			}
		}

		if string(moveRec.Type) != "take" && string(moveRec.Type) != "drop" {
			moveNumber++
		}
	}

	return out, nil
}

// mapGnuBGCheckerMove builds the MoveGraph for a checker decision, attaching the
// checker analysis and (if present) the cube-for-checker analysis as ordered
// fragments.
func mapGnuBGCheckerMove(moveNumber int32, moveRec *gnubgparser.MoveRecord, posPtr *gnubgparser.Position, game *gnubgparser.Game, matchLength int, isSGF bool) (MoveGraph, error) {
	player := moveRec.Player
	checkerMoveStr := gnuBGCheckerMoveStr(moveRec.Move, moveRec.MoveString, player, isSGF)

	pos, err := createPositionFromGnuBG(posPtr, game, matchLength)
	if err != nil {
		return MoveGraph{}, err
	}
	pos.PlayerOnRoll = player
	pos.DecisionType = domain.CheckerAction
	pos.Dice = [2]int{moveRec.Dice[0], moveRec.Dice[1]}

	var analyses []*domain.PositionAnalysis
	if moveRec.Analysis != nil && len(moveRec.Analysis.Moves) > 0 {
		if a := buildGnuBGCheckerAnalysis(moveRec.Analysis, player, checkerMoveStr, isSGF); a != nil {
			analyses = append(analyses, a)
		}
	}
	if moveRec.CubeAnalysis != nil {
		cubeAnalysis := *moveRec.CubeAnalysis
		if matchLength > 0 {
			convertGnuBGCubeMWCToEMG(&cubeAnalysis, game.Score[0], game.Score[1], player, posPtr.CubeValue, matchLength, game.CrawfordGame)
		}
		if a := buildGnuBGCubeForChecker(&cubeAnalysis); a != nil {
			deriveCubelessDouble(a, pos)
			analyses = append(analyses, a)
		}
	}

	return MoveGraph{
		Move: domain.Move{
			MoveNumber:  moveNumber,
			MoveType:    "checker",
			Player:      blunderDBPlayerToXG(player),
			Dice:        [2]int32{int32(moveRec.Dice[0]), int32(moveRec.Dice[1])},
			CheckerMove: checkerMoveStr,
			LuckMP:      gnuBGLuckMP(moveRec),
		},
		Position: pos,
		Analyses: analyses,
	}, nil
}

// gnuBGLuckMP converts the SGF LU property to signed millipoints (positive =
// lucky) — the same convention and unit as XG's ErrLuck.
//
// A roll gnuBG did not analyse carries no usable LU property — either none at
// all, or gnuBG's own ERR_VAL, which it writes as LU[-inf] — so absence maps
// straight to "unknown" and no zero has to be second-guessed, unlike the XG
// side where 0 is ambiguous.
//
// Requires gnubgparser v1.4.0 or later: earlier versions return no luck for
// real files.
func gnuBGLuckMP(moveRec *gnubgparser.MoveRecord) *int32 {
	if moveRec == nil || moveRec.Luck == nil {
		return nil
	}
	mp := int32(math.Round(moveRec.Luck.Value * 1000))
	return &mp
}

// mapGnuBGCubeMove builds the MoveGraph for a "double" decision. The played
// action (Double/Take vs Double/Pass) is read from the opponent's response.
func mapGnuBGCubeMove(moveNumber int32, moveRec *gnubgparser.MoveRecord, posPtr *gnubgparser.Position, game *gnubgparser.Game, matchLength, idx int) (MoveGraph, error) {
	player := moveRec.Player
	cubeAction := gnuBGDoubleResponse(game, idx)

	pos, err := createPositionFromGnuBG(posPtr, game, matchLength)
	if err != nil {
		return MoveGraph{}, err
	}
	pos.PlayerOnRoll = player
	pos.DecisionType = domain.CubeAction
	pos.Dice = [2]int{0, 0}

	var analyses []*domain.PositionAnalysis
	if moveRec.CubeAnalysis != nil {
		cubeAnalysis := *moveRec.CubeAnalysis
		if matchLength > 0 {
			convertGnuBGCubeMWCToEMG(&cubeAnalysis, game.Score[0], game.Score[1], player, posPtr.CubeValue, matchLength, game.CrawfordGame)
		}
		if a := buildGnuBGCubeAnalysis(&cubeAnalysis, cubeAction); a != nil {
			deriveCubelessDouble(a, pos)
			analyses = append(analyses, a)
		}
	}

	return MoveGraph{
		Move: domain.Move{
			MoveNumber: moveNumber,
			MoveType:   "cube",
			Player:     blunderDBPlayerToXG(player),
			Dice:       [2]int32{0, 0},
			CubeAction: cubeAction,
		},
		Position: pos,
		Analyses: analyses,
	}, nil
}

// gnuBGDoubleResponse looks ahead from a "double" record at index idx to find
// the opponent's take/drop response, returning "Double/Take" or "Double/Pass".
func gnuBGDoubleResponse(game *gnubgparser.Game, idx int) string {
	cubeAction := "Double/Pass" // default
	for j := idx + 1; j < len(game.Moves); j++ {
		switch string(game.Moves[j].Type) {
		case "take":
			return "Double/Take"
		case "drop":
			return "Double/Pass"
		case "setboard", "setdice", "setcube", "setcubepos":
			continue
		case "move":
			// No response recorded, yet the game goes on: a drop would have
			// ended it, so the double was taken.
			return "Double/Take"
		default:
			return cubeAction
		}
	}
	return cubeAction
}

// gnuBGImpliedTake reports whether the double at idx was taken without the
// transcript recording the take: the next record that is not board setup is a
// play.
func gnuBGImpliedTake(game *gnubgparser.Game, idx int) bool {
	for j := idx + 1; j < len(game.Moves); j++ {
		switch string(game.Moves[j].Type) {
		case "setboard", "setdice", "setcube", "setcubepos":
			continue
		case "move":
			return true
		default:
			return false
		}
	}
	return false
}

// applyGnuBGTake doubles the cube and hands it to the taker.
func applyGnuBGTake(b *gnubgparser.Position, taker int) {
	if b.CubeValue == 0 {
		b.CubeValue = 2
	} else {
		b.CubeValue *= 2
	}
	b.CubeOwner = taker
}

// computeGnuBGMatchHash is the format-specific content hash. Stored databases
// deduplicate on it: TestMatchHashReference freezes its value.
func computeGnuBGMatchHash(match *gnubgparser.Match) string {
	var b strings.Builder
	p1 := strings.TrimSpace(strings.ToLower(match.Metadata.Player1))
	p2 := strings.TrimSpace(strings.ToLower(match.Metadata.Player2))
	b.WriteString(fmt.Sprintf("meta:%s|%s|%d|", p1, p2, match.Metadata.MatchLength))

	for gameIdx, game := range match.Games {
		b.WriteString(fmt.Sprintf("g%d:%d,%d,%d,%d|",
			gameIdx, game.Score[0], game.Score[1], game.Winner, game.Points))
		for moveIdx, moveRec := range game.Moves {
			b.WriteString(fmt.Sprintf("m%d:%s,", moveIdx, string(moveRec.Type)))
			if moveRec.Type == "move" {
				b.WriteString(fmt.Sprintf("d%d%d,p%s|",
					moveRec.Dice[0], moveRec.Dice[1], moveRec.MoveString))
			} else if moveRec.Type == "double" || moveRec.Type == "take" || moveRec.Type == "drop" {
				b.WriteString(fmt.Sprintf("c%s|", string(moveRec.Type)))
			}
		}
	}

	hash := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(hash[:])
}

// computeCanonicalMatchHashFromGnuBG is the format-independent hash, identical
// to computeCanonicalMatchHashFromXG for the same match (cross-format dedup).
func computeCanonicalMatchHashFromGnuBG(match *gnubgparser.Match) string {
	games := make([][][2]int, len(match.Games))
	for gi, game := range match.Games {
		for _, moveRec := range game.Moves {
			if moveRec.Type == "move" {
				games[gi] = append(games[gi], [2]int{int(moveRec.Dice[0]), int(moveRec.Dice[1])})
			}
		}
	}
	return CanonicalMatchHash(match.Metadata.Player1, match.Metadata.Player2,
		int(match.Metadata.MatchLength), games)
}

// GnuBGImporter implements Importer for GnuBG .sgf/.mat/.txt files.
type GnuBGImporter struct{ S storage.Storage }

func (im GnuBGImporter) Import(ctx context.Context, scope string, src Source, prog func(Progress)) (Summary, error) {
	if src.Path == "" {
		return Summary{}, fmt.Errorf("ingest: gnubg import requires a file path")
	}

	graph, err := MapGnuBG(src.Path)
	if err != nil {
		return Summary{}, err
	}

	graph.ImportBatchID = src.BatchID
	graph.SkipDuplicates = src.SkipDuplicates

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

	res, err := WriteMatch(ctx, tx, scope, graph, prog)
	if err != nil {
		return Summary{}, err
	}
	if err := ctx.Err(); err != nil {
		return Summary{}, err
	}
	if err := tx.Commit(); err != nil {
		return Summary{}, err
	}
	committed = true

	sum := Summary{SavedPositions: res.SavedPositions, Matches: 1, MatchID: res.MatchID}
	if res.Skipped {
		sum.SkippedDuplicates = 1
		sum.FlagsApplied = res.FlagsApplied
		sum.Deepened = res.Deepened
		sum.SavedPositions = 0
	}
	if res.Enriched {
		sum.Enriched = 1
	}
	sum.BatchID = src.BatchID
	sum.DroppedAnalyses = res.DroppedAnalyses
	return sum, nil
}

// gnuBGWinner converts gnubg's game winner (0 = player 1, 1 = player 2, -1 =
// unfinished) to domain.Game.Winner. A game that awarded no points has no
// winner, whatever the parser defaulted to: an SGF game without a result
// reads as player 1's.
func gnuBGWinner(game gnubgparser.Game) int32 {
	if game.Points <= 0 {
		return domain.WinnerUnfinished
	}
	return domain.WinnerFromSide(game.Winner)
}
