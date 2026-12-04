package postgres

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// positionStore also holds the dialect-neutral view of the same connection
// (shared), for the handful of operations written once in sqlshared.
type positionStore struct {
	db     execer
	shared sqlshared.Execer
}

// ReclassifyDerived recomputes the derived phase of every position whose stored
// value disagrees with the classifier (ADR-0035). See sqlshared.ReclassifyDerived.

func (s *positionStore) ReclassifyDerived(ctx context.Context, scope string) (int, error) {
	return sqlshared.ReclassifyDerived(ctx, s.shared, scope)
}

// RepairCrawfordSentinel rewrites the away score of the positions a
// post-Crawford game was imported with the Crawford sentinel on, rehashing
// them. See sqlshared.RepairCrawfordSentinel — the store goes in because the
// repair rehashes through the same Load/Exists/Update this backend serves.
func (s *positionStore) RepairCrawfordSentinel(ctx context.Context, scope string) (int, error) {
	return sqlshared.RepairCrawfordSentinel(ctx, s.shared, scope, s)
}

var _ storage.PositionStore = (*positionStore)(nil)

// scanner is satisfied by both pgx.Row and pgx.Rows.
type scanner interface{ Scan(dest ...any) error }

// tenantID maps a scope string to the tenant_id column value through
// storage.ParseTenant: the empty scope is tenant 0 (the desktop's implicit
// tenant), any other scope must be a positive decimal integer — the numeric
// identifier the proxy in front of the daemon puts in X-Tenant-ID.
//
// A scope ParseTenant rejects is a programming error, not a data condition:
// every entry point (the HTTP tenant middleware, `migrate --tenant-id`,
// `call --scope`, PurgeTenant) validates the scope before it reaches a Store
// method, so this function panics rather than threading an error through the
// hundred call sites below; mapping a bad scope to 0 would merge tenants
// (ADR-0005).
func tenantID(scope string) int64 {
	n, err := storage.ParseTenant(scope)
	if err != nil {
		panic("postgres: " + err.Error() + " (the caller must validate the scope with storage.ParseTenant)")
	}
	return n
}

// scopeOfTenant is tenantID's inverse: the default tenant 0 is the empty scope.
func scopeOfTenant(tenant int64) string {
	if tenant == 0 {
		return ""
	}
	return strconv.FormatInt(tenant, 10)
}

// positionSelectCols is the column list read back into a Position; the first
// twelve match engine.ReconstructPosition's parameters, and
// individually_imported, flagged and max_cube are applied on top (provenance
// and session rules, not identity — see docs/adr/0001 and ADR-0028).
const positionSelectCols = `id, state, decision_type, player_on_roll, dice_1, dice_2, ` +
	`cube_value, cube_owner, score_1, score_2, has_jacoby, has_beaver, individually_imported, flagged, max_cube`

// qualifiedPositionCols is positionSelectCols with every column prefixed by a
// table alias, so a query that joins selects the same list rather than a second
// copy of it that would drift from the first.
func qualifiedPositionCols(alias string) string {
	return alias + "." + strings.ReplaceAll(positionSelectCols, ", ", ", "+alias+".")
}

// scanPosition reconstructs a Position from a row selected with
// positionSelectCols. The denormalised integer columns are nullable, so they
// scan into pointers; has_jacoby/has_beaver are BOOLEAN.
func scanPosition(sc scanner) (domain.Position, error) {
	var id int64
	var state []byte // BYTEA: pgx scans it into bytes only
	var dt, por, d1, d2, cv, co, s1, s2 *int64
	var hj, hb *bool
	var individual, flagged *bool
	var mc *int64
	if err := sc.Scan(&id, &state, &dt, &por, &d1, &d2, &cv, &co, &s1, &s2, &hj, &hb, &individual, &flagged, &mc); err != nil {
		return domain.Position{}, err
	}
	p := engine.ReconstructPosition(id, string(state),
		derefInt(dt), derefInt(por), derefInt(d1), derefInt(d2),
		derefInt(cv), derefInt(co), derefInt(s1), derefInt(s2),
		boolToIntPtr(hj), boolToIntPtr(hb))
	p.IndividuallyImported = individual != nil && *individual
	p.Flagged = flagged != nil && *flagged
	p.MaxCube = derefInt(mc)
	return p, nil
}

