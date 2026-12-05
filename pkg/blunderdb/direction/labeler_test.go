package direction_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/direction"
	tournoi "github.com/kevung/nicomaque"
	"github.com/kevung/nicomaque/render"
)

// The engine emits codes; the panel renders them in JavaScript, the display page in Go. The two
// read the SAME catalogue, so what is tested here is not the strings but the RULE: the same
// interpolation, the same fallbacks, and above all — no code, ever, reaches a reader raw when a
// translation exists for it.

// catalog loads one language's `direction` block, the way the frontend hands it over.
func catalog(t *testing.T, lang string) *direction.Catalog {
	t.Helper()
	root := repoRoot(t)
	blob, err := os.ReadFile(filepath.Join(root, "frontend", "src", "i18n", "locales", lang+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var whole map[string]json.RawMessage
	if err := json.Unmarshal(blob, &whole); err != nil {
		t.Fatal(err)
	}
	cat, err := direction.NewCatalog(whole["direction"])
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

// repoRoot walks up to the directory holding go.mod: this package's tests do not chdir.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the working directory")
		}
		dir = parent
	}
}

func TestLabeler_RendersEngineCodes(t *testing.T) {
	l := direction.NewLabeler(catalog(t, "fr"), nil)
	fr := render.French()
	sub := tournoi.Label{Kind: "semi_final"}
	repA := tournoi.Label{Kind: tournoi.LabelRepechage, Section: "poule:A", Players: 1}
	repB := tournoi.Label{Kind: tournoi.LabelRepechage, Section: "poule:B", Players: 2}
	for _, c := range []struct{ what, got, want string }{
		{"round", l.Label(tournoi.Label{Kind: "round", N: 3}), "Ronde 3"},
		{"swiss group", l.Label(tournoi.Label{Kind: "swiss_group", Losses: 1, Match: 4}), "1 défaite(s), match 4"},
		{"composed", l.Label(tournoi.Label{Kind: "main_draw", Sub: &tournoi.Label{Kind: "final"}}), "Principal, Finale"},
		{"record", l.Note(tournoi.Note{Kind: "record", Wins: 3, Losses: 1}), "3 victoires, 1 défaites"},
		{"withdrawn from a swiss", l.Note(tournoi.Note{Kind: tournoi.NoteWithdrawn, Wins: 4, Losses: 2}), "retiré (4 victoires, 2 défaites)"},
		{"withdrawn from a bracket", l.Note(tournoi.Note{Kind: tournoi.NoteWithdrawn, Section: "main", Sub: &sub}), "retiré (principal, Demi-finale)"},
		{"waiting table", l.Reason("waiting_table"), "aucune table libre"},
		{"player unavailable", l.Reason(tournoi.ReasonPlayerUnavailable), "joueur indisponible"},
		{"player busy", l.Reason(tournoi.ReasonPlayerBusy), "joue dans une autre épreuve"},
		// A repechage reads as the engine's own French says it, ties included.
		{"repechage of one", l.Label(repA), fr.Label(repA)},
		{"repechage between tied candidates", l.Label(repB), fr.Label(repB)},
		// An unknown code shows AS ITSELF rather than as a blank: a future version
		// of the engine is then visible on screen, and the missing key names what
		// to translate. An empty code is empty, not the word "empty".
		{"unknown label", l.Label(tournoi.Label{Kind: "something_new"}), "something_new"},
		{"unknown note", l.Note(tournoi.Note{Kind: "something_new"}), "something_new"},
		{"unknown term", l.Term(render.Term("something_new"), 0), "something_new"},
		{"empty label", l.Label(tournoi.Label{}), ""},
		{"the director's phase name wins",
			direction.NewLabeler(catalog(t, "en"), nil).PhaseName(tournoi.PhaseConfig{Kind: tournoi.KindBracket, Name: "Consolante du dimanche"}),
			"Consolante du dimanche"},
	} {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.what, c.got, c.want)
		}
	}
}

func TestLabeler_SectionNamesAreIdentifiers(t *testing.T) {
	l := direction.NewLabeler(catalog(t, "fr"), nil)
	cases := map[string]string{
		"main":          "principal",
		"conso":         "consolante",
		"poule:A":       "poule A",
		"barrage:B":     "barrage poule B",
		"barrage:final": "barrage final",
		"":              "",
		"inconnue:X":    "inconnue:X",
	}
	for in, want := range cases {
		if got := l.SectionName(in); got != want {
			t.Errorf("SectionName(%q) = %q, want %q", in, got, want)
		}
	}
}

