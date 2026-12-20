package database

import (
	"fmt"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/assist"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcription"
)

// showing is a picture of b, without a doubt: player 1 at the bottom, with the dark
// checkers, bearing off on the right.
func showing(b domain.Board, ms int64) assist.Reading {
	r := assist.Reading{MS: ms, Points: make([]float32, 24*48), Bar: make([]float32, 10), Seen: make([]float32, 24)}
	for i := range r.Points {
		r.Points[i] = -9
	}
	for i := range r.Bar {
		r.Bar[i] = -9
	}
	for band := range 24 {
		point := 13 + band
		if band >= 12 {
			point = 24 - band
		}
		at := band * 48
		if pt := b.Points[point]; pt.Checkers > 0 {
			at += (1+pt.Color)*16 + pt.Checkers
		}
		r.Points[at], r.Seen[band] = 0, 1
	}
	r.Bar[b.Points[domain.BlackBar].Checkers], r.Bar[5+b.Points[domain.WhiteBar].Checkers] = 0, 0
	return r
}

// The play the pictures show is the one written, whichever die is typed first, on a
// game's first roll as on the others.
func TestReadTranscribedPlay_WritesThePlayItRead(t *testing.T) {
	t.Parallel()
	db := newTestDB(t)
	view := assist.View{HomeRight: true, Player1Bottom: true}
	for _, opening := range []bool{true, false} {
		for a := 1; a <= 6; a++ {
			for b := 1; b <= 6; b++ {
				if opening && a == b {
					continue
				}
				t.Run(fmt.Sprintf("opening=%v/%d%d", opening, a, b), func(t *testing.T) {
					state, err := db.CreateTranscription(transcript.Header{MatchLength: 7})
					if err != nil {
						t.Fatal(err)
					}
					do := func(gs ...transcript.Gesture) {
						t.Helper()
						for _, g := range gs {
							if state, err = db.ApplyTranscriptionGesture(state.ID, g); err != nil {
								t.Fatalf("%s: %v", g.Kind, err)
							}
						}
					}
					die := func(n int) transcript.Gesture { return transcript.Gesture{Kind: transcript.GestureEnterDie, Die: n} }
					at := 0
					if !opening {
						do(die(3), die(1), transcript.Gesture{Kind: transcript.GestureSelectCandidate}, transcript.Gesture{Kind: transcript.GestureValidate})
						at = 1
					}
					do(die(a), die(b))
					entry := state.Annotated.Entry
					// The panel's request: the roll as it was typed.
					pos := state.Annotated.Next.Position
					pos.PlayerOnRoll, pos.Dice, pos.DecisionType = entry.Side, entry.Dice, domain.CheckerAction
					if want := (map[bool]int{true: domain.Black, false: domain.White})[a > b]; opening && entry.Side != want {
						t.Fatalf("side %d opens, want %d", entry.Side, want)
					}
					listed, err := db.TranscriptionCandidates(state.ID, 0)
					if err != nil {
						t.Fatal(err)
					}
					for _, play := range domain.LegalMoves(&pos) {
						got, err := db.ReadTranscribedPlay(assist.PlayRequest{Position: pos, View: view, Readings: []assist.Reading{showing(play.Result.Board, 1000)}})
						if err != nil || got.Verdict.State != assist.Sure {
							t.Fatalf("%s reads as %+v (%v)", play.Notation, got.Verdict, err)
						}
						// The panel finds the play by its steps in the list it shows.
						row := slices.IndexFunc(listed.Candidates, func(c transcription.Candidate) bool { return slices.Equal(c.Steps, got.Verdict.Steps) })
						if row < 0 {
							t.Fatalf("%s is not in the list", play.Notation)
						}
						do(transcript.Gesture{Kind: transcript.GestureSelectCandidate, Candidate: listed.Candidates[row].Index,
							Steps: got.Verdict.Steps, Assist: &transcript.Assist{State: transcript.AssistSure}},
							transcript.Gesture{Kind: transcript.GestureValidate})
						if written := state.Annotated.Actions[at].After; written.Points != play.Result.Board.Points {
							t.Fatalf("%s is read, %s is written", play.Notation, state.Annotated.Actions[at].Notation)
						}
						do(transcript.Gesture{Kind: transcript.GestureUndo}, die(a), die(b))
					}
				})
			}
		}
	}
}
