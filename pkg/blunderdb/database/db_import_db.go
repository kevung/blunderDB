package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/cubeless"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/former"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/mets"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlite"
)

// ErrImportCancelled is returned by CommitImportDatabase when the user cancels
// via CancelImport — an outcome asked for, not a failure. The returned error
// also wraps the context's own, so errors.Is matches either.
var ErrImportCancelled = errors.New("import cancelled by user")

// wrapImportCancelled builds the error CommitImportDatabase returns once
// ctx.Err() is non-nil, wrapping both errors. Separate so it is testable
// without racing a real CancelImport against a commit.
func wrapImportCancelled(ctxErr error) error {
	return fmt.Errorf("%w: %w", ErrImportCancelled, ctxErr)
}

// sourcePositionScalarColumns is the SELECT-list fragment for the scalar
// columns a compact-state row needs (decision type, dice, cube, score,
// jacoby, beaver), qualified with alias (e.g. "p." or ""), selected alongside
// id/state so decodeSourcePosition needs no query per compact row. A pre-2.2.0
// database holds no compact row, so its NULL stand-ins are never read; they
// only keep the SELECT valid.
func sourcePositionScalarColumns(importDB *sql.DB, alias string) string {
	if !queryable(importDB, `SELECT decision_type FROM position LIMIT 1`) {
		return "NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL"
	}
	cols := []string{"decision_type", "player_on_roll", "dice_1", "dice_2",
		"cube_value", "cube_owner", "score_1", "score_2", "has_jacoby", "has_beaver"}
	qualified := make([]string, len(cols))
	for i, c := range cols {
		qualified[i] = alias + c
	}
	return strings.Join(qualified, ", ")
}

// sourcePositionQuery selects (id, state, the ten scalar columns
// sourcePositionScalarColumns lists, individually_imported, flagged) from the
// database being imported. A source without the flagged column marks nothing.
//
// Before 2.13.0 the flag is derived exactly as the 2.12.0→2.13.0 migration
// derives it (no move reaches the position), so migrating in place and
// importing elsewhere agree on provenance.
func sourcePositionQuery(importDB *sql.DB) string {
	flagged := "0"
	if queryable(importDB, `SELECT flagged FROM position LIMIT 1`) {
		flagged = "flagged"
	}
	if queryable(importDB, `SELECT individually_imported FROM position LIMIT 1`) {
		return `SELECT id, state, ` + sourcePositionScalarColumns(importDB, "") + `, individually_imported, ` + flagged + ` FROM position ORDER BY id`
	}
	if queryable(importDB, `SELECT 1 FROM move LIMIT 1`) {
		slog.Debug("import database predates individually_imported; deriving it from the move graph")
		return `SELECT p.id, p.state, ` + sourcePositionScalarColumns(importDB, "p.") + `,
			       NOT EXISTS (SELECT 1 FROM move m WHERE m.position_id = p.id), ` + flagged + `
			FROM position p ORDER BY p.id`
	}
	// No move table at all: the database holds no matches, so every position in
	// it stands on its own. This is the same rule as the derivation above, taken
	// to its limit.
	slog.Debug("import database has no move table; all its positions are individually imported")
	return `SELECT id, state, ` + sourcePositionScalarColumns(importDB, "") + `, 1, ` + flagged + ` FROM position ORDER BY id`
}

// queryable reports whether q runs against db — used to probe for a column or a
// table that older schema versions may not have.
func queryable(db *sql.DB, q string) bool {
	var dummy int
	err := db.QueryRow(q).Scan(&dummy)
	return err == nil || err == sql.ErrNoRows
}

// checkImportableVersion allows a database to be imported into another when
// its schema major version is the same or older: the importer reads the source
// with the current code, which knows every past major and none of the future
// ones. Compared numerically (parseVersion): as strings, "10" sorts before "2".
func checkImportableVersion(importVersion, currentVersion string) error {
	iv, err := parseVersion(importVersion)
	if err != nil {
		return fmt.Errorf("import database version %q: %w", importVersion, err)
	}
	cv, err := parseVersion(currentVersion)
	if err != nil {
		return fmt.Errorf("current database version %q: %w", currentVersion, err)
	}
	if iv[0] > cv[0] {
		return fmt.Errorf("cannot import from a newer major database version (import: %s, current: %s)", importVersion, currentVersion)
	}
	return nil
}

// decodeSourcePosition reconstructs a Position from a source row. Full-JSON
// state is self-describing; compact state holds only the board, so dice,
// score, cube and decision type come from the row's scalar columns (dt … hb,
// see sourcePositionScalarColumns). Zeroing them would make
// positionIdentityJSON miss the existing row and duplicate every position.
// A corrupt row with compact state but NULL columns degrades to a board-only
// Position rather than aborting the import.
func decodeSourcePosition(state string, dt, por, d1, d2, cv, co, s1, s2, hj, hb sql.NullInt64) (Position, error) {
	var pos Position
	if !isCompactState(state) {
		if err := json.Unmarshal([]byte(state), &pos); err != nil {
			return Position{}, err
		}
		return pos, nil
	}
	pos.Board = decodeBoardCompact(state)
	pos.DecisionType = int(dt.Int64)
	pos.PlayerOnRoll = int(por.Int64)
	pos.Dice = [2]int{int(d1.Int64), int(d2.Int64)}
	pos.Cube = Cube{Owner: int(co.Int64), Value: int(cv.Int64)}
	pos.Score = [2]int{int(s1.Int64), int(s2.Int64)}
	pos.HasJacoby = int(hj.Int64)
	pos.HasBeaver = int(hb.Int64)
	return pos, nil
}

