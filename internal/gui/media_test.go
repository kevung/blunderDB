package gui

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func newMediaFile(t *testing.T, name string, n int) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i)
	}
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// reply keeps what the tests read of a response once its body is closed.
type reply struct {
	StatusCode int
	Header     http.Header
}

func get(t *testing.T, url, rng string) (reply, []byte) {
	t.Helper()
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rng != "" {
		req.Header.Set("Range", rng)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return reply{resp.StatusCode, resp.Header}, b
}

func TestMediaRangeAndHeaders(t *testing.T) {
	var h mediaHost
	t.Cleanup(h.stop)
	u, err := h.register(newMediaFile(t, "a.MOV", 1000))
	if err != nil {
		t.Fatal(err)
	}
	resp, b := get(t, u, "bytes=0-99")
	if resp.StatusCode != 206 || len(b) != 100 {
		t.Fatalf("status %d len %d", resp.StatusCode, len(b))
	}
	if ct := resp.Header.Get("Content-Type"); ct != "video/mp4" {
		t.Fatalf("content-type %q", ct)
	}
	if c := resp.Header.Get("X-Media-Container"); c != "mov" {
		t.Fatalf("container %q", c)
	}
	if u2, _ := h.register(newMediaFile(t, "a.MOV", 10)); u2 == u {
		t.Fatal("distinct files share a token")
	}
}

// A reader that seeks gets the same bytes, slowed down past the burst.
func TestMediaPacedForSeeks(t *testing.T) {
	var h mediaHost
	t.Cleanup(h.stop)
	path := newMediaFile(t, "a.mp4", pacedBurst+(2<<20))
	u, err := h.register(path)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	resp, got := get(t, u+"?seeks", "bytes=1000-")
	took := time.Since(start)
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 206 || !bytes.Equal(got, want[1000:]) {
		t.Fatalf("status %d, %d bytes", resp.StatusCode, len(got))
	}
	if floor := 100 * time.Millisecond; took < floor {
		t.Fatalf("2 MiB past the burst in %v, want at least %v", took, floor)
	}
}

func TestMediaUnknownTokenAndUnregisteredFile(t *testing.T) {
	var h mediaHost
	t.Cleanup(h.stop)
	secret := newMediaFile(t, "secret.mp4", 10)
	u, err := h.register(newMediaFile(t, "ok.mp4", 10))
	if err != nil {
		t.Fatal(err)
	}
	base := u[:strings.Index(u, "/media/")]
	// A Windows path (C:\...) is no URL path: probe it as /C:/... like the others.
	secret = "/" + strings.TrimPrefix(filepath.ToSlash(secret), "/")
	for _, p := range []string{"/media/deadbeef", "/media/", "/media/.." + secret, secret, "/media" + secret, "/yt/abcdefghijk"} {
		if resp, _ := get(t, base+p, ""); resp.StatusCode != 404 {
			t.Errorf("%s: status %d", p, resp.StatusCode)
		}
	}
	if _, err := h.register(filepath.Join(t.TempDir(), "missing.mp4")); err == nil {
		t.Fatal("missing file registered")
	}
}

func TestYouTube(t *testing.T) {
	cases := map[string]string{
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=3": "dQw4w9WgXcQ",
		"https://youtu.be/dQw4w9WgXcQ?t=9":                "dQw4w9WgXcQ",
		"https://youtube.com/live/dQw4w9WgXcQ":            "dQw4w9WgXcQ",
		"https://www.youtube.com/shorts/dQw4w9WgXcQ":      "dQw4w9WgXcQ",
		"https://example.com/watch?v=dQw4w9WgXcQ":         "",
		"youtu.be/dQw4w9WgXcQ":                            "dQw4w9WgXcQ",
		"www.youtube.com/watch?v=dQw4w9WgXcQ":             "dQw4w9WgXcQ",
		"m.youtube.com/watch?v=dQw4w9WgXcQ":               "dQw4w9WgXcQ",
		"youtube.com/shorts/dQw4w9WgXcQ":                  "dQw4w9WgXcQ",
		"/home/x/a.mp4":                                   "",
	}
	for in, want := range cases {
		if got := youTubeID(in); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
	a := &App{}
	t.Cleanup(a.stopMedia)
	if a.VideoSourceKind("https://youtu.be/dQw4w9WgXcQ") != "youtube" || a.VideoSourceKind("https://x.org/a.mp4") != "url" ||
		a.VideoSourceKind("/a.mp4") != "file" || a.VideoSourceKind("") != "" {
		t.Fatal("kinds")
	}
	u, err := a.YouTubeEmbedURL("https://youtu.be/dQw4w9WgXcQ")
	if err != nil {
		t.Fatal(err)
	}
	if resp, b := get(t, u, ""); resp.StatusCode != 200 || !strings.Contains(string(b), "dQw4w9WgXcQ") {
		t.Fatalf("yt page %d", resp.StatusCode)
	}
	// A webview that sends the frame no referrer leaves the page the origin the pane passes.
	if resp, b := get(t, u+"?origin=wails%3A%2F%2Fwails", ""); resp.StatusCode != 200 || !strings.Contains(string(b), "URLSearchParams(location.search).get('origin')") {
		t.Fatalf("yt page with origin %d", resp.StatusCode)
	}
	if resp, _ := get(t, strings.Replace(u, "dQw4w9WgXcQ", "AAAAAAAAAAA", 1), ""); resp.StatusCode != 404 {
		t.Fatal("unattached id served")
	}
}

func TestMediaServesTheOpenPanesAndThemOnly(t *testing.T) {
	var h mediaHost
	t.Cleanup(h.stop)
	pa := newMediaFile(t, "a.mp4", 10)
	u1, _ := h.register(pa)
	u2, err := h.register(newMediaFile(t, "b.mp4", 10))
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{u1, u2} {
		if resp, _ := get(t, u, ""); resp.StatusCode != 200 {
			t.Fatalf("%s: %d", u, resp.StatusCode)
		}
	}
	// A second pane on the same file shares the token and keeps it alive.
	if again, _ := h.register(pa); again != u1 {
		t.Fatalf("same path, new token: %s != %s", again, u1)
	}
	h.release(u1)
	if resp, _ := get(t, u1, ""); resp.StatusCode != 200 {
		t.Fatal("released while another pane holds it")
	}
	h.release(u1)
	if resp, _ := get(t, u1, ""); resp.StatusCode != 404 {
		t.Fatal("served after the last release")
	}
	if resp, _ := get(t, u2, ""); resp.StatusCode != 200 {
		t.Fatal("another pane's video released")
	}
	y1, _ := h.registerYouTube("dQw4w9WgXcQ")
	y2, _ := h.registerYouTube("AAAAAAAAAAA")
	h.release(y1)
	if resp, _ := get(t, y1, ""); resp.StatusCode != 404 {
		t.Fatal("released id served")
	}
	if resp, _ := get(t, y2, ""); resp.StatusCode != 200 {
		t.Fatal("other id released")
	}
	h.release("http://127.0.0.1:1/media/unknown")
	h.release(u2)
	if resp, _ := get(t, u2, ""); resp.StatusCode != 404 {
		t.Fatal("served after release")
	}
}

func TestVideoDialogPatternAcceptsUpperCase(t *testing.T) {
	for _, want := range []string{"*.mov", "*.MOV", "*.mp4", "*.MP4"} {
		if !slices.Contains(strings.Split(videoDialogPattern, ";"), want) {
			t.Errorf("pattern %q lacks %s", videoDialogPattern, want)
		}
	}
}

func TestYouTubeWatchURL(t *testing.T) {
	a := &App{}
	for source, want := range map[string]string{
		"https://youtu.be/dQw4w9WgXcQ":                 "https://youtu.be/dQw4w9WgXcQ",
		" https://www.youtube.com/watch?v=dQw4w9WgXcQ": "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		"youtu.be/dQw4w9WgXcQ":                         "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		"youtube.com/live/dQw4w9WgXcQ":                 "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		"/home/me/match.mp4":                           "",
		"https://example.com/match.mp4":                "",
		"":                                             "",
	} {
		if got := a.YouTubeWatchURL(source); got != want {
			t.Errorf("YouTubeWatchURL(%q) = %q, want %q", source, got, want)
		}
	}
}

func TestCheckVideoMux(t *testing.T) {
	a := &App{}
	t.Cleanup(a.stopMedia)
	fixture := "../../pkg/blunderdb/videomux/testdata/delta-cluster.webm"
	// A path no pane serves is not read: the frontend could name any file.
	if got := a.CheckVideoMux(fixture); got.Checked || got.Command != "" {
		t.Errorf("unserved path: report = %+v, want nothing", got)
	}
	u, err := a.MediaURL(fixture)
	if err != nil {
		t.Fatal(err)
	}
	rep := a.CheckVideoMux(fixture)
	if !rep.Checked || len(rep.Faulty) != 1 {
		t.Errorf("report = %+v, want one faulty cluster", rep)
	}
	if !strings.Contains(rep.Command, "-cluster_time_limit 30000") || !strings.Contains(rep.Command, "delta-cluster.remux.webm") {
		t.Errorf("command = %q", rep.Command)
	}
	if again := a.CheckVideoMux(fixture); len(again.Faulty) != 1 {
		t.Errorf("cached report = %+v", again)
	}
	a.ReleaseMedia(u)
	if got := a.CheckVideoMux(fixture); got.Checked {
		t.Errorf("released path: report = %+v, want nothing", got)
	}
	for _, src := range []string{newMediaFile(t, "v.mp4", 10), "https://example.org/v.webm"} {
		_, _ = a.MediaURL(src)
		if got := a.CheckVideoMux(src); got.Command != "" || got.Checked {
			t.Errorf("CheckVideoMux(%q) = %+v, want nothing", src, got)
		}
	}
	broken := newMediaFile(t, "broken.mkv", 100)
	if _, err := a.MediaURL(broken); err != nil {
		t.Fatal(err)
	}
	if got := a.CheckVideoMux(broken); got.Checked || got.Command == "" {
		t.Errorf("unreadable mkv: report = %+v, want the command only", got)
	}
}

func TestMediaHostCORS(t *testing.T) {
	var h mediaHost
	t.Cleanup(h.stop)
	u, err := h.register(newMediaFile(t, "c.mp4", 1000))
	if err != nil {
		t.Fatal(err)
	}
	const origin = "http://wails.localhost"
	do := func(method, rng string) (int, http.Header) {
		req, _ := http.NewRequest(method, u, nil)
		req.Header.Set("Origin", origin)
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode, resp.Header
	}
	for _, c := range []struct {
		method, rng string
		status      int
	}{{"GET", "", 200}, {"GET", "bytes=0-99", 206}, {"OPTIONS", "", 204}} {
		status, hdr := do(c.method, c.rng)
		if status != c.status {
			t.Fatalf("%s %q: status %d", c.method, c.rng, status)
		}
		if got := hdr.Get("Access-Control-Allow-Origin"); got != origin {
			t.Fatalf("%s %q: allow-origin %q", c.method, c.rng, got)
		}
		if hdr.Get("Vary") != "Origin" {
			t.Fatalf("%s %q: vary %q", c.method, c.rng, hdr.Get("Vary"))
		}
		if c.method == "GET" {
			exp := hdr.Get("Access-Control-Expose-Headers")
			for _, want := range []string{"Content-Range", "Accept-Ranges"} {
				if !strings.Contains(exp, want) {
					t.Fatalf("%s %q: expose-headers %q lacks %s", c.method, c.rng, exp, want)
				}
			}
		}
	}
	if _, hdr := do("OPTIONS", ""); !strings.Contains(hdr.Get("Access-Control-Allow-Headers"), "Range") {
		t.Fatal("preflight does not allow Range")
	}
	if r, _ := get(t, u, ""); r.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("allow-origin set without an Origin")
	}
}

// TestPlayableVideoSource: the file plays where it is found; missing, its
// internet link stands in, and without a link the missing file is still what
// the player is given, for it to offer the relocation.
func TestPlayableVideoSource(t *testing.T) {
	a := &App{}
	file := filepath.Join(t.TempDir(), "finale.mp4")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(t.TempDir(), "gone.mp4")
	link := "https://youtu.be/dQw4w9WgXcQ"
	for _, c := range []struct{ source, link, want string }{
		{file, link, file},
		{gone, link, link},
		{gone, "", gone},
		{"", link, link},
		{"https://example.org/v.mp4", link, "https://example.org/v.mp4"},
	} {
		if got := a.PlayableVideoSource(c.source, c.link); got != c.want {
			t.Errorf("PlayableVideoSource(%q, %q) = %q, want %q", c.source, c.link, got, c.want)
		}
	}
}
