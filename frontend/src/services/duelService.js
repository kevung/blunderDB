// duelService.js — the gestures of the Duel tab (ADR-0072, ADR-0073), over the same
// duel.Service the CLI and the daemon drive (Database bindings). The panel derives nothing the
// Arbiter decides: every state comes back from it, the board included.
import { get } from 'svelte/store';
import {
    CreateDuel,
    OpenDuel,
    SuspendDuel,
    PlayDuel,
    FlagDuel,
    StopDuel,
    ForfeitDuel,
    InterruptDuel,
    ListDuels,
    DuelOffer,
    GetMatchMoveGrades,
    GetMatchDecisionLosses
} from '../../wailsjs/go/database/Database.js';
import { GammonNetBatchRunning, LegalMoves, StartEngineMatchesBatch } from '../../wailsjs/go/gui/App.js';
import { batchSettings } from './analysisEngines.js';
import { GetDuelForm, SaveDuelForm } from '../../wailsjs/go/main/Config.js';
import {
    duelStore,
    duelListStore,
    duelNowStore,
    duelAnimatingStore,
    duelHoldsBoardStore,
    duelBoardStore,
    duelFlightStore,
    duelPendingStore,
    duelAnimationStore,
    duelClickValidateStore,
    duelSeriesStore
} from '../stores/duelStore.js';
import { quizPlayStore, armBoardMove } from '../stores/quizPlayStore.js';
import { positionStore } from '../stores/positionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { statusBarTextStore, activeTabStore, matchOpenRequestStore, matchPanelRefreshTriggerStore, dbMutationCounterStore, duelPipcountHiddenStore } from '../stores/uiStore.js';
import { newPlay, completedPlay, resetPlay, playHop } from './quizPlay.js';
import { humanSide, framesBetween, clockView, normalizeForm, settingsFromForm } from './duel.js';
import { boardPress, boardContext, canValidateMove, isMine } from './duelBoard.js';
import { flightTimeline, frameAt } from './duelFlight.js';
import { confirmAction } from './confirmService.js';
import { repeatOf, newSeries, gameOutcome, recordGame, gameErrors, withErrors, withoutAnalysis, cubeMultiplier, NEXT_DELAY_S } from './duelSeries.js';
import { EventsOn } from '../../wailsjs/runtime/runtime.js';
import { enterDuelMode, exitDuelMode } from './modeMachine.js';
import { isLetter, isBareLetter, isShiftLetter } from '../utils/keys.js';
import { logger } from '../utils/logger.js';
import { tMsg, translate } from '../i18n';
import { readOfLibrary, isLibraryLeft, libraryMark, writingOnLibrary, onSwitchStart } from '../stores/groupActivityStore.js';

/**
 * How long the Bot's play stays on the board, its dice shown, when nothing flies: long enough
 * to read the roll, never a wait the player feels after validating.
 */
const SHOWN_MS = 350;
const TICK_MS = 250;
/** Keys that only modify another: pressing one is not asking the Bot to hurry. */
const MODIFIER_KEYS = new Set(['Shift', 'Control', 'Alt', 'Meta', 'AltGraph', 'CapsLock']);

/** @type {ReturnType<typeof setInterval> | null} */
let ticker = null;
/** The revision a flag was asked for, so a run-out clock is reported once. */
let flaggedAt = -1;
/** A gesture is on its way to the Arbiter: a second one would play twice. */
let busy = false;
/** The latest gesture: the answer to an older one, given up meanwhile, is not drawn. */
let latest = 0;
/** The Arbiter has not answered: the Bot may be thinking, and the Duel can be left all the same. */
let unanswered = false;
/** The pipcount hidden for the Duel being opened: the form's choice when it was started or resumed. */
let hidePipcount = false;
/** The player asked for the Bot's replay to end now: every wait left in it is skipped. */
let hurry = false;
/** Ends the wait in progress at once, when one is. */
/** @type {(() => void) | null} */
let wake = null;
/** The countdown to the next game of a series. */
/** @type {ReturnType<typeof setInterval> | null} */
let nextTimer = null;
/** The series is being stopped: the Duel thrown away ends it, it does not count as a game. */
let seriesStopping = false;

