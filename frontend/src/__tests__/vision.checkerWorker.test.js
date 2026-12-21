import { describe, expect, it, vi } from 'vitest';
import { createCheckerWorkerCore } from '../vision/checkerWorkerCore.js';
import { invertHomography } from '../vision/geometry/homography.js';
import { cutBands, rectifyBoard } from '../vision/geometry/index.js';
import { TABLES, calibrationPicture, height, movedPicture, width } from './fixtures/vision/camera.js';

/** @type {[number, number][]} */
const CORNERS = [
    [0.9, 0.9],
    [0.55, 0.9],
    [0.45, 0.9],
    [0.1, 0.9],
    [0.1, 0.1],
    [0.45, 0.1],
    [0.55, 0.1],
    [0.9, 0.1]
];
const image = { width: 640, height: 480, data: new Uint8ClampedArray(640 * 480 * 4).fill(120) };

/** Every band read as `color` (0 empty, 1 dark, 2 light) with one checker. @param {number} color */
async function ask(color, /** @type {any} */ message, /** @type {any} */ options = {}) {
    const points = new Float32Array(24 * 48).fill(-20);
    for (let band = 0; band < 24; band++) points[band * 48 + (color === 0 ? 0 : color * 16 + 1)] = -0.01;
    const post = vi.fn();
    const loader = { load: async (/** @type {string} */ kind) => ({ read: () => (kind === 'checkers' ? points : new Float32Array(10)) }) };
    await createCheckerWorkerCore({ post, loader: /** @type {any} */ (loader), ...options }).handle({ id: 7, image, corners: CORNERS, ...message });
    return post.mock.calls[0][0];
}

describe('the checker reader’s Worker', () => {
    it.each([
        [1, 0],
        [2, 1],
        [0, null]
    ])('a point read as %i gives the colour %s', async (read, color) => {
        expect(await ask(read, { kind: 'calibrate', at: [0.87, 0.85] })).toEqual({ id: 7, result: color });
    });

    it('a click on the bar names no colour', async () => {
        expect(await ask(1, { kind: 'calibrate', at: [0.5, 0.5] })).toEqual({ id: 7, result: null });
    });

    it('reads no board before its calibration', async () => {
        expect((await ask(1, { kind: 'board' })).error).toMatch('calibrat');
    });

    it('answers an error rather than nothing', async () => {
        expect((await ask(1, { kind: 'other' })).error).toMatch('other');
        expect((await ask(1, { kind: 'calibrate', at: [0.5, 0.5], corners: CORNERS.map(() => [0, 0]) })).error).toMatch('corners');
    });
});

/** The tables of the drawn board as they are clicked: in the order of TABLE_CORNERS, in fractions of the picture. */
const CLICKED = [TABLES.right[2], TABLES.right[3], TABLES.left[2], TABLES.left[3], TABLES.left[0], TABLES.left[1], TABLES.right[0], TABLES.right[1]].map(([x, y]) => [
    (x + 0.5) / width,
    (y + 0.5) / height
]);
/** Moved picture → calibration one: the camera came closer, turned and slid by about 20 pixels. */
const MOVEMENT = [960000, 12000, 21000000, -12000, 960000, -9000000, 0, 0, 1000000];

describe('the board of a camera that moved', () => {
    /** A Worker that keeps the bands its networks are shown. */
    function calibrated() {
        /** @type {Uint8Array[]} */
        const shown = [];
        const points = new Float32Array(24 * 48).fill(-20);
        const post = vi.fn();
        const loader = { load: async (/** @type {string} */ kind) => ({ read: (/** @type {Uint8Array} */ b) => (kind === 'checkers' ? (shown.push(b.slice()), points) : new Float32Array(10)) }) };
        const core = createCheckerWorkerCore({ post, loader: /** @type {any} */ (loader) });
        return {
            shown,
            async ask(/** @type {any} */ message) {
                await core.handle({ id: 1, ...message });
                return post.mock.calls.findLast(([m]) => m.id === (message.id ?? 1))?.[0];
            }
        };
    }
    /** Mean grey levels between two sets of bands. @param {Uint8Array} a @param {Uint8Array} b */
    const gap = (a, b) => a.reduce((sum, v, i) => sum + Math.abs(v - b[i]), 0) / a.length;
    const calibration = calibrationPicture();
    const calibrate = { kind: 'calibrate', image: calibration, corners: CLICKED, at: [792 / width, 52 / height] };

    it('is cut where it went, and neither where it was nor the other way', async () => {
        const worker = calibrated();
        await worker.ask(calibrate);
        const moved = movedPicture(calibration, MOVEMENT);
        const { result } = await worker.ask({ kind: 'board', image: moved });
        expect(result.seen.length).toBe(24);

        const bands = (/** @type {number[]} */ H) => cutBands(/** @type {any} */ (rectifyBoard(moved, TABLES, H))).points;
        const [still, read] = worker.shown;
        const normal = MOVEMENT.map((v) => v / MOVEMENT[8]);
        expect(gap(read, bands(normal))).toBeLessThan(1);
        expect(gap(read, still)).toBeLessThan(gap(bands([1, 0, 0, 0, 1, 0, 0, 0, 1]), still) / 2);
        expect(gap(read, still)).toBeLessThan(gap(bands(/** @type {number[]} */ (invertHomography(normal))), still) / 2);
    });

    it('is not read on the corners of before while new ones come, nor once they fail', async () => {
        const worker = calibrated();
        await worker.ask(calibrate);
        const coming = worker.ask(calibrate);
        expect((await worker.ask({ id: 2, kind: 'board', image: calibration })).error).toMatch('calibration');
        await coming;
        await worker.ask({ ...calibrate, corners: CLICKED.map(() => [0, 0]) });
        expect((await worker.ask({ kind: 'board', image: calibration })).error).toMatch('calibration');
    });

    it('is not read when it is not found', async () => {
        const worker = calibrated();
        await worker.ask(calibrate);
        const black = { width, height, data: new Uint8ClampedArray(width * height * 4) };
        expect(await worker.ask({ kind: 'board', image: black })).toEqual({ id: 1, result: null });
        expect(worker.shown).toHaveLength(1);
    });
});

describe('the rests compared off the page', () => {
    /** @param {number} grey */
    const frame = (grey) => ({ width: 160, height: 120, data: new Uint8ClampedArray(160 * 120 * 4).fill(grey) });

    it('keeps one thumbnail per picture, picks the one nearest the median of all of them, and forgets them', async () => {
        const post = vi.fn();
        const core = createCheckerWorkerCore({ post, loader: /** @type {any} */ ({}) });
        // Twelve pictures, no cap: the odd ones out are the first and the last.
        const greys = [10, 100, 101, 100, 99, 100, 100, 101, 100, 99, 100, 250];
        for (const [i, grey] of greys.entries()) await core.handle({ id: i, kind: 'thumbnail', image: frame(grey) });
        expect(post.mock.calls.at(-1)?.[0]).toEqual({ id: 11, result: 12 });
        await core.handle({ id: 50, kind: 'choose' });
        const { index, distance } = /** @type {any} */ (post.mock.calls.at(-1))[0].result;
        expect(greys[index]).toBe(100);
        expect(distance).toBeLessThan(2);
        await core.handle({ id: 51, kind: 'choose' });
        expect(post.mock.calls.at(-1)?.[0]).toEqual({ id: 51, result: null });
    });
});
