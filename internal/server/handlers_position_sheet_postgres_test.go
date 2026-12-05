//go:build postgres

package server

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

// TestPositionSheetRouteTenantIsolationPostgres: a tenant prints its own
// positions and none of another tenant's.
func TestPositionSheetRouteTenantIsolationPostgres(t *testing.T) {
	ts := newPostgresTestServer(t)
	fixture, err := os.ReadFile("../../testdata/test.mat")
	if err != nil {
		t.Fatal(err)
	}
	uploadImportNamed(t, ts, "/v1/imports.gnubg", "test.mat", fixture)
	sheet := func(tenant string) (int, string) {
		resp := postAs(t, ts, tenant, "/v1/positions.sheet", map[string]any{"query": "s"})
		defer resp.Body.Close()
		var out matchSheetResp
		if resp.StatusCode == http.StatusOK {
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				t.Fatal(err)
			}
		}
		return resp.StatusCode, out.HTML
	}
	if code, page := sheet(testTenant); code != http.StatusOK || !strings.Contains(page, `class="dl two"`) {
		t.Fatalf("owner: status %d, analysis on the line %v", code, strings.Contains(page, `class="dl two"`))
	}
	if code, page := sheet("2"); code == http.StatusOK && strings.Contains(page, `class="dl two"`) {
		t.Errorf("tenant 2 printed tenant 1's positions (status %d)", code)
	}
}
