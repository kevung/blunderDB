/**
 * i18nOrphanKeys.sync.test.js
 *
 * The mirror image of i18nKeys.sync.test.js: instead of guarding against a key the interface
 * asks for and no locale defines, this guards against a key every locale carries that the
 * interface no longer asks for. Those accumulate silently — a panel gets folded into another
 * (filterLibrary.* and most of searchHistory.* survived a full release cycle after their
 * panels merged into SearchPanel) or a field gets renamed — and nobody notices because an
 * unused translation never breaks anything at runtime. They just add 9x translator effort to
 * features nobody sees.
 *
 * "Used" here is deliberately loose: a key counts as referenced if it appears anywhere in the
 * sources as a quoted string literal, not only inside a `$t('...')`-shaped call. Several
 * components look up keys indirectly — a config array holds `{ labelKey: 'tabbedPanel.search' }`
 * and a different line calls `$t(tab.labelKey)` — so a call-site-only scan (like
 * i18nKeys.sync.test.js uses, safe there because it only needs to find keys, not rule every
 * other key out) would flag most of the app's tab/table/tour definitions as orphaned. A loose
 * "does this exact string occur anywhere" check accepts a little false-negative risk (a key
 * that happens to appear in a comment) in exchange for not drowning in false positives.
 *
 * DYNAMIC_PREFIXES covers the remaining case: keys assembled by concatenation at runtime
 * (`$t('cube.verdicts.' + verdict)`), where even the leaf key itself never appears as a
 * literal anywhere — only the prefix does. Discover new ones by grepping the sources for
 * `$t('` (or tr/tMsg/translate/get(t)) followed by a dotted prefix and a `' +`.
 */

import { describe, test, expect } from 'vitest';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import en from '../i18n/locales/en.json';

const SRC = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

// Prefixes of keys built at runtime by string concatenation, so no literal scan can ever see
// the full leaf key used. Every subkey under one of these is assumed live.
const DYNAMIC_PREFIXES = [
    'transcription.assist.progress.step.',
    'transcription.assist.progress.stepTooltip.',
    // TranscriptView and the mode badge: one label per state of a Proposition
    'transcription.assist.state.',
    'transcription.assist.move.problem.',
    'transcription.assist.move.why.',
    // ConfigModal's ArkID tab: one option label per offered value
    'config.arkidBar_',
    'config.arkidForm_',
    'config.boardLabels_',
    // ArkIDSheetModal: one name and one line per field of the notation
    'arkid.fieldName.',
    'arkid.field.',
    // stats/categoryLabels.js and the category components: a token the backend sends
    'stats.catAxis_',
    'stats.catSt_',
    'stats.catHeld_',
    'stats.catSuff_',
    'stats.catPhase_',
    'stats.catPip_',
    'stats.catMetric_',
    // DocumentVerifySheet: `documentImport.sheet.filter.${category}`
    'documentImport.sheet.filter.',
    // DocumentVerifySheet: `documentImport.sheet.owner.${owner}`
    'documentImport.sheet.owner.',
    // DocumentVerifySheet: `documentImport.group.${group}`
    'documentImport.group.',
    'status.captureField.', // services/captureService.js: the field name Go's capture reading sends
    'keyNames.', // utils/keyNames.js: t(`keyNames.${key}`)
    'sync.error.', // services/syncService.js: the kind of failure Go reports
    'sync.skipped.', // SyncSettings.svelte: the direction and reason of a record set aside, by key
    'sync.allowance.axis.', // services/syncService.js: the axis the server names in an exceeded allowance
    'libraryGroups.migrationPhase.', // services/migrationProgress.js: the migration phase Go reports
    'maintenance.line_', // MaintenanceSettings.svelte, StatusBar.svelte: the line's kind Go sends
    'maintenance.hint_', // MaintenanceSettings.svelte: same
    'maintenance.outcome_', // MaintenanceSettings.svelte: a journal row's outcome
    'calculs.end_', // JobsModal.svelte: the end state the registry sends
    'jobs.', // utils/busyMessage.js: the job code Go sends (database.BusyError)
    'board.scene.',
    'report.', // the document's labels are read by the Go report generator (pkg/blunderdb/report), which labels_test.go holds to this catalogue
    'search.filters.',
    'search.filterGroups.',
    'cube.verdicts.',
    'config.bearoffVerdict_',
    'stats.grade.',
    'tournamentReview.verdict_', // TournamentReview.svelte: the verdict of a comparison
    'tournamentReview.pressure_', // the pressure cells, by key
    'tournamentReview.clock_', // the pace cells, by key
    'config.theme_',
    'config.imageExport_',
    'config.boardDirection_',
    'config.pasteOrientation_',
    'config.thresholdPreset_',
    'explain.',
    'stats.gameType_',
    'stats.recurringTheme_',
    'stats.effectVerdict_', // StatsStudyEffect: $t(`stats.effectVerdict_${f.Verdict}`)
    'stats.biases_', // StatsBiases: $t(`stats.biases_${id}_${verdict}`) and the row labels
    'stats.biasesVerdict_',
    'stats.recurringKind_',
    'training.exercise.',
    'training.sources.',
    // La palette de commandes décrit chaque commande du vocabulaire par
    // `palette.cmd.<nom>` (commandPalette.js, commandLabelKey).
    'palette.cmd.',
    // La Direction d'un tournoi (ADR-0047) : l'état, le format nommé et le type de phase sont
    // des CODES du moteur rendus par l'interface — `$t(`direction.state.${state}`)`. C'est
    // exactement le mécanisme qui permet à blunderDB de parler neuf langues d'un moteur qui
    // n'en parle aucune.
    'direction.state.',
    'direction.named.',
    'direction.format.',
    // Les CODES du moteur, rendus par labels.js : `t(`direction.label.${label.kind}`)`. C'est
    // le pivot de toute l'intégration — Nicomaque n'émet aucune phrase, et c'est ici que ses
    // codes deviennent lisibles dans les neuf langues.
    'direction.label.',
    'direction.note.',
    'direction.warning.',
    'direction.section.',
    'direction.reason.',
    'direction.players.states.',
    'direction.bracket.',
    // Changer la configuration en cours de tournoi (#385) : la liste « voici ce qui va
    // changer » nomme chaque réglage par son code, et la raison d'un format figé est un code
    // elle aussi — `t(`direction.change.${change.code}`)`, `t(`direction.lock.${reason}`)`.
    'direction.change.',
    'direction.lock.',
    // Les mots du RENDU de la page d'affichage (#386) : en-têtes de colonne, états d'une table.
    // Ils ne sont jamais lus par le front — ils partent au backend, qui écrit la page en Go et
    // rend `term.<code>` par le même catalogue. Voir `pkg/blunderdb/direction/labeler.go`.
    'direction.term.',
    // La page murale d'une Rencontre (#448) : « {n} rondes annoncées » est écrite par
    // wallpage.go via le même catalogue — jamais lue par le front, qui n'affiche pas
    // cette page. Voir `pkg/blunderdb/direction/wallpage.go`.
    'direction.rencontre.wall.',
    // Les erreurs d'un CSV d'annuaire (#391) sont des CODES rendus par l'interface —
    // `$t(`direction.directory.errors.${e.code}`)` — comme tout ce qui vient du backend.
    'direction.directory.errors.',
    // `$t(`direction.directory.warnings.${w.code}`)` — les doublons d'un CSV collé (#442).
    'direction.directory.warnings.',
    // Le barème d'une section de dotation (#393) : `$t(`direction.settings.scale_${section}`)`,
    // la section étant un identifiant du moteur — all, main, conso, last.
    'direction.settings.scale_',
    'training.refusal.',
    // Les catégories de l'exercice Ouverture : `$t(`training.opening.category.${id}`)`.
    'training.opening.category.',
    // Les modes de l'exercice Ouverture : `$t(`training.opening.modes.${mode}`)`.
    'training.opening.modes.'
];

