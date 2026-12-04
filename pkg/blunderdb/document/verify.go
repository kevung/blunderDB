package document

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"golang.org/x/image/draw"

	"github.com/kevung/blunderdb/pkg/blunderdb/document/pdf"
	"github.com/kevung/blunderdb/pkg/blunderdb/document/structure"
)

// SheetEntry is one entry of a Relevé as the verification sheet shows it:
// where its diagram sits in the document, what was read, how far it is
// trusted and what to compare against the diagram.
type SheetEntry struct {
	Rank      int    `json:"rank"`
	Page      int    `json:"page"`
	Reference string `json:"reference"`
	Position  string `json:"position"`
	// State is the entry's certainty (Releve.StateOf); Verified is set once
	// a person compared it with its diagram, whatever its state.
	State    State `json:"state"`
	Verified bool  `json:"verified"`
	// Sampled and Rejected are the other verdicts a person gives
	// (Entry.Sampled, Entry.Rejected).
	Sampled  bool `json:"sampled"`
	Rejected bool `json:"rejected"`
	// Provisional is set while the reading goes on and may still read the
	// entry otherwise (Partial.Provisional).
	Provisional bool `json:"provisional,omitempty"`
	// Complete is an entry an import accepts as a whole when complete
	// entries are (Releve.CompleteCertified).
	Complete bool `json:"complete"`
	// Fields names what to compare, as ReviewItem.Fields does; empty for a
	// sure entry.
	Fields []string `json:"fields"`
	// Reasons says, for each of Fields, why the reader doubted it: the
	// doubts' reasons on that field, one per line.
	Reasons map[string]string `json:"reasons,omitempty"`
	// Replayed are the replays that changed the entry (Entry.Replayed),
	// shown until a person gives it a verdict.
	Replayed []ReplayMark `json:"replayed,omitempty"`
	Rect     *Rect        `json:"rect,omitempty"`
}

// Sheet lists every entry of the Relevé, in its order, for the verification
// sheet; the counts of a Summary follow from the same states.
func Sheet(r *Releve) []SheetEntry {
	out := make([]SheetEntry, 0, len(r.Entries))
	for _, e := range r.Entries {
		st := r.StateOf(e)
		fields := []string{}
		if st != Sure {
			fields, _ = reviewFields(e)
		}
		var replayed []ReplayMark
		if !e.Verified && !e.Sampled && !e.Rejected {
			replayed = e.Replayed
		}
		out = append(out, SheetEntry{
			Rank: e.Rank, Page: e.Page, Reference: r.ReferenceOf(e), Position: e.Position,
			State: st, Verified: e.Verified, Sampled: e.Sampled, Rejected: e.Rejected, Complete: r.CompleteCertified(e), Fields: fields,
			Reasons: doubtReasons(e, fields), Replayed: replayed, Rect: e.Rect, Provisional: r.provisional(),
		})
	}
	return out
}

