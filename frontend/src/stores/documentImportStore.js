import { writable } from 'svelte/store';

/**
 * L'assistant d'import de document : le Relevé en cours (texte JSON, tel que
 * le rendent AnalyzeDocument et ConfirmDocumentReleve), ce que le backend en
 * dit (résumé, entrées à vérifier) et les choix de la personne.
 *
 * @typedef {Object} DocumentImportState
 * @property {'idle'|'reading'|'review'|'importing'|'done'} phase
 * @property {'verify'|'import'} step l'étape montrée une fois le document lu : la vérification, puis
 *   l'import, qui a son écran à lui
 * @property {string} path
 * @property {string} releve
 * @property {any} summary
 * @property {{items: any[], refused: number[], fallbackRanks: number[]}} review
 * @property {boolean} acceptComplete
 * @property {boolean} fallback
 * @property {string} collection
 * @property {any} result
 * @property {string} error
 * @property {{stage?: string, page: number, pages: number, diagrams: number, startedAt: number}|null} progress la lecture en cours, rendue par `document-analyze:progress`
 * @property {SheetEntry[]} sheet chaque entrée du Relevé, telle que la rend DocumentSheet
 * @property {SheetFilter[]} filters les compteurs cochés sur la planche, cumulés (aucun : toutes les entrées)
 * @property {string[]} causes les causes de doute cochées, cumulées (aucune : toutes)
 * @property {number} rank l'entrée montrée sur la planche (0 : aucune)
 * @property {number} editRank l'entrée dont le plateau éditable s'ouvre au prochain rendu (0 : aucune)
 * @property {number[]} selection les entrées sélectionnées pour une action de masse
 * @property {boolean} advance après un verdict, la planche passe à la suivante à traiter
 * @property {{label: string, verdicts: EntryVerdict[], changes?: ReplayChange[], replay?: SheetReplay|null, releve?: string, count?: number}|null} undo les verdicts
 *   d'avant la dernière action de masse, le Relevé d'avant la dernière écriture de contexte de masse (releve, sur count entrées), ou les changements qui défont la dernière correction rejouée (et sa proposition, rendue
 *   par Ctrl+Z pour la refaire)
 * @property {SheetReplay|null} replay la dernière correction, devenue une règle que la famille de l'entrée corrigée peut rejouer
 *   (ProposeDocumentReplay), même quand elle n'a personne à changer ; null quand elle ne se généralise pas
 * @property {Calibrating|null} calibration l'étape temporaire du repli assisté, null hors d'elle
 * @property {Adding|null} adding l'étape temporaire qui ajoute un diagramme manqué, null hors d'elle
 * @property {LiveReading|null} live le Relevé des pages lues pendant la lecture, vérifiable avant la fin ; null hors d'elle
 * @property {LiveCarried|null} carried ce que le Relevé final a repris des décisions prises pendant la lecture
 * @property {string|null} liveWarning l'erreur qui dit pourquoi la planche de lecture ne suit plus les Relevés livrés ; null quand elle les suit
 */

/**
 * Pendant la lecture, le Relevé des pages lues (`document-analyze:live`). `provisional` nomme les
 * étapes de fin de lecture qui peuvent encore changer ses entrées (vide : chaque entrée est
 * lue comme la fin la rendra) ; chaque entrée de `sheet` porte alors `provisional`. `defaults`
 * propose le contexte par défaut et le sens de jeu dès qu'ils sont appris.
 * @typedef {{releve: string, sheet: SheetEntry[], pages: number, of: number, provisional: string[], defaults: any}} LiveReading
 */

/**
 * Ce que CarryDocumentVerdicts a porté : les entrées décidées, celles que la lecture finale lit
 * autrement (`reread`, leur verdict retiré), les rangs perdus (diagramme absent de la lecture
 * finale), le contexte et le sens de jeu confirmés, ou à reconfirmer quand la lecture finale les
 * a appris autrement ; `warning` dit pourquoi rien n'a été porté.
 * @typedef {{entries: number, reread: number, lost: number[]|null, defaults: boolean, direction: boolean, defaultsChanged: boolean, directionChanged: boolean, warning?: string}} LiveCarried
 */

/**
 * Un diagramme que la lecture a manqué : la personne en désigne la zone sur la page entière, que
 * Go relit avec le même lecteur (AddDocumentDiagram) ; la zone est en fractions de la page.
 * @typedef {{page: number, image: string, zone: {x: number, y: number, w: number, h: number}|null}} Adding
 */

/**
 * Le repli assisté : sur une page montrée en entier, les gestes que la personne choisit de
 * faire ; chaque place est une fraction de la page (document.Calibration).
 * @typedef {{x: number, y: number}} PagePoint
 * @typedef {'field'|'bottom'|'top'|'home'|'stack'|'pips'} CalibrationGesture
 * @typedef {{field?: {x: number, y: number, w: number, h: number}, bottom?: PagePoint, top?: PagePoint, home?: 'left'|'right', stackBase?: PagePoint, stackTop?: PagePoint, stackCount?: number, pips?: PagePoint}} CalibrationMarks
 * @typedef {{page: number, image: string, gesture: CalibrationGesture, marks: CalibrationMarks}} Calibrating
 */

/**
 * Le rendement de la lecture est bas : peu de diagrammes, ou la moitié incertains, ou moins
 * d'un quart sûrs ou complets. L'assistant propose alors le repli assisté, sans l'exiger.
 * @param {any} summary le résumé de Go (document.Summary)
 */
