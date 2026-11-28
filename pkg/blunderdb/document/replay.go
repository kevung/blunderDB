package document

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/capture"
	"github.com/kevung/blunderdb/pkg/blunderdb/document/structure"
)

// A correction becomes a rule replayed on its family (§2 bis, « vérifier
// par familles »). When a person corrects a field of an entry that a doubt
// named, and the reader kept the mark behind that doubt (capture.Doubt.Shape:
// the figure on a stack's checker, a cube's face), the correction says what
// that mark means in this document. The other entries carrying the same
// doubt over the same mark are read again under it, that field only. They
// keep their doubts and stay to verify: a rule a person taught on one
// diagram is never a cross-check of another.

// ReplayRule is what one correction teaches: on the doubt of Field and
// Reason over the mark Shape, Value is what is drawn — a stack's height
// ("6"), or a cube's value and owner as the XGID writes them ("1:-1").
type ReplayRule struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
	Shape  string `json:"shape"`
	Value  string `json:"value"`
}

// ReplayChange is one entry the rules change: its position before and
// after, and the fields changed ("point 6", "cube").
type ReplayChange struct {
	Rank   int      `json:"rank"`
	From   string   `json:"from"`
	To     string   `json:"to"`
	Fields []string `json:"fields"`
}

// Replay is what a correction would change on the rest of its family: the
// rules it teaches, the entries of the family (other than the corrected one,
// and those a person gave a verdict on) and the changes. No rule is a
// correction whose cause is not identified: nothing to propose.
type Replay struct {
	Rank    int            `json:"rank"`
	Rules   []ReplayRule   `json:"rules"`
	Family  int            `json:"family"`
	Changes []ReplayChange `json:"changes"`
}

var digitsRun = regexp.MustCompile(`[0-9]+`)

// familyOf is a doubt's cause without its numbers: two doubts of a family
// say the same thing about the same place, whatever they counted.
func familyOf(d capture.Doubt) string {
	return d.Field + "|" + digitsRun.ReplaceAllString(d.Reason, "#")
}

// ProposeReplay is the replay of a correction of the entry of the given
// rank, before it is written: corrected is the person's position, compared
// with what the entry holds. An empty Replay (no rule) when no field the
// correction changed is a doubt over a kept mark.
func ProposeReplay(r *Releve, rank int, corrected string) (Replay, error) {
	at := slices.IndexFunc(r.Entries, func(e Entry) bool { return e.Rank == rank })
	if at < 0 {
		return Replay{}, fmt.Errorf("%w: rank %d", ErrNoEntry, rank)
	}
	corrected = strings.TrimPrefix(strings.TrimSpace(corrected), "XGID=")
	if _, err := ParsePosition(corrected); err != nil {
		return Replay{}, fmt.Errorf("%w: rank %d: %w", ErrInvalid, rank, err)
	}
	e := r.Entries[at]
	out := Replay{Rank: rank, Rules: []ReplayRule{}, Changes: []ReplayChange{}}
	read, ok1 := splitXGID(e.Position)
	want, ok2 := splitXGID(corrected)
	if !ok1 || !ok2 {
		return out, nil
	}
	for _, d := range e.Doubts {
		if d.Shape == "" {
			continue
		}
		switch d.Field {
		case "point":
			p := d.Point
			if p < 1 || p > 24 {
				continue
			}
			a, b := read.board[p], want.board[p]
			// The figure is the stack's own height: the person kept its
			// colour and changed its count.
			if a == '-' || b == '-' || isUpper(a) != isUpper(b) || a == b {
				continue
			}
			out.Rules = appendRule(out.Rules, ReplayRule{Field: d.Field, Reason: d.Reason, Shape: d.Shape, Value: strconv.Itoa(height(b))})
		case "cube":
			if read.ctx[0] == want.ctx[0] && read.ctx[1] == want.ctx[1] {
				continue
			}
			out.Rules = appendRule(out.Rules, ReplayRule{Field: d.Field, Reason: d.Reason, Shape: d.Shape, Value: want.ctx[0] + ":" + want.ctx[1]})
		}
	}
	if len(out.Rules) == 0 {
		return out, nil
	}
	for _, f := range r.Entries {
		if f.Rank == rank {
			continue
		}
		x, ok := splitXGID(f.Position)
		if !ok {
			continue
		}
		var fields []string
		member := false
		for _, rule := range out.Rules {
			for _, d := range f.Doubts {
				if familyOf(d) != familyOf(capture.Doubt{Field: rule.Field, Reason: rule.Reason}) || !structure.SameShape(d.Shape, rule.Shape) {
					continue
				}
				member = true
				if f.Verified || f.Sampled || f.Rejected {
					continue
				}
				if field, ok := x.apply(rule, d); ok {
					fields = append(fields, field)
				}
			}
		}
		if member {
			out.Family++
		}
		if len(fields) > 0 {
			out.Changes = append(out.Changes, ReplayChange{Rank: f.Rank, From: f.Position, To: x.String(), Fields: fields})
		}
	}
	return out, nil
}

