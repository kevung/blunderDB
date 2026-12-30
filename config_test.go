package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/adrg/xdg"

	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/rollout"
)

// isolateXDGConfig points XDG_CONFIG_HOME at a throwaway directory so a test
// run never touches the developer's real config.
func isolateXDGConfig(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	xdg.Reload()
	t.Cleanup(xdg.Reload)
}

// TestLoadConfigPropagatesBearoffAndEpcChallenge guards LoadConfig copying
// these fields onto the receiver, which the Wails-bound getters read.
func TestLoadConfigPropagatesBearoffAndEpcChallenge(t *testing.T) {
	isolateXDGConfig(t)

	saver := NewConfig()
	saver.BearoffTSPath = "/tmp/some/external.bd"
	saver.EpcChallenge = true
	if err := saver.SaveConfig(saver); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	loader := &Config{}
	if _, err := loader.LoadConfig(); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if loader.BearoffTSPath != "/tmp/some/external.bd" {
		t.Errorf("receiver BearoffTSPath = %q, want %q (frontend calls GetBearoffTSPath() on this receiver)", loader.BearoffTSPath, "/tmp/some/external.bd")
	}
	if !loader.EpcChallenge {
		t.Error("receiver EpcChallenge = false, want true (frontend calls GetEpcChallenge() on this receiver)")
	}
}

func TestBoardColorsWithDefaults(t *testing.T) {
	// A zero-value struct (e.g. an old config without board_colors) must be
	// fully populated with defaults.
	got := (BoardColors{}).withDefaults()
	if !reflect.DeepEqual(got, DefaultBoardColors()) {
		t.Errorf("zero value not defaulted: %+v", got)
	}

	// A partial customisation keeps the set fields and defaults the blanks.
	partial := BoardColors{Background: "#000000", Checker1: "#ff0000"}.withDefaults()
	if partial.Background != "#000000" {
		t.Errorf("Background overwritten: %q", partial.Background)
	}
	if partial.Checker1 != "#ff0000" {
		t.Errorf("Checker1 overwritten: %q", partial.Checker1)
	}
	if partial.Border != DefaultBoardColors().Border {
		t.Errorf("blank Border not defaulted: %q", partial.Border)
	}
}

func TestBoardColorsWithDefaultsLeavesDerivedKeysEmpty(t *testing.T) {
	got := (BoardColors{Background: "#000000"}).withDefaults()
	if got.Bar != "" || got.Outline != "" {
		t.Errorf("derived keys must stay empty when absent: %+v", got)
	}
}

