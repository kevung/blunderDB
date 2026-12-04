package document

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/capture"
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
	// Reread counts the decided entries the new reading reads otherwise
	// than the position the person decided on: they keep the new reading
	// (or the board the person wrote), lose their verdict and are to verify
	// again.
	Reread int `json:"reread"`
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
// (Rect), else by its order on the page. A verdict holds only for the
// position it was given on — the one a person compared with the diagram,
// or the one a sample stood for — so no entry is ever made of the person's
// position and the new reading's certainties:
//
//   - a rejection is carried alone: the diagram is no position to keep,
//     whatever is read on it;
//   - the replays an entry took are laid again on the new reading, on the
//     doubts that called for them; when they no longer apply, the entry
//     keeps the new reading;
//   - a verification or a sample is carried when the new reading, replays
//     laid, is the position decided on, or, for a correction, the reading
//     the person corrected. Otherwise the entry keeps the new reading and
//     no verdict, to verify again (Carried.Reread); a corrected entry keeps
//     the board the person wrote, its context under the new defaults when
//     it was under the former ones, its checkers to verify.
//
// The confirmation of the defaults or of the direction of play is carried
// only to the same defaults or the same direction: a person confirmed what
// they saw. All or nothing: on an error, r is as it was.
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
		f := r.Entries[j]
		var marks []ReplayMark
		for _, m := range e.Replayed {
			if from, ok := rank[m.From]; ok && from != f.Rank {
				m.From = from
				marks = append(marks, m)
			}
		}
		n, held := r.carryEntry(e, f, marks)
		r.Entries[j] = n
		if held {
			c.Entries++
		} else {
			c.Reread++
		}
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

// carryEntry is the entry f of the new reading with what a person decided
// on e, its former reading; marks are e's replays, their ranks those of the
// new reading. It reports whether the decision held: false when the entry
// is left to verify again. The entry returned is always one r accepts.
func (r *Releve) carryEntry(e, f Entry, marks []ReplayMark) (Entry, bool) {
	if e.Rejected {
		f.Verified, f.Sampled, f.Rejected = false, false, true
		return f, true
	}
	base, replayed := relay(r, f, e.Replayed, marks)
	if !replayed {
		base = f
	}
	if !e.Verified && !e.Sampled {
		return base, replayed
	}
	held := e.Corrected == nil && replayed && samePosition(base.Position, e.Position)
	if e.Corrected != nil && samePosition(base.Position, *e.Corrected) {
		// The reading the person corrected is read again: their
		// correction stands as it was written.
		n := base
		n.Position, n.Context, n.RollRead, n.Corrected = e.Position, e.Context, e.RollRead, e.Corrected
		n.Verified, n.Sampled = e.Verified, e.Sampled
		n.Replayed = marks
		if r.validateEntry(n) == nil {
			return n, true
		}
	}
	if held {
		n := base
		n.Verified, n.Sampled = e.Verified, e.Sampled
		if r.validateEntry(n) == nil {
			return n, true
		}
	}
	if e.Corrected != nil {
		if n, ok := r.rewritten(e, base); ok {
			return n, false
		}
	}
	return base, false
}

// rewritten is the board a person wrote on e laid on the new reading base,
// without its verdict: a context the person left under the former defaults
// takes the new reading's, any other stays theirs, to verify; the checkers,
// not the reader's, are to verify.
func (r *Releve) rewritten(e, base Entry) (Entry, bool) {
	mine, ok := splitXGID(e.Position)
	if !ok {
		return Entry{}, false
	}
	n := base
	n.Verified, n.Sampled, n.Replayed = false, false, nil
	n.Checkers, n.Complete = ToVerify, false
	read := base.Position
	n.Corrected = &read
	if theirs, ok := splitXGID(base.Position); ok && e.Context == ContextDefault {
		mine.ctx = theirs.ctx
	} else {
		n.Context, n.RollRead = ContextToVerify, false
	}
	n.Position = mine.String()
	if samePosition(n.Position, base.Position) {
		return Entry{}, false
	}
	return n, r.validateEntry(n) == nil
}

// relay lays the replay values of a former reading again on the entry f of
// a new reading, each on a doubt of f that names its field, and gives f the
// marks: false when one no longer applies, f then unchanged.
func relay(r *Releve, f Entry, former, marks []ReplayMark) (Entry, bool) {
	if len(former) == 0 {
		return f, true
	}
	if f.Position == "" {
		// The values are the only reading of their fields.
		f.Replayed = marks
		return f, r.validateEntry(f) == nil
	}
	x, ok := splitXGID(f.Position)
	if !ok {
		return f, false
	}
	for _, m := range former {
		for _, v := range m.Values {
			i := slices.IndexFunc(f.Doubts, func(d capture.Doubt) bool {
				return d.Field == v.Field && (v.Field == "cube" || d.Point == v.Point)
			})
			if i < 0 {
				return f, false
			}
			if _, changed := x.apply(ReplayRule{Field: v.Field, Value: v.Value}, f.Doubts[i]); !changed && !x.holds(v) {
				return f, false
			}
		}
	}
	n := f
	n.Position = x.String()
	n.Replayed = marks
	if r.Version >= 2 && n.Context == ContextDefault && (r.Document.Defaults == nil || !r.Document.Defaults.CoversEntry(n)) {
		n.Context = ContextToVerify
	}
	return n, r.validateEntry(n) == nil
}

// samePosition reports two XGIDs of one position, prefix aside.
func samePosition(a, b string) bool {
	trim := func(s string) string { return strings.TrimPrefix(strings.TrimSpace(s), "XGID=") }
	return trim(a) == trim(b)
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
