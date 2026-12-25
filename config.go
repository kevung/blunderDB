package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/adrg/xdg"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/race"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/reach"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/rollout"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// The config is JSON under both names; legacyConfigFilePath is read only
// until LoadConfig has migrated it to configFilePath.
const (
	configFilePath       = "blunderDB/config.json"
	legacyConfigFilePath = "blunderDB/config.yaml"
)

// currentConfigVersion is bumped only when a field is renamed or reshaped
// (an added field needs no migration).
const currentConfigVersion = 1

type StatsFilterPersisted struct {
	PlayerName    string  `json:"player_name"`
	TournamentIDs []int64 `json:"tournament_ids"`
	DateFrom      string  `json:"date_from"`
	DateTo        string  `json:"date_to"`
	DecisionType  *int    `json:"decision_type"` // nil = all (-1), 0 = checker only, 1 = cube only
	MatchLength   []int   `json:"match_length"`
	Metric        string  `json:"metric"` // "pr" | "mwc"
	// The provenance filter: the engine the decisions were analysed with
	// ("" = any) and the minimum analysis depth (0 = any).
	AnalysisEngine   string `json:"analysis_engine"`
	MinAnalysisDepth int    `json:"min_analysis_depth"`
}

// BoardColors holds the user-customisable board palette; empty fields fall
// back to DefaultBoardColors().
type BoardColors struct {
	Background string `json:"background"` // board background fill
	Border     string `json:"border"`     // board border / point & piece stroke
	Point1     string `json:"point1"`     // light points (triangle fill 1)
	Point2     string `json:"point2"`     // dark points (triangle fill 2)
	Checker1   string `json:"checker1"`   // player 1 checkers
	Checker2   string `json:"checker2"`   // player 2 checkers
	Dice       string `json:"dice"`       // dice face fill
	DiceDot    string `json:"diceDot"`    // dice pip colour
	Cube       string `json:"cube"`       // doubling cube face fill

	// The two keys below are derived by the front end from Background and Border
	// when absent, so they stay empty here: a palette saved before they existed
	// must not be completed with a value of its own.
	Bar     string `json:"bar,omitempty"`     // bar fill
	Outline string `json:"outline,omitempty"` // checker outline

	// Set lists the keys the user chose in the Colours tab; every other key
	// follows the theme. Nil in a config written before it existed: the front
	// end then sorts the saved palette itself. Kept without omitempty so that
	// an empty list (no setting) is told apart from that absence. An older
	// reader ignores it and renders the palette fields, which hold the board
	// last shown.
	Set []string `json:"set"`
}

// DefaultBoardColors returns Board.svelte's built-in palette.
func DefaultBoardColors() BoardColors {
	return BoardColors{
		Background: "#f0f0f0",
		Border:     "#333333",
		Point1:     "#d9d9d9",
		Point2:     "#a6a6a6",
		Checker1:   "#333333",
		Checker2:   "#ffffff",
		Dice:       "#ffffff",
		DiceDot:    "#000000",
		Cube:       "#ffffff",
	}
}

// withDefaults fills any empty field with its default, so partial or missing
// persisted colours never render as blank.
func (bc BoardColors) withDefaults() BoardColors {
	d := DefaultBoardColors()
	if bc.Background == "" {
		bc.Background = d.Background
	}
	if bc.Border == "" {
		bc.Border = d.Border
	}
	if bc.Point1 == "" {
		bc.Point1 = d.Point1
	}
	if bc.Point2 == "" {
		bc.Point2 = d.Point2
	}
	if bc.Checker1 == "" {
		bc.Checker1 = d.Checker1
	}
	if bc.Checker2 == "" {
		bc.Checker2 = d.Checker2
	}
	if bc.Dice == "" {
		bc.Dice = d.Dice
	}
	if bc.DiceDot == "" {
		bc.DiceDot = d.DiceDot
	}
	if bc.Cube == "" {
		bc.Cube = d.Cube
	}
	return bc
}

// UI scale bounds (percentage). The interface is rendered at UIScale% of its
// native size; 100 means no scaling.
const (
	MinUIScale     = 50
	MaxUIScale     = 200
	DefaultUIScale = 100
)

// Bounds for the `like` ranking preferences (ADR-0043).
const (
	// DefaultLikeLimit: a ranked list is browsed, not read at a glance.
	DefaultLikeLimit = 30
	// MaxLikeLimit: a ranking is a reading list, not an export.
	MaxLikeLimit = 500
)

// Panel position modes; "auto" follows the window aspect ratio (frontend-side).
const (
	PanelPositionBottom  = "bottom"
	PanelPositionSide    = "side"
	PanelPositionAuto    = "auto"
	DefaultPanelPosition = PanelPositionBottom

	// DefaultPageStep is how far PageUp / PageDown jump in the position list:
	// a count of positions, or a percentage of the list ("10%").
	DefaultPageStep = "100"
)

// Panel size in pixels: height in bottom mode, width in side mode. The
// defaults apply only until the user first drags the resize handle.
const (
	MinPanelHeight     = 80
	MaxPanelHeight     = 4000
	DefaultPanelHeight = 250
	// AnyTabPanelHeight keys, in PanelHeights, the height of the tabs that have none of their own.
	AnyTabPanelHeight = "*"

	MinPanelWidth     = 150
	MaxPanelWidth     = 4000
	DefaultPanelWidth = 420
)

// gammonNet settings (ADR-0011, ADR-0013). Display and analysis depths stay
// separate so a comfort setting never degrades what the batch persists.
const (
	MinGammonNetPly = 0
	// MaxTranscriptionPly bounds the transcription depth: the ranking has no
	// pruning, so deeper than 2-ply is no longer instant.
	MaxTranscriptionPly = 2
	MaxGammonNetPly     = gammonnet.MaxPly

	MinGammonNetPruneK = 1
	MaxGammonNetPruneK = 64

	MinGammonNetCandidates     = 1
	MaxGammonNetCandidates     = 50
	DefaultGammonNetCandidates = 10
)

// DefaultGammonNetPly and DefaultGammonNetPruneK are vars: they come from
// gammonnet's embedded canonical export (gammonnet.DefaultPly/DefaultPruneK).
var (
	DefaultGammonNetPly    = gammonnet.DefaultPly
	DefaultGammonNetPruneK = gammonnet.DefaultPruneK
)

