---
name: release-blunderdb
description: >-
  Drive a full blunderDB release: audit the Sphinx docs for staleness across all
  9 languages (French source + 8 gettext translations), check they stay strictly
  factual (no roadmap, no "coming soon"), add the release's section to the version
  history page (FR source + every translation) with the new user-facing features
  only, cut the version with scripts/release.sh, and publish a
  changelog-style GitHub release with gh. Use when the user asks to "release",
  "faire une release", "publier une version", "cut a release", or "release
  blunderDB <version>".
---

# Release blunderDB

This skill performs an end-to-end release of blunderDB. A release is **outward
facing and hard to reverse** (it pushes a tag that triggers a CI matrix build and
publishes binaries + docs). So: gather everything, show the user the plan and the
diffs, and get explicit confirmation **before** pushing the tag or creating the
GitHub release. Never push or publish silently.

Work from the repo root (`/home/unger/src/blunderDB`). All shell snippets assume
that cwd.

## What a release consists of

1. **Doc pass** — make sure the Sphinx docs are up to date in **all 9 languages**:
   the French source plus the 8 gettext translations (en, de, el, es, fi, it, ja,
   ru). New/changed features documented in the French source and translated in
   every catalog. It includes an **inventory gate**
   (`scripts/doc-inventory.sh`): every command the binary answers to must be
   named everywhere a user looks, this release's features and the older ones
   alike.
2. **Version history page** — add a new section mentioning **only the new
   user-facing features** (not refactors, CI fixes, internal plumbing), updated in
   the **French source and every translation**.
3. **Linux packaging metadata** — add the new version to the AppStream
   `<releases>` list (shown in software centers for the `.deb`/`.rpm`/Flatpak).
   Applies to **every** release, patches included.
4. **Cut the version** via `scripts/release.sh`.
5. **GitHub release notes** — write a changelog-style description (**in English**)
   and publish it with `gh`.

Then, **after** the release is published, the AUR package and the Homebrew
tap both republish automatically if their secrets are set (Phase 5); the
committed Flatpak manifest already updated itself in step 4, as part of
`scripts/release.sh`.

Do them in this order. Steps 1–3 are committed *before* the release commit so the
tag captures up-to-date docs and packaging metadata.

---

## Phase 0 — Orient and decide the version

Run these first and read the output:

```bash
./scripts/release.sh --check                 # current conf.py / metaStore.js / latest tag
git tag --sort=-creatordate | head -5        # recent tags
git log "$(git describe --tags --abbrev=0)"..HEAD --oneline   # commits since last release
git status                                    # working tree must be clean before releasing
```

From `git log <lastTag>..HEAD`, build the list of **user-facing changes**. Use the
conventional-commit prefixes as a guide:

- `feat(...)` → a new feature → belongs in the changelog and probably needs docs.
- `fix(...)` → a user-visible bug fix → mention if it matters to users.
- `docs`, `refactor`, `chore`, `ci`, `test`, `build` → **exclude** from the
  feature changelog (they are not new features). The user was explicit: the
  history page lists **new functionalities only**.

Decide the new version number with semver against the *current* version:

- New features, backward compatible → bump **minor** (X.**Y+1**.0).
- Only bug fixes → bump **patch** (X.Y.**Z+1**).
- Breaking change → bump **major**.

**Patch releases skip the changelog table.** If the bump is a patch (X.Y.Z, Z>0),
**skip Phase 2 entirely** — the history page in the docs lists only X.Y.0
(minor/major) releases, never patches. Do Phase 1 (if any doc prose needs fixing),
then go straight to Phase 3 with `scripts/release.sh <ver>` (no `--changelog`), and
write the English GitHub release notes in Phase 4.

If the change set touches the SQLite schema, remember `DatabaseVersion` in
`pkg/blunderdb/domain/` is **independent** of the release version — it is bumped
in its own commit alongside a migration, not by this skill. Do not conflate them.

**Confirm the version number with the user** (propose one, let them override)
before doing anything that writes files. Use AskUserQuestion if unsure.

