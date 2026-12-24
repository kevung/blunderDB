package ingest

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kevung/bgfparser"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cubeless"
)

// Pure BGBlitz (.bgf) → domain mappers. BGF data arrives as untyped
// map[string]interface{} trees, read through the bgfGet* accessors below.

func bgfPlayerToBlunderDB(bgfPlayer int) int {
	if bgfPlayer == -1 {
		return 0 // Green = Player 1
	}
	return 1 // Red = Player 2
}

func bgfGetString(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func bgfGetInt(m map[string]interface{}, key string) int {
	if v, ok := m[key]; ok {
		return bgfToInt(v)
	}
	return 0
}

func bgfGetFloat(m map[string]interface{}, key string) float64 {
	if v, ok := m[key]; ok {
		return bgfToFloat(v)
	}
	return 0.0
}

func bgfGetBool(m map[string]interface{}, key string) bool {
	if v, ok := m[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}

func bgfGetMap(m map[string]interface{}, key string) map[string]interface{} {
	if v, ok := m[key]; ok {
		if sub, ok := v.(map[string]interface{}); ok {
			return sub
		}
	}
	return nil
}

func bgfGetIntArray(m map[string]interface{}, key string) [4]int {
	var result [4]int
	for i := range result {
		result[i] = -1
	}
	if v, ok := m[key]; ok {
		if arr, ok := v.([]interface{}); ok {
			for i := 0; i < 4 && i < len(arr); i++ {
				result[i] = bgfToInt(arr[i])
			}
		}
	}
	return result
}

func bgfToInt(v interface{}) int {
	switch val := v.(type) {
	case float64:
		return int(val)
	case int:
		return val
	case int64:
		return int(val)
	case string:
		n, _ := strconv.Atoi(val)
		return n
	}
	return 0
}

func bgfToFloat(v interface{}) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case int:
		return float64(val)
	case int64:
		return float64(val)
	case string:
		f, _ := strconv.ParseFloat(val, 64)
		return f
	}
	return 0.0
}

// bgfInitBoardFromGame extracts the initial board position from a BGF game.
func bgfInitBoardFromGame(gameData map[string]interface{}) [28]int {
	var board [28]int
	std := [28]int{2, 0, 0, 0, 0, -5, 0, -3, 0, 0, 0, 5, -5, 0, 0, 0, 3, 0, 5, 0, 0, 0, 0, -2, 0, 0, 0, 0}

	initial, ok := gameData["initial"].(map[string]interface{})
	if !ok {
		return std
	}
	points, ok := initial["points"].([]interface{})
	if !ok || len(points) < 28 {
		return std
	}
	for i := 0; i < 28 && i < len(points); i++ {
		board[i] = bgfToInt(points[i])
	}
	return board
}

// bgfApplyCheckerMove updates the board state after a BGF checker move. BGF
// from/to are 1-based from the active player's perspective (25=bar, 0=off);
// board state is 0-based from Green's perspective.
func bgfApplyCheckerMove(boardState *[28]int, moveData map[string]interface{}, player int) {
	fromArr := bgfGetIntArray(moveData, "from")
	toArr := bgfGetIntArray(moveData, "to")

	for i := 0; i < 4; i++ {
		from := fromArr[i]
		to := toArr[i]
		if from == -1 {
			break
		}

		// from/to come from an untrusted .bgf file. Compute the board indices
		// and skip the whole sub-move if either falls outside the 28-point
		// board, so a malformed file can't panic. Legal BGF values (0..25)
		// always map in range, so valid imports are unaffected.
		if player == -1 {
			fromIdx := 24
			if from != 25 {
				fromIdx = 24 - from
			}
			toIdx := 26 // bear-off slot used when to == 0
			if to != 0 {
				toIdx = 24 - to
			}
			if fromIdx < 0 || fromIdx >= 28 || toIdx < 0 || toIdx >= 28 {
				continue
			}
			boardState[fromIdx]--
			if to == 0 {
				boardState[26]++
			} else {
				if boardState[toIdx] < 0 {
					boardState[25] += boardState[toIdx]
					boardState[toIdx] = 0
				}
				boardState[toIdx]++
			}
		} else {
			fromIdx := 25
			if from != 25 {
				fromIdx = from - 1
			}
			toIdx := 27 // bear-off slot used when to == 0
			if to != 0 {
				toIdx = to - 1
			}
			if fromIdx < 0 || fromIdx >= 28 || toIdx < 0 || toIdx >= 28 {
				continue
			}
			boardState[fromIdx]++
			if to == 0 {
				boardState[27]--
			} else {
				if boardState[toIdx] > 0 {
					boardState[24] += boardState[toIdx]
					boardState[toIdx] = 0
				}
				boardState[toIdx]--
			}
		}
	}
}

