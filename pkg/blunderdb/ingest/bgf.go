package ingest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/kevung/bgfparser"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// MapBGF parses a BGBlitz .bgf file into a backend-independent MatchGraph.
// Like MapXG it always emits the full graph; duplicates and enrichment are
// WriteMatch's.
func MapBGF(path string) (*MatchGraph, error) {
	match, err := bgfparser.ParseBGF(path)
	if err != nil {
		return nil, fmt.Errorf("ingest: parse bgf file: %w", wrapInvalid(err))
	}
	if match.Data == nil {
		return nil, fmt.Errorf("%w: ingest: bgf file contains no match data", storage.ErrInvalid)
	}
	data := match.Data

	matchLen := bgfGetInt(data, "matchlen")
	// The optional-rule settings sit once at the top of the file, not on the
	// game: they describe the session (bgfRules).
	rules := bgfRules{
		jacoby: bgfGetBool(data, "useJacoby"),
		beaver: bgfGetBool(data, "useBeaver"),
	}
	gamesData, ok := data["games"].([]interface{})
	if !ok || len(gamesData) == 0 {
		return nil, fmt.Errorf("ingest: bgf file contains no games")
	}

	graph := &MatchGraph{
		CommentOrigin: domain.CommentOriginBGF,
		Match: domain.Match{
			Player1Name:   bgfGetString(data, "nameGreen"),
			Player2Name:   bgfGetString(data, "nameRed"),
			Event:         bgfGetString(data, "event"),
			Location:      bgfGetString(data, "location"),
			Round:         bgfGetString(data, "round"),
			MatchLength:   int32(matchLen),
			MatchDate:     parseMatchDate(bgfGetString(data, "date")),
			FilePath:      path,
			GameCount:     len(gamesData),
			MatchHash:     computeBGFMatchHash(match),
			CanonicalHash: computeCanonicalMatchHashFromBGF(match),
		},
	}
	// The session's rules go on the match when the file states them; the
	// positions get their copy from createPositionFromBGF.
	if _, ok := data["useJacoby"]; ok {
		graph.Match.HasJacoby = &rules.jacoby
	}
	if _, ok := data["useBeaver"]; ok {
		graph.Match.HasBeaver = &rules.beaver
	}

	for gameIdx, gameRaw := range gamesData {
		gameData, ok := gameRaw.(map[string]interface{})
		if !ok {
			continue
		}
		movesData, _ := gameData["moves"].([]interface{})
		moves, err := mapBGFGameMoves(gameData, movesData, matchLen, rules)
		if err != nil {
			return nil, fmt.Errorf("ingest: %s: game %d, %w", filepath.Base(path), gameIdx+1, err)
		}
		graph.Games = append(graph.Games, GameGraph{
			Game: domain.Game{
				GameNumber:   int32(gameIdx + 1),
				InitialScore: [2]int32{int32(bgfGetInt(gameData, "scoreGreen")), int32(bgfGetInt(gameData, "scoreRed"))},
				Winner:       bgfWinner(data, gamesData, gameIdx),
				PointsWon:    int32(bgfGetInt(gameData, "wonPoints")),
				MoveCount:    len(movesData),
			},
			Moves: moves,
		})
	}

	return graph, nil
}

