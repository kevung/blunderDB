package database

import (
	"context"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// A library whose plans of play were labelled by older rules
// (engine.GameTypeRulesVersion) would keep showing plans this binary no
// longer computes until a `blunderdb repair`. The relabelling runs instead
// with the library open: in the background on the desktop, before the
// match statistics fill it invalidates (runMatchStatsFill); synchronously
// in the CLI, at open (RelabelStaleGameTypes); at start in the daemon
// (server.fillMatchStats). A read-only library is never relabelled.

// gameTypeRelabeller is the SQLite store's lot-by-lot relabelling.
type gameTypeRelabeller interface {
	GameTypesStale(ctx context.Context) (bool, error)
	CountPositions(ctx context.Context) (int, error)
	ReclassifyGameTypeLot(ctx context.Context, after int64) (int64, int, error)
	FinishGameTypeRules(ctx context.Context, changed bool) error
}

// gameTypesStale reports whether the open, writable library needs its plans
// of play relabelled. The caller holds mu.
func (d *Database) gameTypesStale(ctx context.Context) bool {
	if d.db == nil || d.store == nil || d.readOnly {
		return false
	}
	r, ok := d.store.(gameTypeRelabeller)
	if !ok {
		return false
	}
	stale, err := r.GameTypesStale(ctx)
	return err == nil && stale
}

// relabelGameTypeLots relabels the library lot by lot, each lot under a read
// hold of mu as fillMatchStatsLots does; keep, nil for none, is asked under
// that hold whether the lot may still write. progress gets the positions read
// out of the total. It returns how many rows changed.
func (d *Database) relabelGameTypeLots(ctx context.Context, keep func() bool, progress func(done, total int)) (int, error) {
	d.mu.RLock()
	if d.db == nil || d.readOnly || (keep != nil && !keep()) {
		d.mu.RUnlock()
		return 0, nil
	}
	r, ok := d.store.(gameTypeRelabeller)
	if !ok {
		d.mu.RUnlock()
		return 0, nil
	}
	total, err := r.CountPositions(ctx)
	d.mu.RUnlock()
	if err != nil {
		return 0, err
	}
	var after int64
	done, changed := 0, 0
	for {
		if err := ctx.Err(); err != nil {
			return changed, err
		}
		d.mu.RLock()
		if d.db == nil || (keep != nil && !keep()) {
			d.mu.RUnlock()
			return changed, ErrDatabaseChanged
		}
		last, n, err := r.ReclassifyGameTypeLot(ctx, after)
		if err == nil && last == 0 {
			err = r.FinishGameTypeRules(ctx, changed > 0)
			d.mu.RUnlock()
			return changed, err
		}
		d.mu.RUnlock()
		if err != nil {
			return changed, err
		}
		changed += n
		after = last
		done = min(done+sqlshared.GameTypeLot, total)
		if progress != nil {
			progress(done, total)
		}
	}
}

// RelabelStaleGameTypes relabels the open library's plans of play when they
// were written by other rules than this binary's, and returns how many rows
// changed. The CLI calls it at open, so its reads answer with today's labels.
// A function, not a method: the desktop runs the background path instead, and
// Wails binds every method of the handle.
func RelabelStaleGameTypes(d *Database) (int, error) {
	ctx := context.Background()
	d.mu.RLock()
	stale := d.gameTypesStale(ctx)
	d.mu.RUnlock()
	if !stale {
		return 0, nil
	}
	return d.relabelGameTypeLots(ctx, nil, nil)
}
