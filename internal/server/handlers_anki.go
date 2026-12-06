package server

import (
	"bytes"
	"context"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/apkg"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

type deckCreateReq struct {
	Name          string `json:"name"`
	Description   string `json:"description"`
	SourceType    string `json:"sourceType"`
	SourceID      int64  `json:"sourceId"`
	SourceCommand string `json:"sourceCommand"`
}

type deckUpdateReq struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type studyDeckReq struct {
	Name        string  `json:"name"`
	PositionIDs []int64 `json:"positionIds"`
}

// deckParamsReq is a deck's settings and the names it owns (ADR-0123). An
// absent or null limit is "no limit"; 0 is a limit that serves no card. A
// plain int would collapse the two (ADR-0026 rule 3).
type deckParamsReq struct {
	ID int64 `json:"id"`
	domain.AnkiDeckSettings
}

type deckIDReq struct {
	DeckID int64 `json:"deckId"`
}

// deckPositionsPageReq names a deck and a window of its position ids; a zero
// limit means up to the end.
type deckPositionsPageReq struct {
	DeckID int64 `json:"deckId"`
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
}

type deckPositionReq struct {
	DeckID     int64 `json:"deckId"`
	PositionID int64 `json:"positionId"`
}

// deckFilterReq names a deck counter (domain.AnkiCardFilter), its window and,
// for a rank, the position; "" is every card.
type deckFilterReq struct {
	DeckID     int64  `json:"deckId"`
	Filter     string `json:"filter"`
	Limit      int    `json:"limit"`
	Offset     int    `json:"offset"`
	PositionID int64  `json:"positionId"`
}

// deckSyncResp is the report of a sync. ok stays so that a client reading
// only it keeps working.
type deckSyncResp struct {
	OK     bool                          `json:"ok"`
	DeckID int64                         `json:"deckId"`
	Source *storage.CollectionEvaluation `json:"source,omitempty"`
}

type deckSyncPositionsReq struct {
	DeckID      int64   `json:"deckId"`
	PositionIDs []int64 `json:"positionIds"`
}

type reviewCardReq struct {
	CardID int64 `json:"cardId"`
	Rating int   `json:"rating"`
}

type reviewLogReq struct {
	DeckID int64 `json:"deckId"`
	Limit  int   `json:"limit"`
}

// pageLimit implements pagedReq (handlers_rpc.go): rpc/rpcStream enforce
// maxPageSize on it before anki.reviewLog ever runs.
func (r reviewLogReq) pageLimit() int { return r.Limit }

type forecastReq struct {
	DeckID int64 `json:"deckId"`
	Days   int   `json:"days"`
}

// retentionReq carries no `apply`: the route only reads (ADR-0026 rule 5).
// The write-back verb is removed, not deprecated, so nobody rebuilds it.
type retentionReq struct {
	DeckID int64 `json:"deckId"`
}

type cardIDReq struct {
	CardID int64 `json:"cardId"`
}

type suspendCardReq struct {
	CardID    int64 `json:"cardId"`
	Suspended bool  `json:"suspended"`
}

// linkedCardReq asks for the other half of a cube decision.
type linkedCardReq struct {
	DeckID int64 `json:"deckId"`
	CardID int64 `json:"cardId"`
}

// reviewsByGameTypeReq asks how much was studied since an ISO date.
type reviewsByGameTypeReq struct {
	Since string `json:"since"`
}

func (s *Server) ankiRoutes() []route {
	as := func() storage.AnkiStore { return s.opts.Storage.Anki() }
	return []route{
		{http.MethodPost, "/v1/anki.createDeck", rpc(func(ctx context.Context, scope string, req deckCreateReq) (idResp, error) {
			id, err := as().CreateDeck(ctx, scope, req.Name, req.Description, req.SourceType, req.SourceID, req.SourceCommand)
			return idResp{ID: id}, err
		})},
		{http.MethodPost, "/v1/anki.createStudyDeck", rpc(func(ctx context.Context, scope string, req studyDeckReq) (idResp, error) {
			id, err := storage.CreateStudyDeck(ctx, s.opts.Storage, scope, req.Name, req.PositionIDs)
			return idResp{ID: id}, err
		})},
		{http.MethodPost, "/v1/anki.listDecks", rpcStream(func(ctx context.Context, scope string, _ struct{}) iterDecks {
			return as().ListDecks(ctx, scope)
		})},
		{http.MethodPost, "/v1/anki.updateDeck", rpcVoid(func(ctx context.Context, scope string, req deckUpdateReq) error {
			return as().UpdateDeck(ctx, scope, req.ID, req.Name, req.Description)
		})},
		{http.MethodPost, "/v1/anki.updateDeckParams", rpcVoid(func(ctx context.Context, scope string, req deckParamsReq) error {
			return as().UpdateDeckParams(ctx, scope, req.ID, req.AnkiDeckSettings)
		})},
		{http.MethodPost, "/v1/anki.defaults", rpc(func(ctx context.Context, scope string, _ struct{}) (domain.AnkiSettings, error) {
			return as().AnkiDefaults(ctx, scope)
		})},
		{http.MethodPost, "/v1/anki.saveDefaults", rpcVoid(func(ctx context.Context, scope string, req domain.AnkiSettings) error {
			return as().SaveAnkiDefaults(ctx, scope, req)
		})},
		{http.MethodPost, "/v1/anki.deleteDeck", rpcVoid(func(ctx context.Context, scope string, req idReq) error {
			return as().DeleteDeck(ctx, scope, req.ID)
		})},
		{http.MethodPost, "/v1/anki.resetDeck", rpcVoid(func(ctx context.Context, scope string, req deckIDReq) error {
			return as().ResetDeck(ctx, scope, req.DeckID)
		})},
		// Un paquet adossé à une collection vivante réévalue sa requête ici ;
		// ok reste pour qu'un client qui ne lit que lui fonctionne.
		{http.MethodPost, "/v1/anki.sync", rpc(func(ctx context.Context, scope string, req deckIDReq) (deckSyncResp, error) {
			report, err := storage.SyncDeck(ctx, s.opts.Storage, scope, req.DeckID)
			if err != nil {
				return deckSyncResp{}, err
			}
			return deckSyncResp{OK: true, DeckID: report.DeckID, Source: report.Source}, nil
		})},
		{http.MethodPost, "/v1/anki.syncWithPositions", rpcVoid(func(ctx context.Context, scope string, req deckSyncPositionsReq) error {
			return as().SyncWithPositions(ctx, scope, req.DeckID, req.PositionIDs)
		})},
		{http.MethodPost, "/v1/anki.deckPositions", rpcStream(func(ctx context.Context, scope string, req deckIDReq) iterPositions {
			return as().DeckPositions(ctx, scope, req.DeckID)
		})},
		{http.MethodPost, "/v1/anki.deckPositionIds", rpc(func(ctx context.Context, scope string, req deckPositionsPageReq) ([]int64, error) {
			return as().DeckPositionIDs(ctx, scope, req.DeckID, storage.ListOpts{Limit: req.Limit, Offset: req.Offset})
		})},
		{http.MethodPost, "/v1/anki.deckPositionCount", rpc(func(ctx context.Context, scope string, req deckIDReq) (int, error) {
			return as().DeckPositionCount(ctx, scope, req.DeckID)
		})},
		{http.MethodPost, "/v1/anki.indexOfDeckPosition", rpc(func(ctx context.Context, scope string, req deckPositionReq) (int, error) {
			index, found, err := as().IndexOfDeckPosition(ctx, scope, req.DeckID, req.PositionID)
			if err != nil || !found {
				return -1, err
			}
			return index, nil
		})},
		{http.MethodPost, "/v1/anki.filteredPositionIds", rpc(func(ctx context.Context, scope string, req deckFilterReq) ([]int64, error) {
			return as().FilteredDeckPositionIDs(ctx, scope, req.DeckID, domain.AnkiCardFilter(req.Filter), storage.ListOpts{Limit: req.Limit, Offset: req.Offset})
		})},
		{http.MethodPost, "/v1/anki.filteredPositionCount", rpc(func(ctx context.Context, scope string, req deckFilterReq) (int, error) {
			return as().FilteredDeckPositionCount(ctx, scope, req.DeckID, domain.AnkiCardFilter(req.Filter))
		})},
		{http.MethodPost, "/v1/anki.indexOfFilteredPosition", rpc(func(ctx context.Context, scope string, req deckFilterReq) (int, error) {
			index, found, err := as().IndexOfFilteredDeckPosition(ctx, scope, req.DeckID, domain.AnkiCardFilter(req.Filter), req.PositionID)
			if err != nil || !found {
				return -1, err
			}
			return index, nil
		})},
		{http.MethodPost, "/v1/anki.deckStats", rpc(func(ctx context.Context, scope string, req deckIDReq) (*domain.AnkiDeckStats, error) {
			return as().DeckStats(ctx, scope, req.DeckID)
		})},
		{http.MethodPost, "/v1/anki.nextCard", rpc(func(ctx context.Context, scope string, req deckIDReq) (*domain.AnkiReviewCard, error) {
			return as().NextCard(ctx, scope, req.DeckID)
		})},
		// Idempotent: a replayed review would grade the same card twice.
		{http.MethodPost, "/v1/anki.reviewCard", s.withIdempotency(rpc(func(ctx context.Context, scope string, req reviewCardReq) (*domain.AnkiReviewCard, error) {
			return as().ReviewCard(ctx, scope, req.CardID, req.Rating)
		}))},
		// Idempotent: a replayed undo would walk back one review too many.
		{http.MethodPost, "/v1/anki.undoReview", s.withIdempotency(rpc(func(ctx context.Context, scope string, req cardIDReq) (*domain.AnkiReviewCard, error) {
			return as().UndoReview(ctx, scope, req.CardID)
		}))},
		{http.MethodPost, "/v1/anki.reviewLog", rpcStream(func(ctx context.Context, scope string, req reviewLogReq) iterReviewLog {
			return as().ReviewLog(ctx, scope, req.DeckID, req.Limit)
		})},
		// L'autre moitié d'une décision de videau, quand elle est dans le même
		// paquet et due. Lien dérivé des données de match, pas stocké : une
		// colonne serait une copie qu'un réimport peut démentir.
		{http.MethodPost, "/v1/anki.linkedCard", rpc(func(ctx context.Context, scope string, req linkedCardReq) (*domain.AnkiReviewCard, error) {
			return as().LinkedCard(ctx, scope, req.DeckID, req.CardID)
		})},
		// Compte des POSITIONS révisées depuis une date, par plan de jeu, pas
		// des révisions : le bachotage d'une carte n'est pas de la couverture.
		{http.MethodPost, "/v1/anki.reviewsByGameType", rpc(func(ctx context.Context, scope string, req reviewsByGameTypeReq) (map[string]int, error) {
			return as().ReviewsByGameType(ctx, scope, req.Since)
		})},
		{http.MethodPost, "/v1/anki.forecast", rpc(func(ctx context.Context, scope string, req forecastReq) ([]domain.AnkiForecastDay, error) {
			return as().Forecast(ctx, scope, req.DeckID, req.Days)
		})},
		{http.MethodPost, "/v1/anki.suspendCard", rpcVoid(func(ctx context.Context, scope string, req suspendCardReq) error {
			return as().SetCardSuspended(ctx, scope, req.CardID, req.Suspended)
		})},
		{http.MethodPost, "/v1/anki.buryCard", rpcVoid(func(ctx context.Context, scope string, req cardIDReq) error {
			return as().BuryCard(ctx, scope, req.CardID)
		})},
		{http.MethodPost, "/v1/anki.removeCard", rpcVoid(func(ctx context.Context, scope string, req cardIDReq) error {
			return as().RemoveCard(ctx, scope, req.CardID)
		})},
		{http.MethodPost, "/v1/anki.retention", rpc(func(ctx context.Context, scope string, req retentionReq) (*domain.AnkiRetention, error) {
			return as().Retention(ctx, scope, req.DeckID)
		})},
		{http.MethodPost, "/v1/anki.exportApkg", s.exportApkgHandler},
	}
}

// exportApkgReq names the deck or the collection to export, and the language
// of the cards.
type exportApkgReq struct {
	apkg.Source
	Language string `json:"language"`
}

// exportApkgHandler serves POST /v1/anki.exportApkg {deckId | collectionId,
// language}: the Anki package itself, as an attachment. The package is built
// whole first, so a failure is still a JSON error and never half a zip.
func (s *Server) exportApkgHandler(w http.ResponseWriter, r *http.Request) {
	var req exportApkgReq
	if err := decodeJSON(r, &req); err != nil {
		writeErrorCode(w, CodeInvalid, "invalid request body")
		return
	}
	var buf bytes.Buffer
	res, err := apkg.Export(r.Context(), s.opts.Storage, scopeOf(r), req.Source, req.Language, time.Now(), &buf)
	if err != nil {
		writeStorageError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": res.Name + ".apkg"}))
	w.Header().Set("X-Anki-Notes", strconv.Itoa(res.Notes))
	w.Header().Set("X-Anki-Total", strconv.Itoa(res.Total))
	_, _ = w.Write(buf.Bytes())
}
