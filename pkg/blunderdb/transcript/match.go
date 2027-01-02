package transcript

import (
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// Parts is what a Transcription becomes once it leaves this package: a match, its
// games, its moves, and the Position each move was played from, unstored.
//
// Moves and Positions are keyed by game id and are index-aligned: Positions[g][i] is
// the position of Moves[g][i].
type Parts struct {
	Match     *domain.Match
	Games     []*domain.Game
	Moves     map[int64][]*domain.Move
	Positions map[int64][]domain.Position

	// Inconsistent is [Annotated.Inconsistent] of the Replay this build ran, kept so
	// a save can warn (ADR-0044) without a second Replay.
	Inconsistent bool

	// Verified[gameID][k] is [Action.Verified] of the Action Moves[gameID][k] was
	// made from. It is nil when the moves come from no Document. It changes
	// nothing else of the Parts: the Match is the same whoever wrote its Actions.
	Verified map[int64][]bool
}

// MatchParts returns the triplet ingest.RenderMAT takes, and that a save writes: the
// match, its games in order, and each game's moves keyed by game id.
//
// A game is one Game with its initial score, its winner and its points; every checker,
// dance, double, take and pass Action is one Move. A resignation is none of them: it
// leaves winner and points on the Game and adds no row to `move` (ADR-0045 §6).
//
// Positions are not in the triplet; take [Build], or read ActionInfo.Before at
// ActionInfo.GameIndex/MoveNumber.
func MatchParts(doc Document) (*domain.Match, []*domain.Game, map[int64][]*domain.Move) {
	p := Build(doc)
	return p.Match, p.Games, p.Moves
}

// Build derives everything a save and an export need from the document, in one Replay.
func Build(doc Document) Parts {
	ann := Replay(doc, 0)
	p := BuildPlayed(doc.Header, ann.Games, ann.Actions, ann.Inconsistent())
	p.SetVerified(doc.Actions, ann.Actions)
	return p
}

// SetVerified states [Parts.Verified] from the Actions the Parts were built
// from and what a walk of them derived, infos[i] describing actions[i].
func (p *Parts) SetVerified(actions []Action, infos []ActionInfo) {
	p.Verified = map[int64][]bool{}
	for _, info := range infos {
		if !makesMove(info) || info.GameIndex >= len(p.Games) || info.Index >= len(actions) {
			continue
		}
		id := p.Games[info.GameIndex].ID
		p.Verified[id] = append(p.Verified[id], actions[info.Index].Verified())
	}
}

// makesMove reports whether an Action is one Move of the Match: the rule
// [BuildPlayed] applies.
func makesMove(info ActionInfo) bool {
	if info.MoveNumber < 0 || info.GameIndex < 0 {
		return false
	}
	switch info.Kind {
	case KindChecker, KindDance, KindUnrecorded, KindDouble, KindTake, KindPass:
		return true
	}
	return false
}

// BuildPlayed derives the same Parts from what a walk of the Actions derived — a
// Replay's, or the ActionInfos a [Machine] returned one Apply at a time, whose
// first game may begin at a Start no Document can hold.
func BuildPlayed(h Header, played []GameInfo, actions []ActionInfo, inconsistent bool) Parts {
	video := h.VideoSource
	m := &domain.Match{
		Player1Name:  h.Player1,
		Player2Name:  h.Player2,
		Event:        h.Event,
		Location:     h.Location,
		Round:        h.Round,
		MatchLength:  int32(max(h.MatchLength, 0)),
		MatchDate:    h.Date,
		GameCount:    len(played),
		TournamentID: h.TournamentID,
		// Who typed the match in. It is the one field of domain.Match that has no
		// column: it exists to be written as the .mat's [Transcriber] header
		// (fonctionnel.md §5), and only a graph built here ever sets it.
		Transcriber: h.Transcriber,
		// Always stated, "" included: a draft that detached its video replaces
		// the Match's, and a nil source would keep it (ReplaceHeader).
		VideoSource: &video,
		// Written with the source, as one whole (ReplaceHeader).
		VideoURL:     nonEmpty(h.VideoURL),
		VideoStartMS: h.VideoStartMS,
		VideoEndMS:   h.VideoEndMS,
	}
	if L := h.MatchLength; L > 0 && len(played) > 0 && !played[0].Crawford {
		sc := played[0].InitialScore
		m.PostCrawford = sc[0] == L-1 || sc[1] == L-1
	}
	if h.MatchID != nil {
		m.ID = *h.MatchID
	}

	games := make([]*domain.Game, 0, len(played))
	for i, g := range played {
		games = append(games, &domain.Game{
			ID:           int64(i + 1),
			MatchID:      m.ID,
			GameNumber:   int32(g.Number),
			InitialScore: [2]int32{int32(g.InitialScore[0]), int32(g.InitialScore[1])},
			Winner:       domain.WinnerFromSide(g.Winner),
			PointsWon:    int32(g.PointsWon),
		})
	}

	moves := map[int64][]*domain.Move{}
	positions := map[int64][]domain.Position{}
	for _, info := range actions {
		if info.MoveNumber < 0 || info.GameIndex < 0 || info.GameIndex >= len(games) {
			continue
		}
		gameID := games[info.GameIndex].ID
		mv := &domain.Move{
			GameID:     gameID,
			MoveNumber: info.MoveNumber,
			Player:     sideToXG(info.Side),
			DecisionMS: info.DecisionMS,
			TickMS:     info.TickMS,
		}
		switch info.Kind {
		// A play that was not recorded is a Move like any other: the roll is known,
		// and its notation is the "???" the file used, which is what an export must
		// give back. Inventing a play for it, or blanking the cell into a dance,
		// would put in the file something nobody did.
		case KindChecker, KindDance, KindUnrecorded:
			mv.MoveType = "checker"
			mv.Dice = [2]int32{int32(info.Before.Dice[0]), int32(info.Before.Dice[1])}
			mv.CheckerMove = info.Notation
			mv.CubeDecisionMS = info.CubeDecisionMS
			mv.RollTickMS = info.RollTickMS
		case KindDouble:
			mv.MoveType, mv.CubeAction = "cube", "Double"
		case KindTake:
			mv.MoveType, mv.CubeAction = "cube", "Take"
		case KindPass:
			mv.MoveType, mv.CubeAction = "cube", "Pass"
		default:
			continue
		}
		moves[gameID] = append(moves[gameID], mv)
		positions[gameID] = append(positions[gameID], info.Before)
	}
	for _, g := range games {
		g.MoveCount = len(moves[g.ID])
	}

	return Parts{Match: m, Games: games, Moves: moves, Positions: positions, Inconsistent: inconsistent}
}

// sideToXG converts a Transcription's side (0 = player 1) into the encoding
// domain.Move carries, which is XG's: +1 for player 1, -1 for player 2.
func sideToXG(side int) int32 {
	if side == domain.Black {
		return 1
	}
	return -1
}

// nonEmpty is s, nil when it is "".
func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
