package database

import (
	"context"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// RepairXGCheckerSides lists, and with apply swaps back, the candidates'
// chances of the XG checker analyses pasted with the top player on roll that
// were stored on the wrong side (storage.RepairXGCheckerSides). Never
// automatic: opening a file must not rewrite its analyses.
func (d *Database) RepairXGCheckerSides(apply bool) (storage.XGCheckerSidesReport, error) {
	if apply {
		d.mu.Lock()
		defer d.mu.Unlock()
	} else {
		d.mu.RLock()
		defer d.mu.RUnlock()
	}
	if d.db == nil {
		return storage.XGCheckerSidesReport{}, fmt.Errorf("no database is currently open")
	}
	return storage.RepairXGCheckerSides(context.Background(), d.store, "", apply)
}