// bgfRules are the optional rules a BGF session was played under. Jacoby and
// beaver are stated once for the whole match ("useJacoby"/"useBeaver" at the
// top of the file); crawford is stated per game ("isCrawford"), and the three
// travel together so a position builder is handed the rules in one argument.
type bgfRules struct{ jacoby, beaver, crawford bool }

// createPositionFromBGF builds a domain.Position from BGF board state.
//
// rules.crawford is the game's own "isCrawford", so it goes into the away
// score: a post-Crawford game gets the 0 sentinel rather than the ambiguous 1
// (see domain.AwayScoresWithCrawford).
func createPositionFromBGF(boardState [28]int, gameData map[string]interface{}, matchLen, cubeValue, cubeOwner int, rules bgfRules) (*domain.Position, error) {
	scoreGreen := bgfGetInt(gameData, "scoreGreen")
	scoreRed := bgfGetInt(gameData, "scoreRed")

	pos := &domain.Position{
		PlayerOnRoll: 0,
		DecisionType: domain.CheckerAction,
		Score:        domain.AwayScoresWithCrawford(matchLen, scoreGreen, scoreRed, rules.crawford),
		Cube: domain.Cube{
			Value: domain.CubeExponent(cubeValue),
			Owner: cubeOwner,
		},
		Dice: [2]int{0, 0},
	}

	for i := 0; i < 26; i++ {
		pos.Board.Points[i] = domain.Point{Checkers: 0, Color: -1}
	}

	// BGF index i → blunderDB point (24-i); positive=Green (color 0), negative=Red (color 1).
	for i := 0; i < 24; i++ {
		count := boardState[i]
		blunderDBPoint := 24 - i
		if count > 0 {
			pos.Board.Points[blunderDBPoint] = domain.Point{Checkers: count, Color: 0}
		} else if count < 0 {
			pos.Board.Points[blunderDBPoint] = domain.Point{Checkers: -count, Color: 1}
		}
	}

	// Green's bar (index 24) → blunderDB 25; Red's bar (index 25) → blunderDB 0.
	if boardState[24] > 0 {
		pos.Board.Points[25] = domain.Point{Checkers: boardState[24], Color: 0}
	}
	if boardState[25] < 0 {
		pos.Board.Points[0] = domain.Point{Checkers: -boardState[25], Color: 1}
	} else if boardState[25] > 0 {
		pos.Board.Points[0] = domain.Point{Checkers: boardState[25], Color: 1}
	}

	if err := pos.Board.RecomputeBearoff(); err != nil {
		return nil, wrapInvalid(err)
	}

	// Jacoby and beaver only mean anything in money play, which is where
	// domain.DecodeXGID reads them from an XGID too (field 7 is the Crawford
	// flag at a match score and carries no rule information). They are columns
	// of the position, never part of its identity — ADR-0028.
	if matchLen == 0 {
		if rules.jacoby {
			pos.HasJacoby = 1
		}
		if rules.beaver {
			pos.HasBeaver = 1
		}
	}
	// rules.crawford has no field of its own on domain.Position: the Crawford
	// game is said by the score (a player 1-away, the game not yet post-
	// Crawford), which is what every consumer reads.
	_ = rules.crawford
	return pos, nil
}

