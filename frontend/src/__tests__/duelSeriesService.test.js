/**
 * Un Duel en série : chaque fin de partie est comptée d'après l'Arbitre, les analyses passent
 * un lot à la fois sans jamais en annuler un autre, le compte à rebours ne part jamais dans le dos du joueur, et la pause garde
 * la partie dans sa série.
 */
import { describe, test, expect, beforeEach, afterEach, vi } from 'vitest';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    CreateDuel: vi.fn(() => Promise.resolve(null)),
    OpenDuel: vi.fn(() => Promise.resolve(null)),
    SuspendDuel: vi.fn(() => Promise.resolve()),
    PlayDuel: vi.fn(),
    FlagDuel: vi.fn(),
    StopDuel: vi.fn(() => Promise.resolve(null)),
    ForfeitDuel: vi.fn(),
    ListDuels: vi.fn(() => Promise.resolve([])),
    DuelOffer: vi.fn(),
    GetMatchMoveGrades: vi.fn(() => Promise.resolve([])),
    GetMatchDecisionLosses: vi.fn(() => Promise.resolve([]))
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({
    LegalMoves: vi.fn(() => Promise.resolve([])),
    StartGammonNetMatchBatch: vi.fn(() => Promise.resolve()),
    StartGammonNetMatchesBatch: vi.fn(() => Promise.resolve()),
    GammonNetBatchRunning: vi.fn(() => Promise.resolve(false))
}));
vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetGammonNetAnalysisPly: vi.fn(() => Promise.resolve(2)),
    GetGammonNetPruneK: vi.fn(() => Promise.resolve(0)),
    GetDuelForm: vi.fn(),
    SaveDuelForm: vi.fn()
}));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({ EventsOn: vi.fn(() => () => {}) }));
vi.mock('../services/modeMachine.js', () => ({ enterDuelMode: vi.fn(() => Promise.resolve()), exitDuelMode: vi.fn(() => Promise.resolve()) }));
vi.mock('../services/confirmService.js', async (importOriginal) => ({ ...(await importOriginal()), confirmAction: vi.fn() }));

import { get } from 'svelte/store';
import { CreateDuel, OpenDuel, PlayDuel, GetMatchMoveGrades, GetMatchDecisionLosses } from '../../wailsjs/go/database/Database.js';
import { StartGammonNetMatchesBatch, GammonNetBatchRunning } from '../../wailsjs/go/gui/App.js';
import { confirmAction } from '../services/confirmService.js';
import { duelStore, duelSeriesStore } from '../stores/duelStore.js';
import { activeTabStore } from '../stores/uiStore.js';
import { newSeries } from '../services/duelSeries.js';
import { decide, suspendDuel, resumeSeriesGame, confirmStopSeries, seriesAnalysisEnded, forgetDuel, closeSeries } from '../services/duelService.js';

/** The Matches of each batch started. */
const batches = () => vi.mocked(StartGammonNetMatchesBatch).mock.calls.map((c) => c[0]);

const sides = [{ kind: 'external' }, { kind: 'bot' }];

/** @param {number} id */
function openDuel(id) {
    duelStore.set({ state: { id, revision: 1, header: { match_length: 5 }, sides, awaiting: { side: 0, kind: 'cube', position: {} } }, sheet: { actions: [] } });
}

/**
 * Plays the open Duel to its end, as the Arbiter states it.
 * @param {number} matchId
 * @param {any} ended
 */
async function endGame(matchId, ended) {
    const state = get(duelStore).state;
    vi.mocked(PlayDuel).mockResolvedValueOnce(
        /** @type {any} */ ({ state: { ...state, revision: 2, awaiting: null, ended: { matchId, ...ended } }, sheet: { actions: [{ game_number: 1, move_number: 0, notation: '13/7 8/7' }] } })
    );
    await decide('roll');
}

beforeEach(() => {
    vi.clearAllMocks();
    vi.useFakeTimers();
    forgetDuel();
    activeTabStore.set('duel');
    duelSeriesStore.set(newSeries(3, { matchLength: 5 }, 0, ['Kevin', 'Bot']));
});

afterEach(() => {
    vi.useRealTimers();
});

