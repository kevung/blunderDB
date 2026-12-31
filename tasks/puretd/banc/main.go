// Banc de l'étude PureTD (#1151) : extraction de décisions analysées par XG,
// évaluation par Grebe, notation contre XG et contre Grebe 2-ply.
// Outil d'étude, hors production.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cores"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
)

type Item struct {
	ID    int                          `json:"id"`
	Kind  string                       `json:"kind"` // "checker" | "cube"
	Money bool                         `json:"money"`
	XGID  string                       `json:"xgid"`
	Pos   domain.Position              `json:"pos"`
	Moves []domain.CheckerMove         `json:"moves,omitempty"`
	Cube  *domain.DoublingCubeAnalysis `json:"cube,omitempty"`
}

// Result is one engine's answer on one item.
type Result struct {
	ID     int       `json:"id"`
	Engine string    `json:"engine"`
	Move   string    `json:"move,omitempty"` // chosen play, any notation SamePlay reads
	Marks  bool      `json:"marks,omitempty"`
	ND     float64   `json:"nd"` // cube: no double ; checker: equity of the choice
	DT     float64   `json:"dt"`
	DP     float64   `json:"dp"`
	CL     float64   `json:"cl"` // cube: cubeless no-double equity
	Plays  []string  `json:"plays,omitempty"` // checker: all plays, best first
	Eqs    []float64 `json:"eqs,omitempty"`
	Sec    float64   `json:"sec"`
	Err    string    `json:"err,omitempty"`
}

func main() {
	switch os.Args[1] {
	case "extract":
		extract(os.Args[2], os.Args[3], atoi(os.Args[4]), os.Args[5], os.Args[6])
	case "grebe":
		runGrebe(os.Args[2], os.Args[3], atoi(os.Args[4]), atoi(os.Args[5]), os.Args[6])
	case "gnubgids":
		for _, it := range readItems(os.Args[2]) {
			if !it.Money {
				continue
			}
			pid, err := domain.EncodeGNUbgPositionID(&it.Pos)
			if err != nil {
				continue
			}
			fmt.Printf("%d %s %s:%s\n", it.ID, it.Kind, pid, domain.EncodeGNUbgMatchID(&it.Pos))
		}
	case "score":
		score(os.Args[2], os.Args[3], os.Args[4:])
	}
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// pips in the mover's numbering, as grebe.FromDomain builds them.
func pips(p *domain.Position) (out [26]int) {
	me := p.PlayerOnRoll
	for i, pt := range p.Board.Points {
		if pt.Checkers == 0 {
			continue
		}
		pip, n := i, pt.Checkers
		if me == domain.White {
			pip = 25 - i
		}
		if pt.Color != me {
			n = -n
		}
		out[pip] += n
	}
	return
}

func extract(corpus, ref string, n int, itemsPath, ptdPath string) {
	var files []string
	filepath.WalkDir(corpus, func(p string, d fs.DirEntry, err error) error {
		if err == nil && strings.EqualFold(filepath.Ext(p), ".xg") {
			files = append(files, p)
		}
		return nil
	})
	seen := map[string]bool{}
	pools := map[string][]Item{}
	var mu sync.Mutex
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, f := range files {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			g, err := ingest.MapXG(f)
			if err != nil {
				return
			}
			for _, gm := range g.Games {
				for _, mv := range gm.Moves {
					if mv.Position == nil {
						continue
					}
					p := mv.Position
					id := domain.EncodeXGID(p)
					money := p.IsMoney()
					for _, a := range mv.Analyses {
						mu.Lock()
						if c := a.CheckerAnalysis; c != nil && len(c.Moves) > 1 && c.Moves[0].AnalysisDepth == ref && c.Moves[1].AnalysisDepth == ref && !seen[id] {
							seen[id] = true
							k := fmt.Sprintf("checker/%v", money)
							pools[k] = append(pools[k], Item{Kind: "checker", Money: money, XGID: id, Pos: *p, Moves: c.Moves})
						}
						if c := a.DoublingCubeAnalysis; c != nil && c.AnalysisDepth == ref && !seen[id] && !domain.IsResponsePosition(p) && p.Dice[0] == 0 {
							seen[id] = true
							k := fmt.Sprintf("cube/%v", money)
							pools[k] = append(pools[k], Item{Kind: "cube", Money: money, XGID: id, Pos: *p, Cube: c})
						}
						mu.Unlock()
					}
				}
			}
		}()
	}
	wg.Wait()
	var all []Item
	for _, k := range []string{"checker/false", "checker/true", "cube/false", "cube/true"} {
		s := pools[k]
		fmt.Fprintf(os.Stderr, "%s: %d distincts\n", k, len(s))
		sort.Slice(s, func(i, j int) bool { return s[i].XGID < s[j].XGID })
		rand.New(rand.NewPCG(20261231, 1)).Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
		all = append(all, s[:min(n, len(s))]...)
	}
	// Money twins: the same boards for money, Jacoby on (the cubeful nets were
	// trained with it), cube kept; no XG reference, Grebe 2-ply judges them.
	nm := len(all)
	for i := 0; i < nm; i++ {
		t := all[i]
		if t.Money {
			continue
		}
		t.Money, t.Moves, t.Cube = true, nil, nil
		t.Pos.Score = [2]int{-1, -1}
		t.Pos.HasJacoby = 1
		t.XGID = domain.EncodeXGID(&t.Pos)
		all = append(all, t)
	}
	fi, _ := os.Create(itemsPath)
	fp, _ := os.Create(ptdPath)
	ji := json.NewEncoder(fi)
	for i := range all {
		it := &all[i]
		it.ID = i
		ji.Encode(it)
		p := &it.Pos
		owner := 0 // centred
		switch p.Cube.Owner {
		case p.PlayerOnRoll:
			owner = 1
		case 1 - p.PlayerOnRoll:
			owner = 2
		}
		d1, d2 := p.Dice[0], p.Dice[1]
		if it.Kind == "cube" {
			d1, d2 = 0, 0
		}
		pp := pips(p)
		var sb strings.Builder
		fmt.Fprintf(&sb, "%d %d %d %d %d %d", i, d1, d2, owner, 1<<p.Cube.Value, p.HasJacoby)
		for _, v := range pp {
			fmt.Fprintf(&sb, " %d", v)
		}
		fmt.Fprintln(fp, sb.String())
	}
	fi.Close()
	fp.Close()
}

