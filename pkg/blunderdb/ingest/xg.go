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
	"github.com/kevung/xgparser/xgparser"
)

// MapXG parses an eXtreme Gammon .xg file at path into a backend-independent
// MatchGraph (positions + analyses + comments + move list), without touching
// storage. It always produces the full graph; duplicate detection and
// cross-format enrichment are WriteMatch's.
func MapXG(path string) (*MatchGraph, error) {
	if err := checkXGHeader(path); err != nil {
		return nil, err
	}
	imp := xgparser.NewImport(path)
	segments, err := imp.GetFileSegments()
	if err != nil {
		return nil, xgParseError(path, "xg get file segments", err)
	}

	match, err := xgparser.ParseXG(segments)
	if err != nil {
		return nil, xgParseError(path, "parse xg", err)
	}

	rawCubeInfo := parseRawCubeInfo(segments)
	rawMarks := parseRawMoveMarks(segments)

	graph := &MatchGraph{
		CommentOrigin: domain.CommentOriginXG,
		Match: domain.Match{
			Player1Name:   match.Metadata.Player1Name,
			Player2Name:   match.Metadata.Player2Name,
			Event:         match.Metadata.Event,
			Location:      match.Metadata.Location,
			Round:         match.Metadata.Round,
			MatchLength:   match.Metadata.MatchLength,
			MatchDate:     parseMatchDate(match.Metadata.DateTime),
			FilePath:      path,
			GameCount:     len(match.Games),
			MatchHash:     computeMatchHash(match),
			CanonicalHash: computeCanonicalMatchHashFromXG(match),
		},
	}
	applyXGSourceMetadata(&graph.Match, &match.Metadata)

	for gameIdx := range match.Games {
		game := match.Games[gameIdx]
		gg := GameGraph{
			Game: domain.Game{
				GameNumber:   game.GameNumber,
				InitialScore: game.InitialScore,
				// XG's encoding is the stored one (domain.WinnerPlayer1).
				Winner:    game.Winner,
				PointsWon: game.PointsWon,
				MoveCount: len(game.Moves),
			},
		}
		gg.Moves, err = mapGameMoves(gameIdx, &game, match.Metadata.MatchLength,
			isCrawfordGame(match.Metadata.MatchLength, gameIdx, match.Games), rawCubeInfo, rawMarks)
		if err != nil {
			return nil, fmt.Errorf("ingest: %s: %w", filepath.Base(path), err)
		}
		graph.Games = append(graph.Games, gg)
	}
	copySessionRules(graph)

	return graph, nil
}

// applyXGSourceMetadata sets m's source metadata from the XG match header.
// XG writes a rating and an experience for every player, rated or not, so
// both are kept as the file states them; the session rules are stated
// outright, true or false. The program version is the file format's: an
// .xg file does not name the eXtreme Gammon release that wrote it (the GDF
// header's strings are the match's title, not a version).
func applyXGSourceMetadata(m *domain.Match, md *xgparser.MatchMetadata) {
	elo1, elo2 := md.Player1Elo, md.Player2Elo
	exp1, exp2 := int(md.Player1Experience), int(md.Player2Experience)
	jacoby, beaver := md.Jacoby, md.Beaver
	m.Player1Elo, m.Player2Elo = &elo1, &elo2
	m.Player1Experience, m.Player2Experience = &exp1, &exp2
	m.HasJacoby, m.HasBeaver = &jacoby, &beaver
	m.EngineVersion = fmt.Sprintf("eXtreme Gammon, file format %d", md.EngineVersion)
	m.Transcriber = strings.TrimSpace(md.Transcriber)
	applyXGMatchComments(m, md)
}

// xgCommentAuthor signs the comments of an XG file that names no transcriber.
const xgCommentAuthor = "XG"

// applyXGMatchComments makes the match header and footer comments of an XG
// file the match's comment, header first, signed by the file's transcriber
// (xgCommentAuthor when it names none). A file with neither leaves the
// match's comment as it was.
func applyXGMatchComments(m *domain.Match, md *xgparser.MatchMetadata) {
	var parts []string
	for _, c := range []string{md.MatchHeaderComment, md.MatchFooterComment} {
		if c = strings.TrimSpace(c); c != "" {
			parts = append(parts, c)
		}
	}
	if len(parts) == 0 {
		return
	}
	m.Comment = strings.Join(parts, "\n\n")
	m.CommentAuthor = m.Transcriber
	if m.CommentAuthor == "" {
		m.CommentAuthor = xgCommentAuthor
	}
	m.CommentAuthor = storage.NormalizeCommentAuthor(m.CommentAuthor)
}