type Config struct {
	// ConfigVersion is currentConfigVersion once loaded or saved; 0 on a
	// file that predates the field.
	ConfigVersion int `json:"config_version"`
	// applyCommentAuthor forwards « Votre nom » to the database wrapper; not
	// bound, not persisted.
	applyCommentAuthor func(string)
	WindowWidth        int                  `json:"window_width"`
	WindowHeight       int                  `json:"window_height"`
	LastDatabasePath   string               `json:"last_database_path"`
	StatsFilter        StatsFilterPersisted `json:"stats_filter,omitempty"`
	// RolloutChoice is the rollout setting the Analysis panel starts with.
	RolloutChoice RolloutChoice `json:"rollout_choice,omitempty"`
	Language      string        `json:"language,omitempty"`
	BoardColors   BoardColors   `json:"board_colors,omitempty"`
	UIScale       int           `json:"ui_scale,omitempty"`
	// LikeLimit is how many neighbours a `like` ranking returns;
	// LikeMaxDistance the most plays a neighbour stands from its target,
	// 0 = reach.DefaultOrder (ADR-0112).
	LikeLimit int `json:"like_limit,omitempty"`
	// CommentAuthor is « Votre nom »: it signs the comments written from the
	// desktop. Empty leaves them unsigned.
	CommentAuthor   string `json:"comment_author,omitempty"`
	LikeMaxDistance int    `json:"like_max_distance,omitempty"`
	PanelPosition   string `json:"panel_position,omitempty"`
	// PanelHeight is read once from a config written before heights were per tab, to seed
	// PanelHeights; it is never written back.
	PanelHeight int `json:"panel_height,omitempty"`
	PanelWidth  int `json:"panel_width,omitempty"`
	// PanelHeights is the bottom-mode height each tab last had, by tab id; a tab
	// absent from it uses the AnyTabPanelHeight entry if any, else the default height.
	PanelHeights map[string]int `json:"panel_heights,omitempty"`
	PageStep     string         `json:"page_step,omitempty"`
	// TabOrder is the user's order of TabbedPanel.svelte's tab ids; empty
	// means the built-in order, which the frontend owns.
	TabOrder []string `json:"tab_order,omitempty"`
	// DuelForm is the Duel tab's form as the frontend serialised it, remembered from one Duel
	// to the next; the backend keeps it opaque.
	DuelForm string `json:"duel_form,omitempty"`
	// DuelAnimation is how fast the Bot's checkers move on a Duel's board, one of
	// DuelAnimations; empty when never chosen, so that the frontend's default can follow the
	// system's reduced-motion preference. A board preference, not part of
	// the match: it lives here rather than in DuelForm.
	DuelAnimation string `json:"duel_animation,omitempty"`
	// DuelClickValidate lets a click on the board's background validate a finished move,
	// besides the dice. Off by default: a stray click must not play.
	DuelClickValidate bool `json:"duel_click_validate,omitempty"`
	// ArkIDDisplay is where the interface shows the ArkID notation: the bar above
	// the board and the labels of the main board's points.
	ArkIDDisplay ArkIDDisplay `json:"arkid_display,omitzero"`
	// HiddenTabs removes tab buttons only; their shortcuts still work.
	HiddenTabs []string `json:"hidden_tabs,omitempty"`
	// TableSorts is the sort each table last had, by the table's view id; the frontend
	// owns the ids and the column keys, and ignores a column it no longer has.
	TableSorts map[string]TableSort `json:"table_sorts,omitempty"`
	// BearoffTSPath is an optional user-supplied two-sided bearoff database
	// (.bd) widening the generated TS-06-06 (ADR-0009). Empty = none.
	BearoffTSPath string `json:"bearoff_ts_path,omitempty"`
	// BearoffRate is seconds per n³ (bearoffgen's cost model) measured on
	// one core of this machine, so time estimates are the user's own. 0
	// until a representative run has finished here.
	BearoffRate float64 `json:"bearoff_rate,omitempty"`
	// AnalysisRates is evaluations per second of a batch measured on this
	// machine, by engine, level and nature of position (analysisRatePrefix).
	AnalysisRates map[string]float64 `json:"analysis_rates,omitempty"`
	// BearoffCores is the core count the user last chose for a generation.
	// 0 = the default, every core but one.
	BearoffCores int `json:"bearoff_cores,omitempty"`
	// EpcChallenge persists the EPC panel's training mode ("défi"): results
	// are masked after each edit until the user clicks a zone to reveal it.
	EpcChallenge bool `json:"epc_challenge,omitempty"`
	// TrainingSeedSources is each Training exercise's last seed source
	// ("pool", "board", "library"; ADR-0041 rule 2). Per exercise because
	// they offer different sources; here, not in library metadata, because
	// it is a habit of the user, not a property of the file.
	TrainingSeedSources map[string]string `json:"training_seed_sources,omitempty"`
	// The engine that displays and the one that analyses, and their level.
	// Empty with a gammonNet depth below: gammonNet, chosen at that depth.
	// Empty without one: never chosen, the default engine (engineSettings).
	DisplayEngine       string `json:"display_engine,omitempty"`
	DisplayEngineLevel  string `json:"display_engine_level,omitempty"`
	AnalysisEngine      string `json:"analysis_engine,omitempty"`
	AnalysisEngineLevel string `json:"analysis_engine_level,omitempty"`
	// The depths are pointers because 0-ply is a valid choice: nil means
	// unset (canonical default), a non-nil zero means 0-ply chosen.
	GammonNetDisplayPly  *int `json:"gammonnet_display_ply,omitempty"`
	GammonNetAnalysisPly *int `json:"gammonnet_analysis_ply,omitempty"`
	// GammonNetTranscriptionPly is the depth of the plays ranked while
	// typing a match: 0-ply when unset, never above MaxTranscriptionPly.
	GammonNetTranscriptionPly *int `json:"gammonnet_transcription_ply,omitempty"`
	GammonNetPruneK           int  `json:"gammonnet_prune_k,omitempty"`
	GammonNetCandidates       int  `json:"gammonnet_candidates,omitempty"`
	GammonNetAutoAnalyze      bool `json:"gammonnet_auto_analyze,omitempty"`
	// MapMatchLength is the match length the score map and the cube matrix
	// open on; 0 means DefaultMapMatchLength.
	MapMatchLength int `json:"map_match_length,omitempty"`
	// CheckForUpdates opts into gui.App.CheckForUpdate at startup. Off by
	// default (no unasked network call); forced off on a package-managed
	// install (gui.isPackageManaged), whose package manager owns updates.
	CheckForUpdates bool `json:"check_for_updates,omitempty"`
	// Theme is "system", "light", "cream", "sober", "dark", "night", "mono",
	// "contrast" or "print"; empty means system. "light" and "dark" keep the
	// ids persisted before the themes were renamed Référence and Graphite.
	// The palettes live in frontend utils/themes.js only.
	Theme string `json:"theme,omitempty"`
	// ImageExport is the palette of an exported board image: "screen" (the
	// theme shown, the default) or "light" (the light theme whatever is shown).
	ImageExport string `json:"image_export,omitempty"`
	// PasteOrientation is where a position pasted from XG draws its player
	// on roll: "source" (as XG drew it, the default) or "mover_bottom".
	PasteOrientation string `json:"paste_orientation,omitempty"`

	// Watched folder: files appearing in it are imported while blunderDB
	// runs. Off by default. An interval of 0 means watch.DefaultInterval;
	// watch.ClampInterval owns the bounds.
	WatchFolder                bool   `json:"watch_folder,omitempty"`
	WatchFolderPath            string `json:"watch_folder_path,omitempty"`
	WatchFolderIntervalSeconds int    `json:"watch_folder_interval_seconds,omitempty"`

	// The MCP server the GUI serves on localhost, and the in-app assistant
	// that is a client of its tools: both off by default (ADR-0059, ADR-0064).
	// The API key is never here: it lives in the system keyring.
	MCPHost          bool   `json:"mcp_host,omitempty"`
	MCPPort          int    `json:"mcp_port,omitempty"`
	MCPWrite         bool   `json:"mcp_write,omitempty"`
	Assistant        bool   `json:"assistant,omitempty"`
	AssistantPreset  string `json:"assistant_preset,omitempty"`
	AssistantBaseURL string `json:"assistant_base_url,omitempty"`
	AssistantModel   string `json:"assistant_model,omitempty"`
	// AssistantWrite lets the assistant propose changes, each confirmed by
	// the user; apart from MCPWrite, where no one confirms.
	AssistantWrite bool `json:"assistant_write,omitempty"`
	// AssistantRemoteAck is the remote address whose privacy warning the user
	// accepted; another address asks again.
	AssistantRemoteAck string `json:"assistant_remote_ack,omitempty"`

	// The remote library the open one is kept level with (package
	// syncremote): its address and whether to sync at startup. The token is
	// never here: it lives in the system keyring.
	SyncServer string `json:"sync_server,omitempty"`
	SyncAuto   bool   `json:"sync_auto,omitempty"`
}

