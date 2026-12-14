package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"

	"github.com/kevung/blunderdb/pkg/blunderdb/capture"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/parser"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

type positionReq struct {
	Position *domain.Position `json:"position"`
}

type existsReq struct {
	Zobrist uint64 `json:"zobrist"`
}

type xgidReq struct {
	XGID string `json:"xgid"`
}

// arkIDReq carries an ArkID to read.
type arkIDReq struct {
	ArkID string `json:"arkid"`
}

// arkIDWriteReq carries a position to write as an ArkID; Expanded asks for the
// developed form instead of the canonical compact one.
type arkIDWriteReq struct {
	Position *domain.Position `json:"position"`
	Expanded bool             `json:"expanded"`
}

// arkIDResp is the ArkID of a position.
type arkIDResp struct {
	ArkID string `json:"arkid"`
}

// ogidReq carries an OpenGammon Position ID.
type ogidReq struct {
	OGID string `json:"ogid"`
}

// similarReq asks for the neighbours of a stored position.
type similarReq struct {
	PositionID int64 `json:"positionId"`
	Limit      int   `json:"limit"`
	// MaxDistance is the most plays a neighbour may stand from the position
	// (0 = reach.DefaultOrder; beyond reach.MaxOrder, refused). A ranking
	// nothing stands within comes back empty (ADR-0112).
	MaxDistance int `json:"maxDistance,omitempty"`
}

// parseTextReq carries pasted clipboard / file text to parse into a position.
type parseTextReq struct {
	Text string `json:"text"`
}

// xgpReq carries a base64-encoded .xgp single-position file.
type xgpReq struct {
	Data string `json:"data"`
}

// imageReq carries a screen capture (PNG, JPEG or GIF), base64-encoded.
type imageReq struct {
	Data string `json:"data"`
}

// legalMovesReq carries a position (board + dice + player on roll) to enumerate; gnubgId reads the same request.
type legalMovesReq struct {
	Position *domain.Position `json:"position"`
}

// gnubgIDResp is the identifiers GNU Backgammon gives a position: its Position
// ID, its Match ID and the two joined as it copies them.
type gnubgIDResp struct {
	PositionID string `json:"position_id"`
	MatchID    string `json:"match_id"`
	ID         string `json:"id"`
}

// xgpResp is the parsed position plus its analysis (if the file carried one).
type xgpResp struct {
	Position *domain.Position         `json:"position"`
	Analysis *domain.PositionAnalysis `json:"analysis,omitempty"`
}

type existsResp struct {
	ID    int64 `json:"id"`
	Found bool  `json:"found"`
}

type listReq struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// pageLimit implements pagedReq (handlers_rpc.go): rpc/rpcStream enforce
// maxPageSize on it before positions.list/listIds ever run.
func (r listReq) pageLimit() int { return r.Limit }

// positionSaveResp says, besides the id, whether this call inserted the row:
// a client that must undo a half-done copy removes the position only when it
// created it, without an exists-then-save race against another writer.
type positionSaveResp struct {
	ID      int64 `json:"id"`
	Created bool  `json:"created"`
}

// idsReq carries the ids of the positions to load, in the order wanted back.
type idsReq struct {
	IDs []int64 `json:"ids"`
}

