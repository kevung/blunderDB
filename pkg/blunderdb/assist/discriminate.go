package assist

import (
	"math"
	"slices"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// Thresholds in natural log units, set on the eight matches of the campaign. They
// belong to version 0 of the checker reader.
const (
	// sureMargin is the lead over the next explanation that makes a play sure.
	sureMargin = 6
	// fitGap is how far below the reading's ceiling a board may fall and still be
	// what the picture shows.
	fitGap = 22.6
	// answerGap is fitGap for the opponent's answer: what nine pictures at rest
	// out of ten keep under. A missed answer costs one more window, a false one
	// ends the reading on a play that may have been taken back.
	answerGap = 10
)

// Doubt is how sure a Verdict is.
type Doubt string

const (
	// Sure is a play the picture shows without a rival.
	Sure Doubt = "sure"
	// Check is a play, or no play at all, for the user to look at.
	Check Doubt = "check"
)

// Why a Verdict is not sure.
const (
	// ReasonClose: another play, or the play half made, explains the picture nearly as well.
	ReasonClose = "close"
	// ReasonUnsettled: the board changed after the play was read, and not into an
	// answer of the opponent.
	ReasonUnsettled = "unsettled"
	// ReasonNotFound: the board could not be found in a picture taken after the play was read.
	ReasonNotFound = "notFound"
	// ReasonNoPlay: no legal play of the roll explains what was seen.
	ReasonNoPlay = "noPlay"
)

// Verdict is the play the readings show.
type Verdict struct {
	// Index is the play's place in the list [Discriminate] read, -1 when no play
	// explains the pictures. It says nothing outside this package: a caller with a
	// list of its own finds the play by its Steps.
	Index int `json:"-"`
	// Steps are the play's, as transcript.Candidates spells them whatever the order
	// of the dice; empty when no play explains the pictures.
	Steps  []domain.CheckerStep `json:"steps"`
	State  Doubt                `json:"state"`
	Reason string               `json:"reason,omitempty"`
	// MS is the instant of the last picture showing the play.
	MS int64 `json:"ms"`
	// Answered: the same next play of the game was seen twice on top of this one;
	// later pictures say nothing more about it.
	Answered bool `json:"answered"`
}

// Discriminate says which legal play of pos's roll the readings show, taken in
// the order of the video from the roll on. Nothing but the pictures and the
// rules decides. The last play seen at rest wins: a player may try one, take it
// back and play another. A head over a point can pass for the next play of the
// game, so that play ends the reading only when a second picture shows the same one.
// After the first, pictures less clear than it are left out, however many: a play
// taken back on such pictures alone still reads sure.
func Discriminate(pos domain.Position, readings []Reading, v View) (Verdict, error) {
	// One play has two spellings, one for each order of the dice.
	pos.Dice = transcript.CandidateDice(pos.Dice)
	none := Verdict{Index: -1, State: Check, Reason: ReasonNoPlay}
	plays := domain.LegalMoves(&pos)
	if len(plays) == 0 {
		return none, nil
	}
	unfinished := unfinishedBoards(pos, plays)
	out := none
	// wasSure: the play kept in out was sure when it was last read. An answer gives
	// that certainty back after an unsettled picture, it never creates it; and a play
	// read narrowly does not hold against another one read clearly.
	wasSure := false
	// answers are the next plays the last clear picture of one may show, none once it
	// is forgotten. While there are some, only a picture as clear counts, for them or
	// against them.
	var answers []domain.Board
	var replies []domain.Board
	for _, r := range readings {
		if r.NotFound {
			// The play may have been taken back on what could not be read.
			if out.State == Sure {
				out.State, out.Reason = Check, ReasonNotFound
			}
			continue
		}
		if err := r.check(); err != nil {
			return none, err
		}
		play, score, second := bestPlay(plays, r, v)
		before := r.score(&pos.Board, v)
		rival := max(second, highestScore(unfinished, r, v), before)
		if out.Index >= 0 {
			reply := highestScore(replies, r, v)
			if reply >= r.ceiling()-answerGap && reply-max(score, rival) >= sureMargin {
				if wasSure {
					out.State, out.Reason = Sure, ""
				}
				shown := boardsFrom(replies, max(r.ceiling()-answerGap, max(score, rival)+sureMargin), r, v)
				if slices.ContainsFunc(shown, func(b domain.Board) bool { return slices.Contains(answers, b) }) {
					out.Answered = true
					break
				}
				answers = shown
				continue
			}
			if len(answers) > 0 {
				if turn := max(score, before); turn < r.ceiling()-answerGap || turn-reply < sureMargin {
					continue
				}
				answers = nil
			}
			if play != out.Index && wasSure {
				rival = max(rival, reply)
			}
		}
		if before > score && before >= r.ceiling()-fitGap {
			// Not played yet, or taken back.
			out, wasSure = none, false
			continue
		}
		if score < r.ceiling()-fitGap || rival > score {
			if out.Index >= 0 {
				out.State, out.Reason = Check, ReasonUnsettled
			}
			continue
		}
		next := Verdict{Index: play, Steps: plays[play].Steps, State: Sure, MS: r.MS}
		if score-rival < sureMargin {
			next.State, next.Reason = Check, ReasonClose
		}
		if play != out.Index {
			replies = nextBoards(plays[play].Result, pos.PlayerOnRoll)
		}
		out, wasSure = next, next.State == Sure
	}
	return out, nil
}

// bestPlay is the play whose board scores highest, with that score and the
// highest among the others.
func bestPlay(plays []domain.LegalPlay, r Reading, v View) (at int, score, second float64) {
	score, second = math.Inf(-1), math.Inf(-1)
	for i := range plays {
		switch s := r.score(&plays[i].Result.Board, v); {
		case s > score:
			at, score, second = i, s, score
		case s > second:
			second = s
		}
	}
	return at, score, second
}

func highestScore(boards []domain.Board, r Reading, v View) float64 {
	top := math.Inf(-1)
	for i := range boards {
		top = max(top, r.score(&boards[i], v))
	}
	return top
}

// boardsFrom are the boards that score at least floor.
func boardsFrom(boards []domain.Board, floor float64, r Reading, v View) []domain.Board {
	var out []domain.Board
	for i := range boards {
		if r.score(&boards[i], v) >= floor {
			out = append(out, boards[i])
		}
	}
	return out
}

// unfinishedBoards are the boards a player leaves while making one of plays:
// a picture taken then must not read as the nearest complete play.
func unfinishedBoards(pos domain.Position, plays []domain.LegalPlay) []domain.Board {
	seen := map[[26]domain.Point]bool{pos.Board.Points: true}
	for _, p := range plays {
		seen[p.Result.Board.Points] = true
	}
	var out []domain.Board
	add := func(steps []domain.CheckerStep) {
		b := pos.Board
		for _, s := range steps {
			next, ok := moveChecker(b, pos.PlayerOnRoll, s)
			if !ok {
				return
			}
			b = next
			if !seen[b.Points] {
				seen[b.Points] = true
				out = append(out, b)
			}
		}
	}
	for _, p := range plays {
		add(p.Steps)
		for _, s := range p.Steps[min(1, len(p.Steps)):] {
			add([]domain.CheckerStep{s})
		}
	}
	return out
}

// moveChecker makes one step of side on b; ok is false when it cannot be made there.
func moveChecker(b domain.Board, side int, s domain.CheckerStep) (domain.Board, bool) {
	from := &b.Points[s.From]
	if from.Checkers == 0 || from.Color != side {
		return b, false
	}
	if from.Checkers--; from.Checkers == 0 {
		from.Color = domain.None
	}
	if s.To < 1 || s.To > bands {
		b.Bearoff[side]++
		return b, true
	}
	to := &b.Points[s.To]
	if to.Checkers > 0 && to.Color != side {
		if to.Checkers > 1 {
			return b, false
		}
		bar := &b.Points[0]
		if side == domain.White {
			bar = &b.Points[25]
		}
		bar.Checkers++
		bar.Color = 1 - side
		to.Checkers = 0
	}
	to.Checkers++
	to.Color = side
	return b, true
}

// nextBoards are the boards the next play of the game can lead to after side
// played: any roll of the opponent or, when he cannot play any, any roll of side.
// When he merely may dance, only his own plays count: side's next one would also
// confirm a play misread from his.
func nextBoards(after domain.Position, side int) []domain.Board {
	if boards := anyRollBoards(after, 1-side); len(boards) > 0 {
		return boards
	}
	return anyRollBoards(after, side)
}

// anyRollBoards are the boards any roll of side can lead to.
func anyRollBoards(from domain.Position, side int) []domain.Board {
	from.PlayerOnRoll = side
	from.DecisionType = domain.CheckerAction
	seen := map[[26]domain.Point]bool{from.Board.Points: true}
	var out []domain.Board
	for a := 1; a <= 6; a++ {
		for b := a; b <= 6; b++ {
			from.Dice = [2]int{a, b}
			for _, p := range domain.LegalMoves(&from) {
				if !seen[p.Result.Board.Points] {
					seen[p.Result.Board.Points] = true
					out = append(out, p.Result.Board)
				}
			}
		}
	}
	return out
}
