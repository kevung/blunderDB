package ingest

import (
	"errors"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/arkqr"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// A code whose video has a negative bound refuses its match by name, rather
// than failing the whole import on the store's constraint.
func TestArchiveGraph_RefusesAVideoTheStoreRefuses(t *testing.T) {
	var am arkqr.Match
	neg := int64(-5)
	am.Doc.Header.VideoSource, am.Doc.Header.VideoStartMS = "a.mp4", &neg
	_, err := ArchiveGraph(am)
	if !errors.Is(err, storage.ErrInvalid) || !strings.Contains(err.Error(), "video") {
		t.Fatalf("ArchiveGraph = %v, want the video refused", err)
	}
}
