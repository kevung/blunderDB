// Launching an analysis from what is on screen (ADR-0129): a match, a tournament, a selection, the
// list browsed. The caller names a reach and a label; AnalyzeModal asks for the engine and the
// cover, and the engine gathers the positions itself (batch.Gather), as for the CLI and the daemon.

import { get, writable } from 'svelte/store';
import { AnalysisNatures, AnalysisScopeIDs, CancelAnalysisScope, StartAnalysis } from '../../wailsjs/go/gui/App.js';
import { GetAnalysisRates, SaveAnalysisEngine, SaveAnalysisRates } from '../../wailsjs/go/main/Config.js';
import { translate, tMsg } from '../i18n';
import { activeGroupId } from '../stores/groupActivityStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { browsingLibrary, listedIds, matchContextStore } from '../stores/positionStore.js';
import { activeCollectionStore } from '../stores/collectionStore.js';
import { lastSearchStore } from '../stores/searchHistoryStore.js';
import { searchEmptyStore } from '../stores/searchParamsStore.js';
import { statusBarModeStore, statusBarTextStore } from '../stores/uiStore.js';
import { confirmAction } from './confirmService.js';
import { loadRolloutPresets } from './rolloutService.js';
import { failureText } from '../utils/busyMessage.js';
import { formatNumber } from '../utils/format.js';
import { logger } from '../utils/logger.js';

/** @typedef {{ matches?: number[], tournaments?: number[], positions?: number[], query?: string }} Reach */
/** @typedef {{ reach: Reach, label: string }} AnalysisOffer */
/** @typedef {{ engine: string, level: string, rollout?: string, cover: string, reach: string, reachCount: number, perSecond: number, secondsLeft: number, noMove: number, evaluated: number, builtInMet?: number, errors: number, refused: number, refusedRange: number, refusedMixed: number, refusedOther: number, caughtUp?: boolean, failed: number, failedReason?: string }} AnalysisDetail */

/** What the dialog is open on, null while it is closed. @type {import('svelte/store').Writable<AnalysisOffer | null>} */
export const analysisOfferStore = writable(null);

/** @param {unknown} error */
export function say(error) {
    const message = String(error ?? '');
    logger.error('analysis:', error);
    if (message.includes('is no longer open')) statusBarTextStore.set(tMsg('calculs.otherLibrary'));
    else statusBarTextStore.set(tMsg('analyze.failed', { error: failureText(message) }));
}

/** @param {Reach} reach @param {string} label */
function offer(reach, label) {
    if (!get(databasePathStore)) {
        statusBarTextStore.set(tMsg('commands.noDatabaseLoaded'));
        return;
    }
    // An empty list names no reach, which would be the whole library.
    const lists = [reach.matches, reach.tournaments, reach.positions].filter((l) => l !== undefined);
    if (lists.some((l) => l.length === 0)) {
        statusBarTextStore.set(tMsg('commands.noPositionsFound'));
        return;
    }
    analysisOfferStore.set({ reach, label });
}

/** @param {number[]} ids @param {string} label the players, when there is one match */
export const offerMatches = (ids, label) => offer({ matches: ids }, ids.length === 1 ? label : translate('analyze.matches', { n: ids.length }));

/** @param {{ id: number, name: string }} tournament */
export const offerTournament = (tournament) => offer({ tournaments: [tournament.id] }, tournament.name);

/** @param {number[]} ids @param {string} label */
export const offerPositions = (ids, label) => offer({ positions: ids }, label);

/** What is browsed: the match, the search's results, the collection, or the whole library. */
export async function offerBrowsed() {
    // A search that found nothing leaves the match or the list before it on screen: that is not what
    // was asked for.
    if (get(searchEmptyStore)) {
        statusBarTextStore.set(tMsg('status.noMatchingPositions'));
        return;
    }
    if (get(statusBarModeStore) === 'MATCH') {
        const { matchID, player1Name, player2Name } = get(matchContextStore);
        if (matchID) offerMatches([matchID], `${player1Name} – ${player2Name}`);
        return;
    }
    if (browsingLibrary()) {
        offer({}, translate('positionSheet.library'));
        return;
    }
    const collection = /** @type {{ name?: string } | null} */ (get(activeCollectionStore));
    const search = /** @type {{ command?: string } | null} */ (get(lastSearchStore));
    try {
        const ids = await listedIds();
        const { openedListLabel } = await import('./positionLoader.js');
        offerPositions(ids, collection?.name || search?.command || openedListLabel() || translate('calculs.positions', { n: ids.length }));
    } catch (error) {
        say(error);
    }
}

/**
 * The engine asked for, as the backend reads it: the user's choice once they made one. A rollout
 * leaves the engine and the level of the analyses as they were.
 * @param {any} settings
 * @param {{ engine: string, level: string, rollout?: string }} choice
 */