func derefInt(p *int64) int {
	if p == nil {
		return 0
	}
	return int(*p)
}

func boolToIntPtr(p *bool) int {
	if p != nil && *p {
		return 1
	}
	return 0
}

const positionInsertSQL = `INSERT INTO position (
	tenant_id, zobrist_hash, decision_type, player_on_roll, dice_1, dice_2,
	cube_value, cube_owner, score_1, score_2,
	has_jacoby, has_beaver,
	pip_1, pip_2, pip_diff, off_1, off_2,
	back_checkers_1, back_checkers_2, no_contact, game_phase, game_type,
	occupancy_1, occupancy_2, point_mask_1, point_mask_2,
	state, individually_imported, flagged, max_cube
) VALUES ($1,$2,$3,$4,$5,$6, $7,$8,$9,$10, $11,$12, $13,$14,$15,$16,$17, $18,$19,$20,$21,$22, $23,$24,$25,$26, $27,$28,$29,$30)
ON CONFLICT (tenant_id, zobrist_hash) DO NOTHING
RETURNING id`

// markIndividualSQL raises the provenance flag on an already-stored position.
// It only ever sets, never clears — that is what makes the flag sticky.
const markIndividualSQL = `UPDATE position SET individually_imported = TRUE
	WHERE tenant_id = $1 AND zobrist_hash = $2 AND NOT individually_imported`

// markFlaggedSQL raises the source-tool study mark on an already-stored
// position. Like markIndividualSQL it only ever sets, never clears — that is
// what makes the mark sticky across re-imports and across matches sharing the
// position (docs/adr/0006).
const markFlaggedSQL = `UPDATE position SET flagged = TRUE
	WHERE tenant_id = $1 AND zobrist_hash = $2 AND NOT flagged`

// Save stores p, deduplicated per tenant by Zobrist hash: a position whose
// (tenant_id, zobrist_hash) is already present is not re-inserted and Save
// returns the existing id. p is updated in place with the storage-normalised
// board and the resulting id.
//
// p.IndividuallyImported and p.Flagged are ORed into the stored value rather
// than assigned (ADR-0001), so they do not depend on import order.
func (s *positionStore) Save(ctx context.Context, scope string, p *domain.Position) (int64, error) {
	id, _, err := s.SaveCreated(ctx, scope, p)
	return id, err
}

// positionInsertArgs are positionInsertSQL's arguments for a position of
// columns cols and storage-normalised form norm.
func positionInsertArgs(tenant int64, cols engine.PositionColumns, norm *domain.Position) []any {
	return []any{
		tenant, int64(cols.ZobristHash), cols.DecisionType, norm.PlayerOnRoll, cols.Dice1, cols.Dice2,
		cols.CubeValue, cols.CubeOwner, cols.Score1, cols.Score2,
		cols.HasJacoby != 0, cols.HasBeaver != 0,
		cols.Pip1, cols.Pip2, cols.PipDiff, cols.Off1, cols.Off2,
		cols.BackCheckers1, cols.BackCheckers2, cols.NoContact, int(cols.GamePhase), int(cols.GameType),
		int64(cols.Occupancy1), int64(cols.Occupancy2), int64(cols.PointMask1), int64(cols.PointMask2),
		engine.EncodeBoardState(norm.Board), norm.IndividuallyImported, norm.Flagged,
		cols.MaxCube,
	}
}

