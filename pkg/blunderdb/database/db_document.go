package database

import (
	"context"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/document"
)

// ImportDocumentReleve imports the Relevé of a document (package document,
// ADR-0117), given as its JSON text, into the Collection named collection —
// the document's title when empty. An entry neither sure nor verified refuses
// the import unless force, or acceptComplete for an entry of fifteen checkers
// a side read with no doubt whose context is certified, or fallback for an
// entry whose checkers are certified and whose context is to verify,
// imported under the context its position carries; a refused import writes
// nothing, and partial imports the accepted entries and leaves the others.
// A rejected entry is never imported.
func (d *Database) ImportDocumentReleve(releveJSON string, collection string, acceptComplete, fallback, force, partial bool) (document.ImportResult, error) {
	r, err := document.Decode([]byte(releveJSON))
	if err != nil {
		return document.ImportResult{}, err
	}
	// CancelImport stops the import, which then writes nothing.
	ctx, done := d.beginCancellableImport()
	defer done()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.db == nil {
		return document.ImportResult{}, fmt.Errorf("no database is currently open")
	}
	return document.Import(ctx, d.store, "", r, document.ImportOptions{Collection: collection, AcceptComplete: acceptComplete, Fallback: fallback, Force: force, Partial: partial})
}

// AnalyzeDocument reads the diagrams of the document at path (package
// document, ADR-0117) — a PDF, a page image, or a folder of page images —
// and returns their Relevé as JSON text, the form ImportDocumentReleve takes
// back. title and author replace the document's own metadata when not empty. It reads and writes no database: a document is
// analysed on the person's machine, then its Relevé is verified and imported.
func (d *Database) AnalyzeDocument(path, title, author string) (string, error) {
	return d.AnalyzeDocumentCalibrated(path, title, author, "")
}

// AnalyzeDocumentCalibrated is AnalyzeDocument under a calibration (package
// document, Calibration) given as its JSON text, "" for none: what a person
// showed of the document's style on one of its pages, kept in the Relevé's
// header, as `document analyze --calibration` reads it.
func (d *Database) AnalyzeDocumentCalibrated(path, title, author, calibrationJSON string) (string, error) {
	var cal *document.Calibration
	if calibrationJSON != "" {
		c, err := document.DecodeCalibration([]byte(calibrationJSON))
		if err != nil {
			return "", err
		}
		cal = c
	}
	return tracked(d, TaskImport, path, d.CancelImport, func() (string, error) {
		// A scanned book takes minutes to decode: CancelImport stops it.
		ctx, done := d.beginCancellableImport()
		defer done()
		opts := document.AnalyzeOptions{Title: title, Author: author, Context: ctx, Calibration: cal}
		if hook := d.documentProgress.Load(); hook != nil {
			opts.Progress = document.ThrottledProgress(*hook, 250*time.Millisecond)
		}
		if hook := d.documentLive.Load(); hook != nil {
			opts.Live = func(lr *document.Releve) {
				if out, err := lr.Encode(); err == nil {
					(*hook)(string(out))
				}
			}
		}
		r, err := document.AnalyzeFile(path, opts)
		if err != nil {
			return "", err
		}
		out, err := r.Encode()
		return string(out), err
	})
}

// SetDocumentProgress registers where AnalyzeDocument reports how far it has
// read (nil removes it): at most four times a second, the last page always.
// A function, not a method, as SetTaskTracker is.
func SetDocumentProgress(d *Database, f func(document.Progress)) {
	if f == nil {
		d.documentProgress.Store(nil)
		return
	}
	d.documentProgress.Store(&f)
}

// SetDocumentLive registers where AnalyzeDocument delivers, as JSON text,
// the Relevé of the pages read so far while the reading goes on (nil
// removes it): a person verifies them before the end, then
// CarryDocumentVerdicts brings the verdicts into the Relevé it returns.
func SetDocumentLive(d *Database, f func(releveJSON string)) {
	if f == nil {
		d.documentLive.Store(nil)
		return
	}
	d.documentLive.Store(&f)
}

// CarriedDocument is a Relevé with what CarryDocumentVerdicts brought into
// it. Warning says why nothing was brought when the verdicts could not be
// carried: the Relevé is then the reading as it came.
type CarriedDocument struct {
	Releve  string           `json:"releve"`
	Carried document.Carried `json:"carried"`
	Warning string           `json:"warning,omitempty"`
}