func (s *Server) positionRoutes() []route {
	ps := func() storage.PositionStore { return s.opts.Storage.Positions() }
	ss := func() storage.SearchStore { return s.opts.Storage.Search() }
	return []route{
		{http.MethodPost, "/v1/positions.save", s.withIdempotency(rpc(func(ctx context.Context, scope string, req positionReq) (positionSaveResp, error) {
			if req.Position == nil {
				return positionSaveResp{}, errMissing("position")
			}
			id, created, err := ps().SaveCreated(ctx, scope, req.Position)
			return positionSaveResp{ID: id, Created: created}, err
		}))},
		{http.MethodPost, "/v1/positions.update", rpcVoid(func(ctx context.Context, scope string, req positionReq) error {
			if req.Position == nil {
				return errMissing("position")
			}
			return ps().Update(ctx, scope, req.Position)
		})},
		// Lifts or sets the "brought in by hand" mark and nothing else: unlike
		// update, no match_stats row and no analysis is touched.
		{http.MethodPost, "/v1/positions.setIndividuallyImported", rpcVoid(func(ctx context.Context, scope string, req individuallyImportedReq) error {
			return ps().SetIndividuallyImported(ctx, scope, req.ID, req.Value)
		})},
		// Reclassifies the derived phase (ADR-0035). Explicit, never
		// automatic, like /v1/analyses.repair: the phase recomputes when the
		// rule changes, not on every open. The report counts rows that
		// ACTUALLY changed, not merely visited.
		{http.MethodPost, "/v1/positions.reclassifyPhases", rpc(func(ctx context.Context, scope string, _ struct{}) (reclassifyResp, error) {
			n, err := ps().ReclassifyDerived(ctx, scope)
			return reclassifyResp{Reclassified: n}, err
		})},
		// Repairs the Crawford sentinel (ADR-0045 §7). Twin of the route
		// above, and for the same reason: the value is derived from the
		// match, and fixing it after the fact REHASHES the position — the
		// away score is part of the Zobrist identity. So explicit, never
		// automatic.
		{http.MethodPost, "/v1/positions.repairCrawford", rpc(func(ctx context.Context, scope string, _ struct{}) (repairCrawfordResp, error) {
			rep, err := storage.RepairCrawfordSentinel(ctx, s.opts.Storage, scope)
			return repairCrawfordResp{Repaired: rep.Rehashed, SignaturesUnverified: rep.SignaturesUnverified}, err
		})},
		{http.MethodPost, "/v1/positions.load", rpc(func(ctx context.Context, scope string, req idReq) (*domain.Position, error) {
			return ps().Load(ctx, scope, req.ID)
		})},
		// The opaque label a caller attaches to a position: kept as given, never
		// read by the engine.
		{http.MethodPost, "/v1/positions.publicId", rpc(func(ctx context.Context, scope string, req idReq) (publicIDResp, error) {
			ids, err := s.publicIDs()
			if err != nil {
				return publicIDResp{}, err
			}
			v, err := ids.PublicID(ctx, scope, req.ID)
			return publicIDResp{PublicID: v}, err
		})},
		{http.MethodPost, "/v1/positions.setPublicId", rpcVoid(func(ctx context.Context, scope string, req setPublicIDReq) error {
			ids, err := s.publicIDs()
			if err != nil {
				return err
			}
			return ids.SetPublicID(ctx, scope, req.ID, req.PublicID)
		})},
		// The arrows and squares a player laid over a position, in the order
		// drawn; set whole, an empty list clears it.
		{http.MethodPost, "/v1/positions.drawing", rpc(func(ctx context.Context, scope string, req idReq) (drawingResp, error) {
			d, err := s.drawings()
			if err != nil {
				return drawingResp{}, err
			}
			marks, err := d.Drawing(ctx, scope, req.ID)
			if marks == nil {
				marks = []domain.DrawingMark{}
			}
			return drawingResp{Marks: marks}, err
		})},
		{http.MethodPost, "/v1/positions.setDrawing", rpcVoid(func(ctx context.Context, scope string, req setDrawingReq) error {
			d, err := s.drawings()
			if err != nil {
				return err
			}
			return d.SetDrawing(ctx, scope, req.ID, req.Marks)
		})},
		// Where the software a position was pasted from drew its player on
		// roll ("bottom" or "top", "" none): a display property, the last paste wins.
		{http.MethodPost, "/v1/positions.sourceMoverSide", rpc(func(ctx context.Context, scope string, req idReq) (sourceMoverSideResp, error) {
			v, err := s.sourceViews()
			if err != nil {
				return sourceMoverSideResp{}, err
			}
			side, err := v.SourceMoverSide(ctx, scope, req.ID)
			return sourceMoverSideResp{Side: side}, err
		})},
		{http.MethodPost, "/v1/positions.setSourceMoverSide", rpcVoid(func(ctx context.Context, scope string, req setSourceMoverSideReq) error {
			v, err := s.sourceViews()
			if err != nil {
				return err
			}
			return v.SetSourceMoverSide(ctx, scope, req.ID, req.Side)
		})},
		// The position a position derives from and the move that led to it (a
		// variant's link to its origin); null when it derives from nothing.
		// Set whole: derivedFrom null clears it, and an absent derivedFrom is refused (a misspelt field must not erase a link).
		{http.MethodPost, "/v1/positions.derivedFrom", rpc(func(ctx context.Context, scope string, req idReq) (derivedFromResp, error) {
			d, err := s.derivations()
			if err != nil {
				return derivedFromResp{}, err
			}
			dv, err := d.DerivedFrom(ctx, scope, req.ID)
			return derivedFromResp{DerivedFrom: dv}, err
		})},
		{http.MethodPost, "/v1/positions.setDerivedFrom", rpcVoid(func(ctx context.Context, scope string, req setDerivedFromReq) error {
			d, err := s.derivations()
			if err != nil {
				return err
			}
			if !req.present {
				return fmt.Errorf("%w: derivedFrom is required, null to clear the link", storage.ErrInvalid)
			}
			return d.SetDerivedFrom(ctx, scope, req.ID, req.DerivedFrom)
		})},
		// The positions deriving directly from the position.
		{http.MethodPost, "/v1/positions.variants", rpc(func(ctx context.Context, scope string, req idReq) (variantsResp, error) {
			d, err := s.derivations()
			if err != nil {
				return variantsResp{}, err
			}
			ids, err := d.Variants(ctx, scope, req.ID)
			if ids == nil {
				ids = []int64{}
			}
			return variantsResp{IDs: ids}, err
		})},
		{http.MethodPost, "/v1/positions.exists", rpc(func(ctx context.Context, scope string, req existsReq) (existsResp, error) {
			id, found, err := ps().Exists(ctx, scope, req.Zobrist)
			return existsResp{ID: id, Found: found}, err
		})},
		// Decode an XGID string into a Position (pure; no storage). Generic and
		// useful to the Desktop too (paste an XGID). Invalid input → 4xx.
		{http.MethodPost, "/v1/positions.fromXGID", rpc(func(ctx context.Context, scope string, req xgidReq) (*domain.Position, error) {
			pos, err := domain.DecodeXGID(req.XGID)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", storage.ErrInvalid, err)
			}
			return &pos, nil
		})},
		// Decode an OGID string into a Position. Same shape and same
		// reasons as fromXGID above: pure, no storage, and useful to any
		// client that has an identifier rather than a file.
		{http.MethodPost, "/v1/positions.fromOGID", rpc(func(ctx context.Context, scope string, req ogidReq) (*domain.Position, error) {
			pos, err := domain.DecodeOGID(req.OGID)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", storage.ErrInvalid, err)
			}
			return &pos, nil
		})},
		// Decode an ArkID string into a Position (pure; no storage), like fromOGID.
		{http.MethodPost, "/v1/positions.fromArkID", rpc(func(ctx context.Context, scope string, req arkIDReq) (*domain.Position, error) {
			pos, err := domain.DecodeArkID(req.ArkID)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", storage.ErrInvalid, err)
			}
			return &pos, nil
		})},
		// The ArkID of a position (pure; no storage). A board no ArkID can spell → 4xx.
		{http.MethodPost, "/v1/positions.arkId", rpc(func(ctx context.Context, scope string, req arkIDWriteReq) (arkIDResp, error) {
			if req.Position == nil {
				return arkIDResp{}, errMissing("position")
			}
			encode := domain.EncodeArkID
			if req.Expanded {
				encode = domain.EncodeArkIDExpanded
			}
			id, err := encode(req.Position)
			if err != nil {
				return arkIDResp{}, fmt.Errorf("%w: %w", storage.ErrInvalid, err)
			}
			return arkIDResp{ArkID: id}, nil
		})},
		// Parse a single-position XG file (.xgp) into a Position + optional analysis
		// (pure; no storage). The file bytes arrive base64-encoded. Whole matches
		// (.xg) are a separate import, not this single-position path.
		{http.MethodPost, "/v1/positions.fromXGP", rpc(func(ctx context.Context, scope string, req xgpReq) (xgpResp, error) {
			raw, err := base64.StdEncoding.DecodeString(req.Data)
			if err != nil {
				return xgpResp{}, fmt.Errorf("%w: bad base64 data", storage.ErrInvalid)
			}
			f, err := os.CreateTemp("", "blunderdb-*.xgp")
			if err != nil {
				return xgpResp{}, err
			}
			defer os.Remove(f.Name())
			if _, err := f.Write(raw); err != nil {
				f.Close()
				return xgpResp{}, err
			}
			f.Close()

			graphs, err := ingest.MapXGPPosition(f.Name())
			if err != nil {
				return xgpResp{}, fmt.Errorf("%w: %w", storage.ErrInvalid, err)
			}
			if len(graphs) == 0 || graphs[0].Position == nil {
				return xgpResp{}, fmt.Errorf("%w: no position in file", storage.ErrInvalid)
			}
			resp := xgpResp{Position: graphs[0].Position}
			if len(graphs[0].Analyses) > 0 {
				resp.Analysis = graphs[0].Analyses[0]
			}
			return resp, nil
		})},
		// Read the position a screen capture of another program's board shows
		// (pure; no storage). The image arrives base64-encoded; the reading
		// carries its doubts, for a correction step before the position is
		// saved like any other. Same package as the GUI and the CLI.
		{http.MethodPost, "/v1/positions.fromImage", s.handleFromImage},
		// Parse pasted clipboard / file text (bare XGID, XG human-readable export,
		// or blunderDB internal export) into a Position + optional analysis +
		// comment (pure; no storage). Same backend parser the Desktop GUI calls,
		// so the two share one implementation. Invalid input → 4xx.
		{http.MethodPost, "/v1/positions.parseText", rpc(func(ctx context.Context, scope string, req parseTextReq) (parser.Result, error) {
			res, err := parser.ParsePosition(req.Text)
			if err != nil {
				return parser.Result{}, fmt.Errorf("%w: %w", storage.ErrInvalid, err)
			}
			return res, nil
		})},
		// Enumerate every legal complete play for a position's dice (pure; no
		// storage). Powers interactive "play your move" UIs (énigme answer mode,
		// and the Desktop board). Empty slice = no legal move (a dance).
		{http.MethodPost, "/v1/positions.legalMoves", rpc(func(ctx context.Context, scope string, req legalMovesReq) ([]domain.LegalPlay, error) {
			if req.Position == nil {
				return nil, errMissing("position")
			}
			plays := domain.LegalMoves(req.Position)
			if plays == nil {
				plays = []domain.LegalPlay{}
			}
			return plays, nil
		})},
		// The GNUbg Position ID and Match ID of a position (pure; no storage).
		// An invalid board (more than 15 checkers for a player) → 4xx.
		{http.MethodPost, "/v1/positions.gnubgId", rpc(func(ctx context.Context, scope string, req legalMovesReq) (gnubgIDResp, error) {
			if req.Position == nil {
				return gnubgIDResp{}, errMissing("position")
			}
			posID, err := domain.EncodeGNUbgPositionID(req.Position)
			if err != nil {
				return gnubgIDResp{}, fmt.Errorf("%w: %w", storage.ErrInvalid, err)
			}
			matchID := domain.EncodeGNUbgMatchID(req.Position)
			return gnubgIDResp{PositionID: posID, MatchID: matchID, ID: posID + ":" + matchID}, nil
		})},
		// EPC + race zone (pure; no storage). Single implementation shared
		// with the GUI and the CLI (engine/race). Response { bottom, top,
		// race? }: race carries the on-roll win probability (exact, or
		// estimated with its error bounds) and — exact regime only — the
		// money cube verdict; verdicts are never estimated (ADR-0009).
		// Sources: embedded TS-06-06 plus whatever .bd path the operator
		// configures; the daemon never downloads.
		{http.MethodPost, "/v1/positions.epc", rpc(func(ctx context.Context, scope string, req positionReq) (race.Result, error) {
			if req.Position == nil {
				return race.Result{}, errMissing("position")
			}
			return race.Evaluate(req.Position), nil
		})},
		// "Positions like this one" (ADR-0112): every position within a few
		// legal plays of the target, across the whole library, nearest
		// first. An exhaustive scan, so the relation is exact.
		{http.MethodPost, "/v1/positions.similar", rpc(func(ctx context.Context, scope string, req similarReq) ([]storage.SimilarPosition, error) {
			if req.PositionID <= 0 {
				return nil, errMissing("positionId")
			}
			limit := req.Limit
			if limit <= 0 {
				limit = 10
			}
			return ss().Rank(ctx, scope, domain.SearchFilters{
				LikeFilter:      true,
				LikeTargetID:    req.PositionID,
				LikeMaxDistance: req.MaxDistance,
			}, storage.ListOpts{Limit: limit})
		})},
		{http.MethodPost, "/v1/positions.delete", rpcVoid(func(ctx context.Context, scope string, req idReq) error {
			return ps().Delete(ctx, scope, req.ID)
		})},
		{http.MethodPost, "/v1/positions.list", rpcStream(func(ctx context.Context, scope string, req listReq) iterPositions {
			return ps().List(ctx, scope, storage.ListOpts{Limit: req.Limit, Offset: req.Offset})
		})},
		// The id list of positions.list, without the positions: a client that
		// browses a library keeps it and fetches windows with positions.loadByIds.
		{http.MethodPost, "/v1/positions.listIds", rpc(func(ctx context.Context, scope string, req listReq) ([]int64, error) {
			return ps().ListIDs(ctx, scope, storage.ListOpts{Limit: req.Limit, Offset: req.Offset})
		})},
		// The length of positions.listIds, and the rank of one id in it: with
		// listIds windows, a client browses a library of any size without
		// holding its id list.
		{http.MethodPost, "/v1/positions.count", rpc(func(ctx context.Context, scope string, _ struct{}) (int, error) {
			return ps().Count(ctx, scope)
		})},
		{http.MethodPost, "/v1/positions.indexOf", rpc(func(ctx context.Context, scope string, req idReq) (int, error) {
			if req.ID <= 0 {
				return 0, errMissing("id")
			}
			index, found, err := ps().IndexOf(ctx, scope, req.ID)
			if err != nil || !found {
				return -1, err
			}
			return index, nil
		})},
		// What a table of positions shows beside the board, for a page of
		// ids: played error or no analysis, date, collections. Caller's order,
		// unknown ids skipped; the page costs a fixed number of queries.
		{http.MethodPost, "/v1/positions.listFields", rpc(func(ctx context.Context, scope string, req idsReq) ([]storage.PositionListFields, error) {
			return s.listFields(ctx, scope, req.IDs)
		})},
		// Positions in the order the ids were given; unknown ids are skipped.
		{http.MethodPost, "/v1/positions.loadByIds", rpc(func(ctx context.Context, scope string, req idsReq) ([]domain.Position, error) {
			return ps().LoadByIDs(ctx, scope, req.IDs)
		})},
	}
}

