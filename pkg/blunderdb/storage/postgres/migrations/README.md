# PostgreSQL migrations

The PostgreSQL backend tracks its **own** forward migration chain, independent
of the SQLite one.

## Why no historical port

The SQLite backend carries 15 historical migrations (`db_migration.go`) that
upgrade pre-2.x databases written by older blunderDB releases. None of those
old databases exist as PostgreSQL databases — PostgreSQL is a new backend
introduced for the `serve` mode. Porting the historical chain would be dead
code.

So PostgreSQL **starts fresh at the terminal SQLite schema, v2.7.0**:

- `001_initial_v2_7_0.sql` — the complete v2.7.0 schema, multi-tenant.

## Forward chain

New schema changes are added as `NNN_description.sql` files, applied in
numeric order by `migrateForward` (see `migrate_postgres.go`). On every `Open`
/ `Migrate`, each file beyond the `001` baseline that is not yet recorded in the
`schema_migrations` table is applied (simple-protocol batch) and recorded. Make
every migration **idempotent** (`ADD COLUMN IF NOT EXISTS`,
`CREATE INDEX IF NOT EXISTS`, set-based backfills) so that applying it to a
freshly bootstrapped database — whose `001` baseline already contains the change
— is a harmless no-op.

A large index is not built by a migration: `CREATE INDEX CONCURRENTLY` takes
minutes on a large base, longer than a host waits for the service to answer.
It is listed in `deferredIndexes` (`deferred_indexes_postgres.go`) and built by
`BackfillDeferred` once the service is open, under a non-blocking advisory lock,
reads and writes passing; an index left invalid by an interrupted build is
dropped and rebuilt on the next start, and an index it replaces is dropped only
once it is valid. Every query is right without it, only slower.

