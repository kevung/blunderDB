package printsheet

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// Whatever spelling the stored label has, the action it designates is Best,
// and Best plus Others is the three actions, each once.
func TestCubeChoices_EveryStoredLabel(t *testing.T) {
	// Costs make the cheapest action the one a wrong reading would pick.
	d := func(label string) *domain.DoublingCubeAnalysis {
		return &domain.DoublingCubeAnalysis{
			BestCubeAction:         label,
			CubefulNoDoubleError:   0.300,
			CubefulDoubleTakeError: 0.200,
			CubefulDoublePassError: 0.100,
		}
	}
	for _, label := range append(domain.ActionLabels(), corpusCubeLabels(t)...) {
		t.Run(label, func(t *testing.T) {
			var e ListEntry
			cubeChoices(&e, d(label))

			if label == "" && e.Best != cubeDoublePass { // the cheapest action
				t.Fatalf("empty label: Best = %q", e.Best)
			}
			all := map[string]bool{cubeNoDouble: true, cubeDoubleTake: true, cubeDoublePass: true}
			seen := map[string]int{}
			for _, c := range e.Others {
				seen[c.Text]++
			}
			if len(e.Others) != 2 {
				t.Fatalf("Others = %v, want two", e.Others)
			}
			for text, n := range seen {
				if n != 1 || !all[text] {
					t.Fatalf("Others = %v", e.Others)
				}
			}

			// The action designated, read independently of the code under test.
			l := strings.ToLower(label)
			want := ""
			switch {
			case strings.Contains(l, "too good"), strings.Contains(l, "trop bon"),
				strings.Contains(l, "pas de double"), strings.Contains(l, "pas de redouble"),
				strings.Contains(l, "no double"),
				strings.Contains(l, "nodouble"), strings.Contains(l, "no redouble"):
				want = cubeNoDouble
			case strings.Contains(l, "double"):
				want = cubeDoubleTake
				for _, w := range []string{"pass", "refus", "reject", "drop"} {
					if strings.Contains(l, w) {
						want = cubeDoublePass
					}
				}
			}
			if want == "" {
				return // designates no action: only the partition above holds
			}
			if label != "" && e.Best != label {
				t.Fatalf("Best = %q, want the stored label", e.Best)
			}
			if _, dup := seen[want]; dup {
				t.Fatalf("%q designates %s yet it is also in Others %v", label, want, e.Others)
			}
		})
	}
}

// corpusCubeLabels returns the bestCubeAction labels the parsers actually
// store, as the shared parse corpus records them.
func corpusCubeLabels(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "parse_corpus.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var labels []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, e := range x {
				if s, ok := e.(string); ok && k == "bestCubeAction" {
					labels = append(labels, s)
				} else {
					walk(e)
				}
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	walk(doc)
	if len(labels) == 0 {
		t.Fatal("no bestCubeAction in the parse corpus")
	}
	return labels
}