// queryer is what the source-side readers need of the database being
// imported. The source is read as a file of any past schema, which the
// contract cannot read without migrating it; the receiver goes through the
// contract alone.
type queryer interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

// loadJoinedCommentText returns a position's full comment text: every row, in
// a stable order, joined as storage/sqlshared's loadCommentText joins them. A
// position can carry several comment rows; comparing one arbitrary row
// misjudges what is "already present".
func loadJoinedCommentText(db queryer, positionID int64) (string, error) {
	rows, err := db.Query(`SELECT text FROM comment WHERE position_id = ? AND text != '' ORDER BY id ASC`, positionID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var parts []string
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return "", err
		}
		parts = append(parts, text)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return strings.Join(parts, "\n\n"), nil
}

// importedComment is one comment row of a database being imported.
type importedComment struct{ text, author, origin, signature string }

// sourceCommentColumns says which of the comment columns added over time the
// database being imported has: an older file lacks them.
type sourceCommentColumns struct{ author, origin, signature bool }

func readSourceCommentColumns(db *sql.DB) sourceCommentColumns {
	has := func(col string) bool {
		var n int
		err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('comment') WHERE name = ?`, col).Scan(&n)
		return err == nil && n > 0
	}
	return sourceCommentColumns{author: has("author"), origin: has("origin"), signature: has("signature")}
}

// loadImportedComments returns a source position's non-empty comment rows in
// id order, each with the author, origin and signature the source records:
// an import copies the producer's statement and never signs in the
// importer's name (ADR-0007, ADR-0099). A file that predates the origin
// column says nothing of it: unknown.
func loadImportedComments(db queryer, positionID int64, cols sourceCommentColumns) ([]importedComment, error) {
	author, origin, signature := `''`, `'unknown'`, `''`
	if cols.origin {
		origin = `COALESCE(origin, 'unknown')`
	}
	if cols.author {
		author = `COALESCE(author, '')`
	}
	if cols.signature {
		signature = `COALESCE(signature, '')`
	}
	rows, err := db.Query(`SELECT text, `+author+`, `+origin+`, `+signature+` FROM comment WHERE position_id = ? AND text != '' ORDER BY id ASC`, positionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []importedComment
	for rows.Next() {
		var c importedComment
		if err := rows.Scan(&c.text, &c.author, &c.origin, &c.signature); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ErrImportIsOpenDatabase refuses to merge the open library into itself.
var ErrImportIsOpenDatabase = errors.New("the file to import is the database already open")

// insertImportedComment appends c to positionID through the contract, as
// ingest.DBImporter does: the exact text (a signature covers it byte for
// byte), and the source's author, origin and signature — only a note that was
// the producer's own holds its position here as the user's (ADR-0099).
func insertImportedComment(ctx context.Context, stores storage.Stores, positionID int64, c importedComment) error {
	ctx = storage.WithCarriedComment(ctx, c.author, c.signature)
	_, err := stores.Comments().AddFrom(ctx, "", positionID, c.text, domain.CommentOrigin(c.origin))
	return err
}

// AnalyzeDatabaseFile counts what merging the native .db at importPath would
// bring (ingest.AnalyzeDB), writing nothing: the same figures, by the same
// code, as the daemon's /v1/imports.dbAnalyze.
func (d *Database) AnalyzeDatabaseFile(importPath string) (ingest.DBAnalysis, error) {
	if d.IsOpenDatabase(importPath) {
		return ingest.DBAnalysis{}, ErrImportIsOpenDatabase
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.db == nil {
		return ingest.DBAnalysis{}, fmt.Errorf("no database is currently open")
	}
	return ingest.AnalyzeDB(context.Background(), d.store, "", importPath)
}

// AnalyzeImportDatabase analyzes what would be imported without making changes.
func (d *Database) AnalyzeImportDatabase(importPath string) (map[string]interface{}, error) {
	if d.IsOpenDatabase(importPath) {
		return nil, ErrImportIsOpenDatabase
	}
	d.mu.RLock()
	defer d.mu.RUnlock()

	// Check that the current database is open
	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}
	// Open the import database
	importDB, err := openExistingSQLite(importPath)
	if err != nil {
		return nil, err
	}
	defer importDB.Close()
	return d.analyzeImportFrom(importDB, importPath)
}

// analyzeImportFrom is AnalyzeImportDatabase over a source already open.
// The caller holds d.mu.
func (d *Database) analyzeImportFrom(importDB *sql.DB, importPath string) (map[string]interface{}, error) {
	ctx := context.Background()
	// A source a newer blunderDB marked above this binary's schema may carry
	// rows this import would misread; it is refused before anything is read.
	if err := sqlite.CheckReaderFloor(context.Background(), importDB); err != nil {
		return nil, fmt.Errorf("import database: %w", err)
	}

	// Check the import database version
	var importDBVersion string
	err := importDB.QueryRow(`SELECT value FROM metadata WHERE key = 'database_version'`).Scan(&importDBVersion)
	if err != nil {
		return nil, fmt.Errorf("import database is invalid or missing version information")
	}

	currentDBVersion, err := d.store.Version(ctx)
	if err != nil {
		return nil, err
	}

	if err := checkImportableVersion(importDBVersion, currentDBVersion); err != nil {
		return nil, err
	}

	// Count total positions to import
	var totalPositions int
	err = importDB.QueryRow(`SELECT COUNT(*) FROM position`).Scan(&totalPositions)
	if err != nil {
		return nil, err
	}

	// OPTIMIZATION: Build a hash map of all current positions ONCE
	// This converts O(n²) to O(n) complexity
	currentPositionsMap, err := positionIdentityIndex(ctx, d.store.Positions())
	if err != nil {
		return nil, err
	}

	slog.Debug("built position index", "count", len(currentPositionsMap))

	// Analyze what would happen. Unlike sourcePositionQuery, no
	// individually_imported: this pass does not need it.
	rows, err := importDB.Query(`SELECT id, state, ` + sourcePositionScalarColumns(importDB, "") + ` FROM position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var positionsToAdd int
	var positionsToMerge int
	mergeIDs, skipIDs := []int64{}, []int64{}
	var positionsToSkip int

	for rows.Next() {
		var id int64
		var stateJSON string
		var dt, por, d1, d2, cv, co, s1, s2, hj, hb sql.NullInt64
		if err = rows.Scan(&id, &stateJSON, &dt, &por, &d1, &d2, &cv, &co, &s1, &s2, &hj, &hb); err != nil {
			slog.Warn("scanning position", "err", err)
			positionsToSkip++
			continue
		}

		importPosition, decErr := decodeSourcePosition(stateJSON, dt, por, d1, d2, cv, co, s1, s2, hj, hb)
		if decErr != nil {
			slog.Warn("unmarshalling position", "err", decErr)
			positionsToSkip++
			continue
		}

		importPositionJSON, err := positionIdentityJSON(importPosition)
		if err != nil {
			return nil, err
		}

		// OPTIMIZATION: O(1) hash map lookup instead of nested loop
		existingPositionID, existsInCurrent := currentPositionsMap[importPositionJSON]
		if !existsInCurrent {
			existingPositionID, existsInCurrent, err = heldByZobrist(d.store.Positions(), &importPosition)
			if err != nil {
				return nil, err
			}
		}

		if existsInCurrent {
			// Check if there's actually something to merge
			hasNewData := false

			// Check for analysis to merge
			var importAnalysisData []byte
			err = importDB.QueryRow(`SELECT data FROM analysis WHERE position_id = ?`, id).Scan(&importAnalysisData)
			if err == nil {
				existing, unreadable, existingErr := receiverAnalysis(ctx, d.store, existingPositionID)
				switch {
				case existingErr != nil:
				case existing == nil && !unreadable:
					// New analysis to add
					hasNewData = true
				default:
					// An unreadable blob here weighs as an empty analysis.
					var existingAnalysis domain.PositionAnalysis
					if existing != nil {
						existingAnalysis = *existing
					}
					importAnalysis, _ := decodeAnalysisFromStorage(importAnalysisData)
					if _, changed := engine.MergeImportedAnalysis(&existingAnalysis, &importAnalysis); changed {
						hasNewData = true
					}
				}
			}

			// Check for comments to merge, joining every row on both sides.
			importComment, err := loadJoinedCommentText(importDB, id)
			if err != nil {
				return nil, err
			}
			if importComment != "" {
				existingComment, err := d.store.Comments().Text(ctx, "", existingPositionID)
				if err != nil {
					return nil, err
				}

				trimmedImport := strings.TrimSpace(importComment)
				trimmedExisting := strings.TrimSpace(existingComment)

				if trimmedExisting == "" && trimmedImport != "" {
					// New comment to add
					hasNewData = true
				} else if trimmedImport != "" && !strings.Contains(trimmedExisting, trimmedImport) {
					// Comment text to merge
					hasNewData = true
				}
			}

			if hasNewData {
				positionsToMerge++
				if len(mergeIDs) < ingest.MaxPlannedIDs {
					mergeIDs = append(mergeIDs, existingPositionID)
				}
			} else {
				positionsToSkip++
				if len(skipIDs) < ingest.MaxPlannedIDs {
					skipIDs = append(skipIDs, existingPositionID)
				}
			}
		} else {
			positionsToAdd++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	matches, err := planImportMatches(ctx, importDB, d.store)
	if err != nil {
		return nil, err
	}

	result := map[string]interface{}{
		"toAdd":      positionsToAdd,
		"toMerge":    positionsToMerge,
		"toSkip":     positionsToSkip,
		"total":      totalPositions,
		"importPath": importPath,
		// The positions this library holds behind toMerge and toSkip, at most
		// ingest.MaxPlannedIDs of each, so a count opens what it counts.
		"mergeIDs": mergeIDs,
		"skipIDs":  skipIDs,
		// The keys CommitImportDatabase reports the same figures under.
		"matches":      matches.ToImport,
		"matchesKnown": matches.Known,
	}

	slog.Info("import analysis", "toAdd", positionsToAdd, "toMerge", positionsToMerge, "toSkip", positionsToSkip, "total", totalPositions)
	return result, nil
}

// importRun is the state CommitImportDatabase shares with the per-position
// steps it delegates: one transaction on the target, seen through the Storage
// contract, the read-only source, and the maps that tie source ids to target ids.
type importRun struct {
	ctx         context.Context
	stx         storage.Tx
	importDB    *sql.DB
	carrier     *mets.Carrier
	srcMET      map[int64]int64
	srcMETs     cubeless.Tables
	commentCols sourceCommentColumns
	targetOf    map[int64]int64
	// analysesSkipped counts the source analyses not merged because the
	// receiver's own blob for that position cannot be decoded: the position
	// is kept, its analysis left as it was. Nothing else is skipped: a
	// failure once the merge has begun may leave writes in the shared
	// transaction, so it aborts the import.
	analysesSkipped int
	// sourceVersion is the source's schema version, which tells whether its
	// gammonNet verdicts on take/pass positions are stale
	// (ingest.StaleResponseVerdict).
	sourceVersion string
}

// sourceAnalysis reads the source's analysis of position id, which stands
// as pos; sql.ErrNoRows when it has none or when ingest.StaleResponseVerdict
// leaves it behind.
func (r *importRun) sourceAnalysis(id int64, pos *Position) ([]byte, error) {
	var data []byte
	if err := r.importDB.QueryRow(`SELECT data FROM analysis WHERE position_id = ?`, id).Scan(&data); err != nil {
		return nil, err
	}
	if a, err := decodeAnalysisFromStorage(data); err == nil && ingest.StaleResponseVerdict(r.sourceVersion, pos, &a) {
		return nil, sql.ErrNoRows
	}
	return data, nil
}

// carryAnalysis merges the source's analysis of position id into the
// target's positionID through ingest.MergeDBAnalysis, the writer transfer and
// the server import use: the store derives the analysis columns, so the same
// content brings the same blunders and statistics whichever path carried it.
// It reports whether the target's analysis changed.
func (r *importRun) carryAnalysis(id, positionID int64, pos *Position) (bool, error) {
	data, err := r.sourceAnalysis(id, pos)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			slog.Warn("reading import analysis", "positionID", id, "err", err)
		}
		return false, nil
	}
	imported, err := decodeAnalysisFromStorage(data)
	if err != nil {
		slog.Warn("decoding import analysis", "positionID", id, "err", err)
		return false, nil
	}
	former.Analysis(pos, &imported, former.Source{Version: r.sourceVersion, Tables: r.srcMETs, MET: r.srcMET[id]})
	unreadable, err := r.receiverBlobUnreadable(positionID)
	if err != nil {
		return false, err
	}
	if unreadable {
		r.analysesSkipped++
		return false, nil
	}
	met, err := r.carrier.Target(r.ctx, r.srcMET[id])
	if err != nil {
		return false, err
	}
	return ingest.MergeDBAnalysis(r.ctx, r.stx, "", positionID, &imported, met)
}

// receiverBlobUnreadable reports whether the target holds an analysis of
// positionID it cannot decode. It is checked before the merge writes anything,
// so skipping that position leaves the transaction as it was.
func (r *importRun) receiverBlobUnreadable(positionID int64) (bool, error) {
	_, unreadable, err := receiverAnalysis(r.ctx, r.stx, positionID)
	if unreadable {
		slog.Warn("analysis held here is unreadable; import leaves it", "positionID", positionID)
	}
	return unreadable, err
}

// receiverAnalysis reads the target's analysis of positionID through the
// contract: nil when it holds none, unreadable when it holds one that cannot
// be decoded. Load fails alike on a failed read and on an undecodable row;
// LoadMany leaves the latter out without failing, which tells them apart.
func receiverAnalysis(ctx context.Context, stores storage.Stores, positionID int64) (*domain.PositionAnalysis, bool, error) {
	a, err := stores.Analyses().Load(ctx, "", positionID)
	if err == nil {
		return a, false, nil
	}
	if errors.Is(err, storage.ErrNotFound) {
		return nil, false, nil
	}
	if _, lerr := stores.Analyses().LoadMany(ctx, "", []int64{positionID}); lerr != nil {
		return nil, false, fmt.Errorf("reading analysis of position %d: %w", positionID, lerr)
	}
	return nil, true, nil
}

// mergeExisting folds a source position the target already holds into it:
// provenance flag, analysis, then comments. It reports whether anything changed.
func (r *importRun) mergeExisting(id, existingPositionID int64, importPosition *Position, sourceIndividual bool) (bool, error) {
	importDB, commentCols := r.importDB, r.commentCols
	r.targetOf[id] = existingPositionID
	var err error
	hasMerged := false

	// Provenance is sticky (ADR-0001): an individually-imported source
	// position raises the flag on the position we already hold, and a
	// source position that was not individually imported never lowers it.
	if sourceIndividual {
		if err := r.stx.Positions().SetIndividuallyImported(r.ctx, "", existingPositionID, true); err != nil {
			slog.Warn("marking position individually imported", "positionID", existingPositionID, "err", err)
		}
	}

	raised := false
	if importPosition.Flagged {
		if raised, err = r.stx.Positions().RaiseFlag(r.ctx, "", importPosition); err != nil {
			slog.Warn("marking position flagged", "positionID", existingPositionID, "err", err)
		}
	}

	importPosition.IndividuallyImported = sourceIndividual
	written, err := r.carryAnalysis(id, existingPositionID, importPosition)
	if err != nil {
		return false, err
	}
	hasMerged = written || raised

	// Merge comments: each imported row is appended, with its
	// author, when the target's joined text does not already contain
	// it, as ingest.DBImporter does: existing rows are never
	// rewritten.
	importComments, err := loadImportedComments(importDB, id, commentCols)
	if err != nil {
		slog.Warn("reading import comment", "positionID", id, "err", err)
	} else if len(importComments) > 0 {
		existingComment, err := r.stx.Comments().Text(r.ctx, "", existingPositionID)
		if err != nil {
			slog.Warn("reading existing comment", "positionID", existingPositionID, "err", err)
		}
		for _, c := range importComments {
			trimmed := strings.TrimSpace(c.text)
			if err != nil || trimmed == "" || strings.Contains(existingComment, trimmed) {
				continue
			}
			if ierr := insertImportedComment(r.ctx, r.stx, existingPositionID, c); ierr != nil {
				slog.Warn("inserting comment for position", "positionID", existingPositionID, "err", ierr)
				continue
			}
			hasMerged = true
			if existingComment == "" {
				existingComment = trimmed
			} else {
				existingComment += "\n\n" + trimmed
			}
		}
	}
	return hasMerged, nil
}

// addNew writes a source position the target does not hold, with its analysis
// and comments. It reports false (and no error) when the position row itself
// could not be inserted.
func (r *importRun) addNew(id int64, importPosition *Position, sourceIndividual bool) (bool, error) {
	ctx, stx, importDB, commentCols := r.ctx, r.stx, r.importDB, r.commentCols
	importPosition.IndividuallyImported = sourceIndividual
	newPositionID, err := stx.Positions().Save(ctx, "", importPosition)
	if err != nil {
		slog.Warn("inserting position", "err", err)
		return false, nil
	}
	r.targetOf[id] = newPositionID

	if _, err := r.carryAnalysis(id, newPositionID, importPosition); err != nil {
		return false, err
	}

	// Copy every comment row, each with its author.
	importComments, err := loadImportedComments(importDB, id, commentCols)
	if err != nil {
		slog.Warn("reading import comment", "positionID", id, "err", err)
	}
	for _, c := range importComments {
		if err := insertImportedComment(ctx, stx, newPositionID, c); err != nil {
			slog.Warn("inserting comment for new position", "positionID", newPositionID, "err", err)
		}
	}

	return true, nil
}

// CommitImportDatabase performs the actual import within a transaction (ACID)
// The desktop's task tracker lists it (TaskTracker).
func (d *Database) CommitImportDatabase(importPath string) (map[string]interface{}, error) {
	return tracked(d, TaskImport, importPath, d.CancelImport, func() (map[string]interface{}, error) { return d.commitImportDatabase(importPath) })
}

// commitImportDatabase is CommitImportDatabase without the tracker.
func (d *Database) commitImportDatabase(importPath string) (map[string]interface{}, error) {
	return d.CommitImportDatabaseCapped(importPath, 0)
}

// CommitImportDatabaseCapped is CommitImportDatabase carrying at most
// maxPositions of the source's positions (0: all of them) by the daemon's
// rule, ingest.PlanCap; the result counts what it left out ("leftOut",
// "matchesLeftOut", "collectionsLeftOut", "lessonsLeftOut", "decksLeftOut").
func (d *Database) CommitImportDatabaseCapped(importPath string, maxPositions int) (map[string]interface{}, error) {
	if maxPositions < 0 {
		return nil, fmt.Errorf("maxPositions must not be negative, got %d", maxPositions)
	}
	if d.IsOpenDatabase(importPath) {
		return nil, ErrImportIsOpenDatabase
	}
	ctx, done := d.beginCancellableImport()
	defer done()

	d.mu.Lock()
	defer d.mu.Unlock()

	// Check that the current database is open
	if d.db == nil {
		return nil, fmt.Errorf("no database is currently open")
	}

	// One transaction on the target, through the Storage contract: every
	// write of the import lands or none does.
	stx, err := d.store.BeginTx(ctx)
	if err != nil {
		return nil, err
	}

	// Every return before the commit rolls back, whatever error it carries
	// (a refused version, a failed read, a cancellation): none leaves the
	// transaction holding a connection.
	committed := false
	defer func() {
		if !committed {
			_ = stx.Rollback()
			if ctx.Err() != nil {
				slog.Info("transaction rolled back due to user cancellation")
			} else {
				slog.Warn("transaction rolled back due to error")
			}
		}
	}()

	// Open the import database
	importDB, err := openExistingSQLite(importPath)
	if err != nil {
		return nil, err
	}
	defer importDB.Close()
	// A source a newer blunderDB marked above this binary's schema may carry
	// rows this import would misread; it is refused before anything is read.
	if err := sqlite.CheckReaderFloor(context.Background(), importDB); err != nil {
		return nil, fmt.Errorf("import database: %w", err)
	}
	commentCols := readSourceCommentColumns(importDB)

	// Check the import database version
	var importDBVersion string
	err = importDB.QueryRow(`SELECT value FROM metadata WHERE key = 'database_version'`).Scan(&importDBVersion)
	if err != nil {
		return nil, fmt.Errorf("import database is invalid or missing version information")
	}

	currentDBVersion, err := stx.Metadata().Version(ctx, "")
	if err != nil {
		return nil, err
	}

	if err := checkImportableVersion(importDBVersion, currentDBVersion); err != nil {
		return nil, err
	}

	// First, count total positions to import
	var totalPositions int
	err = importDB.QueryRow(`SELECT COUNT(*) FROM position`).Scan(&totalPositions)
	if err != nil {
		return nil, err
	}

	// The tables the source's analyses cite travel with them (ADR-0068,
	// rule 5). A failure to carry one fails the import: the analysis would be
	// read as valued with Kazaross-XG2.
	carrier, srcMET, srcMETs, err := readImportMETs(ctx, importDB, stx)
	if err != nil {
		return nil, err
	}

	// OPTIMIZATION: Build a hash map of all current positions ONCE
	// This converts O(n²) to O(n) complexity
	currentPositionsMap, err := positionIdentityIndex(ctx, stx.Positions())
	if err != nil {
		return nil, err
	}

	slog.Debug("built position index for commit", "count", len(currentPositionsMap))

	srcCollections, err := readImportCollections(ctx, importDB)
	if err != nil {
		return nil, err
	}
	srcLessons, err := readImportLessons(ctx, importDB)
	if err != nil {
		return nil, err
	}
	srcDecks, err := readImportDecks(ctx, importDB)
	if err != nil {
		return nil, err
	}
	plan, err := planImportCap(ctx, importDB, stx, maxPositions, commentCols, srcCollections, srcLessons, srcDecks)
	if err != nil {
		return nil, err
	}
	srcCollections = plan.KeepCollections(srcCollections)
	srcLessons = plan.KeepLessons(srcLessons)
	srcDecks = plan.KeepDecks(srcDecks)

	// Load all positions from the import database, carrying their provenance.
	rows, err := importDB.Query(sourcePositionQuery(importDB))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var positionsAdded int
	var positionsMerged int
	var positionsSkipped int
	// targetOf maps each source position id to the id it holds here, for the
	// collections merged after the positions.
	targetOf := map[int64]int64{}
	run := &importRun{ctx: ctx, stx: stx, importDB: importDB, carrier: carrier, srcMET: srcMET, srcMETs: srcMETs, commentCols: commentCols, targetOf: targetOf, sourceVersion: importDBVersion}

	for rows.Next() {
		// Check for cancellation
		if err = ctx.Err(); err != nil {
			slog.Info("import cancelled by user during processing")
			return nil, wrapImportCancelled(err)
		}

		var id int64
		var stateJSON string
		var dt, por, d1, d2, cv, co, s1, s2, hj, hb sql.NullInt64
		var sourceIndividual, sourceFlagged bool
		if err = rows.Scan(&id, &stateJSON, &dt, &por, &d1, &d2, &cv, &co, &s1, &s2, &hj, &hb, &sourceIndividual, &sourceFlagged); err != nil {
			slog.Warn("scanning position", "err", err)
			continue
		}
		if plan.Positions[id] {
			continue
		}

		importPosition, decErr := decodeSourcePosition(stateJSON, dt, por, d1, d2, cv, co, s1, s2, hj, hb)
		if decErr != nil {
			slog.Warn("unmarshalling position", "err", decErr)
			continue
		}
		// The source tool's study mark travels, and holds the position in the
		// target as it does in the source (ADR-0006).
		importPosition.Flagged = importPosition.Flagged || sourceFlagged

		importPositionJSON, err := positionIdentityJSON(importPosition)
		if err != nil {
			return nil, err
		}

		// OPTIMIZATION: O(1) hash map lookup instead of nested loop
		existingPositionID, existsInCurrent := currentPositionsMap[importPositionJSON]
		if !existsInCurrent {
			// Read through the transaction: a source that holds the same
			// position twice (pre-2.0.0 databases were never deduplicated) must
			// see the row this very import inserted a moment ago.
			existingPositionID, existsInCurrent, err = heldByZobrist(stx.Positions(), &importPosition)
			if err != nil {
				return nil, err
			}
		}

		if existsInCurrent {
			var changed bool
			if changed, err = run.mergeExisting(id, existingPositionID, &importPosition, sourceIndividual); err != nil {
				return nil, err
			}
			if changed {
				positionsMerged++
			} else {
				positionsSkipped++
			}
		} else {
			var added bool
			if added, err = run.addNew(id, &importPosition, sourceIndividual); err != nil {
				return nil, err
			}
			if added {
				positionsAdded++
			} else {
				positionsSkipped++
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	matches, err := mergeImportMatches(ctx, importDB, stx, targetOf, plan.Matches)
	if err != nil {
		return nil, err
	}
	maps := ingest.RowMaps{Positions: targetOf, Matches: matches.MatchMap, Tournaments: matches.TournamentMap}

	merged, err := ingest.MergeCollections(ctx, stx, "", srcCollections, maps)
	if err != nil {
		return nil, err
	}
	lessons, err := ingest.MergeLessons(ctx, stx, "", srcLessons, srcCollections, targetOf)
	if err != nil {
		return nil, err
	}
	decks, err := ingest.MergeDecks(ctx, stx, "", srcDecks, srcCollections, maps)
	if err != nil {
		return nil, err
	}

	// Final check for cancellation before committing
	if err = ctx.Err(); err != nil {
		slog.Info("import cancelled by user before commit")
		return nil, wrapImportCancelled(err)
	}

	// Commit the transaction - this makes all changes atomic
	err = stx.Commit()
	if err != nil {
		return nil, err
	}
	committed = true
	// The rows written above carry their blob alone; derive their provenance
	// now rather than on the next open.
	if err := d.backfillAnalysisProvenance(ctx); err != nil {
		return nil, err
	}

	result := map[string]interface{}{
		"added":   positionsAdded,
		"merged":  positionsMerged,
		"skipped": positionsSkipped,
		"total":   totalPositions,
		// Positions past maxPositions, and the matches that reach one of them.
		"leftOut":            len(plan.Positions),
		"matchesLeftOut":     matches.LeftOut,
		"collectionsLeftOut": len(plan.Collections),
		"lessonsLeftOut":     len(plan.Lessons),
		"decksLeftOut":       len(plan.Decks),
		// Analyses the receiver could not merge; their positions are counted above.
		"analysesSkipped": run.analysesSkipped,
		// The same figures as ingest.Summary on the daemon's imports.db.
		"collections":               merged.Changed,
		"livingCollectionsSkipped":  merged.LivingSkipped,
		"livingCollectionsFrozen":   merged.LivingFrozen,
		"livingCollectionsOnManual": merged.LivingOnManual,
		"matches":                   matches.Matches,
		"matchesKnown":              matches.Duplicates,
		"tournaments":               matches.Tournaments,
		"directions":                matches.Directions,
		"rencontres":                matches.Rencontres,
		"transcriptions":            matches.Transcriptions,
		"aliases":                   matches.Aliases,
		"unreadable":                matches.Unreadable,
		"lessons":                   lessons,
		"decks":                     len(decks),
	}

	slog.Info("import committed", "added", positionsAdded, "merged", positionsMerged, "skipped", positionsSkipped, "total", totalPositions)
	return result, nil
}

// planImportCap is ingest.PlanCap over the import source: each decodable
// position with its hash and whether it holds itself (individually imported,
// or bearing a comment the user wrote).
func planImportCap(ctx context.Context, importDB *sql.DB, stx storage.Stores, maxPositions int, commentCols sourceCommentColumns,
	colls []ingest.SourceCollection, lessons []*domain.Lesson, decks []ingest.SourceDeck) (ingest.CapPlan, error) {
	if maxPositions <= 0 {
		return ingest.CapPlan{}, nil
	}
	userNoted, err := userNotedPositions(ctx, importDB, commentCols)
	if err != nil {
		return ingest.CapPlan{}, err
	}
	positions, err := capPositions(ctx, importDB, userNoted)
	if err != nil {
		return ingest.CapPlan{}, err
	}
	itx, err := importDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ingest.CapPlan{}, err
	}
	defer itx.Rollback()
	return ingest.PlanCap(ctx, sqlite.WrapTx(itx), stx, "", positions, maxPositions, colls, lessons, decks)
}

// userNotedPositions returns the source positions bearing a comment the
// user wrote; a source from before comment origins has none.
func userNotedPositions(ctx context.Context, importDB *sql.DB, commentCols sourceCommentColumns) (map[int64]bool, error) {
	noted := map[int64]bool{}
	if !commentCols.origin {
		return noted, nil
	}
	rows, err := importDB.QueryContext(ctx, `SELECT DISTINCT position_id FROM comment WHERE origin = ?`, string(domain.CommentOriginUser))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		noted[id] = true
	}
	return noted, rows.Err()
}

// capPositions lists the source's decodable positions for ingest.PlanCap, in
// ascending id.
func capPositions(ctx context.Context, importDB *sql.DB, userNoted map[int64]bool) ([]ingest.CapPosition, error) {
	rows, err := importDB.QueryContext(ctx, sourcePositionQuery(importDB))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var positions []ingest.CapPosition
	for rows.Next() {
		var id int64
		var stateJSON string
		var dt, por, d1, d2, cv, co, s1, s2, hj, hb sql.NullInt64
		var individual, flagged bool
		if err := rows.Scan(&id, &stateJSON, &dt, &por, &d1, &d2, &cv, &co, &s1, &s2, &hj, &hb, &individual, &flagged); err != nil {
			continue
		}
		pos, err := decodeSourcePosition(stateJSON, dt, por, d1, d2, cv, co, s1, s2, hj, hb)
		if err != nil {
			continue
		}
		positions = append(positions, ingest.CapPosition{ID: id, Zobrist: engine.ZobristHash(&pos), SelfHeld: individual || flagged || userNoted[id]})
	}
	return positions, rows.Err()
}

// planImportMatches counts what mergeImportMatches would do with the
// source's matches (ingest.PlanImportMatches), through the same read-only
// transaction on the source.
func planImportMatches(ctx context.Context, importDB *sql.DB, dst storage.Stores) (ingest.ImportMatchPlan, error) {
	itx, err := importDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ingest.ImportMatchPlan{}, err
	}
	defer itx.Rollback()
	return ingest.PlanImportMatches(ctx, dst, "", sqlite.WrapTx(itx))
}

// mergeImportMatches merges the source's matches, tournaments, drafts and
// aliases (ingest.MergeMatches) through one read-only transaction on the
// source, released before the next family opens its own.
func mergeImportMatches(ctx context.Context, importDB *sql.DB, dst storage.Stores, targetOf map[int64]int64, leftOut map[int64]bool) (ingest.MatchMerge, error) {
	itx, err := importDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ingest.MatchMerge{}, err
	}
	defer itx.Rollback()
	return ingest.MergeMatchesExcept(ctx, dst, "", sqlite.WrapTx(itx), targetOf, leftOut)
}

