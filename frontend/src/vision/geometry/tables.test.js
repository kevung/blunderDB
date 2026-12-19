import { describe, expect, it } from 'vitest';
import { bandAt, checkerColor, rectifyBoard, tablesFromCorners } from './tables.js';
import { chooseRest, restInstants } from './rest.js';

/** Corners of a flat board on a 1000×500 picture, the bottom player's home on the right. */
const HOME_RIGHT = [
    [0.9, 0.9],
    [0.55, 0.9],
    [0.45, 0.9],
    [0.1, 0.9],
    [0.1, 0.1],
    [0.45, 0.1],
    [0.55, 0.1],
    [0.9, 0.1]
];
const mirror = (/** @type {number[][]} */ q) => q.map(([x, y]) => [1 - x, y]);

describe('tablesFromCorners', () => {
    const left = [
        [99.5, 49.5],
        [449.5, 49.5],
        [449.5, 449.5],
        [99.5, 449.5]
    ];
    const right = left.map(([x, y]) => [x + 450, y]);

    it.each([
        ['right', HOME_RIGHT],
        ['left', mirror(HOME_RIGHT)]
    ])('puts each table the way it is seen, home on the %s', (_side, corners) => {
        const tables = tablesFromCorners(corners, 1000, 500);
        expect(tables?.left.flat().map((v) => +v.toFixed(6))).toEqual(left.flat());
        expect(tables?.right.flat().map((v) => +v.toFixed(6))).toEqual(right.flat());
    });

    it('keeps the bottom player down when he sits at the top of the picture', () => {
        const tables = tablesFromCorners(
            HOME_RIGHT.map(([x, y]) => [1 - x, 1 - y]),
            1000,
            500
        );
        expect(tables?.left[0][0]).toBeCloseTo(899.5);
        expect(tables?.left[0][1]).toBeCloseTo(449.5);
    });

    it('refuses a missing corner and a bar turned over', () => {
        expect(tablesFromCorners(HOME_RIGHT.slice(1), 1000, 500)).toBeNull();
        const [c1, c6, c7, c12, c13, c18, c19, c24] = HOME_RIGHT;
        expect(tablesFromCorners([c1, c7, c6, c12, c13, c19, c18, c24], 1000, 500)).toBeNull();
        expect(tablesFromCorners([c1, c6, c7, c12, c13, c12, c19, c24], 1000, 500)).toBeNull();
    });

    it('a frame without its four channels is refused, not read askew', () => {
        const tables = tablesFromCorners(HOME_RIGHT, 640, 480);
        if (!tables) throw new Error('fixture');
        expect(() => rectifyBoard({ width: 640, height: 480, data: new Uint8Array(640 * 480 * 3) }, tables)).toThrow(/RGBA/);
    });

    it('a frame at the size of the video is refused, a portrait one of 480 columns is not', () => {
        const frame = (/** @type {number} */ width, /** @type {number} */ height) => {
            const tables = tablesFromCorners(HOME_RIGHT, width, height);
            if (!tables) throw new Error('fixture');
            return rectifyBoard({ width, height, data: new Uint8Array(width * height * 4) }, tables);
        };
        expect(() => frame(1280, 720)).toThrow(/480 lines/);
        expect(frame(480, 640)).not.toBeNull();
        expect(frame(270, 480)).not.toBeNull();
    });
});

describe('the checker that names player 1', () => {
    it('the band under a click is counted as the readers count them', () => {
        const at = (/** @type {number[]} */ p) => bandAt(HOME_RIGHT, p);
        expect(at([0.12, 0.2])).toBe(0);
        expect(at([0.43, 0.2])).toBe(5);
        expect(at([0.57, 0.2])).toBe(6);
        expect(at([0.12, 0.8])).toBe(12);
        expect(at([0.88, 0.8])).toBe(23);
        expect(at([0.5, 0.8])).toBeNull();
        expect(at([0.05, 0.8])).toBeNull();
        expect(at([0.12, 0.95])).toBeNull();
    });

    it('its colour is the likelier of the two, whatever the count, an empty band ignored', () => {
        const lp = new Float32Array(24 * 48).fill(-1e4);
        const set = (/** @type {number} */ band, /** @type {number} */ color, /** @type {number} */ n, /** @type {number} */ p) => (lp[(band * 3 + color) * 16 + n] = Math.log(p));
        set(3, 0, 0, 0.5);
        set(3, 1, 4, 0.2);
        set(3, 2, 4, 0.15);
        set(3, 2, 5, 0.15);
        set(4, 1, 2, 1);
        expect(checkerColor(lp, 3)).toBe(1);
        expect(checkerColor(lp, 4)).toBe(0);
    });
});

describe('the rest before a roll', () => {
    it('lies between the previous event and the roll, every quarter of a second', () => {
        expect(restInstants(10_100, 13_300)).toEqual([10_750, 11_000, 11_250, 11_500, 11_750]);
    });

    it('falls back to the seconds before the roll when that is too short, or nothing precedes', () => {
        const before = [9_000, 9_250, 9_500, 9_750, 10_000, 10_250, 10_500, 10_750, 11_000, 11_250, 11_500];
        expect(restInstants(10_600, 13_000)).toEqual(before);
        expect(restInstants(null, 13_000)).toEqual(before);
        expect(restInstants(10_500, 13_500)[0]).toBe(11_000);
    });

    it('never lies before the video starts, where the reference has no frame', () => {
        expect(restInstants(null, 2_000)).toEqual([0, 250, 500]);
        expect(restInstants(null, 1_000)).toEqual([0]);
    });

    it('an empty window has no picture; of equals the first is kept', () => {
        expect(chooseRest([])).toBeNull();
        expect(chooseRest([1, 5, 5, 5].map((v) => new Uint8Array(4).fill(v)))).toEqual({ index: 1, distance: 0 });
    });
});