// bgfFormatSubmoves renders a from/to array (1-based player perspective, 25=bar,
// 0=off) as standard notation, used for both played moves and analysis moves.
func bgfFormatSubmoves(fromArr, toArr [4]int) string {
	if fromArr[0] == -1 {
		return ""
	}
	type submove struct{ from, to int }
	moves := make([]submove, 0, 4)
	for i := 0; i < 4; i++ {
		if fromArr[i] == -1 {
			break
		}
		moves = append(moves, submove{fromArr[i], toArr[i]})
	}
	if len(moves) == 0 {
		return ""
	}
	sort.Slice(moves, func(i, j int) bool { return moves[i].from > moves[j].from })

	var parts []string
	i := 0
	for i < len(moves) {
		count := 1
		for i+count < len(moves) && moves[i+count].from == moves[i].from && moves[i+count].to == moves[i].to {
			count++
		}
		fromStr := fmt.Sprintf("%d", moves[i].from)
		if moves[i].from == 25 {
			fromStr = "bar"
		}
		toStr := fmt.Sprintf("%d", moves[i].to)
		if moves[i].to == 0 {
			toStr = "off"
		}
		if count > 1 {
			parts = append(parts, fmt.Sprintf("%s/%s(%d)", fromStr, toStr, count))
		} else {
			parts = append(parts, fmt.Sprintf("%s/%s", fromStr, toStr))
		}
		i += count
	}
	return strings.Join(parts, " ")
}

// bgfConvertMoveToString converts a played BGF move to notation.
func bgfConvertMoveToString(moveData map[string]interface{}) string {
	return bgfFormatSubmoves(bgfGetIntArray(moveData, "from"), bgfGetIntArray(moveData, "to"))
}

// bgfConvertAnalysisMoveToString converts an analysis-entry move to notation.
func bgfConvertAnalysisMoveToString(moveInfo map[string]interface{}) string {
	return bgfFormatSubmoves(bgfGetIntArray(moveInfo, "from"), bgfGetIntArray(moveInfo, "to"))
}

// translateBGFAnalysisDepth converts a BGF ply level to a label.
func translateBGFAnalysisDepth(ply int) string {
	if ply > 0 {
		return fmt.Sprintf("%d-ply", ply)
	}
	return "0-ply"
}

// bgfEquityValue returns the EMG equity when present, else the raw equity.
func bgfEquityValue(eq map[string]interface{}) float64 {
	if bgfGetBool(eq, "hasEMG") {
		return bgfGetFloat(eq, "emg")
	}
	return bgfGetFloat(eq, "equity")
}

// buildBGFCheckerAnalysis converts a BGF moveAnalysis array into a checker
// PositionAnalysis fragment.
func buildBGFCheckerAnalysis(moveAnalysis []interface{}, playedMoveStr string) *domain.PositionAnalysis {
	if len(moveAnalysis) == 0 {
		return nil
	}

	posAnalysis := &domain.PositionAnalysis{
		AnalysisType:          "CheckerMove",
		AnalysisEngineVersion: "BGBlitz",
		CreationDate:          time.Now(),
		LastModifiedDate:      time.Now(),
	}

	checkerMoves := make([]domain.CheckerMove, 0, len(moveAnalysis))
	var bestEquity float64
	for i, maRaw := range moveAnalysis {
		maData, ok := maRaw.(map[string]interface{})
		if !ok {
			continue
		}
		eq := bgfGetMap(maData, "eq")
		if eq == nil {
			continue
		}
		ply := bgfGetInt(maData, "ply")
		equity := bgfEquityValue(eq)
		if i == 0 {
			bestEquity = equity
		}

		moveStr := ""
		if moveInfo := bgfGetMap(maData, "move"); moveInfo != nil {
			moveStr = bgfConvertAnalysisMoveToString(moveInfo)
		}

		var equityError *float64
		if i > 0 {
			diff := bestEquity - equity
			equityError = &diff
		}

		checkerMoves = append(checkerMoves, domain.CheckerMove{
			Index:                    i,
			AnalysisDepth:            translateBGFAnalysisDepth(ply),
			AnalysisEngine:           "BGBlitz",
			Move:                     moveStr,
			Equity:                   equity,
			EquityError:              equityError,
			PlayerWinChance:          bgfGetFloat(eq, "myWins") * 100.0,
			PlayerGammonChance:       bgfGetFloat(eq, "myGammon") * 100.0,
			PlayerBackgammonChance:   bgfGetFloat(eq, "myBackGammon") * 100.0,
			OpponentWinChance:        bgfGetFloat(eq, "oppWins") * 100.0,
			OpponentGammonChance:     bgfGetFloat(eq, "oppGammon") * 100.0,
			OpponentBackgammonChance: bgfGetFloat(eq, "oppBackGammon") * 100.0,
		})
	}

	posAnalysis.CheckerAnalysis = &domain.CheckerAnalysis{Moves: checkerMoves}
	if playedMoveStr != "" {
		posAnalysis.PlayedMoves = []string{playedMoveStr}
	}
	return posAnalysis
}