// doubtReasons is each named field's reasons, from the doubts it gathers.
func doubtReasons(e Entry, fields []string) map[string]string {
	out := map[string]string{}
	for _, d := range e.Doubts {
		c, ok := doubtCategory[d.Field]
		if !ok {
			c = d.Field
		}
		if d.Reason == "" || !slices.Contains(fields, c) || strings.Contains(out[c], d.Reason) {
			continue
		}
		if out[c] != "" {
			out[c] += "\n"
		}
		out[c] += d.Reason
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ErrNoEntry is the refusal of a rank the Relevé does not hold.
var ErrNoEntry = fmt.Errorf("document: no such entry: %w", ErrInvalid)

// Verdict is what a person decided on an entry after comparing it with its
// diagram: nothing (VerdictNone withdraws any earlier verdict), verified,
// validated by sample with its family, or rejected as no position.
type Verdict string

const (
	VerdictNone     Verdict = ""
	VerdictVerified Verdict = "verified"
	VerdictSampled  Verdict = "sampled"
	VerdictRejected Verdict = "rejected"
)

// EntryVerdict is one verdict of a batch (SetVerdicts): the entry's rank,
// the verdict and, for a verified entry, the correction of what was read.
type EntryVerdict struct {
	Rank     int     `json:"rank"`
	Verdict  Verdict `json:"verdict"`
	Position string  `json:"position,omitempty"`
}

// SetVerified records a person's verdict on the entry of the given rank:
// verified, or no verdict at all. A non-empty position is the person's
// correction of what was read (SetVerdicts).
func SetVerified(r *Releve, rank int, verified bool, position string) error {
	v := VerdictNone
	if verified {
		v = VerdictVerified
	}
	return SetVerdicts(r, []EntryVerdict{{Rank: rank, Verdict: v, Position: position}})
}

// SetVerdicts records the verdicts of a batch, all of them or none: the
// Relevé is left unchanged when one names no entry or would leave it
// invalid. A verdict replaces the entry's earlier one. A correction is
// written in place of what was read; an entry whose corrected context
// leaves the document's defaults keeps it as its own, to verify, so that
// the import never puts the defaults over it.
func SetVerdicts(r *Releve, verdicts []EntryVerdict) error {
	at := make(map[int]int, len(r.Entries))
	for i, e := range r.Entries {
		at[e.Rank] = i
	}
	old := slices.Clone(r.Entries)
	restore := func(err error) error {
		r.Entries = old
		return err
	}
	for _, v := range verdicts {
		i, ok := at[v.Rank]
		if !ok {
			return restore(fmt.Errorf("%w: rank %d", ErrNoEntry, v.Rank))
		}
		e := r.Entries[i]
		switch v.Verdict {
		case VerdictNone, VerdictVerified, VerdictSampled, VerdictRejected:
		default:
			return restore(fmt.Errorf("%w: rank %d: verdict %q", ErrInvalid, v.Rank, v.Verdict))
		}
		e.Verified = v.Verdict == VerdictVerified
		e.Sampled = v.Verdict == VerdictSampled
		e.Rejected = v.Verdict == VerdictRejected
		if p := strings.TrimPrefix(strings.TrimSpace(v.Position), "XGID="); p != "" {
			if v.Verdict != VerdictVerified {
				return restore(fmt.Errorf("%w: rank %d: a correction is verified", ErrInvalid, v.Rank))
			}
			if _, err := ParsePosition(p); err != nil {
				return restore(fmt.Errorf("%w: rank %d: %w", ErrInvalid, v.Rank, err))
			}
			// A correction of the dice or the player on roll is no longer
			// the reader's own reading of them.
			if e.RollRead && rollOf(positionContext(p)) != rollOf(positionContext(e.Position)) {
				e.RollRead = false
			}
			if e.Corrected == nil && p != strings.TrimPrefix(e.Position, "XGID=") {
				read := e.Position
				e.Corrected = &read
			}
			e.Position = p
			if r.Version >= 2 && e.Context == ContextDefault && (r.Document.Defaults == nil || !r.Document.Defaults.CoversEntry(e)) {
				e.Context = ContextToVerify
			}
		}
		r.Entries[i] = e
	}
	if err := r.Validate(); err != nil {
		return restore(err)
	}
	return nil
}

// SidecarSuffix ends the name of the Relevé kept beside its document: the
// verification of a book spans several sittings, and its progress lives
// with the book rather than in a database (ADR-0117, no image kept).
const SidecarSuffix = ".releve.json"

// SidecarPath is where the Relevé of the document at path is kept.
func SidecarPath(path string) string {
	return filepath.Clean(path) + SidecarSuffix
}

// SourceOf is the document a Relevé file kept beside it was read from, or
// "" when the file is not named as a sidecar or the document is gone.
func SourceOf(relevePath string) string {
	if !strings.HasSuffix(relevePath, SidecarSuffix) {
		return ""
	}
	src := strings.TrimSuffix(relevePath, SidecarSuffix)
	if _, err := os.Stat(src); err != nil {
		return ""
	}
	return src
}

// IsReleveFile reports a path named as a Relevé, which is then read and
// written itself rather than beside it.
func IsReleveFile(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".json")
}

// ReleveFileFor is where the Relevé of what a person opened is kept: the
// file itself when it is a Relevé, else beside the document.
func ReleveFileFor(path string) string {
	if IsReleveFile(path) {
		return path
	}
	return SidecarPath(path)
}

// SourceFor is the document whose pages the diagrams of what a person
// opened are cropped from: the document itself, or the one a Relevé kept
// beside it was read from ("" when unknown).
func SourceFor(path string) string {
	if IsReleveFile(path) {
		return SourceOf(path)
	}
	return path
}

// LoadSidecar reads the Relevé kept beside the document at path. It returns
// nil, and no error, when there is none or when it was read from another
// version of the file (its SHA-256 differs): the document is then read anew.
func LoadSidecar(path string) (*Releve, error) {
	data, err := os.ReadFile(SidecarPath(path))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r, err := Decode(data)
	if err != nil {
		return nil, err
	}
	sum, err := SourceSHA256(path)
	if err != nil {
		return nil, err
	}
	if r.Document.SHA256 != "" && r.Document.SHA256 != sum {
		return nil, nil
	}
	return r, nil
}

// WriteFile writes the Relevé to path whole or not at all: an interrupted
// write never leaves a half Relevé where the progress of a book is kept.
func WriteFile(path string, r *Releve) error {
	data, err := r.Encode()
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".releve-*.json")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}