// reclassifyResp reports how many positions had their derived phase rewritten.
type reclassifyResp struct {
	Reclassified int `json:"reclassified"`
}

// repairCrawfordResp reports how many positions were rehashed out of the
// Crawford sentinel they had been imported with.
type repairCrawfordResp struct {
	Repaired int `json:"repaired"`
	// SignaturesUnverified counts the signed comments a rehash left
	// unverified: a signature covers the position's hash (ADR-0099).
	SignaturesUnverified int `json:"signaturesUnverified"`
}

// handleFromImage reads the position a screen capture shows. A reading
// peaks near 35 bytes per pixel, so the image is refused beyond
// capture.MaxPixels rather than shrunk, and the readings run at most
// captureSlots at a time: the daemon's memory stays bounded whatever the load.
func (s *Server) handleFromImage(w http.ResponseWriter, r *http.Request) {
	var req imageReq
	if err := decodeJSON(r, &req); err != nil {
		writeDecodeError(w, "invalid JSON body", err)
		return
	}
	raw, err := base64.StdEncoding.DecodeString(req.Data)
	if err != nil {
		writeStorageError(w, fmt.Errorf("%w: bad base64 data", storage.ErrInvalid))
		return
	}
	select {
	case s.captureSlots <- struct{}{}:
		defer func() { <-s.captureSlots }()
	case <-r.Context().Done():
		if errors.Is(r.Context().Err(), context.DeadlineExceeded) {
			writeErrorCode(w, CodeUnavailable, "no capture reading slot freed up within the request deadline")
		}
		return // cancelled: nobody is listening
	}
	rd, err := capture.DecodeBounded(raw)
	if err != nil {
		writeStorageError(w, fmt.Errorf("%w: %w", storage.ErrInvalid, err))
		return
	}
	writeJSONResp(w, rd)
}