func readItems(path string) []Item {
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	var out []Item
	d := json.NewDecoder(f)
	for {
		var it Item
		if d.Decode(&it) != nil {
			return out
		}
		out = append(out, it)
	}
}

// runGrebe evaluates every item at level with `workers` goroutines, each
// given a budget of `fork` extra cores, and writes one Result per item.
func runGrebe(itemsPath, level string, workers, fork int, outPath string) {
	items := readItems(itemsPath)
	s := analyst.Settings{Engine: "Grebe", Level: level}
	rs := make([]Result, len(items))
	next := make(chan int)
	var wg sync.WaitGroup
	t0 := time.Now()
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ev, err := s.NewEvaluator(analyst.Budget{Cores: cores.New(fork)})
			if err != nil {
				panic(err)
			}
			for i := range next {
				it := items[i]
				r := Result{ID: it.ID, Engine: "grebe-" + level}
				t := time.Now()
				v, err := ev.Evaluate(it.Pos, nil, s)
				r.Sec = time.Since(t).Seconds()
				if err != nil {
					r.Err = err.Error()
				} else if it.Kind == "checker" && len(v.Moves) > 0 {
					r.Move, r.Marks, r.ND = v.Moves[0].Move, true, v.Moves[0].Equity
					for _, m := range v.Moves {
						r.Plays = append(r.Plays, m.Move)
						r.Eqs = append(r.Eqs, m.Equity)
					}
				} else if v.Cube != nil {
					r.ND, r.DT, r.DP = v.Cube.CubefulNoDoubleEquity, v.Cube.CubefulDoubleTakeEquity, v.Cube.CubefulDoublePassEquity
					r.CL = v.Cube.CubelessNoDoubleEquity
				}
				rs[i] = r
			}
		}()
	}
	for i := range items {
		next <- i
	}
	close(next)
	wg.Wait()
	wall := time.Since(t0).Seconds()
	f, _ := os.Create(outPath)
	e := json.NewEncoder(f)
	for _, r := range rs {
		e.Encode(r)
	}
	f.Close()
	fmt.Fprintf(os.Stderr, "grebe %s workers=%d fork=%d GOMAXPROCS=%d: %d items in %.1fs\n", level, workers, fork, runtime.GOMAXPROCS(0), len(items), wall)
}

func cubeVals(nd, dt, dp float64) (double, take bool, val float64) {
	take = dt <= dp
	return math.Min(dt, dp) > nd, take, math.Max(nd, math.Min(dt, dp))
}

func readResults(path string) map[int]Result {
	out := map[int]Result{}
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var r Result
		if json.Unmarshal(sc.Bytes(), &r) == nil {
			out[r.ID] = r
		}
	}
	return out
}

