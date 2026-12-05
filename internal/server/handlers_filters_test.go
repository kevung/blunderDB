package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

// TestFilterSetPinned: an unknown id, or another tenant's, is a 404; the pin
// itself is the storage contract's (testFilterPins).
func TestFilterSetPinned(t *testing.T) {
	ts := newTestServer(t)

	save := postAs(t, ts, "1", "/v1/filters.save", map[string]string{"name": "fav", "command": "s E>100"})
	var saved struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(save.Body).Decode(&saved); err != nil {
		t.Fatal(err)
	}
	save.Body.Close()

	pin := postAs(t, ts, "1", "/v1/filters.setPinned", map[string]any{"id": saved.ID, "pinned": true})
	pin.Body.Close()
	if pin.StatusCode != http.StatusOK {
		t.Fatalf("filters.setPinned status = %d, want 200", pin.StatusCode)
	}

	unknown := postAs(t, ts, "1", "/v1/filters.setPinned", map[string]any{"id": saved.ID + 99, "pinned": true})
	unknown.Body.Close()
	if unknown.StatusCode != http.StatusNotFound {
		t.Errorf("unknown id: status = %d, want 404", unknown.StatusCode)
	}
	other := postAs(t, ts, "2", "/v1/filters.setPinned", map[string]any{"id": saved.ID, "pinned": false})
	other.Body.Close()
	if other.StatusCode != http.StatusNotFound {
		t.Errorf("another tenant's filter: status = %d, want 404", other.StatusCode)
	}
}