type publicIDResp struct {
	PublicID string `json:"publicId"`
}

// setPublicIDReq sets the label of position ID; an empty PublicID clears it.
type setPublicIDReq struct {
	ID       int64  `json:"id"`
	PublicID string `json:"publicId"`
}

func (s *Server) publicIDs() (storage.PublicIDStore, error) {
	p, ok := s.opts.Storage.(storage.PublicIDProvider)
	if !ok {
		return nil, fmt.Errorf("this backend keeps no public_id: %w", storage.ErrUnsupported)
	}
	return p.PublicIDs(), nil
}

type drawingResp struct {
	Marks []domain.DrawingMark `json:"marks"`
}

// setDrawingReq replaces the drawing of position ID by Marks.
type setDrawingReq struct {
	ID    int64                `json:"id"`
	Marks []domain.DrawingMark `json:"marks"`
}

func (s *Server) listFields(ctx context.Context, scope string, ids []int64) ([]storage.PositionListFields, error) {
	p, ok := s.opts.Storage.(storage.ListFieldsProvider)
	if !ok {
		return nil, fmt.Errorf("this backend answers no list fields: %w", storage.ErrUnsupported)
	}
	if len(ids) > maxPageSize {
		return nil, fmt.Errorf("%w: at most %d ids", storage.ErrInvalid, maxPageSize)
	}
	fields, err := p.PositionListFields().ListFields(ctx, scope, ids)
	if fields == nil {
		fields = []storage.PositionListFields{}
	}
	return fields, err
}

