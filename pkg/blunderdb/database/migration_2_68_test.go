package database

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// A library that imported an .xg file before 2.68.0 holds its XG levels under
// the wrong names. Opened again, it holds what an import gives today: labels,
// columns, errors of the plays. A position the user pasted keeps its "XG
// Roller", and the opening book its name.
func TestMigrate_2_67_0_to_2_68_0_NamesTheXGLevels(t *testing.T) {
	t.Parallel()
	dbPath := filepath.Join(tempDir(t), "test_v2670.db")
	d := NewDatabase()
	if err := d.SetupDatabase(dbPath); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ImportXGMatch("testdata/match_with_comment.xg"); err != nil {
		t.Fatal(err)
	}
	type row struct {
		id   int64
		blob []byte
	}
	blobs := func(d *Database) []row {
		t.Helper()
		rows, err := d.db.Query(`SELECT id, data FROM analysis ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []row
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.id, &r.blob); err != nil {
				t.Fatal(err)
			}
			out = append(out, r)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	// state is each analysis as stored, its columns and the errors of its plays.
	state := func(d *Database) map[int64]string {
		t.Helper()
		out := map[int64]string{}
		for _, r := range blobs(d) {
			a, err := engine.DecodeAnalysisFromStorage(r.blob)
			if err != nil {
				t.Fatal(err)
			}
			text, err := json.Marshal(a)
			if err != nil {
				t.Fatal(err)
			}
			var cols string
			if err := d.db.QueryRow(`SELECT analysis_engine || '|' || analysis_depth || '|' || COALESCE(best_move, 'NULL') || '|' || COALESCE(best_move_equity_error, 'NULL') || '|' ||
				player1_win_rate || '|' || player2_gammon_rate || '|' || COALESCE((SELECT GROUP_CONCAT(COALESCE(m.decision_error_mp, 'NULL')) FROM move m WHERE m.position_id = a.position_id), '')
				FROM analysis a WHERE id = ?`, r.id).Scan(&cols); err != nil {
				t.Fatal(err)
			}
			out[r.id] = cols + " " + string(text)
		}
		return out
	}
	each := func(a *domain.PositionAnalysis, fn func(depth *string)) {
		if a.CheckerAnalysis != nil {
			for i := range a.CheckerAnalysis.Moves {
				fn(&a.CheckerAnalysis.Moves[i].AnalysisDepth)
			}
		}
		if a.DoublingCubeAnalysis != nil {
			fn(&a.DoublingCubeAnalysis.AnalysisDepth)
		}
	}

	// The opening ends on the cubeless pass, which prices from the chances a
	// double XG evaluated apart when it falls on the former rule's value.
	if _, err := d.db.Exec(`INSERT INTO metadata (key, value) VALUES (?, '0')`, cubelessPendingKey); err != nil {
		t.Fatal(err)
	}
	if err := d.finishCubeless(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := state(d)
	former := map[string]string{"XG Roller+": "XG Roller", "Rollout": "100"}
	var roller []int64
	books := 0
	for _, r := range blobs(d) {
		a, err := engine.DecodeAnalysisFromStorage(r.blob)
		if err != nil {
			t.Fatal(err)
		}
		has := false
		each(&a, func(depth *string) {
			has = has || *depth == "XG Roller+"
			if *depth == "Book" {
				books++
			}
		})
		if !has {
			continue
		}
		roller = append(roller, r.id)
		if len(roller) == 2 { // the file holds no rollout
			each(&a, func(depth *string) {
				if *depth == "XG Roller+" {
					*depth = "Rollout"
				}
			})
			var posID int64
			if err := d.db.QueryRow(`SELECT position_id FROM analysis WHERE id = ?`, r.id).Scan(&posID); err != nil {
				t.Fatal(err)
			}
			if err := d.store.Analyses().Save(t.Context(), "", posID, &a); err != nil {
				t.Fatal(err)
			}
			want[r.id] = state(d)[r.id]
		}
		each(&a, func(depth *string) {
			if old, ok := former[*depth]; ok {
				*depth = old
			}
		})
		blob, err := engine.EncodeAnalysisForStorage(&a)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.db.Exec(`UPDATE analysis SET data = ? WHERE id = ?`, blob, r.id); err != nil {
			t.Fatal(err)
		}
	}
	if len(roller) < 3 || books == 0 {
		t.Fatalf("%d analyses with an XG Roller+, %d book entries: the fixture proves nothing", len(roller), books)
	}
	pasted := roller[0]
	for _, q := range []string{
		`UPDATE analysis SET analysis_depth = CASE analysis_depth WHEN 99 THEN 100 WHEN 200 THEN 100 ELSE analysis_depth END`,
		`UPDATE metadata SET value = '2.50.0' WHERE key = 'min_reader_version'`,
	} {
		if _, err := d.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.db.Exec(`UPDATE position SET individually_imported = 1 WHERE id = (SELECT position_id FROM analysis WHERE id = ?)`, pasted); err != nil {
		t.Fatal(err)
	}
	var journaled int64
	if err := d.db.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM change_log`).Scan(&journaled); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	stampVersion(t, dbPath, "2.67.0")

	open := func() *Database {
		t.Helper()
		d := NewDatabase()
		if err := d.OpenDatabase(dbPath); err != nil {
			t.Fatal(err)
		}
		return d
	}
	d = open()
	got := state(d)
	for id, w := range want {
		if id == pasted {
			var a domain.PositionAnalysis
			for _, r := range blobs(d) {
				if r.id == id {
					a, _ = engine.DecodeAnalysisFromStorage(r.blob)
				}
			}
			kept := false
			each(&a, func(depth *string) {
				kept = kept || *depth == "XG Roller"
				if *depth == "XG Roller+" {
					t.Error("the pasted position's XG Roller was renamed")
				}
			})
			if !kept {
				t.Error("the pasted position lost its XG Roller")
			}
			continue
		}
		if got[id] != w {
			t.Errorf("analysis %d:\n got  %s\n want %s", id, got[id], w)
		}
	}
	for q, want := range map[string]string{
		`SELECT value FROM metadata WHERE key = 'min_reader_version'`:            domain.CubelessReaderVersion,
		`SELECT COUNT(*) FROM metadata WHERE key = '` + xgLevelsPendingKey + `'`: "0",
	} {
		var s string
		if err := d.db.QueryRow(q).Scan(&s); err != nil || s != want {
			t.Errorf("%s = %q, %v; want %q", q, s, err, want)
		}
	}
	var seq int64
	if err := d.db.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM change_log`).Scan(&seq); err != nil || seq != journaled {
		t.Errorf("change_log seq %d -> %d, %v: every library names its own levels", journaled, seq, err)
	}

	// An XG Roller imported since is one: later opens leave it.
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	d = open()
	closeOnCleanup(t, d)
	if again := state(d); !maps.Equal(again, got) {
		t.Error("a second open changed the analyses")
	}
}