// TestConfigRoundTripLoadSave checks every persisted field survives a save
// and a reload on a fresh receiver.
func TestConfigRoundTripLoadSave(t *testing.T) {
	isolateXDGConfig(t)

	rolloutCustom := rollout.Standard()
	rolloutCustom.MaxGames = 2592
	original := &Config{
		WindowWidth:      1600,
		WindowHeight:     900,
		LastDatabasePath: "/home/user/matches.db",
		Language:         "fr",
		BoardColors: BoardColors{
			Background: "#101010",
			Border:     "#202020",
			Point1:     "#303030",
			Point2:     "#404040",
			Checker1:   "#505050",
			Checker2:   "#606060",
			Dice:       "#707070",
			DiceDot:    "#808080",
			Cube:       "#909090",
		},
		UIScale:              150,
		PanelPosition:        PanelPositionSide,
		PanelHeights:         map[string]int{"stats": 520},
		PanelWidth:           640,
		TabOrder:             []string{"search", "matches", "analysis"},
		HiddenTabs:           []string{"tournaments"},
		BearoffTSPath:        "/home/user/gnubg_ts6x11.bd",
		EpcChallenge:         true,
		GammonNetDisplayPly:  intPtr(1),
		GammonNetAnalysisPly: intPtr(3),
		GammonNetPruneK:      20,
		GammonNetCandidates:  15,
		GammonNetAutoAnalyze: true,
		MapMatchLength:       13,
		CheckForUpdates:      true,
		DuelAnimation:        "slow",
		ArkIDDisplay:         ArkIDDisplay{Bar: "always", Form: "expanded", Labels: "both"},
		DuelClickValidate:    true,
		RolloutChoice:        RolloutChoice{Preset: "custom", Custom: &rolloutCustom},
		StatsFilter: StatsFilterPersisted{
			PlayerName:       "Kévin Unger",
			TournamentIDs:    []int64{3, 7, 11},
			DateFrom:         "2026-01-01",
			DateTo:           "2026-12-31",
			DecisionType:     intPtr(1),
			MatchLength:      []int{5, 7},
			Metric:           "mwc",
			AnalysisEngine:   "XG",
			MinAnalysisDepth: 3,
		},
	}

	if err := original.SaveConfig(original); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	loaded := &Config{}
	if _, err := loaded.LoadConfig(); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	// Every accessor the frontend actually calls goes through the receiver.
	checks := []struct {
		name string
		got  interface{}
		want interface{}
	}{
		{"WindowWidth", loaded.WindowWidth, original.WindowWidth},
		{"WindowHeight", loaded.WindowHeight, original.WindowHeight},
		{"LastDatabasePath", loaded.GetLastDatabasePath(), original.LastDatabasePath},
		{"Language", loaded.GetLanguage(), original.Language},
		{"BoardColors", loaded.GetBoardColors(), original.BoardColors},
		{"UIScale", loaded.GetUIScale(), original.UIScale},
		{"PanelPosition", loaded.GetPanelPosition(), original.PanelPosition},
		{"PanelHeights", loaded.GetTabPanelHeights()["stats"], 520},
		{"PanelWidth", loaded.GetPanelWidth(), original.PanelWidth},
		{"TabOrder", loaded.GetTabOrder(), original.TabOrder},
		{"HiddenTabs", loaded.GetHiddenTabs(), original.HiddenTabs},
		{"BearoffTSPath", loaded.GetBearoffTSPath(), original.BearoffTSPath},
		{"EpcChallenge", loaded.GetEpcChallenge(), original.EpcChallenge},
		{"GammonNetDisplayPly", *loaded.GammonNetDisplayPly, *original.GammonNetDisplayPly},
		{"GammonNetAnalysisPly", *loaded.GammonNetAnalysisPly, *original.GammonNetAnalysisPly},
		{"GammonNetPruneK", loaded.GammonNetPruneK, original.GammonNetPruneK},
		{"GammonNetCandidates", loaded.GetGammonNetCandidates(), original.GammonNetCandidates},
		{"GammonNetAutoAnalyze", loaded.GetGammonNetAutoAnalyze(), original.GammonNetAutoAnalyze},
		{"MapMatchLength", loaded.GetMapMatchLength(), original.MapMatchLength},
		{"CheckForUpdates", loaded.GetCheckForUpdates(), original.CheckForUpdates},
		{"DuelAnimation", loaded.GetDuelAnimation(), original.DuelAnimation},
		{"DuelClickValidate", loaded.GetDuelClickValidate(), original.DuelClickValidate},
		{"ArkIDDisplay", loaded.GetArkIDDisplay(), original.ArkIDDisplay},
		{"StatsFilter", loaded.GetStatsFilter(), original.StatsFilter},
		{"RolloutChoice", loaded.GetRolloutChoice(), original.RolloutChoice},
	}
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			if !reflect.DeepEqual(c.got, c.want) {
				t.Errorf("%s round-trip = %+v, want %+v", c.name, c.got, c.want)
			}
		})
	}
}

// TestConfigRoundTripEmptyFieldsKeepDefaults checks a config with only the
// required fields loads with every default.
func TestConfigRoundTripEmptyFieldsKeepDefaults(t *testing.T) {
	isolateXDGConfig(t)

	minimal := &Config{WindowWidth: 1024, WindowHeight: 768}
	if err := minimal.SaveConfig(minimal); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	loaded := &Config{}
	if _, err := loaded.LoadConfig(); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if got := loaded.GetLanguage(); got != "en" {
		t.Errorf("GetLanguage() = %q, want default %q", got, "en")
	}
	if got := loaded.GetBoardColors(); !reflect.DeepEqual(got, DefaultBoardColors()) {
		t.Errorf("GetBoardColors() = %+v, want defaults", got)
	}
	if got := loaded.GetUIScale(); got != DefaultUIScale {
		t.Errorf("GetUIScale() = %d, want default %d", got, DefaultUIScale)
	}
	if got := loaded.GetPanelPosition(); got != DefaultPanelPosition {
		t.Errorf("GetPanelPosition() = %q, want default %q", got, DefaultPanelPosition)
	}
	if got := loaded.GetTabPanelHeights(); len(got) != 0 {
		t.Errorf("GetTabPanelHeights() = %v, want none", got)
	}
	if got := loaded.GetPanelWidth(); got != DefaultPanelWidth {
		t.Errorf("GetPanelWidth() = %d, want default %d", got, DefaultPanelWidth)
	}
	if got := loaded.GetBearoffTSPath(); got != "" {
		t.Errorf("GetBearoffTSPath() = %q, want empty", got)
	}
	if got := loaded.GetEpcChallenge(); got != false {
		t.Errorf("GetEpcChallenge() = %v, want false", got)
	}
	if got := loaded.GetGammonNetCandidates(); got != DefaultGammonNetCandidates {
		t.Errorf("GetGammonNetCandidates() = %d, want default %d", got, DefaultGammonNetCandidates)
	}
	if got := loaded.GetGammonNetAutoAnalyze(); got != false {
		t.Errorf("GetGammonNetAutoAnalyze() = %v, want false", got)
	}
	if got := loaded.GetCheckForUpdates(); got != false {
		t.Errorf("GetCheckForUpdates() = %v, want false (opt-in, off by default)", got)
	}
	if got := loaded.GetDuelAnimation(); got != "" {
		t.Errorf("GetDuelAnimation() = %q, want \"\" (never chosen)", got)
	}
	if loaded.GetDuelClickValidate() {
		t.Error("GetDuelClickValidate() = true, want false (off by default)")
	}
	if got, want := loaded.GetArkIDDisplay(), (ArkIDDisplay{Bar: "never", Form: "compact", Labels: "numbers"}); got != want {
		t.Errorf("GetArkIDDisplay() = %+v, want %+v (nothing shown by default)", got, want)
	}
}

