package document

import (
	"fmt"
	"slices"
	"strings"
)

// ContextPatch names the context fields a person sets on several entries at
// once, in the spelling of an XGID; an empty field is left as each entry
// has it. A book's chapter played at one score, a run of diagrams whose
// cube the reader misread: one gesture corrects them all.
type ContextPatch struct {
	// Dice are the two dice, "00" for none ("63").
	Dice string `json:"dice,omitempty"`
	// Cube is the cube's value as a power of two and its owner: 1 the
	// bottom player, -1 the top one, 0 centred ("1:-1": 2, top).
	Cube string `json:"cube,omitempty"`
	// Turn is the player on roll: 1 the bottom player, -1 the top one.
	Turn string `json:"turn,omitempty"`
	// Score is the bottom player's score, the top player's, the Crawford
	// flag and the match length, 0 for money play ("2:0:1:5").
	Score string `json:"score,omitempty"`
}

// Empty reports whether the patch sets no field.
func (p ContextPatch) Empty() bool {
	return p.Dice == "" && p.Cube == "" && p.Turn == "" && p.Score == ""
}

// PatchPosition sets the patch's fields on an XGID and returns it without
// its prefix; the result must be a legal position.
func PatchPosition(xgid string, p ContextPatch) (string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(xgid), "XGID=")
	f := strings.Split(s, ":")
	if len(f) < 10 {
		return "", fmt.Errorf("%w: %q has no context to patch", ErrInvalid, xgid)
	}
	set := func(at int, value string, n int) error {
		if value == "" {
			return nil
		}
		v := strings.Split(value, ":")
		if len(v) != n {
			return fmt.Errorf("%w: %q has not %d fields", ErrInvalid, value, n)
		}
		copy(f[at:at+n], v)
		return nil
	}
	for _, s := range []struct {
		at    int
		value string
		n     int
	}{{1, p.Cube, 2}, {3, p.Turn, 1}, {4, p.Dice, 1}, {5, p.Score, 4}} {
		if err := set(s.at, s.value, s.n); err != nil {
			return "", err
		}
	}
	out := strings.Join(f, ":")
	if _, err := ParsePosition(out); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return out, nil
}

// SetContext sets the patch's fields on the entries of the given ranks, all
// of them or none. Verified, each becomes verified with its patched
// position, as SetVerdicts records a correction. Otherwise the patch
// corrects the reading only: an entry a person already judged keeps its
// verdict and its position, one without a position is left as it is, and
// the others stay to verify. It returns the ranks it changed.
func SetContext(r *Releve, ranks []int, p ContextPatch, verified bool) ([]int, error) {
	if p.Empty() {
		return nil, fmt.Errorf("%w: no context field to set", ErrInvalid)
	}
	at := make(map[int]int, len(r.Entries))
	for i, e := range r.Entries {
		at[e.Rank] = i
	}
	var verdicts []EntryVerdict
	var changed []int
	old := slices.Clone(r.Entries)
	for _, k := range ranks {
		i, ok := at[k]
		if !ok {
			r.Entries = old
			return nil, fmt.Errorf("%w: rank %d", ErrNoEntry, k)
		}
		e := r.Entries[i]
		if e.Position == "" || (!verified && (e.Verified || e.Sampled || e.Rejected)) {
			continue
		}
		to, err := PatchPosition(e.Position, p)
		if err != nil {
			r.Entries = old
			return nil, fmt.Errorf("rank %d: %w", k, err)
		}
		changed = append(changed, k)
		if verified {
			verdicts = append(verdicts, EntryVerdict{Rank: k, Verdict: VerdictVerified, Position: to})
			continue
		}
		if e.RollRead && rollOf(positionContext(to)) != rollOf(positionContext(e.Position)) {
			e.RollRead = false
		}
		e.Position = to
		if r.Version >= 2 && e.Context == ContextDefault && (r.Document.Defaults == nil || !r.Document.Defaults.CoversEntry(e)) {
			e.Context = ContextToVerify
		}
		r.Entries[i] = e
	}
	if verified {
		if err := SetVerdicts(r, verdicts); err != nil {
			return nil, err
		}
		return changed, nil
	}
	if err := r.Validate(); err != nil {
		r.Entries = old
		return nil, err
	}
	return changed, nil
}

// RanksOnPages lists the ranks of the entries whose diagram sits on a page
// from first to last, both included.
func RanksOnPages(r *Releve, first, last int) []int {
	var out []int
	for _, e := range r.Entries {
		if e.Page >= first && e.Page <= last {
			out = append(out, e.Rank)
		}
	}
	return out
}
