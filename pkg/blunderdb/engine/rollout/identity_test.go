package rollout

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
	"testing"
)

// gammonNetDigest is every number of the rollouts below. It moves only with
// the procedure or with gammonNet itself, and then with EngineVersion.
const gammonNetDigest = "6dfb393243e70af9a727058427dc210128b2015be951ef5515519dc577dad687"

// TestGammonNetRolloutsKeepTheirBits: a stored rollout is reproduced from its
// Signature, so a gammonNet rollout must print the same bits as long as
// EngineVersion does.
func TestGammonNetRolloutsKeepTheirBits(t *testing.T) {
	if got := rolloutDigest(t, ""); got != gammonNetDigest {
		t.Fatalf("digest %s, want %s", got, gammonNetDigest)
	}
}

// grebeDigest is gammonNetDigest's counterpart for Grebe.
const grebeDigest = "94976a903173e2a90bf8432e5d09d14895d83f9827152b85c463bd10fbe0851c"

func TestGrebeRolloutsKeepTheirBits(t *testing.T) {
	if got := rolloutDigest(t, Grebe); got != grebeDigest {
		t.Fatalf("digest %s, want %s", got, grebeDigest)
	}
}

// rolloutDigest is the digest of the rollouts below played by engine.
func rolloutDigest(t *testing.T, engine string) string {
	t.Helper()
	s := Settings{Truncation: 4, MinGames: 36, MaxGames: 36, Ply: 0, Candidates: 2, Seed: DefaultSeed}
	stop := Settings{Truncation: 3, MinGames: 36, MaxGames: 108, JSDLimit: 1, Ply: 0, Candidates: 3, Seed: 7}
	oneply := Settings{Truncation: 2, MinGames: 36, MaxGames: 36, Ply: 1, Candidates: 2, Seed: DefaultSeed}
	whole := s
	whole.Truncation = 0
	h := sha256.New()
	put := func(v float64) { _ = binary.Write(h, binary.LittleEndian, math.Float64bits(v)) }
	for _, c := range []struct {
		xgid string
		s    Settings
	}{
		{opening31, stop},
		{"XGID=-b----E-C---eE---c-e----B-:0:0:1:31:2:3:0:7:10", s},      // match
		{"XGID=-b----E-C---eE---c-e----B-:0:0:1:52:6:3:1:7:10", s},      // Crawford
		{"XGID=-b----E-C---eE---c-e----B-:0:0:1:52:6:3:0:7:10", s},      // after it
		{"XGID=-CCCBBB-----------bbbccc--:1:1:1:00:0:0:0:0:10", s},      // owned 2-cube
		{"XGID=-a-a--E-C---eE---c-e----B-:0:0:1:00:0:0:3:0:10", oneply}, // Jacoby
		{"XGID=-B--A---------------a--b--:0:0:1:00:0:0:0:0:10", whole},
		{"XGID=-B--A---------------a--b--:0:0:1:00:2:3:0:7:10", whole},
	} {
		c.s.Engine = engine
		r, err := Run(context.Background(), decode(t, c.xgid), c.s, Options{NoBearoffTable: true})
		if err != nil {
			t.Fatalf("%s: %v", c.xgid, err)
		}
		h.Write([]byte(r.Signature))
		for _, k := range r.Candidates {
			h.Write([]byte(k.Move))
			for _, v := range append([]float64{k.Equity, k.StdErr, k.CI95, k.JSD, float64(k.Games)}, k.Chances[:]...) {
				put(v)
			}
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}
