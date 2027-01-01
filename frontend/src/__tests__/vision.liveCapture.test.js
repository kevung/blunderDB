import { describe, expect, it } from 'vitest';
import { liveCapture } from '../vision/liveCapture.js';

/** A clock moved by hand, and a capture that says which instant it gave. */
function setup(/** @type {{ rate?: number, startMs?: number }} */ options = {}) {
    let clock = 0;
    /** @type {number[]} */
    const waits = [];
    const inner = { width: 4, height: 2, phaseMs: 62, grab: async (/** @type {number} */ ms) => ({ data: new Uint8ClampedArray([ms]), width: 1, height: 1 }) };
    const live = liveCapture(inner, {
        ...options,
        now: () => clock,
        wait: async (ms) => {
            waits.push(ms);
            clock += ms;
        }
    });
    return { live, waits, advance: (/** @type {number} */ ms) => void (clock += ms) };
}

describe('simulated live capture', () => {
    it('gives a frame only once the live clock has reached it, at the rate asked', async () => {
        const { live, waits, advance } = setup({ rate: 2, startMs: 1000 });
        await live.grab(1000);
        advance(500);
        await live.grab(1500);
        await live.grab(3000);
        // At twice the real rate, the 1000 ms of video ahead of the live point take 500 ms of clock.
        expect(waits).toEqual([500]);
        expect(live.stats.waitedMs).toBe(500);
        expect(live.liveMs()).toBe(3000);
        expect([live.width, live.height, live.phaseMs]).toEqual([4, 2, 62]);
    });

    it('counts every frame asked behind the furthest one, and how far behind', async () => {
        const { live } = setup({ rate: 1000 });
        for (const ms of [0, 250, 500, 250, 750, 100]) await live.grab(ms);
        expect(live.stats).toMatchObject({ frontierMs: 750, backs: 2, deepestMs: 650, depths: [250, 650] });
    });

    it('a cancelled wait rejects with the reason of the signal', async () => {
        const inner = { width: 1, height: 1, phaseMs: 0, grab: async () => ({ data: new Uint8ClampedArray(1), width: 1, height: 1 }) };
        const live = liveCapture(inner, { rate: 1 });
        const control = new AbortController();
        const grabbed = live.grab(60_000, control.signal);
        control.abort(new Error('stopped'));
        await expect(grabbed).rejects.toThrow('stopped');
    });
});
