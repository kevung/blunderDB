package arkqr

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// corpusMatch is one match of the repository's testdata, as a document.
type corpusMatch struct {
	name string
	doc  transcript.Document
}

var corpusCache []corpusMatch

func loadCorpus(t testing.TB) []corpusMatch {
	t.Helper()
	if corpusCache == nil {
		corpusCache = readCorpus(t)
	}
	out := make([]corpusMatch, len(corpusCache))
	copy(out, corpusCache)
	return out
}

func readCorpus(t testing.TB) []corpusMatch {
	t.Helper()
	root := "../../../testdata"
	var out []corpusMatch
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		path := filepath.Join(root, e.Name())
		if strings.ToLower(filepath.Ext(e.Name())) != ".mat" {
			continue
		}
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := transcript.FromMAT(string(text))
		if err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		out = append(out, corpusMatch{e.Name(), doc})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	if len(out) < 4 {
		t.Fatalf("corpus: %d matches", len(out))
	}
	return out
}

// normalized is the document as the archive restores it: the steps of a
// legal play are the ones the codec writes for the board it leaves. ann is
// the replay of doc, which the caller needs as well: a replay is the cost of
// a round trip under the race detector.
func normalized(doc transcript.Document, ann transcript.Annotated) transcript.Document {
	out := doc
	out.Actions = make([]transcript.Action, len(doc.Actions))
	for i, a := range doc.Actions {
		if std, _, ps, idx := standard(&a, &ann.Actions[i]); std && a.Kind == transcript.KindChecker {
			a.Steps = domainSteps(ps[idx].steps, a.Side)
		}
		if len(a.Steps) == 0 {
			a.Steps = nil
		}
		out.Actions[i] = a
	}
	if len(out.Actions) == 0 {
		out.Actions = nil
	}
	out.Cursor = len(out.Actions)
	if !out.Header.Date.IsZero() {
		out.Header.Date = out.Header.Date.UTC()
	}
	out.Header.TournamentID, out.Header.MatchID = nil, nil
	out.Entry = nil
	return out
}

func roundTrip(t *testing.T, name string, m Match) []byte {
	t.Helper()
	data, err := Encode(m)
	if err != nil {
		t.Fatalf("%s: encode: %v", name, err)
	}
	back, err := Decode(data)
	if err != nil {
		t.Fatalf("%s: decode: %v", name, err)
	}
	checkDecoded(t, name, m, back)
	again, err := Encode(back)
	if err != nil || !bytes.Equal(again, data) {
		t.Fatalf("%s: re-encoding the decoded match changes it (%v)", name, err)
	}
	return data
}

// checkDecoded fails unless back is m as the archive restores it.
func checkDecoded(t *testing.T, name string, m, back Match) {
	t.Helper()
	a1 := transcript.Replay(m.Doc, 0)
	want := normalized(m.Doc, a1)
	if !reflect.DeepEqual(back.Doc, want) {
		for i := range min(len(back.Doc.Actions), len(want.Actions)) {
			if !reflect.DeepEqual(back.Doc.Actions[i], want.Actions[i]) {
				t.Fatalf("%s: action %d differs:\n got %+v\nwant %+v", name, i, back.Doc.Actions[i], want.Actions[i])
			}
		}
		t.Fatalf("%s: documents differ (%d vs %d actions)\n got %+v\nwant %+v", name, len(back.Doc.Actions), len(want.Actions), back.Doc.Header, want.Header)
	}
	if back.Comment != m.Comment || !reflect.DeepEqual(back.Notes, m.Notes) || !reflect.DeepEqual(back.Elo, m.Elo) ||
		!reflect.DeepEqual(back.Experience, m.Experience) || back.EngineVersion != m.EngineVersion {
		t.Fatalf("%s: notes or comment differ", name)
	}
	// The boards every Action is played from are the original ones.
	a2 := transcript.Replay(back.Doc, 0)
	for i := range a1.Actions {
		if !domain.SameBoard(a1.Actions[i].Before.Board, a2.Actions[i].Before.Board) || !domain.SameBoard(a1.Actions[i].After, a2.Actions[i].After) {
			t.Fatalf("%s: action %d: boards differ", name, i)
		}
	}
}