// readImportCollections reads the source's collections through a read-only
// transaction seen as the Storage contract. A source from before collections
// existed has none.
func readImportCollections(ctx context.Context, importDB *sql.DB) ([]ingest.SourceCollection, error) {
	if !queryable(importDB, `SELECT id FROM collection LIMIT 0`) {
		return nil, nil
	}
	itx, err := importDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer itx.Rollback()
	return ingest.ReadSourceCollections(ctx, sqlite.WrapTx(itx), "")
}

// readImportMETs reads the source's tables and the table of each analysis
// citing one, and returns a carrier into the receiver, with their values. A source from before
// the tables (schema < 2.31.0) cites none.
func readImportMETs(ctx context.Context, importDB *sql.DB, dst storage.Stores) (*mets.Carrier, map[int64]int64, cubeless.Tables, error) {
	ofPosition := map[int64]int64{}
	var tables []*domain.MatchEquityTable
	if sqlite.TableExists(ctx, importDB, "match_equity_table") {
		itx, err := importDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return nil, nil, nil, err
		}
		defer itx.Rollback()
		if tables, err = mets.ReadTables(ctx, sqlite.WrapTx(itx).MatchEquityTables(), ""); err != nil {
			return nil, nil, nil, fmt.Errorf("reading the source's match equity tables: %w", err)
		}
		rows, err := itx.QueryContext(ctx, `SELECT position_id, met_id FROM analysis WHERE met_id IS NOT NULL`)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("reading the source analyses' match equity tables: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var pos, met int64
			if err := rows.Scan(&pos, &met); err != nil {
				return nil, nil, nil, err
			}
			ofPosition[pos] = met
		}
		if err := rows.Err(); err != nil {
			return nil, nil, nil, err
		}
	}
	values := cubeless.Tables{}
	for _, t := range tables {
		values.Add(t.ID, t.Source)
	}
	return mets.NewCarrier("import", dst.MatchEquityTables(), "", tables), ofPosition, values, nil
}

