import { writable, derived, get } from 'svelte/store';
import { ComputeStats, ComputeRecurringErrors, ComputeStudyPlan, ComputeStudyEffect, ComputeDirectionalBiases, ComputeTrainingStats, GetPlayerTable } from '../../wailsjs/go/database/Database.js';
import { databasePathStore } from './databaseStore.js';
import { dbMutationCounterStore } from './uiStore.js';
import { GetStatsFilter, SaveStatsFilter } from '../../wailsjs/go/main/Config.js';

/** @typedef {import('../../wailsjs/go/models').database.StatsResult} StatsResult the engine result; consumers narrow it field by field */

/**
 * @typedef {{ playerName: string, tournamentIDs: number[], dateFrom: string, dateTo: string, decisionType: number,
 *   matchLength: number[], analysisEngine?: string, minAnalysisDepth?: number }} StatsFilterState
 */

/**
 * The filter in the shape the Wails bindings declare. The Go side decodes its fields without
 * regard to case, so the camelCase state is sent as is.
 * @param {StatsFilterState} f
 * @returns {import('../../wailsjs/go/models').database.StatsFilter}
 */
export function wireFilter(f) {
    return /** @type {any} */ (f);
}

/** The filter of a fresh install, and what "Reset" returns to (the player aside). */
export const defaultStatsFilter = /** @type {Readonly<StatsFilterState>} */ (
    Object.freeze({
        playerName: '',
        tournamentIDs: [],
        dateFrom: '',
        dateTo: '',
        decisionType: -1, // -1 = all, 0 = checker, 1 = cube
        matchLength: [],
        analysisEngine: '',
        minAnalysisDepth: 0
    })
);

/**
 * The one Stats filter every tab, drill-down and incoming link reads. Written only through
 * patchStatsFilter / resetStatsFilter, which also persist it.
 */
export const statsFilterStore = writable(/** @type {StatsFilterState} */ ({ ...defaultStatsFilter }));
export const statsResultStore = writable(/** @type {any} */ (null));
export const statsLoadingStore = writable(false);
export const statsErrorStore = writable(/** @type {any} */ (null));
/** The filter statsResultStore was computed under: a tab drilling into the result asks with it. */
export const statsResultFilterStore = writable(/** @type {any} */ (null));

/** The filter a drill-down asks with: the one the figures on screen were computed under. */
export function drillDownFilter() {
    return get(statsResultFilterStore) ?? get(statsFilterStore);
}

// 'pr' | 'mwc' | 'mwc7'
export const statsMetricStore = writable('pr');
const METRICS = ['pr', 'mwc', 'mwc7'];

/** The Stats panel's inner tab, so a link from another panel can open a given one. */
export const statsTabStore = writable('dashboard');

/** @type {Promise<void> | null} */
let _initPromise = null;
let _initialised = false;
/** What was patched while the saved filter was being read: it is applied over the restored one. */
let _patchDuringInit = {};
/** @type {ReturnType<typeof setTimeout> | undefined} */
let _saveTimer;

/** Config.yaml's shape → the store's. decision_type is a *int in Go: null means all. */
function fromPersisted(/** @type {any} */ p) {
    return {
        playerName: p.player_name ?? '',
        tournamentIDs: p.tournament_ids ?? [],
        dateFrom: p.date_from ?? '',
        dateTo: p.date_to ?? '',
        decisionType: p.decision_type ?? -1,
        matchLength: p.match_length ?? [],
        analysisEngine: p.analysis_engine ?? '',
        minAnalysisDepth: p.min_analysis_depth ?? 0
    };
}

function scheduleSave() {
    clearTimeout(_saveTimer);
    _saveTimer = setTimeout(saveNow, 500);
}

/** A save still waiting on its pause is written at once: closing the window must not lose it. */
export function flushStatsFilterSave() {
    if (_saveTimer === undefined) return;
    clearTimeout(_saveTimer);
    saveNow();
}

if (typeof window !== 'undefined') window.addEventListener('beforeunload', flushStatsFilterSave);

function saveNow() {
    _saveTimer = undefined;
    const f = get(statsFilterStore);
    SaveStatsFilter(
        /** @type {any} */ ({
            player_name: f.playerName,
            tournament_ids: f.tournamentIDs,
            date_from: f.dateFrom,
            date_to: f.dateTo,
            decision_type: f.decisionType === -1 ? null : f.decisionType,
            match_length: f.matchLength,
            metric: get(statsMetricStore),
            analysis_engine: f.analysisEngine,
            min_analysis_depth: f.minAnalysisDepth
        })
    ).catch(console.error); // eslint-disable-line no-console
}