// bgfSwing is what winning rather than losing the cube of pos is worth to the
// player on roll, in match winning chances under BGBlitz's own table, which a
// file never carries: it is read off the one value stated both ways, the
// cubeless chance and its normalised equity emg, against cash, the chance after
// a pass. Where the two sit on the cash the ratio vanishes and blunderDB's
// table answers; 0 says no table does.
func bgfSwing(chance, emg, cash float64, pos *domain.Position) float64 {
	const readable = 1e-4 // the file rounds at the eighth decimal
	if math.Abs(1-emg) > readable {
		if swing := 2 * (cash - chance) / (1 - emg); swing > 0 && swing <= 1 {
			return swing
		}
	}
	swing, _ := cubeless.Swing(pos, nil)
	return swing
}

// bgfCubeParams maps a BGF equity + cubeDecision pair, the player on roll's at
// pos, to cubeAnalysisParams. At a match score every value of cubeDecision is a
// match winning chance, normalised here so that ±1 is the current cube
// (ADR-0019); emg already is one, of the cubeless value. ok is false when the
// score gives the cube no worth to normalise by.
func bgfCubeParams(equity, cubeDecision map[string]interface{}, pos *domain.Position) (p cubeAnalysisParams, ok bool) {
	cubelessND := bgfGetFloat(cubeDecision, "eqCubeLess")
	nd, dt, dp := bgfGetFloat(cubeDecision, "eqNoDouble"), bgfGetFloat(cubeDecision, "eqDoubleTake"), bgfGetFloat(cubeDecision, "eqDoublePass")
	if bgfGetBool(equity, "useMatchEquity") {
		emg := 1.0
		if bgfGetBool(equity, "hasEMG") {
			emg = bgfGetFloat(equity, "emg")
		}
		cash := dp
		swing := bgfSwing(cubelessND, emg, cash, pos)
		if swing <= 0 {
			return cubeAnalysisParams{}, false
		}
		norm := func(chance float64) float64 { return 1 - 2*(cash-chance)/swing }
		cubelessND, nd, dt, dp = norm(cubelessND), norm(nd), norm(dt), 1
	}
	return cubeAnalysisParams{
		Depth:                     "2-ply",
		Engine:                    "BGBlitz",
		PlayerWinChances:          bgfGetFloat(equity, "myWins") * 100.0,
		PlayerGammonChances:       bgfGetFloat(equity, "myGammon") * 100.0,
		PlayerBackgammonChances:   bgfGetFloat(equity, "myBackGammon") * 100.0,
		OpponentWinChances:        bgfGetFloat(equity, "oppWins") * 100.0,
		OpponentGammonChances:     bgfGetFloat(equity, "oppGammon") * 100.0,
		OpponentBackgammonChances: bgfGetFloat(equity, "oppBackGammon") * 100.0,
		CubelessNoDoubleEquity:    cubelessND,
		CubefulNoDoubleEquity:     nd,
		CubefulDoubleTakeEquity:   dt,
		CubefulDoublePassEquity:   dp,
	}, true
}

// buildBGFCubeAnalysis builds a DoublingCube fragment for a cube decision,
// overriding the best action from BGF's stateOnMove/stateOther when available.
func buildBGFCubeAnalysis(equity, cubeDecision map[string]interface{}, playedCubeAction string, pos *domain.Position) *domain.PositionAnalysis {
	params, ok := bgfCubeParams(equity, cubeDecision, pos)
	if !ok {
		return nil
	}
	cube := buildDoublingCubeAnalysis(params)

	stateOnMove := bgfGetString(cubeDecision, "stateOnMove")
	stateOther := bgfGetString(cubeDecision, "stateOther")
	if stateOnMove == "DOUBLE" || stateOnMove == "REDOUBLE" {
		if stateOther == "ACCEPT" {
			cube.BestCubeAction = "Double, Take"
		} else if stateOther == "REJECT" {
			cube.BestCubeAction = "Double, Pass"
		}
	} else if stateOnMove == "TO_GOOD" {
		if stateOther == "ACCEPT" {
			cube.BestCubeAction = "Too good to double, take"
		} else {
			cube.BestCubeAction = "Too good to double, pass"
		}
	} else if stateOnMove == "NO_DOUBLE" {
		cube.BestCubeAction = "No Double"
	}

	posAnalysis := &domain.PositionAnalysis{
		AnalysisType:          "DoublingCube",
		AnalysisEngineVersion: "BGBlitz",
		DoublingCubeAnalysis:  &cube,
		CreationDate:          time.Now(),
		LastModifiedDate:      time.Now(),
	}
	if playedCubeAction != "" {
		posAnalysis.PlayedCubeActions = []string{playedCubeAction}
	}
	return posAnalysis
}

