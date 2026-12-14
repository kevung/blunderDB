package database

import (
	"context"
	"fmt"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

func (d *Database) sourceViews() (storage.SourceViewStore, error) {
	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}
	p, ok := d.store.(storage.SourceViewProvider)
	if !ok {
		return nil, fmt.Errorf("this backend keeps no source orientation: %w", storage.ErrUnsupported)
	}
	return p.PositionSourceViews(), nil
}

// SourceMoverSide is the side of its screen where the software a position was
// pasted from drew the player on roll ("bottom" or "top"), "" when the
// position has no source orientation.
func (d *Database) SourceMoverSide(positionID int64) (string, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	s, err := d.sourceViews()
	if err != nil {
		return "", err
	}
	return s.SourceMoverSide(context.Background(), "", positionID)
}

// SetSourceMoverSide records where the source drew the player on roll of a
// pasted position, replacing an earlier paste's; "" clears it.
func (d *Database) SetSourceMoverSide(positionID int64, side string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, err := d.sourceViews()
	if err != nil {
		return err
	}
	return s.SetSourceMoverSide(context.Background(), "", positionID, side)
}
