package postgres

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"math"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

type matchStore struct{ db execer }

var _ storage.MatchStore = (*matchStore)(nil)

// txBeginner is the subset of *pgxpool.Pool and pgx.Tx that starts a
// transaction (a pgx.Tx opens a savepoint-backed nested transaction). The
// multi-statement match operations (SwapPlayers, MergePlayers) type-assert
// their execer to this so the writes commit atomically whether the store is
// bound to the pool or already inside a caller's transaction.
type txBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// nullableTime maps a zero time.Time to a SQL NULL so an unset match date is
// stored as NULL rather than the year-1 sentinel.
func nullableTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

// matchSelectCols is the column list read back into a domain.Match. The
// LEFT JOIN on tournament supplies the denormalised tournament name.
const matchSelectCols = `m.id, COALESCE(m.player1_name,''), COALESCE(m.player2_name,''),
	COALESCE(m.event,''), COALESCE(m.location,''), COALESCE(m.round,''),
	COALESCE(m.match_length,0), m.match_date, m.import_date,
	COALESCE(m.file_path,''), COALESCE(m.game_count,0),
	m.tournament_id, COALESCE(t.name,''),
	COALESCE(m.last_visited_position,-1), COALESCE(m.comment,''), COALESCE(m.comment_author,''),
	COALESCE(m.tournament_sort_order,0),
	COALESCE(m.match_hash,''), COALESCE(m.canonical_hash,''), COALESCE(m.dice_hash,''),
	m.player1_elo, m.player2_elo, m.player1_experience, m.player2_experience,
	COALESCE(m.transcriber,''), m.has_jacoby, m.has_beaver, COALESCE(m.engine_version,''), m.video_source,
	` + firstVideoCols + `,
	m.final_score_1, m.final_score_2, COALESCE(m.winner,0)`

// firstVideoCols read the first piece of a match's video (match_videos, rank
// 0) beside match.video_source, for storage.FirstVideoOf.
const firstVideoCols = `(SELECT v.source FROM match_videos v WHERE v.tenant_id = m.tenant_id AND v.match_id = m.id AND v.rank = 0),
	(SELECT v.url FROM match_videos v WHERE v.tenant_id = m.tenant_id AND v.match_id = m.id AND v.rank = 0),
	(SELECT v.start_ms FROM match_videos v WHERE v.tenant_id = m.tenant_id AND v.match_id = m.id AND v.rank = 0),
	(SELECT v.end_ms FROM match_videos v WHERE v.tenant_id = m.tenant_id AND v.match_id = m.id AND v.rank = 0)`

// scanMatch reconstructs a domain.Match from a row selected with
// matchSelectCols. match_date is nullable; tournament_id is nullable.
func scanMatch(sc scanner) (domain.Match, error) {
	var m domain.Match
	var matchDate *time.Time
	var tournamentID *int64
	var final1, final2 *int32
	var pieceSource, videoURL *string
	var videoStart, videoEnd *int64
	if err := sc.Scan(
		&m.ID, &m.Player1Name, &m.Player2Name,
		&m.Event, &m.Location, &m.Round,
		&m.MatchLength, &matchDate, &m.ImportDate,
		&m.FilePath, &m.GameCount,
		&tournamentID, &m.TournamentName,
		&m.LastVisitedPosition, &m.Comment, &m.CommentAuthor,
		&m.TournamentSortOrder,
		&m.MatchHash, &m.CanonicalHash, &m.DiceHash,
		&m.Player1Elo, &m.Player2Elo, &m.Player1Experience, &m.Player2Experience,
		&m.Transcriber, &m.HasJacoby, &m.HasBeaver, &m.EngineVersion, &m.VideoSource,
		&pieceSource, &videoURL, &videoStart, &videoEnd,
		&final1, &final2, &m.Winner,
	); err != nil {
		return domain.Match{}, err
	}
	storage.FirstVideoOf(&m, pieceSource, videoURL, videoStart, videoEnd)
	if final1 != nil && final2 != nil {
		m.FinalScore = &[2]int32{*final1, *final2}
	}
	if matchDate != nil {
		m.MatchDate = *matchDate
	}
	m.TournamentID = tournamentID
	return m, nil
}

const matchInsertSQL = `INSERT INTO match (
	tenant_id, player1_name, player2_name, event, location, round,
	match_length, match_date, file_path, game_count, tournament_id, comment, comment_author,
	match_hash, canonical_hash, import_batch_id, dice_hash,
	player1_elo, player2_elo, player1_experience, player2_experience,
	transcriber, has_jacoby, has_beaver, engine_version, video_source,
	final_score_1, final_score_2, winner
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,
	$17,$18,$19,$20,$21,$22,$23,$24,$25,NULLIF($26, ''),$27,$28,$29)
RETURNING id, import_date`

// sourceMetadataArgs are the eight source-metadata columns, then the video
// source, in the order matchInsertSQL and ReplaceHeader list them. A nil
// pointer stays NULL, except the video source, which ReplaceHeader keeps when
// nil and clears when "" (storage.MatchStore). The rest of the video goes to
// match_videos through writeFirstVideo.
func sourceMetadataArgs(m *domain.Match) []any {
	return []any{m.Player1Elo, m.Player2Elo, m.Player1Experience, m.Player2Experience,
		m.Transcriber, m.HasJacoby, m.HasBeaver, m.EngineVersion, m.VideoSource}
}

// writeFirstVideo stores v as the first piece of match id's video
// (match_videos, rank 0), deleting the piece when v holds nothing, and copies
// its source into match.video_source, the column a binary older than 2.70.0
// reads. False when the tenant has no match with this id.
func writeFirstVideo(ctx context.Context, db execer, tenant, id int64, v domain.MatchVideo) (bool, error) {
	if err := storage.ValidMatchVideo(v); err != nil {
		return false, err
	}
	tag, err := db.Exec(ctx, `UPDATE match SET video_source = NULLIF($1, '') WHERE id = $2 AND tenant_id = $3`, v.Source, id, tenant)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	if v == (domain.MatchVideo{}) {
		_, err = db.Exec(ctx, `DELETE FROM match_videos WHERE tenant_id = $1 AND match_id = $2 AND rank = 0`, tenant, id)
		return true, err
	}
	_, err = db.Exec(ctx, `INSERT INTO match_videos (tenant_id, match_id, rank, source, url, start_ms, end_ms)
		VALUES ($1, $2, 0, NULLIF($3, ''), NULLIF($4, ''), $5, $6)
		ON CONFLICT (tenant_id, match_id, rank) DO UPDATE SET source = EXCLUDED.source, url = EXCLUDED.url,
			start_ms = EXCLUDED.start_ms, end_ms = EXCLUDED.end_ms`,
		tenant, id, v.Source, v.URL, v.StartMS, v.EndMS)
	return true, err
}

// withMatchWrite is withResultFloor in one transaction with the match's
// video pieces, when m states a video.
func withMatchWrite(ctx context.Context, db execer, m *domain.Match, fn func(execer) error) error {
	if m.VideoSource == nil && !m.HasVideo() {
		return withResultFloor(ctx, db, m, fn)
	}
	return withTx(ctx, db, func(tx execer) error { return withResultFloor(ctx, tx, m, fn) })
}

// resultArgs are the match's result columns, after the video source in
// matchInsertSQL and ReplaceHeader: the final score NULL when unknown, which
// ReplaceHeader reads as "keep the stored result" (a header restated without
// its games).
func resultArgs(m *domain.Match) []any {
	if m.FinalScore == nil {
		return []any{nil, nil, m.Winner}
	}
	return []any{m.FinalScore[0], m.FinalScore[1], m.Winner}
}

// nullableID returns nil for a zero id so it is stored as SQL NULL — which is
// what a foreign key with ON DELETE SET NULL expects, and what "this match came
// in with no batch" means.
func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// nullableString returns nil for an empty string so it is stored as SQL NULL,
// keeping the UNIQUE(tenant_id, canonical_hash) index from rejecting a second
// hash-less match.
func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// nullableUnix binds a Unix-seconds date (ADR-0071), 0 meaning unset, to a
// TIMESTAMPTZ column: PostgreSQL already stores that type as an integer
// count in UTC.
func nullableUnix(n int64) any {
	if n == 0 {
		return nil
	}
	return time.Unix(n, 0).UTC()
}

