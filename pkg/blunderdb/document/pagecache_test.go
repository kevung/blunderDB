package document

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestMain keeps the readings of every test of the package out of the
// user's cache.
func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "blunderdb-pages-")
	if err != nil {
		panic(err)
	}
	pageCacheRoot = func() (string, error) { return root, nil }
	code := m.Run()
	_ = os.RemoveAll(root)
	os.Exit(code)
}

// withPageCache points the readings' cache at a directory of the test's
// own and returns it.
func withPageCache(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "pages")
	old := pageCacheRoot
	pageCacheRoot = func() (string, error) { return root, nil }
	t.Cleanup(func() { pageCacheRoot = old })
	return root
}

func cachedPages(t *testing.T, root string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(root, "*", "p*"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// A reading cancelled, then started again, takes back the pages it read
// from the cache and gives the relevé of a reading carried through at once.
func TestReadingResumedFromCache(t *testing.T) {
	if raceEnabled {
		t.Skip("seven readings of a document: tenfold under the race detector")
	}
	const doc = "testdata/sans-pips"
	root := withPageCache(t)
	full, err := AnalyzeFile(doc, AnalyzeOptions{Title: "x", Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	want, err := full.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if left := cachedPages(t, root); len(left) != 0 {
		t.Fatalf("a reading carried to its end leaves %d cached pages", len(left))
	}
	for _, c := range []struct {
		workers int
		corrupt bool
	}{{1, false}, {4, false}, {1, true}} {
		workers, corrupt := c.workers, c.corrupt

		ctx, cancel := context.WithCancel(context.Background())
		r, err := AnalyzeFile(doc, AnalyzeOptions{Title: "x", Workers: workers, Context: ctx, Progress: func(p Progress) {
			if p.Stage == "" && p.Page == 2 {
				cancel()
			}
		}})
		cancel()
		if err != nil || r.Document.Partial == nil {
			t.Fatalf("cancelled reading: %v, partial %v", err, r)
		}
		kept := cachedPages(t, root)
		if len(kept) != r.Document.Partial.Pages {
			t.Fatalf("%d pages cached, want the %d read", len(kept), r.Document.Partial.Pages)
		}
		if corrupt {
			for i, f := range kept {
				data, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				if i%2 == 0 {
					data[len(data)/2] ^= 0xff
				} else {
					data = data[:len(data)/3]
				}
				if err := os.WriteFile(f, data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}

		var opened *readingCache
		pageCacheOpened = func(c *readingCache) { opened = c }
		resumed, err := AnalyzeFile(doc, AnalyzeOptions{Title: "x", Workers: workers})
		pageCacheOpened = nil
		if err != nil {
			t.Fatal(err)
		}
		got, err := resumed.Encode()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("workers %d, corrupt %v: the resumed reading differs from the reading at once", workers, corrupt)
		}
		if opened == nil || opened.loaded.Load() != int64(len(kept)) {
			t.Fatalf("workers %d: %v pages taken back from the cache, want %d", workers, opened, len(kept))
		}
		if left := cachedPages(t, root); len(left) != 0 {
			t.Fatalf("the resumed reading leaves %d cached pages", len(left))
		}
	}
}

// Past the limit, the caches used longest ago are evicted, never the one
// being opened.
func TestPageCacheEviction(t *testing.T) {
	root := withPageCache(t)
	old := pageCacheLimit
	pageCacheLimit = 250
	t.Cleanup(func() { pageCacheLimit = old })
	for i, name := range []string{"a", "b", "c"} {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "p00000"), make([]byte, 100), 0o600); err != nil {
			t.Fatal(err)
		}
		used := time.Now().Add(time.Duration(i-10) * time.Hour)
		if err := os.Chtimes(dir, used, used); err != nil {
			t.Fatal(err)
		}
	}
	c := openPageCache("sum", nil)
	if c == nil {
		t.Fatal("no cache opened")
	}
	for name, kept := range map[string]bool{"a": false, "b": true, "c": true} {
		if _, err := os.Stat(filepath.Join(root, name)); (err == nil) != kept {
			t.Errorf("cache %s kept: %v, want %v", name, err == nil, kept)
		}
	}
	if room := c.room.Load(); room != 50 {
		t.Errorf("room %d, want 50", room)
	}
	c.Store(0, make([]byte, 60))
	if _, ok := c.Load(0); ok {
		t.Error("a page past the limit is stored")
	}
}