// buildBGFCubeForChecker builds a cube fragment to attach to a checker position
// (AnalysisType "CheckerMove"), with no best-action override or played action.
func buildBGFCubeForChecker(equity, cubeDecision map[string]interface{}, pos *domain.Position) *domain.PositionAnalysis {
	params, ok := bgfCubeParams(equity, cubeDecision, pos)
	if !ok {
		return nil
	}
	cube := buildDoublingCubeAnalysis(params)
	return &domain.PositionAnalysis{
		AnalysisType:          "CheckerMove",
		AnalysisEngineVersion: "BGBlitz",
		DoublingCubeAnalysis:  &cube,
		CreationDate:          time.Now(),
		LastModifiedDate:      time.Now(),
	}
}

// --- BGBlitz single-position text (.txt) ---

// convertBGFTextPosition converts a bgfparser.Position (parsed from a BGBlitz
// text export) into a domain.Position. Lifted from
// database.convertBGFTextPosition.
func convertBGFTextPosition(bgfPos *bgfparser.Position) *domain.Position {
	pos := &domain.Position{
		PlayerOnRoll: 0,
		DecisionType: domain.CheckerAction,
	}

	for i := 0; i < 26; i++ {
		pos.Board.Points[i] = domain.Point{Checkers: 0, Color: -1}
	}

	// Points 1-24: positive=X (Green, color 0), negative=O (Red, color 1).
	for i := 1; i <= 24; i++ {
		count := bgfPos.Board[i]
		if count > 0 {
			pos.Board.Points[i] = domain.Point{Checkers: count, Color: 0}
		} else if count < 0 {
			pos.Board.Points[i] = domain.Point{Checkers: -count, Color: 1}
		}
	}

	if bgfPos.OnBar != nil {
		if xBar, ok := bgfPos.OnBar["X"]; ok && xBar > 0 {
			pos.Board.Points[25] = domain.Point{Checkers: xBar, Color: 0}
		}
		if oBar, ok := bgfPos.OnBar["O"]; ok && oBar > 0 {
			pos.Board.Points[0] = domain.Point{Checkers: oBar, Color: 1}
		}
	}

	player1Total := 0
	player2Total := 0
	for i := 0; i < 26; i++ {
		if pos.Board.Points[i].Color == 0 {
			player1Total += pos.Board.Points[i].Checkers
		} else if pos.Board.Points[i].Color == 1 {
			player2Total += pos.Board.Points[i].Checkers
		}
	}
	pos.Board.Bearoff = [2]int{15 - player1Total, 15 - player2Total}

	if bgfPos.OnRoll == "O" {
		pos.PlayerOnRoll = 1
	} else {
		pos.PlayerOnRoll = 0
	}

	pos.Dice = [2]int{bgfPos.Dice[0], bgfPos.Dice[1]}

	cubeExponent := 0
	if bgfPos.CubeValue > 0 {
		for v := bgfPos.CubeValue; v > 1; v >>= 1 {
			cubeExponent++
		}
	}
	pos.Cube.Value = cubeExponent
	switch bgfPos.CubeOwner {
	case "X":
		pos.Cube.Owner = 0
	case "O":
		pos.Cube.Owner = 1
	default:
		pos.Cube.Owner = -1
	}

	if bgfPos.MatchLength > 0 {
		// bgfparser reads the scores and never field 7 of the XGID the file
		// carries, which is where BGBlitz states the Crawford rule (its gnubg
		// Match-ID says the same). Read it the way DecodeXGID does, so a
		// post-Crawford position gets the 0 sentinel rather than the ambiguous 1
		// (CONTEXT.md, « Away score »). A file without an XGID, or one whose
		// field 7 states nothing, keeps the 1.
		crawford, stated := domain.XGIDCrawfordGame(bgfPos.XGID)
		pos.Score = domain.AwayScoresWithCrawford(bgfPos.MatchLength, bgfPos.ScoreX, bgfPos.ScoreO, crawford || !stated)
	} else {
		pos.Score = [2]int{-1, -1}
	}

	if len(bgfPos.CubeDecisions) > 0 && len(bgfPos.Evaluations) == 0 {
		pos.DecisionType = domain.CubeAction
		pos.Dice = [2]int{0, 0}
	}

	return pos
}