// ── The form, remembered from one Duel to the next ───────────────────────────

/** The remembered form; the default one when nothing is stored or Config is unreachable. */
export async function loadDuelForm() {
    try {
        const saved = await GetDuelForm();
        return normalizeForm(saved ? JSON.parse(saved) : null);
    } catch {
        return normalizeForm(null);
    }
}

/** @param {any} form */
export function saveDuelForm(form) {
    Promise.resolve()
        .then(() => SaveDuelForm(JSON.stringify(normalizeForm(form))))
        .catch((error) => logger.error('could not remember the Duel form:', error));
}

/** The named Cadences and the Bot's levels. */
export async function duelOffer() {
    try {
        return await DuelOffer();
    } catch (error) {
        logger.error('could not read the Duel offer:', error);
        return { cadences: [], botLevels: [] };
    }
}

export async function refreshDuels() {
    try {
        duelListStore.set((await readOfLibrary(() => ListDuels())) ?? []);
    } catch (error) {
        if (isLibraryLeft(error)) return;
        logger.error('could not list the Duels:', error);
        duelListStore.set([]);
    }
}

// ── Opening and leaving ──────────────────────────────────────────────────────

/**
 * @param {any} form
 * @param {any[]} cadences
 */
export async function startDuel(form, cadences) {
    // Without a library the game is played all the same, never recorded: there is nowhere to write
    // its Match. The form keeps the choice for the next game played with one open.
    const withLibrary = !!get(databasePathStore);
    /** @type {any} */
    let settings;
    try {
        saveDuelForm(form);
        settings = settingsFromForm(withLibrary ? form : { ...form, record: false }, cadences, get(positionStore));
    } catch (error) {
        refused(error);
        return;
    }
    hidePipcount = form?.pipcount === false;
    const total = repeatOf(form);
    stopCountdown();
    seriesStopping = false;
    if (total !== 1) {
        const f = normalizeForm(form);
        const name = f.player.trim() || translate(f.side === 0 ? 'duel.player1' : 'duel.player2');
        const bot = translate('duel.summaryBot', { level: f.level });
        duelSeriesStore.set(newSeries(total, settings, f.side, f.side === 0 ? [name, bot] : [bot, name]));
    } else {
        duelSeriesStore.set(null);
    }
    await gesture(() => CreateDuel(settings), { fresh: true });
}

// ── A series: the same Duel, played again from the same start ────────────────

/** Starts the next game of the series at once. */
export async function nextSeriesGame() {
    stopCountdown();
    const series = get(duelSeriesStore);
    if (!series || series.done || get(duelStore)) return;
    duelSeriesStore.set({ ...series, countdown: 0, reviewing: false });
    await gesture(() => CreateDuel(series.settings), { fresh: true });
}

/** Resumes the series' Duel put in suspense, at the same point. */
export async function resumeSeriesGame() {
    stopCountdown();
    const series = get(duelSeriesStore);
    if (!series?.suspendedId || get(duelStore)) return;
    await gesture(() => OpenDuel(series.suspendedId), { fresh: true });
}

/** Shows the game just played in the panel; the next one waits for the button. */
export function reviewSeriesGame() {
    stopCountdown();
    duelSeriesStore.update((s) => (s ? { ...s, countdown: 0, reviewing: !s.reviewing } : s));
}

/**
 * Stops the series, after confirmation: the game in progress is thrown away, the balance shown.
 * The countdown waits for the answer, and starts again when the series goes on.
 */
export async function confirmStopSeries() {
    const counting = (get(duelSeriesStore)?.countdown ?? 0) > 0;
    stopCountdown();
    duelSeriesStore.update((s) => (s ? { ...s, countdown: 0 } : s));
    const go = await confirmAction(translate('duel.series.stopConfirm'), { confirmLabel: translate('duel.series.stop'), tone: 'danger' });
    if (!go) {
        if (counting) startCountdown();
        return;
    }
    const duel = get(duelStore);
    if (duel?.state && !duel.state.ended) {
        seriesStopping = true;
        await gesture(() => StopDuel(duel.state.id, duel.state.revision, false), { leaving: true });
        seriesStopping = false;
    }
    duelSeriesStore.update((s) => (s ? { ...s, countdown: 0, done: true } : s));
}

