package structure

import (
	"context"
	"reflect"
	"sync"
	"testing"
)

// TestReadLive: a reading that delivers its partial results as it goes
// returns what a reading without them returns, whether they are assembled
// in its goroutine or beside it. Each partial result covers more pages than
// the one before, and the one that holds every diagram of the document is
// the reading's own result: a partial result is the assembly the end of the
// reading makes, on the pages read so far.
func TestReadLive(t *testing.T) {
	src := longBook(t)
	want, err := ReadParallel(context.Background(), src, nil, nil, nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	gap, inline := liveGap, LiveInline
	t.Cleanup(func() { liveGap, LiveInline = gap, inline })
	liveGap = 0
	// Assembled in the reading's goroutine, a partial result follows every
	// page: too slow under the race detector, which watches the other way.
	variants := []bool{false}
	if !raceEnabled && !testing.Short() {
		variants = append(variants, true)
	}
	for _, in := range variants {
		LiveInline = in
		var mu sync.Mutex
		var parts []*Result
		got, err := ReadCached(context.Background(), src, nil, nil, nil, 2, nil, func(r *Result) {
			mu.Lock()
			defer mu.Unlock()
			parts = append(parts, r)
		})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("inline %v: the reading differs with its partial results", in)
		}
		mu.Lock()
		if in && len(parts) < 2 {
			t.Fatalf("inline: %d partial results", len(parts))
		}
		for k, p := range parts {
			if k > 0 && (p.Read <= parts[k-1].Read || len(p.Diagrams) < len(parts[k-1].Diagrams)) {
				t.Errorf("inline %v: partial %d covers %d pages, %d diagrams, after %d, %d", in, k, p.Read, len(p.Diagrams), parts[k-1].Read, len(parts[k-1].Diagrams))
			}
			if len(p.Diagrams) == len(want.Diagrams) && (!reflect.DeepEqual(p.Diagrams, want.Diagrams) || !reflect.DeepEqual(p.Profile, want.Profile)) {
				t.Errorf("inline %v: the partial result holding every diagram differs from the reading's", in)
			}
		}
		if in && len(parts[len(parts)-1].Diagrams) != len(want.Diagrams) {
			t.Errorf("inline: the last partial result holds %d diagrams of %d", len(parts[len(parts)-1].Diagrams), len(want.Diagrams))
		}
		mu.Unlock()
	}
}
