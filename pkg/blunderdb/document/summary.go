package document

import "github.com/kevung/blunderdb/pkg/blunderdb/engine"

// Summary is what a check of a Relevé reports, without a database.
type Summary struct {
	Title     string `json:"title"`
	Entries   int    `json:"entries"`
	Sure      int    `json:"sure"`
	ToVerify  int    `json:"toVerify"`
	Uncertain int    `json:"uncertain"`
	// CheckersConfirmed counts the entries to verify whose checkers the
	// printed pips confirmed, their context alone left to verify.
	CheckersConfirmed int `json:"checkersConfirmed"`
	// Complete counts the entries an import accepts as a whole on request:
	// fifteen checkers a side read with no doubt, the context and the
	// direction of play certified.
	Complete int `json:"complete"`
	// CompleteDirectionUnconfirmed counts the complete entries, context
	// certified, held back by a direction of play assumed and not confirmed.
	CompleteDirectionUnconfirmed int `json:"completeDirectionUnconfirmed"`
	// ContextRead, ContextDefault and ContextToVerify count the entries by
	// how their context is known (uncertain ones apart).
	ContextRead     int `json:"contextRead"`
	ContextDefault  int `json:"contextDefault"`
	ContextToVerify int `json:"contextToVerify"`
	// Defaults is the document's default context, nil when it has none.
	Defaults *Defaults `json:"defaults,omitempty"`
	Verified int       `json:"verified"`
	// Sampled counts the entries validated by sample, Rejected those a
	// person rejected: neither is counted as verified.
	Sampled  int `json:"sampled"`
	Rejected int `json:"rejected"`
	// Unverified lists the ranks that refuse an import unless it is forced;
	// UnverifiedComplete those that still refuse it with complete entries
	// accepted.
	Unverified         []int `json:"unverified"`
	UnverifiedComplete []int `json:"unverifiedComplete"`
	// Fallback lists the ranks an import accepts under their fallback
	// context rather than refuse (ImportOptions.Fallback); FallbackComplete
	// those it accepts so with complete entries accepted as well.
	Fallback         []int `json:"fallback"`
	FallbackComplete []int `json:"fallbackComplete"`
	// Positions counts the distinct positions, by the Zobrist hash the
	// library identifies them with; Repeated the entries showing one again.
	Positions int `json:"positions"`
	Repeated  int `json:"repeated"`
	// Partial is set when the reading stopped before the last page.
	Partial *Partial `json:"partial,omitempty"`
}

// Summarize counts a valid Relevé's entries.
func Summarize(r *Releve) Summary {
	r = r.Upgrade()
	s := Summary{Title: r.Document.Title, Entries: len(r.Entries), Defaults: r.Document.Defaults, Partial: r.Document.Partial,
		Unverified: Unverified(r, false), UnverifiedComplete: Unverified(r, true),
		Fallback: FallbackRanks(r, false), FallbackComplete: FallbackRanks(r, true)}
	seen := map[uint64]bool{}
	for _, e := range r.Entries {
		switch r.StateOf(e) {
		case Sure:
			s.Sure++
		case ToVerify:
			s.ToVerify++
			if r.CheckersConfirmed(e) {
				s.CheckersConfirmed++
			}
			if r.CompleteCertified(e) {
				s.Complete++
			} else if e.Complete && !e.Verified && r.ContextCertified(e) && !r.DirectionCertified(e) {
				s.CompleteDirectionUnconfirmed++
			}
		case Uncertain:
			s.Uncertain++
		}
		switch e.Context {
		case ContextRead:
			s.ContextRead++
		case ContextDefault:
			s.ContextDefault++
		case ContextToVerify:
			s.ContextToVerify++
		}
		switch {
		case e.Verified:
			s.Verified++
		case e.Sampled:
			s.Sampled++
		case e.Rejected:
			s.Rejected++
		}
		pos, err := ParsePosition(e.Position)
		if err != nil || e.Rejected {
			continue
		}
		h := engine.ZobristHash(&pos)
		if seen[h] {
			s.Repeated++
		} else {
			seen[h] = true
		}
	}
	s.Positions = len(seen)
	return s
}