// score rates each engine's answers against XG's, and its checker choices
// against Grebe 2-ply's equities (judgePath: a grebe-Smart result file).
func score(itemsPath, judgePath string, enginePaths []string) {
	items := readItems(itemsPath)
	judge := readResults(judgePath)
	type acc struct {
		n, ag, big, out, err, gIn, gAg  int
		loss, gLoss, sec, gMax, dND, dDT float64
		cubeN                            int
	}
	bucket := func(it *Item) string {
		if it.Money {
			return "money"
		}
		a, b := it.Pos.Score[0], it.Pos.Score[1]
		switch {
		case a <= 1 || b <= 1:
			return "match: Crawford/après/DMP"
		case a <= 4 && b <= 4:
			return "match: 2-4 away"
		}
		return "match: plus long"
	}
	for _, path := range enginePaths {
		rs := readResults(path)
		stats := map[string]*acc{}
		get := func(k string) *acc {
			if stats[k] == nil {
				stats[k] = &acc{}
			}
			return stats[k]
		}
		dump := os.Getenv("PERITEM") != ""
		for i := range items {
			it := &items[i]
			r, ok := rs[it.ID]
			if !ok {
				continue
			}
			for ki, k := range []string{it.Kind + " " + map[bool]string{true: "money", false: "match"}[it.Money], it.Kind + " " + bucket(it)} {
				a := get(k)
				a.sec += r.Sec
				if r.Err != "" {
					a.err++
					continue
				}
				if it.Kind == "checker" {
					best := math.Inf(-1)
					for _, m := range it.Moves {
						best = math.Max(best, m.Equity)
					}
					found := false
					for _, m := range it.Moves {
						if same, ok := engine.SamePlay(&it.Pos, m.Move, false, r.Move, r.Marks); ok && same {
							found = true
							l := best - m.Equity
							a.n++
							a.loss += l
							if l < 1e-9 {
								a.ag++
							}
							if l >= 0.05 {
								a.big++
							}
							break
						}
					}
					if !found && len(it.Moves) > 0 {
						a.out++
					}
					// against Grebe 2-ply
					if j, ok := judge[it.ID]; ok && j.Err == "" && len(j.Eqs) > 0 {
						for k, p := range j.Plays {
							if same, ok := engine.SamePlay(&it.Pos, p, true, r.Move, r.Marks); ok && same {
								l := j.Eqs[0] - j.Eqs[k]
								if dump && ki == 0 {
									fmt.Printf("PI %s %s %v %d %.6f\n", filepath.Base(path), it.Kind, it.Money, it.ID, l)
								}
								a.gIn++
								a.gLoss += l
								a.gMax = math.Max(a.gMax, l)
								if l < 1e-9 {
									a.gAg++
								}
								break
							}
						}
					}
					continue
				}
				if it.Cube == nil {
					if j, ok := judge[it.ID]; ok && j.Err == "" {
						d, tk, _ := cubeVals(r.ND, r.DT, r.DP)
						jd, jt, jv := cubeVals(j.ND, j.DT, j.DP)
						got := j.ND
						if d {
							got = math.Min(j.DT, j.DP)
						}
						a.gIn++
						if dump && ki == 0 {
							fmt.Printf("PI %s %s %v %d %.6f\n", filepath.Base(path), it.Kind, it.Money, it.ID, jv-got)
						}
						if jd == d && jt == tk {
							a.gAg++
						}
						a.gLoss += jv - got
						a.gMax = math.Max(a.gMax, jv-got)
						a.dND += math.Abs(r.ND - j.ND)
						if d || jd {
							a.dDT += math.Abs(r.DT - j.DT)
							a.cubeN++
						}
						a.n++
					}
					continue
				}
				x := it.Cube
				xd, xt, val := cubeVals(x.CubefulNoDoubleEquity, x.CubefulDoubleTakeEquity, x.CubefulDoublePassEquity)
				d, tk, _ := cubeVals(r.ND, r.DT, r.DP)
				got := x.CubefulNoDoubleEquity
				if d {
					got = math.Min(x.CubefulDoubleTakeEquity, x.CubefulDoublePassEquity)
				}
				l := val - got
				a.n++
				a.loss += l
				if d == xd && tk == xt {
					a.ag++
				}
				if l >= 0.05 {
					a.big++
				}
				a.dND += math.Abs(r.ND - x.CubefulNoDoubleEquity)
				if d || xd {
					a.dDT += math.Abs(r.DT - x.CubefulDoubleTakeEquity)
					a.cubeN++
				}
				if j, ok := judge[it.ID]; ok && j.Err == "" {
					jd, jt, jv := cubeVals(j.ND, j.DT, j.DP)
					jgot := j.ND
					if d {
						jgot = math.Min(j.DT, j.DP)
					}
					a.gIn++
					if jd == d && jt == tk {
						a.gAg++
					}
					a.gLoss += jv - jgot
					a.gMax = math.Max(a.gMax, jv-jgot)
				}
			}
		}
		keys := make([]string, 0, len(stats))
		for k := range stats {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Printf("\n== %s\n", filepath.Base(path))
		for _, k := range keys {
			a := stats[k]
			N := float64(max(a.n, 1))
			G := float64(max(a.gIn, 1))
			fmt.Printf("%-34s n=%4d XG: accord=%5.1f%% perte=%5.2f mill. >=50:%3d hors=%d err=%d | Grebe2: n=%d accord=%5.1f%% écart moy=%5.2f max=%5.1f mill. | %.2f ms/déc",
				k, a.n, 100*float64(a.ag)/N, 1000*a.loss/N, a.big, a.out, a.err, a.gIn, 100*float64(a.gAg)/G, 1000*a.gLoss/G, 1000*a.gMax, 1000*a.sec/float64(max(a.n+a.out+a.err, 1)))
			if strings.HasPrefix(k, "cube") {
				fmt.Printf(" | |dND|=%.1f |dDT|=%.1f mill.", 1000*a.dND/N, 1000*a.dDT/float64(max(a.cubeN, 1)))
			}
			fmt.Println()
		}
	}
}
