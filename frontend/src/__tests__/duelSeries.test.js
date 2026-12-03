import { describe, test, expect } from 'vitest';
import { normalizeRepeat, canRepeat, repeatOf, newSeries, gameOutcome, recordGame, gameErrors, withErrors, seriesTally, formatLoss, cubeMultiplier } from '../services/duelSeries.js';
import { normalizeForm } from '../services/duel.js';

describe('the repetition count', () => {
    test('1 by default, 0 endless, bounded', () => {
        expect(normalizeRepeat(undefined)).toBe(1);
        expect(normalizeRepeat('abc')).toBe(1);
        expect(normalizeRepeat(-3)).toBe(1);
        expect(normalizeRepeat(0)).toBe(0);
        expect(normalizeRepeat(10)).toBe(10);
        expect(normalizeRepeat(5000)).toBe(999);
        expect(normalizeForm({ repeat: '25' }).repeat).toBe(25);
        expect(normalizeForm(null).repeat).toBe(1);
    });

    test('a money session repeats one game at a time only', () => {
        expect(canRepeat({ money: true, singleGame: false })).toBe(false);
        expect(canRepeat({ money: true, singleGame: true })).toBe(true);
        expect(repeatOf({ money: true, singleGame: false, repeat: 10 })).toBe(1);
        expect(repeatOf({ money: false, singleGame: false, repeat: 10 })).toBe(10);
    });
});

describe('gameOutcome', () => {
    test('the Arbiter’s ending: the winner is a Side, 0 player 1 and 1 player 2', () => {
        expect(gameOutcome({ matchId: 3, winner: 0, result: 'gammon', points: 4 })).toEqual({ winner: 0, result: 'gammon', points: 4 });
        expect(gameOutcome({ winner: 1, result: 'forfeit', points: 5 })).toEqual({ winner: 1, result: 'forfeit', points: 5 });
    });

    test('nothing finished: no winner', () => {
        expect(gameOutcome({ winner: -1, points: 0 })).toEqual({ winner: -1, result: '', points: 0 });
        expect(gameOutcome(null)).toEqual({ winner: -1, result: '', points: 0 });
    });

    test('a cube holds its exponent', () => {
        expect(cubeMultiplier({ cube: { value: 0 } })).toBe(1);
        expect(cubeMultiplier({ cube: { value: 2 } })).toBe(4);
        expect(cubeMultiplier(null)).toBe(1);
    });
});

describe('a series', () => {
    test('counts its games and ends at its total; endless never ends', () => {
        let s = newSeries(2, {}, 0, ['Kevin', 'Bot']);
        s = recordGame(s, { winner: 0, result: 'gammon', points: 2 }, 11, null);
        expect(s.done).toBe(false);
        s = recordGame(s, { winner: 1, result: 'single', points: 1 }, 12, null);
        expect(s.done).toBe(true);
        expect(s.games.map((g) => g.number)).toEqual([1, 2]);
        let loop = newSeries(0, {}, 0, ['Kevin', 'Bot']);
        for (let i = 0; i < 30; i++) loop = recordGame(loop, { winner: 0, result: 'single', points: 1 }, 0, null);
        expect(loop.done).toBe(false);
    });

    test('the balance is the human’s, gammons both ways, the mean error over analysed games only', () => {
        let s = newSeries(3, {}, 1, ['Bot', 'Kevin']);
        s = recordGame(s, { winner: 1, result: 'gammon', points: 2 }, 1, null);
        s = recordGame(s, { winner: 0, result: 'backgammon', points: 3 }, 2, null);
        s = recordGame(s, { winner: -1, result: '', points: 0 }, 3, null);
        s = withErrors(s, 1, { errors: 1, blunders: 0, worst: { notation: '13/7', loss: 0.09 }, losses: [0.09, 0.03] });
        const tally = seriesTally(s);
        expect(tally.won).toEqual([1, 1]);
        expect(tally.points).toEqual([2, 3]);
        expect(tally.gammons).toEqual([1, 1]);
        expect(tally.meanError).toBeCloseTo(0.06);
        expect(seriesTally(newSeries(1, {}, 0, ['a', 'b'])).meanError).toBeNull();
    });
});

describe('gameErrors', () => {
    const decisions = [
        { move_id: 1, player: 0, game_number: 1, move_number: 0, mwc_loss: 0 },
        { move_id: 2, player: 1, game_number: 1, move_number: 1, mwc_loss: 0.1 },
        { move_id: 3, player: 0, game_number: 1, move_number: 2, mwc_loss: 0.02 }
    ];
    const sheet = { actions: [{ game_number: 1, move_number: 2, notation: '13/7 8/7' }] };

    test('the human’s errors, their worst named by the sheet', () => {
        const grades = [
            { move_id: 1, error_mp: 10, grade: '' },
            { move_id: 2, error_mp: 300, grade: 'blunder' },
            { move_id: 3, error_mp: 92, grade: 'error' }
        ];
        expect(gameErrors(grades, decisions, 0, sheet)).toEqual({ errors: 1, blunders: 0, worst: { notation: '13/7 8/7', loss: 0.092 }, losses: [0.01, 0.092] });
    });

    test('analysed without an error, a money game included: 0 error, no worst', () => {
        const money = decisions.map((d) => ({ ...d, mwc_loss: null }));
        expect(gameErrors([{ move_id: 1, error_mp: 0, grade: '' }], money, 0, sheet)).toEqual({ errors: 0, blunders: 0, worst: null, losses: [0] });
    });

    test('a loss reads negative, three decimals', () => {
        expect(formatLoss(0.092)).toBe('−0.092');
    });
});