// CarryDocumentVerdicts brings into the Relevé a reading returned the
// verdicts a person gave on a former Relevé of the same document — a live
// one of the same reading, or a reading stopped and started again
// (document.CarryVerdicts) — and returns it as JSON text, also written where
// SaveDocumentReleve writes it when path is not empty. Verdicts that cannot
// be carried never cost the reading: the Relevé comes back without them,
// with a Warning.
func (d *Database) CarryDocumentVerdicts(path, releveJSON, formerJSON string) (CarriedDocument, error) {
	r, err := document.Decode([]byte(releveJSON))
	if err != nil {
		return CarriedDocument{}, err
	}
	var c document.Carried
	var warning string
	former, err := document.Decode([]byte(formerJSON))
	if err == nil {
		c, err = document.CarryVerdicts(r, former)
	}
	if err != nil {
		c, warning = document.Carried{}, err.Error()
	}
	out, err := r.Encode()
	if err != nil {
		return CarriedDocument{}, err
	}
	res := CarriedDocument{Releve: string(out), Carried: c, Warning: warning}
	if path != "" {
		if err := document.WriteFile(document.ReleveFileFor(path), r); err != nil {
			return res, fmt.Errorf("the verdicts are kept until the import but could not be saved: %w", err)
		}
	}
	return res, nil
}

// SummarizeDocumentReleve counts the entries of a Relevé by certainty and
// names the ranks an import refuses or accepts under a fallback, as
// `document check` does. It reads and writes no database.
func (d *Database) SummarizeDocumentReleve(releveJSON string) (document.Summary, error) {
	r, err := document.Decode([]byte(releveJSON))
	if err != nil {
		return document.Summary{}, err
	}
	return document.Summarize(r), nil
}

// ReviewDocumentReleve lists the entries of a Relevé an import refuses
// without a decision, each with the fields to check against its diagram,
// and the ranks the import with these options (acceptComplete, fallback)
// still refuses: the one list Import itself applies.
func (d *Database) ReviewDocumentReleve(releveJSON string, acceptComplete, fallback bool) (document.ReviewResult, error) {
	r, err := document.Decode([]byte(releveJSON))
	if err != nil {
		return document.ReviewResult{}, err
	}
	return document.Review(r, document.ImportOptions{AcceptComplete: acceptComplete, Fallback: fallback}), nil
}

// ConfirmDocumentReleve returns the Relevé with the document's defaults and
// its direction of play marked confirmed, once: the gesture of setting
// "confirmed": true by hand in the JSON file.
func (d *Database) ConfirmDocumentReleve(releveJSON string) (string, error) {
	r, err := document.Decode([]byte(releveJSON))
	if err != nil {
		return "", err
	}
	if err := document.ConfirmDefaults(r); err != nil {
		return "", err
	}
	out, err := r.Encode()
	return string(out), err
}

// DocumentSheet lists every entry of a Relevé for the verification sheet:
// page, rectangle of its diagram, position read, state, whether a person
// verified it and the fields to compare. It reads and writes no database.
func (d *Database) DocumentSheet(releveJSON string) ([]document.SheetEntry, error) {
	r, err := document.Decode([]byte(releveJSON))
	if err != nil {
		return nil, err
	}
	return document.Sheet(r), nil
}

// LoadDocumentReleve returns the Relevé kept for what the person opened at
// path — beside a document, or the Relevé file itself — as JSON text, ""
// when there is none or it was read from another version of the document:
// a book is verified over several sittings. It reads no database.
func (d *Database) LoadDocumentReleve(path string) (string, error) {
	if document.IsReleveFile(path) {
		return "", nil
	}
	r, err := document.LoadSidecar(path)
	if err != nil || r == nil {
		return "", err
	}
	out, err := r.Encode()
	return string(out), err
}

// SaveDocumentReleve writes the Relevé where LoadDocumentReleve finds it
// again and returns that file's path. Nothing goes into the database: the
// progress of a verification lives with the document (ADR-0117).
func (d *Database) SaveDocumentReleve(path, releveJSON string) (string, error) {
	r, err := document.Decode([]byte(releveJSON))
	if err != nil {
		return "", err
	}
	dst := document.ReleveFileFor(path)
	return dst, document.WriteFile(dst, r)
}

// VerifyDocumentEntry records a person's verdict on the entry of the given
// rank — verified or not, with position as the correction of what was read
// when not empty — and returns the Relevé as JSON text, also written where
// SaveDocumentReleve writes it when path is not empty.
func (d *Database) VerifyDocumentEntry(path, releveJSON string, rank int, verified bool, position string) (string, error) {
	v := document.VerdictNone
	if verified {
		v = document.VerdictVerified
	}
	return d.SetDocumentVerdicts(path, releveJSON, []document.EntryVerdict{{Rank: rank, Verdict: v, Position: position}})
}