// mapBGFGameMoves replays one game's move list, tracking the board and cube
// state and emitting a MoveGraph per checker move and per cube decision. It
// handles both ways BGBlitz encodes a cube double (a synthetic "amove" with
// from[0]==-1, and an explicit "adouble").
func mapBGFGameMoves(gameData map[string]interface{}, movesData []interface{}, matchLen int, rules bgfRules) ([]MoveGraph, error) {
	var out []MoveGraph

	boardState := bgfInitBoardFromGame(gameData)
	cubeValue := 1
	cubeOwner := -1
	rules.crawford = bgfGetBool(gameData, "isCrawford")
	pendingCubeDouble := false

	for moveIdx, moveRaw := range movesData {
		moveData, ok := moveRaw.(map[string]interface{})
		if !ok {
			continue
		}
		mtype := bgfGetString(moveData, "type")
		player := bgfGetInt(moveData, "player")

		switch mtype {
		case "amove":
			fromArr := bgfGetIntArray(moveData, "from")
			if fromArr[0] == -1 {
				// Cube action encoded as an amove.
				if pendingCubeDouble {
					pendingCubeDouble = false
					if equity := bgfGetMap(moveData, "equity"); equity != nil {
						cd := bgfGetMap(equity, "cubeDecision")
						if cd != nil && bgfGetBool(cd, "hasAccepted") {
							cubeValue *= 2
							if player == -1 {
								cubeOwner = 0
							} else {
								cubeOwner = 1
							}
						}
					}
					continue
				}
				pendingCubeDouble = true
				cubeAction := bgfAmoveDoubleResponse(movesData, moveIdx)
				mg, err := mapBGFCubeMove(moveData, gameData, matchLen, boardState, cubeValue, cubeOwner, rules, cubeAction)
				if err != nil {
					return nil, fmt.Errorf("move %d: %w", moveIdx+1, err)
				}
				out = append(out, mg)
				continue
			}

			// Normal checker move.
			mg, err := mapBGFCheckerMove(moveData, gameData, matchLen, boardState, cubeValue, cubeOwner, rules)
			if err != nil {
				return nil, fmt.Errorf("move %d: %w", moveIdx+1, err)
			}
			out = append(out, mg)
			// Skip board update for green=7 (unplayable die marker; analysis-only).
			if bgfGetInt(moveData, "green") != 7 {
				bgfApplyCheckerMove(&boardState, moveData, player)
			}

		case "adouble":
			cubeAction := bgfADoubleResponse(movesData, moveIdx)
			mg, err := mapBGFCubeMove(moveData, gameData, matchLen, boardState, cubeValue, cubeOwner, rules, cubeAction)
			if err != nil {
				return nil, fmt.Errorf("move %d: %w", moveIdx+1, err)
			}
			out = append(out, mg)

		case "atake":
			if cubeValue == 1 {
				cubeValue = 2
			} else {
				cubeValue *= 2
			}
			if player == -1 {
				cubeOwner = 0
			} else {
				cubeOwner = 1
			}

		case "apass":
			// Game ends; no state update.
		}
	}

	return out, nil
}

// bgfAmoveDoubleResponse reads the take/pass response to an amove-encoded double.
func bgfAmoveDoubleResponse(movesData []interface{}, idx int) string {
	cubeAction := "Double/Take" // default
	for j := idx + 1; j < len(movesData); j++ {
		nextMove, ok := movesData[j].(map[string]interface{})
		if !ok {
			continue
		}
		nextFrom := bgfGetIntArray(nextMove, "from")
		if nextFrom[0] == -1 {
			if eq := bgfGetMap(nextMove, "equity"); eq != nil {
				cd := bgfGetMap(eq, "cubeDecision")
				if cd != nil && !bgfGetBool(cd, "hasAccepted") {
					cubeAction = "Double/Pass"
				}
			}
			break
		}
		break
	}
	return cubeAction
}

// bgfADoubleResponse reads the atake/apass response to an explicit adouble.
func bgfADoubleResponse(movesData []interface{}, idx int) string {
	cubeAction := "Double/Pass"
	for j := idx + 1; j < len(movesData); j++ {
		nextMove, ok := movesData[j].(map[string]interface{})
		if !ok {
			continue
		}
		switch bgfGetString(nextMove, "type") {
		case "atake":
			return "Double/Take"
		case "apass":
			return "Double/Pass"
		case "amove":
			continue
		default:
			return cubeAction
		}
	}
	return cubeAction
}

// bgfInferDice returns the two dice for a checker move, inferring them from the
// sub-moves when BGBlitz stores impossible die markers (e.g. green=7).
func bgfInferDice(moveData map[string]interface{}) (int, int) {
	die1 := bgfGetInt(moveData, "green")
	die2 := bgfGetInt(moveData, "red")

	if die1 > 6 || die2 > 6 || die1 < 1 || die2 < 1 {
		fromArr := bgfGetIntArray(moveData, "from")
		toArr := bgfGetIntArray(moveData, "to")
		if fromArr[0] == -1 {
			return die1, die2
		}
		var diceUsed []int
		for j := 0; j < 4; j++ {
			if fromArr[j] == -1 {
				break
			}
			f := fromArr[j]
			t := toArr[j]
			if f == 25 {
				diceUsed = append(diceUsed, t)
			} else if t == 0 {
				diceUsed = append(diceUsed, f)
			} else {
				diff := f - t
				if diff < 0 {
					diff = -diff
				}
				diceUsed = append(diceUsed, diff)
			}
		}
		if len(diceUsed) >= 2 {
			die1 = diceUsed[0]
			die2 = diceUsed[1]
		} else if len(diceUsed) == 1 {
			if die1 >= 1 && die1 <= 6 {
				die2 = diceUsed[0]
			} else if die2 >= 1 && die2 <= 6 {
				die1 = diceUsed[0]
			} else {
				die1 = diceUsed[0]
				die2 = diceUsed[0]
			}
		}
	}
	return die1, die2
}

