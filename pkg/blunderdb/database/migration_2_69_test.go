package database

import (
	"encoding/json"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// cubelessFixture is a library whose cube analyses come from an XG file, a
// gnubg one and gammonNet, as this version writes them.
func cubelessFixture(t *testing.T, dbPath string) *Database {
	t.Helper()
	d := NewDatabase()
	if err := d.SetupDatabase(dbPath); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ImportXGMatch("testdata/charlot1-charlot2_7p_2025-11-08-2305.xg"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ImportGnuBGMatch("testdata/test.sgf"); err != nil {
		t.Fatal(err)
	}
	positions, err := d.LoadAllPositions()
	if err != nil {
		t.Fatal(err)
	}
	evaluated := 0
	for _, p := range positions {
		if p.DecisionType != domain.CubeAction || evaluated == 20 {
			continue
		}
		res, err := gammonnet.EvaluatePosition(p, 0, 0, 0)
		if err != nil || res.Cube == nil {
			continue
		}
		if err := d.SaveAnalysis(p.ID, PositionAnalysis{AnalysisType: "DoublingCube", DoublingCubeAnalysis: res.Cube}); err != nil {
			t.Fatal(err)
		}
		evaluated++
	}
	return d
}

type cubelessRow struct {
	pos  domain.Position
	a    domain.PositionAnalysis
	rest string // everything but the two equities, columns included
}

func cubelessRows(t *testing.T, d *Database) map[int64]cubelessRow {
	t.Helper()
	rows, err := d.db.Query(`SELECT a.id, a.data, p.decision_type, p.player_on_roll, p.cube_value, p.cube_owner, p.score_1, p.score_2,
		COALESCE(a.analysis_engine, '') || '|' || COALESCE(a.analysis_depth, '') || '|' || COALESCE(a.best_move, 'NULL') || '|' ||
		COALESCE(a.best_move_equity_error, 'NULL') || '|' || COALESCE(a.cube_error, 'NULL') || '|' || COALESCE(a.player1_win_rate, 'NULL')
		FROM analysis a JOIN position p ON p.id = a.position_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[int64]cubelessRow{}
	for rows.Next() {
		var r cubelessRow
		var id int64
		var blob []byte
		var cols string
		if err := rows.Scan(&id, &blob, &r.pos.DecisionType, &r.pos.PlayerOnRoll, &r.pos.Cube.Value, &r.pos.Cube.Owner, &r.pos.Score[0], &r.pos.Score[1], &cols); err != nil {
			t.Fatal(err)
		}
		if r.a, err = engine.DecodeAnalysisFromStorage(blob); err != nil {
			t.Fatal(err)
		}
		bare, _ := engine.DecodeAnalysisFromStorage(blob)
		eachCube(&bare, func(d *domain.DoublingCubeAnalysis) { d.CubelessNoDoubleEquity, d.CubelessDoubleEquity = 0, 0 })
		text, err := json.Marshal(bare)
		if err != nil {
			t.Fatal(err)
		}
		r.rest = cols + " " + string(text)
		out[id] = r
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func eachCube(a *domain.PositionAnalysis, fn func(*domain.DoublingCubeAnalysis)) {
	if a.DoublingCubeAnalysis != nil {
		fn(a.DoublingCubeAnalysis)
	}
	for i := range a.AllCubeAnalyses {
		fn(&a.AllCubeAnalyses[i])
	}
}

// writeFormerly stores r, the analysis id, with the equities a 2.68 binary gave
// it, and counts by kind what that spoiled.
func (r *cubelessRow) writeFormerly(t *testing.T, d *Database, id int64, spoiled map[string]int) {
	t.Helper()
	eachCube(&r.a, func(d *domain.DoublingCubeAnalysis) {
		nd := d.CubelessNoDoubleEquity
		switch {
		case d.AnalysisEngine == "XG" && domain.IsResponsePosition(&r.pos):
			d.CubelessNoDoubleEquity, d.CubelessDoubleEquity = -nd, -2*nd
			spoiled["answer"]++
		case d.AnalysisEngine == "XG", d.AnalysisEngine == "GNUbg":
			d.CubelessDoubleEquity = nd
			spoiled[d.AnalysisEngine]++
		default:
			d.CubelessNoDoubleEquity, d.CubelessDoubleEquity = 0, 0
			spoiled["gammonNet"]++
		}
	})
	blob, err := engine.EncodeAnalysisForStorage(&r.a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec(`UPDATE analysis SET data = ? WHERE id = ?`, blob, id); err != nil {
		t.Fatal(err)
	}
	// A trigger empties the column when the blob changes under it.
	if _, err := d.db.Exec(`UPDATE analysis SET best_move = ? WHERE id = ?`, engine.BestMove(&r.a), id); err != nil {
		t.Fatal(err)
	}
}

// A library a 2.68 binary wrote, opened again, holds what an import and an
// evaluation give today, to the rounding of its chances; XG's double, which the
// file alone tells, within what its second evaluation moves. A second pass
// writes nothing, and nothing else moves.
func TestMigrate_2_68_0_to_2_69_0_RepairsTheCubelessEquities(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(tempDir(t), "test_v2680.db")
	d := cubelessFixture(t, dbPath)
	want := cubelessRows(t, d)
	spoiled := map[string]int{}
	var pasted int64
	for id, r := range cubelessRows(t, d) {
		if e := r.a.DoublingCubeAnalysis; e == nil {
			continue
		} else if pasted == 0 && e.AnalysisEngine == "XG" && len(r.a.AllCubeAnalyses) == 0 && math.Abs(e.CubelessNoDoubleEquity) > 0.2 {
			pasted = id
			r.a.XGID = "XGID=pasted"
		}
		r.writeFormerly(t, d, id, spoiled)
	}
	for _, kind := range []string{"XG", "answer", "GNUbg", "gammonNet"} {
		if spoiled[kind] == 0 || pasted == 0 {
			t.Fatalf("no entry of kind %s: the fixture proves nothing (%v)", kind, spoiled)
		}
	}
	former := cubelessRows(t, d)
	if _, err := d.db.Exec(`UPDATE metadata SET value = '2.50.0' WHERE key = 'min_reader_version'`); err != nil {
		t.Fatal(err)
	}
	var journaled int64
	if err := d.db.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM change_log`).Scan(&journaled); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	stampVersion(t, dbPath, "2.68.0")

	d = NewDatabase()
	if err := d.OpenDatabase(dbPath); err != nil {
		t.Fatal(err)
	}
	closeOnCleanup(t, d)
	got := cubelessRows(t, d)
	for id, w := range want {
		g := got[id]
		if id == pasted {
			if g.a.DoublingCubeAnalysis.CubelessDoubleEquity != former[id].a.DoublingCubeAnalysis.CubelessDoubleEquity {
				t.Error("an analysis pasted from XG was rewritten")
			}
			continue
		}
		if g.rest != w.rest {
			t.Errorf("analysis %d: more than the equities moved\n got  %s\n want %s", id, g.rest, w.rest)
		}
		var wants, gots []domain.DoublingCubeAnalysis
		eachCube(&w.a, func(d *domain.DoublingCubeAnalysis) { wants = append(wants, *d) })
		eachCube(&g.a, func(d *domain.DoublingCubeAnalysis) { gots = append(gots, *d) })
		for i, w := range wants {
			nd, double := 0.0021, 0.0031 // gammonNet prices the chances before they are rounded
			switch w.AnalysisEngine {
			case "XG":
				nd, double = 1e-9, 0.05
			case "GNUbg":
				nd, double = 1e-9, 1e-9
			}
			g := gots[i]
			if math.Abs(g.CubelessNoDoubleEquity-w.CubelessNoDoubleEquity) > nd || math.Abs(g.CubelessDoubleEquity-w.CubelessDoubleEquity) > double {
				t.Errorf("analysis %d, %s: %v %v, want %v %v", id, w.AnalysisEngine, g.CubelessNoDoubleEquity, g.CubelessDoubleEquity, w.CubelessNoDoubleEquity, w.CubelessDoubleEquity)
			}
		}
	}
	for q, want := range map[string]string{
		`SELECT value FROM metadata WHERE key = 'min_reader_version'`:            domain.CubelessReaderVersion,
		`SELECT COUNT(*) FROM metadata WHERE key = '` + cubelessPendingKey + `'`: "0",
	} {
		var s string
		if err := d.db.QueryRow(q).Scan(&s); err != nil || s != want {
			t.Errorf("%s = %q, %v; want %q", q, s, err, want)
		}
	}
	var seq int64
	if err := d.db.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM change_log`).Scan(&seq); err != nil || seq != journaled {
		t.Errorf("change_log seq %d -> %d, %v: every library repairs its own", journaled, seq, err)
	}

	if _, err := d.db.Exec(`INSERT INTO metadata (key, value) VALUES (?, '0')`, cubelessPendingKey); err != nil {
		t.Fatal(err)
	}
	if err := d.finishCubeless(t.Context()); err != nil {
		t.Fatal(err)
	}
	for id, r := range cubelessRows(t, d) {
		x, _ := json.Marshal(r.a)
		y, _ := json.Marshal(got[id].a)
		if string(x) != string(y) || r.rest != got[id].rest {
			t.Fatalf("a second pass changed analysis %d", id)
		}
	}
}

// An open interrupted between two pages resumes past the pages it wrote.
func TestCubelessRepairResumes(t *testing.T) {
	t.Parallel()
	d := cubelessFixture(t, filepath.Join(tempDir(t), "test.db"))
	closeOnCleanup(t, d)
	var ids []int64
	for id, r := range cubelessRows(t, d) {
		if e := r.a.DoublingCubeAnalysis; e == nil || e.AnalysisEngine != "GNUbg" || math.Abs(e.CubelessNoDoubleEquity) < 0.1 {
			continue
		}
		r.writeFormerly(t, d, id, map[string]int{})
		ids = append(ids, id)
	}
	slices.Sort(ids)
	if len(ids) < 2 {
		t.Fatal("the fixture proves nothing")
	}
	first, last := ids[0], ids[len(ids)-1]
	if _, err := d.db.Exec(`INSERT INTO metadata (key, value) VALUES (?, ?)`, cubelessPendingKey, first); err != nil {
		t.Fatal(err)
	}
	if err := d.finishCubeless(t.Context()); err != nil {
		t.Fatal(err)
	}
	rows := cubelessRows(t, d)
	if e := rows[first].a.DoublingCubeAnalysis; e.CubelessDoubleEquity != e.CubelessNoDoubleEquity {
		t.Error("the pass read again a page already done")
	}
	if e := rows[last].a.DoublingCubeAnalysis; e.CubelessDoubleEquity == e.CubelessNoDoubleEquity {
		t.Error("the pass did not reach the last analysis")
	}
}
