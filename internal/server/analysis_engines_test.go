package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/internal/server/middleware"
	"github.com/kevung/blunderdb/internal/server/openapigen"
	"github.com/kevung/blunderdb/pkg/blunderdb/batch"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst/analysttest"
	"github.com/kevung/blunderdb/pkg/blunderdb/mets"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// A second engine sweeps through the daemon's shell and workers as Grebe does,
// and its stale sweep leaves Grebe's rows alone.
func TestSecondEngineThroughTheSweep(t *testing.T) {
	fake := analysttest.Register(t, &analysttest.Fake{})
	ctx := context.Background()
	srv, s := newGammonNetTestServer(t)
	sweep := func(level string, cover batch.Cover) string {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Header.Set(middleware.TenantHeader, "1")
		rec := httptest.NewRecorder()
		srv.runAnalysisSweep(rec, req, analyst.Settings{Engine: analysttest.Name, Level: level}, batch.Scope{Cover: cover})
		return rec.Body.String()
	}

	ours := bearoffRacePosition()
	oursID, err := s.Positions().Save(ctx, "1", &ours)
	if err != nil {
		t.Fatal(err)
	}
	postNDJSON(t, srv, "/v1/gammonnet.analyzeMissing", `{"library":true}`)
	theirs := bearoffRacePosition()
	theirs.Board.Points[1].Checkers, theirs.Board.Points[2].Checkers = 1, 2
	theirsID, err := s.Positions().Save(ctx, "1", &theirs)
	if err != nil {
		t.Fatal(err)
	}
	stale := func(level string) string {
		return sweep(level, batch.Stale)
	}

	missing := sweep("Quick", batch.Missing)
	if !strings.Contains(missing, `"evaluated":1`) {
		t.Fatalf("filling the gap: %s", missing)
	}
	if out := stale("Quick"); !strings.Contains(out, `"total":0`) {
		t.Errorf("nothing is stale: %s", out)
	}
	fake.Version = "2"
	if out := stale("Quick"); !strings.Contains(out, `"evaluated":1`) {
		t.Errorf("a new version: %s", out)
	}
	for id, want := range map[int64]string{oursID: analyst.GrebeIdentity.Version, theirsID: "Fake 2"} {
		a, err := s.Analyses().Load(ctx, "1", id)
		if err != nil || a.AnalysisEngineVersion != want {
			t.Errorf("position %d: %+v, %v; want %q", id, a, err, want)
		}
	}
	if fake.GivenMET.Load() {
		t.Error("an engine with its own table was handed the tenant's")
	}
}