// rawCubeAction holds raw cube action data extracted from XG game-file segments.
type rawCubeAction struct {
	Double  int32
	Take    int32
	ActiveP int32
	CubeB   int32
	Doubled *xgparser.EngineStructDoubleAction
}

// doubled is the cube evaluation of r, nil when the file holds none.
func (r *rawCubeAction) doubled() *xgparser.EngineStructDoubleAction {
	if r == nil {
		return nil
	}
	return r.Doubled
}

// parseRawCubeInfo replays the XG game-file segments to recover complete cube
// action records, keyed by "game_cubeIdx" (1-based game number).
func parseRawCubeInfo(segments []*xgparser.Segment) map[string]*rawCubeAction {
	rawCubeInfo := make(map[string]*rawCubeAction)
	for _, seg := range segments {
		if seg.Type != xgparser.SegmentXGGameFile {
			continue
		}
		records, _ := xgparser.ParseGameFile(seg.Data, -1)
		gameNum := int32(0)
		cubeIdx := 0
		for _, rec := range records {
			switch r := rec.(type) {
			case *xgparser.HeaderGameEntry:
				gameNum = r.GameNumber
				cubeIdx = 0
			case *xgparser.CubeEntry:
				if r.Double != -2 { // Skip initial positions
					key := fmt.Sprintf("%d_%d", gameNum, cubeIdx)
					rawCubeInfo[key] = &rawCubeAction{
						Double:  r.Double,
						Take:    r.Take,
						ActiveP: r.ActiveP,
						CubeB:   r.CubeB,
						Doubled: r.Doubled,
					}
					cubeIdx++
				}
			}
		}
	}
	return rawCubeInfo
}

// flagKey identifies one decision inside the parsed match: a game index and the
// index of the move within that game, both 0-based and numbered exactly as
// xgparser.ParseXG numbers them.
type flagKey struct {
	game int
	move int
}

// rawMoveMarks holds the per-decision facts read straight from the XG
// game-file segments because the lightweight xgparser.Match drops them on
// conversion: the user's study flags, and the luck of each roll.
//
// Both are collected in one pass so the index rule below is stated once.
type rawMoveMarks struct {
	flagged map[flagKey]bool
	// luckMP holds the luck of each roll in signed millipoints, positive =
	// lucky. Absent from the map means unknown; see luckAnalysed below for why
	// a whole match can be absent while every individual roll reads zero.
	luckMP map[flagKey]int32
}

// parseRawMoveMarks replays the XG game-file segments to recover the "flagged"
// marks the user set in eXtreme Gammon and the per-roll luck, neither of which
// survives into xgparser.Match (neither Move, CheckerMove nor CubeMove carries
// them).
//
// Luck reaches us as MoveEntry.ErrLuck, in equity, with the same sign
// convention as gnuBG's LU property (positive = lucky) — checked by importing
// the same match from both an .xg and a gnuBG .sgf and comparing roll by roll.
// Only a checker MoveEntry carries it: a cube decision has no dice of its own.
// An all-zero match carries no luck at all (see luckOrNothing).
//
// The keys mirror ParseXG's own record→Move mapping so they line up with
// Game.Moves index-for-index: it appends one Move per MoveEntry and one per
// CubeEntry, skipping only the Double == -2 entries that mark initial positions.
// Reproducing that rule exactly is what makes the index valid; any divergence
// would silently attach a flag to the wrong decision.
//
// Games are numbered by HeaderGameEntry but only reach Match.Games on their
// FooterGameEntry, so an unfinished trailing game would shift the numbering. It
// cannot: an interrupted game is the last one, so every key it would produce is
// simply out of range and ignored by the caller.
func parseRawMoveMarks(segments []*xgparser.Segment) rawMoveMarks {
	marks := rawMoveMarks{
		flagged: make(map[flagKey]bool),
		luckMP:  make(map[flagKey]int32),
	}
	gameIdx := -1
	moveIdx := 0
	inGame := false
	for _, seg := range segments {
		if seg.Type != xgparser.SegmentXGGameFile {
			continue
		}
		records, _ := xgparser.ParseGameFile(seg.Data, -1)
		for _, rec := range records {
			switch r := rec.(type) {
			case *xgparser.HeaderGameEntry:
				gameIdx++
				moveIdx = 0
				inGame = true
			case *xgparser.CubeEntry:
				if inGame && r.Double != -2 {
					if r.FlaggedDouble {
						marks.flagged[flagKey{gameIdx, moveIdx}] = true
					}
					moveIdx++
				}
			case *xgparser.MoveEntry:
				if inGame {
					if r.Flagged {
						marks.flagged[flagKey{gameIdx, moveIdx}] = true
					}
					marks.luckMP[flagKey{gameIdx, moveIdx}] = int32(math.Round(r.ErrLuck * 1000))
					moveIdx++
				}
			case *xgparser.FooterGameEntry:
				inGame = false
			}
		}
	}
	marks.luckMP = luckOrNothing(marks.luckMP)
	return marks
}

