package analyst

import (
	"slices"
	"sync"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine"
)

// registry holds the engines of this build, the default one first.
var registry = struct {
	sync.RWMutex
	engines []Engine
}{engines: []Engine{grebeEngine{}, gammonNet{}}}

// Default is the engine a caller that names none gets: the registry's order is
// its one definition. It is not what gammonNet alone does (AtPly), nor whom an
// unlabelled entry is by (Author).
func Default() Engine { return Engines()[0] }

// Engines lists the engines of this build, the default one first.
func Engines() []Engine {
	registry.RLock()
	defer registry.RUnlock()
	return slices.Clone(registry.engines)
}

// ByName is the engine called name; "" is the default one.
func ByName(name string) (Engine, bool) {
	for _, e := range Engines() {
		if name == "" || e.Identity().Name == name {
			return e, true
		}
	}
	return nil, false
}

// Register adds an engine behind those already there and returns what takes it
// out again. The engines of the build are listed in the registry itself; this
// is how a test plugs one in. Two engines under one name would share their
// stored entries: it panics.
func Register(e Engine) (unregister func()) {
	name := e.Identity().Name
	if _, taken := ByName(name); taken || name == "" {
		panic("analyst: engine name empty or already registered: " + name)
	}
	registry.Lock()
	defer registry.Unlock()
	registry.engines = append(registry.engines, e)
	return func() {
		registry.Lock()
		defer registry.Unlock()
		registry.engines = slices.DeleteFunc(registry.engines, func(r Engine) bool { return r.Identity().Name == name })
	}
}

// Author is the engine that wrote verdict, read from its label; gammonNet when
// the label is nobody's here, whatever the default engine is: entries were
// stored before a label told engines apart, and theirs must not change hands.
func Author(verdict *domain.PositionAnalysis) Engine {
	label, _, _ := engine.AnalysisProvenance(verdict)
	return AuthorOf(label)
}

// AuthorOf is Author read from the label alone.
func AuthorOf(label string) Engine {
	for _, e := range Engines() {
		if e.Identity().Owns(label) {
			return e
		}
	}
	return gammonNet{}
}
