package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/ingest"
)

// TestSheetRoutesPDF: with format "pdf" the daemon returns the PDF the
// desktop app prints — for a match sheet, a position list and the paper
// archive — each carrying its reimport codes; an unknown format is refused.
func TestSheetRoutesPDF(t *testing.T) {
	ts := newTestServer(t)
	fixture, err := os.ReadFile("../../testdata/test.mat")
	if err != nil {
		t.Fatal(err)
	}
	events := uploadImportNamed(t, ts, "/v1/imports.gnubg", "test.mat", fixture)
	id := int64(events[len(events)-1]["match_id"].(float64))

	sheetPDF := func(route string, body map[string]any) []byte {
		t.Helper()
		resp := post(t, ts, route, body)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200", route, resp.StatusCode)
		}
		var out matchSheetResp
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatal(err)
		}
		if out.HTML != "" || !bytes.HasPrefix(out.PDF, []byte("%PDF-")) {
			t.Fatalf("%s: not a PDF alone (html %d bytes, pdf %d bytes)", route, len(out.HTML), len(out.PDF))
		}
		return out.PDF
	}
	if frames, err := ingest.ReadArchive(sheetPDF("/v1/matches.sheet", map[string]any{"matchIds": []int64{id}, "format": "pdf"})); err != nil || len(frames) == 0 {
		t.Errorf("match sheet PDF: %d frames (%v)", len(frames), err)
	}
	if frames, err := ingest.ReadArchive(sheetPDF("/v1/positions.sheet", map[string]any{"query": "s", "format": "pdf",
		"options": map[string]any{"reimportCode": true, "verso": true}})); err != nil || len(frames) == 0 {
		t.Errorf("position list PDF: %d frames (%v)", len(frames), err)
	}

	resp := post(t, ts, "/v1/exports.archive", map[string]any{"format": "pdf"})
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/pdf" {
		t.Fatalf("archive: status %d, type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if frames, err := ingest.ReadArchive(body); err != nil || len(frames) == 0 {
		t.Errorf("archive PDF: %d frames (%v)", len(frames), err)
	}

	bad := post(t, ts, "/v1/matches.sheet", map[string]any{"matchIds": []int64{id}, "format": "png"})
	defer bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Errorf("format png: status = %d, want 400", bad.StatusCode)
	}
}