---

## Phase 1 — Documentation audit (all 9 languages)

**i18n model (important — verify it still holds, but this is how the repo works):**

- **French is the source language.** All human-written content lives in the
  `doc/source/*.rst` files **in French** (`conf.py`: `language = 'fr'`,
  `gettext_compact = False`).
- **The other 8 languages are gettext translations**, not parallel `.rst` trees.
  The full set is defined once in `conf.py` as `LANGUAGES` and mirrored in
  `doc/build.py` as `LANG`: **fr** (source) + **en, de, el, es, fi, it, ja, ru**
  (translations). Each `source/<name>.rst` has a catalog at
  `doc/source/locale/<code>/LC_MESSAGES/<name>.po` whose `msgstr` entries hold the
  translated text. (`locale/fr/LC_MESSAGES/*.po` also exists but is mostly empty
  because French is the source.)
- `doc/build.py` loops `LANG`, building HTML (`sphinx-build -b html -D
  language=<code>`) and the LaTeX/PDF for each. It exports `BLUNDERDB_DOC_LANG`
  so `conf.py` can pick per-language PDF fonts/engine (**ja** uses upLaTeX +
  dvipdfmx; **el/ru** pin GNU FreeFont under XeLaTeX; the Latin languages use the
  default XeLaTeX setup). GitHub Pages publishes from `gh-pages` on tag push, so
  docs must be correct *before* the tag. The in-page language switcher
  (`_templates/versions.html`) is driven by `conf.py`'s `html_context['languages']`
  — every code in `LANGUAGES` gets a link, and each `../<code>/index.html` target
  must exist (i.e. that language must be built) or the link 404s.

So **"update the docs in every language" concretely means:** edit the French
`.rst`, then update the matching `msgstr` in **all 8** translation catalogs
(`locale/<code>/LC_MESSAGES/<name>.po`) for any new/changed strings. Do **not**
look for non-French `.rst` files — there aren't any. The PDF download link on the
download page is per-language: each catalog's `msgstr` for that sentence should
reference its own `|latest_<code>_pdf|` substitution (all 9 are defined in
`conf.py`'s `rst_prolog`).

> **Translation quality caveat.** The non-French translations were seeded by LLM
> and the maintainer cannot proofread ja/fi/ru/el. Treat empty/`fuzzy` `msgstr`
> as the source of truth for what still needs human attention, and surface the
> per-language staleness report (step 4 below) so the user can decide whether to
> ship or defer a given language.

Steps:

1. Confirm the layout hasn't changed (the language set lives in two places that
   must agree):

   ```bash
   grep -nE "LANGUAGES|language|locale|gettext" doc/source/conf.py
   grep -n "LANG =" doc/build.py
   ls doc/source/locale/                 # one dir per translated language
   ```

2. For each user-facing change since the last tag (the `feat`/`fix` set from
   Phase 0), make sure the feature is documented in the relevant French `.rst`
   (`manuel.rst`, `guide_utilisateur.rst`, `cmd_mode.rst`, `cli.rst`,
   `raccourcis.rst`, `stats_parity.rst` and the *Panneau Stats* section of
   `manuel.rst`, `faq.rst`, the `annexe_*.rst`, etc.). Add or fix
   the French prose first. Keep each file ≤500 lines (project rule); split if
   needed.

   **Also audit the developer docs** — they have no other forcing function and
   have drifted for whole release cycles before. Re-verify each factual claim
   in `CLAUDE.md` (and the directory `CLAUDE.md` files) against the code,
   minimally: every named file, symbol, script and test still exists (`grep`
   a few), and the annex names the current schema once
   (`grep -n "2\.[0-9]*\.[0-9]" doc/source/annexe_db_scheme.rst`). `CLAUDE.md`
   deliberately states no version number, so it has none to drift. Same for
   `CLI_USAGE.md` vs `internal/cli/` (every subcommand and flag), and the
   package doc of `pkg/blunderdb/storage/storage.go` (it is the architecture
   reference). Fix drift *now*, in this release's doc commit.

