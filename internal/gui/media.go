package gui

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/kevung/blunderdb/pkg/blunderdb/videomux"
)

// mediaHost serves the videos of the open panes from a loopback HTTP server
// rather than Wails' asset server, which does not honour Range requests. It
// serves only files registered through MediaURL, each under an unguessable
// token: the URL never carries a path, so nothing else on disk is reachable.
// A registration is counted: two panes on the same file share a token, and the
// token goes when the last of them releases its URL.
type mediaHost struct {
	mu      sync.Mutex
	srv     *http.Server
	base    string
	tokens  map[string]string     // token -> absolute path
	byPath  map[string]string     // absolute path -> token
	refs    map[string]int        // token or YouTube id -> panes holding it
	youtube map[string]bool       // ids with an attached YouTube source
	mux     map[string]muxEntry   // token -> multiplexing check of the file it serves
	repairs map[string]*repairJob // absolute path -> the repair running for it
}

var youTubeIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{6,20}$`)

// mediaContentType maps a container extension to the type the webview needs.
func mediaContentType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".m4v", ".mov":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mkv":
		return "video/x-matroska"
	case ".ogv":
		return "video/ogg"
	}
	return "application/octet-stream"
}

func mediaContainer(path string) string {
	return strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
}

func (h *mediaHost) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/media/", h.serveMedia)
	mux.HandleFunc("/yt/", h.serveYouTube)
	return mux
}

// allowOrigin lets the page that asked read the bytes: a <video crossorigin> served without
// it would taint any canvas it is drawn on. The origin is echoed, never "*", and only the
// token-guarded media route carries it.
func allowOrigin(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "Origin")
	if o := r.Header.Get("Origin"); o != "" {
		w.Header().Set("Access-Control-Allow-Origin", o)
		w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range, Accept-Ranges, X-Media-Container")
	}
}

func (h *mediaHost) serveMedia(w http.ResponseWriter, r *http.Request) {
	allowOrigin(w, r)
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Range")
		w.Header().Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, "/media/")
	h.mu.Lock()
	path, ok := h.tokens[token]
	h.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mediaContentType(path))
	w.Header().Set("X-Media-Container", mediaContainer(path))
	w.Header().Set("Cache-Control", "no-store")
	var content io.ReadSeeker = f
	if r.URL.Query().Has("seeks") {
		content = &pacedFile{ReadSeeker: f}
	}
	http.ServeContent(w, r, "", st.ModTime(), content)
}

// WebKitGTK opens a request at every seek and abandons it at the next: unpaced, each one costs
// tens of megabytes read, copied between processes and thrown away, which doubles the time of a
// pass that seeks to thousands of instants.
const (
	pacedBurst = 2 << 20  // what a seek needs of an ordinary video, sent at once
	pacedBytes = 16 << 20 // then slowed down; past it, the picture sought is a heavy one: full speed
	pacedRate  = 16 << 20 // bytes per second
)

// pacedFile is a file served to a reader that seeks (the ?seeks query of a media URL).
type pacedFile struct {
	io.ReadSeeker
	sent int
}

func (p *pacedFile) Read(b []byte) (int, error) {
	n, err := p.ReadSeeker.Read(b)
	p.sent += n
	if p.sent > pacedBurst && p.sent <= pacedBurst+pacedBytes {
		time.Sleep(time.Duration(n) * time.Second / pacedRate)
	}
	return n, err
}

// youTubePage gives the IFrame Player a real HTTP referrer; its script relays the player with
// the parent window. Vitest runs it against a fake player (youtubePlayerPage.test.js).
//
//go:embed youtube_player.html
var youTubePage string

func (h *mediaHost) serveYouTube(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/yt/")
	h.mu.Lock()
	ok := h.youtube[id]
	h.mu.Unlock()
	if !ok || !youTubeIDRe.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, strings.Replace(youTubePage, "__VIDEO_ID__", html.EscapeString(id), 1))
}

// startLocked brings the server up on a free loopback port on first use.
func (h *mediaHost) startLocked() error {
	if h.srv != nil {
		return nil
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	h.srv = &http.Server{Handler: h.handler(), ReadHeaderTimeout: 10 * time.Second}
	h.base = "http://" + ln.Addr().String()
	srv := h.srv
	go func() { _ = srv.Serve(ln) }()
	return nil
}

// register makes path servable and returns its URL.
func (h *mediaHost) register(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", errors.New("not a regular file: " + abs)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.startLocked(); err != nil {
		return "", err
	}
	tok, ok := h.byPath[abs]
	if !ok {
		var b [16]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", err
		}
		tok = hex.EncodeToString(b[:])
		if h.tokens == nil {
			h.tokens, h.byPath = map[string]string{}, map[string]string{}
		}
		h.tokens[tok], h.byPath[abs] = abs, tok
	}
	h.hold(tok)
	return h.base + "/media/" + tok, nil
}

func (h *mediaHost) registerYouTube(id string) (string, error) {
	if !youTubeIDRe.MatchString(id) {
		return "", errors.New("invalid YouTube id")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.startLocked(); err != nil {
		return "", err
	}
	if h.youtube == nil {
		h.youtube = map[string]bool{}
	}
	h.youtube[id] = true
	h.hold(id)
	return h.base + "/yt/" + id, nil
}

// hold counts one more pane on key. Called with h.mu held.
func (h *mediaHost) hold(key string) {
	if h.refs == nil {
		h.refs = map[string]int{}
	}
	h.refs[key]++
}

// release forgets one pane's registration, named by the URL it was given; the
// file or YouTube id stops being served with the last pane that held it, and
// the server stays up. An unknown URL is ignored.
func (h *mediaHost) release(u string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var key, kind string
	switch {
	case h.base != "" && strings.HasPrefix(u, h.base+"/media/"):
		key, kind = strings.TrimPrefix(u, h.base+"/media/"), "media"
	case h.base != "" && strings.HasPrefix(u, h.base+"/yt/"):
		key, kind = strings.TrimPrefix(u, h.base+"/yt/"), "yt"
	default:
		return
	}
	if h.refs[key] == 0 {
		return
	}
	if h.refs[key]--; h.refs[key] > 0 {
		return
	}
	delete(h.refs, key)
	if kind == "yt" {
		delete(h.youtube, key)
		return
	}
	h.dropRepairLocked(h.tokens[key], true)
	delete(h.byPath, h.tokens[key])
	delete(h.tokens, key)
	delete(h.mux, key)
}

func (h *mediaHost) stop() {
	h.mu.Lock()
	srv := h.srv
	h.srv, h.base = nil, ""
	for abs := range h.repairs {
		h.dropRepairLocked(abs, true)
	}
	h.tokens, h.byPath, h.youtube, h.refs, h.mux = nil, nil, nil, nil, nil
	h.mu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if srv.Shutdown(ctx) != nil {
			_ = srv.Close()
		}
	}
}

// ReleaseMedia stops serving the video behind url, a URL MediaURL or
// YouTubeEmbedURL returned (its pane closed or changed source); the other
// panes' videos keep playing.
func (a *App) ReleaseMedia(url string) { a.media.release(url) }

// stopMedia stops the loopback media server, at shutdown.
func (a *App) stopMedia() { a.media.stop() }

// youTubeID extracts the video id from the recognised YouTube URL shapes.
func youTubeID(source string) string {
	source = strings.TrimSpace(source)
	if !strings.Contains(source, "://") {
		source = "https://" + source
	}
	u, err := url.Parse(source)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	host = strings.TrimPrefix(host, "m.")
	var id string
	switch host {
	case "youtu.be":
		id = strings.Trim(u.Path, "/")
	case "youtube.com", "music.youtube.com":
		p := strings.Trim(u.Path, "/")
		switch {
		case p == "watch":
			id = u.Query().Get("v")
		case strings.HasPrefix(p, "live/"):
			id = strings.TrimPrefix(p, "live/")
		case strings.HasPrefix(p, "shorts/"):
			id = strings.TrimPrefix(p, "shorts/")
		case strings.HasPrefix(p, "embed/"):
			id = strings.TrimPrefix(p, "embed/")
		}
	}
	if i := strings.IndexByte(id, '/'); i >= 0 {
		id = id[:i]
	}
	if !youTubeIDRe.MatchString(id) {
		return ""
	}
	return id
}

// videoDialogPattern lists each extension in both cases: GTK matches dialog
// patterns case-sensitively, and cameras name their files *.MOV or *.MP4.
var videoDialogPattern = func() string {
	exts := []string{"mp4", "m4v", "mov", "webm", "mkv", "ogv"}
	var pats []string
	for _, e := range exts {
		pats = append(pats, "*."+e, "*."+strings.ToUpper(e))
	}
	return strings.Join(pats, ";")
}()

// PickTranscriptionVideo asks for a video file; empty when cancelled.
func (a *App) PickTranscriptionVideo() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Choose the match video",
		Filters: []runtime.FileFilter{
			{DisplayName: "Videos (*.mp4, *.m4v, *.mov, *.webm, *.mkv, *.ogv)", Pattern: videoDialogPattern},
		},
	})
}

// PickTranscriptionFile asks for a .mat or a transcription document (JSON);
// empty when cancelled.
func (a *App) PickTranscriptionFile() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Import a transcription",
		Filters: []runtime.FileFilter{
			{DisplayName: "Transcriptions (*.mat, *.json)", Pattern: "*.mat;*.json"},
		},
	})
}

// MediaURL registers a video file and returns its loopback URL; the error
// (missing file) is what lets the frontend offer to relocate it.
func (a *App) MediaURL(path string) (string, error) { return a.media.register(path) }

// VideoMuxReport says whether seeks into a local Matroska/WebM video will land in WebKitGTK.
// Command, the ffmpeg remux that repairs the file, is set for every .webm/.mkv path, so the
// player can offer it when it gives up even if the check could not run.
type VideoMuxReport struct {
	Checked bool `json:"checked"`
	// Faulty lists, in seconds, the starts of the clusters a seek lands on that open with a
	// delta frame.
	Faulty  []float64 `json:"faulty"`
	Command string    `json:"command"`
}

// muxEntry is a check kept while its file is served and unchanged.
type muxEntry struct {
	size   int64
	mtime  time.Time
	report VideoMuxReport
}

// CheckVideoMux examines a .webm/.mkv video a pane is serving (registered through MediaURL):
// a few kilobytes per cluster, the result kept while the file is served and unchanged. Any
// other source, or a path no pane serves, gets an empty report: the frontend names a file
// to examine only by playing it.
func (a *App) CheckVideoMux(path string) VideoMuxReport {
	if !videomux.IsMatroskaPath(path) || a.VideoSourceKind(path) != "file" {
		return VideoMuxReport{}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return VideoMuxReport{}
	}
	h := &a.media
	h.mu.Lock()
	tok, served := h.byPath[abs]
	h.mu.Unlock()
	if !served {
		return VideoMuxReport{}
	}
	rep := VideoMuxReport{Command: videomux.RemuxCommand(abs, goruntime.GOOS)}
	// A FIFO or a device would block the open before any deadline applies.
	st, err := os.Stat(abs)
	if err != nil || !st.Mode().IsRegular() {
		return rep
	}
	h.mu.Lock()
	cached, ok := h.mux[tok]
	h.mu.Unlock()
	if ok && cached.size == st.Size() && cached.mtime.Equal(st.ModTime()) {
		return cached.report
	}
	found, err := videomux.CheckFile(context.Background(), abs)
	if err != nil {
		return rep
	}
	rep.Checked = true
	for _, d := range found.Faulty {
		rep.Faulty = append(rep.Faulty, d.Seconds())
	}
	if !found.Partial {
		h.mu.Lock()
		if h.tokens[tok] == abs {
			if h.mux == nil {
				h.mux = map[string]muxEntry{}
			}
			h.mux[tok] = muxEntry{st.Size(), st.ModTime(), rep}
		}
		h.mu.Unlock()
	}
	return rep
}

// VideoSourceKind classifies a stored source: "file", "youtube", "url" or "".
func (a *App) VideoSourceKind(source string) string {
	s := strings.TrimSpace(source)
	switch {
	case s == "":
		return ""
	case youTubeID(s) != "":
		return "youtube"
	case strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://"):
		return "url"
	}
	return "file"
}

// PlayableVideoSource is what the player opens for a match's video: the
// source, unless it is a local file this machine cannot find and an internet
// link stands in; then the link. Without a link a missing file is still
// returned, for the player to offer its relocation.
func (a *App) PlayableVideoSource(source, link string) string {
	s, l := strings.TrimSpace(source), strings.TrimSpace(link)
	if s == "" {
		return l
	}
	if l == "" || a.VideoSourceKind(s) != "file" {
		return s
	}
	if st, err := os.Stat(s); err == nil && st.Mode().IsRegular() {
		return s
	}
	return l
}

// YouTubeEmbedURL registers the source's video and returns the loopback
// player page; the page is served only for a source attached this way.
func (a *App) YouTubeEmbedURL(source string) (string, error) {
	id := youTubeID(source)
	if id == "" {
		return "", errors.New("not a YouTube URL")
	}
	return a.media.registerYouTube(id)
}

// OpenVideoExternally opens a YouTube source at ms in the browser, any other
// URL as is, and a local video file in the system's player (ms is lost there),
// for the webview that cannot play it. A file is opened only if its extension
// is a video container, so the webview cannot make it launch any document.
func (a *App) OpenVideoExternally(source string, ms int64) error {
	if id := youTubeID(source); id != "" {
		runtime.BrowserOpenURL(a.ctx, fmt.Sprintf("https://youtu.be/%s?t=%d", id, ms/1000))
		return nil
	}
	switch a.VideoSourceKind(source) {
	case "url":
		runtime.BrowserOpenURL(a.ctx, strings.TrimSpace(source))
		return nil
	case "file":
		abs, err := filepath.Abs(strings.TrimSpace(source))
		if err != nil {
			return err
		}
		if mediaContentType(abs) == "application/octet-stream" {
			return errors.New("not a video file: " + abs)
		}
		st, err := os.Stat(abs)
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() {
			return errors.New("not a regular file: " + abs)
		}
		return openFile(abs)
	}
	return errors.New("not a video source")
}

// YouTubeWatchURL is what the YouTube field shows for an attached source: the source itself
// when it is a full http(s) URL, else the watch URL rebuilt from its id; "" when the source is
// not a YouTube video (a file stays out of that field).
func (a *App) YouTubeWatchURL(source string) string {
	id := youTubeID(source)
	if id == "" {
		return ""
	}
	s := strings.TrimSpace(source)
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return s
	}
	return "https://www.youtube.com/watch?v=" + id
}