// luckOrNothing returns luck unchanged, or nil when every roll in it reads
// exactly zero.
//
// XG writes 0 both for a neutral roll and for a match whose luck was never
// computed (AnalyzeL is the evaluation level, not a luck flag). A match played
// entirely on neutral dice does not happen, so an all-zero match is read as
// unknown rather than as a luck nobody measured (ADR-0010).
func luckOrNothing(luck map[flagKey]int32) map[flagKey]int32 {
	for _, mp := range luck {
		if mp != 0 {
			return luck
		}
	}
	return nil
}

// mapGameMoves is the per-move loop: associating raw cube records with moves, carrying a skipped "No Double"
// comment forward to the next checker move, and flattening each XG move into
// the one or two MoveGraphs it produces.
func mapGameMoves(gameIdx int, game *xgparser.Game, matchLength int32, crawford bool, rawCubeInfo map[string]*rawCubeAction, marks rawMoveMarks) ([]MoveGraph, error) {
	var out []MoveGraph

	cubeIdx := 0
	var lastCubeAnalysis *rawCubeAction
	var pendingCubeComment string

	for moveIdx := range game.Moves {
		move := game.Moves[moveIdx] // local copy; we may rewrite its comment

		var rawCube *rawCubeAction
		if move.MoveType == "cube" {
			key := fmt.Sprintf("%d_%d", gameIdx+1, cubeIdx)
			if rc, ok := rawCubeInfo[key]; ok {
				rawCube = rc
				lastCubeAnalysis = rc
			}
			cubeIdx++

			isNoDouble := false
			if rawCube != nil {
				isNoDouble = (rawCube.Double != 1)
			} else if move.CubeMove != nil {
				isNoDouble = (move.CubeMove.CubeAction == 0)
			}
			if isNoDouble && move.Comment != "" {
				pendingCubeComment = move.Comment
			}
		} else if move.MoveType == "checker" {
			rawCube = lastCubeAnalysis
			lastCubeAnalysis = nil

			if pendingCubeComment != "" {
				if move.Comment == "" {
					move.Comment = pendingCubeComment
				} else {
					move.Comment = pendingCubeComment + "\n" + move.Comment
				}
				pendingCubeComment = ""
			}
		}

		mgs, err := mapMove(int32(moveIdx), &move, game, matchLength, crawford, rawCube)
		if err != nil {
			return nil, fmt.Errorf("game %d, move %d: %w", gameIdx+1, moveIdx+1, err)
		}
		// A flagged decision marks every position it yields. For a checker move
		// that is one position; for a Double/Take it is two — the double and the
		// take/pass — because XG records one decision where blunderDB stores two
		// sides of it, and the user marked the moment, not one side of it.
		if marks.flagged[flagKey{gameIdx, moveIdx}] {
			for i := range mgs {
				if mgs[i].Position != nil {
					mgs[i].Position.Flagged = true
				}
			}
		}
		// Luck belongs to the roll, so it goes on the checker move alone: a
		// Double/Take yields two MoveGraphs but no dice of its own.
		if luck, ok := marks.luckMP[flagKey{gameIdx, moveIdx}]; ok {
			for i := range mgs {
				if mgs[i].Move.MoveType == "checker" {
					mgs[i].Move.LuckMP = &luck
				}
			}
		}
		out = append(out, mgs...)
	}

	return out, nil
}

// mapMove maps a single XG move into MoveGraphs. A checker move yields one
// MoveGraph; a Double/Take or Double/Pass yields two; a skipped/irrelevant cube decision
// yields none.
func mapMove(moveNumber int32, move *xgparser.Move, game *xgparser.Game, matchLength int32, crawford bool, rawCube *rawCubeAction) ([]MoveGraph, error) {
	switch {
	case move.MoveType == "checker" && move.CheckerMove != nil:
		return mapCheckerMove(moveNumber, move, game, matchLength, crawford, rawCube)
	case move.MoveType == "cube" && move.CubeMove != nil:
		return mapCubeMove(moveNumber, move, game, matchLength, crawford, rawCube)
	default:
		return nil, nil
	}
}

