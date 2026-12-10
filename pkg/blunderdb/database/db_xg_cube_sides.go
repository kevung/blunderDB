package database

import (
	"context"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// RepairXGCubeSides lists, and with apply swaps back, the cube chances of the
// XG analyses pasted with O on roll that were stored on the wrong side
// (storage.RepairXGCubeSides). Never automatic: opening a file must not
// rewrite its analyses.
func (d *Database) RepairXGCubeSides(apply bool) (storage.XGCubeSidesReport, error) {
	if apply {
		d.mu.Lock()
		defer d.mu.Unlock()
	} else {
		d.mu.RLock()
		defer d.mu.RUnlock()
	}
	if d.db == nil {
		return storage.XGCubeSidesReport{}, fmt.Errorf("no database is currently open")
	}
	return storage.RepairXGCubeSides(context.Background(), d.store, "", apply)
}
