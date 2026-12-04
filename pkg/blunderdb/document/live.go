package document

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/document/structure"
)

// StructureProvisional names what the structure reader learns on every
// diagram of a scanned book once its last page is read, and what each step
// may change in an entry read before: the document's figures (the pips and
// the cube's value read in the image), the places of its pip counts, the
// colours of its checkers (which player is which), its direction of play,
// the context read beside each diagram and the defaults learned from all.
// The checker's shape is not among them: it is learned before the first
// live Relevé, on the first diagrams.
var StructureProvisional = []string{"figures", "pips", "colours", "direction", "context", "defaults"}

// fillStructure writes into r what the structure reader gave of the n pages
// of a document: its profile, defaults and entries, each entry's chapter
// named by chapter when set.
func fillStructure(r *Releve, res *structure.Result, n int, cal *Calibration, chapter func(page int) string) {
	r.Document.Profile = structureProfile(res.Profile)
	r.Document.Calibration = cal
	r.Document.Defaults = learnDefaults(res.Diagrams, res.Profile)
	r.Entries = make([]Entry, 0, len(res.Diagrams))
	for _, d := range res.Diagrams {
		e := structureEntry(d, len(r.Entries)+1, r.Document.Defaults)
		if chapter != nil {
			e.Chapter = chapter(e.Page)
		}
		r.Entries = append(r.Entries, e)
	}
	r.Document.Pages = n
}

// liveStructure turns the structure reader's partial results into live
// Relevés under the header of r, nil when nobody asked for them.
func (o AnalyzeOptions) liveStructure(r *Releve, n int, chapter func(page int) string) func(*structure.Result) {
	if o.Live == nil {
		return nil
	}
	head := r.Document
	return func(res *structure.Result) {
		lr := &Releve{Format: r.Format, Version: r.Version, Document: head}
		fillStructure(lr, res, n, o.Calibration, chapter)
		lr.Document.Partial = &Partial{Pages: res.Read, Of: n, Live: true, Provisional: slices.Clone(StructureProvisional)}
		if len(lr.Entries) > 0 && lr.Validate() == nil {
			o.Live(lr)
		}
	}
}

// liveGlyphEvery is the least time between two live Relevés of a document
// drawn with a board font.
var liveGlyphEvery = time.Second

// glyphLive delivers the entries of a document drawn with a board font as
// they are read: each is read on its page alone, as the end of the reading
// gives it.
type glyphLive struct {
	on   func(*Releve)
	last time.Time
}

func (o AnalyzeOptions) liveGlyphs() *glyphLive {
	if o.Live == nil {
		return nil
	}
	return &glyphLive{on: o.Live}
}

// offer delivers a copy of r, read up to page of pages, unless one was
// delivered less than liveGlyphEvery ago.
func (g *glyphLive) offer(r *Releve, page, pages int) {
	if g == nil || time.Since(g.last) < liveGlyphEvery {
		return
	}
	g.last = time.Now()
	lr := &Releve{Format: r.Format, Version: r.Version, Document: r.Document, Entries: slices.Clone(r.Entries)}
	lr.Document.Pages = pages
	lr.Document.Partial = &Partial{Pages: page, Of: pages, Live: true}
	g.on(lr)
}

// Carried is what CarryVerdicts brought from a former reading.
type Carried struct {
	// Entries counts the entries that took a person's decision: a verdict,
	// a correction or a replay.
	Entries int `json:"entries"`
	// Lost are the ranks, in the former reading, of the decided entries
	// whose diagram the new reading does not hold.
	Lost []int `json:"lost"`
	// Defaults and Direction are set when a confirmation was carried;
	// DefaultsChanged and DirectionChanged when a person confirmed what the
	// new reading learned otherwise, so that it is proposed again.
	Defaults         bool `json:"defaults"`
	Direction        bool `json:"direction"`
	DefaultsChanged  bool `json:"defaultsChanged"`
	DirectionChanged bool `json:"directionChanged"`
}

// ErrOtherDocument is returned when the verdicts of a Relevé are carried
// into the reading of another document.
var ErrOtherDocument = errors.New("document: the relevés are not of the same document")

// CarryVerdicts brings into r what a person decided on former, a Relevé of
// the same document read before — the live Relevé of the same reading
// (AnalyzeOptions.Live), or a reading stopped then started again.
//
// An entry is matched to its diagram by its page and its place on the page
// (Rect), else by its order on the page. A decided entry — verified,
// validated by sample, rejected, or changed by a replay — gives its new
// counterpart its position and its verdict: a person compared that
// position with the diagram, whatever the rest of the reading learned. Its
// replay marks follow, their ranks renumbered. The confirmation of the
// defaults or of the direction of play is carried only to the same
// defaults or the same direction: a person confirmed what they saw. All or
// nothing: on an error, r is as it was.
func CarryVerdicts(dst, former *Releve) (Carried, error) {
	var c Carried
	if dst.Document.SHA256 != former.Document.SHA256 {
		return c, ErrOtherDocument
	}
	r := *dst
	r.Entries = slices.Clone(dst.Entries)
	if d := dst.Document.Defaults; d != nil {
		dd := *d
		if d.Direction != nil {
			dir := *d.Direction
			dd.Direction = &dir
		}
		r.Document.Defaults = &dd
	}
	at := map[string]int{}
	for i, k := range diagramKeys(r.Entries) {
		at[k] = i
	}
	rank := map[int]int{}
	keys := diagramKeys(former.Entries)
	for i, e := range former.Entries {
		if j, ok := at[keys[i]]; ok {
			rank[e.Rank] = r.Entries[j].Rank
		}
	}
	for i, e := range former.Entries {
		if !e.Verified && !e.Sampled && !e.Rejected && len(e.Replayed) == 0 {
			continue
		}
		j, ok := at[keys[i]]
		if !ok {
			c.Lost = append(c.Lost, e.Rank)
			continue
		}
		n := &r.Entries[j]
		n.Position, n.Verified, n.Sampled, n.Rejected = e.Position, e.Verified, e.Sampled, e.Rejected
		n.Replayed = nil
		for _, m := range e.Replayed {
			if from, ok := rank[m.From]; ok && from != n.Rank {
				m.From = from
				n.Replayed = append(n.Replayed, m)
			}
		}
		c.Entries++
	}
	if d, fd := r.Document.Defaults, former.Document.Defaults; d != nil && fd != nil && fd.Confirmed {
		if d.Context == fd.Context && slices.Equal(d.Printed, fd.Printed) {
			d.Confirmed, c.Defaults = true, true
		} else {
			c.DefaultsChanged = true
		}
		if dir, fdir := d.Direction, fd.Direction; fdir != nil && fdir.Confirmed {
			if dir != nil && dir.Home == fdir.Home {
				dir.Confirmed, c.Direction = true, true
			} else if dir != nil {
				c.DirectionChanged = true
			}
		}
	}
	if err := r.Validate(); err != nil {
		return Carried{}, fmt.Errorf("document: the verdicts carried: %w", err)
	}
	*dst = r
	return c, nil
}

// diagramKeys names each entry's diagram by its page and its place on it,
// or its order on the page when its place is not known.
func diagramKeys(es []Entry) []string {
	out := make([]string, len(es))
	nth := map[int]int{}
	for i, e := range es {
		nth[e.Page]++
		if e.Rect != nil {
			out[i] = fmt.Sprintf("%d@%v,%v,%v,%v", e.Page, e.Rect.X, e.Rect.Y, e.Rect.W, e.Rect.H)
		} else {
			out[i] = strconv.Itoa(e.Page) + "#" + strconv.Itoa(nth[e.Page])
		}
	}
	return out
}
