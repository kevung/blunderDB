import { writable } from 'svelte/store';

export const showImportProgressModalStore = writable(false);
export const importModalModeStore = writable('analyzing'); // 'analyzing', 'preview', 'committing', 'completed'
/**
 * What the merge of a file would do, read before committing it. mergeIDs and skipIDs are the
 * positions of the active base it would merge into or leave untouched, so their counts open them.
 * @typedef {{ toAdd: number, toMerge: number, toSkip: number, total: number, matches: number,
 *   matchesKnown: number, importPath: string, mergeIDs: number[], skipIDs: number[] }} ImportAnalysis
 */
/** @returns {ImportAnalysis} */
export function emptyImportAnalysis() {
    return { toAdd: 0, toMerge: 0, toSkip: 0, total: 0, matches: 0, matchesKnown: 0, importPath: '', mergeIDs: [], skipIDs: [] };
}
export const importAnalysisStore = writable(emptyImportAnalysis());

/**
 * The account of a merge once committed.
 * @typedef {{ added: number, merged: number, skipped: number, total: number, matches: number,
 *   matchesKnown: number, directions: number, rencontres: number, livingCollectionsFrozen: string[],
 *   livingCollectionsOnManual: string[], unreadable: string[], analysesSkipped: number, filtersLeftInFile: number,
 *   tournaments: number, collections: number, lessons: number, decks: number, filters: number,
 *   createdPositionIDs: number[] }} ImportResult
 */
/** @returns {ImportResult} */
export function emptyImportResult() {
    return {
        added: 0,
        merged: 0,
        skipped: 0,
        total: 0,
        matches: 0,
        matchesKnown: 0,
        directions: 0,
        rencontres: 0,
        livingCollectionsFrozen: [],
        livingCollectionsOnManual: [],
        unreadable: [],
        analysesSkipped: 0,
        filtersLeftInFile: 0,
        tournaments: 0,
        collections: 0,
        lessons: 0,
        decks: 0,
        filters: 0,
        createdPositionIDs: []
    };
}
export const importResultStore = writable(emptyImportResult());
// The families the merge of a file leaves in it (transfer keys, ADR-0125); null until the drawer
// has read the merge's defaults.
export const importWithoutStore = writable(/** @type {string[] | null} */ (null));

export const showFileImportModalStore = writable(false);
export const fileImportModeStore = writable('idle'); // 'idle', 'importing', 'completed'
export const fileImportTotalFilesStore = writable(0);
export const fileImportCurrentIndexStore = writable(0);
export const fileImportCurrentFileStore = writable('');
export const fileImportResultsStore = writable(
    /** @type {{ succeeded: number, failed: number, skipped: number, errors: { file: string, message: string }[] }} */ ({ succeeded: 0, failed: 0, skipped: 0, errors: [] })
);

// The end-of-import report (PR, worst decisions, flagged and unjudged counts). null when an import
// could not record a batch: a convenience whose absence must never look like a failure.
export const fileImportReportStore = writable(/** @type {import('../../wailsjs/go/models').domain.ImportBatch | null} */ (null));

// The batch's per-file journal, one line per file with its last outcome (new, duplicate, enriched,
// error). Empty when no batch could be recorded.
export const fileImportJournalStore = writable(/** @type {any[]} */ ([]));
// {batchID, files} of an import the user stopped, what "Resume" needs; null otherwise.
export const fileImportInterruptedStore = writable(/** @type {{ batchID: number, files: string[] } | null} */ (null));

// The pipeline's progress (files, positions, bytes, rate, ETA), null before the first event.
export const fileImportProgressStore = writable(null);
// The import goes on behind a status-bar chip while the user keeps working.
export const fileImportMinimizedStore = writable(false);

// The library group the file import in flight writes into: its progress and its report belong to
// that group, shown when it is on screen.
export const fileImportGroupStore = writable(0);

// A file import is in flight: one at a time, since its progress, report and cancel are these
// stores. A second one is refused; the watched folder waits for it to end.
export const fileImportBusyStore = writable(false);