// classifyBGFCubeAction classifies a (possibly multilingual) cube action string
// into "nodbl", "take", "pass" or "unknown". Lifted from database.
func classifyBGFCubeAction(action string) string {
	action = strings.ToLower(strings.TrimSpace(action))

	noDoublePatterns := []string{
		"no double", "no redouble",
		"pas de double", "pas de redouble",
		"kein doppel", "kein redoppel",
		"ダブルせず",
	}
	for _, p := range noDoublePatterns {
		if strings.Contains(action, p) {
			return "nodbl"
		}
	}

	takePatterns := []string{
		"take", "accept",
		"prendre", "accepter",
		"annehmen",
		"受ける",
	}
	for _, p := range takePatterns {
		if strings.Contains(action, p) {
			return "take"
		}
	}

	passPatterns := []string{
		"pass", "reject", "decline",
		"refuser",
		"ablehnen",
		"降りる",
	}
	for _, p := range passPatterns {
		if strings.Contains(action, p) {
			return "pass"
		}
	}

	if !strings.Contains(action, "/") {
		return "nodbl"
	}
	return "unknown"
}

// buildBGFTextCheckerAnalysis builds a checker PositionAnalysis fragment from a
// BGBlitz text position's evaluations.
func buildBGFTextCheckerAnalysis(bgfPos *bgfparser.Position) *domain.PositionAnalysis {
	if len(bgfPos.Evaluations) == 0 {
		return nil
	}
	posAnalysis := &domain.PositionAnalysis{
		XGID:                  bgfPos.XGID,
		Player1:               bgfPos.PlayerX,
		Player2:               bgfPos.PlayerO,
		AnalysisType:          "CheckerMove",
		AnalysisEngineVersion: "BGBlitz",
		CreationDate:          time.Now(),
		LastModifiedDate:      time.Now(),
	}
	moves := make([]domain.CheckerMove, 0, len(bgfPos.Evaluations))
	for i, eval := range bgfPos.Evaluations {
		var equityError *float64
		if i > 0 {
			diff := bgfPos.Evaluations[0].Equity - eval.Equity
			equityError = &diff
		}
		moves = append(moves, domain.CheckerMove{
			Index:                    i,
			AnalysisDepth:            "2-ply",
			AnalysisEngine:           "BGBlitz",
			Move:                     eval.Move,
			Equity:                   eval.Equity,
			EquityError:              equityError,
			PlayerWinChance:          eval.Win * 100.0,
			PlayerGammonChance:       eval.WinG * 100.0,
			PlayerBackgammonChance:   eval.WinBG * 100.0,
			OpponentWinChance:        (1.0 - eval.Win) * 100.0,
			OpponentGammonChance:     eval.LoseG * 100.0,
			OpponentBackgammonChance: eval.LoseBG * 100.0,
		})
	}
	posAnalysis.CheckerAnalysis = &domain.CheckerAnalysis{Moves: moves}
	return posAnalysis
}

var (
	bgfTextChancesRow = regexp.MustCompile(`^\s*(\S.*?)\s+(\d+[.,]\d+)\s+(\d+[.,]\d+)\s+(\d+[.,]\d+)\s*$`)
	bgfTextNumber     = regexp.MustCompile(`[-+]?\d+[.,]\d+`)
)

