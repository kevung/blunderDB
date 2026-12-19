package assist

import "github.com/kevung/blunderdb/pkg/blunderdb/domain"

// PlayRequest asks which play of a typed roll the video shows. It carries the
// position itself: the answer is about that roll, whatever the draft has become
// since.
type PlayRequest struct {
	// Position is the one the roll is played from, its dice and side on roll set.
	Position domain.Position `json:"position"`
	View     View            `json:"view"`
	// Known is a reading of Position's board before the roll, from which the
	// side of player 1 is found; nil when View already says it.
	Known    *Reading  `json:"known,omitempty"`
	Readings []Reading `json:"readings"`
}

// PlayAnswer is the Verdict, and the View to send with the next request. Oriented
// is false when the calibration does not match the known board: nothing is read then.
type PlayAnswer struct {
	Oriented bool    `json:"oriented"`
	View     View    `json:"view"`
	Verdict  Verdict `json:"verdict"`
}

// ReadPlay answers r.
func ReadPlay(r PlayRequest) (PlayAnswer, error) {
	out := PlayAnswer{Oriented: true, View: r.View, Verdict: Verdict{Index: -1, State: Check, Reason: ReasonNoPlay}}
	if r.Known != nil {
		view, ok, err := Orient(r.Position.Board, *r.Known, r.View)
		if err != nil {
			return out, err
		}
		if out.Oriented, out.View = ok, view; !ok {
			return out, nil
		}
	}
	verdict, err := Discriminate(r.Position, r.Readings, out.View)
	out.Verdict = verdict
	return out, err
}