// TestGammonNetTranscriptionPly: 0-ply by default, saved depth survives a
// reload, clamped to 2, and independent of the display and analysis depths.
func TestGammonNetTranscriptionPly(t *testing.T) {
	isolateXDGConfig(t)

	c := NewConfig()
	if err := c.SaveConfig(c); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if got := c.GetGammonNetTranscriptionPly(); got != 0 {
		t.Errorf("default = %d, want 0", got)
	}
	if err := c.SaveGammonNetTranscriptionPly(1); err != nil {
		t.Fatalf("SaveGammonNetTranscriptionPly: %v", err)
	}
	loaded := &Config{}
	if _, err := loaded.LoadConfig(); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got := loaded.GetGammonNetTranscriptionPly(); got != 1 {
		t.Errorf("after reload = %d, want 1", got)
	}
	if got := loaded.GetDisplaySettings(); got != NewConfig().GetDisplaySettings() {
		t.Errorf("transcription ply moved the display level: %+v", got)
	}
	if err := c.SaveGammonNetTranscriptionPly(4); err != nil {
		t.Fatalf("SaveGammonNetTranscriptionPly: %v", err)
	}
	if got := c.GetGammonNetTranscriptionPly(); got != 2 {
		t.Errorf("saved 4 = %d, want clamped to 2", got)
	}
}

func intPtr(v int) *int { return &v }

// TestSaveConfig_WritesCurrentFileName: SaveConfig writes configFilePath,
// never the legacy name, and leaves no temp file behind.
func TestSaveConfig_WritesCurrentFileName(t *testing.T) {
	isolateXDGConfig(t)

	c := NewConfig()
	if err := c.SaveConfig(c); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	path, err := xdg.SearchConfigFile(configFilePath)
	if err != nil {
		t.Fatalf("config.json was not created: %v", err)
	}
	if !strings.HasSuffix(path, "config.json") {
		t.Errorf("config file path = %q, want it to end in config.json", path)
	}

	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp") {
			t.Errorf("leftover temp file after SaveConfig: %s", e.Name())
		}
	}
}

// TestLoadConfig_MigratesLegacyFileName: a legacy config.yaml loads and is
// migrated to config.json, the legacy file kept.
func TestLoadConfig_MigratesLegacyFileName(t *testing.T) {
	isolateXDGConfig(t)

	legacyPath, err := xdg.ConfigFile(legacyConfigFilePath)
	if err != nil {
		t.Fatalf("xdg.ConfigFile(legacy): %v", err)
	}
	legacy := NewConfig()
	legacy.LastDatabasePath = "/tmp/legacy.db"
	data, err := json.MarshalIndent(legacy, "", "  ")
	if err != nil {
		t.Fatalf("MarshalIndent: %v", err)
	}
	if err := os.WriteFile(legacyPath, data, 0o644); err != nil {
		t.Fatalf("WriteFile(legacy): %v", err)
	}

	loaded := &Config{}
	got, err := loaded.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got.LastDatabasePath != "/tmp/legacy.db" {
		t.Errorf("LastDatabasePath = %q, want the legacy file's value", got.LastDatabasePath)
	}

	if _, err := xdg.SearchConfigFile(configFilePath); err != nil {
		t.Errorf("config.json was not created by the migration: %v", err)
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Errorf("legacy config.yaml was removed or lost during migration: %v", err)
	}
}

// TestLoadConfig_CorruptFileResetsToDefaultsWithBackup: an unparseable file
// is backed up and replaced by defaults, not a failure.
func TestLoadConfig_CorruptFileResetsToDefaultsWithBackup(t *testing.T) {
	isolateXDGConfig(t)

	path, err := xdg.ConfigFile(configFilePath)
	if err != nil {
		t.Fatalf("xdg.ConfigFile: %v", err)
	}
	if err := os.WriteFile(path, []byte("{not valid json"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	loaded := &Config{}
	got, err := loaded.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig on a corrupt file: %v (want it to recover, not fail)", err)
	}
	if got.WindowWidth == 0 {
		t.Error("LoadConfig did not fall back to a populated default Config")
	}

	backup, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatalf("backup file not created: %v", err)
	}
	if string(backup) != "{not valid json" {
		t.Errorf("backup content = %q, want the original corrupt bytes", backup)
	}

	// The reset must itself have been persisted, so a second load does not
	// hit the same corrupt file again.
	reloaded := &Config{}
	if _, err := reloaded.LoadConfig(); err != nil {
		t.Fatalf("LoadConfig after reset: %v", err)
	}
}

