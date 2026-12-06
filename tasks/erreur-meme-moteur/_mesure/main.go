// Mesure jetable : ce que changerait, sur une base existante, la règle
// « l'erreur d'un coup se mesure dans une seule analyse, la source de
// référence » au lieu de la vue fusionnée de tous les moteurs.
//
// Lecture seule (mode=ro&immutable=1) ; ne rien lancer sur l'original d'une
// base de l'utilisateur, seulement sur une copie.
//
//	go run ./tasks/erreur-meme-moteur/_mesure <base.db>
package main

import (
	"database/sql"
	"fmt"
	"math"
	"os"
	"slices"
	"sort"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

type basis struct {
	a   domain.PositionAnalysis
	pos *domain.Position
	ref domain.PositionAnalysis // CheckerAnalysis = la source de référence seule
	all []domain.CheckerSourceAnalysis
}

type thresholds struct{ err, blunder int64 }

func (t thresholds) cat(e *int64) string {
	switch {
	case e == nil:
		return "non noté"
	case *e >= t.blunder:
		return "blunder"
	case *e >= t.err:
		return "erreur"
	default:
		return "correct"
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func engines(moves []domain.CheckerMove) []string {
	var out []string
	for _, m := range moves {
		e := strings.ToLower(m.AnalysisEngine)
		if !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	sort.Strings(out)
	return out
}

func sourceOnly(a domain.PositionAnalysis, moves []domain.CheckerMove) domain.PositionAnalysis {
	v := a
	ms := slices.Clone(moves)
	engine.RankCheckerMovesDepthFirst(ms)
	v.CheckerAnalysis = &domain.CheckerAnalysis{Moves: ms}
	v.AllCheckerAnalyses = nil
	return v
}

func errOf(a *domain.PositionAnalysis, pos *domain.Position, played string) *int64 {
	c := engine.PlayedDecisionColumns(a, played, "", pos)
	if c.BestMoveUnscored || a.CheckerAnalysis == nil || len(a.CheckerAnalysis.Moves) == 0 {
		return nil
	}
	v := c.BestMoveEquityError
	return &v
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: main.go <base.db>")
		os.Exit(2)
	}
	db, err := sql.Open("sqlite", "file:"+os.Args[1]+"?mode=ro&immutable=1")
	must(err)
	defer db.Close()

	lib := thresholds{50, 100}
	_ = db.QueryRow(`SELECT CAST(value AS INTEGER) FROM metadata WHERE key='error_threshold_mp'`).Scan(&lib.err)
	_ = db.QueryRow(`SELECT CAST(value AS INTEGER) FROM metadata WHERE key='blunder_threshold_mp'`).Scan(&lib.blunder)
	ths := []thresholds{lib}
	if lib != (thresholds{50, 100}) {
		ths = append(ths, thresholds{50, 100})
	}

	rows, err := db.Query(`SELECT p.id, COALESCE(p.decision_type,0), a.data, ` + sqlshared.PlayPositionColumns + `
		FROM position p JOIN analysis a ON a.position_id = p.id`)
	must(err)
	var nAnalyses, nChecker, nUndecodable, nSingle, nLegacyMixed int
	srcCount := map[int]int{}
	kind := map[string]int{}    // composition des sources
	refPair := map[string]int{} // référence <- autres
	keep := map[int64]*basis{}
	for rows.Next() {
		var id, dtype int64
		var data, state []byte
		var por, d1, d2, dt *int64
		must(rows.Scan(&id, &dtype, &data, &state, &por, &d1, &d2, &dt))
		nAnalyses++
		if dtype != 0 {
			continue
		}
		a, derr := engine.DecodeAnalysisFromStorage(data)
		if derr != nil {
			nUndecodable++
			continue
		}
		if a.CheckerAnalysis == nil || len(a.CheckerAnalysis.Moves) == 0 {
			continue
		}
		nChecker++
		all := slices.Clone(a.AllCheckerAnalyses)
		srcCount[len(all)]++
		if len(all) < 2 {
			if len(engines(a.CheckerAnalysis.Moves)) >= 2 {
				nLegacyMixed++
			} else {
				nSingle++
			}
			continue
		}
		engine.SortCheckerSources(all)
		var es []string
		for _, s := range all {
			e := strings.ToLower(s.AnalysisEngine)
			if !slices.Contains(es, e) {
				es = append(es, e)
			}
		}
		if len(es) >= 2 {
			kind["plusieurs moteurs"]++
		} else {
			kind["un moteur, plusieurs profondeurs"]++
		}
		labels := make([]string, len(all))
		for i, s := range all {
			labels[i] = strings.ToLower(s.AnalysisEngine) + " " + s.AnalysisDepth
		}
		refPair[strings.Join(labels, " > ")]++
		keep[id] = &basis{a: a, pos: sqlshared.PlayPosition(state, por, d1, d2, dt), ref: sourceOnly(a, all[0].Moves), all: all}
	}
	must(rows.Err())
	rows.Close()

	fmt.Printf("base : %s\nseuils de la bibliothèque : %d/%d mp\n\n", os.Args[1], lib.err, lib.blunder)
	fmt.Printf("analyses lues : %d ; analyses de coups (positions de pions) : %d ; indécodables : %d\n", nAnalyses, nChecker, nUndecodable)
	fmt.Printf("  une seule source : %d\n  vue fusionnée multi-moteurs sans sources conservées : %d\n  >= 2 sources conservées : %d\n", nSingle, nLegacyMixed, len(keep))
	for _, k := range []int{2, 3, 4, 5} {
		if srcCount[k] > 0 {
			fmt.Printf("    %d sources : %d\n", k, srcCount[k])
		}
	}
	for k, v := range kind {
		fmt.Printf("    %s : %d\n", k, v)
	}
	type kv struct {
		k string
		v int
	}
	var pairs []kv
	for k, v := range refPair {
		pairs = append(pairs, kv{k, v})
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].v > pairs[j].v })
	fmt.Println("  compositions (référence en tête), les plus fréquentes :")
	for i, p := range pairs {
		if i == 12 {
			break
		}
		fmt.Printf("    %6d  %s\n", p.v, p.k)
	}

	// Coups joués sur ces positions.
	mrows, err := db.Query(`SELECT position_id, checker_move, decision_error_mp FROM move
		WHERE checker_move IS NOT NULL AND checker_move <> '' AND position_id IS NOT NULL`)
	must(err)
	cause := map[string]int{}
	var nMoves, nStoredMismatch, nChanged, nNewUnscored, nFallbackScored int
	var deltas []float64
	var sumOld, sumNew, sumFallback int64
	trans := make([]map[[2]string]int, len(ths))
	transFallback := make([]map[[2]string]int, len(ths))
	for i := range ths {
		trans[i] = map[[2]string]int{}
		transFallback[i] = map[[2]string]int{}
	}
	for mrows.Next() {
		var pid int64
		var played string
		var stored sql.NullInt64
		must(mrows.Scan(&pid, &played, &stored))
		b := keep[pid]
		if b == nil {
			continue
		}
		nMoves++
		oldE := errOf(&b.a, b.pos, played)
		newE := errOf(&b.ref, b.pos, played)
		// Variante : si la référence n'a pas évalué le coup joué, la première
		// source (même ordre) qui l'a évalué.
		fbE := newE
		if newE == nil {
			for _, s := range b.all[1:] {
				v := sourceOnly(b.a, s.Moves)
				if e := errOf(&v, b.pos, played); e != nil {
					fbE = e
					nFallbackScored++
					break
				}
			}
		}
		if (stored.Valid) != (oldE != nil) || (oldE != nil && stored.Int64 != *oldE) {
			nStoredMismatch++
		}
		if newE == nil && oldE != nil {
			nNewUnscored++
		}
		if oldE != nil && newE != nil {
			d := float64(*newE - *oldE)
			deltas = append(deltas, d)
			if d != 0 {
				nChanged++
				ms := b.a.CheckerAnalysis.Moves
				refEng := strings.ToLower(b.all[0].AnalysisEngine)
				bestOther := strings.ToLower(ms[0].AnalysisEngine) != refEng
				playedOther := false
				if m := engine.PlayedCandidate(b.pos, ms, played); m != nil {
					playedOther = strings.ToLower(m.AnalysisEngine) != refEng
				}
				if os.Getenv("DETAIL") != "" && !bestOther && !playedOther {
					fmt.Printf("  détail position %d, joué %q : avant %d après %d\n", pid, played, *oldE, *newE)
					for _, m := range ms {
						fmt.Printf("      fusion  %-22s %s %s %.3f\n", m.Move, m.AnalysisEngine, m.AnalysisDepth, m.Equity)
					}
					for _, m := range b.ref.CheckerAnalysis.Moves {
						fmt.Printf("      réf     %-22s %s %s %.3f\n", m.Move, m.AnalysisEngine, m.AnalysisDepth, m.Equity)
					}
				}
				cause[fmt.Sprintf("meilleur d'un autre moteur=%v, coup joué évalué par un autre moteur=%v", bestOther, playedOther)]++
			}
			sumOld += *oldE
			sumNew += *newE
		}
		if oldE != nil && fbE != nil {
			sumFallback += *fbE
		}
		for i, t := range ths {
			trans[i][[2]string{t.cat(oldE), t.cat(newE)}]++
			transFallback[i][[2]string{t.cat(oldE), t.cat(fbE)}]++
		}
	}
	must(mrows.Err())

	fmt.Printf("\ncoups joués sur ces positions : %d\n", nMoves)
	fmt.Printf("  erreur stockée != recalcul de la règle actuelle : %d (contrôle)\n", nStoredMismatch)
	fmt.Printf("  notés avant et après : %d ; erreur changée : %d\n", len(deltas), nChanged)
	fmt.Printf("  notés avant, non notés par la référence (coup joué hors de sa liste) : %d ; dont rattrapés par une autre source : %d\n", nNewUnscored, nFallbackScored)
	fmt.Printf("  somme des erreurs (mp, coups notés des deux côtés) : avant %d, après %d\n", sumOld, sumNew)

	for k, v := range cause {
		fmt.Printf("  erreur changée, %s : %d\n", k, v)
	}
	if len(deltas) > 0 {
		sort.Float64s(deltas)
		q := func(p float64) float64 { return deltas[int(math.Round(p*float64(len(deltas)-1)))] }
		var abs []float64
		for _, d := range deltas {
			if d != 0 {
				abs = append(abs, math.Abs(d))
			}
		}
		sort.Float64s(abs)
		fmt.Printf("  écart après − avant (mp) : min %.0f, p1 %.0f, p10 %.0f, médiane %.0f, p90 %.0f, p99 %.0f, max %.0f\n",
			deltas[0], q(0.01), q(0.10), q(0.5), q(0.9), q(0.99), deltas[len(deltas)-1])
		bins := []float64{1, 5, 10, 20, 50, 100, 200}
		cnt := make([]int, len(bins)+1)
		up, down := 0, 0
		for _, d := range deltas {
			if d > 0 {
				up++
			} else if d < 0 {
				down++
			}
			if d == 0 {
				continue
			}
			k := sort.SearchFloat64s(bins, math.Abs(d)+0.5) // |d| entier : seau [bins[k-1], bins[k])
			cnt[k]++
		}
		fmt.Printf("  sens : erreur plus grande %d, plus petite %d\n", up, down)
		fmt.Printf("  |écart| non nul :")
		lo := 0.0
		for k, c := range cnt {
			if k < len(bins) {
				fmt.Printf(" [%g,%g) %d ;", lo, bins[k], c)
				lo = bins[k]
			} else {
				fmt.Printf(" >=%g %d\n", lo, c)
			}
		}
	}

	cats := []string{"correct", "erreur", "blunder", "non noté"}
	for i, t := range ths {
		for _, v := range []struct {
			name string
			m    map[[2]string]int
		}{{"référence seule", trans[i]}, {"référence, repli sur une autre source", transFallback[i]}} {
			fmt.Printf("\ncatégories à %d/%d mp, %s (lignes : avant, colonnes : après)\n", t.err, t.blunder, v.name)
			fmt.Printf("%-10s", "")
			for _, c := range cats {
				fmt.Printf("%10s", c)
			}
			fmt.Println()
			changed := 0
			for _, r := range cats {
				fmt.Printf("%-10s", r)
				for _, c := range cats {
					fmt.Printf("%10d", v.m[[2]string{r, c}])
					if r != c {
						changed += v.m[[2]string{r, c}]
					}
				}
				fmt.Println()
			}
			fmt.Printf("changements de catégorie : %d\n", changed)
		}
	}
}