describe('a series', () => {
    test('the Arbiter’s ending is the game’s result: a Side, its kind, its points', async () => {
        openDuel(1);
        await endGame(11, { winner: 1, result: 'forfeit', points: 5 });
        const game = get(duelSeriesStore).games[0];
        expect(game).toMatchObject({ number: 1, winner: 1, result: 'forfeit', points: 5, matchId: 11 });
        expect(game.sheet.actions[0].notation).toBe('13/7 8/7');
    });

    test('one batch at a time: the games ended meanwhile go together in the next', async () => {
        openDuel(1);
        await endGame(11, { winner: 0, result: 'gammon', points: 2 });
        await vi.waitFor(() => expect(batches()).toEqual([[11]]));
        openDuel(2);
        await endGame(12, { winner: 0, result: 'single', points: 1 });
        openDuel(3);
        await endGame(13, { winner: 0, result: 'single', points: 1 });
        expect(batches()).toEqual([[11]]);
        await seriesAnalysisEnded('done', { matches: [11] });
        expect(GetMatchMoveGrades).toHaveBeenCalledWith(11);
        await vi.waitFor(() => expect(batches()).toEqual([[11], [12, 13]]));
    });

    test('a cancellation starts nothing again: its games and those waiting show no analysis', async () => {
        openDuel(1);
        await endGame(11, { winner: 0, result: 'gammon', points: 2 });
        await vi.waitFor(() => expect(batches()).toEqual([[11]]));
        openDuel(2);
        await endGame(12, { winner: 0, result: 'single', points: 1 });
        await seriesAnalysisEnded('cancelled', { matches: [11] });
        await vi.advanceTimersByTimeAsync(10);
        expect(batches()).toEqual([[11]]);
        expect(get(duelSeriesStore).games.map((/** @type {any} */ g) => g.unanalysed)).toEqual([true, true]);
    });

    test('a batch started elsewhere: the queue waits for its end, and ignores its events', async () => {
        vi.mocked(GammonNetBatchRunning).mockResolvedValueOnce(true);
        openDuel(1);
        await endGame(11, { winner: 0, result: 'single', points: 1 });
        await vi.waitFor(() => expect(GammonNetBatchRunning).toHaveBeenCalled());
        await vi.advanceTimersByTimeAsync(10);
        expect(batches()).toEqual([]);
        await seriesAnalysisEnded('cancelled', { matches: [7] });
        await vi.waitFor(() => expect(batches()).toEqual([[11]]));
        await seriesAnalysisEnded('done', { matches: [7] });
        expect(GetMatchMoveGrades).not.toHaveBeenCalled();
        expect(get(duelSeriesStore).games[0].unanalysed).toBeUndefined();
        await vi.advanceTimersByTimeAsync(10);
        expect(batches()).toEqual([[11]]);
    });

    test('a failed batch: its game shows no analysis, the queue goes on', async () => {
        openDuel(1);
        await endGame(11, { winner: 0, result: 'single', points: 1 });
        await vi.waitFor(() => expect(batches()).toEqual([[11]]));
        openDuel(2);
        await endGame(12, { winner: 0, result: 'single', points: 1 });
        await seriesAnalysisEnded('error', { message: 'boom', matches: [11] });
        expect(get(duelSeriesStore).games[0].unanalysed).toBe(true);
        await vi.waitFor(() => expect(batches()).toEqual([[11], [12]]));
    });

    test('closing the series empties its queue', async () => {
        openDuel(1);
        await endGame(11, { winner: 0, result: 'single', points: 1 });
        await vi.waitFor(() => expect(batches()).toEqual([[11]]));
        openDuel(2);
        await endGame(12, { winner: 0, result: 'single', points: 1 });
        closeSeries();
        await seriesAnalysisEnded('done', { matches: [11] });
        await vi.advanceTimersByTimeAsync(10);
        expect(batches()).toEqual([[11]]);
    });

    test('a game analysed without an error counts 0, a money game included', async () => {
        openDuel(1);
        await endGame(11, { winner: 0, result: 'single', points: 1 });
        vi.mocked(GetMatchDecisionLosses).mockResolvedValueOnce(/** @type {any} */ ([{ move_id: 1, player: 0, game_number: 1, move_number: 0, mwc_loss: null }]));
        vi.mocked(GetMatchMoveGrades).mockResolvedValueOnce(/** @type {any} */ ([{ move_id: 1, error_mp: 0, grade: '' }]));
        await vi.waitFor(() => expect(batches()).toEqual([[11]]));
        await seriesAnalysisEnded('done', { matches: [11] });
        await vi.waitFor(() => expect(get(duelSeriesStore).games[0].errors).toBe(0));
    });

    test('the next game is counted down to, and starts', async () => {
        openDuel(1);
        await endGame(0, { winner: 0, result: 'single', points: 1 });
        expect(get(duelSeriesStore).countdown).toBe(3);
        await vi.advanceTimersByTimeAsync(3000);
        expect(CreateDuel).toHaveBeenCalledWith({ matchLength: 5 });
    });

    test('leaving the Duel tab holds the countdown: nothing starts behind the player', async () => {
        openDuel(1);
        await endGame(0, { winner: 0, result: 'single', points: 1 });
        activeTabStore.set('matches');
        await vi.advanceTimersByTimeAsync(5000);
        expect(CreateDuel).not.toHaveBeenCalled();
        expect(get(duelSeriesStore).countdown).toBe(0);
    });

    test('Stop the series: the countdown waits for the answer, and goes on when refused', async () => {
        openDuel(1);
        await endGame(0, { winner: 0, result: 'single', points: 1 });
        /** @type {(v: boolean) => void} */
        let answer = () => {};
        vi.mocked(confirmAction).mockReturnValueOnce(new Promise((resolve) => (answer = resolve)));
        const stopping = confirmStopSeries();
        expect(get(duelSeriesStore).countdown).toBe(0);
        await vi.advanceTimersByTimeAsync(5000);
        expect(CreateDuel).not.toHaveBeenCalled();
        answer(false);
        await stopping;
        expect(get(duelSeriesStore).countdown).toBe(3);
        expect(get(duelSeriesStore).done).toBe(false);
    });

    test('a game put in suspense stays in its series, and resumes in it', async () => {
        openDuel(7);
        await suspendDuel();
        const series = get(duelSeriesStore);
        expect(series.done).toBe(false);
        expect(series.suspendedId).toBe(7);
        await resumeSeriesGame();
        expect(OpenDuel).toHaveBeenCalledWith(7);
    });
});
