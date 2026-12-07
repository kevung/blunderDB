package service

import (
	"context"
	"errors"
	"time"

	tournoi "github.com/kevung/nicomaque"

	"github.com/kevung/blunderdb/pkg/blunderdb/direction"
)

// Undoing a mistyped result: in place, and never erasing — the log is
// append-only, so a correction is one more event and the first result stays in the history.

// LastDecision is what the panel shows under the queue: the last thing the director did, with
// enough to take it back in two clicks.
type LastDecision struct {
	// Kind is the engine's event kind — a code, not a sentence.
	Kind       string `json:"kind"`
	Seq        int    `json:"seq"`
	MatchID    string `json:"matchId,omitempty"`
	A          string `json:"a,omitempty"`
	B          string `json:"b,omitempty"`
	AName      string `json:"aName,omitempty"`
	BName      string `json:"bName,omitempty"`
	Winner     string `json:"winner,omitempty"`
	WinnerName string `json:"winnerName,omitempty"`
	ScoreA     int    `json:"scoreA,omitempty"`
	ScoreB     int    `json:"scoreB,omitempty"`
	Length     int    `json:"length,omitempty"`
	Table      int    `json:"table,omitempty"`
	Forfeit    bool   `json:"forfeit,omitempty"`
	// Correctable says whether this decision can be taken back from here: a result can, a
	// draw cannot (undoing a draw would be a re-draw, which ADR-0047 forbids).
	Correctable bool `json:"correctable"`
	// Cancellable says whether the match it launched can be cancelled.
	Cancellable bool `json:"cancellable"`
}

// LastDecision returns the director's last decision, or nil if they have made none.
//
// It reads the log backwards past entries and notes, so "undo" lands on the last RESULT or the
// last match launched.
func (d *Service) LastDecision(ctx context.Context, tournamentID int64) (*LastDecision, error) {
	dir, err := direction.Open(ctx, d.dirStore(), tournamentID)
	if err != nil {
		return nil, err
	}
	st := dir.State()
	if st == nil {
		return nil, nil
	}
	j := dir.Journal()
	for i := len(j) - 1; i >= 0; i-- {
		ev := j[i]
		switch ev.Kind {
		case tournoi.EvResult, tournoi.EvResultCorrected:
			m := st.Matches[ev.MatchID]
			if m == nil || m.Status != tournoi.Finished {
				continue // a withdrawn result is no longer there to take back
			}
			return &LastDecision{
				Kind: string(ev.Kind), Seq: ev.Seq, MatchID: string(m.ID),
				A: string(m.A), B: string(m.B),
				AName: playerNameIn(st, m.A), BName: playerNameIn(st, m.B),
				Winner: string(m.Winner), WinnerName: playerNameIn(st, m.Winner),
				ScoreA: m.ScoreA, ScoreB: m.ScoreB, Length: m.Length,
				Forfeit: m.Forfeit, Correctable: true,
			}, nil
		case tournoi.EvMatchStarted:
			m := st.Matches[ev.MatchID]
			if m == nil || m.Status != tournoi.Running {
				continue
			}
			return &LastDecision{
				Kind: string(ev.Kind), Seq: ev.Seq, MatchID: string(m.ID),
				A: string(m.A), B: string(m.B),
				AName: playerNameIn(st, m.A), BName: playerNameIn(st, m.B),
				Length: m.Length, Table: m.Table, Cancellable: true,
			}, nil
		}
	}
	return nil, nil
}

// CorrectResult replaces the result of a match that is already finished. The first result stays
// in the log where it happened; this is one more event, and the state is recomputed from both.
//
// The engine raises whatever the correction breaks (a bracket match now played by the wrong
// players); nothing is repaired behind the director's back.
func (d *Service) CorrectResult(ctx context.Context, tournamentID int64, matchID, winner string, scoreA, scoreB int, note string) (*DirectionView, error) {
	if err := d.correctResult(ctx, tournamentID, matchID, winner, scoreA, scoreB, note); err != nil {
		return nil, err
	}
	return d.viewAfter(ctx, tournamentID)
}

func (d *Service) correctResult(ctx context.Context, tournamentID int64, matchID, winner string, scoreA, scoreB int, note string) (err error) {
	d, release, err := d.lockDirection(ctx, tournamentID)
	if err != nil {
		return err
	}
	defer release(&err)
	dir, err := direction.Open(ctx, d.dirStore(), tournamentID)
	if err != nil {
		return err
	}
	ev := tournoi.CorrectionEvent(tournoi.MatchID(matchID), tournoi.PlayerID(winner), scoreA, scoreB, time.Now())
	if note != "" {
		ev = ev.WithNote(note)
	}
	if err := dir.Apply(ctx, ev); err != nil {
		return err
	}
	return nil
}