// SaveCreated is Save, reporting whether the INSERT added the row: ON CONFLICT
// DO NOTHING returns no row exactly when another write got there first.
func (s *positionStore) SaveCreated(ctx context.Context, scope string, p *domain.Position) (int64, bool, error) {
	tenant := tenantID(scope)
	norm := p.NormalizeForStorage()
	cols := engine.PopulatePositionColumns(p)

	var id int64
	err := s.db.QueryRow(ctx, positionInsertSQL, positionInsertArgs(tenant, cols, &norm)...).Scan(&id)
	created := err == nil
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// Hash already present for this tenant: keep the existing row, but let
		// an individual import raise the flag on it. Skipped entirely for match
		// imports, so they stay a pure no-op on a duplicate position.
		if norm.IndividuallyImported {
			if _, err := s.db.Exec(ctx, markIndividualSQL, tenant, int64(cols.ZobristHash)); err != nil {
				return 0, false, fmt.Errorf("postgres: mark position individually imported: %w", err)
			}
		}
		// Same for the source-tool mark: a match import that carries a flag
		// must raise it on the existing row. This is what lets a re-import of an
		// already-known match deliver newly added flags.
		if norm.Flagged {
			if _, err := s.db.Exec(ctx, markFlaggedSQL, tenant, int64(cols.ZobristHash)); err != nil {
				return 0, false, fmt.Errorf("postgres: mark position flagged: %w", err)
			}
		}
		if err = s.db.QueryRow(ctx,
			`SELECT id FROM position WHERE tenant_id = $1 AND zobrist_hash = $2`,
			tenant, int64(cols.ZobristHash)).Scan(&id); err != nil {
			return 0, false, fmt.Errorf("postgres: save position dedup lookup: %w", err)
		}
	case err != nil:
		return 0, false, fmt.Errorf("postgres: save position: %w", outOfRange(err))
	}
	norm.ID = id
	*p = norm
	return id, created, nil
}

// positionReinstateSQL is positionInsertSQL with the id stated. Its ON
// CONFLICT has no target, so a taken id is skipped like a stored hash rather
// than raised: a unique violation would abort the caller's transaction and
// leave it no fallback.
var positionReinstateSQL = strings.Replace(strings.Replace(strings.Replace(positionInsertSQL,
	"INSERT INTO position (", "INSERT INTO position (id, ", 1),
	"VALUES ($1,", "VALUES ($31, $1,", 1),
	"ON CONFLICT (tenant_id, zobrist_hash) DO NOTHING", "ON CONFLICT DO NOTHING", 1)

// positionIDIssuedSQL is the highest id the position sequence has handed
// out, 0 before the first.
const positionIDIssuedSQL = `SELECT COALESCE(pg_sequence_last_value(pg_get_serial_sequence('position', 'id')::regclass), 0)`