3. **Inventory gate — is every command actually written down?** A command can
   be dispatched, tested and described in `cli.rst` and still be invisible to
   someone who only has the application. `trash` shipped that way; so did
   `collection filter`, dispatched but absent from the sub-command list of the
   page that is supposed to enumerate them. Documenting *this release's*
   features (step 2) does not catch a command that shipped two releases ago
   and was never written down — nothing re-reads the old ones. This does:

   ```bash
   scripts/doc-inventory.sh
   ```

   It compares `handlers()` and the `<cmd>Handlers()` tables — the code's own
   sources of truth, never a list of its own — against `blunderdb help`
   (`printUsage`), the hand-written sections of `CLI_USAGE.md` and the
   sub-command lists of `cli.rst`. **Block the release while it exits
   non-zero**, and fix by adding the missing text, never by widening the
   script: each gap it reports is a command a user cannot discover.

   The script deliberately covers only what no test already holds. Run the
   guards that hold the rest, since a stale one fails here rather than in CI:

   ```bash
   go test ./cmd/help-gen ./internal/cli    # the in-app help and cli.rst
   cd frontend && npx vitest run src/__tests__/commandVocabulary.sync.test.js \
       src/__tests__/helpVocabulary.sync.test.js \
       src/__tests__/keyboardShortcuts.sync.test.js
   ```

   A new shortcut, command or panel that these do not reach — a modal, a
   button, a tab — is checked by eye against `manuel.rst` and
   `raccourcis.rst`. The in-app help is a rendering of those two plus
   `cmd_mode.rst` (ADR-0034), so writing them is what puts the feature in
   front of the user; there is no second place to also write it.

4. **Factuality gate.** The documentation describes the published version, in
   the present tense, and nothing else (`doc/CLAUDE.md`): no
   announcement, no "not yet", no command that does not work today. The
   future lives on GitHub (milestones, Discussions) and the docs point there
   from `a_propos.rst` only. Grep the French sources for the tell-tale
   phrases and rewrite every hit as a statement of what ships — or delete it:

   ```bash
   grep -nE "à venir|en préparation|pas encore (publié|soumis|disponible)|une fois (publié|créé)|sera (publié|disponible|ajouté)|prochainement|bientôt|prévu(e|s)? (pour|dans)" doc/source/*.rst
   ```

   Read each hit: « bientôt » inside an Anki rating label or « prévu » in an
   FSRS sentence is vocabulary, not a promise — leave those. **Block the
   release while a real promise remains.** Never add a roadmap page back
   (one was tried in H.11 and removed four days later).

   The mirror image of a promise is a sentence that dates itself against an
   earlier release: « passe **désormais** par une corbeille » describes a
   change, not the software, and reads as stale the day the reader has never
   known anything else. `historique.rst` is the one page where it belongs —
   comparing versions is its whole job — so it is excluded:

   ```bash
   # \b before « à » is what keeps « déjà présent » out of the results.
   grep -nE "désormais|dorénavant|\bà présent" \
       $(ls doc/source/*.rst | grep -v historique.rst)
   ```

   Rewrite each hit in the present (« passe par une corbeille »), and mind
   that the eight translations carry their own word for it — *now*, *jetzt*,
   *πλέον*, *ahora*, *nyt*, *ora*, *ようになった*, *теперь* — which must go
   with the French one, or the page still announces in eight languages.