export const choose = (settings, choice) => (choice.rollout ? { ...settings, rollout: choice.rollout } : { ...settings, ...choice, rollout: '', unchosen: false });

/**
 * @param {Reach} reach
 * @param {boolean} others also the positions another source evaluated
 * @param {any} settings
 * @param {string} label
 */
function request(reach, others, { rollout = '', ...settings }, label) {
    return /** @type {any} */ ({ group: get(activeGroupId) || 0, scope: { ...reach, cover: others ? 'other' : 'missing' }, settings, rollout, label });
}

/**
 * The positions no engine has evaluated, or, with others, those and the ones the engine chosen has
 * not; for a rollout, those without it. A later call for the same answer stops this one, which then rejects.
 * @param {Reach} reach @param {boolean} others @param {any} settings @returns {Promise<number[]>}
 */
export const positionsToAnalyze = async (reach, others, settings) => (await AnalysisScopeIDs(request(reach, others, settings, ''))) ?? [];

/** Stops what positionsToAnalyze is still reading. */
export const stopCounting = () => CancelAnalysisScope().catch((error) => logger.error('could not stop the count:', error));

/** Whether a reach is the whole library, whose analyses are too many to read unasked. @param {Reach} reach */
export const isLibrary = (reach) => Object.keys(reach).length === 0;

/**
 * Starts the analysis; a choice made in the dialog becomes the one of every batch.
 * @param {AnalysisOffer} offered @param {boolean} others @param {any} settings
 */
export async function launchAnalysis(offered, others, settings) {
    if (settings.unchosen === false && !settings.rollout) {
        await SaveAnalysisEngine(settings.engine, settings.level).catch((error) => logger.error('Error saving the analysis engine:', error));
    }
    return StartAnalysis(request(offered.reach, others, settings, offered.label));
}

/**
 * Asks before a rollout, which can take hours whatever is known of its speed.
 * @param {number} total @param {string} preset
 */
export async function confirmRollout(total, preset) {
    const presets = /** @type {Record<string, { max_games: number }> | null} */ (/** @type {unknown} */ (await loadRolloutPresets()));
    const depth = formatNumber(presets?.[preset]?.max_games ?? 0);
    return confirmAction(translate('analyze.rolloutConfirm', { total: formatNumber(total), depth }), { confirmLabel: translate('rollout.start'), tone: 'primary' });
}

/** Keeps the speed a run has shown. @param {{ engine: string, level: string, perSecond: Record<string, number> } | null} rate */
export function keepRate(rate) {
    if (!rate?.perSecond) return;
    SaveAnalysisRates(rate.engine, rate.level, rate.perSecond).catch((error) => logger.error('Error saving the speed of the analysis:', error));
}

/** Positions read to tell what a list is made of. */
const NATURE_SAMPLE = 500;

/**
 * Seconds the positions take here, from the speed measured for each nature (contact, race, play,
 * cube). Null when most of them are of a nature never measured.
 * @param {number[]} ids @param {{ engine: string, level: string, rollout?: string }} at
 */
export async function secondsFor(ids, at) {
    const rates = (await GetAnalysisRates(at.engine, at.rollout ? `rollout-${at.rollout}` : at.level)) ?? {};
    if (Object.keys(rates).length === 0) return null;
    const step = Math.max(1, ids.length / NATURE_SAMPLE);
    const sample = Array.from({ length: Math.min(ids.length, NATURE_SAMPLE) }, (_, i) => ids[Math.floor(i * step)]);
    const natures = Object.entries((await AnalysisNatures(sample)) ?? {});
    let known = 0;
    let seconds = 0;
    let total = 0;
    for (const [nature, n] of natures) {
        total += n;
        if (!(rates[nature] > 0)) continue;
        known += n;
        seconds += n / rates[nature];
    }
    // What was never measured is counted as the rest.
    return known > 0 && known * 2 >= total ? (seconds / known) * ids.length : null;
}

/** A duration: "40 s", "1 min 30 s" (to the half minute under ten), "12 min", "1 h 20 min". @param {number} seconds */
export function roughDuration(seconds) {
    const unit = (/** @type {number} */ n, /** @type {string} */ name) => formatNumber(n, { style: 'unit', unit: name, unitDisplay: 'short', maximumFractionDigits: 0 });
    if (seconds < 55) return unit(Math.max(5, Math.ceil(seconds / 5) * 5), 'second');
    if (seconds < 600) {
        const halves = Math.max(2, Math.round(seconds / 30));
        return [unit(Math.floor(halves / 2), 'minute'), halves % 2 ? unit(30, 'second') : ''].filter(Boolean).join(' ');
    }
    const minutes = Math.round(seconds / 60);
    if (minutes < 60) return unit(minutes, 'minute');
    return [unit(Math.floor(minutes / 60), 'hour'), minutes % 60 ? unit(minutes % 60, 'minute') : ''].filter(Boolean).join(' ');
}