// Reinstate stores p under its own id — see storage.PositionStore. The id
// must be one the sequence already issued, as for matchStore.Reinstate: the
// sequence is left alone, so an id beyond it would collide with a later Save.
func (s *positionStore) Reinstate(ctx context.Context, scope string, p *domain.Position) (int64, bool, error) {
	if p.ID <= 0 {
		return 0, false, fmt.Errorf("postgres: reinstate position: id %d: %w", p.ID, storage.ErrInvalid)
	}
	var issued int64
	if err := s.db.QueryRow(ctx, positionIDIssuedSQL).Scan(&issued); err != nil {
		return 0, false, fmt.Errorf("postgres: reinstate position %d: read id sequence: %w", p.ID, err)
	}
	if p.ID > issued {
		return 0, false, fmt.Errorf("postgres: reinstate position: id %d was never issued: %w", p.ID, storage.ErrInvalid)
	}
	tenant := tenantID(scope)
	norm := p.NormalizeForStorage()
	cols := engine.PopulatePositionColumns(p)
	var id int64
	err := s.db.QueryRow(ctx, positionReinstateSQL,
		tenant, int64(cols.ZobristHash), cols.DecisionType, norm.PlayerOnRoll, cols.Dice1, cols.Dice2,
		cols.CubeValue, cols.CubeOwner, cols.Score1, cols.Score2,
		cols.HasJacoby != 0, cols.HasBeaver != 0,
		cols.Pip1, cols.Pip2, cols.PipDiff, cols.Off1, cols.Off2,
		cols.BackCheckers1, cols.BackCheckers2, cols.NoContact, int(cols.GamePhase), int(cols.GameType),
		int64(cols.Occupancy1), int64(cols.Occupancy2), int64(cols.PointMask1), int64(cols.PointMask2),
		engine.EncodeBoardState(norm.Board), norm.IndividuallyImported, norm.Flagged,
		cols.MaxCube, p.ID).Scan(&id)
	created := err == nil
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// Skipped: either the hash is stored for this tenant, and that row is
		// the position, or the id is another position's, of any tenant.
		switch err := s.db.QueryRow(ctx,
			`SELECT id FROM position WHERE tenant_id = $1 AND zobrist_hash = $2`,
			tenant, int64(cols.ZobristHash)).Scan(&id); {
		case errors.Is(err, pgx.ErrNoRows):
			return 0, false, fmt.Errorf("postgres: reinstate position %d: %w", p.ID, storage.ErrConflict)
		case err != nil:
			return 0, false, fmt.Errorf("postgres: reinstate position %d: %w", p.ID, err)
		}
		// The stored row is the position: it takes the marks the snapshot
		// carries, as SaveCreated gives them, or a position the user brought
		// would lose what keeps it from the orphan purge.
		if norm.IndividuallyImported {
			if _, err := s.db.Exec(ctx, markIndividualSQL, tenant, int64(cols.ZobristHash)); err != nil {
				return 0, false, fmt.Errorf("postgres: reinstate position %d: mark individually imported: %w", p.ID, err)
			}
		}
		if norm.Flagged {
			if _, err := s.db.Exec(ctx, markFlaggedSQL, tenant, int64(cols.ZobristHash)); err != nil {
				return 0, false, fmt.Errorf("postgres: reinstate position %d: mark flagged: %w", p.ID, err)
			}
		}
	case err != nil:
		return 0, false, fmt.Errorf("postgres: reinstate position %d: %w", p.ID, err)
	}
	norm.ID = id
	*p = norm
	return id, created, nil
}

