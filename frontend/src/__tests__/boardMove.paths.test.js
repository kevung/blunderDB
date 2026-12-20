/**
 * Tout chemin légal d'un coup se joue au plateau, au clic comme au glissé, et rien d'autre :
 * `App.LegalMoves` ne rend qu'une suite de pas par plateau final, les autres suites (même pion
 * des deux dés, autre ordre, double) doivent aboutir au même coup.
 */
import { describe, test, expect } from 'vitest';
import { OFF, alivePlays, completedPlay, newPlay, playHop, undoLast } from '../services/quizPlay.js';
import { diceClick, diceLeft, orderedDice, playClickedChecker, playIsDone } from '../services/boardMove.js';
import { newBoardPlay, undoBoardStep } from '../services/transcriptionPlay.js';
import { ROLLS, oracleKey, oraclePlays, randomPosition, seeded } from './helpers/legalMoves.js';

/**
 * @param {Record<number, [number, number]>} stacks point → [pions, couleur]
 * @param {number[]} dice
 * @param {number} [mover]
 */
function position(stacks, dice, mover = 0) {
    const points = Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 }));
    for (const [pt, [checkers, color]] of Object.entries(stacks)) points[Number(pt)] = { checkers, color };
    return { board: { points, bearoff: [0, 0] }, dice, player_on_roll: mover };
}

/**
 * Le coup armé comme `App.LegalMoves` l'arme : par plateau, UN chemin, choisi par `pick`.
 * @param {any} pos
 * @param {(n: number) => number} [pick]
 */
function arm(pos, pick = () => 0) {
    const plays = oraclePlays(pos).map(({ key, paths }) => ({ steps: paths[pick(paths.length)].map(({ from, to }) => ({ from, to })), notation: key, result: null }));
    return newPlay(pos, plays);
}

/** @param {any} state @param {number[]} points @param {number[]} drawn */
const click = (state, points, drawn) => points.reduce((s, p) => playClickedChecker(s, p, drawn), state);

/** @param {any} state */
const pairs = (state) => state.steps.map((/** @type {any} */ s) => [s.from, s.to, s.die]);

describe('4-3 en sortie : le dé exact avant un plus grand', () => {
    const pos = position({ 3: [2, 0], 2: [1, 0] }, [4, 3]);

    test('un clic sur la case 3 joue le 3, le 4 reste', () => {
        for (const drawn of [
            [4, 3],
            [3, 4]
        ]) {
            const s = click(arm(pos), [3], drawn);
            expect(pairs(s)).toEqual([[3, OFF, 3]]);
            expect(diceLeft(s, drawn)).toEqual([4]);
        }
    });

    test('un pion reste plus loin : la case 3 sort du 3 et la case 4 du 4, dans les deux ordres', () => {
        const high = position({ 4: [1, 0], 3: [2, 0] }, [4, 3]);
        expect(pairs(click(arm(high), [3, 4], [4, 3]))).toEqual([
            [3, OFF, 3],
            [4, OFF, 4]
        ]);
        expect(pairs(click(arm(high), [4, 3], [4, 3]))).toEqual([
            [4, OFF, 4],
            [3, OFF, 3]
        ]);
    });

    test('un dé plus petit garde son tour : le dé de gauche avance le pion', () => {
        expect(pairs(click(arm(position({ 3: [2, 0] }, [2, 3])), [3], [2, 3]))).toEqual([[3, 1, 2]]);
    });

    test('le 3 déjà joué : la case 3 sort du 4', () => {
        expect(pairs(click(arm(pos), [3, 3], [4, 3]))).toEqual([
            [3, OFF, 3],
            [3, OFF, 4]
        ]);
    });
});

describe('deux dés avec le même pion', () => {
    const pos = position({ 8: [1, 0], 6: [2, 0] }, [4, 2]);
    /** Le moteur ne rend que « 8/6 6/2 ». */
    const armed = newPlay(pos, [
        {
            steps: [
                { from: 8, to: 6 },
                { from: 6, to: 2 }
            ],
            notation: '8/6 6/2',
            result: null
        }
    ]);

    test('4-2 : le 8 puis encore lui joue 8/4 4/2, le coup que le moteur écrit 8/6 6/2', () => {
        const s = click(armed, [8, 4], [4, 2]);
        expect(pairs(s)).toEqual([
            [8, 4, 4],
            [4, 2, 2]
        ]);
        expect(completedPlay(s)?.notation).toBe('8/6 6/2');
        expect(diceClick(s, [4, 2])).toBe('validate');
    });

    test('glissé : le même chemin', () => {
        expect(completedPlay(playHop(playHop(armed, 8, 4), 4, 2))?.notation).toBe('8/6 6/2');
    });

    test('le candidat reste atteignable après le premier pas, un autre coup non', () => {
        const other = {
            steps: [
                { from: 6, to: 2 },
                { from: 6, to: 4 }
            ],
            notation: '6/2 6/4',
            result: null
        };
        const s = click(armed, [8], [4, 2]);
        expect(alivePlays({ ...s, plays: [other, armed.plays[0]] })).toEqual([armed.plays[0]]);
    });

    test('une frappe en passant laisse un autre plateau : les deux chemins restent deux coups', () => {
        const hit = position({ 8: [1, 0], 6: [2, 0], 4: [1, 1] }, [4, 2]);
        const through = click(arm(hit), [8, 4], [4, 2]);
        const around = click(arm(hit), [8, 6], orderedDice([4, 2], true));
        expect(through.board.points[0]).toEqual({ checkers: 1, color: 1 });
        expect(around.board.points[4]).toEqual({ checkers: 1, color: 1 });
        expect(completedPlay(through)).not.toBeNull();
        expect(completedPlay(around)).not.toBeNull();
        expect(completedPlay(through)).not.toBe(completedPlay(around));
    });

    test('l’entrée puis la suite du même pion', () => {
        const bar = position({ 25: [1, 0], 23: [1, 0] }, [4, 2]);
        const s = click(arm(bar), [25, 21], [4, 2]);
        expect(pairs(s)).toEqual([
            [25, 21, 4],
            [21, 19, 2]
        ]);
        expect(completedPlay(s)).not.toBeNull();
    });
});