// SourceSHA256 is the fingerprint AnalyzeFile gives the document at path:
// the file's SHA-256, or that of a folder's page images in their order.
func SourceSHA256(path string) (string, error) {
	paths, err := sourcePages(path)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			return "", err
		}
		_, err = io.Copy(h, f)
		_ = f.Close()
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// sourcePages lists the files of a document as AnalyzeFile reads them: a
// folder's page images sorted, else the file itself.
func sourcePages(path string) ([]string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return []string{path}, nil
	}
	ents, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range ents {
		if e.Type().IsRegular() && IsPageImage(e.Name()) {
			paths = append(paths, filepath.Join(path, e.Name()))
		}
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrNoImage, path)
	}
	sort.Strings(paths)
	return paths, nil
}

// ErrNoPageImage is the answer for a diagram drawn with a board font: its
// page has no image to crop, and its reading is exact.
var ErrNoPageImage = errors.New("document: the page has no image to crop")

// pageCache keeps the last page decoded, and the PDF it came from: a sheet
// goes from one diagram to the next, mostly on the same page, and a scanned
// book takes seconds to open. Nothing of it is written anywhere.
var pageCache struct {
	sync.Mutex
	path string
	mod  int64
	pdf  *pdf.Reader
	doc  *writtenPages
	page int
	scan *structure.Page
}

// DiagramImage crops the diagram at rect on the given page (from 1) of the
// document at path — a PDF of scanned pages, a page image or a folder of
// them, or a written document (its pictures for pages) — and returns it as a PNG at most maxWidth pixels wide, redrawn from
// the file each time: no image is kept with the Relevé.
func DiagramImage(ctx context.Context, path string, page int, rect Rect, maxWidth int) ([]byte, error) {
	return cropImage(ctx, path, page, rect, maxWidth, contextMarginX, contextMarginY)
}

// cropImage is DiagramImage with margins of mx and my point widths beside
// and above and below the diagram.
func cropImage(ctx context.Context, path string, page int, rect Rect, maxWidth int, mx, my float64) ([]byte, error) {
	if rect.W <= 0 || rect.H <= 0 || rect.X < 0 || rect.Y < 0 || rect.X+rect.W > 1.0001 || rect.Y+rect.H > 1.0001 {
		return nil, fmt.Errorf("%w: rect %+v", ErrInvalid, rect)
	}
	img, err := pageImage(ctx, path, page)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	// The margin is where the reader looks for what a diagram prints beside
	// its frame, in point widths (a thirteenth of the diagram's width): a
	// cube drawn outside the frame, the dice, and the caption above or below
	// that names the player on roll and the decision. A person settles from
	// the original what the reading left in doubt there.
	dx := mx * rect.W / 13 * float64(b.Dx())
	dy := my * rect.W / 13 * float64(b.Dx())
	x0 := b.Min.X + int(rect.X*float64(b.Dx())-dx)
	y0 := b.Min.Y + int(rect.Y*float64(b.Dy())-dy)
	x1 := b.Min.X + int((rect.X+rect.W)*float64(b.Dx())+dx+0.5)
	y1 := b.Min.Y + int((rect.Y+rect.H)*float64(b.Dy())+dy+0.5)
	src := image.Rect(x0, y0, x1, y1).Intersect(b)
	if src.Empty() {
		return nil, fmt.Errorf("%w: rect %+v outside the page", ErrInvalid, rect)
	}
	w, h := src.Dx(), src.Dy()
	if maxWidth > 0 && w > maxWidth {
		h = h * maxWidth / w
		w = maxWidth
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, max(h, 1)))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, src, draw.Src, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Margins around a diagram's frame, in point widths: the cube and money
// sign stand up to 2.5 out beside the field, the caption up to 4 above or
// below (package structure, extractCaptions).
const (
	contextMarginX = 3
	contextMarginY = 4
)

