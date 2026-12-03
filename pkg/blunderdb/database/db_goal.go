package database

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// The progression goal lives in the metadata table under its own keys: it
// follows the library file, needs no schema, and stays out of the keys an
// export carries (issuance.CarriedMetadataKeys is an allow-list).
const (
	goalKeyTarget = "goal_pr"
	goalKeyWeeks  = "goal_weeks"
	goalKeySetAt  = "goal_set_at"
)

// LoadGoal returns the stored progression goal, or nil when none is set.
func (d *Database) LoadGoal() (*domain.ProgressionGoal, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	all, err := d.store.Metadata().Load(context.Background(), "")
	if err != nil {
		return nil, err
	}
	target, errT := strconv.ParseFloat(all[goalKeyTarget], 64)
	weeks, errW := strconv.Atoi(all[goalKeyWeeks])
	if errT != nil || errW != nil || weeks <= 0 || target <= 0 {
		return nil, nil
	}
	return &domain.ProgressionGoal{Target: target, Weeks: weeks, SetAt: all[goalKeySetAt]}, nil
}

// SaveGoal stores the goal, dated today, and returns it.
func (d *Database) SaveGoal(target float64, weeks int) (*domain.ProgressionGoal, error) {
	if math.IsNaN(target) || math.IsInf(target, 0) || target <= 0 || weeks <= 0 {
		return nil, fmt.Errorf("%w: a goal needs a positive PR and a positive number of weeks", storage.ErrInvalid)
	}
	goal := &domain.ProgressionGoal{Target: target, Weeks: weeks, SetAt: time.Now().Format("2006-01-02")}

	d.mu.Lock()
	defer d.mu.Unlock()
	err := d.store.Metadata().Save(context.Background(), "", map[string]string{
		goalKeyTarget: strconv.FormatFloat(target, 'f', -1, 64),
		goalKeyWeeks:  strconv.Itoa(weeks),
		goalKeySetAt:  goal.SetAt,
	})
	if err != nil {
		return nil, err
	}
	return goal, nil
}

// ClearGoal removes the goal. The rows stay, emptied: LoadGoal reads them as
// no goal.
func (d *Database) ClearGoal() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.store.Metadata().Save(context.Background(), "", map[string]string{
		goalKeyTarget: "", goalKeyWeeks: "", goalKeySetAt: "",
	})
}