// mapCheckerMove builds the MoveGraph for a checker decision, combining the
// checker analysis with the preceding cube decision (attached to the checker
// position so it can be inspected).
func mapCheckerMove(moveNumber int32, move *xgparser.Move, game *xgparser.Game, matchLength int32, crawford bool, rawCube *rawCubeAction) ([]MoveGraph, error) {
	cm := move.CheckerMove
	pos, err := createPositionFromXG(cm.Position, game, matchLength, cm.ActivePlayer, crawford)
	if err != nil {
		return nil, err
	}
	pos.PlayerOnRoll = convertXGPlayerToBlunderDB(cm.ActivePlayer)
	pos.DecisionType = domain.CheckerAction
	pos.Dice = [2]int{int(cm.Dice[0]), int(cm.Dice[1])}

	// Checker fragment first, then the preceding cube decision's: the order
	// fixes the round-then-recompute of equity errors on the second merge.
	var analyses []*domain.PositionAnalysis
	if len(cm.Analysis) > 0 {
		if a := buildCheckerAnalysis(cm.Analysis, &cm.Position, &cm.PlayedMove); a != nil {
			analyses = append(analyses, a)
		}
	}
	if rawCube != nil && rawCube.Doubled != nil {
		if a := buildRawCubeForChecker(rawCube.Doubled); a != nil {
			setXGCubelessDouble(a, pos, rawCube.Doubled)
			analyses = append(analyses, a)
		}
	}

	mg := MoveGraph{
		Move: domain.Move{
			MoveNumber:  moveNumber,
			MoveType:    "checker",
			Player:      cm.ActivePlayer,
			Dice:        cm.Dice,
			CheckerMove: convertXGMoveToStringWithHits(cm.PlayedMove, &cm.Position),
		},
		Position: pos,
		Analyses: analyses,
	}
	if move.Comment != "" {
		mg.Comments = []string{move.Comment}
	}
	return []MoveGraph{mg}, nil
}

// mapCubeMove builds the MoveGraph(s) for a cube decision: an explicit
// Double/Take (two positions), a Double/Pass (doubling + pass positions), a
// single cube action, or a counted "No Double" decision.
func mapCubeMove(moveNumber int32, move *xgparser.Move, game *xgparser.Game, matchLength int32, crawford bool, rawCube *rawCubeAction) ([]MoveGraph, error) {
	cube := move.CubeMove

	isExplicitCubeAction := false
	if rawCube != nil {
		isExplicitCubeAction = (rawCube.Double == 1)
	} else {
		isExplicitCubeAction = (cube.CubeAction != 0)
	}

	if !isExplicitCubeAction {
		return mapNoDoubleMove(moveNumber, move, game, matchLength, crawford, rawCube)
	}

	if rawCube != nil && rawCube.Double == 1 && rawCube.Take == 1 {
		return mapDoubleTakeMove(moveNumber, move, game, matchLength, crawford, rawCube)
	}
	return mapSingleCubeMove(moveNumber, move, game, matchLength, crawford, rawCube)
}

// mapNoDoubleMove handles an implicit "No Double" decision that XG still counts
// as a cube decision (only when the player actually holds the cube and analysis
// is available).
func mapNoDoubleMove(moveNumber int32, move *xgparser.Move, game *xgparser.Game, matchLength int32, crawford bool, rawCube *rawCubeAction) ([]MoveGraph, error) {
	cube := move.CubeMove

	hasRawAnalysis := rawCube != nil && rawCube.Doubled != nil
	hasTextAnalysis := cube.Analysis != nil
	if !hasRawAnalysis && !hasTextAnalysis {
		return nil, nil
	}

	// Only count when the active player can actually double.
	if rawCube != nil {
		canDouble := rawCube.CubeB == 0 ||
			(rawCube.ActiveP > 0 && rawCube.CubeB > 0) ||
			(rawCube.ActiveP < 0 && rawCube.CubeB < 0)
		if !canDouble {
			return nil, nil
		}
	} else {
		c := cube.Position.Cube
		ap := cube.ActivePlayer
		canDouble := c == 0 || (ap > 0 && c > 0) || (ap < 0 && c < 0)
		if !canDouble {
			return nil, nil
		}
	}

	pos, err := createPositionFromXG(cube.Position, game, matchLength, cube.ActivePlayer, crawford)
	if err != nil {
		return nil, err
	}
	pos.PlayerOnRoll = convertXGPlayerToBlunderDB(cube.ActivePlayer)
	pos.DecisionType = domain.CubeAction
	pos.Dice = [2]int{0, 0}

	var analysis *domain.PositionAnalysis
	if hasRawAnalysis {
		analysis = buildRawCubeForNoDouble(rawCube.Doubled)
	} else {
		analysis = buildCubeAnalysisFromText(cube.Analysis, "No Double")
	}
	setXGCubelessDouble(analysis, pos, rawCube.doubled())

	return []MoveGraph{{
		Move: domain.Move{
			MoveNumber: moveNumber,
			MoveType:   "cube",
			Player:     cube.ActivePlayer,
			Dice:       [2]int32{0, 0},
			CubeAction: "No Double",
		},
		Position: pos,
		Analyses: frag(analysis),
	}}, nil
}

