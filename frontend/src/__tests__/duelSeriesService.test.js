/**
 * Un Duel en série : chaque fin de partie est comptée d'après l'Arbitre, les analyses passent
 * l'une après l'autre, le compte à rebours ne part jamais dans le dos du joueur, et la pause garde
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
vi.mock('../../wailsjs/go/gui/App.js', () => ({ LegalMoves: vi.fn(() => Promise.resolve([])), StartGammonNetMatchBatch: vi.fn(() => Promise.resolve()) }));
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
import { StartGammonNetMatchBatch } from '../../wailsjs/go/gui/App.js';
import { confirmAction } from '../services/confirmService.js';
import { duelStore, duelSeriesStore } from '../stores/duelStore.js';
import { activeTabStore } from '../stores/uiStore.js';
import { newSeries } from '../services/duelSeries.js';
import { decide, suspendDuel, resumeSeriesGame, confirmStopSeries, seriesAnalysisEnded, forgetDuel } from '../services/duelService.js';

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

    test('the analyses run one after the other; a cancelled one goes back in the queue', async () => {
        openDuel(1);
        await endGame(11, { winner: 0, result: 'gammon', points: 2 });
        openDuel(2);
        await endGame(12, { winner: 0, result: 'single', points: 1 });
        await vi.waitFor(() => expect(vi.mocked(StartGammonNetMatchBatch).mock.calls.map((c) => c[0])).toEqual([11]));
        await seriesAnalysisEnded(false);
        await vi.waitFor(() => expect(vi.mocked(StartGammonNetMatchBatch).mock.calls.map((c) => c[0])).toEqual([11, 12]));
        await seriesAnalysisEnded(true);
        expect(GetMatchMoveGrades).toHaveBeenCalledWith(12);
        await vi.waitFor(() => expect(vi.mocked(StartGammonNetMatchBatch).mock.calls.map((c) => c[0])).toEqual([11, 12, 11]));
    });

    test('a game analysed without an error counts 0, a money game included', async () => {
        openDuel(1);
        await endGame(11, { winner: 0, result: 'single', points: 1 });
        vi.mocked(GetMatchDecisionLosses).mockResolvedValueOnce(/** @type {any} */ ([{ move_id: 1, player: 0, game_number: 1, move_number: 0, mwc_loss: null }]));
        vi.mocked(GetMatchMoveGrades).mockResolvedValueOnce(/** @type {any} */ ([{ move_id: 1, error_mp: 0, grade: '' }]));
        await seriesAnalysisEnded(true);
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