// clampUIScale clamps scale to the supported range, 0 meaning the default.
func clampUIScale(scale int) int {
	if scale == 0 {
		return DefaultUIScale
	}
	if scale < MinUIScale {
		return MinUIScale
	}
	if scale > MaxUIScale {
		return MaxUIScale
	}
	return scale
}

// PageSteps are the page sizes offered in the settings; the frontend's
// PAGE_STEPS (stores/uiStore.js) lists the same values.
var PageSteps = []string{"10", "50", "100", "500", "1000", "10%"}

// DuelAnimations are the Bot's replay speeds offered in the settings; the frontend's
// ANIMATION_SPEEDS (duelFlight.js) mirrors this list.
var DuelAnimations = []string{"off", "fast", "normal", "slow"}

// ArkIDDisplay is how the interface shows the ArkID notation. Every field is one
// of its offered values; an empty or unknown one reads as the first, which leaves
// the interface as it is without the notation.
type ArkIDDisplay struct {
	// Bar shows the position's ArkID in the bar above the board: "never" or "always".
	Bar string `json:"bar,omitempty"`
	// Form is the spelling shown there: "compact" or "expanded".
	Form string `json:"form,omitempty"`
	// Labels names the main board's points: "numbers", "letters" or "both".
	Labels string `json:"labels,omitempty"`
}

// ArkIDBars, ArkIDForms and BoardLabels are the offered values, default first;
// the frontend's copy lives in stores/arkidStore.js.
var (
	ArkIDBars   = []string{"never", "always"}
	ArkIDForms  = []string{"compact", "expanded"}
	BoardLabels = []string{"numbers", "letters", "both"}
)

func sanitizeArkIDDisplay(d ArkIDDisplay) ArkIDDisplay {
	pick := func(offered []string, v string) string {
		if slices.Contains(offered, v) {
			return v
		}
		return offered[0]
	}
	return ArkIDDisplay{Bar: pick(ArkIDBars, d.Bar), Form: pick(ArkIDForms, d.Form), Labels: pick(BoardLabels, d.Labels)}
}

// sanitizeDuelAnimation maps an unknown speed to "", never chosen.
func sanitizeDuelAnimation(speed string) string {
	if slices.Contains(DuelAnimations, speed) {
		return speed
	}
	return ""
}

// sanitizePageStep maps an empty or unknown page step to the default.
func sanitizePageStep(step string) string {
	if slices.Contains(PageSteps, step) {
		return step
	}
	return DefaultPageStep
}

// sanitizePanelPosition maps an empty or unknown position to bottom.
func sanitizePanelPosition(pos string) string {
	switch pos {
	case PanelPositionBottom, PanelPositionSide, PanelPositionAuto:
		return pos
	default:
		return DefaultPanelPosition
	}
}

// clampPanelHeight clamps height to the supported range, 0 meaning the default.
func clampPanelHeight(height int) int {
	if height == 0 {
		return DefaultPanelHeight
	}
	if height < MinPanelHeight {
		return MinPanelHeight
	}
	if height > MaxPanelHeight {
		return MaxPanelHeight
	}
	return height
}

// clampPanelWidth is clampPanelHeight for the side-mode width.
func clampPanelWidth(width int) int {
	if width == 0 {
		return DefaultPanelWidth
	}
	if width < MinPanelWidth {
		return MinPanelWidth
	}
	if width > MaxPanelWidth {
		return MaxPanelWidth
	}
	return width
}

// clampGammonNetPly clamps an explicit depth; 0 is a valid depth, not unset.
func clampGammonNetPly(ply int) int {
	if ply < MinGammonNetPly {
		return MinGammonNetPly
	}
	if ply > MaxGammonNetPly {
		return MaxGammonNetPly
	}
	return ply
}

// clampGammonNetPruneK clamps k, 0 meaning the canonical default.
func clampGammonNetPruneK(k int) int {
	if k == 0 {
		return DefaultGammonNetPruneK
	}
	if k < MinGammonNetPruneK {
		return MinGammonNetPruneK
	}
	if k > MaxGammonNetPruneK {
		return MaxGammonNetPruneK
	}
	return k
}

// clampMapMatchLength keeps n among the lengths the maps offer
// (gammonnet.CubeMatrixLengths); anything else is the default.
func clampMapMatchLength(n int) int {
	if slices.Contains(gammonnet.CubeMatrixLengths, n) {
		return n
	}
	return gammonnet.DefaultMapMatchLength
}

// clampGammonNetCandidates clamps n, 0 meaning the default.
func clampGammonNetCandidates(n int) int {
	if n == 0 {
		return DefaultGammonNetCandidates
	}
	if n < MinGammonNetCandidates {
		return MinGammonNetCandidates
	}
	if n > MaxGammonNetCandidates {
		return MaxGammonNetCandidates
	}
	return n
}

func NewConfig() *Config {
	initialWidth, initialHeight := calculateInitialDimensions()
	return &Config{
		ConfigVersion: currentConfigVersion,
		WindowWidth:   initialWidth,
		WindowHeight:  initialHeight,
		Language:      "en",
		BoardColors:   DefaultBoardColors(),
		UIScale:       DefaultUIScale,
		PanelPosition: DefaultPanelPosition,
		PanelWidth:    DefaultPanelWidth,
		PageStep:      DefaultPageStep,
		// GammonNetDisplayPly/GammonNetAnalysisPly stay nil: the Get
		// accessors report DefaultGammonNetPly for a nil pointer.
		GammonNetPruneK:     DefaultGammonNetPruneK,
		GammonNetCandidates: DefaultGammonNetCandidates,
		MapMatchLength:      gammonnet.DefaultMapMatchLength,
	}
}

func calculateInitialDimensions() (int, int) {
	initialWidth := 1024 // Adjusted width for better compatibility
	var aspectFactor float64
	if runtime.GOOS == "windows" {
		aspectFactor = 0.814 // Adjusted aspect factor for Windows
	} else {
		aspectFactor = 0.7815 // Original aspect factor for Linux
	}
	initialHeight := int(float64(initialWidth) * aspectFactor) // Adjust to have equal space above and below
	return initialWidth, initialHeight
}

