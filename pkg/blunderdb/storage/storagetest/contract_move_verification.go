// Contract case for the verified bit of a transcribed Match's Moves: named by
// game and move number, replaced as a whole, gone with its Move.
package storagetest

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

func testMoveVerifications(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	prov, ok := s.(storage.MoveVerificationProvider)
	if !ok {
		t.Fatal("this backend keeps no move verification")
	}
	v := prov.MoveVerifications()
	m := domain.Match{Player1Name: "Alice", Player2Name: "Bob"}
	matchID, err := s.Matches().Save(ctx, "", &m)
	if err != nil {
		t.Fatal(err)
	}
	for gn := int32(1); gn <= 2; gn++ {
		g := domain.Game{MatchID: matchID, GameNumber: gn}
		gameID, err := s.Matches().CreateGame(ctx, "", &g)
		if err != nil {
			t.Fatal(err)
		}
		for n := int32(0); n < 3; n++ {
			mv := domain.Move{GameID: gameID, MoveNumber: n, MoveType: "checker", Player: 1}
			if _, err := s.Matches().CreateMove(ctx, "", &mv); err != nil {
				t.Fatal(err)
			}
		}
	}

	if got, err := v.MatchVerification(ctx, "", matchID); err != nil || len(got) != 0 {
		t.Fatalf("a fresh match has no bit: %v, %v", got, err)
	}
	if _, err := v.MatchVerification(ctx, "", 987654); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("bits of a missing match = %v, want ErrNotFound", err)
	}
	if err := v.SetMatchVerification(ctx, "", 987654, nil); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("recording on a missing match = %v, want ErrNotFound", err)
	}

	bits := []storage.MoveVerification{
		{GameNumber: 1, MoveNumber: 0, Verified: true},
		{GameNumber: 1, MoveNumber: 2, Verified: false},
		{GameNumber: 2, MoveNumber: 1, Verified: true},
		// A move the match does not hold is named by nothing and recorded nowhere.
		{GameNumber: 3, MoveNumber: 0, Verified: true},
	}
	if err := v.SetMatchVerification(ctx, "", matchID, bits); err != nil {
		t.Fatal(err)
	}
	got, err := v.MatchVerification(ctx, "", matchID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, bits[:3]) {
		t.Fatalf("bits = %+v, want %+v", got, bits[:3])
	}

	// Recording again replaces every bit of the match.
	again := []storage.MoveVerification{{GameNumber: 2, MoveNumber: 2, Verified: false}}
	if err := v.SetMatchVerification(ctx, "", matchID, again); err != nil {
		t.Fatal(err)
	}
	if got, _ := v.MatchVerification(ctx, "", matchID); !reflect.DeepEqual(got, again) {
		t.Fatalf("after a second write bits = %+v, want %+v", got, again)
	}

	if err := s.Matches().DeleteCascade(ctx, "", matchID); err != nil {
		t.Fatal(err)
	}
	if _, err := v.MatchVerification(ctx, "", matchID); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("bits of a deleted match = %v, want ErrNotFound", err)
	}
}
