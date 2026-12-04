package sqlshared

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// categoryReferenceVersion changes with the rules that place a decision, so
// that a reference computed under older rules is recomputed.
const categoryReferenceVersion = "1"

type cachedCategoryReference struct {
	Token string `json:"token"`
	storage.CategoryReference
}

// categoryReference is the library's aggregates over all its counted
// decisions. Reading millions of decisions takes a while, so the result is
// cached in the library's settings (storage.LibrarySettingCategoryReferenceKey,
// a derived row that no export carries, ADR-0007), valid while its token
// holds: the rules' version, the Error threshold and the write epoch
// (writeEpoch), which every write to the analysed rows changes.
//
// A missing reference is computed in the background (categoryReferenceJobs),
// so that the filter's own categories are shown meanwhile: the call returns a
// nil reference and the share already read, unless wait asks for the result.
// Without an epoch to vouch for it, the reference is computed on the spot and
// not cached: no key could tell a later call that it still holds.
func (s *StatsStore) categoryReference(ctx context.Context, scope string, threshold int, wait bool) (*storage.CategoryReference, float64, error) {
	epoch, cacheable, err := writeEpoch(ctx, s.DB, scope)
	if err != nil {
		return nil, 0, errf(s.DB, "categories reference epoch", err)
	}
	if !cacheable {
		ref, err := s.computeCategoryReference(ctx, scope, categoryReferenceReaders(s.DB), nil)
		return ref, 1, err
	}
	token := fmt.Sprintf("%s:%d:%s", categoryReferenceVersion, threshold, epoch)
	if ref := s.storedCategoryReference(ctx, scope, token); ref != nil {
		return ref, 1, nil
	}
	job := categoryReferenceJobs.start(ctx, s.DB, scope+"\x00"+token, func(jctx context.Context, progress func(float64)) (*storage.CategoryReference, error) {
		ref, err := s.computeCategoryReference(jctx, scope, categoryReferenceReaders(s.DB), progress)
		if err == nil {
			s.storeCategoryReference(jctx, scope, token, ref)
		}
		return ref, err
	})
	if wait {
		select {
		case <-job.done:
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		}
	}
	select {
	case <-job.done:
		if job.err != nil {
			categoryReferenceJobs.forget(job)
			return nil, 0, job.err
		}
		return job.ref, 1, nil
	default:
		return nil, job.progress(), nil
	}
}

func (s *StatsStore) categoryReferenceWhere(scope string) (table, where string, args []any) {
	table, scoped := s.DB.LibrarySettingsTable()
	where, args = `key = ?`, []any{storage.LibrarySettingCategoryReferenceKey}
	if scoped {
		where = s.DB.ScopeColumn() + ` = ? AND ` + where
		args = append([]any{s.DB.ScopeArg(scope)}, args...)
	}
	return table, where, args
}

// storedCategoryReference is the reference the library's settings hold under
// token, or nil.
func (s *StatsStore) storedCategoryReference(ctx context.Context, scope, token string) *storage.CategoryReference {
	table, where, args := s.categoryReferenceWhere(scope)
	var raw string
	if err := s.DB.QueryRow(ctx, `SELECT COALESCE(value, '') FROM `+table+` WHERE `+where, args...).Scan(&raw); err != nil {
		return nil
	}
	var c cachedCategoryReference
	if json.Unmarshal([]byte(raw), &c) != nil || c.Token != token || c.Aggs == nil {
		return nil
	}
	return &c.CategoryReference
}

