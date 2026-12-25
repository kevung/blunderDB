package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// repoRoot walks up from the test's working directory to the module root, so
// the generator can be pointed at the real documentation without a chdir.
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

// TestHelpBundlesAreCurrent re-renders the bundles and fails if the committed
// files differ (documentation changed without `make help`).
func TestHelpBundlesAreCurrent(t *testing.T) {
	stale, err := run(repoRoot(t), true)
	if err != nil {
		t.Fatalf("generating the help bundles: %v", err)
	}
	if len(stale) > 0 {
		t.Fatalf("help bundles out of date: %s\nrun: make help", strings.Join(stale, ", "))
	}
}

// TestEveryLanguageIsFullyTranslated is implied by the test above but gives
// its own failure message.
func TestEveryLanguageIsFullyTranslated(t *testing.T) {
	root := repoRoot(t)
	g, err := newGenerator(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range languages {
		if _, err := g.bundle(lang); err != nil {
			t.Errorf("%s: %v", lang, err)
		}
	}
}

func TestInlineEscapesBeforeApplyingMarkup(t *testing.T) {
	g := &generator{refs: map[string]refTarget{}, cats: map[string]catalogue{}}
	cases := []struct{ in, want string }{
		// The help is injected with {@html}: a tag in the documentation must
		// arrive as text, and must not become one after the markup pass.
		{`<script>alert(1)</script>`, `&lt;script&gt;alert(1)&lt;/script&gt;`},
		{`<b onclick="x">`, `&lt;b onclick="x"&gt;`},
		{"a & b < c > d", "a &amp; b &lt; c &gt; d"},
		{"**gras** et *emphase*", "<strong>gras</strong> et <em>emphase</em>"},
		{"``E>x``", "<code>E&gt;x</code>"},
		{"`D` ou `D1`", "<code>D</code> ou <code>D1</code>"},
		// docutils' delimiter rules: emphasis may abut a hyphen on either side.
		{"die *TAB*-Taste", "die <em>TAB</em>-Taste"},
		// ...and any Unicode dash or punctuation mark, as docutils reads them.
		{"näppäimet *1*–*4* pysyvät", "näppäimet <em>1</em>–<em>4</em> pysyvät"},
		{"(*Expert*, *Advanced*…)", "(<em>Expert</em>, <em>Advanced</em>…)"},
		{"ή *Décision*·", "ή <em>Décision</em>·"},
		{"局面）、*Plateau*\\ （現在", "局面）、<em>Plateau</em>（現在"},
		// A product is still not emphasis.
		{"2*3*4", "2*3*4"},
		// A reStructuredText backslash escape disappears...
		{`m'a,b,...\'`, `m'a,b,...'`},
		// ...including the escaped space Japanese uses to separate markup from
		// adjacent CJK text, where a real space would be wrong.
		{"検索パネル（\\ *CTRL-F*\\ ）", "検索パネル（<em>CTRL-F</em>）"},
	}
	for _, c := range cases {
		got, err := g.inline(c.in, translator{lang: sourceLang})
		if err != nil {
			t.Fatalf("inline(%q): %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("inline(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestEscapedSpaceLeavesNoBackslash: an escaped space written with one escape
// too many (`\\ ` in RST) is refused, since docutils would print a `\`.
func TestEscapedSpaceLeavesNoBackslash(t *testing.T) {
	g := &generator{refs: map[string]refTarget{}, cats: map[string]catalogue{}}
	consumed := []string{
		"バーの\\ **メタデータ**\\ ボタン",
		"長さが\\ ``0``\\ ならマネーゲーム",
		"\\ *Jacoby*\\ と\\ *Beaver*\\ のチェックボックス",
		"を\\ **時計の下で**\\ 思い出させ",
	}
	for _, in := range consumed {
		got, err := g.inline(in, translator{lang: sourceLang})
		if err != nil {
			t.Fatalf("inline(%q): %v", in, err)
		}
		if strings.Contains(got, `\`) {
			t.Errorf("inline(%q) = %q: the escaped space left a backslash", in, got)
		}
	}
	overEscaped := []string{
		"バーの\\\\ **メタデータ**\\\\ ボタン",
		"（\\\\ *CTRL-K*\\\\ ）",
	}
	for _, in := range overEscaped {
		if got, err := g.inline(in, translator{lang: sourceLang}); err == nil {
			t.Errorf("inline(%q) = %q, want an error: an escaped backslash renders as a visible `\\`", in, got)
		}
	}
	// A backslash inside an inline literal is data, not an escape.
	if _, err := g.inline("``C:\\\\Users``", translator{lang: sourceLang}); err != nil {
		t.Errorf("a backslash inside a literal must stay allowed: %v", err)
	}
}

// TestNoBundleShowsABackslash is the same rule over the real catalogues, in
// every language: outside the verbatim formula (<pre class="math">, where LaTeX
// is made of backslashes) and inline code, no rendered help text carries one.
func TestNoBundleShowsABackslash(t *testing.T) {
	g, err := newGenerator(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	verbatim := regexp.MustCompile(`(?s)<pre[^>]*>.*?</pre>|<code>.*?</code>`)
	for _, lang := range languages {
		js, err := g.bundle(lang)
		if err != nil {
			t.Errorf("%s: %v", lang, err)
			continue
		}
		text := verbatim.ReplaceAllString(js, "")
		// The bundle is a JS template literal, where a backslash is written `\\`.
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, `\\`) {
				t.Errorf("%s: visible backslash in %q", lang, truncate(line, 160))
			}
		}
	}
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// TestInlineExternalLinkKeepsItsText: the reader of the help sees a link's words, never its
// reStructuredText.
func TestInlineExternalLinkKeepsItsText(t *testing.T) {
	g := &generator{refs: map[string]refTarget{}, cats: map[string]catalogue{}}
	for in, want := range map[string]string{
		"`Grebe <https://example.org/a?b=1&c=2>`_ ; ses auteurs":        "Grebe ; ses auteurs",
		"d'`ADR-0013 <https://example.org/0013.md>`__ reste, `code` et": "d'ADR-0013 reste, <code>code</code> et",
		"のは\\ `Grebe <https://example.org>`_\\ です":                      "のはGrebeです",
	} {
		if got, err := g.inline(in, translator{lang: sourceLang}); err != nil || got != want {
			t.Errorf("inline(%q) = %q (%v), want %q", in, got, err, want)
		}
	}
}

func TestInlineQuoteEscaping(t *testing.T) {
	// Quotes are not escaped: the renderer never builds an attribute from a
	// source string.
	g := &generator{refs: map[string]refTarget{}, cats: map[string]catalogue{}}
	got, _ := g.inline(`il a dit "non"`, translator{lang: sourceLang})
	if strings.Contains(got, "<") || strings.Contains(got, ">") {
		t.Errorf("unexpected markup in %q", got)
	}
}

func TestTranslationIsNeverSilentlyFrench(t *testing.T) {
	g := &generator{refs: map[string]refTarget{}, cats: map[string]catalogue{}}
	tr := translator{lang: "de", cats: []catalogue{{"connu": "bekannt"}}}
	if _, err := g.trInline("connu", tr); err != nil {
		t.Fatalf("known string: %v", err)
	}
	if _, err := g.trInline("inconnu", tr); err == nil {
		t.Fatal("an untranslated string must be an error, not a French fallback")
	}
}

func TestCodeBlockIsRenderedVerbatimAndUnknownDirectiveRefused(t *testing.T) {
	lines := []string{"Avant :", "", ".. code-block:: bash", "", "   ffmpeg -i 'a b.webm' {x}", "", "Après."}
	blocks, err := parseBlocks(lines, "t.rst", &[]string{})
	if err != nil {
		t.Fatal(err)
	}
	g := &generator{refs: map[string]refTarget{}, cats: map[string]catalogue{}}
	// No catalogue holds the command: it is shown as written in every language.
	tr := translator{lang: "de", cats: []catalogue{{"Avant :": "Vorher:", "Après.": "Danach."}}}
	html, err := g.renderBlocks(blocks, tr)
	if err != nil {
		t.Fatal(err)
	}
	if want := `<pre class="code">ffmpeg -i 'a b.webm' &#123;x&#125;</pre>`; !strings.Contains(html, want) {
		t.Errorf("rendered:\n%s\nwant %s", html, want)
	}
	if _, err := parseBlocks([]string{".. only:: html", "", "   a"}, "t.rst", &[]string{}); err == nil {
		t.Error("a directive the help cannot render must stop the build, not vanish")
	}
}

// The manual is a summary page whose chapters the help renders in its place.
func TestToctreeListsItsDocumentsWithoutOptions(t *testing.T) {
	blocks, err := parseBlocks([]string{".. toctree::", "   :maxdepth: 2", "", "   a", "   b"}, "t.rst", &[]string{})
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 1 {
		t.Fatalf("blocks = %#v", blocks)
	}
	tt, ok := blocks[0].(toctree)
	if !ok || strings.Join(tt.docs, ",") != "a,b" {
		t.Errorf("toctree = %#v, want docs a,b", blocks[0])
	}
}

func TestParseCSVTable(t *testing.T) {
	body := []string{
		`:header: "Commande", "Action"`,
		`:widths: 10, 40`,
		``,
		`"new, ne, n", "Crée une base."`,
		`"m'a,b,...\'", "Motifs."`,
	}
	tbl, err := parseCSVTable(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(tbl.header) != 2 || tbl.header[0] != "Commande" {
		t.Fatalf("header = %#v", tbl.header)
	}
	if len(tbl.rows) != 2 {
		t.Fatalf("rows = %#v", tbl.rows)
	}
	// A comma inside a quoted cell is data, exactly as docutils reads it.
	if tbl.rows[0][0] != "new, ne, n" {
		t.Errorf("row 0 col 0 = %q", tbl.rows[0][0])
	}
	if tbl.rows[1][0] != `m'a,b,...\'` {
		t.Errorf("row 1 col 0 = %q", tbl.rows[1][0])
	}
}

func TestBundleIsGzipJSONWithAllTabs(t *testing.T) {
	g, err := newGenerator(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := g.bundle("en")
	if err != nil {
		t.Fatal(err)
	}
	packed, err := gzipBytes([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := gunzip(packed)
	if err != nil || string(plain) != doc {
		t.Fatalf("gzip round trip failed: %v", err)
	}
	var tabs map[string]string
	if err := json.Unmarshal(plain, &tabs); err != nil {
		t.Fatal(err)
	}
	for _, tab := range []string{"manual", "shortcuts", "commands", "about"} {
		if tabs[tab] == "" {
			t.Errorf("tab %q is empty", tab)
		}
	}
}

func TestLoadCatalogueJoinsContinuationLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.po")
	po := "msgid \"\"\nmsgstr \"Project-Id-Version: x\\n\"\n\n" +
		"#: ../../source/x.rst:1\nmsgid \"\"\n\"une phrase \"\n\"coupée\"\nmsgstr \"\"\n\"a split \"\n\"sentence\"\n\n" +
		"msgid \"vide\"\nmsgstr \"\"\n"
	if err := os.WriteFile(path, []byte(po), 0o600); err != nil {
		t.Fatal(err)
	}
	cat, err := loadCatalogue(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := cat["une phrase coupée"]; got != "a split sentence" {
		t.Errorf("continuation lines not joined: %q", got)
	}
	if _, ok := cat["vide"]; ok {
		t.Error("an empty msgstr must not be recorded as a translation")
	}
}

func TestScanTargetsResolvesSectionTitles(t *testing.T) {
	targets, err := scanTargets(filepath.Join(repoRoot(t), "doc", "source", "cmd_mode.rst"))
	if err != nil {
		t.Fatal(err)
	}
	if got := targets["cmd_filter"]; got == "" {
		t.Fatalf("cmd_filter target not resolved: %#v", targets)
	}
}