// mapDoubleTakeMove handles a Double that was Taken: a doubling-decision
// position and the opponent's take-decision position.
func mapDoubleTakeMove(moveNumber int32, move *xgparser.Move, game *xgparser.Game, matchLength int32, crawford bool, rawCube *rawCubeAction) ([]MoveGraph, error) {
	cube := move.CubeMove

	pos1, err := createPositionFromXG(cube.Position, game, matchLength, cube.ActivePlayer, crawford)
	if err != nil {
		return nil, err
	}
	pos1.PlayerOnRoll = convertXGPlayerToBlunderDB(cube.ActivePlayer)
	pos1.DecisionType = domain.CubeAction
	pos1.Dice = [2]int{0, 0}

	doubleAnalysis := buildCubeAnalysisFromText(cube.Analysis, "Double/Take")
	setXGCubelessDouble(doubleAnalysis, pos1, rawCube.doubled())
	mg1 := MoveGraph{
		Move: domain.Move{
			MoveNumber: moveNumber,
			MoveType:   "cube",
			Player:     cube.ActivePlayer,
			Dice:       [2]int32{0, 0},
			CubeAction: "Double",
		},
		Position: pos1,
		Analyses: frag(doubleAnalysis),
	}

	// Position 2: take decision (opponent, cube still centred at doubled value).
	pos2 := *pos1
	pos2.Cube.Value++
	opponentPlayer := 1 - pos1.PlayerOnRoll
	pos2.PlayerOnRoll = opponentPlayer
	pos2.Cube.Owner = -1

	takeAnalysis := buildCubeAnalysisFromText(cube.Analysis, "Take")
	setXGCubelessDouble(takeAnalysis, pos1, rawCube.doubled())
	swapCubeChancesPerspective(takeAnalysis)
	mg2 := MoveGraph{
		Move: domain.Move{
			MoveNumber: moveNumber,
			MoveType:   "cube",
			Player:     blunderDBPlayerToXG(opponentPlayer),
			Dice:       [2]int32{0, 0},
			CubeAction: "Take",
		},
		Position: &pos2,
		Analyses: frag(takeAnalysis),
	}
	if move.Comment != "" {
		mg2.Comments = []string{move.Comment}
	}

	return []MoveGraph{mg1, mg2}, nil
}

