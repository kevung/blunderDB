package server

import (
	"net/http"
	"testing"
)

// An unreadable Markdown file is a 400 that writes nothing; the round trip
// itself is the storage contract's (storagetest CheckLessonMarkdown).
func TestLessonsMarkdown_Refusal(t *testing.T) {
	srv, _ := newRecordingServer(t, false)
	if rec := serveAcross(t, srv, "1", "", "/v1/lessons.importMarkdown", `{"markdown":"no title"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("a file with no title: %d %s; want 400", rec.Code, rec.Body)
	}
	if rec := serveAcross(t, srv, "1", "", "/v1/lessons.list", `{}`); rec.Code != http.StatusOK || rec.Body.String() != "[]\n" {
		t.Errorf("lessons after the refusal: %d %q; want none", rec.Code, rec.Body)
	}
}