// A client names its engine on the routes that evaluate; one that names none
// gets the default one; what the engine lacks, or a retired engine, is a 400
// that says so.
func TestRoutesChooseTheirEngine(t *testing.T) {
	srv, s := newGammonNetTestServer(t)
	call := func(path, body string) (int, string) {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set(middleware.TenantHeader, "1")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	pos := `"xgid":"-b----E-C---eE---c-e----B-:0:0:1:31:0:0:0:0:10"`
	for _, tc := range []struct {
		path, body string
		code       int
		want       string
	}{
		{"evaluate", `{` + pos + `}`, 200, `"depth":"Quick"`},
		{"evaluate", `{` + pos + `,"ply":0}`, 200, `"depth":"Instant"`},
		{"evaluate", `{` + pos + `,"level":"0-ply"}`, 200, `"depth":"Instant"`},
		{"evaluate", `{` + pos + `,"engine":"Grebe"}`, 200, `"depth":"Quick"`},
		{"evaluate", `{` + pos + `,"engine":"Grebe","level":"Quick","moves":["8/5 6/5"]}`, 200, analyst.GrebeIdentity.Version},
		{"evaluate", `{` + pos + `,"engine":"Grebe","level":"2-ply"}`, 200, `"depth":"Smart"`},
		{"evaluate", `{` + pos + `,"engine":"Grebe","ply":2}`, 200, `"depth":"Smart"`},
		{"evaluate", `{` + pos + `,"engine":"gammonNet"}`, 400, "Grebe makes the new ones"},
		{"analyzeMissing", `{"library":true,"engine":"gammonNet"}`, 400, "Grebe makes the new ones"},
		{"analyzeMissing", `{"library":true,"ply":0}`, 400, "1-ply (Quick), 2-ply (Smart)"},
		{"evaluate", `{` + pos + `,"engine":"Grebe","level":"3-ply"}`, 400, "no level"},
		{"evaluate", `{` + pos + `,"level":"3-PLY"}`, 400, "no level"},
		{"evaluate", `{` + pos + `,"ply":-1}`, 400, "no level"},
		{"evaluate", `{` + pos + `,"engine":"nobody"}`, 400, "unknown analysis engine"},
		{"analyzeMissing", `{"library":true,"engine":"Grebe","pruneK":12}`, 400, "no pruning width"},
		{"evaluate", `{` + pos + `,"engine":"Grebe","pruneK":12}`, 400, "no pruning width"},
		{"evaluate", `{` + pos + `,"pruneK":0}`, 200, ""},
		{"cubeMatrix", `{` + pos + `,"pruneK":0}`, 200, ""},
		{"sweepStale", `{"library":true,"pruneK":12}`, 400, "no pruning width"},
		{"cubeMatrix", `{` + pos + `,"pruneK":12}`, 400, "no pruning width"},
		{"rolls", `{` + pos + `,"pruneK":12}`, 400, "no pruning width"},
		{"scoreMap", `{` + pos + `,"pruneK":12}`, 400, "no pruning width"},
		{"evaluate", `{` + pos + `,"level":"-2-ply"}`, 400, "no level"},
		{"sweepStale", `{"library":true,"engine":"Grebe","ply":3}`, 400, "1-ply (Quick), 2-ply (Smart)"},
		{"compare", `{"engine":"Grebe"}`, 200, `"engine":"Grebe","level":"Smart"`},
		{"compare", `{"level":"0-ply"}`, 200, `"level":"Instant"`},
		{"compare", `{"engine":"gammonNet"}`, 400, "Grebe makes the new ones"},
		{"compare", `{"pruneK":12}`, 400, "no pruning width"},
		{"cubeMatrix", `{` + pos + `,"engine":"Grebe","ply":0}`, 200, `"level":"0-ply (Instant)"`},
		{"cubeMatrix", `{` + pos + `,"engine":"gammonNet"}`, 400, "Grebe makes the new ones"},
		{"rolls", `{` + pos + `,"engine":"Grebe","ply":0}`, 200, `"level":"0-ply (Instant)"`},
		{"rolls", `{` + pos + `,"engine":"gammonNet"}`, 400, "Grebe makes the new ones"},
		{"scoreMap", `{` + pos + `,"engine":"Grebe","ply":0}`, 200, `"level":"0-ply (Instant)"`},
		{"scoreMap", `{` + pos + `,"engine":"gammonNet"}`, 400, "Grebe makes the new ones"},
	} {
		if code, out := call("/v1/gammonnet."+tc.path, tc.body); code != tc.code || !strings.Contains(out, tc.want) {
			t.Errorf("%s %s: %d %s; want %d with %q", tc.path, tc.body, code, out, tc.code, tc.want)
		}
	}

	// The generated Python client takes no default payload on these routes
	// because an empty body is refused: the set must say what the server does.
	for pattern := range openapigen.BodyRequiredRoutes {
		for _, body := range []string{"", "{}"} {
			if code, out := call(pattern, body); code != http.StatusBadRequest {
				t.Errorf("%s %q: %d %s; want 400", pattern, body, code, out)
			}
		}
	}

	for _, path := range []string{"/v1/rollout.position", "/v1/rollout.filter"} {
		for body, want := range map[string]string{
			`{"positionId":1,"engine":"nobody"}`:                  "no engine",
			`{"positionId":1,"engine":"Grebe","rollout":"ply=3"}`: "ply 3 outside 0..2",
		} {
			if code, out := call(path, body); code != 400 || !strings.Contains(out, want) {
				t.Errorf("%s %s: %d %s", path, body, code, out)
			}
		}
	}

	ctx := context.Background()
	p := bearoffRacePosition()
	id, err := s.Positions().Save(ctx, "1", &p)
	if err != nil {
		t.Fatal(err)
	}
	if code, out := call("/v1/gammonnet.analyzeMissing", `{"library":true,"engine":"Grebe"}`); code != 200 || !strings.Contains(out, `"evaluated":1`) {
		t.Fatalf("the sweep: %d %s", code, out)
	}
	if a, err := s.Analyses().Load(ctx, "1", id); err != nil || a.AnalysisEngineVersion != analyst.GrebeIdentity.Version || storedDepth(a) != "Smart" {
		t.Errorf("stored: %+v, %v", a, err)
	}

	xml, err := os.ReadFile("../../pkg/blunderdb/engine/testdata/met/Rockwell-Kazaross.xml")
	if err != nil {
		t.Fatal(err)
	}
	table, err := mets.Import(ctx, s, "1", xml, "Rockwell")
	if err != nil {
		t.Fatal(err)
	}
	scored := strings.Replace(pos, ":0:0:0:0:10", ":1:2:0:7:10", 1)
	_, builtIn := call("/v1/gammonnet.evaluate", `{`+scored+`}`)
	if err := s.MatchEquityTables().SetCurrent(ctx, "1", table.ID); err != nil {
		t.Fatal(err)
	}
	if _, out := call("/v1/gammonnet.evaluate", `{`+scored+`}`); strings.Replace(out, `,"builtInMet":true`, "", 1) != builtIn || out == builtIn {
		t.Errorf("a score under another table: %s, with the built-in one %s", out, builtIn)
	}
	// Without the memory of the refusals, the second sweep would give the reason
	// again.
	decided := bearoffRacePosition()
	decided.Score = [2]int{1, 60}
	decidedID, err := s.Positions().Save(ctx, "1", &decided)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"refusedRange":1`, `"refusedRange":0`} {
		if code, out := call("/v1/gammonnet.analyzeMissing", fmt.Sprintf(`{"positions":[%d]}`, decidedID)); code != 200 || !strings.Contains(out, want) || !strings.Contains(out, `"refused":1`) {
			t.Errorf("a match all but decided: %d %s; want %s", code, out, want)
		}
	}
	if err := s.Positions().Delete(ctx, "1", decidedID); err != nil {
		t.Fatal(err)
	}
	matchPos := bearoffRacePosition()
	matchPos.Score = [2]int{3, 5}
	matchID, err := s.Positions().Save(ctx, "1", &matchPos)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, body string
		code       int
		want       string
	}{
		{"evaluate", `{` + scored + `,"engine":"Grebe"}`, 200, `"builtInMet":true`},
		{"evaluate", `{` + scored + `,"moves":["8/5 6/5"]}`, 200, `"builtInMet":true`},
		{"evaluate", `{` + pos + `}`, 200, analyst.GrebeIdentity.Version},
		{"analyzeMissing", `{"library":true}`, 200, `"builtInMet":1,"builtInMetNotice":"valued with Kazaross-XG2`},
		{"analyzeMissing", `{"library":true}`, 200, `"total":0`},
		{"sweepStale", `{"library":true}`, 200, `"total":0`},
	} {
		if code, out := call("/v1/gammonnet."+tc.path, tc.body); code != tc.code || !strings.Contains(out, tc.want) {
			t.Errorf("another table, %s %s: %d %s", tc.path, tc.body, code, out)
		}
	}
	if code, out := call("/v1/gammonnet.evaluate", `{`+pos+`}`); code != 200 || strings.Contains(out, "builtInMet") {
		t.Errorf("money under another table: %d %s", code, out)
	}
	if code, out := call("/v1/met.setCurrent", fmt.Sprintf(`{"id":%d}`, table.ID)); code != 400 || !strings.Contains(out, "Kazaross-XG2 only") {
		t.Errorf("another table made current: %d %s", code, out)
	}
	if a, err := s.Analyses().Load(ctx, "1", matchID); err != nil || a.AnalysisEngineVersion != analyst.GrebeIdentity.Version {
		t.Errorf("the match score: %+v, %v", a, err)
	}
	if met, err := s.MatchEquityTables().OfAnalysis(ctx, "1", matchID); err != nil || met != 0 {
		t.Errorf("the match score is tagged %d, %v", met, err)
	}
}

