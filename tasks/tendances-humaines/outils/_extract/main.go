// extract writes one CSV row per human cube decision of a blunderDB library:
// every double, take and pass, and every no-double the analysis flags close
// or scores as an error. The equities come from the decoded analysis blob, so
// the true cube category (too good included) is read from ND/DT/DP rather
// than from analysis.best_cube_action, which folds "too good" into
// "no double".
//
//	go run ./tasks/tendances-humaines/outils/_extract -db COPY.db -out cube.csv
//
// The database is opened read-only.
package main

import (
	"database/sql"
	"encoding/csv"
	"flag"
	"log"
	"os"
	"strconv"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	_ "modernc.org/sqlite"
)

func main() {
	dbPath := flag.String("db", "", "library (opened read-only)")
	outPath := flag.String("out", "cube.csv", "CSV output")
	flag.Parse()

	db, err := sql.Open("sqlite", "file:"+*dbPath+"?mode=ro")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	rows, err := db.Query(`
SELECT mv.id, mv.game_id, g.match_id, g.game_number, mv.move_number, mv.player,
       mv.cube_action, mv.is_close_cube, mv.decision_error_mp,
       p.score_1, p.score_2, p.cube_value, p.cube_owner, p.pip_1, p.pip_2,
       p.game_phase, p.game_type, p.no_contact, p.is_cube_response, a.data
FROM move mv
JOIN game g ON g.id = mv.game_id
JOIN position p ON p.id = mv.position_id
JOIN analysis a ON a.position_id = p.id
WHERE mv.move_type = 2
  AND (mv.cube_action <> 3 OR mv.is_close_cube = 1 OR mv.decision_error_mp > 0)`)
	if err != nil {
		log.Fatal(err)
	}
	defer rows.Close()

	f, err := os.Create(*outPath)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	_ = w.Write([]string{"move_id", "game_id", "match_id", "game_number", "move_number", "player",
		"cube_action", "close", "err_mp", "away_me", "away_opp", "cube_value", "cube_owner",
		"pip_me", "pip_opp", "phase", "gtype", "no_contact", "response",
		"nd", "dt", "dp", "win", "gam", "bg", "owin", "ogam", "obg", "depth"})

	f6 := func(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }
	var n, skipped int
	for rows.Next() {
		var (
			ints [19]sql.NullInt64
			blob []byte
		)
		dest := make([]any, 0, 20)
		for i := range ints {
			dest = append(dest, &ints[i])
		}
		dest = append(dest, &blob)
		if err := rows.Scan(dest...); err != nil {
			log.Fatal(err)
		}
		a, err := engine.DecodeAnalysisFromStorage(blob)
		if err != nil || a.DoublingCubeAnalysis == nil {
			skipped++
			continue
		}
		c := a.DoublingCubeAnalysis
		rec := make([]string, 0, 29)
		for _, v := range ints {
			if v.Valid {
				rec = append(rec, strconv.FormatInt(v.Int64, 10))
			} else {
				rec = append(rec, "")
			}
		}
		rec = append(rec, f6(c.CubefulNoDoubleEquity), f6(c.CubefulDoubleTakeEquity), f6(c.CubefulDoublePassEquity),
			f6(c.PlayerWinChances), f6(c.PlayerGammonChances), f6(c.PlayerBackgammonChances),
			f6(c.OpponentWinChances), f6(c.OpponentGammonChances), f6(c.OpponentBackgammonChances),
			c.AnalysisDepth)
		if err := w.Write(rec); err != nil {
			log.Fatal(err)
		}
		n++
	}
	if err := rows.Err(); err != nil {
		log.Fatal(err)
	}
	log.Printf("rows=%d skipped=%d", n, skipped)
}
