import { describe, expect, it, vi } from 'vitest';
import { createCheckerWorkerCore } from '../vision/checkerWorkerCore.js';
import { IDENTITY } from '../vision/geometry/index.js';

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
        expect(await ask(read, { kind: 'mark', at: [0.87, 0.85] })).toEqual({ id: 7, result: color });
    });

    it('a click on the bar names no colour', async () => {
        expect(await ask(1, { kind: 'mark', at: [0.5, 0.5] })).toEqual({ id: 7, result: null });
    });

    it('reads a board through the one registration', async () => {
        const registration = vi.fn(() => IDENTITY);
        const { result } = await ask(1, { kind: 'board' }, { registration });
        expect([result.points.length, result.bar.length, result.seen.length]).toEqual([1152, 10, 24]);
        expect(registration).toHaveBeenCalledWith(image);
    });

    it('answers an error rather than nothing', async () => {
        expect((await ask(1, { kind: 'other' })).error).toMatch('other');
        expect((await ask(1, { kind: 'board', corners: CORNERS.map(() => [0, 0]) })).error).toMatch('corners');
    });
});