// The nine languages all answer, and none of them answers with the code.
func TestLabeler_EveryLanguageAnswers(t *testing.T) {
	for _, lang := range []string{"fr", "en", "de", "el", "es", "fi", "it", "ja", "ru"} {
		l := direction.NewLabeler(catalog(t, lang), nil)
		if got := l.Label(tournoi.Label{Kind: "final"}); got == "final" || got == "" {
			t.Errorf("%s: the final is rendered %q", lang, got)
		}
		if got := l.Term(render.TermTables, 0); got == "tables" || got == "" {
			t.Errorf("%s: the tables heading is rendered %q", lang, got)
		}
		if got := l.PhaseName(tournoi.PhaseConfig{Kind: tournoi.KindBracket}); got == "bracket" || got == "" {
			t.Errorf("%s: the bracket phase is named %q", lang, got)
		}
		for _, k := range []string{tournoi.KindSwissRounds, tournoi.KindManual} {
			if got := l.PhaseName(tournoi.PhaseConfig{Kind: k}); got == k || got == "" {
				t.Errorf("%s: the %s phase is named %q", lang, k, got)
			}
		}
		if got := l.Reason(tournoi.ReasonManual); got == string(tournoi.ReasonManual) || got == "" {
			t.Errorf("%s: a manual phase's wait is rendered %q", lang, got)
		}
		if got := l.Warn(tournoi.WarnBarrageStale); got == string(tournoi.WarnBarrageStale) || got == "" {
			t.Errorf("%s: a stale barrage is rendered %q", lang, got)
		}
		if got := l.SectionName("barrage:final"); got == "barrage:final" || got == "" {
			t.Errorf("%s: the final barrage is named %q", lang, got)
		}
	}
}

// The count reaches a term that wants it, and is ignored by one that does not.
func TestLabeler_TermTakesItsCount(t *testing.T) {
	l := direction.NewLabeler(catalog(t, "fr"), nil)
	if got := l.Term(render.TermPlayers, 24); !strings.Contains(got, "24") {
		t.Errorf("players term = %q", got)
	}
	if got := l.Term(render.TermTable, 24); strings.Contains(got, "24") {
		t.Errorf("the table heading should not carry a count: %q", got)
	}
}

// Every status the wall may show has its own line; the withdrawn and the winner too.
func TestStatusLine_EveryKind(t *testing.T) {
	cat := catalog(t, "fr")
	tableau := tournoi.PhaseConfig{Kind: tournoi.KindBracket, Name: "Tableau"}
	for _, c := range []struct {
		s    direction.PlayerStatus
		want string
	}{
		{direction.PlayerStatus{PlayerStatus: tournoi.PlayerStatus{Kind: tournoi.StatusUndecided, Phase: 1}, PhaseCfg: tableau}, "pas encore fixé — Tableau"},
		{direction.PlayerStatus{PlayerStatus: tournoi.PlayerStatus{Kind: tournoi.StatusQualified, Phase: 1}, PhaseCfg: tableau}, "qualifié(e) — Tableau"},
		{direction.PlayerStatus{PlayerStatus: tournoi.PlayerStatus{Kind: tournoi.StatusBye, Round: 2, Label: tournoi.Label{Kind: "quarter_final"}}}, "exempté(e) — entre au tour 2"},
		{direction.PlayerStatus{PlayerStatus: tournoi.PlayerStatus{Kind: tournoi.StatusBye, Round: 3, Label: tournoi.Label{Kind: tournoi.LabelRound, N: 3}}}, "exempté(e) — rejoue à la ronde 3"},
		{direction.PlayerStatus{PlayerStatus: tournoi.PlayerStatus{Kind: tournoi.StatusWinner}}, "vainqueur"},
		{direction.PlayerStatus{PlayerStatus: tournoi.PlayerStatus{Kind: tournoi.StatusWithdrawn}}, "retiré(e)"},
		{direction.PlayerStatus{PlayerStatus: tournoi.PlayerStatus{Kind: tournoi.StatusEliminated}}, "éliminé(e)"},
	} {
		if got := direction.StatusLine(c.s, cat); got != c.want {
			t.Errorf("%s reads %q, want %q", c.s.Kind, got, c.want)
		}
	}
}
