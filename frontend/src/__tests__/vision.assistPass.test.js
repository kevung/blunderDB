import { describe, expect, it, vi } from 'vitest';
import { BlackFrameError, VideoBusyError } from '../vision/frameCapture.js';
import { readAfterRoll, restBeforeRoll } from '../vision/assistPass.js';

/** A frame of uniform grey; `level` 200 stands for a hand over the board. */
const frame = (/** @type {number} */ ms, level = 100) => ({ ms, width: 160, height: 120, data: new Uint8ClampedArray(160 * 120 * 4).fill(level) });

/** @param {Partial<Parameters<typeof readAfterRoll>[0]> & { stopAt?: number }} options */
async function run({ stopAt = Infinity, ...options } = {}) {
    /** @type {{ ms: number | null, to: number }[]} */
    const read = [];
    const grab = vi.fn(async (/** @type {number} */ ms) => /** @type {any} */ (frame(ms)));
    const done = readAfterRoll({
        grab,
        read: async () => ({ points: new Float32Array(1), bar: new Float32Array(1), seen: new Float32Array(1) }),
        rollMs: 10000,
        nextRollMs: null,
        durationMs: 22000,
        signal: new AbortController().signal,
        onReading: async (reading, to) => read.push({ ms: reading?.ms ?? null, to }) >= stopAt,
        ...options
    });
    await done;
    return { read, grab: /** @type {any} */ (options.grab ?? grab) };
}

describe('the pass that reads the board after a roll', () => {
    it('reads one picture at rest per window, in the order of the video, to its end', async () => {
        const { read } = await run();
        expect(read.map((r) => r.to)).toEqual([14000, 17000, 20000, 22000]);
        expect(read.every((r, i) => r.ms !== null && r.ms >= 11000 + 3000 * i && r.ms < r.to)).toBe(true);
    });

    it('never looks past the next roll', async () => {
        const { read, grab } = await run({ nextRollMs: 15000 });
        expect(read.at(-1)?.to).toBe(15000);
        expect(Math.max(...grab.mock.calls.map((/** @type {any[]} */ c) => c[0]))).toBeLessThan(15000);
    });

    it('takes the picture without the passing hand', async () => {
        const hand = new Set([11000, 11500]);
        const { read } = await run({ durationMs: 14000, grab: async (ms) => /** @type {any} */ (frame(ms, hand.has(ms) ? 200 : 100)) });
        expect(hand.has(/** @type {number} */ (read[0].ms))).toBe(false);
    });

    it('stops when told, at most one window further', async () => {
        const { read, grab } = await run({ stopAt: 1, durationMs: 90000 });
        expect(read).toHaveLength(1);
        expect(grab.mock.calls.length).toBeLessThanOrEqual(12);
    });

    it('passes over the black of a cut, and ends with the pictures', async () => {
        const { read } = await run({
            durationMs: 90000,
            grab: async (ms) => {
                if (ms >= 17000) throw new BlackFrameError(ms, 'ended');
                if (ms < 14000) throw new BlackFrameError(ms, 'black');
                return /** @type {any} */ (frame(ms));
            }
        });
        expect(read.map((r) => r.ms !== null)).toEqual([false, true, false]);
    });

    it.each([new BlackFrameError(0, 'unpainted'), new VideoBusyError(0, 1)])('gives up on %s rather than read on', async (error) => {
        const grab = async (/** @type {number} */ ms) => {
            if (ms >= 14000) throw error;
            return /** @type {any} */ (frame(ms));
        };
        await expect(run({ grab })).rejects.toBe(error);
    });

    it('says nothing more once cancelled', async () => {
        const own = new AbortController();
        const onReading = vi.fn(async () => false);
        const read = async () => {
            own.abort(new Error('cancelled'));
            return { points: new Float32Array(1), bar: new Float32Array(1), seen: new Float32Array(1) };
        };
        await expect(run({ read, onReading, signal: own.signal })).rejects.toThrow('cancelled');
        expect(onReading).not.toHaveBeenCalled();
    });

    it('reads the known board before the roll', async () => {
        const signal = new AbortController().signal;
        const grab = vi.fn(async (/** @type {number} */ ms) => /** @type {any} */ (frame(ms)));
        const rest = await restBeforeRoll({ grab, previousEndMs: 1000, rollMs: 61000, signal });
        expect(rest.ms).toBeLessThanOrEqual(59500);
        expect(grab.mock.calls.length).toBe(12);
    });
});
