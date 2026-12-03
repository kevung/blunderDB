import { describe, test, expect } from 'vitest';
import { normalizeRepeat, canRepeat, repeatOf, newSeries, gameOutcome, recordGame, gameErrors, withErrors, seriesTally, formatLoss } from '../services/duelSeries.js';
import { normalizeForm } from '../services/duel.js';

/**
 * A finished single game: its info, the sheet's actions, the cube before the last one.
 * @param {{ winner: number, points: number, last: string, cube?: number, level?: number }} g
 */
function ended({ winner, points, last, cube = 1, level = 0 }) {
    const state = { games: [{ number: 1, winner, points_won: points, finished: true, first: 0, last: 1 }] };
    const sheet = {
        document: { actions: [{ kind: 'checker' }, { kind: last, ...(level ? { level } : {}) }] },
        actions: [
            { has_position: true, before: { cube: { value: cube } } },
            { has_position: last !== 'resign', before: { cube: { value: cube } } }
        ]
    };
    return { state, sheet };
}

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
    test('a gammon borne off at cube 2: the kind is the points over the cube', () => {
        const { state, sheet } = ended({ winner: 1, points: 4, last: 'checker', cube: 2 });
        expect(gameOutcome(state, sheet)).toEqual({ winner: 0, kind: 2, points: 4 });
    });

    test('a pass is a single, a resignation its level, the winner by side', () => {
        const pass = ended({ winner: -1, points: 2, last: 'pass', cube: 2 });
        expect(gameOutcome(pass.state, pass.sheet)).toEqual({ winner: 1, kind: 1, points: 2 });
        const resign = ended({ winner: 1, points: 3, last: 'resign', level: 3 });
        expect(gameOutcome(resign.state, resign.sheet)).toEqual({ winner: 0, kind: 3, points: 3 });
    });

    test('nothing finished: no winner', () => {
        expect(gameOutcome({ games: [{ winner: 0, finished: false }] }, null)).toEqual({ winner: -1, kind: 0, points: 0 });
    });

    test('a match is won by the Side ahead at its end', () => {
        const state = {
            games: [
                { winner: 1, points_won: 2, finished: true, first: 0, last: 0 },
                { winner: -1, points_won: 1, finished: true, first: 1, last: 1 }
            ]
        };
        const sheet = { document: { actions: [{ kind: 'checker' }, { kind: 'pass' }] }, actions: [] };
        expect(gameOutcome(state, sheet)).toEqual({ winner: 0, kind: 1, points: 2 });
    });
});

describe('a series', () => {
    test('counts its games and ends at its total; endless never ends', () => {
        let s = newSeries(2, {}, 0, ['Kevin', 'Bot']);
        s = recordGame(s, { winner: 0, kind: 2, points: 2 }, 11, null);
        expect(s.done).toBe(false);
        s = recordGame(s, { winner: 1, kind: 1, points: 1 }, 12, null);
        expect(s.done).toBe(true);
        expect(s.games.map((g) => g.number)).toEqual([1, 2]);
        let loop = newSeries(0, {}, 0, ['Kevin', 'Bot']);
        for (let i = 0; i < 30; i++) loop = recordGame(loop, { winner: 0, kind: 1, points: 1 }, 0, null);
        expect(loop.done).toBe(false);
    });

    test('the balance is the human’s, gammons both ways, the mean error over analysed games only', () => {
        let s = newSeries(3, {}, 1, ['Bot', 'Kevin']);
        s = recordGame(s, { winner: 1, kind: 2, points: 2 }, 1, null);
        s = recordGame(s, { winner: 0, kind: 3, points: 3 }, 2, null);
        s = recordGame(s, { winner: -1, kind: 0, points: 0 }, 3, null);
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

    test('unanalysed: null', () => {
        expect(
            gameErrors(
                [],
                decisions.map((d) => ({ ...d, mwc_loss: null })),
                0,
                sheet
            )
        ).toBeNull();
    });

    test('a loss reads negative, three decimals', () => {
        expect(formatLoss(0.092)).toBe('−0.092');
    });
});
