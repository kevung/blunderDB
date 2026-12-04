package sqlshared

import (
	"context"
	"encoding/json"
	"errors"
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

// categoryState names what a library's categories are read from: its
// analysed rows (writeEpoch), the Error threshold that makes a decision an
// error, and the current match equity table that makes a match-play decision
// comparable (metComparableDecision). A cache derived from those reads holds
// while the state it was read under is current. cacheable is false when no
// write epoch can be vouched for.
type categoryState struct {
	epoch     string
	threshold int
	met       string
}

func (c categoryState) key() string {
	return fmt.Sprintf("%d:%s:%s", c.threshold, c.met, c.epoch)
}

func readCategoryState(ctx context.Context, db Execer, scope string) (st categoryState, cacheable bool, err error) {
	// The epoch first: a write landing after it changes the next one.
	st.epoch, cacheable, err = writeEpoch(ctx, db, scope)
	if err != nil {
		return st, false, err
	}
	settings, err := librarySettings(ctx, db, scope)
	if err != nil {
		return st, false, err
	}
	st.threshold = settings.ErrorThresholdMP
	tenant, targs := db.TenantFilter("mt", scope)
	var id int64
	var digest string
	switch err := db.QueryRow(ctx, `SELECT mt.id, COALESCE(mt.digest, '') FROM match_equity_table mt WHERE `+tenant+
		` AND mt.is_current = 1 ORDER BY mt.id LIMIT 1`, targs...).Scan(&id, &digest); {
	case errors.Is(err, ErrNoRows):
		st.met = "builtin"
	case err != nil:
		return st, false, err
	default:
		st.met = fmt.Sprintf("%d-%s", id, digest)
	}
	return st, cacheable, nil
}

// categoryReference is the library's aggregates over all its counted
// decisions. Reading millions of decisions takes a while, so the result is
// cached in the library's settings (storage.LibrarySettingCategoryReferenceKey,
// a derived row that no export carries, ADR-0007), valid while its token
// holds: the rules' version and the categoryState it was read under.
//
// A missing reference is computed in the background (categoryReferenceJobs),
// so that the filter's own categories are shown meanwhile: the call returns a
// nil reference and the share already read, unless wait asks for the result.
//
// Without an epoch to vouch for a cached reference:
//   - a read-only handle writes nothing, so its rows only change under another
//     process: the reference is computed once in the background and held for
//     the handle's life (its Background), never written;
//   - a writable one is in the middle of a write (on PostgreSQL the count's
//     lock is taken), which ends soon: the reference is pending, and the next
//     call finds an epoch. Waiting computes it on the spot, uncached;
//   - a handle without a Background (a transaction) computes on the spot,
//     since nothing may outlive the call.
//
// The on-the-spot computations read under the caller's context.
func (s *StatsStore) categoryReference(ctx context.Context, scope string, wait bool) (*storage.CategoryReference, float64, error) {
	for {
		ref, progress, superseded, err := s.categoryReferenceOnce(ctx, scope, wait)
		// A waiting call whose job was superseded reads the state again and
		// joins the newer job, rather than restarting its own older one.
		if !superseded || !wait {
			return ref, progress, err
		}
	}
}

func (s *StatsStore) categoryReferenceOnce(ctx context.Context, scope string, wait bool) (ref *storage.CategoryReference, progress float64, superseded bool, err error) {
	st, cacheable, err := readCategoryState(ctx, s.DB, scope)
	if err != nil {
		return nil, 0, false, errf(s.DB, "categories reference state", err)
	}
	bg := backgroundOf(s.DB)
	onTheSpot := func() (*storage.CategoryReference, float64, bool, error) {
		ref, err := s.computeCategoryReference(ctx, scope, categoryReferenceReaders(s.DB), nil)
		if err != nil {
			return nil, 0, false, err
		}
		return ref, 1, false, nil
	}
	if bg == nil {
		return onTheSpot()
	}
	token := categoryReferenceVersion + ":" + st.key()
	switch {
	case cacheable:
		if ref := s.storedCategoryReference(ctx, scope, token); ref != nil {
			return ref, 1, false, nil
		}
	case RefusesWrites(ctx, s.DB):
		token = categoryReferenceVersion + ":" + st.key() + ":read-only"
	case wait:
		return onTheSpot()
	default:
		return nil, 0, false, nil
	}
	job := categoryReferenceJobs.start(ctx, bg, scope, token, func(jctx context.Context, progress func(float64)) (*storage.CategoryReference, error) {
		ref, err := s.computeCategoryReference(jctx, scope, categoryReferenceReaders(s.DB), progress)
		if err == nil && cacheable {
			s.storeCategoryReference(jctx, scope, token, st.epoch, ref)
		}
		return ref, err
	})
	if job == nil {
		return nil, 0, false, fmt.Errorf("categories reference: library closed: %w", context.Canceled)
	}
	if wait {
		select {
		case <-job.done:
		case <-ctx.Done():
			return nil, 0, false, ctx.Err()
		}
	}
	select {
	case <-job.done:
	default:
		return nil, job.progress(), false, nil
	}
	if job.err == nil {
		return job.ref, 1, false, nil
	}
	// A job cancelled under a live caller was superseded by a newer state or
	// stopped with its library: it is no longer listed, and the next call
	// starts afresh.
	if errors.Is(job.err, context.Canceled) && ctx.Err() == nil {
		return nil, 0, true, nil
	}
	return nil, 0, false, job.err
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

// storeCategoryReference writes ref under token, if the write epoch it was
// read under is still the library's: a reference read before a write must
// not take the place of one read after it. A failed write, or a library that
// refuses writes, leaves the reference uncached: it is still right.
func (s *StatsStore) storeCategoryReference(ctx context.Context, scope, token, epoch string, ref *storage.CategoryReference) {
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
	_ = s.DB.Transact(ctx, func(tx Execer) error {
		// On SQLite a write committed since this read makes the upsert fail
		// (the snapshot is stale); on PostgreSQL the window left is the
		// statement's.
		ctable, cwhere, cargs := blunderCountWhere(tx, scope)
		var v string
		if err := tx.QueryRow(ctx, `SELECT COALESCE(value,'') FROM `+ctable+` WHERE `+cwhere, cargs...).Scan(&v); err != nil {
			return err
		}
		if !strings.HasSuffix(v, ":"+epoch) {
			return nil
		}
		_, err := tx.Exec(ctx, `INSERT INTO `+table+` (`+strings.Join(cols, ", ")+`) VALUES (`+
			strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")+`)
			ON CONFLICT (`+strings.Join(conflict, ", ")+`) DO UPDATE SET value = EXCLUDED.value`, args...)
		return err
	})
}

// StoreCategoryReference is the cache write of categoryReference, for the
// backends' tests: ref is written under token only while epoch is the
// library's write epoch.
func StoreCategoryReference(ctx context.Context, db Execer, scope, token, epoch string, ref *storage.CategoryReference) {
	(&StatsStore{DB: db}).storeCategoryReference(ctx, scope, token, epoch, ref)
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
	token  string
	done   chan struct{}
	cancel context.CancelFunc
	// share is the part read, as float64 bits, set while the job runs.
	share atomic.Uint64
	ref   *storage.CategoryReference
	err   error
}

func (j *categoryReferenceJob) progress() float64 {
	// Never 1 before the result is there: 1 means ready.
	return min(0.99, math.Float64frombits(j.share.Load()))
}

// categoryReferenceJobs holds, per library (its Background) and scope, the
// reference of the latest state asked for: the panel asking again while it
// is computed finds it running, and a library that refuses the cache write
// finds it done. A call under a newer token cancels the job of the older one,
// so that the full reads do not pile up while an import writes. A job that
// fails or is cancelled leaves the list, so that the next call starts afresh.
var categoryReferenceJobs referenceJobs

type referenceSlot struct {
	bg    *Background
	scope string
}

type referenceJobs struct {
	mu   sync.Mutex
	jobs map[referenceSlot]*categoryReferenceJob
}

// start finds the job of scope under token, or starts it under bg (stopped
// when the library is closed), with ctx's values but not its cancellation:
// the call that starts it returns long before it ends. It returns nil once bg
// is stopped.
func (r *referenceJobs) start(ctx context.Context, bg *Background, scope, token string, run func(context.Context, func(float64)) (*storage.CategoryReference, error)) *categoryReferenceJob {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.jobs == nil {
		r.jobs = make(map[referenceSlot]*categoryReferenceJob)
	}
	for slot := range r.jobs {
		if slot.bg.stopped() {
			delete(r.jobs, slot)
		}
	}
	slot := referenceSlot{bg: bg, scope: scope}
	if j := r.jobs[slot]; j != nil {
		if j.token == token {
			return j
		}
		j.cancel()
		delete(r.jobs, slot)
	}
	jobCtx, cancel := context.WithCancel(context.Background())
	j := &categoryReferenceJob{token: token, done: make(chan struct{}), cancel: cancel}
	if !bg.Go(ctx, func(jctx context.Context) {
		jctx, stop := context.WithCancel(jctx)
		defer stop()
		defer context.AfterFunc(jobCtx, stop)()
		ref, err := run(jctx, func(share float64) { j.share.Store(math.Float64bits(share)) })
		if err == nil {
			err = jctx.Err()
		}
		j.ref, j.err = ref, err
		if err != nil {
			r.drop(slot, j)
		}
		close(j.done)
	}) {
		cancel()
		return nil
	}
	r.jobs[slot] = j
	return j
}

// drop takes j out of slot, unless a newer job holds it.
func (r *referenceJobs) drop(slot referenceSlot, j *categoryReferenceJob) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.jobs[slot] == j {
		delete(r.jobs, slot)
	}
	j.cancel()
}
