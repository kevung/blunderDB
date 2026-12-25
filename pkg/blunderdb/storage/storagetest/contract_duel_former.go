package storagetest

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/duel"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// formerDuel is a draft as the builds whose Bot was gammonNet wrote it, the Bot
// having doubled and played, and formerDuelSeed its seed.
const (
	formerDuelSeed = "43ec2936768a49be8ccce6b82f6e6cfd5886ed1f7fada2cf2258db9b46da13bf"
	formerDuel     = `{"format_version":2,"header":{"match_length":3,"jacoby":false,"beaver":false,"player1":"Alice","player2":"gammonNet instant","date":"2026-12-25T10:56:21.134787532+01:00"},"sides":[{"kind":"external","name":"Alice"},{"kind":"bot","name":"gammonNet instant","level":"instant"}],"fingerprint":"5c23ee091de50d0b1efefeac72ac999fa4cbc125cf22e38c3fb165ada3ec3881","actions":[{"side":0,"kind":"checker","dice":[4,2],"steps":[{"from":6,"to":2,"hit":false},{"from":6,"to":4,"hit":false}],"decision_ms":463},{"side":1,"kind":"checker","dice":[4,1],"steps":[{"from":12,"to":16,"hit":false},{"from":1,"to":2,"hit":true}],"decision_ms":3,"cube_decision_ms":40},{"side":0,"kind":"checker","dice":[2,2],"steps":[{"from":25,"to":23,"hit":false},{"from":4,"to":2,"hit":true},{"from":6,"to":4,"hit":false},{"from":4,"to":2,"hit":false}],"decision_ms":410,"cube_decision_ms":265},{"side":1,"kind":"checker","dice":[3,2],"steps":[{"from":0,"to":3,"hit":false},{"from":1,"to":3,"hit":false}],"decision_ms":2,"cube_decision_ms":27},{"side":0,"kind":"checker","dice":[6,1],"steps":[{"from":8,"to":2,"hit":false},{"from":2,"to":1,"hit":false}],"decision_ms":501,"cube_decision_ms":247},{"side":1,"kind":"double","dice":[0,0],"decision_ms":43},{"side":0,"kind":"take","dice":[0,0],"decision_ms":436},{"side":1,"kind":"checker","dice":[3,4],"steps":[{"from":16,"to":20,"hit":false},{"from":17,"to":20,"hit":false}],"decision_ms":9},{"side":0,"kind":"checker","dice":[2,3],"steps":[{"from":8,"to":5,"hit":false},{"from":6,"to":4,"hit":false}],"decision_ms":526,"cube_decision_ms":485},{"side":1,"kind":"checker","dice":[2,1],"steps":[{"from":3,"to":5,"hit":true},{"from":5,"to":6,"hit":true}],"decision_ms":10},{"side":0,"kind":"dance","dice":[6,6],"cube_decision_ms":289},{"side":1,"kind":"checker","dice":[4,6],"steps":[{"from":17,"to":23,"hit":true},{"from":19,"to":23,"hit":false}],"decision_ms":6},{"side":0,"kind":"dance","dice":[6,2],"cube_decision_ms":387},{"side":1,"kind":"checker","dice":[3,3],"steps":[{"from":12,"to":15,"hit":false},{"from":12,"to":15,"hit":false},{"from":19,"to":22,"hit":false},{"from":19,"to":22,"hit":false}],"decision_ms":25},{"side":0,"kind":"checker","dice":[4,1],"steps":[{"from":25,"to":21,"hit":false},{"from":25,"to":24,"hit":false}],"cube_decision_ms":317},{"side":1,"kind":"checker","dice":[5,6],"steps":[{"from":15,"to":21,"hit":true},{"from":3,"to":8,"hit":true}],"decision_ms":6},{"side":0,"kind":"checker","dice":[4,6],"steps":[{"from":25,"to":21,"hit":true}],"cube_decision_ms":322},{"side":1,"kind":"checker","dice":[3,3],"steps":[{"from":0,"to":3,"hit":false},{"from":12,"to":15,"hit":false},{"from":15,"to":18,"hit":false},{"from":18,"to":21,"hit":true}],"decision_ms":22}],"rolls":18,"dice":[0,0],"clock":{"since":"2026-12-25T10:56:26.273564507+01:00"}}`
)

// testDuelBegunWithGammonNet reopens a Duel gammonNet began, leaves it and plays
// it to its end: Grebe plays on, what was played is untouched, and the origin
// keeps the level the Duel was created with and names both engines.
func testDuelBegunWithGammonNet(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	row := &storage.Duel{FormatVersion: "2", Label: "Alice — gammonNet instant (3)", Document: formerDuel, DiceSeed: formerDuelSeed}
	id, err := s.Duels().Save(ctx, "", row)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	var before struct {
		Actions []transcript.Action `json:"actions"`
	}
	if err := json.Unmarshal([]byte(formerDuel), &before); err != nil {
		t.Fatal(err)
	}
	engines := "gammonNet v1.9.0 → " + analyst.GrebeIdentity.Version

	svc := duel.New(s, duel.Options{})
	st, err := svc.Open(ctx, "", id)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if st.BotEngine != engines || st.Header.Player2 != "gammonNet instant" || st.Sides[1].Level != "instant" {
		t.Fatalf("reopened: engine %q, player 2 %q, level %q", st.BotEngine, st.Header.Player2, st.Sides[1].Level)
	}
	for n := 0; st.Ended == nil; n++ {
		if n > 1000 || st.Awaiting == nil || st.Awaiting.Side != domain.Black {
			t.Fatalf("after %d plays the Duel awaits %+v", n, st.Awaiting)
		}
		if n == 2 {
			if err = svc.Suspend(ctx, "", id, st.Revision); err != nil {
				t.Fatalf("Suspend: %v", err)
			}
			svc = duel.New(s, duel.Options{})
			if st, err = svc.Open(ctx, "", id); err != nil {
				t.Fatalf("Open again: %v", err)
			}
		}
		p := duel.Play{Side: domain.Black, Kind: duel.PlayRoll}
		switch st.Awaiting.Kind {
		case duel.DecideAnswer:
			p.Kind = duel.PlayTake
		case duel.DecideMove:
			p.Kind, p.Steps = duel.PlayMove, domain.LegalMoves(&st.Awaiting.Position)[0].Steps
		}
		if st, err = svc.Play(ctx, "", id, st.Revision, p); err != nil {
			t.Fatalf("play %d: %v", n, err)
		}
	}
	if len(st.Actions) <= len(before.Actions) {
		t.Fatalf("%d Actions, of which %d played before", len(st.Actions), len(before.Actions))
	}
	for i, a := range before.Actions {
		got, _ := json.Marshal(st.Actions[i])
		want, _ := json.Marshal(a)
		if string(got) != string(want) {
			t.Fatalf("Action %d is now %s, was %s", i, got, want)
		}
	}
	m, err := s.Matches().Get(ctx, "", st.Ended.MatchID)
	if err != nil || m.Player2Name != "gammonNet instant" {
		t.Errorf("match = %+v, %v", m, err)
	}
	o, err := duel.ReadOrigin(ctx, s, "", st.Ended.MatchID)
	if err != nil || o == nil || o.BotLevel != "instant" || o.BotEngine != engines || o.DiceSeed != formerDuelSeed {
		t.Errorf("origin = %+v, %v; want level instant played by %s", o, err, engines)
	}
}