// readImportLessons reads the source's Lessons like readImportCollections; a
// source from before Lessons existed has none.
func readImportLessons(ctx context.Context, importDB *sql.DB) ([]*domain.Lesson, error) {
	if !sqlite.TableExists(ctx, importDB, "lesson") {
		return nil, nil
	}
	itx, err := importDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer itx.Rollback()
	return ingest.ReadSourceLessons(ctx, sqlite.WrapTx(itx), "")
}

// readImportDecks reads the source's Anki decks like readImportCollections.
func readImportDecks(ctx context.Context, importDB *sql.DB) ([]ingest.SourceDeck, error) {
	if !sqlite.TableExists(ctx, importDB, "anki_deck") {
		return nil, nil
	}
	itx, err := importDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer itx.Rollback()
	return ingest.ReadSourceDecks(ctx, sqlite.WrapTx(itx), "")
}

// Deprecated: Use AnalyzeImportDatabase followed by CommitImportDatabase instead
func (d *Database) ImportDatabase(importPath string) (map[string]interface{}, error) {
	// This function is kept for backward compatibility but redirects to the new ACID approach
	return d.CommitImportDatabase(importPath)
}

// heldByZobrist reports whether the target already stores pos, by Zobrist
// hash as the store judges it. It backs up the byte-for-byte JSON identity map,
// which misses an un-normalised source position, so such a position still
// takes the merge branch (analysis, comment, provenance).
func heldByZobrist(positions storage.PositionStore, pos *Position) (int64, bool, error) {
	id, held, err := positions.Exists(context.Background(), "", engine.ZobristHash(pos))
	if err != nil {
		return 0, false, fmt.Errorf("checking whether the position is already held: %w", err)
	}
	return id, held, nil
}

// positionIdentityIndex maps every stored position's identity JSON to its id,
// so an import checks each incoming position against the current database in
// O(1) instead of a query per position. MaxCube is a session rule, not
// identity, and a source position is decoded without it: it is left out of
// the key on this side too.
func positionIdentityIndex(ctx context.Context, positions storage.PositionStore) (map[string]int64, error) {
	index := make(map[string]int64)
	for p, err := range positions.List(ctx, "", storage.ListOpts{}) {
		if err != nil {
			return nil, err
		}
		pos := *p
		pos.MaxCube = 0
		identity, err := positionIdentityJSON(pos)
		if err != nil {
			return nil, err
		}
		index[identity] = pos.ID
	}
	return index, nil
}