/**
 * @param {string} dir
 * @returns {string[]}
 */
function sourceFiles(dir) {
    return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
        const full = path.join(dir, entry.name);
        if (entry.isDirectory()) return entry.name === '__tests__' ? [] : sourceFiles(full);
        return /\.(svelte|js)$/.test(entry.name) ? [full] : [];
    });
}

// One blob of every source file's text (i18n/index.js excluded — it's the engine, not a
// consumer, and its generic string handling would make every key look "used").
const allSource = sourceFiles(SRC)
    .filter((/** @type {string} */ f) => !f.includes(path.join('i18n', 'index.js')))
    .map((/** @type {string} */ f) => fs.readFileSync(f, 'utf8'))
    .join('\n');

// Every quoted token of the sources, collected once: a key is referenced exactly when it
// occurs between two identical quotes, which a set lookup answers without rescanning the blob
// for each of the ~2000 keys.
const quotedTokens = new Set(allSource.match(/(?<=')[^'"\s]+(?=')|(?<=")[^'"\s]+(?=")/g));

function isReferenced(/** @type {string} */ key) {
    return quotedTokens.has(key);
}

// Flatten a nested dictionary into a flat list of dotted leaf keys.
function leafKeys(/** @type {Record<string, unknown>} */ dict, prefix = '', /** @type {string[]} */ out = []) {
    for (const [k, v] of Object.entries(dict)) {
        const nk = prefix ? `${prefix}.${k}` : k;
        if (v && typeof v === 'object') leafKeys(/** @type {Record<string, unknown>} */ (v), nk, out);
        else out.push(nk);
    }
    return out;
}

describe('translation keys are not orphaned', () => {
    const defined = leafKeys(en);

    test('every defined key is referenced somewhere, or covered by a dynamic prefix', () => {
        const orphans = defined.filter((key) => !isReferenced(key) && !DYNAMIC_PREFIXES.some((prefix) => key.startsWith(prefix)));
        expect(orphans).toEqual([]);
    });

    test('every dynamic prefix still matches at least one defined key (catches typos/renames)', () => {
        const unmatched = DYNAMIC_PREFIXES.filter((prefix) => !defined.some((key) => key.startsWith(prefix)));
        expect(unmatched).toEqual([]);
    });
});
