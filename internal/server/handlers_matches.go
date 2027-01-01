package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
	"github.com/kevung/blunderdb/pkg/blunderdb/printsheet"
	"github.com/kevung/blunderdb/pkg/blunderdb/printsheet/pdfgo"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

type matchSaveReq struct {
	Match *domain.Match `json:"match"`
}

type matchUpdateReq struct {
	ID          int64  `json:"id"`
	Player1Name string `json:"player1Name"`
	Player2Name string `json:"player2Name"`
	MatchDate   string `json:"matchDate"`
}

// matchSheetReq is the body of matches.sheet: the matches, one sheet each,
// and the choices of the print dialog.
type matchSheetReq struct {
	MatchIDs []int64 `json:"matchIds"`
	// Options absent is DefaultMatchOptions, as in the other two modes.
	Options *printsheet.MatchOptions `json:"options,omitempty"`
	// Format "pdf" asks for the PDF the desktop app prints instead of the
	// HTML page.
	Format string `json:"format,omitempty"`
}

// matchSheetResp carries the HTML page, or with format "pdf" the PDF
// (base64 in JSON), its reimport codes attached.
type matchSheetResp struct {
	HTML string `json:"html,omitempty"`
	PDF  []byte `json:"pdf,omitempty"`
}

// sheetFormat reads the format of a printed sheet: "" or "html" the page,
// "pdf" the PDF.
func sheetFormat(f string) (pdf bool, err error) {
	switch f {
	case "", "html":
		return false, nil
	case "pdf":
		return true, nil
	}
	return false, fmt.Errorf("format %q: want html or pdf: %w", f, storage.ErrInvalid)
}

// positionSheetReq is the body of positions.sheet: the list (ids, a query or
// a collection, exactly one) and the choices of the print dialog.
type positionSheetReq struct {
	printsheet.PositionSource
	// Options absent is DefaultPositionsOptions, as in the other two modes.
	Options *printsheet.PositionsOptions `json:"options,omitempty"`
	// Format as in matches.sheet.
	Format string `json:"format,omitempty"`
}

type matchCommentReq struct {
	ID      int64  `json:"id"`
	Comment string `json:"comment"`
}

type matchVideoSourceReq struct {
	ID     int64  `json:"id"`
	Source string `json:"source"`
}

type matchVideoReq struct {
	ID int64 `json:"id"`
	domain.MatchVideo
}

type mergePlayersReq struct {
	Names     []string `json:"names"`
	Canonical string   `json:"canonical"`
}

type lastVisitedReq struct {
	ID            int64 `json:"id"`
	PositionIndex int   `json:"positionIndex"`
}

type gameReq struct {
	Game *domain.Game `json:"game"`
}

type moveReq struct {
	Move *domain.Move `json:"move"`
}

type matchIDReq struct {
	MatchID int64 `json:"matchId"`
}

// findByHashReq carries the two duplicate-detection hashes MatchStore.Save
// writes when non-empty (see domain.Match.MatchHash/CanonicalHash).
type findByHashReq struct {
	Hash          string `json:"hash"`
	CanonicalHash string `json:"canonicalHash"`
}

// findByHashResp mirrors MatchStore.FindByHash's (id, found) result.
type findByHashResp struct {
	ID    int64 `json:"id"`
	Found bool  `json:"found"`
}

// matchListReq mirrors storage.MatchListOpts over the wire. An all-zero body
// streams every match, most recent first.
type matchListReq struct {
	PlayerName         string  `json:"playerName"`
	PlayerNameContains string  `json:"playerNameContains"`
	Text               string  `json:"text"`
	Unassigned         bool    `json:"unassigned"`
	TournamentIDs      []int64 `json:"tournamentIds"`
	IDs                []int64 `json:"ids"`
	DateFrom           string  `json:"dateFrom"`
	DateTo             string  `json:"dateTo"`
	MatchLength        []int   `json:"matchLength"`
	Sort               string  `json:"sort"`
	Limit              int     `json:"limit"`
	Offset             int     `json:"offset"`
}

// pageLimit implements pagedReq (handlers_rpc.go): rpc/rpcStream enforce
// maxPageSize on it before matches.list ever runs.
func (r matchListReq) pageLimit() int { return r.Limit }

// movesByPositionResp lists the moves played on the position, by match, game
// and move number; never null.
type movesByPositionResp struct {
	Moves []domain.PositionMove `json:"moves"`
}

// matchesByPositionResp lists, ascending, the matches having a move on the
// position; never null.
type matchesByPositionResp struct {
	MatchIDs []int64 `json:"matchIds"`
}

type gameIDReq struct {
	GameID int64 `json:"gameId"`
}