// bgfTextChances reads the two rows of chances (wins, gammons, backgammons, in
// percent) BGBlitz prints above the cubeless equity of a cube decision, which
// the parser leaves: the player on roll's first. The equity tells which row is
// theirs, whatever the language; ok is false when neither row makes it.
func bgfTextChances(content string) (own, other [3]float64, ok bool) {
	number := func(s string) float64 {
		v, _ := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
		return v
	}
	type row struct {
		name    string
		chances [3]float64
	}
	var rows []row
	for _, line := range strings.Split(content, "\n") {
		if m := bgfTextChancesRow.FindStringSubmatch(strings.TrimRight(line, "\r")); m != nil {
			rows = append(rows, row{m[1], [3]float64{number(m[2]), number(m[3]), number(m[4])}})
			continue
		}
		stated := bgfTextNumber.FindString(line)
		if len(rows) != 2 || stated == "" {
			rows = nil
			continue
		}
		makes := func(a, b [3]float64) bool {
			money := (a[0] - b[0] + a[1] - b[1] + a[2] - b[2]) / 100
			return math.Abs(a[0]+b[0]-100) < 0.15 && math.Abs(money-number(stated)) < 0.005
		}
		a, b := rows[0], rows[1]
		first, second := makes(a.chances, b.chances), makes(b.chances, a.chances)
		switch {
		case first && (!second || strings.Contains(line, a.name)):
			return a.chances, b.chances, true
		case second:
			return b.chances, a.chances, true
		}
		return own, other, false
	}
	return own, other, false
}

// buildBGFTextCubeAnalysis builds a DoublingCube PositionAnalysis fragment from
// a BGBlitz text position's cube decisions; pos is the position, content the
// text it was read from.
func buildBGFTextCubeAnalysis(bgfPos *bgfparser.Position, pos *domain.Position, content string) *domain.PositionAnalysis {
	if len(bgfPos.CubeDecisions) == 0 {
		return nil
	}

	var noDouble, doubleTake, doublePass *bgfparser.CubeDecision
	for i := range bgfPos.CubeDecisions {
		cd := &bgfPos.CubeDecisions[i]
		switch classifyBGFCubeAction(cd.Action) {
		case "nodbl":
			noDouble = cd
		case "take":
			doubleTake = cd
		case "pass":
			doublePass = cd
		}
	}

	cubefulNoDouble := 0.0
	cubefulDoubleTake := 0.0
	cubefulDoublePass := 1.0
	if noDouble != nil {
		cubefulNoDouble = noDouble.EMG
	}
	if doubleTake != nil {
		cubefulDoubleTake = doubleTake.EMG
	}
	if doublePass != nil {
		cubefulDoublePass = doublePass.EMG
	}

	cube := buildDoublingCubeAnalysis(cubeAnalysisParams{
		Depth:                   "2-ply",
		Engine:                  "BGBlitz",
		CubefulNoDoubleEquity:   cubefulNoDouble,
		CubefulDoubleTakeEquity: cubefulDoubleTake,
		CubefulDoublePassEquity: cubefulDoublePass,
	})
	if own, other, ok := bgfTextChances(content); ok {
		cube.PlayerWinChances, cube.PlayerGammonChances, cube.PlayerBackgammonChances = own[0], own[1], own[2]
		cube.OpponentWinChances, cube.OpponentGammonChances, cube.OpponentBackgammonChances = other[0], other[1], other[2]
	}
	// The text prints a money equity whatever the score. At money it stands as
	// it is, its double being twice it, where the parser knows the language; at
	// a score the chances make both, and without them neither is known.
	if pos.IsMoney() && bgfPos.CubelessEquity != 0 {
		cube.CubelessNoDoubleEquity, cube.CubelessDoubleEquity = bgfPos.CubelessEquity, 2*bgfPos.CubelessEquity
	} else if nd, double, ok := cubeless.Of(&cube, pos, nil); ok {
		cube.CubelessNoDoubleEquity, cube.CubelessDoubleEquity = nd, double
	}

	return &domain.PositionAnalysis{
		XGID:                  bgfPos.XGID,
		Player1:               bgfPos.PlayerX,
		Player2:               bgfPos.PlayerO,
		AnalysisType:          "DoublingCube",
		AnalysisEngineVersion: "BGBlitz",
		DoublingCubeAnalysis:  &cube,
		CreationDate:          time.Now(),
		LastModifiedDate:      time.Now(),
	}
}
