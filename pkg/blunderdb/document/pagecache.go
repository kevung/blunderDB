package document

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/document/structure"
)

// The pages a reading of a scanned document has read are kept on disk while
// it runs, so that the reading of the same document started again after a
// cancellation takes them back instead of reading them again. A reading
// carried to its end removes its own; the oldest are evicted past
// pageCacheLimit. What the cache holds is never an error: a page it gives
// back that does not decode is read again, and a cache that cannot be
// written is not used.
// pageCacheVersion changes with what a cached page means; the build of the
// reader is in the key as well.
const pageCacheVersion = "1"

// pageCacheLimit bounds the cache on disk: a page keeps its figures and
// boards, not its image, some tens of kilobytes.
var pageCacheLimit int64 = 256 << 20

// pageCacheOpened, set by tests only, sees each cache a reading opens.
var pageCacheOpened func(*readingCache)

// pageCacheRoot is the directory the documents' caches are kept under.
var pageCacheRoot = func() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "blunderDB", "document-pages"), nil
}

// readerBuild fingerprints the running executable: any change to the
// reader's code changes it, so no reading takes back a page read by another
// build. "" when the executable cannot be read, and the cache is not used.
var readerBuild = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	f, err := os.Open(exe)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
})

// readingCache is one document's cache: a file per page in its own directory.
type readingCache struct {
	dir string
	// room is what may still be written before the limit.
	room   atomic.Int64
	loaded atomic.Int64
}

// openPageCache opens the cache of the document of fingerprint sum read
// under hints, evicting the oldest others past the limit; nil when it
// cannot be.
func openPageCache(sum string, hints *structure.Hints) *readingCache {
	build := readerBuild()
	if sum == "" || build == "" {
		return nil
	}
	root, err := pageCacheRoot()
	if err != nil {
		return nil
	}
	h, err := json.Marshal(hints)
	if err != nil {
		return nil
	}
	key := sha256.Sum256(fmt.Appendf(nil, "%s\x00%s\x00%s\x00%s", pageCacheVersion, build, sum, h))
	dir := filepath.Join(root, hex.EncodeToString(key[:16]))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil
	}
	now := time.Now()
	_ = os.Chtimes(dir, now, now)
	c := &readingCache{dir: dir}
	c.room.Store(pageCacheLimit - evictPageCaches(root, dir))
	if pageCacheOpened != nil {
		pageCacheOpened(c)
	}
	return c
}

// evictPageCaches removes the caches under root, the oldest used first,
// until those left take at most pageCacheLimit; keep is never removed.
// It returns what is left.
func evictPageCaches(root, keep string) int64 {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0
	}
	type cached struct {
		dir  string
		used time.Time
		size int64
	}
	var all []cached
	var total int64
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		dir := filepath.Join(root, e.Name())
		size := dirSize(dir)
		total += size
		if dir != keep {
			all = append(all, cached{dir, info.ModTime(), size})
		}
	}
	sort.Slice(all, func(a, b int) bool { return all[a].used.Before(all[b].used) })
	for _, c := range all {
		if total <= pageCacheLimit {
			break
		}
		if os.RemoveAll(c.dir) == nil {
			total -= c.size
		}
	}
	return total
}

func dirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

func (c *readingCache) file(page int) string {
	return filepath.Join(c.dir, fmt.Sprintf("p%05d", page))
}

func (c *readingCache) Load(page int) ([]byte, bool) {
	data, err := os.ReadFile(c.file(page))
	if err != nil {
		return nil, false
	}
	c.loaded.Add(1)
	return data, true
}

// Store writes the page under a temporary name, then renames it: a reading
// stopped while writing leaves no page half written.
func (c *readingCache) Store(page int, data []byte) {
	if c.room.Add(-int64(len(data))) < 0 {
		return
	}
	f, err := os.CreateTemp(c.dir, "tmp-*")
	if err != nil {
		return
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil || cerr != nil || os.Rename(f.Name(), c.file(page)) != nil {
		_ = os.Remove(f.Name())
	}
}

// remove deletes the cache, once the reading it served is over.
func (c *readingCache) remove() {
	if c != nil {
		_ = os.RemoveAll(c.dir)
	}
}

// readPagesCached reads the pages of the document of fingerprint sum with
// the structure reader, through its cache: kept when the reading is
// cancelled, removed once it has gone to its end. live, when set, receives
// the partial results (structure.ReadCached).
func readPagesCached(src structure.Pages, n int, sum string, opts AnalyzeOptions, live func(*structure.Result)) (*structure.Result, error) {
	ctx := opts.context()
	hints := opts.Calibration.hints()
	cache := openPageCache(sum, hints)
	var pc structure.PageCache
	if cache != nil {
		pc = cache
	}
	res, err := structure.ReadCached(ctx, src, hints, opts.pageHook(n), opts.finishHook(), opts.workers(), pc, live)
	if ctx.Err() == nil {
		cache.remove()
	}
	return res, err
}