func appendRule(rs []ReplayRule, r ReplayRule) []ReplayRule {
	if slices.Contains(rs, r) {
		return rs
	}
	return append(rs, r)
}

// ApplyReplay writes the changes of a replay, all of them or none: each
// entry must still hold its From position and no verdict. The entries keep
// their doubts and certainties, so none becomes sure or verified; one whose
// context leaves the document's defaults has it to verify. Undo applies the
// changes inverted (InvertReplay).
func ApplyReplay(r *Releve, changes []ReplayChange) error {
	at := make(map[int]int, len(r.Entries))
	for i, e := range r.Entries {
		at[e.Rank] = i
	}
	old := slices.Clone(r.Entries)
	for _, c := range changes {
		i, ok := at[c.Rank]
		if !ok {
			r.Entries = old
			return fmt.Errorf("%w: rank %d", ErrNoEntry, c.Rank)
		}
		e := r.Entries[i]
		if e.Position != strings.TrimPrefix(c.From, "XGID=") || e.Verified || e.Sampled || e.Rejected {
			r.Entries = old
			return fmt.Errorf("%w: rank %d changed since the replay was proposed", ErrInvalid, c.Rank)
		}
		to := strings.TrimPrefix(strings.TrimSpace(c.To), "XGID=")
		if _, err := ParsePosition(to); err != nil {
			r.Entries = old
			return fmt.Errorf("%w: rank %d: %w", ErrInvalid, c.Rank, err)
		}
		e.Position = to
		if r.Version >= 2 && e.Context == ContextDefault && (r.Document.Defaults == nil || !r.Document.Defaults.CoversEntry(e)) {
			e.Context = ContextToVerify
		}
		r.Entries[i] = e
	}
	if err := r.Validate(); err != nil {
		r.Entries = old
		return err
	}
	return nil
}

// InvertReplay is the changes that undo a replay's: each entry back from
// To to From. An entry whose context the replay moved to verify keeps it so,
// which only asks a person for one more look.
func InvertReplay(changes []ReplayChange) []ReplayChange {
	out := make([]ReplayChange, len(changes))
	for i, c := range changes {
		out[i] = ReplayChange{Rank: c.Rank, From: c.To, To: c.From, Fields: c.Fields}
	}
	return out
}

// xgid is a position cut into its board's 26 characters and its context's
// fields.
type xgid struct {
	board []byte
	ctx   []string
}

func splitXGID(s string) (xgid, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "XGID=")
	b, c, ok := strings.Cut(s, ":")
	if !ok || len(b) != 26 {
		return xgid{}, false
	}
	ctx := strings.Split(c, ":")
	if len(ctx) < 2 {
		return xgid{}, false
	}
	return xgid{board: []byte(b), ctx: ctx}, true
}

func (x xgid) String() string { return string(x.board) + ":" + strings.Join(x.ctx, ":") }

func isUpper(c byte) bool { return c >= 'A' && c <= 'Z' }

// height is the checkers an XGID board character counts.
func height(c byte) int {
	switch {
	case c >= 'A' && c <= 'Z':
		return int(c-'A') + 1
	case c >= 'a' && c <= 'z':
		return int(c-'a') + 1
	}
	return 0
}

// apply rereads the field a rule is about on the doubt d of this position,
// in place: the name of the field changed, false when it is left as it is.
// A figure never stands for fewer checkers than its stack draws, nor for a
// side of more than fifteen.
func (x *xgid) apply(rule ReplayRule, d capture.Doubt) (string, bool) {
	switch rule.Field {
	case "point":
		p := d.Point
		if p < 1 || p > 24 || x.board[p] == '-' {
			return "", false
		}
		h, err := strconv.Atoi(rule.Value)
		cur := x.board[p]
		if err != nil || h <= height(cur) || h > 15 {
			return "", false
		}
		total := 0
		for _, c := range x.board {
			if c != '-' && isUpper(c) == isUpper(cur) {
				total += height(c)
			}
		}
		if total-height(cur)+h > 15 {
			return "", false
		}
		base := byte('a')
		if isUpper(cur) {
			base = 'A'
		}
		x.board[p] = base + byte(h-1)
		return "point " + strconv.Itoa(p), true
	case "cube":
		v, o, ok := strings.Cut(rule.Value, ":")
		if !ok || (x.ctx[0] == v && x.ctx[1] == o) {
			return "", false
		}
		x.ctx[0], x.ctx[1] = v, o
		return "cube", true
	}
	return "", false
}