// LoadConfig reads the persisted config. No file: a default is created. Only
// the legacy name: read, then re-saved under the current one. Unparseable:
// backed up to config.json.bak and replaced by a default, so the app starts.
func (c *Config) LoadConfig() (*Config, error) {
	configPath, err := xdg.SearchConfigFile(configFilePath)
	migrating := false
	if err != nil {
		if legacyPath, legacyErr := xdg.SearchConfigFile(legacyConfigFilePath); legacyErr == nil {
			configPath = legacyPath
			migrating = true
			slog.Info("config file found under its legacy name, migrating", "path", configPath)
		}
	}
	if configPath == "" {
		slog.Info("config file not found, creating a new one")
		config := NewConfig()
		if err := c.SaveConfig(config); err != nil {
			return nil, err
		}
		return config, nil
	}
	slog.Info("config file found", "path", configPath)

	raw, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}

	var config Config
	if err := json.Unmarshal(raw, &config); err != nil {
		backupPath := configPath + ".bak"
		if werr := os.WriteFile(backupPath, raw, 0o600); werr != nil {
			slog.Warn("config file is corrupt and could not be backed up; resetting to defaults", "path", configPath, "parse_err", err, "backup_err", werr)
		} else {
			slog.Warn("config file is corrupt, backed up and reset to defaults", "path", configPath, "backup", backupPath, "parse_err", err)
		}
		config = *NewConfig()
		if err := c.SaveConfig(&config); err != nil {
			return nil, err
		}
		return &config, nil
	}
	if config.ConfigVersion == 0 {
		// Nothing to migrate yet: only stamp the version.
		config.ConfigVersion = currentConfigVersion
	}

	// The Wails-bound getters read the receiver.
	c.WindowWidth = config.WindowWidth
	c.WindowHeight = config.WindowHeight
	c.LastDatabasePath = config.LastDatabasePath
	c.StatsFilter = config.StatsFilter
	c.RolloutChoice = config.RolloutChoice
	c.Language = config.Language
	if c.Language == "" {
		c.Language = "en"
	}
	c.BoardColors = config.BoardColors.withDefaults()
	config.BoardColors = c.BoardColors
	c.UIScale = clampUIScale(config.UIScale)
	config.UIScale = c.UIScale
	c.PanelPosition = sanitizePanelPosition(config.PanelPosition)
	config.PanelPosition = c.PanelPosition
	c.PanelWidth = clampPanelWidth(config.PanelWidth)
	config.PanelWidth = c.PanelWidth
	c.PanelHeights = clampPanelHeights(config.PanelHeights)
	if c.PanelHeights == nil && config.PanelHeight > 0 && config.PanelHeight != DefaultPanelHeight {
		// The height a user dragged before heights were per tab becomes the one of every tab
		// that has none of its own.
		c.PanelHeights = map[string]int{AnyTabPanelHeight: clampPanelHeight(config.PanelHeight)}
	}
	config.PanelHeights = c.PanelHeights
	config.PanelHeight = 0
	c.PanelHeight = 0
	c.PageStep = sanitizePageStep(config.PageStep)
	config.PageStep = c.PageStep
	c.TabOrder = config.TabOrder
	c.DuelForm = config.DuelForm
	c.DuelAnimation = config.DuelAnimation
	c.DuelClickValidate = config.DuelClickValidate
	c.ArkIDDisplay = config.ArkIDDisplay
	c.HiddenTabs = config.HiddenTabs
	c.TableSorts = config.TableSorts
	c.BearoffTSPath = config.BearoffTSPath
	c.BearoffRate = config.BearoffRate
	c.AnalysisRates = config.AnalysisRates
	c.BearoffCores = config.BearoffCores
	c.EpcChallenge = config.EpcChallenge
	c.DisplayEngine, c.DisplayEngineLevel = config.DisplayEngine, config.DisplayEngineLevel
	c.AnalysisEngine, c.AnalysisEngineLevel = config.AnalysisEngine, config.AnalysisEngineLevel
	c.GammonNetDisplayPly = config.GammonNetDisplayPly
	c.GammonNetAnalysisPly = config.GammonNetAnalysisPly
	c.GammonNetTranscriptionPly = config.GammonNetTranscriptionPly
	c.GammonNetPruneK = clampGammonNetPruneK(config.GammonNetPruneK)
	config.GammonNetPruneK = c.GammonNetPruneK
	c.GammonNetCandidates = clampGammonNetCandidates(config.GammonNetCandidates)
	config.GammonNetCandidates = c.GammonNetCandidates
	c.GammonNetAutoAnalyze = config.GammonNetAutoAnalyze
	c.MapMatchLength = clampMapMatchLength(config.MapMatchLength)
	config.MapMatchLength = c.MapMatchLength
	c.CheckForUpdates = config.CheckForUpdates
	c.CommentAuthor = storage.NormalizeCommentAuthor(config.CommentAuthor)
	config.CommentAuthor = c.CommentAuthor
	c.MCPHost, c.MCPPort, c.MCPWrite = config.MCPHost, config.MCPPort, config.MCPWrite
	c.Assistant, c.AssistantPreset, c.AssistantBaseURL = config.Assistant, config.AssistantPreset, config.AssistantBaseURL
	c.AssistantModel, c.AssistantRemoteAck = config.AssistantModel, config.AssistantRemoteAck
	c.AssistantWrite = config.AssistantWrite
	c.SyncServer, c.SyncAuto = config.SyncServer, config.SyncAuto
	c.Theme, c.ImageExport, c.PasteOrientation = config.Theme, config.ImageExport, config.PasteOrientation
	c.ConfigVersion = config.ConfigVersion

	if migrating {
		// Best-effort: failing to write the new name must not fail startup —
		// the legacy file is still there and will be found again next run.
		if err := c.SaveConfig(&config); err != nil {
			slog.Warn("could not migrate config to its current file name", "from", configPath, "to", configFilePath, "err", err)
		} else {
			slog.Info("config migrated to its current file name", "from", configPath)
		}
	}

	return &config, nil
}