The whole sequence — `Migrate`'s freshness probe, `bootstrap` (fresh databases
only) and `migrateForward` — runs on one connection held under a session-level
`pg_advisory_lock`, so two processes calling `Migrate` at once (two daemon
replicas starting together, or the daemon racing a `blunderdb migrate`
invocation) serialize instead of racing the same DDL (#231).

A migration file must **not** write `database_version` itself. Until #231 each
one stamped its own intermediate value — `009` set `2.15.0`, then `013` set
`2.17.0` — so a process interrupted between the two left the database at its
true (newer) schema while `metadata` still named `2.15.0`; `/readyz` then
either passed on a half-migrated database or failed on a fully-migrated one,
depending on exactly where the interruption landed. `Migrate` now writes
`database_version` from `domain.DatabaseVersion` exactly once, after bootstrap
and every forward migration have both already succeeded — the version a
reader sees is either the old one (nothing ran yet) or the new one (the whole
chain committed), never a value in between.

- `002_is_cube_response.sql` — `position.is_cube_response` column + index, with a
  take/pass backfill from `move.cube_action` (mirrors
  `engine.IsResponseCubeAction`).
- `006_comment_position_index.sql` — `comment(tenant_id, position_id)` index for
  the comment-presence search filter (`co` / `xco`).
- `007_flagged.sql` — `position.flagged` column + index, the source-tool study
  mark (docs/adr/0006). No backfill is possible: the flag exists only in the
  source files, never in an already-imported database.
- `008_win_gammon_covering_index.sql` — extends the win/gammon combo search
  index with a trailing `position_id` column so the query's `p.id IN (SELECT
  position_id FROM analysis WHERE …)` subquery is answered from the index
  alone (fiche-05 T3). Index-only, like `006`.
- `009_luck_mp.sql` — `move.luck_mp` column, the luck of a roll in signed
  millipoints (docs/adr/0010). NULLable with no default: NULL means unknown,
  which is not the same as a neutral roll. No backfill is possible — luck
  exists only in the source files, never in an already-imported database.
- `010_search_range_indexes.sql` — the eight single-column search-range
  indexes SQLite gained in fiche-05 (`back_checkers_1/2`, `pip_1`,
  `no_contact`, `player1_backgammon_rate`, `player2_win/gammon/backgammon_rate`),
  tenant_id leading. Index-only, like `006` and `008`.
  `index_parity_test.go` (no Docker) keeps the two backends' `idx_*` name sets
  aligned from here on.
- `011_exclude_position.sql` — `filter_library.exclude_position` and
  `search_history.exclude_position`, the "Sauf" structure SQLite gained in
  2.8.0 and this backend never received. A catch-up, not a new schema
  version: `domain.DatabaseVersion` is left alone.
- `012_anki_session_limit.sql` — `anki_deck.session_limit` column, how many
  cards one review sitting serves per deck (ADR-0026 rule 2). Nullable with
  no default: NULL is "no limit" and is what every pre-existing deck keeps.
  Schema-visible: bumped `domain.DatabaseVersion` to 2.16.0.
- `013_session_state.sql` — `session_state(tenant_id, key, value)`, the UI
  session state that lived in `metadata` as `<scope>:session_*` rows until
  2.16.0 and was readable by every tenant through `metadata.load` (#156).
  Moves the rows of every integer-named tenant, drops the rest (named
  tenants no longer exist, ADR-0005), and installs the `tenant_isolation`
  policy on the new table when the database already enforces RLS.
  Schema-visible: bumped `domain.DatabaseVersion` to 2.17.0.
- `014_zobrist_without_rule_flags.sql` — the Jacoby and beaver flags leave the
  position identity (ADR-0028, #171). A XOR undoes the fold with the two retired
  Zobrist keys, written as literals and pinned to the engine by
  `zobrist_retired_keys_test.go`; rows the rehash brings onto one hash were
  always the same position and are merged onto the oldest of them. The **one
  migration in this chain that is not idempotent** — XOR is its own inverse, so
  replaying it would undo the conversion; `schema_migrations` is what stops
  that, and a freshly bootstrapped database carries no pre-2.18.0 hash to
  convert. Schema-visible: bumped `domain.DatabaseVersion` to 2.18.0.
- `015_one_analysis_per_position.sql` — `analysis(position_id)` becomes UNIQUE
  (#173), which is what makes `analyses_postgres.go`'s upsert legal: an
  `ON CONFLICT` target must name a unique constraint. Deduplicates first,
  keeping the highest id per position. Also adds the range CHECKs of `001`
  as `NOT VALID` so a database whose history predates the rule still opens —
  `blunderdb verify` names the offending rows. 014, 015 and 016 are one
  2.18.0 wave: `domain.DatabaseVersion` moved once, with `014`.
- `016_review_log_foreign_keys.sql` — `anki_review_log.deck_id` and
  `.position_id` become real foreign keys (#185), composite (`tenant_id`, …)
  from the start (#235; `017` promotes every other tenant-scoped foreign key
  the same way, and this table's own `card_id` follows suit there too — see
  `017`'s entry below). Added `NOT VALID`: every row written from here on is
  governed, the rows already there are not scanned, and a database carrying a
  dangling journal row keeps opening — purging a user's review history is not
  a migration's decision.
- `017_composite_tenant_fk.sql` — every foreign key between two tenant-scoped
  tables becomes composite (`tenant_id`, `parent_id`) `REFERENCES parent
  (tenant_id, id)` instead of `parent_id REFERENCES parent (id)` alone
  (#235): `id` is already globally unique (`BIGSERIAL`), so the single-column
  form was never wrong about *which* row a foreign key points to, only silent
  about whether that row belongs to the same tenant. Constraint-only, like
  `006`/`008`/`010`: `domain.DatabaseVersion` is left alone.

When you add a migration, also fold the change into `001_initial_v2_7_0.sql`
(so fresh databases get it directly), bump `domain.DatabaseVersion` if
schema-visible, and extend the migration test — but do **not** have the
migration write `database_version` itself (see above): `Migrate` is the one
place that happens, once, from the Go constant.

An **index-only** migration is the exception: it changes no column, no table and
no data, so nothing is schema-visible. It needs no `domain.DatabaseVersion`
bump — recording one with no matching schema change would desynchronise the
two — and no migration-test entry. `006` is one such migration.

## Multi-tenancy

Every domain table has `tenant_id BIGINT NOT NULL`. The application filters by
`tenant_id` on every query; this is mandatory regardless of whether the
optional Row-Level Security policies (see `../RLS.md`) are enabled.

The `metadata` table is database-level infrastructure (it holds the schema
version and the issuance document) and is **not** tenant-scoped — which is
why it must hold no per-tenant data: the daemon exposes it read-only
(`metadata.version`), and the session state that used to sit in it moved to
`session_state` in `013` (#156).
- `018_game_phase.sql` — `position.game_phase`, the derived phase label
  (issue #264, ADR-0035) and its index. No SQL backfill is possible: the
  classification reads the board out of the compact `state` encoding, so
  existing rows stay at 0 (unknown) until a repair pass rewrites them.
- `019_product_wave_2_19_0.sql` — the rest of the 2.19.0 wave: `comment.origin`
  (#263), `import_batch` + `match.import_batch_id` (#257) and `trash` (#285),
  with the `tenant_isolation` policy on the two new tenant-scoped tables.
  `origin` defaults to `'unknown'`, never `'user'` — see the file's header.
  Schema-visible: bumped `domain.DatabaseVersion` to 2.19.0.
- `021_transcription.sql` — the `transcription` table (#334, ADR-0045): the
  draft a match is typed into, one opaque JSON `document` carrying its own
  `format_version`, plus a nullable `match_id` pointing at the Match the draft
  has already produced (`ON DELETE SET NULL`, composite FK on
  `(tenant_id, id)`). Schema-visible: bumped `domain.DatabaseVersion` to
  2.21.0.
- `022_library_settings.sql` — `library_settings`, the tenant-scoped key/value
  table holding the library's error and blunder thresholds (ADR-0046). No
  `DatabaseVersion` bump: nothing changes on the SQLite side, where the same
  two rows live in the file's own `metadata` table. Creates no row — a tenant
  that set no threshold reads the defaults, which are the constants every
  consumer used before.
- `020_product_wave_2_20_0.sql` — the 2.20.0 wave: `position.max_cube` (#271),
  the session's cube ceiling as the XGID's log2 exponent, and
  `position.game_type` (#291), the derived plan of play. Neither joins the
  Zobrist hash (ADR-0028's conclusion, again) and `game_type` is 0 on every
  existing row until a repair pass reclassifies it — a derived label is
  recomputed, never backfilled by SQL. Schema-visible: bumped
  `domain.DatabaseVersion` to 2.20.0.
- `023_training_journal.sql` — `training_session` and `training_item`, the
  Training journal (#320, ADR-0040): two tables rather than a `metadata` key,
  because the per-number detail is the whole point of the journal and a blob
  that grows by one entry per revealed number is a register a table settles.
  Schema-visible: bumped `domain.DatabaseVersion` to 2.22.0.
- `024_anki_score_cards.sql` — `kind` and `key` on `anki_card` and
  `anki_review_log`, `position_id` becomes nullable on both, the
  `(deck_id, position_id)` uniqueness becomes `idx_anki_card_identity
  (deck_id, kind, key)` (#324, ADR-0042): a card asks about a position OR
  about a score, and a score card points at no position. Every existing card
  is backfilled to `position` with its id as key. Schema-visible: bumped
  `domain.DatabaseVersion` to 2.23.0.
- `025_direction.sql` — the 2.24.0 wave, the Direction of a Tournament
  (ADR-0047): `direction` and its append-only `direction_event` log, and
  `match.direction_match_id`, the Slot a Match fills in its Tournament's
  Direction (empty when none; at most one Match per Slot).
- `026_set_null_names_its_column.sql` — `match.import_batch_id` (019) and
  `transcription.match_id` (021) get the `SET NULL (column)` list that `001`
  and `017` already use. Without it a composite `ON DELETE SET NULL` nulls
  `tenant_id` too and the delete fails on its NOT NULL instead of unlinking
  the child. Constraint-only, like `006`/`008`/`010`/`017`: no
  `DatabaseVersion` bump.
- `027_rencontre.sql` — the Rencontre (ADR-0056): `rencontre`,
  `tournament.rencontre_id`, `direction_pair_member`.
- `028_game_winner_encoding.sql` — data only: every `game.winner` to the one
  encoding (1 = player 1, -1 = player 2, 0 = unfinished), by the statement
  SQLite's 2.25.0 → 2.26.0 step runs (`sqlshared.NormalizeGameWinnerSQL`,
  which documents the rule per source). Not idempotent on its own — a second
  pass would read normalized values as gnubg's — so it relies on
  `schema_migrations`, where its row is written in the same batch as the
  statement: either both land or neither does, and a replay finds the row and
  skips it. A fresh bootstrap holds no game to convert, so its run is a no-op.
  Lifts FORCEd RLS on the three tables it
  reads for the statement, since the migrating connection carries no tenant.
- `029_transcription_revision.sql` — `transcription.revision`, the version a
  transcription gesture names (ADR-0057 rule 4): incremented at every write,
  compared in the write's own statement, a column so that it is read without
  decoding the document. Existing rows start at 1. Schema-visible: bumped
  `domain.DatabaseVersion` to 2.27.0.
- `030_table_setting.sql` — the properties of a table and the rooms of an
  event (ADR-0058): `table_setting` (owned by a Rencontre or by a Tournament,
  never both; composite tenant keys, cascade with its owner) and
  `tournament.rencontre_rooms`, cleared on detachment. Schema-visible: bumped
  `domain.DatabaseVersion` to 2.28.0.
- `031_lesson.sql` — the Lesson (ADR-0066): `lesson` and `lesson_step`
  (composite tenant keys; a Step's collection and position are set to NULL
  when they are deleted, the Steps cascade with their Lesson). Schema-visible:
  bumped `domain.DatabaseVersion` to 2.29.0.
- `032_large_library_wave.sql` — the large-library wave: `analysis`
  provenance columns (`analysis_engine`, `analysis_depth`, `creation_date`),
  derived in Go after the forward chain by `backfillAnalysisProvenance`
  (`provenance_postgres.go`, the blob is compressed JSON, FORCE RLS lifted per
  batch transaction as here) and resumable on
  their NULLs; `position.match_date`, the earliest match reaching the
  position, backfilled set-based here and kept by the match store;
  `import_batch_file` (the per-file import journal), `player_alias` and
  `event_alias`; `match.dice_hash` and the source metadata of a match
  (ratings, experience, transcriber, Jacoby/Beaver, engine version); the
  `match_stats` table (per-match, per-seat tallies, empty until the stats
  store fills it); `training_item.position_id`/`answer`/`error_mp` and
  `comment.author`; and the index pruning decided on a 15.6 M-position
  library (`tasks/search-query-plans.txt`), `(game_phase, off_1)` replacing
  the phase index. Schema-visible: bumped
  `domain.DatabaseVersion` to 2.30.0.
- `033_met_progress_move_error.sql` — the 2.31.0 wave: `match_equity_table`
  (the tenant's imported match equity tables, at most one current, ADR-0068)
  and `analysis.met_digest`; `lesson_progress`, the Steps a student marked
  done (ADR-0069), with the `(tenant_id, id)` key on `lesson_step` its
  composite foreign key needs; `move.error_mp`, added NULL so the migration
  rewrites nothing, scored afterwards by the resumable
  `MatchStore.ScoreMoves`. Schema-visible: bumped `domain.DatabaseVersion`
  to 2.31.0.
- `034_weight_wave.sql` — completes the 2.31.0 wave (ADR-0071), with no
  bump of its own: `analysis.met_digest` gives way to `analysis.met_id`
  (NULL = the built-in table); `idx_analysis_engine` and `idx_analysis_depth`
  dropped for the partial `idx_analysis_provenance_pending`;
  `match.comment_author`; `position.state` becomes the BYTEA of
  `engine.EncodeBoardState`; `analysis.best_cube_action`, `move.move_type` and
  `move.cube_action` become integer codes (`domain.ActionLabels`), a label
  outside them registered per tenant in `action_label` from 1000 up. Row-level security, when FORCEd, is lifted
  for the data-moving statements and restored at the end.
- `035_study_mark.sql` — `study_mark`, one row per position the user marked
  studied; not a retention reason. Part of the 2.31.0 schema.
- `036_match_stats_cells.sql` — `match_stats_cell` and `match_stats_position`,
  the per-match breakdowns beside `match_stats` (kinds and arithmetic in
  `sqlshared/match_stats_cells.go`), cascading with their seat's
  `match_stats` row. Part of the 2.31.0 schema.
- `037_duel.sql` — the 2.32.0 wave (ADR-0072): `duel`, the draft of a match
  played here (an opaque document, and the dice seed in a column written once),
  and `match_origin`, how a Match played here came to be, cascading with its
  Match. Schema-visible: bumped `domain.DatabaseVersion` to 2.32.0.
- `038_decision_time.sql` — the 2.33.0 wave (ADR-0073): `move.decision_ms` and
  `move.cube_decision_ms`, the time a Duel measured for the decision, NULL for
  unknown; `match_origin.lost_on_time` renamed `over_time`, the player whose
  reserve ran out. Schema-visible: bumped `domain.DatabaseVersion` to 2.33.0.
- `039_bot_engine.sql` — the 2.34.0 wave (ADR-0072 rule 10):
  `match_origin.bot_engine`, the gammonNet tag whose policy a Bot played, ''
  when none did or for an origin stored before. Schema-visible: bumped
  `domain.DatabaseVersion` to 2.34.0.
- `040_duel_external_sides.sql` — the 2.35.0 wave (ADR-0072 rules 8 and 10):
  `match_origin.declared_bots`, the Bots external Sides declared, as JSON, ''
  when none did; `match_origin.contributions`, the Sides' contributions to a
  combined seed, as JSON, '' when there was none. Schema-visible: bumped `domain.DatabaseVersion` to 2.35.0.
- `041_duel_open.sql` — the 2.36.0 wave (ADR-0072 rule 10): `duel.is_open`,
  1 while the Duel is being played, so several can be open and every daemon on
  the database sees the same ones. Schema-visible: bumped
  `domain.DatabaseVersion` to 2.36.0.
- `042_pr_xg_rules.sql` — the 2.37.0 wave: `analysis.is_forced`,
  `is_close_cube` and `best_move_equity_error` take the rules XG counts a
  Performance Rating by (`engine.IsForcedChecker`, `engine.ComputeIsCloseCube`,
  NULL for a played move no candidate names). No SQL backfill is possible —
  the columns project the compressed blob and the position's legal plays — so
  the existing rows keep their old values until a repair pass
  (`RepairDenormalisedColumns`) rewrites them; `match_stats` is dropped.
  Schema-visible: bumped `domain.DatabaseVersion` to 2.37.0.
- `043_cube_response_mwc.sql` — the 2.38.0 wave: a take or a pass is
  converted to MWC at the cube before the double, the unit its equity is
  counted in. No column changes; `match_stats`, filled under the old
  conversion, is dropped. Schema-visible: bumped `domain.DatabaseVersion` to
  2.38.0.
- `044_played_decision_error.sql` — the 2.39.0 wave: a decision's error is
  the error of the move played in that match. Adds `move.decision_error_mp`
  and `move.is_close_cube`, scored by Migrate's Go-side passes
  (`runGoBackfills`, generation 2), which also recompute the 2.37.0 columns
  and drop `match_stats`. Schema-visible: bumped `domain.DatabaseVersion` to
  2.39.0.
- `045_match_video.sql` — the 2.40.0 wave (ADR-0082): `match.video_source`,
  the video a Match was transcribed from (an http(s) URL or a local path), and
  `move.roll_tick_ms` / `move.tick_ms`, the Move's Repères in it, NULL for
  unknown. Schema-visible: bumped `domain.DatabaseVersion` to 2.40.0.
- The 2.41.0 wave has no SQL file (ADR-0083). Its Go-side passes run in
  `runGoBackfills`, generation 3:
  - gammonNet's verdicts on take/pass rows are dropped for reanalysis as the
    doubler's decision. This pass comes first, and also drops the
    `match_stats` of matches holding a take on an owned cube. It is guarded,
    beyond the generation, by the metadata row
    `gammonnet_response_analyses_dropped`. That row is written in the drop's
    own transaction, and only when that transaction sees every tenant's rows.
    A later generation never drops again.
  - A take or a pass that a transcription recorded on the answerer's own
    redouble row moves to the turned cube held by no one, flagged
    `is_cube_response`.

  Schema-visible: bumped `domain.DatabaseVersion` to 2.41.0.
- `048_blunder_count_cache.sql` — the blunder count cached per tenant in the
  `library_settings` row `blunder_count`, as `<threshold>:<count>` — under RLS
  and purged with the tenant, like every other setting. Statement triggers on
  `position`, `analysis`, `move` and `action_label` delete the row of every
  tenant a write touches, under a shared advisory lock on that tenant (the
  two-key form `(1651273326, tenant)`); the reader caches only while holding
  that lock exclusively, so no write in flight escapes it. TRUNCATE is refused
  on those tables: it would empty every tenant past the triggers. A reader that
  finds the triggers missing does not trust the row.

  Schema-visible: bumped `domain.DatabaseVersion` to 2.44.0.
- `049_undated_match_null.sql` — a match without a date of play is NULL, its
  one stored form. Rows holding the year-1 day (an edit that echoed an undated
  match's zero time back) go to NULL, and the positions they reach are
  re-dated from the matches that remain dated. FORCEd RLS is lifted for the
  statements and put back, as in `028` and `032`.

  Schema-visible: bumped `domain.DatabaseVersion` to 2.45.0.
- 2.46.0 has no file here: it makes SQLite's `comment.id` AUTOINCREMENT so an
  identifier is never reused (an incremental export follows comments by
  identifier, ADR-0096). `comment.id` is a `BIGSERIAL` on this side, which
  never hands a value out twice.
- `050_comment_signature.sql` — `comment.signature`, the producer's sealed
  statement over a comment's text, author and position hash, written into an
  exported file and kept verbatim by an import; NULL when unsigned, cleared by
  an edit (ADR-0099).

  Schema-visible: bumped `domain.DatabaseVersion` to 2.47.0.
- `052_multi_played.sql` — `position.multi_played`, set when player 1
  recorded two distinct plays on the position, so the move-error search reads
  one column instead of comparing the moves of every row it scans. Statement
  triggers on `move` keep it on every write; the existing rows are filled
  with FORCE lifted, as in `049`. SQLite's side is
  `sqlite.multiPlayedTriggers`, the same definition (`sqlshared.MultiPlayedSQL`).

  Schema-visible: bumped `domain.DatabaseVersion` to 2.49.0.
- `053_rederive_columns.sql` — `move.error_mp` stays, inert: nothing writes
  or reads it any more (the player contrast reads `move.decision_error_mp`),
  but a daemon older than 2.50.0 still does, so the file only comments it.
  The analysis and per-move decision columns are derived again and
  `match_stats` emptied by `recountDecisions`, rerun by bumping
  `goBackfillsGeneration` to `5`; the SQLite side is
  `migrate_2_49_0_to_2_50_0`.

  Cost: the pass reads every analysis of every tenant again, with FORCE
  lifted, one transaction per `recountPagesPerBatch` pages holding ACCESS
  EXCLUSIVE locks on every table it reads or writes (`recountTables`:
  `analysis`, `position`, `move`, `game`, `match_stats` …); readers and
  writers of a large deployment wait batch by batch until it ends. It runs once, at the first start of a
  2.50.0 daemon, and resumes from the beginning if interrupted (an up-to-date
  row is not rewritten).

  Schema-visible: bumped `domain.DatabaseVersion` to 2.50.0.
- `055_change_log.sql` — `change_log` (one row per object, moved to the end by a
  new `seq` at each change), `blunderdb_journal()` and one row trigger per
  uuid-bearing table, with the tenant policy. Runs as the invoking role
  (no SECURITY DEFINER); no COMMIT, so it holds on `blunderdb_user` under FORCE
  RLS. The SQLite twin is `sqlite.EnsureChangeLog`.

  Cost: a trigger per write (measured in the PR). `CREATE TRIGGER` takes
  SHARE ROW EXCLUSIVE (reads pass, writes wait) on each table, and the lock is
  held on all eight tables (seven uuid-bearing ones and `analysis`) until the
  file's transaction ends. The file sets `lock_timeout = 15s`: a table kept
  busy by a long transaction fails the migration, which the next start retries.
  `analysis` has a trigger of its own that journals its position as an update.

  Schema-visible: bumped `domain.DatabaseVersion` to 2.52.0.
- `056_position_public_id.sql` — `position.public_id TEXT`, the opaque label a
  caller attaches to a position; the engine stores and returns it, never reads
  it. NULLable, no default, no backfill: no row is rewritten, so `change_log`
  keeps its entries. Schema-visible: bumped `domain.DatabaseVersion` to 2.53.0.
- `057_position_drawing.sql` — `position_drawing`, the arrows and squares a
  player lays over a position (kind, two points, one of four colours, in the
  order drawn). Composite tenant key to `position` with `ON DELETE CASCADE`,
  `FORCE RLS`, `lock_timeout = 15s`. A trigger journals the position, and
  `position_part_fact` dates the drawing or the link (an erasure included).
  Schema-visible: bumped `domain.DatabaseVersion` to 2.54.0.
- `058_position_derivation.sql` — `position_derivation`, the position a position
  derives from and the move played to reach it (one origin per position, any
  number of variants per origin). Composite tenant keys on both ends with
  `ON DELETE CASCADE` (the origin's deletion drops the link, not the variant),
  `FORCE RLS`, `lock_timeout = 15s`. A trigger journals the variant, as in 057.
  Schema-visible: bumped `domain.DatabaseVersion` to 2.55.0.
- `059_journal_stamps_advance.sql` — a local write dates the journal entry of its
  object, and the date of a part, past what they hold when `now()` has not passed
  it: two writes of an object in one millisecond, or across a clock set back,
  stay ordered for a peer. `blunderdb_stamp_after`, and the three journal
  functions replaced. No table touched. Schema-visible: bumped
  `domain.DatabaseVersion` to 2.56.0.
- `060_deck_tournament_uuid.sql` — `anki_deck.uuid` and `tournament.uuid` (unique
  per tenant, `blunderdb_uuid7()` by default, set after the bare `ADD COLUMN`),
  and a `blunderdb_journal` trigger on each, whose update side ignores the columns
  that are the library's own (`sqlshared.LocalColumns`); the match's update trigger
  also leaves out `tournament_sort_order`, as 055 did `tournament_id`, and the Slot a
  match fills (`direction_match_id`): attachments stay in each library. The rows held before are named by
  Go in a pass of their own per family (`sqlshared.MarkFor`), so a library that
  passed 054's pass still gets it. `lock_timeout = 15s`.
  Schema-visible: bumped `domain.DatabaseVersion` to 2.57.0.
- `061_search_indexes.sql` — indexes of the search (`docs/PERF-RECHERCHE.md` in gammonGo):
  the tenant's analyses by id, the order by played-move error (supersedes
  `idx_analysis_move_error`), the gammon rates, the checker masks by id. No schema
  change, no version bump.
- `062_search_occupancy.sql` — the occupancy of each side, for a board filter placing all
  its fifteen checkers; the positions of a game from the index alone (supersedes
  `idx_move_game`); the blunders of a tenant in id order. No schema change, no version bump.
- `063_search_rates.sql` — the win rates on a plain index (`idx_analysis_win1/2`), replacing the
  two covering indexes, `idx_analysis_win_gammon_covering` and `idx_analysis_win_gammon2_covering`,
  five times heavier for the same search. No schema change, no version bump.
- `064_narrow_columns.sql` — `position`, `analysis` and `move` columns as wide as their values
  (16 or 32 bits), one rewrite per table; past 512 MB of positions a start leaves them wide and
  `SELECT blunderdb_narrow_columns()` does it in a window; a stored value past its type refuses it
  by table, column, value and row. Shared statements compare Go integers as `bigint`, so a filter
  past a column finds nothing. No version bump.
- `065_journal_writes_less.sql` — functions only: a second write of an object in the transaction
  that journaled it rewrites no entry, and a library may keep no journal (`library_settings` key
  `change_journal`, `changeset.export`/`import` refused with `journal_off`). No version bump.
- `066_merged_keys.sql` — `position` and `move` keep their `(tenant_id, id)` key alone, `analysis`
  its `(tenant_id, position_id)` one; `idx_analysis_creation_date` goes (SQLite too). No version bump.
- `067_import_file_digest_index.sql` — partial index `idx_import_batch_file_sha` on the journal's `(tenant_id, sha256)` for the lines that name a match, so an import recognises a file already imported by its bytes (`ImportBatchStore.KnownFile`) before decoding it. Index only. No version bump.
- `068_timed_moves_index.sql` — partial index `idx_move_timed` on `move (tenant_id, position_id)` for the moves that carry a decision time, so the `tm` search filter reads those alone instead of probing the moves of every position of the tenant. PostgreSQL only: SQLite drives the same statement from the positions and never picks the index (74 ms on 150 000 positions without it). Index only. No version bump.
- `069_blot_indexes.sql` — four partial indexes `idx_position_blot_o1`, `_o2`, `_j1`, `_j2` on `position (tenant_id, id)` for the positions with at least 4 outfield blots or 3 jan blots of a side, counted from `occupancy_N` and `point_mask_N` as `Dialect.BitsSet` writes it; a blot filter asking for a rare count reads its index in id order. PostgreSQL only: SQLite counts the bits in the statement and walks the file (about 1 µs per position). Indexes only. No version bump.
- `070_collection_position_by_position.sql` — index `idx_collection_position_position` on `collection_position (tenant_id, position_id)`, so the list fields of a page of positions read their collections by position instead of the tenant's whole membership table; it also serves the cascade from a deleted position. SQLite declares its twin on `(position_id)`. Index only. No version bump.
- `071_pip_order_indexes.sql` — indexes `idx_position_pip_order` on `position (tenant_id, pip_1, id)` and `idx_position_pip_order_desc` on `(tenant_id, pip_1 DESC, id)`, both `INCLUDE` the four checker masks, so a search sorted by pips (with or without a structure) reads its page in order without sorting the tenant; `idx_position_pip_1`, a prefix of the first, is dropped. PostgreSQL only: SQLite keeps `idx_position_pip_1` and sorts a private file. Indexes only. No version bump.
- `072_match_result.sql` — `match.final_score_1`, `final_score_2` and `winner`: the result of a match (`domain.MatchResultOf`), written at import and backfilled from the last game of each match; local to the library in the journal trigger (derived from the games, which travel). Schema-visible: bumps `domain.DatabaseVersion` to 2.59.0.
- `075_anki_card_by_position.sql` — index `idx_anki_card_position` on `anki_card (tenant_id, position_id)`, so the list fields of a page of positions read their decks by position instead of the tenant's every card; it also serves the cascade from a deleted position. SQLite declares its twin on `(position_id)`. Index only. No version bump.
- `077_analysis_best_move.sql` — `analysis.best_move` (`engine.BestMove`, NULL until derived). The migration holds ACCESS EXCLUSIVE only for what is instant: the nullable column, the trigger, and the list of tenants holding analyses (a skip scan, FORCE lifted under the lock already held), written to `metadata.best_move_backfill_pending`; measured 0.7 s on 10.1 M analyses. `Migrate` builds neither the index nor the column: `BackfillDeferred` does, once the service is open. Index `idx_analysis_best_move` on `(tenant_id, best_move) INCLUDE (position_id)` is built first, one of `deferredIndexes` (see above) (91 s on the same table, reads and writes passing), dropped and rebuilt if a build left it invalid: a move-pattern search reads the tenant's best moves from it alone, LIKE not being leakproof under RLS; without it the search is right, only slower. The Go backfill `backfillAnalysisBestMove` then fills the column, tenant by tenant, in transactions bound to the tenant (FORCE never lifted) of `bestMoveBatch` rows each, a range of the `(tenant_id, position_id)` index; each batch moves the cursor in the same transaction, so an interrupted pass resumes where it stopped; a row rewritten meanwhile (xmin changed) is left to its writer. Until it ends, a NULL row passes the prefilter and the search is no faster. Trigger `analysis_best_move_stale` sets it NULL on an `UPDATE OF data` that keeps it, as a binary older than 2.61 does. Schema-visible: bumps `domain.DatabaseVersion` to 2.61.0.
- `079_search_covering_indexes.sql` — index `idx_move_plays` on `move (position_id) INCLUDE (tenant_id, player, checker_move, cube_action)` replaces `idx_move_position`, so the re-scoring of positions played several ways (`loadPlayer1MovesWhere`) reads the index alone; `idx_position_structure_walk` replaces `idx_position_structure`, adding `pip_diff` to its `INCLUDE`, so a structure search with a pip band walks ids on the index alone. PostgreSQL only. Indexes only. No version bump.
- `080_anki_daily_pace.sql` — `anki_deck.new_per_day` (NULL = no cap), `day_start_hour` (default 4) and `own_settings`, the comma-separated settings a deck overrides over the library defaults (`library_settings` rows `anki.*`, ADR-0123); backfilled so an existing deck keeps its pace. Mirrors SQLite 2.62.0 → 2.63.0.
- `081_checker_sources_rescore.sql` — lists the tenants holding analyses in `metadata.checker_sources_rescore_pending`, the cursor of the deferred pass (`Storage.BackfillDeferred`) that scores again, within their reference source, the checker plays of the positions keeping several sources (ADR-0124); `checker_sources_rescored` records its end. It raises the reader floor to 2.64.0 itself when the stored floor is 2.58.0 or over (per-source evaluations), so a 2.58-2.63 daemon left running stops before the pass reaches anything. Mirrors SQLite 2.63.0 → 2.64.0, without a schema change.
- No file (deferred, see above): indexes `idx_position_score_1` and `_2` on `position (tenant_id, score_N, id)`, so a rare away score sorted by id reads an index-only range instead of every row of `idx_position_score_cube` and the heap; `idx_position_score_walk` on `(tenant_id, id) INCLUDE (score_1, score_2)`, so a match filter turned into a list of ids checks their scores on the index; `idx_move_plays_game` replaces `idx_move_plays`, adding `game_id` to its `INCLUDE`, so a match walk asks each position's games of the index alone. About 8.5 s per million positions for the four (132 s on 15.6 M positions and 16.6 M moves). PostgreSQL only. No version bump.
- `084_unscored_plays_rescore.sql` — lists the tenants holding analyses in `metadata.unscored_plays_rescore_pending`, the cursor of the deferred pass (`Storage.BackfillDeferred`) that scores, from the stored analysis, the plays left without an error because their spelling was not read (a `.mat` file's "2/0", "8/off(2)"); `unscored_plays_rescored` records its end. The reader floor stays. Mirrors SQLite 2.66.0 → 2.67.0, without a schema change.
- `085_xg_levels.sql` — lists the tenants holding analyses in `metadata.xg_levels_repair_pending`, the cursor of the deferred pass (`Storage.BackfillDeferred`) that gives XG's levels the names XG gives them ("100" is a rollout, an imported "XG Roller" is XG Roller+) and stores the opening book's rank again (99); `xg_levels_repair_since` dates it, `xg_levels_import_floor` is the last import journal line before it, up to which an `.xg` file is decoded again. The pass raises the reader floor to 2.68.0 with the first "XG Roller+". Mirrors SQLite 2.67.0 → 2.68.0, without a schema change.
- `086_cubeless_equities.sql` — lists the tenants holding analyses in `metadata.cubeless_repair_pending`, the cursor of the deferred pass (`Storage.BackfillDeferred`) that writes, from the stored chances, the cubeless equities a cube analysis was given wrong (zero, on the doubler's side, the double unpriced; ADR-0130); `cubeless_repair_since` dates it, `cubeless_import_floor` is the last import journal line before it, up to which an `.xg` or `.bgf` file is decoded again. The pass raises the reader floor to 2.69.0 with the first analysis it writes. Mirrors SQLite 2.68.0 → 2.69.0, without a schema change.
