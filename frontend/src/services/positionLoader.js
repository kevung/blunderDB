/**
 * positionLoader.js — routes Stats panel drill-downs to the analysis, match
 * and tournament views.
 *
 * loadPositionsFromSelection passes the ids as `RestrictToPositionIDs` to
 * LoadPositionIDsByFilters, which returns those still existing;
 * positionsStore fetches the positions lazily by window — the mechanism of
 * `ss` and session restore.
 */

import { lastSearchStore } from '../stores/searchHistoryStore.js';
import { searchEmptyStore } from '../stores/searchParamsStore.js';
import { listOriginStore, LIBRARY_ORIGIN } from '../stores/listOriginStore.js';
import { get } from 'svelte/store';
// NOTE: these UI messages are translated at emission time via the non-reactive
// `translate` helper; already-displayed messages do not retranslate on language change.
import { tMsg } from '../i18n';
import {
    GetPositionMatchMoves,
    GetPositionIDsByStatsSelection,
    GetPositionIDsByTournament,
    GetPositionIDsByMatch,
    LoadPositionIDsByFilters,
    StatsTournamentIDs
} from '../../wailsjs/go/database/Database.js';
import { activeTabStore, statusBarTextStore, matchOpenRequestStore } from '../stores/uiStore.js';
import { positionsStore } from '../stores/positionStore.js';
import { currentPositionIndexStore } from '../stores/uiStore.js';
import { tournamentOpenRequestStore, tournamentIDsFilterStore } from '../stores/tournamentStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { statsFilterStore, statsTabStore, initStatsFilter, patchStatsFilter, playerTableFilterStore, drillDownFilter } from '../stores/statsStore.js';
import { leaveStudiedModeForList, forgetSubSearchOrigin, photographList, returnTo } from './modeMachine.js';

/**
 * Push a list of position IDs into the analysis view.
 *
 * @param {number[]} ids        - Ordered list of position IDs to display.
 * @param {{ focusIndex?: number }} [options]
 */
export async function loadPositionsFromSelection(ids, { focusIndex = 0 } = {}) {
    if (!get(databasePathStore)) {
        statusBarTextStore.set(tMsg('commands.noDatabaseLoaded'));
        return;
    }
    if (!ids || ids.length === 0) {
        statusBarTextStore.set(tMsg('commands.noPositionsFound'));
        return;
    }

    const restrictToPositionIDs = ids.join(',');
    const resultIds = await LoadPositionIDsByFilters(/** @type {any} */ ({ filter: {}, restrictToPositionIDs }));

    if (!resultIds || resultIds.length === 0) {
        statusBarTextStore.set(tMsg('commands.noPositionsFound'));
        return;
    }

    showPositionIDs(resultIds, focusIndex);
}

/**
 * Open exactly these positions, in this order, without a round trip through the search: a
 * list of any length (a Maintenance count), where a filter's CSV restriction would not hold.
 *
 * With `comeBack`, Escape then returns to what was on screen, and to the library group `fromGroup`
 * when the positions are another library's.
 *
 * @param {number[]} ids
 * @param {{ comeBack?: boolean, fromGroup?: number, label?: string }} [options] label names the list
 */
export function openPositionIDs(ids, { comeBack = false, fromGroup, label = '' } = {}) {
    if (!get(databasePathStore)) {
        statusBarTextStore.set(tMsg('commands.noDatabaseLoaded'));
        return;
    }
    if (!ids || ids.length === 0) {
        statusBarTextStore.set(tMsg('commands.noPositionsFound'));
        return;
    }
    const origin = comeBack ? photographList() : null;
    showPositionIDs(ids, 0);
    named = { ids, label };
    if (origin) returnTo(fromGroup ? { ...origin, group: fromGroup } : origin, ids);
}

/** The last list opened by its ids, and its name. */
let named = { ids: /** @type {number[]} */ ([]), label: '' };

/** What the list on screen was opened as, '' when it came another way. */
export function openedListLabel() {
    const shown = get(positionsStore)?.ids ?? [];
    return shown.length === named.ids.length && shown.every((id, i) => id === named.ids[i]) ? named.label : '';
}

/**
 * @param {number[]} ids
 * @param {number} focusIndex
 */
function showPositionIDs(ids, focusIndex) {
    // Out of MATCH first: there the board ignores the index set below.
    leaveStudiedModeForList();
    forgetSubSearchOrigin();
    // The list no longer comes from the last search: nothing is to be named after it.
    lastSearchStore.set(null);
    searchEmptyStore.set(false);
    positionsStore.setIds(Array.isArray(ids) ? ids : []);
    listOriginStore.set(LIBRARY_ORIGIN);

    const clampedIndex = Math.max(0, Math.min(focusIndex, ids.length - 1));
    // Force a re-render even if the index was already at the same value.
    currentPositionIndexStore.set(-1);
    currentPositionIndexStore.set(clampedIndex);

    activeTabStore.set('analysis');
}

/**
 * Resolve positions from a StatsFilter + SelectionSpec, then open them.
 *
 * @param {any} filter    - StatsFilter (see db_stats.go).
 * @param {any} selection - SelectionSpec (see db_stats.go).
 */
export async function loadPositionsFromStatsSelection(filter, selection) {
    const ids = await GetPositionIDsByStatsSelection(filter, selection);
    return loadPositionsFromSelection(ids);
}