// TestConfig_ConfigVersionStamped: new and pre-field configs both end up
// stamped with currentConfigVersion.
func TestConfig_ConfigVersionStamped(t *testing.T) {
	isolateXDGConfig(t)

	if v := NewConfig().ConfigVersion; v != currentConfigVersion {
		t.Errorf("NewConfig().ConfigVersion = %d, want %d", v, currentConfigVersion)
	}

	// Simulate a file written before config_version existed: marshal a
	// config, then strip the field back out by hand.
	old := NewConfig()
	old.ConfigVersion = 0
	data, err := json.Marshal(old)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	path, err := xdg.ConfigFile(configFilePath)
	if err != nil {
		t.Fatalf("xdg.ConfigFile: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	loaded := &Config{}
	got, err := loaded.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got.ConfigVersion != currentConfigVersion {
		t.Errorf("ConfigVersion after loading a version-less file = %d, want %d", got.ConfigVersion, currentConfigVersion)
	}
	if loaded.ConfigVersion != currentConfigVersion {
		t.Errorf("receiver ConfigVersion = %d, want %d (mirrors every other field's receiver copy)", loaded.ConfigVersion, currentConfigVersion)
	}
}

func TestMCPHostAndAssistantSurviveReload(t *testing.T) {
	isolateXDGConfig(t)
	c := NewConfig()
	if got := c.GetMCPHost(); got.On || got.Write {
		t.Fatalf("the MCP host must be off by default: %+v", got)
	}
	if got := c.GetAssistant(); got.On {
		t.Fatalf("the assistant must be off by default: %+v", got)
	}
	if err := c.SaveMCPHost(MCPHostSettings{On: true, Port: 70000, Write: true}); err != nil {
		t.Fatal(err)
	}
	want := AssistantSettings{On: true, Preset: "groq", BaseURL: "https://x/v1", Model: "m", Write: true, RemoteAck: "https://x/v1"}
	if err := c.SaveAssistant(want); err != nil {
		t.Fatal(err)
	}
	r := &Config{}
	if _, err := r.LoadConfig(); err != nil {
		t.Fatal(err)
	}
	if got := r.GetMCPHost(); got != (MCPHostSettings{On: true, Port: 0, Write: true}) {
		t.Fatalf("mcp host after reload: %+v", got)
	}
	if got := r.GetAssistant(); got != want || r.AssistantConsentURL() != "https://x/v1" {
		t.Fatalf("assistant after reload: %+v", got)
	}
	if err := r.SaveMCPHost(MCPHostSettings{}); err != nil || !r.GetAssistant().Write {
		t.Fatalf("the assistant's write switch must not follow the MCP server's (err %v)", err)
	}
}

// TestCommentAuthorSettingSignsAndSurvivesReload: « Votre nom » reaches the
// database wrapper at once, is persisted, and comes back on the next launch.
func TestCommentAuthorSettingSignsAndSurvivesReload(t *testing.T) {
	isolateXDGConfig(t)

	var applied string
	saver := NewConfig()
	saver.applyCommentAuthor = func(n string) { applied = n }
	if err := saver.SaveCommentAuthor("  Alice  "); err != nil {
		t.Fatalf("SaveCommentAuthor: %v", err)
	}
	if applied != "Alice" {
		t.Errorf("hook got %q, want the trimmed name", applied)
	}

	loader := &Config{}
	if _, err := loader.LoadConfig(); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got := loader.GetCommentAuthor(); got != "Alice" {
		t.Errorf("reloaded author = %q, want Alice", got)
	}
}

func TestTabPanelHeights(t *testing.T) {
	isolateXDGConfig(t)

	c := NewConfig()
	if got := c.GetTabPanelHeights(); len(got) != 0 {
		t.Fatalf("fresh config remembers %v, want nothing", got)
	}
	if err := c.SaveTabPanelHeight("stats", MaxPanelHeight+500); err != nil {
		t.Fatal(err)
	}
	if err := c.SaveTabPanelHeight("search", MinPanelHeight-30); err != nil {
		t.Fatal(err)
	}
	if err := c.SaveTabPanelHeight("eval", 300); err != nil {
		t.Fatal(err)
	}
	if err := c.SaveTabPanelHeight("", 300); err != nil {
		t.Fatal(err)
	}

	loader := &Config{}
	if _, err := loader.LoadConfig(); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	got := loader.GetTabPanelHeights()
	want := map[string]int{"stats": MaxPanelHeight, "search": MinPanelHeight, "eval": 300}
	if len(got) != len(want) {
		t.Fatalf("heights = %v, want %v", got, want)
	}
	for tab, h := range want {
		if got[tab] != h {
			t.Errorf("height of %q = %d, want %d", tab, got[tab], h)
		}
	}
}

func TestTableSortsSurviveReload(t *testing.T) {
	isolateXDGConfig(t)

	c := NewConfig()
	if got := c.GetTableSorts(); len(got) != 0 {
		t.Fatalf("fresh config remembers %v, want nothing", got)
	}
	for _, s := range [][3]string{
		{"stats.players", "pr", "desc"},
		{"stats.recurring", "count", "sideways"},
		{"stats.corpus.h2h", "date", "asc"},
		{"stats.corpus.h2h", "", ""},
		{"", "pr", "asc"},
	} {
		if err := c.SaveTableSort(s[0], s[1], s[2]); err != nil {
			t.Fatal(err)
		}
	}

	loaded := &Config{}
	if _, err := loaded.LoadConfig(); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	got := loaded.GetTableSorts()
	want := map[string]TableSort{
		"stats.players":   {Column: "pr", Direction: "desc"},
		"stats.recurring": {Column: "count", Direction: "asc"},
	}
	if len(got) != len(want) {
		t.Fatalf("sorts = %v, want %v", got, want)
	}
	for id, s := range want {
		if got[id] != s {
			t.Errorf("sort of %q = %v, want %v", id, got[id], s)
		}
	}
}

// A config written before heights were per tab carries one panel_height: it seeds the height of
// every tab without its own, and is not written back.
func TestLoadConfigSeedsTabHeightsFromLegacyPanelHeight(t *testing.T) {
	isolateXDGConfig(t)

	legacy := NewConfig()
	legacy.PanelHeight = 520
	if err := legacy.SaveConfig(legacy); err != nil {
		t.Fatal(err)
	}
	loaded := &Config{}
	if _, err := loaded.LoadConfig(); err != nil {
		t.Fatal(err)
	}
	if got := loaded.GetTabPanelHeights()[AnyTabPanelHeight]; got != 520 {
		t.Fatalf("seed = %d, want 520", got)
	}
	if err := loaded.SaveTabPanelHeight("stats", 300); err != nil {
		t.Fatal(err)
	}
	again := &Config{}
	if _, err := again.LoadConfig(); err != nil {
		t.Fatal(err)
	}
	got := again.GetTabPanelHeights()
	if got["stats"] != 300 || got[AnyTabPanelHeight] != 520 || again.PanelHeight != 0 {
		t.Fatalf("reloaded %v, legacy %d", got, again.PanelHeight)
	}
}

func TestDuelFormSurvivesReload(t *testing.T) {
	isolateXDGConfig(t)

	c := NewConfig()
	if got := c.GetDuelForm(); got != "" {
		t.Fatalf("fresh config remembers %q, want nothing", got)
	}
	const form = `{"money":false,"matchLength":7}`
	if err := c.SaveDuelForm(form); err != nil {
		t.Fatalf("SaveDuelForm: %v", err)
	}
	loader := &Config{}
	if _, err := loader.LoadConfig(); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got := loader.GetDuelForm(); got != form {
		t.Errorf("reloaded form = %q, want %q", got, form)
	}
}

func TestSyncSettingsSurviveARestartAndHoldNoToken(t *testing.T) {
	isolateXDGConfig(t)
	c := NewConfig()
	if err := c.SaveSync(SyncSettings{Server: " https://sync.example.org/api ", Auto: true}); err != nil {
		t.Fatal(err)
	}
	loaded, err := NewConfig().LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.GetSync(); got.Server != "https://sync.example.org/api" || !got.Auto {
		t.Errorf("reloaded sync setting = %+v", got)
	}
}

// The list of the user's settings survives a save, empty included, and a reader
// that predates it still decodes the palette.
func TestBoardColorsSetRoundTrip(t *testing.T) {
	for _, set := range [][]string{{"checker1", "bar"}, {}} {
		raw, err := json.Marshal(BoardColors{Background: "#123456", Set: set}.withDefaults())
		if err != nil {
			t.Fatal(err)
		}
		var back BoardColors
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatal(err)
		}
		if back.Set == nil || !reflect.DeepEqual(back.Set, set) {
			t.Errorf("set %v came back as %v", set, back.Set)
		}
		var older struct {
			Background string `json:"background"`
			Bar        string `json:"bar,omitempty"`
		}
		if err := json.Unmarshal(raw, &older); err != nil || older.Background != "#123456" {
			t.Errorf("an older reader cannot decode %s: %v", raw, err)
		}
	}
}

// TestClampsAndSanitizers: every persisted bounded field falls back to its
// default when missing (zero) or unrecognised, and is clamped to its range.
func TestClampsAndSanitizers(t *testing.T) {
	ints := []struct {
		name  string
		fn    func(int) int
		cases [][2]int // {in, want}
	}{
		{"clampUIScale", clampUIScale, [][2]int{{0, DefaultUIScale}, {100, 100}, {50, 50}, {200, 200}, {10, MinUIScale}, {1000, MaxUIScale}, {-5, MinUIScale}}},
		{"clampPanelHeight", clampPanelHeight, [][2]int{{0, DefaultPanelHeight}, {380, 380}, {MinPanelHeight - 10, MinPanelHeight}, {MaxPanelHeight + 10, MaxPanelHeight}}},
		{"clampPanelWidth", clampPanelWidth, [][2]int{{0, DefaultPanelWidth}, {520, 520}, {MinPanelWidth - 10, MinPanelWidth}, {MaxPanelWidth + 10, MaxPanelWidth}}},
		{"clampMapMatchLength", clampMapMatchLength, [][2]int{{0, 9}, {3, 3}, {15, 15}, {8, 9}, {17, 9}, {-1, 9}}},
		{"clampGammonNetCandidates", clampGammonNetCandidates, [][2]int{{0, DefaultGammonNetCandidates}, {10, 10}, {-1, MinGammonNetCandidates}, {1000, MaxGammonNetCandidates}}},
	}
	for _, f := range ints {
		for _, c := range f.cases {
			if got := f.fn(c[0]); got != c[1] {
				t.Errorf("%s(%d) = %d, want %d", f.name, c[0], got, c[1])
			}
		}
	}

	strs := []struct {
		name     string
		fn       func(string) string
		kept     []string
		rejected []string
		fallback string
	}{
		{"sanitizePanelPosition", sanitizePanelPosition, []string{PanelPositionBottom, PanelPositionSide, PanelPositionAuto}, []string{"", "sideways"}, DefaultPanelPosition},
		{"sanitizePageStep", sanitizePageStep, PageSteps, []string{"", "0", "-10", "7", "10 %", "abc"}, DefaultPageStep},
		{"sanitizeDuelAnimation", sanitizeDuelAnimation, DuelAnimations, []string{"", "warp", "Normal"}, ""},
		{"sanitizeArkIDDisplay.Bar", func(v string) string { return sanitizeArkIDDisplay(ArkIDDisplay{Bar: v}).Bar }, ArkIDBars, []string{"", "Always"}, "never"},
		{"sanitizeArkIDDisplay.Form", func(v string) string { return sanitizeArkIDDisplay(ArkIDDisplay{Form: v}).Form }, ArkIDForms, []string{"", "short"}, "compact"},
		{"sanitizeArkIDDisplay.Labels", func(v string) string { return sanitizeArkIDDisplay(ArkIDDisplay{Labels: v}).Labels }, BoardLabels, []string{"", "Letters"}, "numbers"},
	}
	for _, f := range strs {
		for _, in := range f.kept {
			if got := f.fn(in); got != in {
				t.Errorf("%s(%q) = %q, want it kept", f.name, in, got)
			}
		}
		for _, in := range f.rejected {
			if got := f.fn(in); got != f.fallback {
				t.Errorf("%s(%q) = %q, want %q", f.name, in, got, f.fallback)
			}
		}
	}
}

// TestThemeAndImageExportSurviveReload: both are read through the receiver,
// which LoadConfig fills field by field.
func TestThemeAndImageExportSurviveReload(t *testing.T) {
	isolateXDGConfig(t)

	c := NewConfig()
	if err := c.SaveTheme("night"); err != nil {
		t.Fatalf("SaveTheme: %v", err)
	}
	if err := c.SaveImageExport(ImageExportLight); err != nil {
		t.Fatalf("SaveImageExport: %v", err)
	}

	loaded := &Config{}
	if _, err := loaded.LoadConfig(); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got := loaded.GetTheme(); got != "night" {
		t.Errorf("GetTheme() after reload = %q, want night", got)
	}
	if got := loaded.GetImageExport(); got != ImageExportLight {
		t.Errorf("GetImageExport() after reload = %q, want %q", got, ImageExportLight)
	}
	if err := loaded.SaveImageExport("sepia"); err != nil {
		t.Fatalf("SaveImageExport: %v", err)
	}
	if got := loaded.GetImageExport(); got != ImageExportScreen {
		t.Errorf("GetImageExport() after an unknown value = %q, want %q", got, ImageExportScreen)
	}
}

// TestBearoffSideSurvivesReload: LoadConfig copies it field by field, and an
// unknown value reads as the trays on the right, the default.
func TestBearoffSideSurvivesReload(t *testing.T) {
	isolateXDGConfig(t)

	c := NewConfig()
	if got := c.GetBearoffSide(); got != BearoffSideRight {
		t.Errorf("GetBearoffSide() by default = %q, want %q", got, BearoffSideRight)
	}
	if err := c.SaveBearoffSide(BearoffSideLeft); err != nil {
		t.Fatalf("SaveBearoffSide: %v", err)
	}
	loaded := &Config{}
	if _, err := loaded.LoadConfig(); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got := loaded.GetBearoffSide(); got != BearoffSideLeft {
		t.Errorf("GetBearoffSide() after reload = %q, want %q", got, BearoffSideLeft)
	}
	if err := loaded.SaveBearoffSide("sideways"); err != nil {
		t.Fatalf("SaveBearoffSide: %v", err)
	}
	if got := loaded.GetBearoffSide(); got != BearoffSideRight {
		t.Errorf("GetBearoffSide() after an unknown value = %q, want %q", got, BearoffSideRight)
	}
}

// TestPasteOrientationSurvivesReload: LoadConfig copies it field by field, and
// an unknown value reads as the source's orientation, the default.
func TestPasteOrientationSurvivesReload(t *testing.T) {
	isolateXDGConfig(t)

	c := NewConfig()
	if got := c.GetPasteOrientation(); got != PasteOrientationSource {
		t.Errorf("GetPasteOrientation() by default = %q, want %q", got, PasteOrientationSource)
	}
	if err := c.SavePasteOrientation(PasteOrientationMoverBottom); err != nil {
		t.Fatalf("SavePasteOrientation: %v", err)
	}
	loaded := &Config{}
	if _, err := loaded.LoadConfig(); err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got := loaded.GetPasteOrientation(); got != PasteOrientationMoverBottom {
		t.Errorf("GetPasteOrientation() after reload = %q, want %q", got, PasteOrientationMoverBottom)
	}
	if err := loaded.SavePasteOrientation("sideways"); err != nil {
		t.Fatalf("SavePasteOrientation: %v", err)
	}
	if got := loaded.GetPasteOrientation(); got != PasteOrientationSource {
		t.Errorf("GetPasteOrientation() after an unknown value = %q, want %q", got, PasteOrientationSource)
	}
}

// The engine chosen survives a reload, a retired one is refused, and an engine
// another version saved counts as not chosen.
func TestAnalysisEngineSettings(t *testing.T) {
	isolateXDGConfig(t)
	c := NewConfig()
	if err := c.SaveAnalysisEngine("grebe", ""); err != nil {
		t.Fatal(err)
	}
	if err := c.SaveDisplayEngine("Grebe", "1-ply"); err != nil {
		t.Fatal(err)
	}
	if err := c.SaveDisplayEngine("gammonNet", "1-ply"); err == nil {
		t.Error("a retired engine was saved")
	}
	if err := c.SaveDisplayEngine("Grebe", "3-ply"); err == nil {
		t.Error("a level Grebe does not have was saved")
	}
	loaded := NewConfig()
	if _, err := loaded.LoadConfig(); err != nil {
		t.Fatal(err)
	}
	if got := loaded.GetAnalysisSettings(); got != (analyst.Settings{Engine: "Grebe", Level: "Smart", Candidates: DefaultGammonNetCandidates}) {
		t.Errorf("the analysis engine: %+v", got)
	}
	if got := loaded.GetDisplaySettings(); got.Engine != "Grebe" || got.Level != "Quick" || got.Unchosen {
		t.Errorf("the display engine: %+v", got)
	}
	loaded.AnalysisEngine = "Later"
	if got := loaded.GetAnalysisSettings(); got.Engine != "Grebe" || got.Level != "Smart" {
		t.Errorf("an engine this build lacks: %+v", got)
	}
}

// A speed measured is kept by engine, level and nature, and only a speed is kept.
func TestAnalysisRates(t *testing.T) {
	isolateXDGConfig(t)
	c := NewConfig()
	for _, bad := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if err := c.SaveAnalysisRates("Grebe", "Smart", map[string]float64{"race": bad}); err == nil {
			t.Errorf("%v was saved as a speed", bad)
		}
	}
	for _, rates := range []map[string]float64{{"race": 12.5, "contact": 3}, {"contact": 4}} {
		if err := c.SaveAnalysisRates("Grebe", "Smart", rates); err != nil {
			t.Fatal(err)
		}
	}
	loaded := NewConfig()
	if _, err := loaded.LoadConfig(); err != nil {
		t.Fatal(err)
	}
	if got := loaded.GetAnalysisRates("Grebe", "Smart"); len(got) != 2 || got["race"] != 12.5 || got["contact"] != 4 {
		t.Errorf("the rates of Grebe Smart = %v", got)
	}
	if got := loaded.GetAnalysisRates("Grebe", "Quick"); len(got) != 0 {
		t.Errorf("another level has the rates of Smart: %v", got)
	}
}