5. Regenerate **all** translation catalogs so new/changed French strings get
   fresh `msgid` entries, then translate them. Use the repo script and nothing
   else — it keeps the gettext output path relative and repairs the
   `python-format` flag msgmerge re-adds (`doc/CLAUDE.md`):

   ```bash
   source .venv/bin/activate
   scripts/doc-po-update.sh
   ```

   Then **check translation freshness per language** — this is the "verify the
   translations are up to date" step. Empty or `#, fuzzy` `msgstr` are the strings
   that still need work after the French source changed:

   ```bash
   # NB: msgattrib takes ONE file at a time — loop per .po, don't glob.
   for lang in en de el es fi it ja ru; do
     empty=0
     for f in doc/source/locale/$lang/LC_MESSAGES/*.po; do
       c=$(msgattrib --untranslated "$f" 2>/dev/null | grep -c '^msgid "')
       empty=$((empty + c - 1))   # -1 drops the header msgid "" msgattrib always emits
     done
     fuzzy=$(grep -rl '#, fuzzy' doc/source/locale/$lang/LC_MESSAGES/ 2>/dev/null | wc -l)
     echo "$lang: ~$empty untranslated entries, $fuzzy file(s) with fuzzy strings"
   done
   ```

   (`msgattrib` ships with gettext; if absent, fall back to
   `grep -c '^msgstr ""$' …` per file.) Fill in the `msgstr` for every new/changed/`fuzzy`
   entry in each affected `doc/source/locale/<code>/LC_MESSAGES/<name>.po`,
   translating accurately in the house style of the surrounding entries; clear the
   `#, fuzzy` flag once a `msgstr` is done. **Report the per-language counts to the
   user** — if some language can't be fully translated this cycle, that's a
   conscious call (it falls back to French for the untranslated strings), not a
   silent gap.

6. Build to confirm nothing is broken — this builds **all 9 languages** (HTML +
   PDF):

   ```bash
   cd doc && python build.py    # needs doc/requirements.txt (use the doc/.venv); LaTeX only for the PDF
   ```

   The Japanese PDF needs upLaTeX + `texlive-lang-cjk`/`texlive-lang-japanese`;
   el/ru PDFs need `fonts-freefont-otf` (CI installs all of these). If only the
   LaTeX/PDF step fails locally for missing TeX deps, that's acceptable — note it
   to the user rather than blocking; CI on the tag does the authoritative build.
   Known minor issue: the `✗` (U+2717) glyph in the stats-parity table is absent
   from the Japanese CMap and renders as a warning — cosmetic, not fatal. The
   `doc/build/` output is git-ignored — don't commit it.

---

## Phase 2 — Version history page (FR source + all translations)

> **MAJOR/MINOR RELEASES ONLY — skip this entire phase for patch releases.**
> The history page lists only **X.Y.0** (minor/major) releases. A patch/fix
> release (X.Y.Z with Z>0, e.g. `0.26.1`) gets **no section** — no FR text, no
> `.po` retranslation. The user considers patches too minor for the page; it is
> a high-level feature history, not an exhaustive log. For a patch release,
> jump straight from Phase 1 to Phase 3, run `scripts/release.sh <ver>`
> **without** `--changelog` (it refuses to touch the page for a patch anyway),
> and still write the English GitHub release notes in Phase 4.

The version history is its own page, `doc/source/historique.rst` (French
source; label `historique`, last-but-one entry of the *Annexes* toctree). The
front page `index.rst` carries **no** changelog and no "latest version" block
— don't put one back. Each release is a section, newest first, whose body is a
bulleted list, **one bullet per change**, so a later correction (a typo, a
late addition) invalidates one translated string and not the whole release:

```rst
0.36.0 (2026-09-05)
-------------------

- Le binaire **maigrit de 7,3 Mo** : …
- **Les tournois se remplissent à l'import** : …
- Voir :ref:`cli`, :ref:`headless` et :ref:`manuel`.
```

Heading = `X.Y.0 (YYYY-MM-DD)` with a `-` underline of the same length. There
is **only one page, in French**; each language's rendering comes from its
gettext catalog `doc/source/locale/<code>/LC_MESSAGES/historique.po` (Sphinx
extracts each bullet as a translatable string). So the changelog work =
**French section in `historique.rst`** plus the `msgstr` for every new bullet
in **every** `locale/<code>/LC_MESSAGES/historique.po` (en, de, el, es, fi,
it, ja, ru).

Steps:

1. **Write the bullets** — user-facing, listing **only the new features** from
   Phase 0 (exclude refactors/CI/test/chore), in the same tone as the recent
   sections; one bullet per feature, a last bullet of `:ref:` pointers where
   the existing sections have one, and a final "Corrections notables" bullet
   if there are user-visible fixes. Write them in **French** (source). Present
   tense, facts only (Phase 1 step 3 applies to this page too).