/**
 * Load the worst blunders (largest error) into the analysis view, under the
 * current stats filter (Stats panel's "top_blunders" selection). Backs the
 * `blunders`/`bl` command.
 *
 * @param {number} [count] - how many to load (the `bl 50` argument). Omitted /
 *   non-positive falls back to the backend default of 10.
 */
export async function loadWorstBlunders(count) {
    const filter = get(statsFilterStore);
    const selection = /** @type {{ Kind: string, LastN?: number }} */ ({ Kind: 'top_blunders' });
    if (count !== undefined && Number.isInteger(count) && count > 0) {
        selection.LastN = count;
    }
    return loadPositionsFromStatsSelection(filter, selection);
}

/**
 * Load all positions for a given tournament ID.
 *
 * @param {number} tournamentID
 */
export async function loadPositionsFromTournament(tournamentID) {
    const ids = await GetPositionIDsByTournament(tournamentID);
    return loadPositionsFromSelection(ids);
}

/**
 * Load all positions for a given match ID.
 *
 * @param {number} matchID
 */
export async function loadPositionsFromMatch(matchID) {
    const ids = await GetPositionIDsByMatch(matchID);
    return loadPositionsFromSelection(ids);
}

/**
 * Navigate the UI to the Tournament panel and highlight the given tournament.
 *
 * @param {number} tournamentID
 */
export function openTournamentInPanel(tournamentID) {
    // The Tournaments panel opens it once its list is loaded (it resets its selection when shown).
    tournamentOpenRequestStore.set(tournamentID);
    activeTabStore.set('tournaments');
}

/**
 * Show exactly these tournaments in the Tournaments panel's list; a single one opens. The panel
 * offers to clear the restriction.
 *
 * @param {number[]} ids
 */
export function openTournamentListInPanel(ids) {
    if (!ids || ids.length === 0) {
        statusBarTextStore.set(tMsg('tournament.noTournamentsFiltered'));
        return;
    }
    if (ids.length === 1) {
        tournamentIDsFilterStore.set(null);
        openTournamentInPanel(ids[0]);
        return;
    }
    tournamentIDsFilterStore.set([...ids]);
    activeTabStore.set('tournaments');
}

/** Open the tournaments the Dashboard's tournament count counts. */
export async function openStatsTournaments() {
    openTournamentListInPanel((await StatsTournamentIDs(drillDownFilter())) ?? []);
}

/**
 * Open the positions a Players row's Blunders column counts, under the filter the table was read
 * with. The table ignores the decision type.
 *
 * @param {string} playerName
 */
export async function openStatsPlayerBlunders(playerName) {
    const filter = get(playerTableFilterStore) ?? drillDownFilter();
    await loadPositionsFromStatsSelection({ ...filter, playerName, decisionType: -1 }, { Kind: 'blunders' });
}

/**
 * Show exactly these matches in the Match panel's list (a Stats corpus row). The
 * panel offers to clear the restriction.
 *
 * @param {number[]} ids
 */
export async function openMatchListInPanel(ids) {
    if (!ids || ids.length === 0) {
        statusBarTextStore.set(tMsg('commands.noMatchesFound'));
        return;
    }
    activeTabStore.set('matches');
    // Imported here: the match list binds ListMatches at load, which a Stats drill-down never needs.
    const { matchListStore } = await import('../stores/matchListStore.js');
    await matchListStore.setIDs(ids);
}

/**
 * Open the given match as a double-click on its row does: the Matches panel loads it,
 * enters match mode and the board switches to the analysis view.
 *
 * @param {number} matchID
 */
export function openMatchInPanel(matchID) {
    // The Matches panel opens it once its list is loaded, as the command palette does.
    matchOpenRequestStore.set(matchID);
    activeTabStore.set('matches');
}

/**
 * Open the first match that plays the position, on the move that plays it: the board's
 * "open the match at this move". The status bar says so when no match has played it.
 *
 * @param {number} positionId
 * @param {number} [matchId] open this match rather than the first one that plays the position
 */
export async function openMatchAtPosition(positionId, matchId) {
    const all = (await GetPositionMatchMoves(positionId)) ?? [];
    const moves = matchId ? all.filter((m) => m.match_id === matchId) : all;
    if (moves.length === 0) {
        statusBarTextStore.set(tMsg('status.noMatchForPosition'));
        return;
    }
    matchOpenRequestStore.set({ id: moves[0].match_id, moveId: moves[0].move_id });
    activeTabStore.set('matches');
}

/**
 * Open the Stats panel on a player or on tournaments: the shared filter takes them, so the bar
 * shows what the figures cover. The saved filter is restored first, or it would overwrite them.
 * A player's name asks for the whole career: tournaments and dates are cleared. A tournament asks
 * for the whole tournament, with the chosen player kept: dates are cleared.
 *
 * @param {{ playerName?: string, tournamentIDs?: number[], tab?: string }} target
 */
export async function openStatsFor({ playerName, tournamentIDs, tab = 'dashboard' }) {
    await initStatsFilter();
    /** @type {Record<string, any>} */
    const patch = { dateFrom: '', dateTo: '' };
    if (playerName !== undefined) Object.assign(patch, { playerName, tournamentIDs: [] });
    if (tournamentIDs !== undefined) patch.tournamentIDs = tournamentIDs;
    patchStatsFilter(patch);
    statsTabStore.set(tab);
    activeTabStore.set('stats');
}