// SaveConfig writes config as indented JSON atomically (temp file, fsync,
// rename), so a crash never leaves config.json half-written.
func (c *Config) SaveConfig(config *Config) error {
	configPath, err := xdg.ConfigFile(configFilePath)
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}

	dir := filepath.Dir(configPath)
	tmp, err := os.CreateTemp(dir, ".config-*.json.tmp")
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	tmpPath := tmp.Name()
	// Any early return below must not leave the temp file behind.
	success := false
	defer func() {
		if !success {
			os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := os.Rename(tmpPath, configPath); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	success = true
	return nil
}

func (c *Config) SaveWindowDimensions(width, height int) error {
	c.WindowWidth = width
	c.WindowHeight = height
	return c.SaveConfig(c)
}

func (c *Config) SaveLastDatabasePath(path string) error {
	c.LastDatabasePath = path
	return c.SaveConfig(c)
}

func (c *Config) GetLastDatabasePath() string {
	return c.LastDatabasePath
}

// GetLanguage returns the persisted UI language code (defaults to "en").
func (c *Config) GetLanguage() string {
	if c.Language == "" {
		return "en"
	}
	return c.Language
}

// SaveLanguage persists the given UI language code to disk.
func (c *Config) SaveLanguage(lang string) error {
	c.Language = lang
	return c.SaveConfig(c)
}

// GetBoardColors returns the persisted board palette (empty fields defaulted).
func (c *Config) GetBoardColors() BoardColors {
	return c.BoardColors.withDefaults()
}

// SaveBoardColors persists the given board palette to disk.
func (c *Config) SaveBoardColors(colors BoardColors) error {
	c.BoardColors = colors.withDefaults()
	return c.SaveConfig(c)
}

// GetUIScale returns the persisted interface scale as a percentage (clamped to
// the supported range; defaults to 100).
func (c *Config) GetUIScale() int {
	return clampUIScale(c.UIScale)
}

// GetLikeLimit reports how many neighbours a ranking returns (DefaultLikeLimit
// when unset).
func (c *Config) GetLikeLimit() int {
	if c.LikeLimit <= 0 {
		return DefaultLikeLimit
	}
	if c.LikeLimit > MaxLikeLimit {
		return MaxLikeLimit
	}
	return c.LikeLimit
}

// SaveLikeLimit persists how many neighbours a ranking returns.
func (c *Config) SaveLikeLimit(n int) error {
	if n < 0 {
		n = 0
	}
	if n > MaxLikeLimit {
		n = MaxLikeLimit
	}
	c.LikeLimit = n
	return c.SaveConfig(c)
}

// GetCommentAuthor reports the name that signs the comments written here.
func (c *Config) GetCommentAuthor() string {
	return c.CommentAuthor
}

// SaveCommentAuthor persists « Votre nom » and hands it to the open database
// wrapper through the hook main wires, so the next comment is signed at once.
func (c *Config) SaveCommentAuthor(name string) error {
	c.CommentAuthor = storage.NormalizeCommentAuthor(name)
	if c.applyCommentAuthor != nil {
		c.applyCommentAuthor(c.CommentAuthor)
	}
	return c.SaveConfig(c)
}

// GetLikeMaxDistance reports the most plays a neighbour may stand from its
// target. Zero means reach.DefaultOrder; a value no search serves reads as
// zero, so a stored preference never turns every ranking into a refusal.
func (c *Config) GetLikeMaxDistance() int {
	if reach.CheckOrder(c.LikeMaxDistance) != nil {
		return 0
	}
	return c.LikeMaxDistance
}

// GetLikeMaxOrder reports the most plays a ranking serves, so the setting is
// bounded where the search refuses rather than by a copy of the number.
func (c *Config) GetLikeMaxOrder() int {
	return reach.MaxOrder
}

// SaveLikeMaxDistance persists that ceiling, held to the orders served.
func (c *Config) SaveLikeMaxDistance(d int) error {
	if reach.CheckOrder(d) != nil {
		d = 0
	}
	c.LikeMaxDistance = d
	return c.SaveConfig(c)
}

// SaveUIScale persists the given interface scale (percentage) to disk, clamped
// to the supported range.
func (c *Config) SaveUIScale(scale int) error {
	c.UIScale = clampUIScale(scale)
	return c.SaveConfig(c)
}

// GetPanelPosition returns the persisted panel position mode (sanitised;
// defaults to "bottom").
func (c *Config) GetPanelPosition() string {
	return sanitizePanelPosition(c.PanelPosition)
}

// SavePanelPosition persists the given panel position mode to disk, coerced to
// a known value.
func (c *Config) SavePanelPosition(pos string) error {
	c.PanelPosition = sanitizePanelPosition(pos)
	return c.SaveConfig(c)
}

// GetPageStep returns how far PageUp / PageDown jump: a count of positions
// or a percentage of the list (sanitised; defaults to "100").
func (c *Config) GetPageStep() string {
	return sanitizePageStep(c.PageStep)
}

// SavePageStep persists the PageUp / PageDown step, coerced to an offered value.
func (c *Config) SavePageStep(step string) error {
	c.PageStep = sanitizePageStep(step)
	return c.SaveConfig(c)
}

// clampPanelHeights clamps every remembered height and drops entries with no tab id or no height.
func clampPanelHeights(heights map[string]int) map[string]int {
	if len(heights) == 0 {
		return nil
	}
	out := make(map[string]int, len(heights))
	for tab, h := range heights {
		if tab != "" && h > 0 {
			out[tab] = clampPanelHeight(h)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// GetTabPanelHeights returns the bottom-mode panel height remembered per tab id.
func (c *Config) GetTabPanelHeights() map[string]int {
	out := clampPanelHeights(c.PanelHeights)
	if out == nil {
		return map[string]int{}
	}
	return out
}

// SaveTabPanelHeight remembers the bottom-mode panel height of one tab, clamped to the
// supported range.
func (c *Config) SaveTabPanelHeight(tab string, height int) error {
	if tab == "" {
		return nil
	}
	heights := clampPanelHeights(c.PanelHeights)
	if heights == nil {
		heights = map[string]int{}
	}
	heights[tab] = clampPanelHeight(height)
	c.PanelHeights = heights
	return c.SaveConfig(c)
}

// TableSort is one table's remembered sort: a column key and "asc" or "desc".
type TableSort struct {
	Column    string `json:"column"`
	Direction string `json:"direction"`
}

// GetTableSorts returns the sort remembered per table view id.
func (c *Config) GetTableSorts() map[string]TableSort {
	out := make(map[string]TableSort, len(c.TableSorts))
	for id, s := range c.TableSorts {
		if id != "" && s.Column != "" {
			out[id] = s
		}
	}
	return out
}

// SaveTableSort remembers the sort of one table; an empty column forgets it. A direction
// other than "desc" is stored as "asc".
func (c *Config) SaveTableSort(viewID, column, direction string) error {
	if viewID == "" {
		return nil
	}
	sorts := c.GetTableSorts()
	if column == "" {
		delete(sorts, viewID)
	} else {
		if direction != "desc" {
			direction = "asc"
		}
		sorts[viewID] = TableSort{Column: column, Direction: direction}
	}
	if len(sorts) == 0 {
		sorts = nil
	}
	c.TableSorts = sorts
	return c.SaveConfig(c)
}

// GetPanelWidth returns the persisted side-mode panel width in pixels
// (clamped; defaults to 520).
func (c *Config) GetPanelWidth() int {
	return clampPanelWidth(c.PanelWidth)
}

// SavePanelWidth persists the side-mode panel width, clamped to the
// supported range.
func (c *Config) SavePanelWidth(width int) error {
	c.PanelWidth = clampPanelWidth(width)
	return c.SaveConfig(c)
}

// GetDuelAnimation returns how fast the Bot's checkers move on a Duel's board, "" when
// never chosen.
func (c *Config) GetDuelAnimation() string {
	return sanitizeDuelAnimation(c.DuelAnimation)
}

// SaveDuelAnimation persists the Bot's replay speed, coerced to an offered value.
func (c *Config) SaveDuelAnimation(speed string) error {
	c.DuelAnimation = sanitizeDuelAnimation(speed)
	return c.SaveConfig(c)
}

// GetArkIDDisplay returns how the interface shows the ArkID notation, each field
// coerced to an offered value.
func (c *Config) GetArkIDDisplay() ArkIDDisplay {
	return sanitizeArkIDDisplay(c.ArkIDDisplay)
}

// SaveArkIDDisplay persists how the interface shows the ArkID notation.
func (c *Config) SaveArkIDDisplay(d ArkIDDisplay) error {
	c.ArkIDDisplay = sanitizeArkIDDisplay(d)
	return c.SaveConfig(c)
}

// GetDuelClickValidate returns whether a click on the board's background validates a
// finished move in a Duel. Off by default.
func (c *Config) GetDuelClickValidate() bool {
	return c.DuelClickValidate
}

// SaveDuelClickValidate persists the background-click validation.
func (c *Config) SaveDuelClickValidate(on bool) error {
	c.DuelClickValidate = on
	return c.SaveConfig(c)
}

// GetDuelForm returns the remembered Duel form, empty when none was saved.
func (c *Config) GetDuelForm() string {
	return c.DuelForm
}

// SaveDuelForm remembers the Duel form for the next Duel.
func (c *Config) SaveDuelForm(form string) error {
	c.DuelForm = form
	return c.SaveConfig(c)
}

// GetTabOrder returns the persisted tab order for the tabbed panel. Empty
// means "no custom order yet" — the frontend falls back to its built-in order.
func (c *Config) GetTabOrder() []string {
	return c.TabOrder
}

// SaveTabOrder persists the tab order reached after a drag-to-reorder.
func (c *Config) SaveTabOrder(order []string) error {
	c.TabOrder = order
	return c.SaveConfig(c)
}

// GetHiddenTabs returns the ids of tabs the user chose to hide from the
// tabbed panel's tab bar.
func (c *Config) GetHiddenTabs() []string {
	return c.HiddenTabs
}

// SaveHiddenTabs persists the set of hidden tab ids.
func (c *Config) SaveHiddenTabs(hidden []string) error {
	c.HiddenTabs = hidden
	return c.SaveConfig(c)
}

// GetBearoffTSPath returns the persisted external two-sided bearoff path.
func (c *Config) GetBearoffTSPath() string {
	return c.BearoffTSPath
}

// SaveBearoffTSPath persists the external two-sided bearoff path ("" clears
// it) and applies it to the running engine immediately.
func (c *Config) SaveBearoffTSPath(path string) error {
	c.BearoffTSPath = path
	race.SetExternalPath(path)
	return c.SaveConfig(c)
}

// GetBearoffRate returns the sweep rate measured on this machine, 0 when no
// representative run has finished here yet.
func (c *Config) GetBearoffRate() float64 {
	return c.BearoffRate
}

// SaveBearoffRate persists the sweep rate measured on this machine.
func (c *Config) SaveBearoffRate(rate float64) error {
	c.BearoffRate = rate
	return c.SaveConfig(c)
}

// analysisRatePrefix starts the keys of one level of one engine in
// AnalysisRates; the nature of the positions follows.
func analysisRatePrefix(engine, level string) string { return engine + "|" + level + "|" }

// GetAnalysisRates returns the evaluations per second a batch last showed here
// at one level of one engine, by nature of position (batch.Nature), empty when
// none was measured.
func (c *Config) GetAnalysisRates(engine, level string) map[string]float64 {
	rates := map[string]float64{}
	for key, rate := range c.AnalysisRates {
		if nature, ok := strings.CutPrefix(key, analysisRatePrefix(engine, level)); ok {
			rates[nature] = rate
		}
	}
	return rates
}

// SaveAnalysisRates persists the speed a batch has shown on this machine for the
// natures it met, and keeps the others'.
func (c *Config) SaveAnalysisRates(engine, level string, perSecond map[string]float64) error {
	rates := maps.Clone(c.AnalysisRates)
	if rates == nil {
		rates = map[string]float64{}
	}
	for nature, rate := range perSecond {
		if engine == "" || level == "" || nature == "" || !(rate > 0) || math.IsInf(rate, 1) {
			return fmt.Errorf("no speed of %q at %q on %q: %v", engine, level, nature, rate)
		}
		rates[analysisRatePrefix(engine, level)+nature] = rate
	}
	c.AnalysisRates = rates
	return c.SaveConfig(c)
}

// GetBearoffCores returns the core count the user last generated with, 0 for
// the default.
func (c *Config) GetBearoffCores() int {
	return c.BearoffCores
}

// SaveBearoffCores persists the core count for the next generation.
func (c *Config) SaveBearoffCores(cores int) error {
	c.BearoffCores = cores
	return c.SaveConfig(c)
}

// GetEpcChallenge returns the persisted EPC training-mode flag.
func (c *Config) GetEpcChallenge() bool {
	return c.EpcChallenge
}

// SaveEpcChallenge persists the EPC training-mode flag.
func (c *Config) SaveEpcChallenge(on bool) error {
	c.EpcChallenge = on
	return c.SaveConfig(c)
}

// GetTrainingSeedSources returns the remembered seed source of each Training
// exercise, empty when none was ever chosen.
func (c *Config) GetTrainingSeedSources() map[string]string {
	out := make(map[string]string, len(c.TrainingSeedSources))
	for exercise, source := range c.TrainingSeedSources {
		out[exercise] = source
	}
	return out
}

// SaveTrainingSeedSource remembers the source one exercise was last started
// with. An empty exercise is ignored rather than stored under "": a key nobody
// can ask for again is a leak, not a memory.
func (c *Config) SaveTrainingSeedSource(exercise, source string) error {
	if exercise == "" {
		return nil
	}
	if c.TrainingSeedSources == nil {
		c.TrainingSeedSources = map[string]string{}
	}
	c.TrainingSeedSources[exercise] = source
	return c.SaveConfig(c)
}

// GetDisplaySettings is what the live evaluation runs: the engine and level
// chosen for display, the default ones when none ever was.
func (c *Config) GetDisplaySettings() analyst.Settings {
	return c.engineSettings(c.DisplayEngine, c.DisplayEngineLevel, c.GammonNetDisplayPly, false)
}

// GetAnalysisSettings is what a batch writes with: the engine and level chosen
// for analysis, the default ones when none ever was.
func (c *Config) GetAnalysisSettings() analyst.Settings {
	return c.engineSettings(c.AnalysisEngine, c.AnalysisEngineLevel, c.GammonNetAnalysisPly, true)
}

// engineNotChosen is the engine name saved beside a depth of gammonNet's that
// serves the maps alone: no engine was chosen. A version without it reads an
// engine it does not have.
const engineNotChosen = "default"

// engineSettings reads a saved choice. ply is gammonNet's saved depth, nil when
// none was: without an engine name it is a choice of gammonNet, the only form
// earlier versions wrote; beside one, it is the depth of the maps and chooses
// nothing. An engine or a level this build does not have counts as not chosen: a
// config is shared by several versions.
func (c *Config) engineSettings(engine, level string, ply *int, batch bool) analyst.Settings {
	n := c.GetGammonNetCandidates()
	if engine != "" && engine != engineNotChosen {
		s, err := analyst.Choice{Engine: engine, Level: level, Candidates: n, Batch: batch}.Choose(DefaultGammonNetPly, c.GetGammonNetPruneK())
		if err == nil {
			return s
		}
		slog.Warn("saved analysis engine unavailable", "engine", engine, "level", level, "error", err)
	}
	if engine == "" && ply != nil {
		return analyst.AtPly(clampGammonNetPly(*ply), c.GetGammonNetPruneK(), n)
	}
	s, err := analyst.Choice{Candidates: n, Batch: batch}.Choose(DefaultGammonNetPly, c.GetGammonNetPruneK())
	if err != nil {
		slog.Error("the default analysis engine is unavailable", "error", err)
	}
	return s
}

// SaveDisplayEngine persists the engine and level of the live evaluation. A
// gammonNet level is saved as its display depth.
func (c *Config) SaveDisplayEngine(engine, level string) error {
	s, err := analyst.Choice{Engine: engine, Level: level}.Choose(c.GetGammonNetDisplayPly(), 0)
	if err != nil {
		return err
	}
	if ply, ok := s.Ply(); ok {
		c.DisplayEngine, c.DisplayEngineLevel = "", ""
		c.GammonNetDisplayPly = &ply
		return c.SaveConfig(c)
	}
	c.DisplayEngine, c.DisplayEngineLevel = s.Engine, s.Level
	return c.SaveConfig(c)
}

// SaveAnalysisEngine persists the engine and level of the batches. A gammonNet
// level is saved as its analysis depth.
func (c *Config) SaveAnalysisEngine(engine, level string) error {
	s, err := analyst.Choice{Engine: engine, Level: level, Batch: true}.Choose(c.GetGammonNetAnalysisPly(), 0)
	if err != nil {
		return err
	}
	if ply, ok := s.Ply(); ok {
		c.AnalysisEngine, c.AnalysisEngineLevel = "", ""
		c.GammonNetAnalysisPly = &ply
		return c.SaveConfig(c)
	}
	c.AnalysisEngine, c.AnalysisEngineLevel = s.Engine, s.Level
	return c.SaveConfig(c)
}

// GetGammonNetDisplayPly returns gammonNet's persisted display depth (clamped;
// defaults to 2-ply when unset): the maps' whatever engine displays, and the
// live evaluation's when gammonNet does. Never written to a Position's
// Analysis row.
func (c *Config) GetGammonNetDisplayPly() int {
	if c.GammonNetDisplayPly == nil {
		return DefaultGammonNetPly
	}
	return clampGammonNetPly(*c.GammonNetDisplayPly)
}

// SaveGammonNetDisplayPly persists gammonNet's display depth without changing
// the engine that displays: a depth saved beside no engine name would read as a
// choice of gammonNet, so the absence of a choice is then written down.
func (c *Config) SaveGammonNetDisplayPly(ply int) error {
	if c.DisplayEngine == "" && c.GammonNetDisplayPly == nil {
		c.DisplayEngine = engineNotChosen
	}
	v := clampGammonNetPly(ply)
	c.GammonNetDisplayPly = &v
	return c.SaveConfig(c)
}

// GetGammonNetAnalysisPly returns gammonNet's persisted batch depth (clamped;
// defaults to 2-ply when unset), what a batch writes when gammonNet analyses.
func (c *Config) GetGammonNetAnalysisPly() int {
	if c.GammonNetAnalysisPly == nil {
		return DefaultGammonNetPly
	}
	return clampGammonNetPly(*c.GammonNetAnalysisPly)
}

// SaveGammonNetAnalysisPly persists gammonNet's batch depth without changing
// the engine that analyses, as SaveGammonNetDisplayPly.
func (c *Config) SaveGammonNetAnalysisPly(ply int) error {
	if c.AnalysisEngine == "" && c.GammonNetAnalysisPly == nil {
		c.AnalysisEngine = engineNotChosen
	}
	v := clampGammonNetPly(ply)
	c.GammonNetAnalysisPly = &v
	return c.SaveConfig(c)
}

// GetGammonNetTranscriptionPly returns the search depth of the plays ranked
// while transcribing (0 to 2; defaults to 0-ply so typing stays instant).
// Independent of the display and analysis depths.
func (c *Config) GetGammonNetTranscriptionPly() int {
	if c.GammonNetTranscriptionPly == nil {
		return 0
	}
	return min(clampGammonNetPly(*c.GammonNetTranscriptionPly), MaxTranscriptionPly)
}

// SaveGammonNetTranscriptionPly persists the transcription search depth.
func (c *Config) SaveGammonNetTranscriptionPly(ply int) error {
	v := min(clampGammonNetPly(ply), MaxTranscriptionPly)
	c.GammonNetTranscriptionPly = &v
	return c.SaveConfig(c)
}

// GetGammonNetPruneK returns the persisted pruning width (clamped; defaults
// to 12, the canonical value).
func (c *Config) GetGammonNetPruneK() int {
	return clampGammonNetPruneK(c.GammonNetPruneK)
}

// SaveGammonNetPruneK persists the pruning width.
func (c *Config) SaveGammonNetPruneK(k int) error {
	c.GammonNetPruneK = clampGammonNetPruneK(k)
	return c.SaveConfig(c)
}

// GetGammonNetCandidates returns the persisted number of candidate moves
// shown (clamped; defaults to 10).
func (c *Config) GetGammonNetCandidates() int {
	return clampGammonNetCandidates(c.GammonNetCandidates)
}

// SaveGammonNetCandidates persists the number of candidate moves shown.
func (c *Config) SaveGammonNetCandidates(n int) error {
	c.GammonNetCandidates = clampGammonNetCandidates(n)
	return c.SaveConfig(c)
}

// GetMapMatchLength returns the match length the score map and the cube
// matrix open on.
func (c *Config) GetMapMatchLength() int {
	return clampMapMatchLength(c.MapMatchLength)
}

// SaveMapMatchLength persists that length; one the maps do not offer falls
// back to the default.
func (c *Config) SaveMapMatchLength(n int) error {
	c.MapMatchLength = clampMapMatchLength(n)
	return c.SaveConfig(c)
}

// GetGammonNetAutoAnalyze returns whether an import that brought no analysis
// triggers the batch job automatically.
func (c *Config) GetGammonNetAutoAnalyze() bool {
	return c.GammonNetAutoAnalyze
}

// SaveGammonNetAutoAnalyze persists the auto-analyze-after-import flag.
func (c *Config) SaveGammonNetAutoAnalyze(on bool) error {
	c.GammonNetAutoAnalyze = on
	return c.SaveConfig(c)
}

// GetTheme returns the persisted interface theme ("" = follow the desktop).
func (c *Config) GetTheme() string {
	return c.Theme
}

// SaveTheme persists the chosen interface theme.
func (c *Config) SaveTheme(name string) error {
	c.Theme = name
	return c.SaveConfig(c)
}

// Image export palettes; anything else reads as ImageExportScreen.
const (
	ImageExportScreen = "screen"
	ImageExportLight  = "light"
)

// GetImageExport returns the palette exported board images are painted in.
func (c *Config) GetImageExport() string {
	if c.ImageExport == ImageExportLight {
		return ImageExportLight
	}
	return ImageExportScreen
}

// SaveImageExport persists the palette of exported board images, coerced to
// a known value.
func (c *Config) SaveImageExport(mode string) error {
	c.ImageExport = ImageExportScreen
	if mode == ImageExportLight {
		c.ImageExport = ImageExportLight
	}
	return c.SaveConfig(c)
}

// Orientations of a position pasted from XG; anything else reads as
// PasteOrientationSource.
const (
	PasteOrientationSource      = "source"
	PasteOrientationMoverBottom = "mover_bottom"
)

// GetPasteOrientation returns where a position pasted from XG draws its
// player on roll.
func (c *Config) GetPasteOrientation() string {
	if c.PasteOrientation == PasteOrientationMoverBottom {
		return PasteOrientationMoverBottom
	}
	return PasteOrientationSource
}

// SavePasteOrientation persists the orientation of pasted positions, coerced
// to a known value.
func (c *Config) SavePasteOrientation(mode string) error {
	c.PasteOrientation = PasteOrientationSource
	if mode == PasteOrientationMoverBottom {
		c.PasteOrientation = PasteOrientationMoverBottom
	}
	return c.SaveConfig(c)
}

// WatchFolderSettings is the watched folder as one value, so the frontend
// never half-reads it (on with no path). A struct because Wails binds only
// (value) or (value, error): a third return silently resolves to null.
type WatchFolderSettings struct {
	On              bool   `json:"on"`
	Path            string `json:"path"`
	IntervalSeconds int    `json:"intervalSeconds"` // 0 = the default
}

// GetWatchFolder returns whether the watched folder is on, its path, and the
// interval in seconds.
func (c *Config) GetWatchFolder() WatchFolderSettings {
	return WatchFolderSettings{
		On:              c.WatchFolder,
		Path:            c.WatchFolderPath,
		IntervalSeconds: c.WatchFolderIntervalSeconds,
	}
}

// SaveWatchFolder persists the watched folder. An empty path turns the watch
// off whatever `on` says: "watch, but nowhere" is not a state worth storing.
func (c *Config) SaveWatchFolder(on bool, path string, intervalSeconds int) error {
	if path == "" {
		on = false
	}
	if intervalSeconds < 0 {
		intervalSeconds = 0
	}
	c.WatchFolder = on
	c.WatchFolderPath = path
	c.WatchFolderIntervalSeconds = intervalSeconds
	return c.SaveConfig(c)
}

// GetStatsFilter returns the persisted stats filter (called from the frontend).
func (c *Config) GetStatsFilter() StatsFilterPersisted {
	return c.StatsFilter
}

// SaveStatsFilter persists the given stats filter to disk.
func (c *Config) SaveStatsFilter(filter StatsFilterPersisted) error {
	c.StatsFilter = filter
	return c.SaveConfig(c)
}

// RolloutChoice is the rollout setting chosen in Settings > Analysis: a preset
// ("fast", "standard") or "custom" with its own settings. An empty Preset is
// the standard one.
type RolloutChoice struct {
	Preset string `json:"preset"`
	// Engine is rollout.Settings.Engine, whatever the preset; a choice saved
	// without one is gammonNet's.
	Engine string            `json:"engine,omitempty"`
	Custom *rollout.Settings `json:"custom,omitempty"`
}

// GetRolloutChoice returns the persisted rollout setting.
func (c *Config) GetRolloutChoice() RolloutChoice {
	return c.RolloutChoice
}

// SaveRolloutChoice persists the rollout setting.
func (c *Config) SaveRolloutChoice(choice RolloutChoice) error {
	c.RolloutChoice = choice
	return c.SaveConfig(c)
}

// GetCheckForUpdates returns whether gui.App.CheckForUpdate is allowed to
// query the GitHub Releases API. Off by default.
func (c *Config) GetCheckForUpdates() bool {
	return c.CheckForUpdates
}

// SaveCheckForUpdates persists the update-check opt-in.
func (c *Config) SaveCheckForUpdates(on bool) error {
	c.CheckForUpdates = on
	return c.SaveConfig(c)
}

// MCPHostSettings is the localhost MCP server's setting as one value.
type MCPHostSettings struct {
	On    bool `json:"on"`
	Port  int  `json:"port"` // 0 = the default
	Write bool `json:"write"`
}

// GetMCPHost returns the localhost MCP server's setting.
func (c *Config) GetMCPHost() MCPHostSettings {
	return MCPHostSettings{On: c.MCPHost, Port: c.MCPPort, Write: c.MCPWrite}
}

// SaveMCPHost persists the localhost MCP server's setting; a port out of
// range is stored as 0, the default.
func (c *Config) SaveMCPHost(s MCPHostSettings) error {
	if s.Port < 0 || s.Port > 65535 {
		s.Port = 0
	}
	c.MCPHost, c.MCPPort, c.MCPWrite = s.On, s.Port, s.Write
	return c.SaveConfig(c)
}

// AssistantSettings is the in-app assistant's setting as one value: the
// provider, never its key.
type AssistantSettings struct {
	On        bool   `json:"on"`
	Preset    string `json:"preset"`
	BaseURL   string `json:"baseURL"`
	Model     string `json:"model"`
	Write     bool   `json:"write"`
	RemoteAck string `json:"remoteAck"`
}

// GetAssistant returns the in-app assistant's setting.
func (c *Config) GetAssistant() AssistantSettings {
	return AssistantSettings{On: c.Assistant, Preset: c.AssistantPreset, BaseURL: c.AssistantBaseURL,
		Model: c.AssistantModel, Write: c.AssistantWrite, RemoteAck: c.AssistantRemoteAck}
}

// SaveAssistant persists the in-app assistant's setting.
func (c *Config) SaveAssistant(s AssistantSettings) error {
	c.Assistant, c.AssistantPreset, c.AssistantBaseURL = s.On, s.Preset, s.BaseURL
	c.AssistantModel, c.AssistantRemoteAck, c.AssistantWrite = s.Model, strings.TrimSpace(s.RemoteAck), s.Write
	return c.SaveConfig(c)
}

// SyncSettings is the remote library's setting as one value: the address and
// the startup switch, never the token.
type SyncSettings struct {
	Server string `json:"server"`
	Auto   bool   `json:"auto"`
}

// GetSync returns the remote library's setting.
func (c *Config) GetSync() SyncSettings {
	return SyncSettings{Server: c.SyncServer, Auto: c.SyncAuto}
}

// SaveSync persists the remote library's setting.
func (c *Config) SaveSync(s SyncSettings) error {
	c.SyncServer, c.SyncAuto = strings.TrimSpace(s.Server), s.Auto
	return c.SaveConfig(c)
}

// SyncServerAddress and SyncAutoStart are read by the window's synchronisation.
func (c *Config) SyncServerAddress() string { return c.SyncServer }

func (c *Config) SyncAutoStart() bool { return c.SyncAuto }

// AssistantConsentURL is the remote address whose privacy warning the user
// accepted, read by the assistant before it sends a sentence anywhere remote.
func (c *Config) AssistantConsentURL() string {
	return c.AssistantRemoteAck
}
