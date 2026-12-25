package analyst

import (
	"fmt"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// Choice is an engine as a user names it: on the command line, in a request
// body or in a setting of the desktop. A nil or empty field was not given.
type Choice struct {
	// Engine is an engine's name, in any case. "" is the default engine, which
	// no one then chose (Settings.Unchosen), unless Level is one only another
	// engine has. A retired engine is refused by name.
	Engine string
	// Level is one of the engine's levels, in any case, or the depth it is
	// shown as ("2-ply" for Grebe's Smart).
	Level string
	// Ply is the depth of a level, in place of Level: 2 for Grebe's Smart.
	Ply *int
	// PruneK is the pruning width of an engine that prunes.
	PruneK *int
	// Candidates bounds the checker plays, as Settings.Candidates.
	Candidates int
	// Batch: the choice is for analyses to store, not for the screen. An
	// engine given no level then runs at its strongest, not its fastest, and
	// InstantLevel is refused.
	Batch bool
}

// Choose is the settings c asks for, the one reading of a user's choice every
// mode makes. An engine given no level runs at its fastest one, at its strongest
// for a batch. What the engine lacks is an error naming what it has: a level, a
// number of plies, a pruning width.
func (c Choice) Choose() (Settings, error) {
	e, ok := c.engine()
	if !ok {
		return Settings{}, unknownEngine(c.Engine)
	}
	name := e.Identity().Name
	asked := c.Level
	if c.Ply != nil {
		if asked != "" {
			return Settings{}, fmt.Errorf("give a level or a number of plies, not both")
		}
		asked = fmt.Sprintf("%d-ply", *c.Ply)
	}
	if c.PruneK != nil && *c.PruneK != 0 && !e.Capabilities().Pruning {
		return Settings{}, fmt.Errorf("%s has no pruning width; its levels: %s", name, levelNames(e))
	}
	levels := e.Levels()
	level := levels[0].Name
	if c.Batch {
		level = levels[len(levels)-1].Name
	}
	if asked != "" {
		if level, ok = levelNamed(e, asked); !ok || (c.Batch && level == InstantLevel) {
			return Settings{}, noLevel(e, asked)
		}
	}
	s := Settings{Engine: name, Level: level, Candidates: c.Candidates, Unchosen: c.Engine == ""}
	if c.PruneK != nil {
		s.PruneK = *c.PruneK
	}
	return s, nil
}

// engine is the engine c asks for; false when it names one this build lacks.
func (c Choice) engine() (Engine, bool) {
	switch {
	case c.Engine != "":
		for _, e := range Engines() {
			if strings.EqualFold(e.Identity().Name, c.Engine) {
				return e, true
			}
		}
		return nil, false
	case c.Level != "":
		for _, e := range Engines() {
			if _, ok := levelNamed(e, c.Level); ok {
				return e, true
			}
		}
	}
	return Default(), true
}

// levelNamed is the name of e's level a user calls name, or whose depth he does.
func levelNamed(e Engine, name string) (string, bool) {
	levels := e.Levels()
	if l, ok := e.Level(InstantLevel); ok {
		levels = append(levels, l)
	}
	for _, l := range levels {
		if strings.EqualFold(l.Name, name) || strings.EqualFold(domain.AnalysisDepthText(l.Depth), name) {
			return l.Name, true
		}
	}
	return "", false
}

func unknownEngine(name string) error {
	if e, ok := retiredNamed(name); ok {
		return fmt.Errorf("%s analyses no more: its analyses stay in the library, and %s makes the new ones", e.Identity().Name, Default().Identity().Name)
	}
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