// Save stores a new match and returns its id, updating m.ID and m.ImportDate
// in place.
func (s *matchStore) Save(ctx context.Context, scope string, m *domain.Match) (int64, error) {
	var id int64
	var importDate time.Time
	args := append([]any{
		tenantID(scope), m.Player1Name, m.Player2Name, m.Event, m.Location, m.Round,
		m.MatchLength, nullableTime(m.MatchDate), m.FilePath, m.GameCount,
		m.TournamentID, m.Comment, m.CommentAuthor,
		nullableString(m.MatchHash), nullableString(m.CanonicalHash), nullableID(m.ImportBatchID),
		nullableString(m.DiceHash)}, sourceMetadataArgs(m)...)
	args = append(args, resultArgs(m)...)
	err := withMatchWrite(ctx, s.db, m, func(db execer) error {
		if err := db.QueryRow(ctx, matchInsertSQL, args...).Scan(&id, &importDate); err != nil {
			return fmt.Errorf("postgres: save match: %w", referenced(err))
		}
		if m.HasVideo() {
			if _, err := writeFirstVideo(ctx, db, tenantID(scope), id, m.Video()); err != nil {
				return fmt.Errorf("postgres: save match video: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	m.ID = id
	m.ImportDate = importDate
	return id, nil
}

// withResultFloor runs the write fn of m, raising the reader floor to
// domain.MatchResultReaderVersion in the same transaction when m carries a
// known result: an older binary would add matches whose result nothing
// derives later. The floor lives in the global metadata table, outside RLS,
// which the daemon's role already writes for the analyses' floor. A match
// without a result writes as before.
func withResultFloor(ctx context.Context, db execer, m *domain.Match, fn func(execer) error) error {
	if m == nil || m.FinalScore == nil {
		return fn(db)
	}
	return withTx(ctx, db, func(tx execer) error {
		if err := sqlshared.RaiseReaderFloorForMatch(ctx, shared{tx}, m); err != nil {
			return err
		}
		return fn(tx)
	})
}

// matchReinstateSQL is matchInsertSQL with the id and the import date stated.
const matchReinstateSQL = `INSERT INTO match (
	id, import_date,
	tenant_id, player1_name, player2_name, event, location, round,
	match_length, match_date, file_path, game_count, tournament_id, comment, comment_author,
	match_hash, canonical_hash, import_batch_id, dice_hash,
	player1_elo, player2_elo, player1_experience, player2_experience,
	transcriber, has_jacoby, has_beaver, engine_version, video_source,
	final_score_1, final_score_2, winner
) VALUES ($30, COALESCE($31, now()),
	$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,
	$17,$18,$19,$20,$21,$22,$23,$24,$25,NULLIF($26, ''),$27,$28,$29)`

// matchIDIssuedSQL is the highest id the match sequence has handed out, 0
// before the first.
const matchIDIssuedSQL = `SELECT COALESCE(pg_sequence_last_value(pg_get_serial_sequence('match', 'id')::regclass), 0)`

// Reinstate stores m under its own id and import date — see
// storage.MatchStore. The id must be one the sequence already issued: the
// sequence is left alone (moving it back or forth under concurrent inserts
// could hand the id out twice), so an id beyond it would collide with a
// later Save.
func (s *matchStore) Reinstate(ctx context.Context, scope string, m *domain.Match) error {
	if m.ID <= 0 {
		return fmt.Errorf("postgres: reinstate match: id %d: %w", m.ID, storage.ErrInvalid)
	}
	var issued int64
	if err := s.db.QueryRow(ctx, matchIDIssuedSQL).Scan(&issued); err != nil {
		return fmt.Errorf("postgres: reinstate match %d: read id sequence: %w", m.ID, err)
	}
	if m.ID > issued {
		return fmt.Errorf("postgres: reinstate match: id %d was never issued: %w", m.ID, storage.ErrInvalid)
	}
	args := append([]any{
		tenantID(scope), m.Player1Name, m.Player2Name, m.Event, m.Location, m.Round,
		m.MatchLength, nullableTime(m.MatchDate), m.FilePath, m.GameCount,
		m.TournamentID, m.Comment, m.CommentAuthor,
		nullableString(m.MatchHash), nullableString(m.CanonicalHash), nullableID(m.ImportBatchID),
		nullableString(m.DiceHash)}, sourceMetadataArgs(m)...)
	args = append(args, resultArgs(m)...)
	args = append(args, m.ID, nullableTime(m.ImportDate))
	return withMatchWrite(ctx, s.db, m, func(db execer) error {
		if _, err := db.Exec(ctx, matchReinstateSQL, args...); err != nil {
			if isUniqueViolation(err) {
				return fmt.Errorf("postgres: reinstate match %d: %w", m.ID, storage.ErrConflict)
			}
			return fmt.Errorf("postgres: reinstate match %d: %w", m.ID, referenced(err))
		}
		if m.HasVideo() {
			if _, err := writeFirstVideo(ctx, db, tenantID(scope), m.ID, m.Video()); err != nil {
				return fmt.Errorf("postgres: reinstate match %d video: %w", m.ID, err)
			}
		}
		return nil
	})
}

// FindByHash returns the id of a match matching hash (preferred) or
// canonicalHash, scoped to the tenant, for duplicate detection.
func (s *matchStore) FindByHash(ctx context.Context, scope string, hash, canonicalHash string) (int64, bool, error) {
	for _, q := range []struct {
		col string
		val string
	}{
		{"match_hash", hash},
		{"canonical_hash", canonicalHash},
	} {
		if q.val == "" {
			continue
		}
		var id int64
		err := s.db.QueryRow(ctx,
			`SELECT id FROM match WHERE tenant_id = $1 AND `+q.col+` = $2 LIMIT 1`,
			tenantID(scope), q.val).Scan(&id)
		if err == nil {
			return id, true, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return 0, false, fmt.Errorf("postgres: find match by %s: %w", q.col, err)
		}
	}
	return 0, false, nil
}

// matchOrderClause is List's default order — most recent first, an undated
// match by its import date — so that LastVisited's fallback picks the match
// the list shows first.
var matchOrderClause = ` ORDER BY ` + domain.MatchOrderByClause("")

// buildMatchListWhere appends opts filters to the tenant scope. next is the next
// free placeholder number ($1 is the tenant), so the returned SQL starts with
// " AND …". Mirrors the SQLite builder; the two must stay in sync.
// playerFilterNames are the names opts.PlayerName stands for: its spellings
// when the store resolved them, the name alone otherwise.
func playerFilterNames(opts storage.MatchListOpts) []string {
	if opts.PlayerName == "" {
		return nil
	}
	if len(opts.PlayerSpellings) > 0 {
		return opts.PlayerSpellings
	}
	return []string{opts.PlayerName}
}

// withPlayerSpellings resolves opts.PlayerName to every spelling of the
// person through the tenant's alias table.
func (s *matchStore) withPlayerSpellings(ctx context.Context, scope string, opts storage.MatchListOpts) (storage.MatchListOpts, error) {
	names, err := sqlshared.PlayerSpellings(ctx, binder{s.db}.shared(), scope, opts.PlayerName)
	if err != nil {
		return opts, fmt.Errorf("postgres: match list aliases: %w", err)
	}
	opts.PlayerSpellings = names
	return opts, nil
}

func buildMatchListWhere(opts storage.MatchListOpts, next int) (whereSQL string, args []any) {
	var clauses []string
	if names := playerFilterNames(opts); len(names) > 0 {
		clauses = append(clauses, fmt.Sprintf("(m.player1_name = ANY($%d) OR m.player2_name = ANY($%d))", next, next))
		args = append(args, names)
		next++
	}
	if opts.PlayerNameContains != "" {
		clauses = append(clauses, fmt.Sprintf(`(m.player1_name ILIKE $%d ESCAPE '\' OR m.player2_name ILIKE $%d ESCAPE '\')`, next, next+1))
		pat := sqlshared.ContainsPattern(opts.PlayerNameContains)
		args = append(args, pat, pat)
		next += 2
	}
	if opts.Text != "" {
		clauses = append(clauses, fmt.Sprintf(`(m.player1_name ILIKE $%[1]d ESCAPE '\' OR m.player2_name ILIKE $%[1]d ESCAPE '\'
			OR m.event ILIKE $%[1]d ESCAPE '\' OR m.location ILIKE $%[1]d ESCAPE '\' OR m.round ILIKE $%[1]d ESCAPE '\'
			OR t.name ILIKE $%[1]d ESCAPE '\' OR CAST(m.match_date::date AS TEXT) ILIKE $%[1]d ESCAPE '\'
			OR CAST(m.match_length AS TEXT) ILIKE $%[1]d ESCAPE '\')`, next))
		args = append(args, sqlshared.ContainsPattern(opts.Text))
		next++
	}
	if opts.Unassigned {
		clauses = append(clauses, "m.tournament_id IS NULL")
	}
	if len(opts.TournamentIDs) > 0 {
		ph := make([]string, len(opts.TournamentIDs))
		for i, id := range opts.TournamentIDs {
			ph[i] = fmt.Sprintf("$%d", next)
			args = append(args, id)
			next++
		}
		clauses = append(clauses, "m.tournament_id IN ("+strings.Join(ph, ",")+")")
	}
	if opts.IDs != nil {
		if len(opts.IDs) == 0 {
			clauses = append(clauses, "1 = 0")
		} else {
			ph := make([]string, len(opts.IDs))
			for i, id := range opts.IDs {
				ph[i] = fmt.Sprintf("$%d", next)
				args = append(args, id)
				next++
			}
			clauses = append(clauses, "m.id IN ("+strings.Join(ph, ",")+")")
		}
	}
	// Compare on the date part so an inclusive DateTo (e.g. a whole-year filter
	// "…-12-31") still matches a match timestamped later that same day.
	if opts.DateFrom != "" {
		clauses = append(clauses, fmt.Sprintf("m.match_date::date >= $%d", next))
		args = append(args, opts.DateFrom)
		next++
	}
	if opts.DateTo != "" {
		clauses = append(clauses, fmt.Sprintf("m.match_date::date <= $%d", next))
		args = append(args, opts.DateTo)
		next++
	}
	if len(opts.MatchLength) > 0 {
		ph := make([]string, len(opts.MatchLength))
		for i, ml := range opts.MatchLength {
			ph[i] = fmt.Sprintf("$%d", next)
			args = append(args, ml)
			next++
		}
		clauses = append(clauses, "m.match_length IN ("+strings.Join(ph, ",")+")")
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return " AND " + strings.Join(clauses, " AND "), args
}

// Get returns the match with the given id, or ErrNotFound.
func (s *matchStore) Get(ctx context.Context, scope string, id int64) (*domain.Match, error) {
	return s.getIn(ctx, s.db, scope, id)
}

// getIn is Get read through db, a transaction of the caller's.
func (s *matchStore) getIn(ctx context.Context, db execer, scope string, id int64) (*domain.Match, error) {
	row := db.QueryRow(ctx,
		`SELECT `+matchSelectCols+` FROM match m
		 LEFT JOIN tournament t ON m.tournament_id = t.id
		 WHERE m.id = $1 AND m.tenant_id = $2`,
		id, tenantID(scope))
	m, err := scanMatch(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("postgres: get match %d: %w", id, storage.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: get match %d: %w", id, err)
	}
	return &m, nil
}

// Count returns how many matches satisfy the filters of opts.
func (s *matchStore) Count(ctx context.Context, scope string, opts storage.MatchListOpts) (int, error) {
	opts, err := s.withPlayerSpellings(ctx, scope, opts)
	if err != nil {
		return 0, err
	}
	args := []any{tenantID(scope)}
	whereSQL, filterArgs := buildMatchListWhere(opts, len(args)+1)
	args = append(args, filterArgs...)
	var n int
	err = s.db.QueryRow(ctx, `SELECT COUNT(*) FROM match m
		 LEFT JOIN tournament t ON m.tournament_id = t.id
		 WHERE m.tenant_id = $1`+whereSQL, args...).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("postgres: count matches: %w", err)
	}
	return n, nil
}

// List streams stored matches, filtered/ordered/paginated per opts. A zero
// MatchListOpts streams every match, most recent first.
func (s *matchStore) List(ctx context.Context, scope string, opts storage.MatchListOpts) iter.Seq2[*domain.Match, error] {
	return func(yield func(*domain.Match, error) bool) {
		opts, err := s.withPlayerSpellings(ctx, scope, opts)
		if err != nil {
			yield(nil, err)
			return
		}
		args := []any{tenantID(scope)}
		prOrder, byPR, err := sqlshared.MatchPRSort(ctx, binder{db: s.db}.shared(), scope, opts.Sort)
		if err != nil {
			yield(nil, fmt.Errorf("postgres: list matches: %w", err))
			return
		}
		join := sqlshared.RebindFrom(prOrder.Join, len(args)+1)
		args = append(args, prOrder.JoinArgs...)
		whereSQL, filterArgs := buildMatchListWhere(opts, len(args)+1)
		args = append(args, filterArgs...)
		orderBy := domain.MatchOrderByClause(opts.Sort)
		if byPR {
			orderBy = sqlshared.RebindFrom(prOrder.OrderBy, len(args)+1)
			args = append(args, prOrder.OrderArgs...)
		}
		query := `SELECT ` + matchSelectCols + ` FROM match m
			 LEFT JOIN tournament t ON m.tournament_id = t.id` + join + `
			 WHERE m.tenant_id = $1` + whereSQL +
			` ORDER BY ` + orderBy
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
			yield(nil, fmt.Errorf("postgres: list matches: %w", err))
			return
		}
		defer rows.Close()
		for rows.Next() {
			m, err := scanMatch(rows)
			if err != nil {
				yield(nil, fmt.Errorf("postgres: list matches: %w", err))
				return
			}
			if !yield(&m, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(nil, fmt.Errorf("postgres: list matches: %w", err))
		}
	}
}

// Update changes the editable header fields of a match. matchDate is either
// empty or a "2006-01-02" date string.
func (s *matchStore) Update(ctx context.Context, scope string, id int64, player1Name, player2Name, matchDate string) error {
	var dateVal any
	if matchDate != "" {
		t, err := time.Parse("2006-01-02", matchDate)
		if err != nil {
			return fmt.Errorf("postgres: update match %d: invalid date %q: %w", id, matchDate, err)
		}
		// The year-1 day is how a client echoes an undated match back.
		dateVal = nullableTime(t)
	}
	tenant := tenantID(scope)
	return s.inTx(ctx, fmt.Sprintf("update match %d", id), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`UPDATE match SET player1_name = $1, player2_name = $2, match_date = $3
			 WHERE id = $4 AND tenant_id = $5`,
			player1Name, player2Name, dateVal, id, tenant); err != nil {
			return err
		}
		return refreshMatchPositionDates(ctx, tx, tenant, id)
	})
}

// ReplaceHeader rewrites a match's header columns in place — see
// storage.MatchStore. The hashes go in through nullableString for the same
// reason Save does it: their UNIQUE index counts two empty strings as a
// duplicate, where two NULLs are two unknowns.
func (s *matchStore) ReplaceHeader(ctx context.Context, scope string, id int64, m *domain.Match) error {
	return withMatchWrite(ctx, s.db, m, func(db execer) error {
		tag, err := db.Exec(ctx,
			`UPDATE match SET player1_name = $1, player2_name = $2, event = $3, location = $4,
		                  round = $5, match_length = $6, match_date = $7, game_count = $8,
		                  match_hash = $9, canonical_hash = $10, dice_hash = $11,
		                  player1_elo = $12, player2_elo = $13, player1_experience = $14,
		                  player2_experience = $15, transcriber = $16, has_jacoby = $17,
		                  has_beaver = $18, engine_version = $19,
		                  video_source = NULLIF(COALESCE($20, video_source), ''),
		                  final_score_1 = COALESCE($21, final_score_1), final_score_2 = COALESCE($22, final_score_2),
		                  winner = CASE WHEN $21::integer IS NULL THEN winner ELSE $23 END
		 WHERE id = $24 AND tenant_id = $25`,
			append(append(append([]any{m.Player1Name, m.Player2Name, m.Event, m.Location,
				m.Round, m.MatchLength, nullableTime(m.MatchDate), m.GameCount,
				nullableString(m.MatchHash), nullableString(m.CanonicalHash), nullableString(m.DiceHash)},
				sourceMetadataArgs(m)...), resultArgs(m)...), id, tenantID(scope))...)
		if err != nil {
			return fmt.Errorf("postgres: replace match %d header: %w", id, err)
		}
		// A replacement names its match: none there means the caller holds a
		// stale id, which must not pass for a rewrite.
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("postgres: replace match %d header: %w", id, storage.ErrNotFound)
		}
		if m.VideoSource != nil {
			if _, err := writeFirstVideo(ctx, db, tenantID(scope), id, m.Video()); err != nil {
				return fmt.Errorf("postgres: replace match %d video: %w", id, err)
			}
		}
		if err := refreshMatchPositionDates(ctx, db, tenantID(scope), id); err != nil {
			return fmt.Errorf("postgres: replace match %d header: %w", id, err)
		}
		return nil
	})
}

// SetVideo writes the first piece of a match's video — see
// storage.MatchStore.
func (s *matchStore) SetVideo(ctx context.Context, scope string, id int64, v domain.MatchVideo) error {
	if err := storage.ValidMatchVideo(v); err != nil {
		return fmt.Errorf("postgres: set match %d video: %w", id, err)
	}
	err := withTx(ctx, s.db, func(tx execer) error {
		switch found, err := writeFirstVideo(ctx, tx, tenantID(scope), id, v); {
		case err != nil:
			return err
		case !found:
			return storage.ErrNotFound
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("postgres: set match %d video: %w", id, err)
	}
	return nil
}

// SetVideoSource attaches or detaches (empty) the source of a match's first
// video piece, its link and interval kept.
func (s *matchStore) SetVideoSource(ctx context.Context, scope string, id int64, source string) error {
	err := withTx(ctx, s.db, func(tx execer) error {
		m, err := s.getIn(ctx, tx, scope, id)
		if err != nil {
			return err
		}
		v := m.Video()
		v.Source = source
		_, err = writeFirstVideo(ctx, tx, tenantID(scope), id, v)
		return err
	})
	if err != nil {
		return fmt.Errorf("postgres: set match %d video source: %w", id, err)
	}
	return nil
}

// UpdateComment sets the free-text comment on a match, signed by the
// context's comment author (storage.WithCommentAuthor).
func (s *matchStore) UpdateComment(ctx context.Context, scope string, id int64, comment string) error {
	if _, err := s.db.Exec(ctx,
		`UPDATE match SET comment = $1, comment_author = $2 WHERE id = $3 AND tenant_id = $4`,
		comment, storage.CommentAuthorFromContext(ctx), id, tenantID(scope)); err != nil {
		return fmt.Errorf("postgres: update match %d comment: %w", id, err)
	}
	return nil
}

// deleteOrphanedPositions removes every position in ids (within the scope's
// tenant) that nothing holds any more — sqlshared.PurgeOrphanPositions, over a
// raw handle.
func deleteOrphanedPositions(ctx context.Context, tx execer, scope string, ids []int64) error {
	return sqlshared.PurgeOrphanPositions(ctx, shared{tx}, scope, ids)
}

// refreshPositionDates is refreshPositionMatchDates for the shared stores.
func refreshPositionDates(ctx context.Context, tx sqlshared.Execer, scope string, ids []int64) error {
	sh, ok := tx.(shared)
	if !ok {
		return fmt.Errorf("refresh position match dates: foreign execer %T: %w", tx, storage.ErrInternal)
	}
	return refreshPositionMatchDates(ctx, sh.db, tenantID(scope), ids)
}

// DeleteCascade — see sqlshared.DeleteMatchCascade.
func (s *matchStore) DeleteCascade(ctx context.Context, scope string, id int64) error {
	return sqlshared.DeleteMatchCascade(ctx, binder{s.db}.shared(), scope, id, refreshPositionDates)
}

// DeleteGames removes a match's games (moves and move analyses cascade off
// them) and returns the positions they referenced, without touching the match
// row — see storage.MatchStore. The collection query is DeleteCascade's, run
// before the delete for the same reason: the moves that name the positions are
// about to be gone.
func (s *matchStore) DeleteGames(ctx context.Context, scope string, matchID int64) ([]int64, error) {
	tenant := tenantID(scope)
	var positionIDs []int64
	err := s.inTx(ctx, fmt.Sprintf("delete games of match %d", matchID), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT DISTINCT mv.position_id
			 FROM move mv INNER JOIN game g ON mv.game_id = g.id
			 WHERE g.match_id = $1 AND mv.tenant_id = $2 AND mv.position_id IS NOT NULL`,
			matchID, tenant)
		if err != nil {
			return fmt.Errorf("collect positions: %w", err)
		}
		for rows.Next() {
			var pid int64
			if err := rows.Scan(&pid); err != nil {
				rows.Close()
				return fmt.Errorf("scan position id: %w", err)
			}
			positionIDs = append(positionIDs, pid)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("collect positions: %w", err)
		}

		if _, err := tx.Exec(ctx, `DELETE FROM match_stats WHERE match_id = $1 AND tenant_id = $2`, matchID, tenant); err != nil {
			return fmt.Errorf("invalidate match stats: %w", err)
		}
		// move/move_analysis cascade off the game delete.
		if _, err := tx.Exec(ctx,
			`DELETE FROM game WHERE match_id = $1 AND tenant_id = $2`, matchID, tenant); err != nil {
			return err
		}
		return refreshPositionMatchDates(ctx, tx, tenant, positionIDs)
	})
	if err != nil {
		return nil, err
	}
	return positionIDs, nil
}

// PurgeOrphanPositions drops the positions in ids that nothing holds any more
// — see storage.MatchStore and sqlshared.PurgeOrphanPositions, the half of
// DeleteCascade a replacement needs on its own, once the new rows are written.
func (s *matchStore) PurgeOrphanPositions(ctx context.Context, scope string, ids []int64) error {
	if err := deleteOrphanedPositions(ctx, s.db, scope, ids); err != nil {
		return fmt.Errorf("postgres: purge orphan positions: %w", err)
	}
	return nil
}

// SwapPlayers — see sqlshared.SwapMatchPlayers.
func (s *matchStore) SwapPlayers(ctx context.Context, scope string, id int64) error {
	return sqlshared.SwapMatchPlayers(ctx, binder{s.db}.shared(), scope, id)
}

// SwapRefusal — see storage.MatchStore.
func (s *matchStore) SwapRefusal(ctx context.Context, scope string, id int64) error {
	return sqlshared.SwapRefusal(ctx, binder{s.db}.shared(), scope, id)
}

// MergePlayers records every other name as an alias of canonical
// (storage.AliasStore.Set): the matches keep the names their files wrote, and
// the stats, the players table, the search and every later import read them
// as canonical.
func (s *matchStore) MergePlayers(ctx context.Context, scope string, names []string, canonical string) error {
	return sqlshared.MergeAliases(ctx, shared(binder{s.db}), scope, storage.AliasPlayer, names, canonical)
}

// inTx runs fn inside a transaction started from the store's execer. When the
// store is already bound to a transaction the pgx.Tx opens a savepoint, so the
// operation is atomic in either binding.
func (s *matchStore) inTx(ctx context.Context, what string, fn func(pgx.Tx) error) error {
	b, ok := s.db.(txBeginner)
	if !ok {
		return fmt.Errorf("postgres: %s: execer cannot begin a transaction: %w", what, storage.ErrInternal)
	}
	tx, err := b.Begin(ctx)
	if err != nil {
		return fmt.Errorf("postgres: %s: begin: %w", what, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return fmt.Errorf("postgres: %s: %w", what, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: %s: commit: %w", what, err)
	}
	return nil
}

// SetLastVisitedPosition records the last position index viewed in a match.
func (s *matchStore) SetLastVisitedPosition(ctx context.Context, scope string, id int64, positionIndex int) error {
	if _, err := s.db.Exec(ctx,
		`UPDATE match SET last_visited_position = $1, last_visited_at = clock_timestamp() WHERE id = $2 AND tenant_id = $3`,
		positionIndex, id, tenantID(scope)); err != nil {
		return fmt.Errorf("postgres: set last visited position for match %d: %w", id, err)
	}
	return nil
}

// LastVisited returns the most recently visited match, falling back to the
// most recent match when none has been visited, or ErrNotFound when the
// scope holds no matches.
func (s *matchStore) LastVisited(ctx context.Context, scope string) (*domain.Match, error) {
	tenant := tenantID(scope)
	row := s.db.QueryRow(ctx,
		`SELECT `+matchSelectCols+` FROM match m
		 LEFT JOIN tournament t ON m.tournament_id = t.id
		 WHERE m.tenant_id = $1 AND m.last_visited_position >= 0
		 ORDER BY m.last_visited_at DESC NULLS LAST, m.import_date DESC, m.id DESC LIMIT 1`, tenant)
	m, err := scanMatch(row)
	if err == nil {
		return &m, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("postgres: last visited match: %w", err)
	}

	row = s.db.QueryRow(ctx,
		`SELECT `+matchSelectCols+` FROM match m
		 LEFT JOIN tournament t ON m.tournament_id = t.id
		 WHERE m.tenant_id = $1`+matchOrderClause+` LIMIT 1`, tenant)
	m, err = scanMatch(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("postgres: last visited match: %w", storage.ErrNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: last visited match: %w", err)
	}
	return &m, nil
}

const gameInsertSQL = `INSERT INTO game (
	tenant_id, match_id, game_number, initial_score_1, initial_score_2,
	winner, points_won, move_count
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`

// CreateGame stores a new game and returns its id, updating g.ID in place.
func (s *matchStore) CreateGame(ctx context.Context, scope string, g *domain.Game) (int64, error) {
	var id int64
	err := s.db.QueryRow(ctx, gameInsertSQL,
		tenantID(scope), g.MatchID, g.GameNumber,
		g.InitialScore[0], g.InitialScore[1],
		g.Winner, g.PointsWon, g.MoveCount).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("postgres: create game: %w", referenced(err))
	}
	g.ID = id
	// The match gains moves: its rows no longer cover all of them.
	if _, err := s.db.Exec(ctx, `DELETE FROM match_stats WHERE match_id = $1 AND tenant_id = $2`, g.MatchID, tenantID(scope)); err != nil {
		return 0, fmt.Errorf("postgres: invalidate match stats: %w", err)
	}
	return id, nil
}

// CreateGames stores the games in order, as CreateGame does one by one, in one
// round trip: the inserts, then one match_stats invalidation per match.
func (s *matchStore) CreateGames(ctx context.Context, scope string, gs []*domain.Game) error {
	bt, ok := s.db.(batcher)
	if !ok || len(gs) < 2 {
		for _, g := range gs {
			if _, err := s.CreateGame(ctx, scope, g); err != nil {
				return err
			}
		}
		return nil
	}
	tenant := tenantID(scope)
	b := &pgx.Batch{}
	var matchIDs []int64
	seen := map[int64]bool{}
	for _, g := range gs {
		b.Queue(gameInsertSQL, tenant, g.MatchID, g.GameNumber,
			g.InitialScore[0], g.InitialScore[1], g.Winner, g.PointsWon, g.MoveCount)
		if !seen[g.MatchID] {
			seen[g.MatchID] = true
			matchIDs = append(matchIDs, g.MatchID)
		}
	}
	b.Queue(`DELETE FROM match_stats WHERE match_id = ANY($1) AND tenant_id = $2`, matchIDs, tenant)
	res := bt.SendBatch(ctx, b)
	for _, g := range gs {
		if err := res.QueryRow().Scan(&g.ID); err != nil {
			_ = res.Close()
			return fmt.Errorf("postgres: create game: %w", referenced(err))
		}
	}
	if _, err := res.Exec(); err != nil {
		_ = res.Close()
		return fmt.Errorf("postgres: invalidate match stats: %w", err)
	}
	if err := res.Close(); err != nil {
		return fmt.Errorf("postgres: create games: %w", referenced(err))
	}
	return nil
}

// Games streams the games of a match ordered by game number.
func (s *matchStore) Games(ctx context.Context, scope string, matchID int64) iter.Seq2[*domain.Game, error] {
	return func(yield func(*domain.Game, error) bool) {
		rows, err := s.db.Query(ctx,
			`SELECT id, match_id, COALESCE(game_number,0),
			        COALESCE(initial_score_1,0), COALESCE(initial_score_2,0),
			        COALESCE(winner,0), COALESCE(points_won,0), COALESCE(move_count,0)
			 FROM game WHERE match_id = $1 AND tenant_id = $2
			 ORDER BY game_number, id`,
			matchID, tenantID(scope))
		if err != nil {
			yield(nil, fmt.Errorf("postgres: list games: %w", err))
			return
		}
		defer rows.Close()
		for rows.Next() {
			var g domain.Game
			var s1, s2 int32
			if err := rows.Scan(&g.ID, &g.MatchID, &g.GameNumber,
				&s1, &s2, &g.Winner, &g.PointsWon, &g.MoveCount); err != nil {
				yield(nil, fmt.Errorf("postgres: list games: %w", err))
				return
			}
			g.InitialScore = [2]int32{s1, s2}
			if !yield(&g, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(nil, fmt.Errorf("postgres: list games: %w", err))
		}
	}
}

// moveSelectCols reads a domain.Move (scanMove is its counterpart);
// moveSelectColsMV is the same list qualified with the alias mv for joins.
var moveSelectCols = `id, game_id, COALESCE(move_number,0), ` + sqlshared.TenantActionLabelOrEmptySQL("move.move_type") + `,
	position_id, COALESCE(player,0), COALESCE(dice_1,0), COALESCE(dice_2,0),
	COALESCE(checker_move,''), ` + sqlshared.TenantActionLabelOrEmptySQL("move.cube_action") + `, luck_mp,
	decision_ms, cube_decision_ms, roll_tick_ms, tick_ms`

var moveSelectColsMV = `mv.id, mv.game_id, COALESCE(mv.move_number,0), ` + sqlshared.TenantActionLabelOrEmptySQL("mv.move_type") + `,
	mv.position_id, COALESCE(mv.player,0), COALESCE(mv.dice_1,0), COALESCE(mv.dice_2,0),
	COALESCE(mv.checker_move,''), ` + sqlshared.TenantActionLabelOrEmptySQL("mv.cube_action") + `, mv.luck_mp,
	mv.decision_ms, mv.cube_decision_ms, mv.roll_tick_ms, mv.tick_ms`

func scanMove(sc scanner) (domain.Move, error) {
	var mv domain.Move
	var d1, d2 int32
	var positionID *int64
	var luckMP *int32
	if err := sc.Scan(&mv.ID, &mv.GameID, &mv.MoveNumber, &mv.MoveType,
		&positionID, &mv.Player, &d1, &d2, &mv.CheckerMove, &mv.CubeAction, &luckMP,
		&mv.DecisionMS, &mv.CubeDecisionMS, &mv.RollTickMS, &mv.TickMS); err != nil {
		return domain.Move{}, err
	}
	mv.Dice = [2]int32{d1, d2}
	if positionID != nil {
		mv.PositionID = *positionID
	}
	mv.LuckMP = luckMP
	return mv, nil
}

// scanScoredMove reads moveSelectColsMV followed by the Position's analysis
// blob and its PlayPositionColumns, and scores the play from them.
func scanScoredMove(rows pgx.Rows, scorer sqlshared.PlayScorer) (domain.Move, error) {
	var mv domain.Move
	var d1, d2 int32
	var positionID *int64
	var data []byte
	var pp sqlshared.PlayPositionRow
	if err := rows.Scan(append([]any{&mv.ID, &mv.GameID, &mv.MoveNumber, &mv.MoveType,
		&positionID, &mv.Player, &d1, &d2, &mv.CheckerMove, &mv.CubeAction, &mv.LuckMP,
		&mv.DecisionMS, &mv.CubeDecisionMS, &mv.RollTickMS, &mv.TickMS, &data}, pp.Dest()...)...); err != nil {
		return domain.Move{}, err
	}
	mv.Dice = [2]int32{d1, d2}
	if positionID != nil {
		mv.PositionID = *positionID
	}
	scorer.Score(&mv, data, pp)
	return mv, nil
}

// MovesByPositions — see storage.MatchStore.
func (s *matchStore) MovesByPositions(ctx context.Context, scope string, positionIDs []int64) (map[int64][]*domain.Move, error) {
	out := make(map[int64][]*domain.Move)
	if len(positionIDs) == 0 {
		return out, nil
	}
	rows, err := s.db.Query(ctx,
		`SELECT `+moveSelectCols+` FROM move WHERE position_id = ANY($1) AND tenant_id = $2 ORDER BY id`,
		positionIDs, tenantID(scope))
	if err != nil {
		return nil, fmt.Errorf("postgres: moves by positions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		mv, err := scanMove(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: moves by positions: %w", err)
		}
		out[mv.PositionID] = append(out[mv.PositionID], &mv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: moves by positions: %w", err)
	}
	return out, nil
}

// MatchIDsReachedBy — see storage.MatchStore.
func (s *matchStore) MatchIDsReachedBy(ctx context.Context, scope string, positionIDs []int64) ([]int64, error) {
	ids := []int64{}
	if len(positionIDs) == 0 {
		return ids, nil
	}
	rows, err := s.db.Query(ctx,
		`SELECT DISTINCT g.match_id FROM move mv JOIN game g ON g.id = mv.game_id
		 WHERE mv.position_id = ANY($1) AND mv.tenant_id = $2 ORDER BY g.match_id`,
		positionIDs, tenantID(scope))
	if err != nil {
		return nil, fmt.Errorf("postgres: matches reached by positions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("postgres: matches reached by positions: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: matches reached by positions: %w", err)
	}
	return ids, nil
}

// CreateMoveAnalysis — see storage.MatchStore. The rate and equity columns
// are BIGINT here (schema 001), so the values are stored rounded: nothing
// writes fractional move analyses any more, and a copy of an old SQLite file
// carries them only as far as this rounding.
func (s *matchStore) CreateMoveAnalysis(ctx context.Context, scope string, ma *domain.MoveAnalysis) (int64, error) {
	var id int64
	err := s.db.QueryRow(ctx,
		`INSERT INTO move_analysis (tenant_id, move_id, analysis_type, depth, equity, equity_error,
		    win_rate, gammon_rate, backgammon_rate, opponent_win_rate, opponent_gammon_rate, opponent_backgammon_rate)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`,
		tenantID(scope), ma.MoveID, ma.AnalysisType, ma.Depth,
		int64(math.Round(ma.Equity)), int64(math.Round(ma.EquityError)),
		int64(math.Round(ma.WinRate)), int64(math.Round(ma.GammonRate)), int64(math.Round(ma.BackgammonRate)),
		int64(math.Round(ma.OpponentWinRate)), int64(math.Round(ma.OpponentGammonRate)), int64(math.Round(ma.OpponentBackgammonRate))).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("postgres: create move analysis: %w", referenced(err))
	}
	ma.ID = id
	return id, nil
}

// MoveAnalysesByMatch — see storage.MatchStore.
func (s *matchStore) MoveAnalysesByMatch(ctx context.Context, scope string, matchID int64) iter.Seq2[*domain.MoveAnalysis, error] {
	return func(yield func(*domain.MoveAnalysis, error) bool) {
		rows, err := s.db.Query(ctx,
			`SELECT ma.id, ma.move_id, COALESCE(ma.analysis_type,''), COALESCE(ma.depth,''),
			        COALESCE(ma.equity,0), COALESCE(ma.equity_error,0),
			        COALESCE(ma.win_rate,0), COALESCE(ma.gammon_rate,0), COALESCE(ma.backgammon_rate,0),
			        COALESCE(ma.opponent_win_rate,0), COALESCE(ma.opponent_gammon_rate,0), COALESCE(ma.opponent_backgammon_rate,0)
			 FROM move_analysis ma
			 INNER JOIN move mv ON ma.move_id = mv.id
			 INNER JOIN game g ON mv.game_id = g.id
			 WHERE g.match_id = $1 AND ma.tenant_id = $2
			 ORDER BY g.game_number, mv.move_number, mv.id, ma.id`,
			matchID, tenantID(scope))
		if err != nil {
			yield(nil, fmt.Errorf("postgres: list move analyses: %w", err))
			return
		}
		defer rows.Close()
		for rows.Next() {
			var ma domain.MoveAnalysis
			var eq, eqErr, win, gam, bg, oWin, oGam, oBg int64
			if err := rows.Scan(&ma.ID, &ma.MoveID, &ma.AnalysisType, &ma.Depth,
				&eq, &eqErr, &win, &gam, &bg, &oWin, &oGam, &oBg); err != nil {
				yield(nil, fmt.Errorf("postgres: list move analyses: %w", err))
				return
			}
			ma.Equity, ma.EquityError = float64(eq), float64(eqErr)
			ma.WinRate, ma.GammonRate, ma.BackgammonRate = float64(win), float64(gam), float64(bg)
			ma.OpponentWinRate, ma.OpponentGammonRate, ma.OpponentBackgammonRate = float64(oWin), float64(oGam), float64(oBg)
			if !yield(&ma, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(nil, fmt.Errorf("postgres: list move analyses: %w", err))
		}
	}
}

const moveInsertSQL = `INSERT INTO move (
	tenant_id, game_id, move_number, move_type, position_id, player,
	dice_1, dice_2, checker_move, cube_action, luck_mp,
	decision_ms, cube_decision_ms, decision_error_mp, is_close_cube,
	roll_tick_ms, tick_ms
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17) RETURNING id`

// CreateMove stores a new move and returns its id, updating mv.ID in place. A
// zero PositionID is stored as NULL (no associated position).
func (s *matchStore) CreateMove(ctx context.Context, scope string, mv *domain.Move) (int64, error) {
	var positionID any
	if mv.PositionID != 0 {
		positionID = mv.PositionID
	}
	var luckMP any
	if mv.LuckMP != nil {
		luckMP = *mv.LuckMP
	}
	moveType, err := actionCode(ctx, s.db, tenantID(scope), mv.MoveType)
	if err != nil {
		return 0, fmt.Errorf("postgres: create move: %w", err)
	}
	cubeAction, err := actionCode(ctx, s.db, tenantID(scope), mv.CubeAction)
	if err != nil {
		return 0, fmt.Errorf("postgres: create move: %w", err)
	}
	decisionErr, closeCube, err := sqlshared.PlayedDecisionArgs(ctx, binder{s.db}.shared(), scope, mv.PositionID, mv.CheckerMove, mv.CubeAction)
	if err != nil {
		return 0, fmt.Errorf("postgres: create move: %w", err)
	}
	insertSQL := moveInsertSQL
	if positionID != nil {
		insertSQL = moveInsertDatingSQL
	}
	var id int64
	err = s.db.QueryRow(ctx, insertSQL,
		tenantID(scope), mv.GameID, mv.MoveNumber, moveType, positionID, mv.Player,
		mv.Dice[0], mv.Dice[1], mv.CheckerMove, cubeAction, luckMP,
		sqlshared.MSArg(mv.DecisionMS), sqlshared.MSArg(mv.CubeDecisionMS), decisionErr, closeCube,
		sqlshared.MSArg(mv.RollTickMS), sqlshared.MSArg(mv.TickMS)).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("postgres: create move: %w", referenced(err))
	}
	mv.ID = id
	return id, nil
}

// batcher is what pgxpool.Pool and pgx.Tx both give: several statements sent
// in one round trip.
type batcher interface {
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

// CreateMoves stores the moves in order, as CreateMove does one by one, in
// two round trips whatever their number: the analysis each position scores
// its moves by is read once per position, then the inserts go out together.
func (s *matchStore) CreateMoves(ctx context.Context, scope string, mvs []*domain.Move) error {
	if _, ok := s.db.(batcher); !ok || len(mvs) < 2 {
		for _, mv := range mvs {
			if _, err := s.CreateMove(ctx, scope, mv); err != nil {
				return err
			}
		}
		return nil
	}
	tenant := tenantID(scope)
	for start := 0; start < len(mvs); start += saveManyChunk {
		if err := s.createMovesChunk(ctx, tenant, mvs[start:min(start+saveManyChunk, len(mvs))]); err != nil {
			return err
		}
	}
	return nil
}

func (s *matchStore) createMovesChunk(ctx context.Context, tenant int64, mvs []*domain.Move) error {
	var positionIDs []int64
	seen := map[int64]bool{}
	for _, mv := range mvs {
		if mv.PositionID != 0 && !seen[mv.PositionID] {
			seen[mv.PositionID] = true
			positionIDs = append(positionIDs, mv.PositionID)
		}
	}
	bases, err := s.playedDecisionBases(ctx, tenant, positionIDs)
	if err != nil {
		return fmt.Errorf("postgres: create moves: read analysis of move: %w", err)
	}

	rows := make([][]any, len(mvs))
	for i, mv := range mvs {
		var positionID any
		if mv.PositionID != 0 {
			positionID = mv.PositionID
		}
		var luckMP any
		if mv.LuckMP != nil {
			luckMP = *mv.LuckMP
		}
		moveType, err := actionCode(ctx, s.db, tenant, mv.MoveType)
		if err != nil {
			return fmt.Errorf("postgres: create move: %w", err)
		}
		cubeAction, err := actionCode(ctx, s.db, tenant, mv.CubeAction)
		if err != nil {
			return fmt.Errorf("postgres: create move: %w", err)
		}
		decisionErr, closeCube := bases[mv.PositionID].Args(mv.CheckerMove, mv.CubeAction)
		rows[i] = []any{
			tenant, mv.GameID, mv.MoveNumber, moveType, positionID, mv.Player,
			mv.Dice[0], mv.Dice[1], mv.CheckerMove, cubeAction, luckMP,
			sqlshared.MSArg(mv.DecisionMS), sqlshared.MSArg(mv.CubeDecisionMS), decisionErr, closeCube,
			sqlshared.MSArg(mv.RollTickMS), sqlshared.MSArg(mv.TickMS),
		}
	}
	q, args, err := bulkStatement(ctx, s.db, moveBulkInsertSQL, moveBulkTypes, rows)
	if err != nil {
		return err
	}
	res, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("postgres: create move: %w", referenced(err))
	}
	defer res.Close()
	ids := make([]int64, 0, len(mvs))
	type undated struct {
		position int64
		date     time.Time
	}
	var skipped []undated
	for res.Next() {
		var id, position *int64
		var date *time.Time
		if err := res.Scan(&id, &position, &date); err != nil {
			return fmt.Errorf("postgres: create move: %w", err)
		}
		if id != nil {
			ids = append(ids, *id)
		} else if position != nil && date != nil {
			skipped = append(skipped, undated{*position, *date})
		}
	}
	if err := res.Err(); err != nil {
		return fmt.Errorf("postgres: create move: %w", referenced(err))
	}
	res.Close()
	for _, u := range skipped {
		if _, err := s.db.Exec(ctx, positionDateByKeySQL, tenant, u.position, u.date); err != nil {
			return fmt.Errorf("postgres: create move: date position %d: %w", u.position, err)
		}
	}
	if len(ids) != len(mvs) {
		return fmt.Errorf("postgres: create move: %d ids for %d moves", len(ids), len(mvs))
	}
	// The sequence hands ids in the order of the rows; RETURNING promises none.
	slices.Sort(ids)
	for i, mv := range mvs {
		mv.ID = ids[i]
	}
	return analyzeFirstOfTenant(ctx, s.db, "move", "id", tenant, ids[0])
}

// playedDecisionBases reads what scores a move at each position, by position;
// a position without analysis has no entry.
func (s *matchStore) playedDecisionBases(ctx context.Context, tenant int64, positionIDs []int64) (map[int64]*sqlshared.PlayedDecisionBasis, error) {
	bases := make(map[int64]*sqlshared.PlayedDecisionBasis, len(positionIDs))
	if len(positionIDs) == 0 {
		return bases, nil
	}
	err := withPinnedPlan(ctx, s.db, func() error {
		rows, err := s.db.Query(ctx, playedDecisionBasesSQL, positionIDs, tenant)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			basis, err := sqlshared.ScanPlayedDecisionBasis(func(dest ...any) error {
				return rows.Scan(append([]any{&id}, dest...)...)
			})
			if err != nil {
				return err
			}
			bases[id] = basis
		}
		return rows.Err()
	})
	return bases, err
}

var playedDecisionBasesSQL = strings.NewReplacer("SELECT ", "SELECT p.id, ",
	"WHERE p.id = ? AND p.tenant_id = ?", "WHERE p.tenant_id = $2 AND p.id = ANY($1)").
	Replace(sqlshared.PlayedDecisionAnalysisSQL(shared{}))

// moveBulkTypes are the columns of moveInsertSQL, in order.
var moveBulkTypes = []string{
	bulkBigint, bulkBigint, bulkBigint, bulkInt, bulkBigint, bulkBigint,
	bulkBigint, bulkBigint, bulkText, bulkInt, bulkBigint,
	bulkBigint, bulkBigint, bulkBigint, bulkInt,
	bulkBigint, bulkBigint,
}

// moveBulkInsertSQL is moveInsertDatingSQL for a set of moves: a position takes
// the earliest date among the matches its new moves belong to, the date those
// moves written one by one would have lowered it to.
//
// Each table is reached by its key from a value already in hand, never through
// a join the planner may turn around: in a tenant it has no statistics for, it
// would start from the tenant (one row, it believes) and read all of it once
// per chunk. Neither a scalar subquery nor a lateral one behind OFFSET 0 is
// flattened into the join, and the position updated is then the one found,
// by its ctid: joined by its key instead, the update starts from the tenant.
//
// A ctid names one version of the row. When another import dates the position
// after this statement's snapshot, Postgres rechecks the update on the newer
// version, whose ctid differs, and skips it. The statement therefore returns,
// after the ids of the moves (position NULL), each position it meant to date
// and did not; createMovesChunk dates those by key.
var moveBulkInsertSQL = `WITH ins AS (` + insertHead(moveInsertSQL) + " " + unnestSelect(moveBulkTypes) + ` RETURNING id, tenant_id, game_id, position_id),
	game_date AS (
	SELECT s.tenant_id, s.game_id,
	       (SELECT m.match_date FROM match m
	         WHERE m.tenant_id = s.tenant_id
	           AND m.id = (SELECT g.match_id FROM game g WHERE g.tenant_id = s.tenant_id AND g.id = s.game_id)) AS md
	  FROM (SELECT DISTINCT tenant_id, game_id FROM ins) s),
	d AS (
	SELECT i.tenant_id, i.position_id, MIN(gd.md) AS md
	  FROM ins i JOIN game_date gd ON gd.game_id = i.game_id AND gd.tenant_id = i.tenant_id
	 WHERE i.position_id IS NOT NULL
	 GROUP BY i.tenant_id, i.position_id),
	later AS (
	SELECT p.pctid, d.position_id, d.md
	  FROM d, LATERAL (SELECT p.ctid AS pctid, p.match_date FROM position p
	                    WHERE p.tenant_id = d.tenant_id AND p.id = d.position_id OFFSET 0) p
	 WHERE d.md IS NOT NULL AND (p.match_date IS NULL OR p.match_date > d.md)),
	dated AS (
	UPDATE position SET match_date = later.md FROM later WHERE position.ctid = later.pctid RETURNING position.id)
	SELECT id, NULL, NULL FROM ins
	UNION ALL
	SELECT NULL, l.position_id, l.md FROM later l WHERE NOT EXISTS (SELECT 1 FROM dated WHERE dated.id = l.position_id)`

// positionDateByKeySQL lowers one position's date by its key, the condition
// rechecked on whatever version of the row is current.
const positionDateByKeySQL = `UPDATE position SET match_date = $3
	WHERE tenant_id = $1 AND id = $2 AND (match_date IS NULL OR match_date > $3)`

// moveInsertDatingSQL is moveInsertSQL plus, in the same statement, the
// lowering of position.match_date to the date of the match the new move ties
// the position to (see the SQLite twin for why it compares instead of taking
// the MIN over the position's moves). One round-trip instead of two per move;
// $2 is the game, $5 the (non-NULL) position, $1 the tenant.
const moveInsertDatingSQL = `WITH ins AS (` + moveInsertSQL + `),
	dated AS (
	UPDATE position SET match_date = d.md
	FROM (SELECT m.match_date AS md FROM game g
	        JOIN match m ON m.id = g.match_id AND m.tenant_id = g.tenant_id
	       WHERE g.id = $2 AND g.tenant_id = $1) AS d
	WHERE position.id = $5 AND position.tenant_id = $1 AND d.md IS NOT NULL
	  AND (position.match_date IS NULL OR position.match_date > d.md))
	SELECT id FROM ins`

// positionMatchDateOnMoveSQL is the stand-alone form of the dating folded
// into moveInsertDatingSQL, for a move re-pointed to another position.
const positionMatchDateOnMoveSQL = `UPDATE position SET match_date = d.md
	FROM (SELECT m.match_date AS md FROM game g
	        JOIN match m ON m.id = g.match_id AND m.tenant_id = g.tenant_id
	       WHERE g.id = $1 AND g.tenant_id = $3) AS d
	WHERE position.id = $2 AND position.tenant_id = $3 AND d.md IS NOT NULL
	  AND (position.match_date IS NULL OR position.match_date > d.md)`

// refreshPositionMatchDates recomputes position.match_date for ids from every
// match that still reaches them: the exact form, for the rare edits that can
// raise the date (a match deleted, its date changed, its games replaced).
func refreshPositionMatchDates(ctx context.Context, db execer, tenant int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := db.Exec(ctx, `UPDATE position SET match_date =
		(SELECT MIN(m.match_date) FROM move mv
		   JOIN game g  ON g.id = mv.game_id AND g.tenant_id = mv.tenant_id
		   JOIN match m ON m.id = g.match_id AND m.tenant_id = g.tenant_id
		  WHERE mv.position_id = position.id AND mv.tenant_id = position.tenant_id)
		WHERE tenant_id = $1 AND id = ANY($2)`, tenant, ids)
	if err != nil {
		return fmt.Errorf("refresh position match dates: %w", err)
	}
	return nil
}

// refreshMatchPositionDates re-dates every position matchID reaches.
func refreshMatchPositionDates(ctx context.Context, db execer, tenant, matchID int64) error {
	_, err := db.Exec(ctx, `UPDATE position SET match_date =
		(SELECT MIN(m.match_date) FROM move mv
		   JOIN game g  ON g.id = mv.game_id AND g.tenant_id = mv.tenant_id
		   JOIN match m ON m.id = g.match_id AND m.tenant_id = g.tenant_id
		  WHERE mv.position_id = position.id AND mv.tenant_id = position.tenant_id)
		WHERE tenant_id = $1 AND id IN (SELECT mv.position_id FROM move mv
		   JOIN game g ON g.id = mv.game_id AND g.tenant_id = mv.tenant_id
		  WHERE g.match_id = $2 AND mv.tenant_id = $1 AND mv.position_id IS NOT NULL)`, tenant, matchID)
	if err != nil {
		return fmt.Errorf("refresh position match dates: %w", err)
	}
	return nil
}

// Moves streams the moves of a game ordered by move number.
func (s *matchStore) Moves(ctx context.Context, scope string, gameID int64) iter.Seq2[*domain.Move, error] {
	return func(yield func(*domain.Move, error) bool) {
		rows, err := s.db.Query(ctx,
			`SELECT `+moveSelectColsMV+`, a.data, `+sqlshared.PlayPositionColumns+`
			 FROM move mv LEFT JOIN analysis a
			   ON a.position_id = mv.position_id AND a.tenant_id = mv.tenant_id
			 LEFT JOIN position p
			   ON p.id = mv.position_id AND p.tenant_id = mv.tenant_id
			 WHERE mv.game_id = $1 AND mv.tenant_id = $2
			 ORDER BY mv.move_number, mv.id`,
			gameID, tenantID(scope))
		if err != nil {
			yield(nil, fmt.Errorf("postgres: list moves: %w", err))
			return
		}
		defer rows.Close()
		scorer := sqlshared.PlayScorer{}
		for rows.Next() {
			mv, err := scanScoredMove(rows, scorer)
			if err != nil {
				yield(nil, fmt.Errorf("postgres: list moves: %w", err))
				return
			}
			if !yield(&mv, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(nil, fmt.Errorf("postgres: list moves: %w", err))
		}
	}
}

// RecordedMoves — see storage.MatchStore.
func (s *matchStore) RecordedMoves(ctx context.Context, scope string, gameID int64) iter.Seq2[*domain.Move, error] {
	return func(yield func(*domain.Move, error) bool) {
		rows, err := s.db.Query(ctx,
			`SELECT `+moveSelectCols+` FROM move WHERE game_id = $1 AND tenant_id = $2 ORDER BY move_number, id`,
			gameID, tenantID(scope))
		if err != nil {
			yield(nil, fmt.Errorf("postgres: list recorded moves: %w", err))
			return
		}
		defer rows.Close()
		for rows.Next() {
			mv, err := scanMove(rows)
			if err != nil {
				yield(nil, fmt.Errorf("postgres: list recorded moves: %w", err))
				return
			}
			if !yield(&mv, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(nil, fmt.Errorf("postgres: list recorded moves: %w", err))
		}
	}
}

// LibraryMoves — see storage.MatchStore. One join read in a stream; its
// order is List's default order, so a walk pairs each row with the match the
// list shows at that place.
func (s *matchStore) LibraryMoves(ctx context.Context, scope string) iter.Seq2[*domain.LibraryMove, error] {
	return func(yield func(*domain.LibraryMove, error) bool) {
		rows, err := s.db.Query(ctx,
			`SELECT `+moveSelectColsMV+`, g.match_id, COALESCE(g.game_number,0)
			 FROM move mv INNER JOIN game g ON mv.game_id = g.id
			 INNER JOIN match m ON g.match_id = m.id
			 WHERE mv.tenant_id = $1
			 ORDER BY `+domain.MatchOrderByClause("")+`,
			   g.game_number, g.id, mv.move_number, mv.id`, tenantID(scope))
		if err != nil {
			yield(nil, fmt.Errorf("postgres: list library moves: %w", err))
			return
		}
		defer rows.Close()
		for rows.Next() {
			var lm domain.LibraryMove
			mv, err := scanMove(sqlshared.TrailingScan{Row: rows, Extra: []any{&lm.MatchID, &lm.GameNumber}})
			if err != nil {
				yield(nil, fmt.Errorf("postgres: list library moves: %w", err))
				return
			}
			lm.Move = mv
			if !yield(&lm, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(nil, fmt.Errorf("postgres: list library moves: %w", err))
		}
	}
}

// MovesByMatch streams every move of a match in chronological order (by game,
// then move). One query instead of Games + a Moves call per game: callers
// regroup by Move.GameID. Mirrors Moves' columns and MovePositions' match join.
func (s *matchStore) MovesByMatch(ctx context.Context, scope string, matchID int64) iter.Seq2[*domain.Move, error] {
	return func(yield func(*domain.Move, error) bool) {
		rows, err := s.db.Query(ctx,
			`SELECT `+moveSelectColsMV+`, a.data, `+sqlshared.PlayPositionColumns+`
			 FROM move mv INNER JOIN game g ON mv.game_id = g.id
			 LEFT JOIN analysis a
			   ON a.position_id = mv.position_id AND a.tenant_id = mv.tenant_id
			 LEFT JOIN position p
			   ON p.id = mv.position_id AND p.tenant_id = mv.tenant_id
			 WHERE g.match_id = $1 AND mv.tenant_id = $2
			 ORDER BY g.game_number, mv.move_number, mv.id`,
			matchID, tenantID(scope))
		if err != nil {
			yield(nil, fmt.Errorf("postgres: list moves by match: %w", err))
			return
		}
		defer rows.Close()
		scorer := sqlshared.PlayScorer{}
		for rows.Next() {
			mv, err := scanScoredMove(rows, scorer)
			if err != nil {
				yield(nil, fmt.Errorf("postgres: list moves by match: %w", err))
				return
			}
			if !yield(&mv, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(nil, fmt.Errorf("postgres: list moves by match: %w", err))
		}
	}
}

// xgPlayerToBlunderDB maps the XG move-player encoding (1 / -1) stored in the
// move table to the blunderDB encoding (0 = player 1, 1 = player 2). GnuBG
// imports are stored already converted to the XG encoding, so this one mapping
// covers every move source.
func xgPlayerToBlunderDB(player int32) int32 {
	if player == 1 {
		return 0
	}
	return 1
}

// MovePositions streams every position of a match in chronological order,
// each carrying its game / move context. Positions are returned as stored
// (from the player-on-roll point of view).
func (s *matchStore) MovePositions(ctx context.Context, scope string, matchID int64) iter.Seq2[*domain.MatchMovePosition, error] {
	return func(yield func(*domain.MatchMovePosition, error) bool) {
		tenant := tenantID(scope)

		var player1Name, player2Name string
		err := s.db.QueryRow(ctx,
			`SELECT COALESCE(player1_name,''), COALESCE(player2_name,'')
			 FROM match WHERE id = $1 AND tenant_id = $2`,
			matchID, tenant).Scan(&player1Name, &player2Name)
		if errors.Is(err, pgx.ErrNoRows) {
			yield(nil, fmt.Errorf("postgres: move positions for match %d: %w", matchID, storage.ErrNotFound))
			return
		}
		if err != nil {
			yield(nil, fmt.Errorf("postgres: move positions for match %d: %w", matchID, err))
			return
		}

		rows, err := s.db.Query(ctx,
			`SELECT mv.id, mv.game_id, COALESCE(g.game_number,0), COALESCE(mv.move_number,0),
			        `+sqlshared.TenantActionLabelOrEmptySQL("mv.move_type")+`, COALESCE(mv.player,0), mv.position_id,
			        p.state, p.decision_type, p.player_on_roll, p.dice_1, p.dice_2,
			        p.cube_value, p.cube_owner, p.score_1, p.score_2,
			        p.has_jacoby, p.has_beaver, p.max_cube,
			        COALESCE(mv.checker_move,''), `+sqlshared.TenantActionLabelOrEmptySQL("mv.cube_action")+`,
			        mv.decision_ms, mv.cube_decision_ms, mv.roll_tick_ms, mv.tick_ms
			 FROM move mv
			 INNER JOIN game g ON mv.game_id = g.id
			 INNER JOIN position p ON mv.position_id = p.id
			 WHERE g.match_id = $1 AND mv.tenant_id = $2
			 ORDER BY g.game_number, mv.move_number, mv.id`,
			matchID, tenant)
		if err != nil {
			yield(nil, fmt.Errorf("postgres: move positions for match %d: %w", matchID, err))
			return
		}
		defer rows.Close()
		for rows.Next() {
			var moveID, gameID, positionID int64
			var gameNumber, moveNumber, player int32
			var moveType, checkerMove, cubeAction string
			var state []byte
			var dt, por, d1, d2, cv, co, s1, s2 *int64
			var hj, hb *bool
			var mc, decisionMS, cubeDecisionMS, rollTick, tick *int64
			if err := rows.Scan(&moveID, &gameID, &gameNumber, &moveNumber,
				&moveType, &player, &positionID,
				&state, &dt, &por, &d1, &d2, &cv, &co, &s1, &s2, &hj, &hb, &mc,
				&checkerMove, &cubeAction, &decisionMS, &cubeDecisionMS, &rollTick, &tick); err != nil {
				yield(nil, fmt.Errorf("postgres: move positions for match %d: %w", matchID, err))
				return
			}
			position := engine.ReconstructPosition(positionID, string(state),
				derefInt(dt), derefInt(por), derefInt(d1), derefInt(d2),
				derefInt(cv), derefInt(co), derefInt(s1), derefInt(s2),
				boolToIntPtr(hj), boolToIntPtr(hb))
			position.MaxCube = derefInt(mc)
			mp := domain.MatchMovePosition{
				Position:     position,
				MoveID:       moveID,
				GameID:       gameID,
				GameNumber:   gameNumber,
				MoveNumber:   moveNumber,
				MoveType:     moveType,
				PlayerOnRoll: xgPlayerToBlunderDB(player),
				Player1Name:  player1Name,
				Player2Name:  player2Name,
				CheckerMove:  checkerMove,
				CubeAction:   cubeAction,

				DecisionMS:     decisionMS,
				CubeDecisionMS: cubeDecisionMS,
				RollTickMS:     rollTick,
				TickMS:         tick,
			}
			if !yield(&mp, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(nil, fmt.Errorf("postgres: move positions for match %d: %w", matchID, err))
		}
	}
}

// ListByDiceHash returns the tenant's matches sharing dice_hash — see
// storage.MatchStore.
func (s *matchStore) ListByDiceHash(ctx context.Context, scope string, hash string) ([]domain.Match, error) {
	if hash == "" {
		return nil, nil
	}
	rows, err := s.db.Query(ctx, `SELECT `+matchSelectCols+` FROM match m
		 LEFT JOIN tournament t ON m.tournament_id = t.id
		 WHERE m.tenant_id = $1 AND m.dice_hash = $2 ORDER BY m.id`, tenantID(scope), hash)
	if err != nil {
		return nil, fmt.Errorf("postgres: list matches by dice hash: %w", err)
	}
	defer rows.Close()
	var out []domain.Match
	for rows.Next() {
		m, err := scanMatch(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: list matches by dice hash: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MatchesByPosition lists the matches with a move on the position — see
// storage.MatchStore.
func (s *matchStore) MatchesByPosition(ctx context.Context, scope string, positionID int64) ([]int64, error) {
	rows, err := s.db.Query(ctx, `SELECT DISTINCT g.match_id FROM move mv JOIN game g ON g.id = mv.game_id AND g.tenant_id = mv.tenant_id
		 WHERE mv.position_id = $1 AND mv.tenant_id = $2 ORDER BY g.match_id`, positionID, tenantID(scope))
	if err != nil {
		return nil, fmt.Errorf("postgres: matches by position %d: %w", positionID, err)
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("postgres: matches by position %d: %w", positionID, err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// MovesByPosition lists the moves played on the position — see
// storage.MatchStore.
func (s *matchStore) MovesByPosition(ctx context.Context, scope string, positionID int64) ([]domain.PositionMove, error) {
	rows, err := s.db.Query(ctx, `SELECT g.match_id, mv.game_id, COALESCE(g.game_number,0), COALESCE(mv.move_number,0), mv.id
		 FROM move mv JOIN game g ON g.id = mv.game_id AND g.tenant_id = mv.tenant_id
		 WHERE mv.position_id = $1 AND mv.tenant_id = $2 ORDER BY g.match_id, COALESCE(g.game_number,0), COALESCE(mv.move_number,0), mv.id`, positionID, tenantID(scope))
	if err != nil {
		return nil, fmt.Errorf("postgres: moves by position %d: %w", positionID, err)
	}
	defer rows.Close()
	out := []domain.PositionMove{}
	for rows.Next() {
		var m domain.PositionMove
		if err := rows.Scan(&m.MatchID, &m.GameID, &m.GameNumber, &m.MoveNumber, &m.MoveID); err != nil {
			return nil, fmt.Errorf("postgres: moves by position %d: %w", positionID, err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetDiceHash stores a match's dice_hash — see storage.MatchStore.
func (s *matchStore) SetDiceHash(ctx context.Context, scope string, id int64, hash string) error {
	if _, err := s.db.Exec(ctx, `UPDATE match SET dice_hash = $1 WHERE id = $2 AND tenant_id = $3`,
		nullableString(hash), id, tenantID(scope)); err != nil {
		return fmt.Errorf("postgres: set match %d dice hash: %w", id, err)
	}
	return nil
}

// DiceSequences streams the tenant's matches with their dice — see
// storage.MatchStore.
func (s *matchStore) DiceSequences(ctx context.Context, scope string) iter.Seq2[storage.MatchDice, error] {
	return func(yield func(storage.MatchDice, error) bool) {
		rows, err := s.db.Query(ctx, fmt.Sprintf(sqlshared.DiceSequencesSQL, "m.tenant_id = $1"), tenantID(scope))
		if err != nil {
			yield(storage.MatchDice{}, fmt.Errorf("postgres: match dice: %w", err))
			return
		}
		defer rows.Close()
		var f storage.DiceFolder
		for rows.Next() {
			var r storage.DiceRow
			if err := rows.Scan(&r.MatchID, &r.Player1, &r.Player2, &r.Length, &r.Hash,
				&r.GameID, &r.Score1, &r.Score2, &r.D1, &r.D2); err != nil {
				yield(storage.MatchDice{}, fmt.Errorf("postgres: match dice: %w", err))
				return
			}
			if m, ok := f.Add(r); ok && !yield(m, nil) {
				return
			}
		}
		if err := rows.Err(); err != nil {
			yield(storage.MatchDice{}, fmt.Errorf("postgres: match dice: %w", err))
			return
		}
		if m, ok := f.Flush(); ok {
			yield(m, nil)
		}
	}
}

// RescorePositionMoves — see storage.MatchStore.
func (s *matchStore) RescorePositionMoves(ctx context.Context, scope string, positionID int64) error {
	return sqlshared.RescorePositionMoves(ctx, binder{s.db}.shared(), scope, positionID)
}

// withPinnedPlan runs fn under the settings of PinJoinOrder, a generic plan
// among them: planned for the values of a tenant it has no statistics for, a
// read by key may start from the tenant and read all of it per key.
func withPinnedPlan(ctx context.Context, db execer, fn func() error) error {
	unpin, err := shared{db}.PinJoinOrder(ctx)
	if err != nil {
		return err
	}
	if err := fn(); err != nil {
		return err
	}
	return unpin()
}