/**
 * Restore the saved filter and metric from Config.yaml, once: later calls return the same
 * promise, so the app start and a link into Stats can both wait on it.
 */
export function initStatsFilter() {
    if (!_initPromise) {
        _initPromise = (async () => {
            try {
                const persisted = await GetStatsFilter();
                if (persisted) statsFilterStore.set({ ...fromPersisted(persisted), ..._patchDuringInit });
                if (persisted && METRICS.includes(persisted.metric)) statsMetricStore.set(persisted.metric);
            } catch (err) {
                console.error('initStatsFilter:', err); // eslint-disable-line no-console
            } finally {
                _initialised = true;
            }
        })();
    }
    return _initPromise;
}

statsMetricStore.subscribe(() => {
    if (_initialised) scheduleSave();
});

/**
 * Merge `patch` into the filter and save it (debounced). A date range that ends before it
 * starts is refused: the filter is left as it was and the call returns false.
 *
 * @param {Partial<StatsFilterState>} patch
 * @returns {boolean}
 */
export function patchStatsFilter(patch) {
    const next = { ...get(statsFilterStore), ...patch };
    if (next.dateFrom && next.dateTo && next.dateFrom > next.dateTo) return false;
    if (!_initialised) _patchDuringInit = { ..._patchDuringInit, ...patch };
    statsFilterStore.set(next);
    scheduleSave();
    return true;
}

/** Back to the defaults, keeping the player: a reset narrows nothing, it widens. */
export function resetStatsFilter() {
    return patchStatsFilter({ ...defaultStatsFilter, playerName: get(statsFilterStore).playerName });
}

/**
 * Drop a selected player the database no longer holds (merged, deleted), or the filter would
 * silently match nothing.
 *
 * @param {string[]} names - every player name of the database
 */
export function dropMissingPlayer(names) {
    const current = get(statsFilterStore).playerName;
    if (current && !names.includes(current)) patchStatsFilter({ playerName: '' });
}

/** Test hook: forget the restore and any pending save, as at app start. */
export function _resetStatsFilterForTests() {
    clearTimeout(_saveTimer);
    _saveTimer = undefined;
    _initPromise = null;
    _initialised = false;
    _patchDuringInit = {};
    statsFilterStore.set({ ...defaultStatsFilter });
    statsMetricStore.set('pr');
    statsTabStore.set('dashboard');
}

/** Opaque key (database path + mutation counter) that refreshStats uses to detect a stale cache. */
export const statsInvalidationKeyStore = derived([databasePathStore, dbMutationCounterStore], ([$path, $mutation]) => `${$path}::${$mutation}`);

/** Cache key of the last successful fetch. */
/** @type {string | null} */
let _cachedKey = null;
/**
 * Sequence number of the latest stats request. Opening the panel computes the default filter,
 * then the restored one: when the older, wider reply lands last it must not overwrite the newer.
 */
let _statsSeq = 0;

/**
 * Fetch stats for the filter, skipping the backend when already cached for the same filter and
 * database state (no recalculation on every tab activation).
 *
 * @param {any} filter          - StatsFilter object
 * @param {string} [invalidationKey] - value of statsInvalidationKeyStore
 */
export async function refreshStats(filter, invalidationKey) {
    const key = JSON.stringify(filter) + '||' + invalidationKey;
    if (key === _cachedKey && get(statsResultStore) !== null) {
        return; // cache hit — nothing changed
    }
    _cachedKey = key;
    const seq = ++_statsSeq;
    statsLoadingStore.set(true);
    statsErrorStore.set(null);
    try {
        const result = await ComputeStats(filter);
        if (seq !== _statsSeq) return;
        statsResultFilterStore.set(filter);
        statsResultStore.set(result);
    } catch (err) {
        if (seq !== _statsSeq) return;
        _cachedKey = null; // allow retry on error
        statsErrorStore.set(/** @type {any} */ (err)?.message ?? String(err));
        statsResultFilterStore.set(null);
        statsResultStore.set(null);
    } finally {
        if (seq === _statsSeq) statsLoadingStore.set(false);
    }
}

export const playerTableStore = writable(/** @type {any} */ (null));
/** The filter the shown players table was read under: what its counts open. */
export const playerTableFilterStore = writable(/** @type {any} */ (null));
export const playerTableLoadingStore = writable(false);
export const playerTableErrorStore = writable(/** @type {any} */ (null));

/** Cache key of the last successful player-table fetch. */
/** @type {string | null} */
let _cachedPlayerKey = null;
/** Sequence number of the latest player-table request: a slower, older reply is dropped. */
let _playerSeq = 0;