func TestRoundTripCorpus(t *testing.T) {
	for _, cm := range loadCorpus(t) {
		data := roundTrip(t, cm.name, Match{Doc: cm.doc})
		t.Logf("%s: %d actions, %d bytes", cm.name, len(cm.doc.Actions), len(data))
	}
}

// TestRoundTripDegenerate covers what the models do not predict: rolls
// whose play is unknown, impossible dice, a board entered by hand, a
// declared score, durations and timecodes, notes, and a forfeit.
func TestRoundTripDegenerate(t *testing.T) {
	roundTrip(t, "degenerate", degenerateMatch(t))
	empty := transcript.New(5)
	roundTrip(t, "empty", Match{Doc: empty})
}

// TestRoundTripVideo carries the whole video of a match: the local file, the
// link read when it is missing, and the Match's bounds in the media — the
// start at zero kept apart from no start at all.
func TestRoundTripVideo(t *testing.T) {
	m := timedMatch(t)
	start, end := int64(0), int64(3_605_250)
	h := &m.Doc.Header
	h.VideoURL, h.VideoStartMS, h.VideoEndMS = "https://www.youtube.com/watch?v=abc", &start, &end
	roundTrip(t, "video", m)
	h.VideoStartMS = nil
	roundTrip(t, "video without a start", m)
}

func degenerateMatch(t *testing.T) Match {
	doc := loadCorpus(t)[0].doc
	acts := append([]transcript.Action(nil), doc.Actions...)
	ms := func(v int64) *int64 { return &v }
	acts[3].Kind, acts[3].Steps = transcript.KindUnrecorded, nil
	acts[7].Dice = [2]int{0, 7}
	board := transcript.InitialBoard()
	acts[9].BoardAfter = &board
	acts[9].BoardBefore = &board
	acts[11].Score = &[2]int{2, 1}
	acts[12].DecisionMS, acts[12].CubeDecisionMS = ms(4200), ms(1300)
	acts[13].RollTickMS, acts[13].TickMS = ms(61_000), ms(-5)
	acts[14].Steps = acts[14].Steps[:1]
	acts[15].Side = 1 - acts[15].Side
	acts = append(acts, transcript.Action{Side: 1, Kind: transcript.KindForfeit})
	doc.Actions = acts
	doc.NextScore = &[2]int{3, 4}
	doc.Header.Jacoby, doc.Header.Beaver, doc.Header.MaxCube = true, true, 6
	doc.Header.Event, doc.Header.Round, doc.Header.Location = "Open d'automne", "Quart de finale", "Lyon"
	doc.Header.VideoSource = "https://example.org/v?t=1"

	notes := make([]Note, len(acts))
	notes[0] = Note{Comments: []string{"première note", "#ouverture"}}
	notes[20] = Note{Flagged: true}
	return Match{Doc: doc, Comment: "Commentaire du match", Notes: notes}
}

// TestDecodeDamaged feeds the decoder truncated and altered streams: it
// refuses or decodes something, and never panics or loops.
func TestDecodeDamaged(t *testing.T) {
	for _, m := range []Match{{Doc: loadCorpus(t)[0].doc}, timedMatch(t)} {
		for v := byte(1); v <= FormatVersion; v++ {
			data, err := encodeVersion(m, v)
			if err != nil {
				t.Fatal(err)
			}
			// A damaged stream is read to the end of the decoder's budget,
			// seconds under the race detector, which sees nothing in this
			// single-goroutine arithmetic: there, prime strides sample the
			// cuts and flips across header, actions and notes; the suite
			// without -race (the nightly's) damages every few bytes.
			cutStride, flipStride := 7, 5
			if raceEnabled {
				cutStride, flipStride = 29, 17
			}
			for cut := 0; cut < len(data); cut += cutStride {
				_, _ = Decode(data[:cut])
			}
			masks := []byte{0x5a, 0x01, 0x80, 0xff}
			for k, i := 0, 1; i < len(data); k, i = k+1, i+flipStride {
				bad := append([]byte(nil), data...)
				bad[i] ^= masks[k%len(masks)]
				_, _ = Decode(bad)
			}
		}
	}
	if _, err := Decode([]byte{FormatVersion + 1, 1, 2}); err == nil {
		t.Fatal("a later format version decoded")
	}
}