// SetIndividuallyImported — see storage.PositionStore.
func (s *positionStore) SetIndividuallyImported(ctx context.Context, scope string, id int64, value bool) error {
	tag, err := s.db.Exec(ctx, `UPDATE position SET individually_imported = $1 WHERE id = $2 AND tenant_id = $3`,
		value, id, tenantID(scope))
	if err != nil {
		return fmt.Errorf("postgres: set individually imported on position %d: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("postgres: set individually imported on position %d: %w", id, storage.ErrNotFound)
	}
	return nil
}

const positionUpdateSQL = `UPDATE position SET state = $1,
	zobrist_hash=$2, decision_type=$3, player_on_roll=$4, dice_1=$5, dice_2=$6,
	cube_value=$7, cube_owner=$8, score_1=$9, score_2=$10,
	has_jacoby=$11, has_beaver=$12, max_cube=$13,
	pip_1=$14, pip_2=$15, pip_diff=$16, off_1=$17, off_2=$18,
	back_checkers_1=$19, back_checkers_2=$20, no_contact=$21, game_phase=$22, game_type=$23,
	occupancy_1=$24, occupancy_2=$25, point_mask_1=$26, point_mask_2=$27
	WHERE id = $28 AND tenant_id = $29`

// Update overwrites the stored position with the same id as p.
func (s *positionStore) Update(ctx context.Context, scope string, p *domain.Position) error {
	cols := engine.PopulatePositionColumns(p)
	// The rewritten columns (decision type, cube, scores, phase, game type)
	// are what match_stats and its cells count by: the matches reaching the
	// position lose their rows in the same transaction.
	err := withTx(ctx, s.db, func(tx execer) error {
		if err := sqlshared.GuardPlayedScore(ctx, binder{tx}.shared(), scope, p.ID, [2]int{int(cols.Score1), int(cols.Score2)}); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, positionUpdateSQL,
			engine.EncodeBoardState(p.Board),
			int64(cols.ZobristHash), cols.DecisionType, p.PlayerOnRoll, cols.Dice1, cols.Dice2,
			cols.CubeValue, cols.CubeOwner, cols.Score1, cols.Score2,
			cols.HasJacoby != 0, cols.HasBeaver != 0, cols.MaxCube,
			cols.Pip1, cols.Pip2, cols.PipDiff, cols.Off1, cols.Off2,
			cols.BackCheckers1, cols.BackCheckers2, cols.NoContact, int(cols.GamePhase), int(cols.GameType),
			int64(cols.Occupancy1), int64(cols.Occupancy2), int64(cols.PointMask1), int64(cols.PointMask2),
			p.ID, tenantID(scope)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM match_stats WHERE tenant_id = $1 AND match_id IN
			(SELECT g.match_id FROM move mv JOIN game g ON g.id = mv.game_id
			  WHERE mv.position_id = $2 AND mv.tenant_id = $1)`, tenantID(scope), p.ID); err != nil {
			return err
		}
		// A new decision type changes which play each move is scored against.
		_, err := sqlshared.RescorePlayedDecisionsOf(ctx, binder{tx}.shared(), scope, []int64{p.ID})
		return err
	})
	if isUniqueViolation(err) {
		// The edit turned this position into one that is already stored:
		// the UNIQUE index on (tenant_id, zobrist_hash) refused it. Say which one.
		if id, found, lookupErr := s.Exists(ctx, scope, cols.ZobristHash); lookupErr == nil && found && id != p.ID {
			return fmt.Errorf("postgres: update position: %w", &storage.DuplicatePositionError{ExistingID: id})
		}
		return fmt.Errorf("postgres: update position: %w", storage.ErrConflict)
	}
	if err != nil {
		return fmt.Errorf("postgres: update position: %w", err)
	}
	return nil
}

// Load returns the position with the given id, or ErrNotFound.
func (s *positionStore) Load(ctx context.Context, scope string, id int64) (*domain.Position, error) {
	row := s.db.QueryRow(ctx,
		`SELECT `+positionSelectCols+` FROM position WHERE id = $1 AND tenant_id = $2`,
		id, tenantID(scope))
	p, err := scanPosition(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("postgres: load position %d: %w", id, storage.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: load position %d: %w", id, err)
	}
	return &p, nil
}

// Exists reports whether a position with the given Zobrist hash is stored for
// the scope's tenant, returning its id when found.
// RaiseFlag — see storage.PositionStore.
func (s *positionStore) RaiseFlag(ctx context.Context, scope string, p *domain.Position) (bool, error) {
	tag, err := s.db.Exec(ctx, markFlaggedSQL, tenantID(scope), int64(engine.PopulatePositionColumns(p).ZobristHash))
	if err != nil {
		return false, fmt.Errorf("postgres: raise position flag: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (s *positionStore) Exists(ctx context.Context, scope string, zobrist uint64) (int64, bool, error) {
	var id int64
	err := s.db.QueryRow(ctx,
		`SELECT id FROM position WHERE tenant_id = $1 AND zobrist_hash = $2`,
		tenantID(scope), int64(zobrist)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("postgres: position exists: %w", err)
	}
	return id, true, nil
}

func (s *positionStore) ExistsMany(ctx context.Context, scope string, zobrists []uint64) (map[uint64]int64, error) {
	out := make(map[uint64]int64, len(zobrists))
	if len(zobrists) == 0 {
		return out, nil
	}
	hashes := make([]int64, len(zobrists))
	for i, z := range zobrists {
		hashes[i] = int64(z)
	}
	rows, err := s.db.Query(ctx,
		`SELECT zobrist_hash, id FROM position WHERE tenant_id = $1 AND zobrist_hash = ANY($2)`,
		tenantID(scope), hashes)
	if err != nil {
		return nil, fmt.Errorf("postgres: positions exist: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var z, id int64
		if err := rows.Scan(&z, &id); err != nil {
			return nil, fmt.Errorf("postgres: positions exist: %w", err)
		}
		out[uint64(z)] = id
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: positions exist: %w", err)
	}
	return out, nil
}

// Delete removes the position with the given id; analysis, comments and
// collection links cascade via foreign keys.
func (s *positionStore) Delete(ctx context.Context, scope string, id int64) error {
	if _, err := s.db.Exec(ctx,
		`DELETE FROM position WHERE id = $1 AND tenant_id = $2`,
		id, tenantID(scope)); err != nil {
		return fmt.Errorf("postgres: delete position %d: %w", id, err)
	}
	return nil
}

// HoldForDelete takes the analysis guard before the position row: the writer
// of a first analysis holds the guard before its insert waits on the row
// through the foreign key, and the other order would deadlock with it.
func (s *positionStore) HoldForDelete(ctx context.Context, scope string, id int64) error {
	tenant := tenantID(scope)
	if _, err := s.db.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`,
		guardKey(storage.AnalysisGuardKey(scope, id))); err != nil {
		return fmt.Errorf("postgres: hold position %d: %w", id, err)
	}
	var one int
	err := s.db.QueryRow(ctx,
		`SELECT 1 FROM position WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenant).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("postgres: hold position %d: %w", id, storage.ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("postgres: hold position %d: %w", id, err)
	}
	for _, q := range []string{
		`SELECT 1 FROM analysis WHERE position_id = $1 AND tenant_id = $2 FOR UPDATE`,
		`SELECT 1 FROM comment WHERE position_id = $1 AND tenant_id = $2 FOR UPDATE`,
	} {
		if _, err := s.db.Exec(ctx, q, id, tenant); err != nil {
			return fmt.Errorf("postgres: hold position %d: %w", id, err)
		}
	}
	return nil
}

// List streams stored positions ordered by id.
func (s *positionStore) List(ctx context.Context, scope string, opts storage.ListOpts) iter.Seq2[*domain.Position, error] {
	return func(yield func(*domain.Position, error) bool) {
		query := `SELECT ` + positionSelectCols + ` FROM position WHERE tenant_id = $1 ORDER BY id`
		args := []any{tenantID(scope)}
		if opts.Limit > 0 {
			args = append(args, opts.Limit)
			query += fmt.Sprintf(" LIMIT $%d", len(args))
		}
		if opts.Offset > 0 {
			args = append(args, opts.Offset)
			query += fmt.Sprintf(" OFFSET $%d", len(args))
		}
		rows, err := s.db.Query(ctx, query, args...)
		if err != nil {
			yield(nil, fmt.Errorf("postgres: list positions: %w", err))
			return
		}
		defer rows.Close()
		for rows.Next() {
			p, err := scanPosition(rows)
			if err != nil {
				yield(nil, fmt.Errorf("postgres: list positions: %w", err))
				return
			}
			if !yield(&p, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(nil, fmt.Errorf("postgres: list positions: %w", err))
		}
	}
}

// ListIDs returns the tenant's stored position ids ordered by id.
func (s *positionStore) ListIDs(ctx context.Context, scope string, opts storage.ListOpts) ([]int64, error) {
	query := `SELECT id FROM position WHERE tenant_id = $1 ORDER BY id`
	args := []any{tenantID(scope)}
	if opts.Limit > 0 {
		args = append(args, opts.Limit)
		query += fmt.Sprintf(" LIMIT $%d", len(args))
	}
	if opts.Offset > 0 {
		args = append(args, opts.Offset)
		query += fmt.Sprintf(" OFFSET $%d", len(args))
	}
	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list position ids: %w", err)
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("postgres: list position ids: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: list position ids: %w", err)
	}
	return ids, nil
}

// Count returns the number of the tenant's stored positions.
func (s *positionStore) Count(ctx context.Context, scope string) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM position WHERE tenant_id = $1`, tenantID(scope)).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("postgres: count positions: %w", err)
	}
	return n, nil
}

// IndexOf returns the rank of id in ListIDs's order: the number of the
// tenant's positions with a smaller id.
func (s *positionStore) IndexOf(ctx context.Context, scope string, id int64) (int, bool, error) {
	var exists bool
	var rank int
	err := s.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM position WHERE tenant_id = $1 AND id = $2),
		        (SELECT COUNT(*) FROM position WHERE tenant_id = $1 AND id < $2)`,
		tenantID(scope), id).Scan(&exists, &rank)
	if err != nil {
		return 0, false, fmt.Errorf("postgres: index of position: %w", err)
	}
	if !exists {
		return 0, false, nil
	}
	return rank, true, nil
}

// loadByIDsChunk bounds how many ids one `= ANY($2)` query carries.
// PostgreSQL has no bound-parameter limit, but an unbounded list would let one
// query carry millions of ids with no chance to notice a cancelled context
// between rounds.
const loadByIDsChunk = 1000

// LoadByIDs returns the listed positions in the caller's order, skipping
// unknown ids. ids is walked in loadByIDsChunk-sized rounds, each its own
// `= ANY($2)` query.
func (s *positionStore) LoadByIDs(ctx context.Context, scope string, ids []int64) ([]domain.Position, error) {
	if len(ids) == 0 {
		return []domain.Position{}, nil
	}
	byID := make(map[int64]domain.Position, len(ids))
	for start := 0; start < len(ids); start += loadByIDsChunk {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		batch := ids[start:min(start+loadByIDsChunk, len(ids))]
		if err := func() error {
			rows, err := s.db.Query(ctx,
				`SELECT `+positionSelectCols+` FROM position WHERE tenant_id = $1 AND id = ANY($2)`,
				tenantID(scope), batch)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				p, err := scanPosition(rows)
				if err != nil {
					return err
				}
				byID[p.ID] = p
			}
			return rows.Err()
		}(); err != nil {
			return nil, fmt.Errorf("postgres: load positions by ids: %w", err)
		}
	}
	out := make([]domain.Position, 0, len(ids))
	for _, id := range ids {
		if p, ok := byID[id]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

// saveManyChunk bounds the statements one SaveMany pipeline carries, so a
// caller handing over a whole library does not queue it all in memory at
// once.
const saveManyChunk = 1000

// positionBulkTypes are positionInsertArgs' columns, in order.
var positionBulkTypes = []string{
	bulkBigint, bulkBigint, bulkBigint, bulkBigint, bulkBigint, bulkBigint,
	bulkBigint, bulkBigint, bulkBigint, bulkBigint,
	bulkBool, bulkBool,
	bulkBigint, bulkBigint, bulkBigint, bulkBigint, bulkBigint,
	bulkBigint, bulkBigint, bulkBool, bulkInt, bulkInt,
	bulkBigint, bulkBigint, bulkBigint, bulkBigint,
	bulkBytea, bulkBool, bulkBool, bulkInt,
}

// positionBulkInsertTypes add the match date the positions are born with.
var positionBulkInsertTypes = append(slices.Clone(positionBulkTypes), bulkTime)

var positionBulkInsertSQL = strings.TrimSuffix(insertHead(positionInsertSQL), ")") + ", match_date) " + unnestSelect(positionBulkInsertTypes) + `
ON CONFLICT (tenant_id, zobrist_hash) DO NOTHING
RETURNING id, zobrist_hash`

// SaveMany — see storage.PositionStore. A chunk is one statement; what it does
// not return was stored already (in the tenant, or earlier in the chunk), and
// a second statement raises those positions' marks and a third finds their ids.
func (s *positionStore) SaveMany(ctx context.Context, scope string, ps []*domain.Position) ([]int64, []bool, error) {
	if _, ok := s.db.(batcher); !ok || len(ps) < 2 {
		return storage.SaveEach(ctx, s, scope, ps)
	}
	tenant := tenantID(scope)
	ids := make([]int64, len(ps))
	created := make([]bool, len(ps))
	for start := 0; start < len(ps); start += saveManyChunk {
		chunk := ps[start:min(start+saveManyChunk, len(ps))]
		if err := s.saveChunk(ctx, tenant, chunk, ids[start:], created[start:]); err != nil {
			return nil, nil, err
		}
	}
	return ids, created, nil
}

func (s *positionStore) saveChunk(ctx context.Context, tenant int64, chunk []*domain.Position, ids []int64, created []bool) error {
	norms := make([]domain.Position, len(chunk))
	hashes := make([]int64, len(chunk))
	rows := make([][]any, len(chunk))
	matchDate := nullableTime(storage.PositionMatchDateFromContext(ctx))
	for i, p := range chunk {
		norms[i] = p.NormalizeForStorage()
		cols := engine.PopulatePositionColumns(p)
		hashes[i] = int64(cols.ZobristHash)
		rows[i] = append(positionInsertArgs(tenant, cols, &norms[i]), matchDate)
	}
	q, args, err := bulkStatement(ctx, s.db, positionBulkInsertSQL, positionBulkInsertTypes, rows)
	if err != nil {
		return err
	}
	inserted := make(map[int64]int64, len(chunk))
	if err := s.scanHashIDs(ctx, inserted, q, args...); err != nil {
		return fmt.Errorf("postgres: save position: %w", outOfRange(err))
	}
	if len(inserted) > 0 {
		minID := int64(math.MaxInt64)
		for _, id := range inserted {
			minID = min(minID, id)
		}
		if err := analyzeFirstOfTenant(ctx, s.db, "position", "id", tenant, minID); err != nil {
			return err
		}
	}

	var stored, individual, flagged []int64
	visited := make(map[int64]bool, len(hashes))
	for i, h := range hashes {
		_, new := inserted[h]
		if new && !visited[h] {
			visited[h] = true
			created[i] = true
			continue
		}
		if !new {
			stored = append(stored, h)
		}
		if norms[i].IndividuallyImported {
			individual = append(individual, h)
		}
		if norms[i].Flagged {
			flagged = append(flagged, h)
		}
	}
	if len(individual) > 0 {
		if _, err := s.db.Exec(ctx, `UPDATE position SET individually_imported = TRUE
			WHERE tenant_id = $1 AND zobrist_hash = ANY($2) AND NOT individually_imported`, tenant, individual); err != nil {
			return fmt.Errorf("postgres: mark position individually imported: %w", err)
		}
	}
	if len(flagged) > 0 {
		if _, err := s.db.Exec(ctx, `UPDATE position SET flagged = TRUE
			WHERE tenant_id = $1 AND zobrist_hash = ANY($2) AND NOT flagged`, tenant, flagged); err != nil {
			return fmt.Errorf("postgres: mark position flagged: %w", err)
		}
	}
	if len(stored) > 0 {
		if err := s.scanHashIDs(ctx, inserted, `SELECT id, zobrist_hash FROM position
			WHERE tenant_id = $1 AND zobrist_hash = ANY($2)`, tenant, stored); err != nil {
			return fmt.Errorf("postgres: save position dedup lookup: %w", err)
		}
	}
	for i, p := range chunk {
		id, ok := inserted[hashes[i]]
		if !ok {
			return fmt.Errorf("postgres: save position: hash %d came back without an id", hashes[i])
		}
		ids[i] = id
		norms[i].ID = id
		*p = norms[i]
	}
	return nil
}

// scanHashIDs reads (id, zobrist_hash) rows into into, by hash.
func (s *positionStore) scanHashIDs(ctx context.Context, into map[int64]int64, sql string, args ...any) error {
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, hash int64
		if err := rows.Scan(&id, &hash); err != nil {
			return err
		}
		into[hash] = id
	}
	return rows.Err()
}
