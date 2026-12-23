package analyst

import (
	"fmt"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// Choice is an engine as a user names it: on the command line, in a request
// body or in a setting of the desktop. A nil or empty field was not given.
type Choice struct {
	// Engine is an engine's name, in any case; "" is the default engine.
	Engine string
	// Level is one of the engine's levels, in any case, or the depth it is
	// shown as ("2-ply" for Grebe's Smart).
	Level string
	// Ply is the depth of an engine whose levels are plies, in place of Level.
	Ply *int
	// PruneK is the pruning width of an engine that prunes.
	PruneK *int
	// Candidates bounds the checker plays, as Settings.Candidates.
	Candidates int
	// Batch: the choice is for analyses to store, not for the screen. An
	// engine given no level then runs at its strongest, not its fastest.
	Batch bool
}

// Choose is the settings c asks for, the one reading of a user's choice every
// mode makes. ply and pruneK are what the caller runs gammonNet at when c says
// nothing; another engine runs at its fastest level by default, at
// its strongest for a batch. What the
// chosen engine lacks is an error: a level it does not have, a number of plies
// or a pruning width where it has none.
func (c Choice) Choose(ply, pruneK int) (Settings, error) {
	e, ok := engineNamed(c.Engine)
	if !ok {
		return Settings{}, unknownEngine(c.Engine)
	}
	name := e.Identity().Name
	level := ""
	if c.Level != "" {
		if c.Ply != nil {
			return Settings{}, fmt.Errorf("give a level or a number of plies, not both")
		}
		for _, l := range e.Levels() {
			if strings.EqualFold(l.Name, c.Level) || strings.EqualFold(domain.AnalysisDepthText(l.Depth), c.Level) {
				level = l.Name
			}
		}
		if level == "" {
			// An engine may answer with the nearest level it has: what runs
			// must be what was asked.
			l, ok := e.Level(c.Level)
			if !ok || !strings.EqualFold(l.Name, c.Level) {
				return Settings{}, noLevel(e, c.Level)
			}
			level = l.Name
		}
	}
	if c.PruneK != nil {
		pruneK = *c.PruneK
	}
	if _, plies := e.(gammonNet); plies {
		if c.Ply != nil {
			ply = *c.Ply
		}
		s := AtPly(ply, pruneK, c.Candidates)
		if level != "" {
			s.Level = level
		}
		return s, nil
	}
	if c.Ply != nil {
		return Settings{}, fmt.Errorf("%s has no number of plies; its levels: %s", name, levelNames(e))
	}
	if c.PruneK != nil && !e.Capabilities().Pruning {
		return Settings{}, fmt.Errorf("%s has no pruning width", name)
	}
	if level == "" {
		levels := e.Levels()
		level = levels[0].Name
		if c.Batch {
			level = levels[len(levels)-1].Name
		}
	}
	s := Settings{Engine: name, Level: level, Candidates: c.Candidates}
	if e.Capabilities().Pruning {
		s.PruneK = pruneK
	}
	return s, nil
}

func engineNamed(name string) (Engine, bool) {
	for _, e := range Engines() {
		if name == "" || strings.EqualFold(e.Identity().Name, name) {
			return e, true
		}
	}
	return nil, false
}

func unknownEngine(name string) error {
	return fmt.Errorf("unknown analysis engine %q; this build has %s", name, strings.Join(EngineNames(), ", "))
}

func noLevel(e Engine, name string) error {
	return fmt.Errorf("%s has no level %q; its levels: %s", e.Identity().Name, name, levelNames(e))
}

func levelNames(e Engine) string {
	var names []string
	for _, l := range e.Levels() {
		names = append(names, l.Text())
	}
	return strings.Join(names, ", ")
}

// EngineNames lists the names of Engines, in its order.
func EngineNames() []string {
	var names []string
	for _, e := range Engines() {
		names = append(names, e.Identity().Name)
	}
	return names
}