// FinishedMatches lists the matches already played, most recent first, so a result can be
// corrected long after the table it was played on has been taken by someone else.
func (d *Service) FinishedMatches(ctx context.Context, tournamentID int64, limit int) ([]TableCell, error) {
	dir, err := direction.Open(ctx, d.dirStore(), tournamentID)
	if err != nil {
		return nil, err
	}
	st := dir.State()
	if st == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}
	var out []TableCell
	for i := len(st.MatchOrder) - 1; i >= 0 && len(out) < limit; i-- {
		m := st.Matches[st.MatchOrder[i]]
		if m == nil || m.Status != tournoi.Finished {
			continue
		}
		out = append(out, TableCell{
			Table: m.Table, MatchID: string(m.ID),
			A: string(m.A), B: string(m.B),
			AName: playerNameIn(st, m.A), BName: playerNameIn(st, m.B),
			Length: m.Length,
		})
	}
	return out, nil
}

// PreviewCorrection is CorrectResult that writes nothing: the Direction as the correction would
// leave it, with what the engine would then propose — the cancellations that repair a bracket
// played by the wrong players come first. The director sees the consequence before confirming.
func (d *Service) PreviewCorrection(ctx context.Context, tournamentID int64, matchID, winner string, scoreA, scoreB int, note string) (*DirectionView, error) {
	return d.preview(ctx, tournamentID, func(g *Service) error {
		return g.correctResult(ctx, tournamentID, matchID, winner, scoreA, scoreB, note)
	})
}

// WithdrawResult takes back a result entered by mistake (the match is not over, or the result
// was entered on the wrong table): the match is running again and its result is entered anew.
// The withdrawn result stays in the log. A result that has already served — a match launched
// since by one of its players or in a later Swiss round, a later bye, a side phase opened on its
// round, a player who has left — is not taken back: the engine refuses, and the director
// corrects it instead.
func (d *Service) WithdrawResult(ctx context.Context, tournamentID int64, matchID string) (*DirectionView, error) {
	if err := d.withdrawResult(ctx, tournamentID, matchID); err != nil {
		return nil, err
	}
	return d.viewAfter(ctx, tournamentID)
}

// PreviewWithdrawal is WithdrawResult that writes nothing (PreviewCorrection).
func (d *Service) PreviewWithdrawal(ctx context.Context, tournamentID int64, matchID string) (*DirectionView, error) {
	return d.preview(ctx, tournamentID, func(g *Service) error {
		return g.withdrawResult(ctx, tournamentID, matchID)
	})
}

func (d *Service) withdrawResult(ctx context.Context, tournamentID int64, matchID string) (err error) {
	d, release, err := d.lockDirection(ctx, tournamentID)
	if err != nil {
		return err
	}
	defer release(&err)
	dir, err := direction.Open(ctx, d.dirStore(), tournamentID)
	if err != nil {
		return err
	}
	return dir.Apply(ctx, tournoi.ResultWithdrawnEvent(tournoi.MatchID(matchID), time.Now()))
}

// errPreviewDiscarded ends a preview's gesture so that its transaction rolls back.
var errPreviewDiscarded = errors.New("direction: preview discarded")

// preview runs a gesture in its own transaction, under the same locks and version check as the
// gesture itself, reads the view it leaves, then rolls everything back: the engine judges the
// decision exactly as it would, and nothing of it is written, published or paged.
func (d *Service) preview(ctx context.Context, tournamentID int64, gesture func(g *Service) error) (*DirectionView, error) {
	if d.g != nil {
		// Inside a gesture the transaction is the enclosing one's: it would commit the preview.
		return nil, errors.New("direction: a preview cannot run inside a gesture")
	}
	g, release, err := d.lockDirection(ctx, tournamentID)
	if err != nil {
		return nil, err
	}
	var view *DirectionView
	if err = gesture(g); err == nil {
		view, err = g.GetDirection(ctx, tournamentID)
	}
	discard := err
	if discard == nil {
		discard = errPreviewDiscarded
	}
	release(&discard)
	if err != nil {
		return nil, err
	}
	// No version is handed back: a preview is not a read the next gesture may be decided on.
	return view, nil
}