/**
 * Fetch the players table. The cache key keeps only the filter parts the backend honours (dates,
 * tournaments, match lengths, provenance): picking a player elsewhere must not refetch an
 * identical table.
 *
 * @param {any} filter          - StatsFilter object
 * @param {string} [invalidationKey] - value of statsInvalidationKeyStore
 */
export async function refreshPlayerTable(filter, invalidationKey) {
    const key =
        JSON.stringify({
            tournamentIDs: filter.tournamentIDs,
            dateFrom: filter.dateFrom,
            dateTo: filter.dateTo,
            matchLength: filter.matchLength,
            analysisEngine: filter.analysisEngine,
            minAnalysisDepth: filter.minAnalysisDepth
        }) +
        '||' +
        invalidationKey;
    if (key === _cachedPlayerKey && get(playerTableStore) !== null) {
        return; // cache hit — nothing the table depends on changed
    }
    _cachedPlayerKey = key;
    const seq = ++_playerSeq;
    playerTableLoadingStore.set(true);
    playerTableErrorStore.set(null);
    try {
        const rows = await GetPlayerTable(filter);
        if (seq !== _playerSeq) return;
        playerTableStore.set(rows ?? []);
        playerTableFilterStore.set(filter);
    } catch (err) {
        if (seq !== _playerSeq) return;
        _cachedPlayerKey = null; // allow retry on error
        playerTableErrorStore.set(/** @type {any} */ (err)?.message ?? String(err));
        playerTableStore.set(null);
    } finally {
        if (seq === _playerSeq) playerTableLoadingStore.set(false);
    }
}

export const recurringErrorsStore = writable(/** @type {any} */ (null));
export const recurringErrorsLoadingStore = writable(false);
export const recurringErrorsErrorStore = writable(/** @type {any} */ (null));

/** Cache key of the last successful recurring-errors fetch. */
/** @type {string | null} */
let _cachedRecurringKey = null;
/** Sequence number of the latest recurring-errors request: a slower, older reply is dropped. */
let _recurringSeq = 0;

/**
 * Fetch the recurring errors of the filter: its errors grouped by plan of play and theme. Fetched
 * apart from ComputeStats because classifying each error replays its analysis — a cost the other
 * tabs must not pay.
 *
 * @param {any} filter          - StatsFilter object
 * @param {string} [invalidationKey] - value of statsInvalidationKeyStore
 */
export async function refreshRecurringErrors(filter, invalidationKey) {
    const key = JSON.stringify(filter) + '||' + invalidationKey;
    if (key === _cachedRecurringKey && get(recurringErrorsStore) !== null) {
        return;
    }
    _cachedRecurringKey = key;
    const seq = ++_recurringSeq;
    recurringErrorsLoadingStore.set(true);
    recurringErrorsErrorStore.set(null);
    try {
        const recurring = await ComputeRecurringErrors(filter);
        if (seq !== _recurringSeq) return;
        recurringErrorsStore.set(recurring);
    } catch (err) {
        if (seq !== _recurringSeq) return;
        _cachedRecurringKey = null; // allow retry on error
        recurringErrorsErrorStore.set(/** @type {any} */ (err)?.message ?? String(err));
        recurringErrorsStore.set(null);
    } finally {
        if (seq === _recurringSeq) recurringErrorsLoadingStore.set(false);
    }
}

export const studyPlanStore = writable(/** @type {any} */ (null));
export const studyPlanLoadingStore = writable(false);
export const studyPlanErrorStore = writable(/** @type {any} */ (null));

/** Cache key of the last successful study-plan fetch. */
/** @type {string | null} */
let _cachedStudyPlanKey = null;
/** Sequence number of the latest study-plan request: a slower, older reply is dropped. */
let _studyPlanSeq = 0;

/**
 * Fetch the study plan of the filter (ADR-0077): the error families ranked by recoverable MWC.
 * It replays each error's analysis, like the recurring errors: fetched only while the dashboard,
 * which shows it, is open.
 * @param {any} filter
 * @param {string|number} [invalidationKey]
 */
export async function refreshStudyPlan(filter, invalidationKey) {
    const key = JSON.stringify(filter) + '||' + invalidationKey;
    if (key === _cachedStudyPlanKey && get(studyPlanStore) !== null) {
        return;
    }
    _cachedStudyPlanKey = key;
    const seq = ++_studyPlanSeq;
    studyPlanLoadingStore.set(true);
    studyPlanErrorStore.set(null);
    try {
        const plan = await ComputeStudyPlan(filter);
        if (seq !== _studyPlanSeq) return;
        studyPlanStore.set(plan);
    } catch (err) {
        if (seq !== _studyPlanSeq) return;
        _cachedStudyPlanKey = null; // allow retry on error
        studyPlanErrorStore.set(/** @type {any} */ (err)?.message ?? String(err));
        studyPlanStore.set(null);
    } finally {
        if (seq === _studyPlanSeq) studyPlanLoadingStore.set(false);
    }
}

