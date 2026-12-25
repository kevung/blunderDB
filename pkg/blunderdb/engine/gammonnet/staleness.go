package gammonnet

import (
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// Identity is what tells gammonNet's stored entries from another engine's.
var Identity = engine.Identity{Name: engine.GammonNet, Version: EngineVersion}

// EngineLabelPrefix opens every label gammonNet writes, whatever the tag.
const EngineLabelPrefix = "gammonNet "

// IsStaleAnalysis reports whether a is entirely gammonNet's own and outdated
// at targetDepth, the exact DepthLabel string (engine.Identity.IsStale).
func IsStaleAnalysis(a *domain.PositionAnalysis, targetDepth string) bool {
	return Identity.IsStale(a, targetDepth)
}

// IsOurAnalysis reports whether every entry of a was written by gammonNet,
// whatever version (engine.Identity.OwnsAnalysis).
func IsOurAnalysis(a *domain.PositionAnalysis) bool { return Identity.OwnsAnalysis(a) }