2. **Add the French section.** Either:
   - let `scripts/release.sh <version> --changelog "<one French bullet>"`
     insert it in Phase 3 — it creates the heading and **one** bullet before
     the newest existing section, fine for a single-line entry, **or**
   - add it by hand now (the usual case: several bullets). Match the heading
     format and underline length exactly.

   Show the user the resulting section before committing.

3. **Add every translation.** After the French section exists, regenerate and
   translate all catalogs:

   ```bash
   source .venv/bin/activate
   scripts/doc-po-update.sh       # regenerates the eight catalogues, then repairs
   ```

   Then set the `msgstr` for every new bullet (and any other new/`fuzzy`
   entry) in **each** `doc/source/locale/<code>/LC_MESSAGES/historique.po`,
   matching the wording style of previous entries in that language. This is
   the step that keeps every version history in sync — don't skip it.
   `scripts/doc-i18n-check.sh` must end on "all translations complete".

4. Commit the doc + changelog work **before** cutting the release, e.g.
   `docs(release): update docs and changelog (9 languages) for <version>`.
   (release.sh warns on a dirty tree; committing first keeps the `Release
   <version>` commit clean.) If you let release.sh insert the French section in
   Phase 3, do the `.po` translations + commit either right after, or fold it
   into the release commit — just make sure the pushed tag contains every
   language. Releases go out from `main`; only branch first if the user isn't
   on the intended branch.

---

## Phase 2a — Interface strings (all 9 languages)

The Sphinx audit above covers the *manual*. The **interface** has its own
translations, in `frontend/src/i18n/locales/<code>.json` — nine files, same nine
languages, no gettext involved.

A key used in a component but absent from the JSON does not fail anything: the
engine falls back to English, then to **the key itself**, and the user reads
`export.descMany` in the middle of a sentence. That shipped unnoticed once, in
the export dialog's summary.

`frontend/src/__tests__/i18nKeys.sync.test.js` guards this and runs with `npm
test`, so CI catches new gaps. At release time, do two things it cannot do:

1. **Shrink `KNOWN_GAPS`.** That list holds keys that were already missing when
   the guard was written — real defects, each one a status message showing raw
   text. Fix a few every release rather than letting the list calcify. The test
   fails if an entry is fixed but left in the list, so it cannot drift the other
   way.

2. **Check for *untranslated* strings, not just missing ones.** The guard only
   proves a key exists in each file; it cannot tell that a French `msgstr` was
   copied verbatim into `ja.json`. Spot-check the sections touched by this
   release:

   ```bash
   cd frontend && python3 - <<'EOF'
   import json, io
   en = json.load(io.open('src/i18n/locales/en.json', encoding='utf-8'))
   def flat(d, p=''):
       for k, v in d.items():
           yield from flat(v, f'{p}{k}.') if isinstance(v, dict) else [(p + k, v)]
   base = dict(flat(en))
   for lang in ['fr','de','el','es','fi','it','ja','ru']:
       other = dict(flat(json.load(io.open(f'src/i18n/locales/{lang}.json', encoding='utf-8'))))
       same = [k for k, v in other.items() if base.get(k) == v and len(v) > 12]
       print(f'{lang}: {len(same)} chaînes identiques à l\'anglais')
       for k in same[:5]:
           print('   ', k)
   EOF
   ```

   Identical strings are not automatically wrong — proper nouns, `XGID`, `PR`
   and short labels legitimately match — but a long sentence identical to
   English in `ja.json` is untranslated.

---

## Phase 2b — Linux packaging metadata (every release, incl. patches)

The Linux packages (`.deb`/`.rpm` built by `nfpm` in CI, the AUR package, and the
Flatpak) ship an **AppStream metainfo** file,
`build/linux/io.github.kevung.blunderDB.metainfo.xml`. Its `<releases>` list is
what GNOME Software / KDE Discover show as the version history. Add the new
version at the **top** of the list (newest first), dated with the release day:

