package rollout

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
)

// former is s as settings were when they named no engine.
func former(s Settings) Settings {
	s.Engine = ""
	return s
}

// The label written down for gammonNet's rollouts is the one it wrote.
func TestFormerVersionIsGammonNets(t *testing.T) {
	if formerVersion != gammonnet.EngineVersion {
		t.Errorf("%q, gammonNet is %q", formerVersion, gammonnet.EngineVersion)
	}
}

// gammonNetDigest is every number of the rollouts below. It moves only with
// the procedure or with gammonNet itself, and then with EngineVersion.
const gammonNetDigest = "6dfb393243e70af9a727058427dc210128b2015be951ef5515519dc577dad687"

// TestGammonNetRolloutsKeepTheirBits: a stored rollout is reproduced from its
// Signature, so a gammonNet rollout must print the same bits as long as
// EngineVersion does.
func TestGammonNetRolloutsKeepTheirBits(t *testing.T) {
	if got := rolloutDigest(t, "", &gammonNetEngine); got != gammonNetDigest {
		t.Fatalf("digest %s, want %s", got, gammonNetDigest)
	}
}

// fakeTwoSided writes a two-checker two-sided table in which every entry
// says the side on roll wins outright, and makes it the one race.Resolve
// finds.
func fakeTwoSided(t *testing.T) {
	t.Helper()
	const nPos = 28 // C(2+6, 6)
	hdr := "gnubg-TS-06-02-1"
	hdr += strings.Repeat("x", 39-len(hdr)) + "\n"
	raw := []byte(hdr)
	for i := 0; i < nPos*nPos*4; i++ {
		raw = append(raw, 0xff, 0xff)
	}
	path := filepath.Join(t.TempDir(), "fake.bd")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	race.SetDataDir(t.TempDir())
	race.SetExternalPath(path)
	t.Cleanup(func() {
		race.SetExternalPath("")
		race.SetDataDir("")
		race.Invalidate()
	})
}

// TestExactBearoffEndsTheGame: in a bearoff the table covers, every game
// stops at once on the table's value — here an outright win for the side on
// roll, so No double is +1 exactly, Double/Take +2, and the verdict a pass.
func TestExactBearoffEndsTheGame(t *testing.T) {
	fakeTwoSided(t)
	pos := decode(t, "XGID=-B----------------------b-:0:0:1:00:0:0:0:0:10")
	r, err := Run(context.Background(), pos, former(small()), Options{engine: &gammonNetEngine})
	if err != nil {
		t.Fatal(err)
	}
	if !r.ExactBearoff {
		t.Fatal("the table was not picked up")
	}
	c := r.Cube
	if c.NoDouble.Equity != 1 || c.DoubleTake.Equity != 2 || c.NoDouble.StdErr != 0 || c.Action != "Double, pass" {
		t.Fatalf("ND %+.4f DT %+.4f sigma %g action %s: want +1, +2, 0, Double, pass", c.NoDouble.Equity, c.DoubleTake.Equity, c.NoDouble.StdErr, c.Action)
	}
}

// TestRolloutOverturnsTheSearch: the search plays one move, XG Roller++
// prefers another, and the rollout must side with XG, with a JSD that
// separates the two.
func TestRolloutOverturnsTheSearch(t *testing.T) {
	heavy(t)
	p := overturnPair
	pos := decode(t, p.xgid)
	eval, err := gammonnet.EvaluatePosition(pos, 2, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(eval.Moves) == 0 || eval.Moves[0].Move != p.second {
		t.Fatalf("2-ply no longer plays %s: the case no longer tests a reversal", p.second)
	}
	r, err := Run(context.Background(), pos, former(Fast()), Options{Moves: []string{p.best, p.second}, NoBearoffTable: true, engine: &gammonNetEngine})
	if err != nil {
		t.Fatal(err)
	}
	ro := map[string]Candidate{}
	for _, c := range r.Candidates {
		ro[c.Move] = c
	}
	if ro[p.best].Equity <= ro[p.second].Equity || ro[p.second].JSD < 3 {
		t.Fatalf("rollout %s %+.4f, %s %+.4f (JSD %.2f): want %s ahead with JSD >= 3",
			p.best, ro[p.best].Equity, p.second, ro[p.second].Equity, ro[p.second].JSD, p.best)
	}
}