/** Leaves the series' balance for the form. */
export function closeSeries() {
    stopCountdown();
    dropAnalyses();
    duelSeriesStore.set(null);
}

/**
 * The countdown stops when the Duel tab is left or its panel goes: the next game would take
 * the board from wherever the player went. « Partie suivante » waits on the return.
 */
export function holdSeriesCountdown() {
    stopCountdown();
    duelSeriesStore.update((s) => (s && s.countdown ? { ...s, countdown: 0 } : s));
}

function stopCountdown() {
    if (nextTimer) clearInterval(nextTimer);
    nextTimer = null;
}

function startCountdown() {
    stopCountdown();
    if (get(activeTabStore) !== 'duel') return;
    duelSeriesStore.update((s) => (s ? { ...s, countdown: NEXT_DELAY_S } : s));
    nextTimer = setInterval(() => {
        const s = get(duelSeriesStore);
        if (get(activeTabStore) !== 'duel') return holdSeriesCountdown();
        if (!s || s.done || s.countdown <= 0) return stopCountdown();
        if (s.countdown > 1) {
            duelSeriesStore.set({ ...s, countdown: s.countdown - 1 });
            return;
        }
        nextSeriesGame();
    }, 1000);
}

// ── The series' analyses ─────────────────────────────────────────────────────

/** The most games waiting for their analysis; beyond, the oldest go without one. */
const ANALYSIS_QUEUE_MAX = 64;
/** The recorded games of the series waiting for a batch of their own. */
let analysisQueue = /** @type {number[]} */ ([]);
/** The Matches of the series' batch in flight, none when it runs no batch. */
let analysing = /** @type {number[]} */ ([]);
/** A start under way: a second one would cancel the first. */
let starting = false;
/** @type {(() => void) | null} */
let unlistenAnalysis = null;

/** @param {number} matchID */
function queueAnalysis(matchID) {
    listenAnalysis();
    analysisQueue.push(matchID);
    if (analysisQueue.length > ANALYSIS_QUEUE_MAX) markUnanalysed(analysisQueue.splice(0, analysisQueue.length - ANALYSIS_QUEUE_MAX));
    pumpAnalysis();
}

/**
 * Starts one batch over every game waiting, unless a batch runs — the series' or another one,
 * which starting would cancel: the queue then waits for the next batch to end.
 */
async function pumpAnalysis() {
    if (starting || analysing.length || !analysisQueue.length) return;
    starting = true;
    let started = false;
    try {
        if (await GammonNetBatchRunning()) return;
        const settings = await batchSettings();
        if (!analysisQueue.length) return;
        analysing = analysisQueue.splice(0);
        await StartEngineMatchesBatch(analysing, settings);
        started = true;
    } catch (error) {
        logger.error('the analysis of the series failed to start:', error);
        markUnanalysed(analysing);
        analysing = [];
    } finally {
        starting = false;
    }
    // A batch so short it ended before its start returned found the start under way: the games
    // queued meanwhile go now.
    if (started && !analysing.length) pumpAnalysis();
}

/**
 * A batch ended. The series' own: done, its games get their errors; cancelled or failed, they
 * show none, and a cancellation also drops the games waiting — the user stopped the analyses,
 * nothing starts them again. Another batch's end only frees the way for the queue.
 * @param {'done'|'cancelled'|'error'} how
 * @param {any} payload the event's, naming the Matches the batch analysed
 */
export async function seriesAnalysisEnded(how, payload) {
    const ids = /** @type {number[]} */ (payload?.matches ?? []);
    const ours = analysing.length > 0 && ids.length === analysing.length && ids.every((id) => analysing.includes(id));
    if (ours) {
        const batch = analysing;
        analysing = [];
        if (how === 'done') {
            await Promise.all(batch.map((id) => readSeriesErrors(id)));
        } else {
            markUnanalysed(batch);
            if (how === 'cancelled') {
                markUnanalysed(analysisQueue);
                analysisQueue = [];
                return;
            }
        }
    }
    pumpAnalysis();
}

/**
 * Games whose analysis will not come: they show « — » rather than wait for it.
 * @param {number[]} ids
 */