// TestArchiveSize fixes the size of the corpus once coded, in every format
// version: a change to the models that makes it grow is a regression of the
// compression, and one that changes it at all is a new format version.
func TestArchiveSize(t *testing.T) {
	want := map[byte]map[string]int{
		1: {"test.mat": 364, "charlot1-charlot2_7p_2025-11-08-2305.mat": 202, "": 799},
		2: {"test.mat": 305, "charlot1-charlot2_7p_2025-11-08-2305.mat": 180, "": 689},
		3: {"test.mat": 306, "charlot1-charlot2_7p_2025-11-08-2305.mat": 180, "": 690},
	}
	if len(want) != FormatVersion {
		t.Fatalf("sizes for %d versions, want %d", len(want), FormatVersion)
	}
	for v, sizes := range want {
		total := 0
		for _, cm := range loadCorpus(t) {
			data, err := encodeVersion(Match{Doc: cm.doc}, v)
			if err != nil {
				t.Fatal(err)
			}
			total += len(data)
			if w, ok := sizes[cm.name]; ok && w != len(data) {
				t.Errorf("v%d: %s: %d bytes, want %d", v, cm.name, len(data), w)
			}
		}
		if total != sizes[""] {
			t.Errorf("v%d: corpus: %d bytes, want %d", v, total, sizes[""])
		}
	}
}

// TestLegalPlaysMatchDomain checks the codec's frozen generator against the
// domain's on every position of the corpus: the same set of boards.
func TestLegalPlaysMatchDomain(t *testing.T) {
	n := 0
	for _, cm := range loadCorpus(t) {
		ann := transcript.Replay(cm.doc, 0)
		for i, a := range cm.doc.Actions {
			if a.Kind != transcript.KindChecker || !validDice(a.Dice) || !ann.Actions[i].HasPosition {
				continue
			}
			pos := ann.Actions[i].Before
			pos.Dice = [2]int{a.Dice[0], a.Dice[1]}
			pos.PlayerOnRoll = a.Side
			ours := relOf(pos.Board, a.Side).plays(a.Dice[0], a.Dice[1])
			theirs := domain.LegalMoves(&pos)
			set := map[rel]bool{}
			for _, p := range theirs {
				set[relOf(p.Result.Board, a.Side)] = true
			}
			if len(set) != len(ours) {
				t.Fatalf("%s action %d: %d plays, domain %d", cm.name, i, len(ours), len(set))
			}
			for _, p := range ours {
				if !set[p.after] {
					t.Fatalf("%s action %d: play %v unknown to the domain", cm.name, i, p.steps)
				}
			}
			n++
		}
	}
	if n < 500 {
		t.Fatalf("only %d positions compared", n)
	}
}

func TestEncodeRefusesWhatDecodeRefuses(t *testing.T) {
	doc := loadCorpus(t)[0].doc
	long := strings.Repeat("x", maxLen+1)
	for name, m := range map[string]Match{
		"comment":  {Doc: doc, Comment: long},
		"player":   {Doc: func() transcript.Document { d := doc; d.Header.Player1 = long; return d }()},
		"note":     {Doc: doc, Notes: append([]Note{{Comments: []string{long}}}, make([]Note, len(doc.Actions)-1)...)},
		"comments": {Doc: doc, Notes: append([]Note{{Comments: make([]string, maxLen+1)}}, make([]Note, len(doc.Actions)-1)...)},
	} {
		if _, err := Encode(m); err == nil {
			t.Errorf("%s: encoded what Decode refuses", name)
		}
	}
	at := strings.Repeat("y", maxLen)
	roundTrip(t, "longest", Match{Doc: doc, Comment: at})
}

func TestSourceMetadataRoundTrip(t *testing.T) {
	elo, exp := 1834.25, 412
	roundTrip(t, "source", Match{Doc: loadCorpus(t)[0].doc, Elo: [2]*float64{&elo, nil}, Experience: [2]*int{nil, &exp}, EngineVersion: "eXtreme Gammon 2.19"})
}