```xml
  <releases>
    <release version="<version>" date="<YYYY-MM-DD>" />
    ...existing entries...
  </releases>
```

Unlike the Phase 2 changelog table, this is **not** feature-gated — add an entry
for **every** release, patches included (it's a version list, not a feature log).
A bare `version`/`date` entry is enough to pass validation; since #245 every
entry also carries a short English `<description>` (a `<ul>` of 2-4 highlights
for a feature release, a one-line `<p>` for a patch) — condense it from the
Phase 2 changelog bullets, don't retranslate the French prose. Validate:

```bash
appstreamcli validate --no-net build/linux/io.github.kevung.blunderDB.metainfo.xml
```

Commit this with the doc/changelog work (Phase 1–2), before cutting the release,
so the tag captures it. This is the only per-release edit the packaging needs —
the `.deb`/`.rpm` names, the AUR PKGBUILD and the tarballs all derive their
version from the tag automatically in CI.

---

## Phase 2c — Regenerate the benchmark baseline (every release)

`tasks/bench/baseline.txt` is what the nightly `benchstat` job (E.9, #225,
`.github/workflows/nightly.yml`) compares every run against, gated at ±10% on
the sec/op geomean (`scripts/bench-compare.sh`). A baseline that never moves
would eventually compare the machine's current speed against a stale one from
whenever it was last regenerated (a real, intentional perf improvement would
then look like the *baseline* regressed on the next unrelated PR) — regenerate
it at every release, feature or patch, same reasoning as Phase 2b's AppStream
entry (a housekeeping step, not feature-gated):

```bash
go test -bench=. -benchmem -run '^$' -short -count=1 -timeout=5m \
  ./pkg/blunderdb/storage/sqlite/... \
  ./pkg/blunderdb/storage/sqlshared/... \
  ./pkg/blunderdb/engine/grebe/... \
  ./pkg/blunderdb/engine/neural/... \
  > tasks/bench/baseline.txt
```

Takes a few minutes (the SQLite benchmarks dominate). Sanity-check the diff
before committing — a huge swing on a single benchmark, when nothing in this
release plausibly explains it, is more likely a noisy runner than a real
change (this repo's CI runners are shared/variable hardware, unlike whatever
machine last regenerated it); re-run once if a number looks implausible.
Commit `tasks/bench/baseline.txt` with the Phase 2b packaging-metadata commit
(or its own small commit) before cutting the release in Phase 3.

---

## Phase 2c — Screenshots

The documentation gallery — `doc/source/_static/screenshot.png` (the product
page and README hero shot) and `doc/source/img/panel_*.png` (manual and guide)
— is rendered from the real UI on a mocked backend by `make screenshots`
(Playwright, showcase dataset). Nothing regenerates it automatically, and a
panel that changed after its last capture ships a stale picture in nine
languages and nine PDFs. Every X.Y.0:

```bash
make screenshots            # needs the Playwright browsers; BLUNDERDB_E2E_PORT if 5173 is taken
git status --short doc/source/img doc/source/_static
```

Review each changed image (open it — a capture that moved a modal or lost a
panel is a regression, not an update) and commit the set with the
packaging-metadata commit. The `Makefile` says this is "verified at release
time (skill release-blunderdb)": this phase is that verification.

---

## Phase 3 — Cut the version with release.sh

`scripts/release.sh` updates the version string in four places
(`doc/source/conf.py`, `frontend/src/stores/metaStore.js`, `wails.json`, and — if
`--changelog` is given — `doc/source/historique.rst`), then commits `Release <version>`
and creates the `<version>` tag.

The first release after 0.68.0 also dates `rightSince` in
`pkg/blunderdb/engine/former/right_since.go`; check that the diff shows it. The script
commits and tags in one go, so if the release goes out on a later day than it runs,
answer `n` to its "Commit and tag" prompt, set `rightSince` to the publication date,
then commit the files it changed as `Release <version>` and tag by hand
(`git tag -s <version> -m "Release <version>"`, or `git tag <version>` without a signing
key): an analysis received without a schema stamp is taken for an old one
when it is older than this date (ADR-0130). Later releases leave it alone.

Recommended invocation (do **not** auto-push yet so the user can review):

```bash
# If you already inserted the changelog section manually in Phase 2:
./scripts/release.sh <version>

# Or let it insert a one-bullet French changelog section for you:
./scripts/release.sh <version> --changelog "<concise FR feature summary>"
```

The script is interactive (it prints the diff and asks to commit/tag, and prompts
on a dirty tree). Run it in the foreground and let those prompts surface to the
user. **Do not pass `--push` in this step.**

After it creates the commit + tag, show the user:

```bash
git show --stat HEAD          # the Release <version> commit
git tag -l <version>          # confirm the tag exists
```

**Get explicit confirmation, then push** (this is the irreversible, CI-triggering
step):

```bash
git push origin main && git push origin <version>
```

Pushing the tag triggers the CI matrix build (binaries + PDFs) and the gh-pages
docs deploy.

---

## Phase 4 — GitHub release notes (changelog style, via gh)

The tag push triggers the CI matrix build, which **publishes the binaries + PDFs
as a GitHub release** (per CLAUDE.md). So the release usually already exists —
your job is normally to write its **notes**, not create it. Repo:
`github.com/kevung/blunderDB`.

```bash
gh run list --limit 5                # find the build run kicked off by the tag
gh release view <version>            # exists (CI made it)? -> edit notes; missing -> create
```

Write the notes **in English** (project convention — always English, regardless
of what older releases used), in **changelog style** — grouped, terse,
user-facing. A good shape:

```markdown
## blunderDB <version>

### ✨ New features
- <feature 1, user-facing wording>
- <feature 2>

### 🐛 Fixes
- <user-visible fix, if any>

**Full changelog**: https://github.com/<owner>/<repo>/compare/<prevTag>...<version>
```

Derive the bullets from the same `feat(...)`/`fix(...)` set as Phase 0 — keep
internal commits out. Note that the Phase 2 changelog has a French source row;
the GitHub release notes are the **English** rendering of the same feature list —
reuse the English wording you wrote into `locale/en/LC_MESSAGES/historique.po`. Check
`gh release view <prevTag>` for tone/formatting, but the **language is always
English** even if older notes were French.

**Keep the CI's "Installation" block.** The `release` job of `build.yml` opens
the notes with a block between `<!-- installation -->` and
`<!-- /installation -->` (which asset to pick per system, `.sha256`, the ADR
count computed from the checkout). Never retype it and never drop it: read the
current body, keep the block, and put your notes **below** it. If the block is
missing (you are editing before CI finished), leave the top of the file empty —
the job prepends the block itself and keeps whatever notes it finds.

```bash
gh release view <version> --json body -q .body \
  | sed -n '/<!-- installation -->/,/<!-- \/installation -->/p' > /tmp/relnotes.md
echo >> /tmp/relnotes.md
cat /tmp/changelog-notes.md >> /tmp/relnotes.md      # the changelog-style notes above
```

Publish:

```bash
# If CI already created the release, update its notes without clobbering assets:
gh release edit <version> --notes-file /tmp/relnotes.md

# If no release exists yet (e.g. you're not relying on CI to create it):
gh release create <version> --title "blunderDB <version>" --notes-file /tmp/relnotes.md
```

Prefer `--notes-file` over `--notes` for multi-line markdown. If CI is still
building when you check, wait for it (`gh run watch` / `gh run list`) before
editing the release so you don't race the asset upload, or just edit notes (which
doesn't touch assets).

---

## Phase 5 — Downstream packages (after the release is published)

Once the GitHub release exists with its assets (CI uploads the raw binaries,
`.tar.gz`, `.deb`, `.rpm` and `.sha256`), two downstream packages follow.

**AUR (`blunderdb-bin`) — automatic.** `.github/workflows/aur.yml` triggers on the
**tag push** (not `release: published` — a release created by CI's `GITHUB_TOKEN`
never cascades into another workflow), waits up to 30 min for the 4.1 tarball, and
pushes an updated PKGBUILD to the AUR. It only runs if the `AUR_SSH_PRIVATE_KEY` secret is set (otherwise it
no-ops — see `packaging/aur/README.md` for the one-time account/SSH setup). Verify
after the release:

```bash
gh run list --workflow=aur.yml --limit 3      # did it run / succeed?
# then check https://aur.archlinux.org/packages/blunderdb-bin shows the new version
```

If the secret isn't configured (or the run failed), publish manually from an Arch
box: `scripts/aur-publish.sh <version> --push`.

**Other assets CI attaches to the release (since 0.35.0).** The `package-manifests`
job renders and uploads the winget manifests (`blunderDB-winget-manifests-<v>.zip`)
and the Homebrew cask (`blunderdb-<v>.rb`); the `flatpak` job attaches
`blunderDB-<v>.flatpak`; the `docker-serve` job pushes
`ghcr.io/kevung/blunderdb-serve:<v>` and `:latest`.

**Homebrew tap (`blunderdb-bin`-style, since #245) — automatic, same pattern
as AUR.** `.github/workflows/homebrew-tap.yml` triggers on `workflow_run` and
pushes the rendered cask to `kevung/homebrew-tap`. It only runs if the
`HOMEBREW_TAP_TOKEN` secret is set AND the tap repository exists (neither
does until a human creates them once — `packaging/homebrew/README.md` §2-3);
otherwise it no-ops. Verify:

```bash
gh run list --workflow=homebrew-tap.yml --limit 3
```

If the secret isn't configured (or the run failed), publish manually: copy
the `blunderdb-<v>.rb` release asset into the tap by hand (see the README).

**winget — stays a human step.** Submitting to `microsoft/winget-pkgs` is a
pull request against a Microsoft repository reviewed by humans; see
`packaging/winget/README.md`.

**Flatpak — the tracked manifest updates itself, Flathub submission does
not.** `scripts/release.sh` (Phase 4) rewrites
`packaging/flatpak/io.github.kevung.blunderDB.yml`'s `url`/`sha256` to the
latest already-published release on every cut, so the committed template is
always buildable with a plain `flatpak-builder` — nothing to do here. CI's
`flatpak` job doesn't read that file anyway (it renders its own copy against
the tarball it just built). Submitting to **Flathub** itself needs a
from-source, fully offline build (Go/npm vendoring) — a materially
different manifest, tracked as a separate, multi-week human effort in
`tasks/BACKLOG.md` (`docs/recherche/P16-distribution-desktop.md` has the
recipe). Nothing to do here either.

---

## Final report to the user

Summarize: version released, the doc files touched (French source + which
translation catalogs), the per-language translation-freshness counts, the
changelog section added, the AppStream `<releases>` entry, the tag pushed, the
GitHub release URL, the CI run status/URL, and the AUR publish status (workflow
run + package page, or "skipped — secret not set"). Flag anything skipped (e.g. a
PDF build that needed LaTeX, or a language left partially untranslated) so the
user can follow up.

## Guardrails

- Confirm the version number, and confirm again before the tag **push** and the
  GitHub release publish — both are outward-facing.
- New-features-only in the history page and release notes; exclude refactors,
  CI/build/test/chore commits.
- The history page is **major/minor (X.Y.0) only** — patch releases (X.Y.Z, Z>0)
  get no changelog section and skip Phase 2 entirely. But the AppStream `<releases>`
  entry (Phase 2b) is added for **every** release, patches included.
- GitHub release notes are always written in **English**.
- Keep all 9 languages in lockstep — every feature documented in the French
  source and translated in every catalog (en, de, el, es, fi, it, ja, ru), or the
  per-language gap explicitly surfaced to the user.
- Don't bump `DatabaseVersion` here (it's schema-coupled and independent).
- Don't commit changes to the sample `*.db` files in the repo root.
- Respect the ≤500-line doc rule.