func (r matchListReq) opts() storage.MatchListOpts {
	return storage.MatchListOpts{
		PlayerName:         r.PlayerName,
		PlayerNameContains: r.PlayerNameContains,
		Text:               r.Text,
		Unassigned:         r.Unassigned,
		TournamentIDs:      r.TournamentIDs,
		IDs:                r.IDs,
		DateFrom:           r.DateFrom,
		DateTo:             r.DateTo,
		MatchLength:        r.MatchLength,
		Sort:               r.Sort,
		Limit:              r.Limit,
		Offset:             r.Offset,
	}
}

func (s *Server) matchRoutes() []route {
	ms := func() storage.MatchStore { return s.opts.Storage.Matches() }
	return []route{
		{http.MethodPost, "/v1/matches.save", rpc(func(ctx context.Context, scope string, req matchSaveReq) (idResp, error) {
			if req.Match == nil {
				return idResp{}, errMissing("match")
			}
			id, err := ms().Save(ctx, scope, req.Match)
			return idResp{ID: id}, err
		})},
		// The printable match sheet, from the generator the desktop app and
		// `match sheet` use; it writes nothing.
		{http.MethodPost, "/v1/matches.sheet", rpc(func(ctx context.Context, scope string, req matchSheetReq) (matchSheetResp, error) {
			o := printsheet.DefaultMatchOptions()
			if req.Options != nil {
				o = *req.Options
			}
			pdf, err := sheetFormat(req.Format)
			if err != nil {
				return matchSheetResp{}, err
			}
			if pdf {
				doc, _, err := pdfgo.Matches(ctx, s.opts.Storage, scope, req.MatchIDs, o)
				return matchSheetResp{PDF: doc}, err
			}
			page, err := printsheet.BuildMatches(ctx, s.opts.Storage, scope, req.MatchIDs, o)
			return matchSheetResp{HTML: string(page)}, err
		})},
		// The printable position list, from the generator the desktop app and
		// `sheet` use: the whole list the source names; it writes nothing.
		{http.MethodPost, "/v1/positions.sheet", rpc(func(ctx context.Context, scope string, req positionSheetReq) (matchSheetResp, error) {
			o := printsheet.DefaultPositionsOptions()
			if req.Options != nil {
				o = *req.Options
			}
			pdf, err := sheetFormat(req.Format)
			if err != nil {
				return matchSheetResp{}, err
			}
			if pdf {
				doc, _, err := pdfgo.Positions(ctx, s.opts.Storage, scope, req.PositionSource, o)
				return matchSheetResp{PDF: doc}, err
			}
			page, err := printsheet.BuildPositions(ctx, s.opts.Storage, scope, req.PositionSource, o)
			return matchSheetResp{HTML: string(page)}, err
		})},
		{http.MethodPost, "/v1/matches.get", rpc(func(ctx context.Context, scope string, req idReq) (*domain.Match, error) {
			return ms().Get(ctx, scope, req.ID)
		})},
		{http.MethodPost, "/v1/matches.findByHash", rpc(func(ctx context.Context, scope string, req findByHashReq) (findByHashResp, error) {
			id, found, err := ms().FindByHash(ctx, scope, req.Hash, req.CanonicalHash)
			return findByHashResp{ID: id, Found: found}, err
		})},
		// Paires de matchs que les dés disent identiques (autres noms, ou
		// version tronquée puis complétée) : un signal, jamais une fusion.
		{http.MethodPost, "/v1/matches.duplicates", rpc(func(ctx context.Context, scope string, _ struct{}) (duplicatesResp, error) {
			out, _, err := ingest.FindDuplicateSuspects(ctx, ms(), scope)
			if out == nil {
				out = []domain.DuplicateSuspect{}
			}
			return duplicatesResp{Suspects: out}, err
		})},
		{http.MethodPost, "/v1/matches.byPosition", rpc(func(ctx context.Context, scope string, req positionIDReq) (matchesByPositionResp, error) {
			if req.PositionID <= 0 {
				return matchesByPositionResp{}, errMissing("positionId")
			}
			ids, err := ms().MatchesByPosition(ctx, scope, req.PositionID)
			return matchesByPositionResp{MatchIDs: ids}, err
		})},
		{http.MethodPost, "/v1/matches.movesByPosition", rpc(func(ctx context.Context, scope string, req positionIDReq) (movesByPositionResp, error) {
			if req.PositionID <= 0 {
				return movesByPositionResp{}, errMissing("positionId")
			}
			moves, err := ms().MovesByPosition(ctx, scope, req.PositionID)
			return movesByPositionResp{Moves: moves}, err
		})},
		{http.MethodPost, "/v1/matches.list", rpcStream(func(ctx context.Context, scope string, req matchListReq) iterMatches {
			return ms().List(ctx, scope, req.opts())
		})},
		{http.MethodPost, "/v1/matches.count", rpc(func(ctx context.Context, scope string, req matchListReq) (countResp, error) {
			n, err := ms().Count(ctx, scope, req.opts())
			return countResp{Count: n}, err
		})},
		{http.MethodPost, "/v1/matches.update", rpcVoid(func(ctx context.Context, scope string, req matchUpdateReq) error {
			return ms().Update(ctx, scope, req.ID, req.Player1Name, req.Player2Name, req.MatchDate)
		})},
		{http.MethodPost, "/v1/matches.updateComment", rpcVoid(func(ctx context.Context, scope string, req matchCommentReq) error {
			return ms().UpdateComment(ctx, scope, req.ID, req.Comment)
		})},
		{http.MethodPost, "/v1/matches.setVideoSource", rpcVoid(func(ctx context.Context, scope string, req matchVideoSourceReq) error {
			return ms().SetVideoSource(ctx, scope, req.ID, strings.TrimSpace(req.Source))
		})},
		{http.MethodPost, "/v1/matches.setVideo", rpcVoid(func(ctx context.Context, scope string, req matchVideoReq) error {
			return ms().SetVideo(ctx, scope, req.ID, req.MatchVideo.Trimmed())
		})},
		{http.MethodPost, "/v1/matches.delete", rpcVoid(func(ctx context.Context, scope string, req idReq) error {
			return ms().DeleteCascade(ctx, scope, req.ID)
		})},
		{http.MethodPost, "/v1/matches.repair", s.handleMatchRepair},
		{http.MethodPost, "/v1/matches.swapPlayers", rpcVoid(func(ctx context.Context, scope string, req idReq) error {
			return ms().SwapPlayers(ctx, scope, req.ID)
		})},
		{http.MethodPost, "/v1/matches.mergePlayers", rpcVoid(func(ctx context.Context, scope string, req mergePlayersReq) error {
			return ms().MergePlayers(ctx, scope, req.Names, req.Canonical)
		})},
		{http.MethodPost, "/v1/matches.setLastVisitedPosition", rpcVoid(func(ctx context.Context, scope string, req lastVisitedReq) error {
			return ms().SetLastVisitedPosition(ctx, scope, req.ID, req.PositionIndex)
		})},
		{http.MethodPost, "/v1/matches.lastVisited", rpc(func(ctx context.Context, scope string, _ struct{}) (*domain.Match, error) {
			return ms().LastVisited(ctx, scope)
		})},
		{http.MethodPost, "/v1/matches.createGame", rpc(func(ctx context.Context, scope string, req gameReq) (idResp, error) {
			if req.Game == nil {
				return idResp{}, errMissing("game")
			}
			id, err := ms().CreateGame(ctx, scope, req.Game)
			return idResp{ID: id}, err
		})},
		{http.MethodPost, "/v1/matches.games", rpcStream(func(ctx context.Context, scope string, req matchIDReq) iterGames {
			return ms().Games(ctx, scope, req.MatchID)
		})},
		{http.MethodPost, "/v1/matches.createMove", rpc(func(ctx context.Context, scope string, req moveReq) (idResp, error) {
			if req.Move == nil {
				return idResp{}, errMissing("move")
			}
			id, err := ms().CreateMove(ctx, scope, req.Move)
			return idResp{ID: id}, err
		})},
		{http.MethodPost, "/v1/matches.moves", rpcStream(func(ctx context.Context, scope string, req gameIDReq) iterMoves {
			return ms().Moves(ctx, scope, req.GameID)
		})},
		{http.MethodPost, "/v1/matches.movesByMatch", rpcStream(func(ctx context.Context, scope string, req matchIDReq) iterMoves {
			return ms().MovesByMatch(ctx, scope, req.MatchID)
		})},
		{http.MethodPost, "/v1/matches.movePositions", rpcStream(func(ctx context.Context, scope string, req matchIDReq) iterMovePos {
			return ms().MovePositions(ctx, scope, req.MatchID)
		})},
		{http.MethodPost, "/v1/matches.exportMat", s.exportMatchMATHandler},
	}
}

// exportMatchMATHandler serves POST /v1/matches.exportMat {matchId}. It streams
// the match as a Jellyfish/gnubg .mat transcript (text/plain), the format XG
// re-imports. Not JSON/NDJSON: the body is the raw .mat text.
func (s *Server) exportMatchMATHandler(w http.ResponseWriter, r *http.Request) {
	var req matchIDReq
	if err := decodeJSON(r, &req); err != nil {
		writeErrorCode(w, CodeInvalid, "invalid request body")
		return
	}
	m, games, moves, err := ingest.ReadMatchForMAT(r.Context(), s.opts.Storage, scopeOf(r), req.MatchID)
	if err != nil {
		writeStorageError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="match.mat"`)
	_, _ = io.WriteString(w, ingest.RenderMAT(m, games, moves)) // served as an attachment in text/plain, never rendered as HTML
}

// duplicatesResp lists the suspected duplicate pairs of /v1/matches.duplicates.
type duplicatesResp struct {
	Suspects []domain.DuplicateSuspect `json:"suspects"`
}
