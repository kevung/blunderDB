package sqlshared

import (
	"context"
	"errors"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// ReaderFloor returns the recorded storage.MinReaderVersionKey, "" when the
// database predates it. The metadata table is global in both schemas, so the
// floor is one value per database, never per tenant.
func ReaderFloor(ctx context.Context, db Execer) (string, error) {
	var floor string
	err := db.QueryRow(ctx, `SELECT value FROM metadata WHERE key = ?`, storage.MinReaderVersionKey).Scan(&floor)
	if errors.Is(err, ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", errf(db, "read "+storage.MinReaderVersionKey, err)
	}
	return floor, nil
}

// CheckReaderFloor refuses a database whose recorded floor is newer than the
// schema this binary speaks (storage.ErrDatabaseTooNew). Read only.
func CheckReaderFloor(ctx context.Context, db Execer) error {
	floor, err := ReaderFloor(ctx, db)
	if err != nil {
		return err
	}
	return storage.CheckReaderFloor(floor)
}

// RaiseReaderFloor raises the stored reader floor to domain.MinReaderVersion
// on a database open for writing, never lowering it. It writes only when
// the value changes: an open with nothing to raise leaves the database as it was.
func RaiseReaderFloor(ctx context.Context, db Execer) error {
	return RaiseReaderFloorTo(ctx, db, domain.MinReaderVersion)
}

// RaiseReaderFloorForAnalysis raises the floor to what the blob of a needs
// to be read and scored (domain.CubelessReaderVersion when it carries a cube
// analysis, whose cubeless equities an older binary writes wrong;
// domain.CheckerScoringReaderVersion when it carries
// per-source checker evaluations: a reader older than it would score them
// across engines; domain.XGLevelsReaderVersion when it carries an
// "XG Roller+" entry, which an older one does not rank), in the caller's transaction; an analysis any reader
// reads costs nothing.
func RaiseReaderFloorForAnalysis(ctx context.Context, db Execer, a *domain.PositionAnalysis) error {
	switch {
	case a == nil:
		return nil
	case a.DoublingCubeAnalysis != nil || len(a.AllCubeAnalyses) > 0:
		return RaiseReaderFloorTo(ctx, db, domain.CubelessReaderVersion)
	case engine.HasXGRollerPlus(a):
		return RaiseReaderFloorTo(ctx, db, domain.XGLevelsReaderVersion)
	case len(a.AllCheckerAnalyses) > 0:
		return RaiseReaderFloorTo(ctx, db, domain.CheckerScoringReaderVersion)
	}
	return nil
}

// RaiseReaderFloorForMatch raises the floor to domain.MatchResultReaderVersion
// when m carries a known result, in the caller's transaction; a match whose
// result is unknown costs nothing.
func RaiseReaderFloorForMatch(ctx context.Context, db Execer, m *domain.Match) error {
	if m == nil || m.FinalScore == nil {
		return nil
	}
	return RaiseReaderFloorTo(ctx, db, domain.MatchResultReaderVersion)
}

// RaiseReaderFloorTo records storage.RaisedReaderFloorTo(stored, floor),
// writing only when the value changes.
func RaiseReaderFloorTo(ctx context.Context, db Execer, to string) error {
	floor, err := ReaderFloor(ctx, db)
	if err != nil {
		return err
	}
	raised := storage.RaisedReaderFloorTo(floor, to)
	if raised == floor {
		return nil
	}
	if _, err := db.Exec(ctx, upsertMetadataSQL, storage.MinReaderVersionKey, raised); err != nil {
		return errf(db, "record "+storage.MinReaderVersionKey, err)
	}
	return nil
}