function markUnanalysed(ids) {
    if (!ids.length) return;
    duelSeriesStore.update((s) => (s ? withoutAnalysis(s, ids) : s));
}

function listenAnalysis() {
    if (unlistenAnalysis) return;
    try {
        const offs = /** @type {const} */ (['done', 'cancelled', 'error']).map((how) => EventsOn(`gammonnet-batch:${how}`, (/** @type {any} */ p) => seriesAnalysisEnded(how, p)));
        unlistenAnalysis = () => offs.forEach((off) => off?.());
    } catch (error) {
        logger.error('could not follow the analyses of the series:', error);
    }
}

/** Forgets the series' analyses: the batch in flight runs on, its games being Matches. */
function dropAnalyses() {
    analysisQueue = [];
    analysing = [];
    unlistenAnalysis?.();
    unlistenAnalysis = null;
}

/**
 * The errors of one game of the series, its analysis done.
 * @param {number} matchID
 */
async function readSeriesErrors(matchID) {
    const series = get(duelSeriesStore);
    const game = series?.games.find((/** @type {any} */ g) => g.matchId === matchID);
    if (!game) return;
    try {
        const [grades, decisions] = await Promise.all([GetMatchMoveGrades(matchID), GetMatchDecisionLosses(matchID)]);
        const found = gameErrors(grades ?? [], decisions ?? [], series.human, game.sheet);
        duelSeriesStore.update((s) => (s ? withErrors(s, matchID, found) : s));
    } catch (error) {
        logger.error('could not read the errors of a game of the series:', error);
    }
}

/**
 * A game of the series has ended: its result goes to the list, the board stays on its last
 * position, and the next game is counted down to. Nothing navigates away from the Duel tab.
 * @param {any} state
 * @param {any} sheet
 */
async function finishSeriesGame(state, sheet) {
    stopTicker();
    quizPlayStore.set(null);
    duelStore.set(null);
    const matchID = state.ended?.matchId ?? 0;
    const series = get(duelSeriesStore);
    if (seriesStopping) {
        duelSeriesStore.set({ ...series, countdown: 0, done: true });
    } else {
        const next = recordGame(series, gameOutcome(state.ended), matchID, sheet);
        duelSeriesStore.set({ ...next, reviewing: false });
        if (!next.done) startCountdown();
    }
    await exitDuelMode({ restoreBoard: false });
    await refreshDuels();
    if (!matchID) return;
    matchPanelRefreshTriggerStore.update((n) => n + 1);
    dbMutationCounterStore.update((n) => n + 1);
    if (!seriesStopping) queueAnalysis(matchID);
}

/**
 * @param {number} id
 * @param {any} [form] the form's display choices (the pipcount) apply to the Duel resumed
 */
export async function resumeDuel(id, form) {
    hidePipcount = form?.pipcount === false;
    await gesture(() => OpenDuel(id), { fresh: true });
}

/** Puts the open Duel in suspense, its clocks stopped; the board returns to the library. */
export async function suspendDuel() {
    const duel = get(duelStore);
    if (!duel?.state) return;
    let suspended = false;
    dropUnanswered();
    try {
        await SuspendDuel(duel.state.id);
        suspended = true;
    } catch (error) {
        logger.error('could not suspend the Duel:', error);
    }
    // A Duel put in suspense stays in its series: resumed, the series plays on.
    stopCountdown();
    duelSeriesStore.update((series) => (series ? { ...series, countdown: 0, ...(suspended ? { suspendedId: duel.state.id } : {}) } : series));
    await leave({ restoreBoard: true });
    await refreshDuels();
}

/**
 * Annule le match : le Duel est jeté, rien n'en est écrit (ADR-0072 règle 10 : arrêter n'est
 * jamais céder).
 */
export async function cancelDuel() {
    const duel = get(duelStore);
    if (!duel?.state) return;
    await gesture(() => StopDuel(duel.state.id, duel.state.revision, false), { leaving: true });
}

/**
 * Abandonne le match : le joueur cède le match entier, que l'adversaire gagne ; le Match est
 * écrit comme un match gagné (ADR-0074). Pas une Action du jeu : à tout moment.
 */