export function lowYield(summary) {
    if (!summary) return false;
    const n = summary.entries ?? 0;
    return n < 3 || (summary.uncertain ?? 0) * 2 >= n || ((summary.sure ?? 0) + (summary.complete ?? 0)) * 4 < n;
}

/**
 * @typedef {'sure'|'complete'|'to-verify'|'uncertain'|'verified'|'sampled'|'rejected'} SheetFilter
 * @typedef {''|'verified'|'sampled'|'rejected'} Verdict
 * @typedef {{rank: number, verdict: Verdict, position?: string}} EntryVerdict
 * @typedef {{field: string, point?: number, value: string}} ReplayValue
 * @typedef {{rank: number, from: string, to: string, fields: string[], source?: number, values?: ReplayValue[], undo?: boolean}} ReplayChange
 * @typedef {{field: string, reason: string, shape: string, value: string}} ReplayRule
 * @typedef {{rank: number, family: number, judged: number, unread: number, rules: ReplayRule[], changes: ReplayChange[]}} SheetReplay
 * @typedef {{from: number, values: ReplayValue[]}} ReplayMark
 * @typedef {{rank: number, page: number, reference: string, position: string, state: 'sure'|'to-verify'|'uncertain', verified: boolean, sampled?: boolean, rejected?: boolean, complete?: boolean, fields: string[], reasons?: Record<string, string>, replayed?: ReplayMark[], rect?: {x: number, y: number, w: number, h: number}, provisional?: boolean}} SheetEntry
 */

/** Les compteurs de la planche, dans l'ordre où elle les montre. */
export const SHEET_FILTERS = /** @type {const} */ (['to-verify', 'uncertain', 'complete', 'sure', 'verified', 'sampled', 'rejected']);

/**
 * Ce qui reste à traiter : ni sûr, ni jugé par une personne. Une entrée de 15 + 15 pions lus
 * sans doute (complete) n'en est pas : l'import la prend sur une case, avec les sûres.
 */
export const TO_TREAT = /** @type {SheetFilter[]} */ (['to-verify', 'uncertain']);

/**
 * Les filtres que la planche montre, chacun réunissant des compteurs ; ensemble, ils couvrent
 * chaque compteur une fois, pour que toute entrée reste joignable par un filtre.
 * @typedef {'to-verify'|'verified'|'unseen'|'rejected'} SheetGroup
 * @type {Record<SheetGroup, SheetFilter[]>}
 */
export const SHEET_GROUPS = {
    'to-verify': TO_TREAT,
    verified: ['verified', 'sampled'],
    unseen: ['sure', 'complete'],
    rejected: ['rejected']
};

/**
 * Le filtre dont les compteurs sont exactement ceux cochés ; '' pour aucun (toutes les entrées)
 * ou pour un mélange qu'aucun filtre ne nomme.
 * @param {SheetFilter[]} filters
 * @returns {SheetGroup|''}
 */
export function groupOfFilters(filters) {
    for (const [g, fs] of Object.entries(SHEET_GROUPS)) {
        if (fs.length === filters.length && fs.every((f) => filters.includes(f))) return /** @type {SheetGroup} */ (g);
    }
    return '';
}

/**
 * Le compteur d'une entrée : un verdict l'emporte sur l'état lu ; une entrée à vérifier
 * de 15 + 15 pions lus sans doute a le sien.
 * @param {SheetEntry} e
 * @returns {SheetFilter}
 */
export function sheetCategory(e) {
    if (e.rejected) return 'rejected';
    if (e.verified) return 'verified';
    if (e.sampled) return 'sampled';
    if (e.complete && e.state === 'to-verify') return 'complete';
    return e.state;
}

/**
 * @param {SheetEntry} e
 * @returns {Verdict}
 */
export function verdictOf(e) {
    if (e.verified) return 'verified';
    if (e.sampled) return 'sampled';
    if (e.rejected) return 'rejected';
    return '';
}

/** @param {SheetEntry} e */
export function toTreat(e) {
    return TO_TREAT.includes(sheetCategory(e));
}

/**
 * Les entrées sous les filtres : un compteur coché au moins, et une cause cochée au moins
 * parmi les champs à comparer.
 * @param {SheetEntry[]} sheet
 * @param {SheetFilter[]} filters
 * @param {string[]} causes
 */
export function shownEntries(sheet, filters, causes) {
    return sheet.filter((e) => (filters.length === 0 || filters.includes(sheetCategory(e))) && (causes.length === 0 || e.fields.some((f) => causes.includes(f))));
}

/**
 * La taille de l'échantillon d'une famille : 10, 20 au-delà de 200 entrées, toute la
 * famille quand elle est plus petite.
 * @param {number} n
 */
export function sampleSize(n) {
    return Math.min(n, n > 200 ? 20 : 10);
}

/** @returns {DocumentImportState} */
export function initialDocumentImport() {
    return {
        phase: 'idle',
        step: 'verify',
        path: '',
        releve: '',
        summary: null,
        review: { items: [], refused: [], fallbackRanks: [] },
        // Les sûres non vues s'importent par défaut : l'étape Import les montre sur une case.
        acceptComplete: true,
        fallback: false,
        collection: '',
        result: null,
        error: '',
        progress: null,
        sheet: [],
        filters: [],
        causes: [],
        rank: 0,
        selection: [],
        calibration: null,
        adding: null,
        // Rang d'une entrée ajoutée sans position, dont la planche ouvre le plateau éditable.
        editRank: 0,
        advance: true,
        undo: null,
        replay: null,
        live: null,
        carried: null,
        liveWarning: null
    };
}

export const documentImportStore = writable(initialDocumentImport());
