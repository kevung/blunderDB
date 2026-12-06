package database

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
)

// MergeFile merges the library stored at path into this one by TransferTo
// (ADR-0125): what opts selects in the file, families left behind included,
// as `transfer --from <path>` would copy it. The file is read through a
// snapshot taken into a working folder, so that nothing is written to it —
// the migration an older file needs happens on the snapshot. A protected
// copy (.dbx) is opened into an ordinary file first (OpenProtectedCopy).
// The desktop's task tracker lists it.
func (d *Database) MergeFile(ctx context.Context, path string, opts ExportOptions) (ingest.TransferReport, error) {
	return tracked(d, TaskImport, path, d.CancelImport, func() (ingest.TransferReport, error) {
		return d.mergeFile(ctx, path, opts)
	})
}

func (d *Database) mergeFile(ctx context.Context, path string, opts ExportOptions) (ingest.TransferReport, error) {
	if d.IsOpenDatabase(path) {
		return ingest.TransferReport{}, ErrImportIsOpenDatabase
	}
	if IsProtectedCopy(path) {
		return ingest.TransferReport{}, fmt.Errorf("%s is a protected copy: open it with its password first", path)
	}
	dir, err := os.MkdirTemp("", "blunderdb-merge-*")
	if err != nil {
		return ingest.TransferReport{}, fmt.Errorf("merge: create a working folder: %w", err)
	}
	defer func() {
		if rmErr := os.RemoveAll(dir); rmErr != nil {
			slog.Warn("merge: removing the working folder", "dir", dir, "err", rmErr)
		}
	}()
	snapshot := filepath.Join(dir, "source.db")
	if err := snapshotLibrary(path, snapshot); err != nil {
		return ingest.TransferReport{}, err
	}
	src := NewDatabase()
	if err := src.OpenDatabase(snapshot); err != nil {
		return ingest.TransferReport{}, fmt.Errorf("merge: open %s: %w", path, err)
	}
	defer src.Close()
	return src.TransferTo(ctx, d, opts)
}

// snapshotLibrary writes a consistent copy of the library at path to out,
// its write-ahead log folded in, without writing to path.
func snapshotLibrary(path, out string) error {
	db, err := openExistingSQLite(path)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.Exec(`VACUUM INTO ?`, out); err != nil {
		return fmt.Errorf("merge: read %s: %w", path, err)
	}
	return nil
}

// MergeFileWithout is MergeFile for the desktop: the merge's default
// families (WholeFileMerge) but those keyed in without, told in the figures
// of CommitImportDatabase so that one account shows either merge. "merged"
// counts the positions already held that the file completed or confirmed.
func (d *Database) MergeFileWithout(path string, without []string) (map[string]interface{}, error) {
	opts, err := WithoutFamilies(WholeFileMerge(), without)
	if err != nil {
		return nil, err
	}
	rep, err := d.MergeFile(context.Background(), path, opts)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, wrapImportCancelled(err)
		}
		return nil, err
	}
	d.RefreshSearchStatistics()
	im := rep.Imported
	added := len(im.CreatedPositions)
	return map[string]interface{}{
		"added":                     added,
		"merged":                    max(im.SavedPositions-added, 0),
		"skipped":                   0,
		"total":                     rep.Exported.Positions,
		"matches":                   im.Matches,
		"matchesKnown":              im.SkippedDuplicates,
		"tournaments":               im.Tournaments,
		"directions":                im.Directions,
		"rencontres":                im.Rencontres,
		"transcriptions":            im.Transcriptions,
		"aliases":                   im.Aliases,
		"unreadable":                im.Unreadable,
		"collections":               im.Collections,
		"livingCollectionsFrozen":   im.LivingCollectionsFrozen,
		"livingCollectionsOnManual": im.LivingCollectionsOnManual,
		"lessons":                   im.Lessons,
		"decks":                     im.Decks,
		"filters":                   im.Filters,
		"createdPositionIDs":        im.CreatedPositions,
	}, nil
}