func pageImage(ctx context.Context, path string, page int) (image.Image, error) {
	p, err := pageScan(ctx, path, page)
	if err != nil {
		return nil, err
	}
	return p.Image, nil
}

// pageScan is one page (from 1) as the analysis read it: its image, its
// resolution and the words of its text layer.
func pageScan(ctx context.Context, path string, page int) (structure.Page, error) {
	st, err := os.Stat(path)
	if err != nil {
		return structure.Page{}, err
	}
	pageCache.Lock()
	defer pageCache.Unlock()
	if pageCache.path != path || pageCache.mod != st.ModTime().UnixNano() {
		pageCache.path, pageCache.mod, pageCache.pdf, pageCache.doc, pageCache.page, pageCache.scan = path, st.ModTime().UnixNano(), nil, nil, 0, nil
	}
	if pageCache.page == page && pageCache.scan != nil {
		return *pageCache.scan, nil
	}
	p, err := decodePage(ctx, path, st.IsDir(), page)
	if err != nil {
		return structure.Page{}, err
	}
	pageCache.page, pageCache.scan = page, &p
	return p, nil
}

// decodePage decodes one page as the analysis read it; the caller holds
// pageCache.
func decodePage(ctx context.Context, path string, dir bool, page int) (structure.Page, error) {
	none := structure.Page{}
	if page < 1 {
		return none, fmt.Errorf("%w: page %d", ErrInvalid, page)
	}
	if dir || IsPageImage(path) {
		paths, err := sourcePages(path)
		if err != nil {
			return none, err
		}
		if page > len(paths) {
			return none, fmt.Errorf("%w: page %d of %d", ErrInvalid, page, len(paths))
		}
		f := &imageFiles{ctx: ctx, paths: paths[page-1 : page]}
		p, err := f.Page(0)
		if err != nil {
			return none, err
		}
		if p.Image == nil {
			return none, fmt.Errorf("%w: %w", ErrNoPageImage, p.Unread)
		}
		return p, nil
	}
	if IsWrittenDocument(path) {
		if pageCache.doc == nil {
			data, err := readDocumentFile(path)
			if err != nil {
				return none, err
			}
			w, err := unpackWritten(path, data)
			if err != nil {
				return none, err
			}
			pageCache.doc = &writtenPages{pics: w.pictures}
		}
		if page > pageCache.doc.Len() {
			return none, fmt.Errorf("%w: picture %d of %d", ErrInvalid, page, pageCache.doc.Len())
		}
		p, err := pageCache.doc.Page(page - 1)
		if err != nil {
			return none, err
		}
		if p.Unread != nil {
			return none, fmt.Errorf("%w: %w", ErrNoPageImage, p.Unread)
		}
		return p, nil
	}
	if pageCache.pdf == nil {
		data, err := os.ReadFile(path)
		if err != nil {
			return none, err
		}
		rd, err := pdf.Open(data, pdf.DefaultLimits)
		if err != nil {
			return none, fmt.Errorf("document: %w", err)
		}
		pageCache.pdf = rd
	}
	rd := pageCache.pdf
	if page > rd.NumPages() {
		return none, fmt.Errorf("%w: page %d of %d", ErrInvalid, page, rd.NumPages())
	}
	p, err := rd.Page(page)
	if err != nil {
		return none, fmt.Errorf("document: %w", err)
	}
	sc, err := rd.ScanContext(ctx, p)
	if err != nil {
		return none, fmt.Errorf("%w: %w", ErrNoPageImage, err)
	}
	ws := make([]structure.Word, len(sc.Words))
	for k, w := range sc.Words {
		ws[k] = structure.Word{X0: w.X0, Y0: w.Y0, X1: w.X1, Y1: w.Y1, Text: w.Text}
	}
	return structure.Page{Image: sc.Image, DPI: sc.DPI, Words: ws}, nil
}

// rollOf is the player on roll and the dice of a context (an XGID after its
// board), "" when it has not their fields.
func rollOf(ctx string) string {
	f := strings.Split(ctx, ":")
	if len(f) < 4 {
		return ""
	}
	return f[2] + ":" + f[3]
}