// storeCategoryReference writes ref under token. A failed write, or a library
// that refuses writes, leaves the reference uncached: it is still right.
func (s *StatsStore) storeCategoryReference(ctx context.Context, scope, token string, ref *storage.CategoryReference) {
	if RefusesWrites(ctx, s.DB) {
		return
	}
	value, err := json.Marshal(cachedCategoryReference{Token: token, CategoryReference: *ref})
	if err != nil {
		return
	}
	table, scoped := s.DB.LibrarySettingsTable()
	cols, conflict := []string{"key", "value"}, []string{"key"}
	args := []any{storage.LibrarySettingCategoryReferenceKey, string(value)}
	if scoped {
		cols = append([]string{s.DB.ScopeColumn()}, cols...)
		conflict = append([]string{s.DB.ScopeColumn()}, conflict...)
		args = append([]any{s.DB.ScopeArg(scope)}, args...)
	}
	_, _ = s.DB.Exec(ctx, `INSERT INTO `+table+` (`+strings.Join(cols, ", ")+`) VALUES (`+
		strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")+`)
		ON CONFLICT (`+strings.Join(conflict, ", ")+`) DO UPDATE SET value = EXCLUDED.value`, args...)
}

// categoryReferenceChunks is how many position-id ranges the library is read
// in: enough for the readers to share the work evenly and for the progress to
// move every second or so, few enough that each query's set-up is negligible.
const categoryReferenceChunks = 256

// categoryReferenceReaders is how many chunks are read side by side. One
// reader is the bottleneck once the decisions are placed by a pool; past four,
// a library larger than the memory waits on the disk (MESURES-piste-c.md:
// four and eight readers take the same time, eight burn a fifth more CPU).
// Each reader places with its own pool, so half the cores is the most. A
// handle that runs reads one at a time (a transaction, a pinned connection)
// gets one reader, and two connections of the pool are left to the rest of
// the application.
func categoryReferenceReaders(db Execer) int {
	return max(1, min(4, runtime.NumCPU()/2, ReadConcurrency(db)-2))
}

// CategoryReferenceRead reads the library's category reference with that
// many readers, without the cache: the result must not depend on readers.
func CategoryReferenceRead(ctx context.Context, db Execer, scope string, readers int) (*storage.CategoryReference, error) {
	return (&StatsStore{DB: db}).computeCategoryReference(ctx, scope, readers, nil)
}

// computeCategoryReference reads every counted decision of the library, in
// position-id ranges read side by side. Each range folds into its own
// accumulator, merged in range order; the sums are integers (the float sum of
// squares stays exact below 2^53), so the result does not depend on the
// number of readers.
func (s *StatsStore) computeCategoryReference(ctx context.Context, scope string, readers int, progress func(float64)) (*storage.CategoryReference, error) {
	tenant, targs := s.DB.TenantFilter("p", scope)
	var lo, hi int64
	if err := s.DB.QueryRow(ctx, `SELECT COALESCE(MIN(p.id), 0), COALESCE(MAX(p.id), -1) FROM position p WHERE `+tenant, targs...).Scan(&lo, &hi); err != nil {
		return nil, errf(s.DB, "categories reference bounds", err)
	}
	chunks := int(min(int64(categoryReferenceChunks), max(1, hi-lo+1)))
	width := (hi - lo + int64(chunks)) / int64(chunks)
	accs := make([]*storage.CategoryAccumulator, chunks)
	errs := make([]error, chunks)
	var next, done atomic.Int64
	var wg sync.WaitGroup
	for range max(1, min(chunks, readers)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				k := int(next.Add(1) - 1)
				if k >= chunks || ctx.Err() != nil {
					return
				}
				from := lo + int64(k)*width
				part := fmt.Sprintf("p.id BETWEEN %d AND %d", from, from+width-1)
				accs[k] = storage.NewCategoryAccumulator()
				_, errs[k] = s.scanCategoryRows(ctx, scope, storage.StatsFilter{DecisionType: -1}, part, accs[k].Add)
				if progress != nil {
					progress(float64(done.Add(1)) / float64(chunks))
				}
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	for _, a := range accs[1:] {
		accs[0].Merge(a)
	}
	return &storage.CategoryReference{Aggs: accs[0].Aggs()}, nil
}

// categoryReferenceJob is one reference being computed, or computed.
type categoryReferenceJob struct {
	key  string
	done chan struct{}
	// share is the part read, as float64 bits, set while the job runs.
	share atomic.Uint64
	ref   *storage.CategoryReference
	err   error
}

func (j *categoryReferenceJob) progress() float64 {
	// Never 1 before the result is there: 1 means ready.
	return min(0.99, math.Float64frombits(j.share.Load()))
}

// categoryReferenceJobs runs each reference once per process, whoever asks
// for it: the panel asking again while it is computed finds it running, and
// a library that refuses the cache write finds it done. Keyed by scope and
// token, whose write epoch is drawn per library: a write to the library makes
// a new key, and the job under the old one is left to finish unread.
var categoryReferenceJobs = referenceJobs{max: 8}

type referenceJobs struct {
	mu   sync.Mutex
	max  int
	jobs []*categoryReferenceJob
}

// start finds the job under key, or starts it under db's Background (stopped
// when the library is closed), with ctx's values but not its cancellation: the
// call that starts it returns long before it ends.
func (r *referenceJobs) start(ctx context.Context, db Execer, key string, run func(context.Context, func(float64)) (*storage.CategoryReference, error)) *categoryReferenceJob {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, j := range r.jobs {
		if j.key == key {
			return j
		}
	}
	j := &categoryReferenceJob{key: key, done: make(chan struct{})}
	if !runInBackground(ctx, db, func(jctx context.Context) {
		defer close(j.done)
		j.ref, j.err = run(jctx, func(share float64) { j.share.Store(math.Float64bits(share)) })
	}) {
		j.err = fmt.Errorf("categories reference: %w", context.Canceled)
		close(j.done)
		return j
	}
	r.jobs = append(r.jobs, j)
	// The oldest finished jobs go first; one still running stays until done.
	for i := 0; len(r.jobs) > r.max && i < len(r.jobs); {
		select {
		case <-r.jobs[i].done:
			r.jobs = append(r.jobs[:i], r.jobs[i+1:]...)
		default:
			i++
		}
	}
	return j
}

// forget drops a failed job, so that the next call starts afresh.
func (r *referenceJobs) forget(j *categoryReferenceJob) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, k := range r.jobs {
		if k == j {
			r.jobs = append(r.jobs[:i], r.jobs[i+1:]...)
			return
		}
	}
}