// mapSingleCubeMove handles a single explicit cube action (e.g. Double/Pass).
// For a Double/Pass it also emits the passer's take/pass decision position.
func mapSingleCubeMove(moveNumber int32, move *xgparser.Move, game *xgparser.Game, matchLength int32, crawford bool, rawCube *rawCubeAction) ([]MoveGraph, error) {
	cube := move.CubeMove

	pos, err := createPositionFromXG(cube.Position, game, matchLength, cube.ActivePlayer, crawford)
	if err != nil {
		return nil, err
	}
	pos.PlayerOnRoll = convertXGPlayerToBlunderDB(cube.ActivePlayer)
	pos.DecisionType = domain.CubeAction
	pos.Dice = [2]int{0, 0}

	var cubeActionStr string
	if rawCube != nil {
		cubeActionStr = convertRawCubeAction(rawCube.Double, rawCube.Take)
	} else {
		cubeActionStr = convertCubeAction(cube.CubeAction)
	}

	analysis := buildCubeAnalysisFromText(cube.Analysis, cubeActionStr)
	setXGCubelessDouble(analysis, pos, rawCube.doubled())
	mg := MoveGraph{
		Move: domain.Move{
			MoveNumber: moveNumber,
			MoveType:   "cube",
			Player:     cube.ActivePlayer,
			Dice:       [2]int32{0, 0},
			CubeAction: cubeActionStr,
		},
		Position: pos,
		Analyses: frag(analysis),
	}
	if move.Comment != "" {
		mg.Comments = []string{move.Comment}
	}
	out := []MoveGraph{mg}

	// Double/Pass: emit the passer's decision position too.
	if rawCube != nil && rawCube.Take == 0 {
		pos2 := *pos
		pos2.Cube.Value++
		opponentPlayer := 1 - pos.PlayerOnRoll
		pos2.PlayerOnRoll = opponentPlayer
		pos2.Cube.Owner = -1

		passAnalysis := buildCubeAnalysisFromText(cube.Analysis, "Pass")
		setXGCubelessDouble(passAnalysis, pos, rawCube.doubled())
		swapCubeChancesPerspective(passAnalysis)
		out = append(out, MoveGraph{
			Move: domain.Move{
				MoveNumber: moveNumber,
				MoveType:   "cube",
				Player:     blunderDBPlayerToXG(opponentPlayer),
				Dice:       [2]int32{0, 0},
				CubeAction: "Pass",
			},
			Position: &pos2,
			Analyses: frag(passAnalysis),
		})
	}

	return out, nil
}

// frag wraps a single (possibly nil) analysis fragment as the Analyses slice.
func frag(a *domain.PositionAnalysis) []*domain.PositionAnalysis {
	if a == nil {
		return nil
	}
	return []*domain.PositionAnalysis{a}
}

// blunderDBPlayerToXG converts a blunderDB player index (0/1) to XG encoding (1/-1).
func blunderDBPlayerToXG(blunderDBPlayer int) int32 {
	if blunderDBPlayer == 0 {
		return 1
	}
	return -1
}

// computeMatchHash is the format-specific content hash used for exact
// duplicate detection. Stored databases deduplicate on it:
// TestMatchHashReference freezes its value.
func computeMatchHash(match *xgparser.Match) string {
	var b strings.Builder
	p1 := strings.TrimSpace(strings.ToLower(match.Metadata.Player1Name))
	p2 := strings.TrimSpace(strings.ToLower(match.Metadata.Player2Name))
	b.WriteString(fmt.Sprintf("meta:%s|%s|%d|", p1, p2, match.Metadata.MatchLength))

	for gameIdx, game := range match.Games {
		b.WriteString(fmt.Sprintf("g%d:%d,%d,%d,%d|",
			gameIdx, game.InitialScore[0], game.InitialScore[1], game.Winner, game.PointsWon))
		for moveIdx, move := range game.Moves {
			b.WriteString(fmt.Sprintf("m%d:%s,", moveIdx, move.MoveType))
			if move.CheckerMove != nil {
				b.WriteString(fmt.Sprintf("d%d%d,p%v|",
					move.CheckerMove.Dice[0], move.CheckerMove.Dice[1], move.CheckerMove.PlayedMove))
			}
			if move.CubeMove != nil {
				b.WriteString(fmt.Sprintf("c%d|", move.CubeMove.CubeAction))
			}
		}
	}

	hash := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(hash[:])
}

// computeCanonicalMatchHashFromXG is the format-independent hash for
// cross-format duplicate detection.
func computeCanonicalMatchHashFromXG(match *xgparser.Match) string {
	games := make([][][2]int, len(match.Games))
	for gi, game := range match.Games {
		for _, move := range game.Moves {
			if move.MoveType == "checker" && move.CheckerMove != nil {
				d := move.CheckerMove.Dice
				games[gi] = append(games[gi], [2]int{int(d[0]), int(d[1])})
			}
		}
	}
	return CanonicalMatchHash(match.Metadata.Player1Name, match.Metadata.Player2Name,
		int(match.Metadata.MatchLength), games)
}

// XGImporter implements Importer for eXtreme Gammon .xg files. It needs a
// seekable file, so it requires Source.Path (the daemon spools the upload).
type XGImporter struct{ S storage.Storage }

func (im XGImporter) Import(ctx context.Context, scope string, src Source, prog func(Progress)) (Summary, error) {
	if src.Path == "" {
		return Summary{}, fmt.Errorf("ingest: xg import requires a file path")
	}

	graph, err := MapXG(src.Path)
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

	sum := Summary{
		SavedPositions: res.SavedPositions,
		Matches:        1,
		MatchID:        res.MatchID,
	}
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
