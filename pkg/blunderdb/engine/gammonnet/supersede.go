package gammonnet

import "github.com/kevung/blunderdb/pkg/blunderdb/domain"

// SupersedeEntries is what a gammonNet verdict writes over existing, by the
// rule every engine's verdict is written by (engine.Identity.Supersede).
func SupersedeEntries(existing *domain.PositionAnalysis, verdict domain.PositionAnalysis) domain.PositionAnalysis {
	return Identity.Supersede(existing, verdict)
}