// A choice saved in any form earlier versions wrote is kept, a depth as the
// nearest there is, and what became of gammonNet's is told once; what never was
// chosen follows the default engine, fast on screen and strong for a batch.
func TestDefaultEngineLeavesAChoiceAlone(t *testing.T) {
	chosen := analyst.Settings{Engine: "Grebe", Level: "Smart", Candidates: DefaultGammonNetCandidates}
	quick := analyst.Settings{Engine: "Grebe", Level: "Quick", Candidates: DefaultGammonNetCandidates, Unchosen: true}
	smart := analyst.Settings{Engine: "Grebe", Level: "Smart", Candidates: DefaultGammonNetCandidates, Unchosen: true}
	quickChosen := quick
	quickChosen.Unchosen = false
	for _, tc := range []struct {
		name, file       string
		display, analyse analyst.Settings
		told             bool
	}{
		{"fresh", ``, quick, smart, false},
		{"never chosen", `{"config_version":1,"gammonnet_prune_k":12,"gammonnet_candidates":10}`, quick, smart, false},
		{"depths chosen", `{"config_version":1,"gammonnet_display_ply":0,"gammonnet_analysis_ply":2}`, quickChosen, chosen, true},
		{"one depth chosen", `{"gammonnet_analysis_ply":3}`, quick, chosen, true},
		{"engine chosen", `{"display_engine":"Grebe","display_engine_level":"Smart","gammonnet_display_ply":1}`, chosen, smart, false},
		{"an engine of another version", `{"display_engine":"Later","display_engine_level":"9","analysis_engine":"Later"}`, quick, smart, false},
		{"that engine and a depth", `{"display_engine":"Later","gammonnet_display_ply":0}`, quick, smart, false},
		{"gammonNet by name", `{"display_engine":"gammonNet","display_engine_level":"3-ply","analysis_engine":"gammonNet","analysis_engine_level":"0-ply"}`, chosen, quickChosen, true},
		{"gammonNet, its level lost", `{"analysis_engine":"gammonNet","analysis_engine_level":"?"}`, quick, smart, true},
		{"depths of the maps", `{"display_engine":"default","gammonnet_display_ply":0,"analysis_engine":"default","gammonnet_analysis_ply":1}`, quick, smart, false},
		{"rollouts of gammonNet", `{"rollout_choice":{"preset":"fast"}}`, quick, smart, true},
		{"rollouts of Grebe", `{"rollout_choice":{"preset":"fast","engine":"Grebe"}}`, quick, smart, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateXDGConfig(t)
			if tc.file != "" {
				path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), configFilePath)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tc.file), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			c := NewConfig()
			if _, err := c.LoadConfig(); err != nil {
				t.Fatal(err)
			}
			if got := c.GetDisplaySettings(); got != tc.display {
				t.Errorf("display: %+v, want %+v", got, tc.display)
			}
			if got := c.GetAnalysisSettings(); got != tc.analyse {
				t.Errorf("analysis: %+v, want %+v", got, tc.analyse)
			}
			for _, want := range []bool{tc.told, false} {
				if got, err := c.TakeEngineNotice(); err != nil || got != want {
					t.Errorf("notice %v, %v; want %v", got, err, want)
				}
				if _, err := c.LoadConfig(); err != nil {
					t.Fatal(err)
				}
			}
			if got := c.GetDisplaySettings(); got != tc.display {
				t.Errorf("display, once told: %+v, want %+v", got, tc.display)
			}
			if err := c.SaveDisplayEngine("gammonNet", "2-ply"); err == nil {
				t.Error("a retired engine was chosen")
			}
			if err := c.SaveDisplayEngine("Grebe", "2-ply"); err != nil {
				t.Fatal(err)
			}
			if got := c.GetDisplaySettings(); got != chosen {
				t.Errorf("Grebe chosen: %+v", got)
			}
		})
	}
}

// What gammonNet was told is written back as it was read, for the version that
// still has it.
func TestRetiredSettingsAreWrittenBack(t *testing.T) {
	isolateXDGConfig(t)
	path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), configFilePath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	old := map[string]any{"gammonnet_display_ply": 0.0, "gammonnet_analysis_ply": 4.0, "gammonnet_prune_k": 20.0, "analysis_engine": "gammonNet", "analysis_engine_level": "4-ply"}
	raw, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	c := NewConfig()
	if _, err := c.LoadConfig(); err != nil {
		t.Fatal(err)
	}
	if err := c.SaveConfig(c); err != nil {
		t.Fatal(err)
	}
	var kept map[string]any
	if raw, err = os.ReadFile(path); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &kept); err != nil {
		t.Fatal(err)
	}
	for key, want := range old {
		if kept[key] != want {
			t.Errorf("%s = %v, want %v", key, kept[key], want)
		}
	}
}