export async function forfeitDuel() {
    const duel = get(duelStore);
    if (!duel?.state) return;
    await gesture(() => ForfeitDuel(duel.state.id, duel.state.revision, humanSide(duel.state)), { leaving: true });
}

// ── The player's decisions ───────────────────────────────────────────────────

/**
 * A decision other than a checker play: `roll`, `double`, `take`, `pass`, `resign` (with the
 * points offered, 1 to 3).
 * @param {'roll'|'double'|'take'|'pass'|'resign'} kind
 * @param {number} [level]
 */
export async function decide(kind, level = 0) {
    const duel = get(duelStore);
    if (!duel?.state?.awaiting) return;
    const side = humanSide(duel.state);
    await gesture(() => PlayDuel(duel.state.id, duel.state.revision, /** @type {any} */ ({ side, kind, ...(level ? { level } : {}) })));
}

/** The explicit validation of the move arranged on the board; nothing is taken back after it. */
export async function validateMove() {
    const duel = get(duelStore);
    const play = get(quizPlayStore);
    const done = play ? completedPlay(play) : null;
    if (!duel?.state?.awaiting || !done) return;
    const side = humanSide(duel.state);
    await gesture(() => PlayDuel(duel.state.id, duel.state.revision, /** @type {any} */ ({ side, kind: 'move', steps: done.steps })));
}

/** Puts the checkers back where the roll found them, before the validation. */
export function resetMove() {
    const awaiting = get(duelStore)?.state?.awaiting;
    if (!awaiting) return;
    // The steps go back; the order the player gave the dice stays.
    quizPlayStore.update((state) => (state ? { ...resetPlay(state, awaiting.position), swapped: !!state.swapped } : state));
}

// ── The board's gestures (ADR-0072: the Duel is played on the board) ──────────

/** The Duel as `duelBoard.js` reads it. */
export function duelBoardContext() {
    const state = get(duelStore)?.state;
    return {
        awaiting: state && !state.ended ? (state.awaiting ?? null) : null,
        human: humanSide(state),
        animating: get(duelAnimatingStore) || busy,
        play: get(quizPlayStore),
        prompt: get(duelBoardStore).prompt,
        clickValidate: get(duelClickValidateStore)
    };
}

/**
 * A left click on the board while a Duel holds it. Rend `true` when the Duel took it — always,
 * so that no other gesture of the board sees a click during a Duel.
 * @param {import('./duelBoard.js').BoardHit} hit
 */
export function duelBoardPress(hit) {
    if (!get(duelHoldsBoardStore)) return false;
    if (hurryBotPlay()) return true;
    const action = boardPress(duelBoardContext(), hit);
    if (!action) return true;
    if (action.type === 'roll') decide('roll');
    else if (action.type === 'offerDouble') duelBoardStore.update((b) => ({ ...b, prompt: 'double' }));
    else if (action.type === 'swap') quizPlayStore.update((s) => (s ? { ...s, swapped: !s.swapped } : s));
    else if (action.type === 'validate') validateMove();
    else if (action.type === 'play') quizPlayStore.set(action.play);
    return true;
}

/**
 * A checker dragged from `from` to `to`: one step, if a legal play offers it.
 * @param {number} from
 * @param {number} to
 */
export function duelBoardDrop(from, to) {
    const ctx = duelBoardContext();
    if (!isMine(ctx) || ctx.prompt || ctx.awaiting.kind !== 'move' || !ctx.play) return;
    quizPlayStore.set(playHop({ ...ctx.play, selected: null }, from, to));
}

/**
 * A right click while a Duel holds the board: it takes the move back or swaps the dice, and never
 * opens a menu — the Duel's gestures are in its panel's strip. Rend toujours `false`.
 * @param {import('./duelBoard.js').BoardHit} hit
 */
export function duelBoardContextMenu(hit) {
    const action = boardContext(duelBoardContext(), hit);
    if (action.type === 'reset') resetMove();
    else if (action.type === 'swap') quizPlayStore.update((s) => (s ? { ...s, swapped: !s.swapped } : s));
    return false;
}

/** The on-board confirmation of a double: offered, or put back. */
export function confirmDouble() {
    duelBoardStore.update((b) => ({ ...b, prompt: null }));
    decide('double');
}

