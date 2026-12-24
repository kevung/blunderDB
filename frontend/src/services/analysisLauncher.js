// Launching an analysis from what is on screen (ADR-0129): a match, a tournament, a selection, the
// list browsed. The caller names a reach and a label; AnalyzeModal asks for the engine and the
// cover, and the engine gathers the positions itself (batch.Gather), as for the CLI and the daemon.

import { get, writable } from 'svelte/store';
import { AnalysisIDs, AnalysisScopeIDs, RestartAnalysis, StartAnalysis } from '../../wailsjs/go/gui/App.js';
import { GetAnalysisRate, SaveAnalysisEngine, SaveAnalysisRate } from '../../wailsjs/go/main/Config.js';
import { translate, tMsg } from '../i18n';
import { openPositionIDs } from './positionLoader.js';
import { activateGroup, activeGroupId } from '../stores/libraryGroupStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { browsingLibrary, listedIds, matchContextStore } from '../stores/positionStore.js';
import { activeCollectionStore } from '../stores/collectionStore.js';
import { lastSearchStore } from '../stores/searchHistoryStore.js';
import { statusBarModeStore, statusBarTextStore } from '../stores/uiStore.js';
import { busyMessage } from '../utils/busyMessage.js';
import { formatNumber } from '../utils/format.js';
import { logger } from '../utils/logger.js';

/** @typedef {{ matches?: number[], tournaments?: number[], positions?: number[], query?: string }} Reach */
/** @typedef {{ reach: Reach, label: string }} AnalysisOffer */
/** @typedef {{ engine: string, level: string, cover: string, evaluated: number, errors: number, refused: number, refusedBeaver: number, refusedTable: number, refusedRange: number, refusedOther: number, failed: number }} AnalysisDetail */

/** What the dialog is open on, null while it is closed. @type {import('svelte/store').Writable<AnalysisOffer | null>} */
export const analysisOfferStore = writable(null);

/** @param {unknown} error */
export function say(error) {
    const message = String(error ?? '');
    logger.error('analysis:', error);
    if (message.includes('is no longer open')) statusBarTextStore.set(tMsg('calculs.otherLibrary'));
    else statusBarTextStore.set(tMsg('analyze.failed', { error: busyMessage(message) ?? message }));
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
        offerPositions(await listedIds(), collection?.name || search?.command || '');
    } catch (error) {
        say(error);
    }
}

/**
 * The engine asked for, as the backend reads it: the user's choice once they made one.
 * @param {any} settings
 * @param {{ engine: string, level: string }} choice
 */
export const choose = (settings, choice) => ({ ...settings, ...choice, unchosen: false });

/**
 * @param {Reach} reach
 * @param {boolean} others also the positions another source evaluated
 * @param {any} settings
 * @param {string} label
 */
const request = (reach, others, settings, label) => /** @type {any} */ ({ group: get(activeGroupId) || 0, scope: { ...reach, cover: others ? 'other' : 'missing' }, settings, label });

/** @param {Reach} reach @param {boolean} others @param {any} settings @returns {Promise<number[]>} */
export const positionsToAnalyze = async (reach, others, settings) => (await AnalysisScopeIDs(request(reach, others, settings, ''))) ?? [];

/**
 * Starts the analysis; a choice made in the dialog becomes the one of every batch.
 * @param {AnalysisOffer} offered @param {boolean} others @param {any} settings
 */
export async function launchAnalysis(offered, others, settings) {
    if (settings.unchosen === false) {
        await SaveAnalysisEngine(settings.engine, settings.level).catch((error) => logger.error('Error saving the analysis engine:', error));
    }
    return StartAnalysis(request(offered.reach, others, settings, offered.label));
}

/** Keeps the speed a run has shown. @param {{ engine: string, level: string, perSecond: number } | null} rate */
export function keepRate(rate) {
    if (!(rate && rate.perSecond > 0)) return;
    SaveAnalysisRate(rate.engine, rate.level, rate.perSecond).catch((error) => logger.error('Error saving the speed of the analysis:', error));
}

/** Seconds n positions take here, null when nothing was measured. @param {number} n @param {{ engine: string, level: string }} at */
export async function secondsFor(n, at) {
    const rate = await GetAnalysisRate(at.engine, at.level);
    return rate > 0 ? n / rate : null;
}

/** A duration with one unit, two from the hour: "40 s", "12 min", "1 h 20 min". @param {number} seconds */
export function roughDuration(seconds) {
    const unit = (/** @type {number} */ n, /** @type {string} */ name) => formatNumber(n, { style: 'unit', unit: name, unitDisplay: 'short', maximumFractionDigits: 0 });
    if (seconds < 55) return unit(Math.max(5, Math.ceil(seconds / 5) * 5), 'second');
    const minutes = Math.max(1, Math.round(seconds / 60));
    if (minutes < 60) return unit(minutes, 'minute');
    return [unit(Math.floor(minutes / 60), 'hour'), minutes % 60 ? unit(minutes % 60, 'minute') : ''].filter(Boolean).join(' ');
}

/**
 * Opens the positions behind one count of a task, in the library it worked on.
 * @param {{ id: number, library: number }} job @param {string} part batch.Part
 * @returns {Promise<boolean>} whether they are on screen
 */
export async function openAnalysisPart(job, part) {
    try {
        const ids = (await AnalysisIDs(job.id, part)) ?? [];
        if (job.library > 0 && job.library !== get(activeGroupId)) await activateGroup(job.library);
        openPositionIDs(ids);
        return true;
    } catch (error) {
        say(error);
        return false;
    }
}

/** @param {number} id */
export const restartAnalysis = (id) => RestartAnalysis(id).catch(say);
