import { describe, expect, it } from 'vitest';
import { applyHomography, invertHomography } from './homography.js';
import { agreeOnHomography } from './registration.js';

/** @typedef {[number, number]} Point */

/** @type {Point[]} */
const BOARD = [
    [100, 80],
    [540, 80],
    [540, 400],
    [100, 400]
];
/** Calibration frame → frame: the camera turned by half a degree, came one percent closer and slid. @param {Point} p @returns {Point} */
const camera = ([x, y]) => [1.01 * (x - 0.009 * y) - 6, 1.01 * (y + 0.009 * x) + 4];

/** Values between -1 and 1, always the same. @param {number} seed */
function noise(seed) {
    let state = seed;
    return () => (state = (state * 48271) % 2147483647) / 1073741823.5 - 1;
}

/** Points spread over a rectangle. @param {number} n @param {[number, number, number, number]} rectangle @param {() => number} next @returns {Point[]} */
const spread = (n, [x0, y0, x1, y1], next) => Array.from({ length: n }, () => [(x0 + x1 + (x1 - x0) * next()) / 2, (y0 + y1 + (y1 - y0) * next()) / 2]);

/** Where the points of the calibration frame are followed to. @param {Point[]} points @param {() => number} next @param {Point} [shift] of what is not at the board's height */
const follow = (points, next, shift = [0, 0]) =>
    points.map((p) => {
        const [x, y] = camera(p);
        return /** @type {Point} */ ([x + shift[0] + 0.7 * next(), y + shift[1] + 0.7 * next()]);
    });

/** How far from its true place the worst corner of the board is put in the frame. @param {number[]} H */
function worstCorner(H) {
    const toFrame = /** @type {number[]} */ (invertHomography(H));
    return Math.max(
        ...BOARD.map((p) => {
            const [[x, y], [u, v]] = [applyHomography(toFrame, p), camera(p)];
            return Math.hypot(x - u, y - v);
        })
    );
}

const SEEDS = Array.from({ length: 20 }, (_, i) => 1000 + 37 * i);

describe('the homography the followed corners agree on', () => {
    it('is that of the board when most corners are on the rim and the table, at other heights', () => {
        const worst = SEEDS.map((seed) => {
            const next = noise(seed);
            const board = spread(14, [330, 90, 530, 250], next);
            const rim = spread(22, [90, 45, 560, 70], next);
            const table = spread(12, [550, 60, 590, 420], next);
            const from = [...follow(board, next), ...follow(rim, next, [2, -1.5]), ...follow(table, next, [-3, 2.5])];
            const found = agreeOnHomography(from, [...board, ...rim, ...table]);
            return found ? worstCorner(found.H) : Infinity;
        });
        expect(Math.max(...worst)).toBeLessThan(8);
    });

    it('holds in a quarter of the board without corners, a hand moving next to it', () => {
        const worst = SEEDS.map((seed) => {
            const next = noise(seed);
            const board = [...spread(16, [330, 80, 540, 400], next), ...spread(4, [100, 80, 330, 160], next)];
            const hand = spread(8, [220, 250, 320, 330], next);
            const from = [...follow(board, next), ...follow(hand, next, [5, -6])];
            const found = agreeOnHomography(from, [...board, ...hand]);
            return found ? worstCorner(found.H) : Infinity;
        });
        expect(Math.max(...worst)).toBeLessThan(8);
    });

    it('keeps the perspective a similarity does not have', () => {
        const next = noise(5);
        const to = spread(60, [100, 80, 540, 400], next);
        const tilt = [1.004, 0.003, -5, -0.002, 0.997, 4, 8e-6, -6e-6, 1];
        const found = agreeOnHomography(
            to.map((p) => applyHomography(/** @type {number[]} */ (invertHomography(tilt)), p)),
            to
        );
        expect(found?.inliers).toBe(60);
        found?.H.forEach((value, i) => expect(value).toBeCloseTo(tilt[i], 8));
    });

    it('is the same for the same corners', () => {
        const next = noise(11);
        const to = spread(40, [100, 80, 540, 400], next);
        const from = follow(to, next);
        expect(agreeOnHomography(from, to)).toEqual(agreeOnHomography(from, to));
    });

    it('does not exist for corners that fix no plane', () => {
        /** @type {Point[]} */
        const line = Array.from({ length: 20 }, (_, i) => [100 + 20 * i, 80 + 10 * i]);
        /** @type {Point[]} */
        const heap = Array.from({ length: 20 }, () => [200, 200]);
        const apart = spread(20, [100, 80, 540, 400], noise(3));
        expect(agreeOnHomography([], [])).toBeNull();
        expect(agreeOnHomography([[1, 2]], [[1, 2]])).toBeNull();
        expect(agreeOnHomography(apart.slice(0, 3), apart.slice(0, 3))).toBeNull();
        expect(agreeOnHomography(line, line)).toBeNull();
        expect(agreeOnHomography(heap, heap)).toBeNull();
        expect(agreeOnHomography(heap, apart)).toBeNull();
        expect(agreeOnHomography(apart, heap)).toBeNull();
    });
});