export function cancelDouble() {
    duelBoardStore.update((b) => ({ ...b, prompt: null }));
}

/**
 * Céder la partie, à 1, 2 ou 3 fois le videau, après confirmation. Une Action du jeu : seulement
 * à son tour.
 * @param {1|2|3} level
 */
export async function resignDuel(level) {
    const state = get(duelStore)?.state;
    if (!state?.awaiting || state.awaiting.side !== humanSide(state)) return;
    const go = await confirmAction(translate('duel.resignConfirm', { n: state.awaiting.resignPoints?.[level - 1] ?? level }), { confirmLabel: translate('duel.resign') });
    if (go) await decide('resign', level);
}

/** Annuler le match, après confirmation. */
export async function confirmCancelDuel() {
    const go = await confirmAction(translate('duel.cancelConfirm'), { confirmLabel: translate('duel.cancel'), tone: 'danger' });
    if (go) await cancelDuel();
}

/**
 * Abandonner le match, après confirmation. Le message dit ce que l'abandon coûte : le match à
 * l'adversaire, ou en money la partie en cours perdue au backgammon.
 */
export async function confirmForfeitDuel() {
    const state = get(duelStore)?.state;
    if (!state) return;
    const human = humanSide(state);
    const other = 1 - human;
    const name = state.header?.[other ? 'player2' : 'player1'] || translate(other ? 'duel.player2' : 'duel.player1');
    const message = state.header?.match_length > 0 ? translate('duel.forfeitConfirm', { name }) : translate('duel.forfeitConfirmMoney', { n: cubeMultiplier(state.awaiting?.position) });
    const go = await confirmAction(message, { confirmLabel: translate('duel.forfeit'), tone: 'danger' });
    if (go) await forfeitDuel();
}

// ── The Arbiter's answers ────────────────────────────────────────────────────

/**
 * Sends one gesture and draws what comes back.
 * @param {() => Promise<any>} call
 * @param {{fresh?: boolean, leaving?: boolean}} [options] `fresh`: a Duel newly opened, nothing to
 * animate; `leaving`: it ends the Duel, and does not wait for the Bot to have answered
 */
async function gesture(call, { fresh = false, leaving = false } = {}) {
    if (busy && !(leaving && unanswered)) {
        statusBarTextStore.set(tMsg('duel.busy'));
        return;
    }
    const mine = ++latest;
    busy = true;
    unanswered = true;
    duelPendingStore.set(true);
    // A Duel is a row of the library on screen: a gesture never reaches another one. Without a
    // library it is a row of the backend's scratch library, which no switch can put another under.
    const mark = libraryMark();
    try {
        const before = get(duelStore);
        const result = mark.path ? await writingOnLibrary(mark, call) : await call();
        if (mine !== latest) return;
        unanswered = false;
        if (result?.conflict) statusBarTextStore.set(tMsg('duel.conflict'));
        await draw(fresh ? null : before, result);
    } catch (error) {
        if (mine === latest) refused(error);
    } finally {
        if (mine === latest) idle();
    }
}

// A gesture holds the library on screen: a switch would wait for the Bot to have answered.
onSwitchStart(() => (unanswered ? InterruptDuel() : undefined));

function idle() {
    busy = false;
    unanswered = false;
    duelPendingStore.set(false);
}

/** Gives up the gesture still waiting for the Arbiter, if any: what it brings back is not drawn. */
function dropUnanswered() {
    if (!unanswered) return;
    latest++;
    idle();
}

/** @param {unknown} error */
function refused(error) {
    logger.error('Duel gesture refused:', error);
    statusBarTextStore.set(tMsg('duel.refused', { error: String(error) }));
}

/**
 * @param {any} before the Duel as it was drawn, null for one newly opened
 * @param {any} result a `database.DuelState`
 */