func (s *Server) drawings() (storage.DrawingStore, error) {
	p, ok := s.opts.Storage.(storage.DrawingProvider)
	if !ok {
		return nil, fmt.Errorf("this backend keeps no drawings: %w", storage.ErrUnsupported)
	}
	return p.PositionDrawings(), nil
}

type sourceMoverSideResp struct {
	Side string `json:"side"`
}

// setSourceMoverSideReq records Side for position ID; "" clears it.
type setSourceMoverSideReq struct {
	ID   int64  `json:"id"`
	Side string `json:"side"`
}

func (s *Server) sourceViews() (storage.SourceViewStore, error) {
	p, ok := s.opts.Storage.(storage.SourceViewProvider)
	if !ok {
		return nil, fmt.Errorf("this backend keeps no source orientation: %w", storage.ErrUnsupported)
	}
	return p.PositionSourceViews(), nil
}

type derivedFromResp struct {
	DerivedFrom *domain.Derivation `json:"derivedFrom"`
}

// setDerivedFromReq makes position ID derive from DerivedFrom; null clears it.
// The field must be present: the decoder ignores fields it does not know, so
// an absent one is a misspelling, not a request to erase.
type setDerivedFromReq struct {
	ID          int64              `json:"id"`
	DerivedFrom *domain.Derivation `json:"derivedFrom"`
	present     bool
}

func (r *setDerivedFromReq) UnmarshalJSON(b []byte) error {
	type plain setDerivedFromReq
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(b, &keys); err != nil {
		return err
	}
	_, p.present = keys["derivedFrom"]
	*r = setDerivedFromReq(p)
	return nil
}

type variantsResp struct {
	IDs []int64 `json:"ids"`
}

func (s *Server) derivations() (storage.DerivationStore, error) {
	p, ok := s.opts.Storage.(storage.DerivationProvider)
	if !ok {
		return nil, fmt.Errorf("this backend keeps no derivations: %w", storage.ErrUnsupported)
	}
	return p.PositionDerivations(), nil
}