func storedDepth(a *domain.PositionAnalysis) string {
	if a.CheckerAnalysis != nil {
		return a.CheckerAnalysis.Moves[0].AnalysisDepth
	}
	return a.DoublingCubeAnalysis.AnalysisDepth
}

// Both sweeps value the played moves an engine's filter or the candidate count
// would leave out, as the desktop's batch does.
func TestSweepsScoreEveryPlayedMove(t *testing.T) {
	ctx := context.Background()
	srv, s := newGammonNetTestServer(t)
	fixture, err := os.ReadFile("../../testdata/test.mat")
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	uploadImportNamed(t, ts, "/v1/imports.gnubg", "test.mat", fixture)
	for _, step := range []struct {
		path, body string
		last       int64 // the last position left analysed before the sweep
		least      int
	}{
		{"analyzeMissing", `{"library":true,"ply":1,"candidates":3}`, 0, 200},
		{"sweepStale", `{"library":true,"ply":2,"candidates":3}`, 60, 20},
	} {
		before, err := drainPositions(ctx, s, "1")
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range before {
			if step.last > 0 && p.ID > step.last {
				if err := s.Analyses().Delete(ctx, "1", p.ID); err != nil && !errors.Is(err, storage.ErrNotFound) {
					t.Fatal(err)
				}
			}
		}
		out := postNDJSON(t, srv, "/v1/gammonnet."+step.path, step.body)
		if last := out[len(out)-1]; last["event"] != "done" || last["evaluated"].(float64) < float64(step.least) {
			t.Fatalf("%s: %v", step.path, last)
		}
		positions, err := drainPositions(ctx, s, "1")
		if err != nil {
			t.Fatal(err)
		}
		judged := 0
		for _, p := range positions {
			a, err := storage.LoadAnalysisWithPlayed(ctx, s, "1", p.ID)
			if err != nil || a.CheckerAnalysis == nil {
				continue // refused, or a cube decision
			}
			for _, m := range a.PlayedMoves {
				if strings.Contains(m, "/0") || m == "???" {
					continue // the notations of a MAT file no reading finds, whatever the engine
				}
				judged++
				if engine.PlayedCandidate(&p, a.CheckerAnalysis.Moves, m) == nil {
					t.Errorf("%s: position %d, %s played, has no equity", step.path, p.ID, m)
				}
			}
		}
		if judged < step.least {
			t.Fatalf("%s: %d played moves looked at", step.path, judged)
		}
	}
}

