package gui

import (
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
)

// AnalysisEngine is an engine of this build as the screen offers it.
type AnalysisEngine struct {
	// Name is analyst.Settings.Engine; Version the label its verdicts carry.
	Name    string          `json:"name"`
	Version string          `json:"version"`
	Levels  []AnalysisLevel `json:"levels"`
	// Beavers, MET and Pruning are its analyst.Capabilities: what the screen
	// disables when false.
	Beavers bool `json:"beavers"`
	MET     bool `json:"met"`
	Pruning bool `json:"pruning"`
}

// AnalysisLevel is one level of an engine, the fastest listed first.
type AnalysisLevel struct {
	// Name is analyst.Settings.Level.
	Name string `json:"name"`
	// Instant: cheap enough to answer a gesture without a cancellation.
	Instant bool `json:"instant"`
}

// AnalysisEngines lists the engines a user may choose, the default one first.
func (a *App) AnalysisEngines() []AnalysisEngine {
	var out []AnalysisEngine
	for _, e := range analyst.Engines() {
		c := e.Capabilities()
		eng := AnalysisEngine{
			Name: e.Identity().Name, Version: e.Identity().Version,
			Beavers: c.Beavers, MET: c.MET, Pruning: c.Pruning,
		}
		for _, l := range e.Levels() {
			eng.Levels = append(eng.Levels, AnalysisLevel{Name: l.Name, Instant: l.Instant})
		}
		out = append(out, eng)
	}
	return out
}

// chosenSettings reads settings as the frontend sends them: an empty engine or
// level is the default one, that of a batch or of the screen, and the default
// engine sent back as unchosen stays so. The pruning width is a setting of its
// own, always sent, so an engine that has none runs without it.
func chosenSettings(settings analyst.Settings, batch bool) (analyst.Settings, error) {
	if settings.Unchosen {
		settings.Engine = ""
	}
	return analyst.Choice{Engine: settings.Engine, Level: settings.Level, Candidates: settings.Candidates, Batch: batch}.
		Choose(gammonnet.DefaultPly, settings.PruneK)
}