// mapBGFCheckerMove builds the MoveGraph for a checker decision, with ordered
// [checker, cube-for-checker] analysis fragments.
func mapBGFCheckerMove(moveData, gameData map[string]interface{}, matchLen int, boardState [28]int, cubeValue, cubeOwner int, rules bgfRules) (MoveGraph, error) {
	player := bgfGetInt(moveData, "player")
	blunderDBPlayer := bgfPlayerToBlunderDB(player)
	die1, die2 := bgfInferDice(moveData)

	pos, err := createPositionFromBGF(boardState, gameData, matchLen, cubeValue, cubeOwner, rules)
	if err != nil {
		return MoveGraph{}, err
	}
	pos.PlayerOnRoll = blunderDBPlayer
	pos.DecisionType = domain.CheckerAction
	pos.Dice = [2]int{die1, die2}

	checkerMoveStr := bgfConvertMoveToString(moveData)

	var analyses []*domain.PositionAnalysis
	if moveAnalysis, ok := moveData["moveAnalysis"].([]interface{}); ok && len(moveAnalysis) > 0 {
		if a := buildBGFCheckerAnalysis(moveAnalysis, checkerMoveStr); a != nil {
			analyses = append(analyses, a)
		}
	}
	if equity := bgfGetMap(moveData, "equity"); equity != nil {
		if cd := bgfGetMap(equity, "cubeDecision"); cd != nil && bgfGetString(cd, "stateOnMove") != "" {
			if a := buildBGFCubeForChecker(equity, cd, pos); a != nil {
				deriveCubelessDouble(a, pos)
				analyses = append(analyses, a)
			}
		}
	}

	return MoveGraph{
		Move: domain.Move{
			MoveType:    "checker",
			Player:      convertBlunderDBPlayerToXG(blunderDBPlayer),
			Dice:        [2]int32{int32(die1), int32(die2)},
			CheckerMove: checkerMoveStr,
		},
		Position: pos,
		Analyses: analyses,
	}, nil
}

// mapBGFCubeMove builds the MoveGraph for a cube decision.
func mapBGFCubeMove(moveData, gameData map[string]interface{}, matchLen int, boardState [28]int, cubeValue, cubeOwner int, rules bgfRules, cubeAction string) (MoveGraph, error) {
	player := bgfGetInt(moveData, "player")
	blunderDBPlayer := bgfPlayerToBlunderDB(player)

	pos, err := createPositionFromBGF(boardState, gameData, matchLen, cubeValue, cubeOwner, rules)
	if err != nil {
		return MoveGraph{}, err
	}
	pos.PlayerOnRoll = blunderDBPlayer
	pos.DecisionType = domain.CubeAction
	pos.Dice = [2]int{0, 0}

	var analyses []*domain.PositionAnalysis
	if equity := bgfGetMap(moveData, "equity"); equity != nil {
		if cd := bgfGetMap(equity, "cubeDecision"); cd != nil {
			if a := buildBGFCubeAnalysis(equity, cd, cubeAction, pos); a != nil {
				deriveCubelessDouble(a, pos)
				analyses = append(analyses, a)
			}
		}
	}

	return MoveGraph{
		Move: domain.Move{
			MoveType:   "cube",
			Player:     convertBlunderDBPlayerToXG(blunderDBPlayer),
			Dice:       [2]int32{0, 0},
			CubeAction: cubeAction,
		},
		Position: pos,
		Analyses: analyses,
	}, nil
}

// convertBlunderDBPlayerToXG converts a blunderDB player index (0/1) to XG
// encoding (1/-1) for the move table's player column (CLI/GUI read it back via
// the XG decoder uniformly). An alias of blunderDBPlayerToXG.
func convertBlunderDBPlayerToXG(p int) int32 { return blunderDBPlayerToXG(p) }

