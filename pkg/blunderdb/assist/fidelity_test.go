package assist

import (
	"archive/zip"
	"encoding/binary"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// matchesEnv names the folder of the campaign's outputs, one folder a match,
// which are no part of the repository (~/src/vision-proto/export/sorties).
const matchesEnv = "BLUNDERDB_ASSIST_MATCHES"

func (a array) ints(t *testing.T) []int64 {
	t.Helper()
	out := make([]int64, 0, a.Shape[0])
	for _, f := range a.floats(t) {
		out = append(out, int64(int32(math.Float32bits(f))))
	}
	return out
}

// pythonEvents is what the reference found: instants and mean log-probabilities.
type pythonEvents struct {
	t0, t1 []int64
	s      []float32
}

func (p pythonEvents) compare(t *testing.T, got []Event) {
	t.Helper()
	for i, e := range got {
		if e.T0 != p.t0[i] || e.T1 != p.t1[i] {
			t.Fatalf("event %d: %d-%d ms, Python %d-%d", i, e.T0, e.T1, p.t0[i], p.t1[i])
		}
		for j := range 2 * faces {
			if g, w := e.LogP[j/faces][j%faces], p.s[i*2*faces+j]; g != w {
				t.Errorf("event %d, die %d, face %d: %v, Python %v", i, j/faces, j%faces+1, g, w)
			}
		}
	}
}

type pythonImages struct {
	SC float64 `json:"sc"`
	MS array   `json:"ms"`
	// L is, for each picture and each die, the seven log-probabilities.
	L array `json:"L"`
}

// n297 is the window 0-300 s of N297, with what Python made of the whole match.
type n297 struct {
	cache  DiceCache
	events pythonEvents
	// images is, for each event, the detail of its pictures.
	images []pythonImages
	rests  []Reading
	h      int
}

func readN297(t *testing.T) (out n297) {
	t.Helper()
	var f struct {
		Des         struct{ MS, P, LP array }       `json:"des"`
		Evenements  struct{ T0, T1, S array }       `json:"evenements"`
		Repos       struct{ MS array }              `json:"repos"`
		Pions       struct{ Logp, Logpb, Vu array } `json:"pions"`
		Orientation struct{ H int }                 `json:"orientation"`
		Images      []pythonImages                  `json:"images_ev"`
	}
	readJSON(t, "testdata/f0/N297.trace.json", &f)
	out.images = f.Images
	out.cache = DiceCache{MS: f.Des.MS.ints(t), found: f.Des.P.floats(t), logp: f.Des.LP.floats(t)}
	out.events = pythonEvents{f.Evenements.T0.ints(t), f.Evenements.T1.ints(t), f.Evenements.S.floats(t)}
	out.rests = readingsOf(f.Repos.MS.ints(t), f.Pions.Logp.floats(t), f.Pions.Logpb.floats(t), f.Pions.Vu.floats(t))
	out.h = f.Orientation.H
	return out
}

func readingsOf(ms []int64, points, bar, seen []float32) []Reading {
	out := make([]Reading, len(ms))
	for i := range out {
		out[i] = Reading{MS: ms[i], Points: points[i*pointsSize : (i+1)*pointsSize], Bar: bar[i*barSize : (i+1)*barSize], Seen: seen[i*bands : (i+1)*bands]}
	}
	return out
}

func TestEvents_ArePythonsOnN297(t *testing.T) {
	m := readN297(t)
	// The reference saw the whole match: near the edge of the window, a track it
	// cuts may rank the pairs otherwise.
	edge := m.cache.MS[len(m.cache.MS)-1] - trackLongMS
	got := slices.DeleteFunc(m.cache.events(), func(e Event) bool { return e.T1 >= edge })
	n := slices.IndexFunc(m.events.t1, func(t1 int64) bool { return t1 >= edge })
	if len(got) != n || n < 15 {
		t.Fatalf("%d events, Python %d", len(got), n)
	}
	m.events.compare(t, got)
	for i, e := range got {
		want := m.images[i]
		if e.Score != want.SC {
			t.Errorf("event %d: score %v, Python %v", i, e.Score, want.SC)
		}
		var ms []int64
		var l []float32
		for k, frame := range e.Frames {
			ms = append(ms, m.cache.MS[frame])
			l = append(append(l, m.cache.Classes(frame, e.Peaks[0][k])...), m.cache.Classes(frame, e.Peaks[1][k])...)
		}
		if !slices.Equal(ms, want.MS.ints(t)) || !slices.Equal(l, want.L.floats(t)) {
			t.Errorf("event %d: not Python's pictures and peaks", i)
		}
	}
}

// The gaps of the reference are those of the whole match; the window only holds one opening.
func TestOrientFromStarts_IsPythonsOnN297(t *testing.T) {
	m := readN297(t)
	checkOrientation(t, m.rests, m.h, nil)
}

func checkOrientation(t *testing.T, rests []Reading, h int, gaps *[4]int) {
	t.Helper()
	for c1 := range 2 {
		want := viewOf(h, c1)
		// The calibration knows neither side.
		start, ok, err := OrientFromStarts(rests, View{HomeRight: want.HomeRight, Player1Light: want.Player1Light})
		if err != nil || !ok || start.View != want {
			t.Errorf("player 1 colour %d: %+v, ok %v, err %v, Python %+v", c1, start, ok, err, want)
		}
		if least := slices.Index(start.Gaps[:], slices.Min(start.Gaps[:])); least != h {
			t.Errorf("player 1 colour %d: sense %d of %v, Python %d", c1, least, start.Gaps, h)
		}
		if gaps != nil && start.Gaps != *gaps {
			t.Errorf("gaps %v, Python %v", start.Gaps, *gaps)
		}
		mirrored := View{HomeRight: !want.HomeRight, Player1Light: want.Player1Light}
		if start, ok, _ := OrientFromStarts(rests, mirrored); ok || start.View != want {
			t.Errorf("a mirrored calibration: %+v, ok %v", start.View, ok)
		}
	}
}

// The eight matches of the campaign, whole. Out of CI: their outputs are not published.
func TestWholeMatches_ArePythons(t *testing.T) {
	root := os.Getenv(matchesEnv)
	if root == "" {
		t.Skipf("%s is not set", matchesEnv)
	}
	dirs, err := filepath.Glob(filepath.Join(root, "*", "des.npz"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no match under %s: %v", root, err)
	}
	for _, path := range dirs {
		dir := filepath.Dir(path)
		name := filepath.Base(dir)
		t.Run(name, func(t *testing.T) {
			des, ev, preds := readNPZ(t, path), readNPZ(t, filepath.Join(dir, "ev.npz")), readNPZ(t, filepath.Join(dir, "preds.npz"))
			cache := DiceCache{MS: integers(des["ms"]), found: singles(des["P"]), logp: singles(des["lp"])}
			want := pythonEvents{integers(ev["t0"]), integers(ev["t1"]), singles(ev["s"])}
			got := cache.events()
			if len(got) != len(want.t0) {
				t.Fatalf("%d events, Python %d", len(got), len(want.t0))
			}
			want.compare(t, got)

			var all map[string]struct {
				H      int    `json:"h"`
				Ecarts [4]int `json:"ecarts"`
				Source string `json:"source"`
			}
			readJSON(t, filepath.Join(dir, "orientation.json"), &all)
			o := all[name]
			rests := readingsOf(integers(ev["repos_ms"]), singles(preds["logp"]), singles(preds["logpb"]), singles(preds["vu"]))
			// Without a source, the gaps come from an older reader of the campaign.
			gaps := &o.Ecarts
			if o.Source == "" {
				gaps = nil
			}
			checkOrientation(t, rests, o.H, gaps)
			start, _, _ := OrientFromStarts(rests, View{})
			t.Logf("%d events, %d rests, h %d, gaps %v", len(got), len(rests), o.H, start.Gaps)
		})
	}
}

func integers(v []float64) []int64 {
	out := make([]int64, len(v))
	for i := range v {
		out[i] = int64(v[i])
	}
	return out
}

func singles(v []float64) []float32 {
	out := make([]float32, len(v))
	for i := range v {
		out[i] = float32(v[i])
	}
	return out
}

var npyHeader = regexp.MustCompile(`'descr': '<([fi])([48])', 'fortran_order': False, 'shape': \(([0-9, ]*)\)`)

// readNPZ reads the numeric arrays of a numpy archive; the others are left out.
func readNPZ(t testing.TB, path string) map[string][]float64 {
	t.Helper()
	archive, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = archive.Close() }()
	out := map[string][]float64{}
	for _, entry := range archive.File {
		r, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Close()
		body := 10 + int(binary.LittleEndian.Uint16(raw[8:]))
		head := npyHeader.FindSubmatch(raw[:body])
		if head == nil {
			continue
		}
		size, _ := strconv.Atoi(string(head[2]))
		values := make([]float64, (len(raw)-body)/size)
		for i := range values {
			at := raw[body+i*size:]
			switch string(head[1]) + string(head[2]) {
			case "f4":
				values[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(at)))
			case "f8":
				values[i] = math.Float64frombits(binary.LittleEndian.Uint64(at))
			case "i4":
				values[i] = float64(int32(binary.LittleEndian.Uint32(at)))
			case "i8":
				values[i] = float64(int64(binary.LittleEndian.Uint64(at)))
			}
		}
		out[strings.TrimSuffix(entry.Name, ".npy")] = values
	}
	return out
}