export const studyEffectStore = writable(/** @type {any} */ (null));
export const biasesStore = writable(/** @type {any} */ (null));
/** The filter the before/after measure and the biases were computed under: their counts open positions under it. */
export const studyLoopFilterStore = writable(/** @type {any} */ (null));
export const studyLoopLoadingStore = writable(false);
export const studyLoopErrorStore = writable(/** @type {any} */ (null));

/** Cache key of the last successful before/after and biases fetch. */
/** @type {string | null} */
let _cachedStudyLoopKey = null;
/** Sequence number of the latest before/after and biases request: a slower, older reply is dropped. */
let _studyLoopSeq = 0;

/**
 * Fetch the before/after measure of the studied families and the signed biases of the filter
 * (ADR-0079). Both replay analyses: fetched only while the dashboard, which shows them, is open.
 * @param {any} filter
 * @param {string|number} [invalidationKey]
 */
export async function refreshStudyLoop(filter, invalidationKey) {
    const key = JSON.stringify(filter) + '||' + invalidationKey;
    if (key === _cachedStudyLoopKey && get(studyEffectStore) !== null && get(biasesStore) !== null) {
        return;
    }
    _cachedStudyLoopKey = key;
    const seq = ++_studyLoopSeq;
    studyLoopLoadingStore.set(true);
    studyLoopErrorStore.set(null);
    try {
        const [effect, biases] = await Promise.all([ComputeStudyEffect(filter), ComputeDirectionalBiases(filter)]);
        if (seq !== _studyLoopSeq) return;
        studyLoopFilterStore.set(filter);
        studyEffectStore.set(effect);
        biasesStore.set(biases);
    } catch (err) {
        if (seq !== _studyLoopSeq) return;
        _cachedStudyLoopKey = null; // allow retry on error
        studyLoopErrorStore.set(/** @type {any} */ (err)?.message ?? String(err));
        studyEffectStore.set(null);
        biasesStore.set(null);
    } finally {
        if (seq === _studyLoopSeq) studyLoopLoadingStore.set(false);
    }
}

export const trainingStatsStore = writable(/** @type {any} */ (null));
export const trainingStatsLoadingStore = writable(false);
export const trainingStatsErrorStore = writable(/** @type {any} */ (null));

/** The calendar window the training series are folded by: `week` or `month`. */
export const trainingWindowStore = writable('week');

/** Cache key of the last successful training-stats fetch. */
/** @type {string | null} */
let _cachedTrainingKey = null;
/** Sequence number of the latest training-stats request: a slower, older reply is dropped. */
let _trainingSeq = 0;

/**
 * Un quiz terminé ou une carte révisée change la série sans toucher à aucune clé de la requête :
 * la prochaine lecture doit recalculer.
 */
export function invalidateTrainingStats() {
    _cachedTrainingKey = null;
}

/**
 * Fetch the training series: the Decision quiz PR and the Anki retention folded by calendar
 * window, with the real PR of the filter's matches on the same windows. Fetched apart from
 * ComputeStats, and only while its tab is open.
 *
 * @param {any} filter          - StatsFilter object (it restricts the matches only)
 * @param {string} invalidationKey - value of statsInvalidationKeyStore
 * @param {string} window          - `week` or `month`
 */
export async function refreshTrainingStats(filter, invalidationKey, window) {
    const key = JSON.stringify(filter) + '||' + invalidationKey + '||' + window;
    if (key === _cachedTrainingKey && get(trainingStatsStore) !== null) {
        return;
    }
    _cachedTrainingKey = key;
    const seq = ++_trainingSeq;
    trainingStatsLoadingStore.set(true);
    trainingStatsErrorStore.set(null);
    try {
        const training = await ComputeTrainingStats(filter, window);
        if (seq !== _trainingSeq) return;
        trainingStatsStore.set(training);
    } catch (err) {
        if (seq !== _trainingSeq) return;
        _cachedTrainingKey = null; // allow retry on error
        trainingStatsErrorStore.set(/** @type {any} */ (err)?.message ?? String(err));
        trainingStatsStore.set(null);
    } finally {
        if (seq === _trainingSeq) trainingStatsLoadingStore.set(false);
    }
}