describe('le dé d’un pas et la case d’arrivée', () => {
    // 6-4, un pion en 3 et un en 2 : chacun des deux dés sort le 3, puis le 2.
    const pos = position({ 3: [1, 0], 2: [1, 0] }, [6, 4]);

    test('le dé dépensé par un clic est le sien : il survit à la reprise du pas suivant', () => {
        const s = click(arm(pos), [3, 2], [6, 4]);
        expect(pairs(s)).toEqual([
            [3, OFF, 6],
            [2, OFF, 4]
        ]);
        expect(pairs(undoLast(s, pos))).toEqual([[3, OFF, 6]]);
        const board = { ...newBoardPlay(pos, [{ dice: [6, 4], plays: s.plays }], { rolled: [6, 4] }), steps: s.steps, board: s.board };
        expect(pairs(undoBoardStep(board))).toEqual([[3, OFF, 6]]);
    });

    test('un pas ne se joue que de son dé', () => {
        // Le 3 d'abord n'est possible que du 3 exact : le 5 attend que le 4 soit parti.
        const high = arm(position({ 4: [1, 0], 3: [1, 0] }, [5, 3]));
        expect(playHop(high, 3, OFF, 5)).toBe(high);
        expect(pairs(playHop(high, 3, OFF, 3))).toEqual([[3, OFF, 3]]);
    });

    test('un glissé sur une barre ne joue rien', () => {
        for (const [mover, from, bar] of [
            [0, 6, 0],
            [1, 19, 25]
        ]) {
            const last = arm(position({ [from]: [1, mover] }, [6, 2], mover));
            expect(last.plays).toHaveLength(1);
            expect(playHop(last, from, bar)).toBe(last);
        }
    });
});

describe('positions au hasard, les 21 jets', () => {
    /** @type {('contact'|'bar'|'bearoff')[]} */
    const kinds = ['contact', 'bar', 'bearoff'];
    const PER_PLAY = 4;

    for (const kind of kinds) {
        for (const mover of [0, 1]) {
            test(`${kind}, camp ${mover}`, { timeout: 60000 }, () => {
                const random = seeded(1093 + mover + 10 * kinds.indexOf(kind));
                const int = (/** @type {number} */ n) => Math.floor(random() * n);
                let paths = 0;
                for (let i = 0; i < 8; i++) {
                    const base = randomPosition(random, kind, mover);
                    for (const roll of ROLLS) {
                        const pos = { ...base, dice: roll };
                        const legal = oraclePlays(pos);
                        if (!legal.length) continue;
                        const start = arm(pos, int);
                        const keys = new Set(legal.map((p) => p.key));
                        const where = () => JSON.stringify(pos);
                        expect(alivePlays(start).length, where()).toBe(legal.length);

                        // Tout chemin légal, au clic (dés intervertis au besoin) et au glissé.
                        const all = legal.flatMap((p) => Array.from({ length: Math.min(PER_PLAY, p.paths.length) }, () => ({ key: p.key, path: p.paths[int(p.paths.length)] })));
                        for (const { key, path } of all.length > 40 ? Array.from({ length: 40 }, () => all[int(all.length)]) : all) {
                            let clicked = start;
                            let dragged = start;
                            for (const step of path) {
                                const left = diceLeft(clicked, roll);
                                const drawn = orderedDice(roll, left.includes(step.die) && roll[0] !== step.die);
                                clicked = playClickedChecker(clicked, step.from, drawn);
                                expect(clicked.steps.at(-1), where()).toMatchObject({ from: step.from, to: step.to });
                                dragged = playHop(dragged, step.from, step.to);
                            }
                            expect(completedPlay(clicked)?.notation, where()).toBe(key);
                            expect(completedPlay(dragged)?.notation, where()).toBe(key);
                            paths++;
                        }

                        // Des clics au hasard : jamais d'impasse, toujours un coup légal au bout.
                        for (let k = 0; k < 4; k++) {
                            let s = start;
                            while (!playIsDone(s, roll)) {
                                const drawn = orderedDice(roll, random() < 0.5);
                                const own = s.board.points.flatMap((/** @type {any} */ p, /** @type {number} */ j) => (p.checkers > 0 && p.color === mover ? [j] : []));
                                const moves = own.map((/** @type {number} */ j) => playClickedChecker(s, j, drawn)).filter((/** @type {any} */ n) => n !== s);
                                expect(moves.length, where()).toBeGreaterThan(0);
                                s = moves[int(moves.length)];
                            }
                            expect(keys.has(oracleKey(s.board)), where()).toBe(true);
                            expect(completedPlay(s)?.notation).toBe(oracleKey(s.board));
                        }
                    }
                }
                expect(paths).toBeGreaterThan(500);
            });
        }
    }
});