// computeBGFMatchHash is the format-specific content hash. Stored databases
// deduplicate on it: TestMatchHashReference freezes its value.
func computeBGFMatchHash(match *bgfparser.Match) string {
	var b strings.Builder
	data := match.Data
	p1 := strings.TrimSpace(strings.ToLower(bgfGetString(data, "nameGreen")))
	p2 := strings.TrimSpace(strings.ToLower(bgfGetString(data, "nameRed")))
	b.WriteString(fmt.Sprintf("bgf:%s|%s|%d|", p1, p2, bgfGetInt(data, "matchlen")))

	gamesData, _ := data["games"].([]interface{})
	for gameIdx, gameRaw := range gamesData {
		g, ok := gameRaw.(map[string]interface{})
		if !ok {
			continue
		}
		b.WriteString(fmt.Sprintf("g%d:%d,%d,%d|",
			gameIdx, bgfGetInt(g, "scoreGreen"), bgfGetInt(g, "scoreRed"), bgfGetInt(g, "wonPoints")))
		movesData, _ := g["moves"].([]interface{})
		for moveIdx, moveRaw := range movesData {
			m, ok := moveRaw.(map[string]interface{})
			if !ok {
				continue
			}
			mtype := bgfGetString(m, "type")
			b.WriteString(fmt.Sprintf("m%d:%s,", moveIdx, mtype))
			if mtype == "amove" {
				b.WriteString(fmt.Sprintf("d%d%d|", bgfGetInt(m, "green"), bgfGetInt(m, "red")))
			} else if mtype == "adouble" || mtype == "atake" || mtype == "apass" {
				b.WriteString(fmt.Sprintf("c%s|", mtype))
			}
		}
	}

	hash := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(hash[:])
}

// computeCanonicalMatchHashFromBGF is the format-independent hash, identical to
// computeCanonicalMatchHashFromXG for the same match.
func computeCanonicalMatchHashFromBGF(match *bgfparser.Match) string {
	data := match.Data
	gamesData, _ := data["games"].([]interface{})
	games := make([][][2]int, len(gamesData))
	for gi, gameRaw := range gamesData {
		g, ok := gameRaw.(map[string]interface{})
		if !ok {
			continue
		}
		movesData, _ := g["moves"].([]interface{})
		for _, moveRaw := range movesData {
			m, ok := moveRaw.(map[string]interface{})
			if !ok || bgfGetString(m, "type") != "amove" {
				continue
			}
			if bgfGetIntArray(m, "from")[0] == -1 {
				continue
			}
			games[gi] = append(games[gi], [2]int{int(bgfGetInt(m, "green")), int(bgfGetInt(m, "red"))})
		}
	}
	return CanonicalMatchHash(bgfGetString(data, "nameGreen"), bgfGetString(data, "nameRed"),
		int(bgfGetInt(data, "matchlen")), games)
}

// BGFImporter implements Importer for BGBlitz .bgf files.
type BGFImporter struct{ S storage.Storage }

func (im BGFImporter) Import(ctx context.Context, scope string, src Source, prog func(Progress)) (Summary, error) {
	if src.Path == "" {
		return Summary{}, fmt.Errorf("ingest: bgf import requires a file path")
	}

	graph, err := MapBGF(src.Path)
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

// bgfWinner reads who won a BGF game off the scores, since BGBlitz records no
// winner on the game: the player whose score the next game starts higher, or,
// for the last game, the one whose final score (finalGreen / finalRed, at the
// top of the file) exceeds the score it started on. Green is player 1. A game
// whose scores do not name exactly one player is unfinished.
func bgfWinner(data map[string]interface{}, games []interface{}, i int) int32 {
	cur, _ := games[i].(map[string]interface{})
	if bgfGetInt(cur, "wonPoints") <= 0 {
		return domain.WinnerUnfinished
	}
	var green, red int
	if i+1 < len(games) {
		next, _ := games[i+1].(map[string]interface{})
		green, red = bgfGetInt(next, "scoreGreen"), bgfGetInt(next, "scoreRed")
	} else {
		if _, ok := data["finalGreen"]; !ok {
			return domain.WinnerUnfinished
		}
		green, red = bgfGetInt(data, "finalGreen"), bgfGetInt(data, "finalRed")
	}
	dGreen, dRed := green-bgfGetInt(cur, "scoreGreen"), red-bgfGetInt(cur, "scoreRed")
	switch {
	case dGreen > 0 && dRed == 0:
		return domain.WinnerPlayer1
	case dRed > 0 && dGreen == 0:
		return domain.WinnerPlayer2
	}
	return domain.WinnerUnfinished
}