async function draw(before, result) {
    const state = result?.state;
    if (!state) return;
    if (!before) {
        await enterDuelMode();
        duelPipcountHiddenStore.set(hidePipcount);
    }
    quizPlayStore.set(null);
    duelBoardStore.set({ prompt: null });

    const human = humanSide(state);
    const awaiting = state.ended ? null : state.awaiting;
    // Asked now, answered while the Bot's play is shown: the player's move is armed the moment
    // the replay ends, not one more round trip later.
    const plays = awaiting && awaiting.side === human && awaiting.kind === 'move' ? LegalMoves(awaiting.position) : null;
    plays?.catch(() => {});
    const frames = before ? framesBetween(before.sheet, result.sheet, human) : [];
    if (frames.length) {
        const animation = get(duelAnimationStore);
        hurry = false;
        duelAnimatingStore.set(true);
        try {
            for (const [i, info] of frames.entries()) {
                /** @type {{from: number, to: number}[]} */
                const steps = result.sheet?.document?.actions?.[info.index]?.steps ?? [];
                const flies = animation !== 'off' && steps.length > 0;
                positionStore.set({ ...info.before, id: 0 });
                if (flies) await fly(flightTimeline(info.before.board, steps, info.side, animation));
                // Without flight the play lands at once, its dice kept up long enough to read.
                positionStore.set({ ...info.before, board: info.after, ...(flies ? { dice: [0, 0] } : {}), id: 0 });
                // The last play needs no pause of its own: the player's roll replaces only the dice.
                if (!flies || i < frames.length - 1) await pause(SHOWN_MS);
            }
        } finally {
            duelFlightStore.set(null);
            duelAnimatingStore.set(false);
            hurry = false;
            wake = null;
        }
    }

    duelStore.set(result);
    if (state.ended) {
        if (get(duelSeriesStore)) await finishSeriesGame(state, result.sheet);
        else await finish(state);
        return;
    }
    startTicker();
    if (!awaiting) return;
    positionStore.set({ ...awaiting.position, id: 0 });
    if (plays) {
        try {
            const legal = await plays;
            if (get(duelStore)?.state?.revision === state.revision) armBoardMove(newPlay(awaiting.position, legal ?? []), validateMove);
        } catch (error) {
            logger.error('could not list the legal plays of the Duel:', error);
        }
    }
}

/**
 * A wait of the Bot's replay, cut short by hurryBotPlay().
 * @param {number} ms
 */
function pause(ms) {
    if (hurry) return Promise.resolve();
    return new Promise((resolve) => {
        const done = () => {
            clearTimeout(timer);
            wake = null;
            resolve(undefined);
        };
        const timer = setTimeout(done, ms);
        wake = done;
    });
}

/**
 * The Bot's checkers flown one frame at a time, until they land or the player hurries them. A
 * timer backs the frames up: a hidden window gets none, and the Duel must not wait on it.
 * @param {import('./duelFlight.js').Timeline} timeline
 */
function fly(timeline) {
    if (hurry) return Promise.resolve();
    const frame = globalThis.requestAnimationFrame ?? ((/** @type {() => void} */ cb) => setTimeout(cb, 16));
    const start = performance.now();
    return new Promise((resolve) => {
        let over = false;
        const done = () => {
            if (over) return;
            over = true;
            clearTimeout(backstop);
            wake = null;
            duelFlightStore.set(null);
            resolve(undefined);
        };
        const backstop = setTimeout(done, timeline.total + 1000);
        const tick = () => {
            if (over) return;
            const view = frameAt(timeline, performance.now() - start);
            if (view.done) return done();
            duelFlightStore.set(view);
            frame(tick);
        };
        wake = done;
        tick();
    });
}

/**
 * A click or a key during the Bot's replay: the play ends at once, never a wait imposed. Rend
 * `true` when there was one to end.
 */
export function hurryBotPlay() {
    if (!get(duelAnimatingStore)) return false;
    hurry = true;
    wake?.();
    return true;
}

/**
 * La fin : l'analyse se lance, l'onglet Matchs s'ouvre sur le Match en revue (ADR-0072
 * règle 9). Un Duel jeté rend le plateau à la bibliothèque.
 * @param {any} state
 */