// SetDocumentVerdicts records a batch of verdicts — verified, validated by
// sample, rejected or withdrawn — all or none, and returns the Relevé as
// JSON text, written once where SaveDocumentReleve writes it when path is
// not empty: a sheet validates a whole family in one gesture.
func (d *Database) SetDocumentVerdicts(path, releveJSON string, verdicts []document.EntryVerdict) (string, error) {
	r, err := document.Decode([]byte(releveJSON))
	if err != nil {
		return "", err
	}
	if err := document.SetVerdicts(r, verdicts); err != nil {
		return "", err
	}
	out, err := r.Encode()
	if err != nil {
		return "", err
	}
	if path != "" {
		if err := document.WriteFile(document.ReleveFileFor(path), r); err != nil {
			return string(out), fmt.Errorf("the verdict is kept until the import but could not be saved: %w", err)
		}
	}
	return string(out), nil
}

// SetDocumentContext sets the context fields of the patch on the entries of
// the given ranks — or, when ranks is empty, on those whose diagram sits on
// a page from firstPage to lastPage — and returns the Relevé as JSON text,
// written where SaveDocumentReleve writes it when path is not empty.
// Verified, each entry becomes verified with its patched position; otherwise
// the judged ones are left as they are and the others stay to verify.
func (d *Database) SetDocumentContext(path, releveJSON string, ranks []int, firstPage, lastPage int, patch document.ContextPatch, verified bool) (string, error) {
	r, err := document.Decode([]byte(releveJSON))
	if err != nil {
		return "", err
	}
	if len(ranks) == 0 {
		ranks = document.RanksOnPages(r, firstPage, lastPage)
	}
	if _, err := document.SetContext(r, ranks, patch, verified); err != nil {
		return "", err
	}
	out, err := r.Encode()
	if err != nil {
		return "", err
	}
	if path != "" {
		if err := document.WriteFile(document.ReleveFileFor(path), r); err != nil {
			return string(out), fmt.Errorf("the context is kept until the import but could not be saved: %w", err)
		}
	}
	return string(out), nil
}

// ProposeDocumentReplay is what correcting the entry of the given rank to
// position would replay on the rest of its family (document.ProposeReplay),
// before anything is written: a correction becomes a rule only when the
// field it changes is a doubt over a mark the reader kept.
func (d *Database) ProposeDocumentReplay(releveJSON string, rank int, position string) (document.Replay, error) {
	r, err := document.Decode([]byte(releveJSON))
	if err != nil {
		return document.Replay{}, err
	}
	return document.ProposeReplay(r, rank, position)
}

// ApplyDocumentReplay writes the changes of a replay, all or none, and
// returns the Relevé as JSON text, written where SaveDocumentReleve writes
// it when path is not empty. The changed entries stay to verify; undo is
// the same call with the changes inverted (document.InvertReplay).
func (d *Database) ApplyDocumentReplay(path, releveJSON string, changes []document.ReplayChange) (string, error) {
	r, err := document.Decode([]byte(releveJSON))
	if err != nil {
		return "", err
	}
	if err := document.ApplyReplay(r, changes); err != nil {
		return "", err
	}
	out, err := r.Encode()
	if err != nil {
		return "", err
	}
	if path != "" {
		if err := document.WriteFile(document.ReleveFileFor(path), r); err != nil {
			return string(out), fmt.Errorf("the replay is kept until the import but could not be saved: %w", err)
		}
	}
	return string(out), nil
}

// AddDocumentDiagram reads the diagram a person showed in the zone (x, y,
// w, h, fractions of the page) of the given page of the document opened at
// path — one its reading missed — with the same reader, inserts it in the
// Relevé at its place in the document (the ranks after it move down by one)
// and returns the Relevé as JSON text, also written where
// SaveDocumentReleve writes it. It reads and writes no database.
func (d *Database) AddDocumentDiagram(path, releveJSON string, page int, x, y, w, h float64) (string, error) {
	src := document.SourceFor(path)
	if src == "" {
		return "", document.ErrNoPageImage
	}
	r, err := document.Decode([]byte(releveJSON))
	if err != nil {
		return "", err
	}
	if _, err := document.AddDiagram(context.Background(), r, src, page, document.Rect{X: x, Y: y, W: w, H: h}); err != nil {
		return "", err
	}
	out, err := r.Encode()
	if err != nil {
		return "", err
	}
	if err := document.WriteFile(document.ReleveFileFor(path), r); err != nil {
		return string(out), fmt.Errorf("the diagram is kept until the import but could not be saved: %w", err)
	}
	return string(out), nil
}

// DocumentDiagramImage crops the diagram at the rectangle (fractions of the
// page) of the given page of what the person opened at path, from its
// document, and returns it as a PNG data URL at most 640 pixels wide. It is
// redrawn from the file each time and never stored.
func (d *Database) DocumentDiagramImage(path string, page int, x, y, w, h float64) (string, error) {
	src := document.SourceFor(path)
	if src == "" {
		return "", document.ErrNoPageImage
	}
	png, err := document.DiagramImage(context.Background(), src, page, document.Rect{X: x, Y: y, W: w, H: h}, 640)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}