// A request narrows the sweep, adds the engine beside another source, and gets
// the errors found back; what it cannot mean is a 400, not the whole library.
func TestSweepScopes(t *testing.T) {
	analysttest.Register(t, &analysttest.Fake{})
	ctx := context.Background()
	srv, s := newGammonNetTestServer(t)
	var ids []int64
	for i := range 2 {
		p := bearoffRacePosition()
		p.Board.Points[1].Checkers, p.Board.Points[2].Checkers = 1+i, 2-i
		id, err := s.Positions().Save(ctx, "1", &p)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	post := func(route, body string) string {
		req := httptest.NewRequest(http.MethodPost, route, strings.NewReader(body))
		req.Header.Set(middleware.TenantHeader, "1")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec.Body.String()
	}
	one := fmt.Sprintf(`"positions":[%d]`, ids[0])
	if out := post("/v1/gammonnet.analyzeMissing", `{`+one+`}`); !strings.Contains(out, `"evaluated":1`) || !strings.Contains(out, `"errorIds":[]`) {
		t.Fatalf("one position: %s", out)
	}
	if out := post("/v1/gammonnet.analyzeMissing", `{"engine":"Fake",`+one+`}`); !strings.Contains(out, `"total":0`) {
		t.Errorf("an analysed position is no gap: %s", out)
	}
	if out := post("/v1/gammonnet.analyzeMissing", `{"engine":"Fake","cover":"other",`+one+`}`); !strings.Contains(out, `"evaluated":1`) {
		t.Errorf("beside Grebe: %s", out)
	}
	mixed := domain.PositionAnalysis{AnalysisType: "CheckerMove", AnalysisEngineVersion: "XG", CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
		{Move: "2/1", Equity: 0.5, AnalysisEngine: "XG"}, {Move: "1/0", Equity: 0.4, AnalysisEngine: "GNUbg"},
	}}}
	if err := s.Analyses().Save(ctx, "1", ids[1], &mixed); err != nil {
		t.Fatal(err)
	}
	if out := post("/v1/gammonnet.analyzeMissing", fmt.Sprintf(`{"engine":"Fake","cover":"other","positions":[%d]}`, ids[1])); !strings.Contains(out, `"refusedMixed":1`) || !strings.Contains(out, `"evaluated":0`) {
		t.Errorf("an analysis mixing engines: %s", out)
	}
	for _, body := range []string{`{"library":true,"cover":"stale"}`, `{"library":true,"cover":"all"}`, `{"matches":[0]}`, `{"query":"nonsense!!"}`, `{"matches":[1],"query":"nd"}`,
		`{"matches":[],"positions":[]}`, `{"tournaments":[]}`, `{"query":""}`,
		``, `{}`, `null`, `{"positions":null}`, `{"matches":null}`, `{"tournaments":null}`, `{"query":null}`, `{"cover":"other"}`,
		`{"match":[99]}`, `{"library":true,"match":[99]}`, `{"library":true,"matches":[99]}`} {
		if out := post("/v1/gammonnet.analyzeMissing", body); !strings.Contains(out, `"invalid`) {
			t.Errorf("%s: %s, want a refusal", body, out)
		}
	}
	if out := post("/v1/gammonnet.analyzeMissing", `{"matches":[999]}`); !strings.Contains(out, `"not_found`) {
		t.Errorf("a match the tenant has not: %s", out)
	}
	if out := post("/v1/gammonnet.sweepStale", `{"library":true,"cover":"missing"}`); !strings.Contains(out, `"invalid`) {
		t.Errorf("sweepStale fills no gap: %s", out)
	}
}