async function finish(state) {
    stopTicker();
    quizPlayStore.set(null);
    const matchID = state.ended?.matchId ?? 0;
    duelStore.set(null);
    await refreshDuels();
    if (!matchID) {
        statusBarTextStore.set(tMsg('duel.discarded'));
        await exitDuelMode({ restoreBoard: true });
        return;
    }
    const ended = state.ended.forfeited ? 'duel.endedForfeit' : state.ended.overTime ? 'duel.endedOnTime' : 'duel.ended';
    statusBarTextStore.set(tMsg(ended, { id: matchID }));
    await exitDuelMode({ restoreBoard: false });
    matchPanelRefreshTriggerStore.update((n) => n + 1);
    dbMutationCounterStore.update((n) => n + 1);
    matchOpenRequestStore.set(matchID);
    activeTabStore.set('matches');
    try {
        await StartEngineMatchesBatch([matchID], await batchSettings());
    } catch (error) {
        logger.error('the analysis of a finished Duel failed to start:', error);
    }
}

/** @param {{restoreBoard: boolean}} options */
async function leave(options) {
    stopTicker();
    duelPipcountHiddenStore.set(false);
    quizPlayStore.set(null);
    duelStore.set(null);
    await exitDuelMode(options);
}

/** Forgets the Duel without a word to the Arbiter: the library closed under it, suspending it. */
export function forgetDuel() {
    dropUnanswered();
    stopTicker();
    stopCountdown();
    duelSeriesStore.set(null);
    dropAnalyses();
    duelPipcountHiddenStore.set(false);
    if (get(duelStore)) quizPlayStore.set(null);
    duelStore.set(null);
    duelListStore.set([]);
}

// ── The clocks ───────────────────────────────────────────────────────────────

function startTicker() {
    if (ticker) return;
    ticker = setInterval(tick, TICK_MS);
}

function stopTicker() {
    if (ticker) clearInterval(ticker);
    ticker = null;
}

/** The clocks move; a reserve run out is reported to the Arbiter, which alone decides. */
function tick() {
    const now = Date.now();
    duelNowStore.set(now);
    const duel = get(duelStore);
    const view = clockView(duel?.state, now);
    if (!view || view.running < 0 || view.overTime || busy) return;
    if (view.reserve[view.running] > 0 || flaggedAt === duel.state.revision) return;
    flaggedAt = duel.state.revision;
    gesture(() => FlagDuel(duel.state.id));
}

// ── The keyboard while a Duel holds the board ────────────────────────────────

/**
 * Le Duel tient le clavier : seules passent la Pile (b), le pipcount (p), l'aide (?), Échap et
 * la bascule de l'onglet (Ctrl+H) ; Entrée et Espace valident le coup, Retour arrière le remet en place. Rend `true`
 * quand la touche s'arrête ici.
 * @param {KeyboardEvent} event
 */
export function duelKeyGuard(event) {
    if (!get(duelHoldsBoardStore)) return false;
    // Any key ends the Bot's replay; what it does next finds no play armed, so it plays nothing.
    if (!MODIFIER_KEYS.has(event.key)) hurryBotPlay();
    if (event.code === 'Space' && !event.ctrlKey && !event.altKey && !event.metaKey) {
        const field = /** @type {HTMLElement|null} */ (event.target);
        // A field keeps its space; anywhere else it never scrolls the page nor presses a focused button.
        if (field && (field.tagName === 'INPUT' || field.tagName === 'SELECT' || field.tagName === 'TEXTAREA')) return true;
        event.preventDefault();
        if (canValidateMove(duelBoardContext())) validateMove();
        return true;
    }
    if (isBareLetter(event, 'b') || isBareLetter(event, 'p') || event.key === '?' || event.key === 'Escape') return false;
    if (event.ctrlKey && !event.shiftKey && isLetter(event, 'h')) return false;
    // Tab and library keys reach their handler, which refuses with the reason in the status bar.
    if (event.ctrlKey && !event.altKey && (event.key === 'PageUp' || event.key === 'PageDown')) return false;
    const target = /** @type {HTMLElement|null} */ (event.target);
    if (target && (target.tagName === 'INPUT' || target.tagName === 'SELECT' || target.tagName === 'TEXTAREA' || target.tagName === 'BUTTON')) return true;
    if (!event.ctrlKey && (isShiftLetter(event, 'j') || isShiftLetter(event, 'k'))) return false;
    if (event.key === 'Enter' && !event.ctrlKey && !event.altKey) {
        event.preventDefault();
        validateMove();
    } else if (event.key === 'Backspace') {
        event.preventDefault();
        resetMove();
    }
    return true;
}
