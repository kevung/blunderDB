package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage/sqlshared"
)

// execer is the query surface shared by *pgxpool.Pool (autocommit) and pgx.Tx
// (transactional), so every store method is written once and works in either
// mode.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// binder provides the per-family accessors over an execer. Storage embeds
// it bound to a *pgxpool.Pool; txImpl embeds it bound to a pgx.Tx.
type binder struct {
	db execer
}

func (b binder) Positions() storage.PositionStore     { return &positionStore{b.db, b.shared()} }
func (b binder) Analyses() storage.AnalysisStore      { return &analysisStore{b.db} }
func (b binder) Matches() storage.MatchStore          { return &matchStore{b.db} }
func (b binder) Comments() storage.CommentStore       { return &sqlshared.CommentStore{DB: b.shared()} }
func (b binder) Collections() storage.CollectionStore { return &collectionStore{b.db} }
func (b binder) Tournaments() storage.TournamentStore { return &tournamentStore{b.db} }
func (b binder) Anki() storage.AnkiStore {
	return &ankiStore{&sqlshared.AnkiStore{DB: b.shared(), Positions: b.Positions()}}
}
func (b binder) Filters() storage.FilterStore  { return &sqlshared.FilterStore{DB: b.shared()} }
func (b binder) Session() storage.SessionStore { return &sqlshared.SessionStore{DB: b.shared()} }
func (b binder) Search() storage.SearchStore   { return &sqlshared.SearchStore{DB: searchDB{b.shared()}} }
func (b binder) SearchHistory() storage.SearchHistoryStore {
	return &sqlshared.SearchHistoryStore{DB: b.shared()}
}
func (b binder) Stats() storage.StatsStore { return &statsStore{&sqlshared.StatsStore{DB: b.shared()}} }
func (b binder) History() storage.CommandHistoryStore {
	return &sqlshared.CommandHistoryStore{DB: b.shared()}
}
func (b binder) Metadata() storage.MetadataStore { return &sqlshared.MetadataStore{DB: b.shared()} }
func (b binder) ImportBatches() storage.ImportBatchStore {
	return &sqlshared.ImportBatchStore{DB: b.shared()}
}
func (b binder) Trash() storage.TrashStore { return &sqlshared.TrashStore{DB: b.shared()} }
func (b binder) LibrarySettings() storage.LibrarySettingsStore {
	return &sqlshared.LibrarySettingsStore{DB: b.shared()}
}
func (b binder) Lessons() storage.LessonStore { return &sqlshared.LessonStore{DB: b.shared()} }
func (b binder) MatchEquityTables() storage.MatchEquityTableStore {
	return &sqlshared.MatchEquityTableStore{DB: b.shared()}
}
func (b binder) Rencontres() storage.RencontreStore {
	return &sqlshared.RencontreStore{DB: b.shared()}
}
func (b binder) Directions() storage.DirectionStore {
	return &sqlshared.DirectionStore{DB: b.shared()}
}
func (b binder) Transcriptions() storage.TranscriptionStore {
	return &sqlshared.TranscriptionStore{DB: b.shared()}
}
func (b binder) Duels() storage.DuelStore {
	return &sqlshared.DuelStore{DB: b.shared()}
}
func (b binder) Aliases() storage.AliasStore { return &sqlshared.AliasStore{DB: b.shared()} }
func (b binder) ChangeJournal() storage.ChangeJournalStore {
	return &sqlshared.ChangeJournalStore{DB: b.shared()}
}
func (b binder) PositionDerivations() storage.DerivationStore {
	return &sqlshared.DerivationStore{DB: b.shared()}
}
func (b binder) PositionDrawings() storage.DrawingStore {
	return &sqlshared.DrawingStore{DB: b.shared()}
}
func (b binder) PositionSourceViews() storage.SourceViewStore {
	return &sqlshared.SourceViewStore{DB: b.shared()}
}
func (b binder) MoveVerifications() storage.MoveVerificationStore {
	return &sqlshared.MoveVerificationStore{DB: b.shared()}
}
func (b binder) PositionListFields() storage.ListFieldsStore {
	return &sqlshared.ListFieldsStore{DB: b.shared()}
}
func (b binder) PublicIDs() storage.PublicIDStore {
	return &sqlshared.PublicIDStore{DB: b.shared()}
}
func (b binder) AnkiStates() storage.AnkiStateStore {
	return &sqlshared.AnkiStateStore{DB: b.shared()}
}
func (b binder) ObjectUUIDs() storage.ObjectUUIDStore {
	return &sqlshared.ObjectUUIDStore{DB: b.shared()}
}
func (b binder) Training() storage.TrainingStore {
	return &sqlshared.TrainingStore{DB: b.shared()}
}

// withTx runs fn inside a transaction started from db. The pgx.Tx is passed to
// fn as an execer; when db is already a transaction the pgx.Tx is a
// savepoint-backed nested transaction, so fn is atomic in either binding.
func withTx(ctx context.Context, db execer, fn func(execer) error) error {
	return runTx(ctx, db, "postgres: ", fn)
}

// runTx is withTx with the prefix of its own begin and commit errors left to
// the caller: a caller that already names the backend in its own wrapper
// passes "" rather than have the name twice.
func runTx(ctx context.Context, db execer, prefix string, fn func(execer) error) error {
	b, ok := db.(txBeginner)
	if !ok {
		return fmt.Errorf("%sexecer cannot begin a transaction: %w", prefix, storage.ErrInternal)
	}
	tx, err := b.Begin(ctx)
	if err != nil {
		return fmt.Errorf("%sbegin tx: %w", prefix, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%scommit: %w", prefix, err)
	}
	return nil
}
