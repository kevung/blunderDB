/**
 * assistTrace.js — la trace d'une vidéo de bout en bout : les passes dans l'ordre, la couleur et le
 * sens du plateau, les images comparées hors de la page, et rien qui survive à l'arrêt.
 */

import { describe, test, expect, vi } from 'vitest';

const reader = vi.hoisted(() => ({ color: /** @type {number | null} */ (1), lanes: /** @type {{ closed: boolean }[]} */ ([]), openAtCreation: /** @type {number[]} */ ([]) }));
vi.mock('../../wailsjs/go/database/Database.js', () => ({ TranscriptionEvents: vi.fn() }));

import { computeTrace, CalibrationColorError, IntervalOutsideVideoError, CHUNK_MS, PROVISIONAL_MS, SETTLED_MS } from '../services/assistTrace.js';

const CORNERS = /** @type {[number, number][]} */ ([
    [0.9, 0.9],
    [0.55, 0.9],
    [0.45, 0.9],
    [0.1, 0.9],
    [0.1, 0.1],
    [0.45, 0.1],
    [0.55, 0.1],
    [0.9, 0.1]
]);
const CALIBRATION = { corners: CORNERS, player1: { at: /** @type {[number, number]} */ ([0.8, 0.8]), ms: 1000 } };
const picture = () => ({ data: new Uint8ClampedArray(16), width: 2, height: 2 });

/** The page's side of the passes, replaced by what records the order they are called in. */
function fakes(color = 1) {
    /** @type {string[]} */
    const log = [];
    const video = Object.assign(document.createElement('video'), { load: () => {} });
    Object.defineProperties(video, { videoWidth: { value: 320 }, duration: { value: 10 } });
    const worker = {};
    const lanes = { asked: /** @type {any[]} */ ([]), closed: 0 };
    const dice = { radius: 3, ms: new Int32Array([0, 250]), peaks: new Float32Array(48), logp: new Float32Array(2 * 8 * 21), black: [], endMs: null };
    const deps = {
        createVideo: () => (log.push('video'), video),
        createWorker: () => worker,
        createCapture: () => ({ width: 2, height: 2, phaseMs: 0, grab: async () => picture() }),
        openDice: async () => ({ close: () => log.push('close dice') }),
        openRests: async () => ({ close: () => log.push('close rests') }),
        openThumbnails: async () => ({ close: () => log.push('close thumbnails'), clear: async () => log.push('clear thumbnails') }),
        dicePass: vi.fn(async (/** @type {any} */ o) => (o.onProgress({ stage: 'read', done: 5, total: 10 }), log.push('dice'), dice)),
        restPass: vi.fn(async (/** @type {any} */ o) => {
            log.push('rests');
            await o.comparer.add(picture());
            await o.comparer.addThumbnail(new Uint8Array(4));
            await o.comparer.choose();
            await o.read(picture());
            return [{ previousEndMs: null, rollMs: 2000, ms: 1500, points: new Float32Array(2), bar: new Float32Array(1), seen: new Float32Array(1) }];
        }),
        events: vi.fn(async () => (log.push('events'), [{ t0: 2000, t1: 3000 }])),
        now: () => 0
    };
    return { deps, log, lanes, color, video };
}

vi.mock('../vision/lane.js', () => ({
    createLane: () => {
        reader.openAtCreation.push(reader.lanes.filter((l) => !l.closed).length);
        const state = { closed: false };
        reader.lanes.push(state);
        return {
            ask: vi.fn(async (/** @type {any} */ m) =>
                m.kind === 'calibrate'
                    ? reader.color
                    : m.kind === 'choose'
                      ? { index: 0 }
                      : m.kind === 'thumbnail'
                        ? 1
                        : { points: new Float32Array(2), bar: new Float32Array(1), seen: new Float32Array(1) }
            ),
            close: vi.fn(() => void (state.closed = true))
        };
    }
}));

/** The dice pass's side of `onRead`: a provisional failure is passed over unless `lasting` says otherwise. */
const handsOver = (/** @type {any} */ o, /** @type {any} */ prefix, /** @type {number[]} */ provisional, /** @type {string[]} */ log) => async () => {
    for (const to of provisional) {
        try {
            await o.onRead(prefix, to, true);
        } catch (cause) {
            if (o.lasting(cause)) throw cause;
            log.push('passed over');
        }
    }
    await o.onRead(prefix, 250_000, false);
    log.push('dice');
    return prefix;
};

describe('computeTrace', () => {
    test('reading in order, it hands on a provisional trace once an event is settled, and ends with the whole one', async () => {
        const { deps, log } = fakes();
        reader.color = 1;
        const prefix = { radius: 3, ms: new Int32Array([0]), peaks: new Float32Array(24), logp: new Float32Array(8 * 21), black: [], endMs: null };
        deps.dicePass.mockImplementation(async (/** @type {any} */ o) => {
            await o.onRead(prefix, 10_000, true);
            await o.onRead(prefix, 40_000, false);
            log.push('dice');
            return { ...prefix, ms: new Int32Array([0, 250]) };
        });
        deps.events.mockImplementation(async () => (log.push('events'), [{ t0: 2000, t1: 3000 }]));
        /** @type {any[]} */
        const partials = [];
        const { trace } = await computeTrace({ src: 'v.mp4', key: 'k', calibration: CALIBRATION, onpartial: (p) => partials.push(p), deps });
        const given = deps.dicePass.mock.calls[0][0];
        expect([given.settingsMs, given.chunkMs, given.provisionalMs]).toEqual([1000, CHUNK_MS, PROVISIONAL_MS]);
        // At 10 s the event ends too close to what is read for its rest to be taken; at 40 s it is settled.
        expect(log.filter((l) => !l.startsWith('close'))).toEqual(['video', 'events', 'events', 'rests', 'dice', 'events', 'rests', 'clear thumbnails']);
        expect(partials.map((p) => [p.readToMs, p.trace.durationMs, p.trace.rests.length, p.provisional])).toEqual([[40_000, 40_001, 1, false]]);
        expect(partials[0].trace.view).toEqual(trace.view);
        expect(trace.rests).toHaveLength(1);
        expect(trace.durationMs).toBe(10_000);
        expect(SETTLED_MS).toBeGreaterThan(0);
    });

    test('without a listener for provisional traces, the dice are read in one go', async () => {
        const { deps } = fakes();
        reader.color = 1;
        await computeTrace({ src: 'v.mp4', key: 'k', calibration: CALIBRATION, deps });
        const given = deps.dicePass.mock.calls[0][0];
        expect([given.chunkMs, given.onRead, given.provisionalMs]).toEqual([Infinity, undefined, 0]);
    });

    test('reads the dice, asks Go for the events, then the boards at rest, and says where it is', async () => {
        const { deps, log } = fakes();
        reader.color = 1;
        const progress = /** @type {any[]} */ ([]);
        const { trace } = await computeTrace({ src: 'v.mp4', key: 'k', calibration: CALIBRATION, onprogress: (p) => progress.push(p), deps });
        expect(log.filter((l) => !l.startsWith('close'))).toEqual(['video', 'dice', 'events', 'rests', 'clear thumbnails']);
        // The dice pass keeps the thumbnails of what it reads; the rest pass compares them without seeking the frames again.
        expect(deps.restPass.mock.calls[0][0].thumbnails).toBe(deps.dicePass.mock.calls[0][0].thumbnails);
        expect(deps.restPass.mock.calls[0][0].thumbnails).toBeDefined();
        expect(JSON.parse(/** @type {any} */ (deps.events.mock.calls[0])[0]).rests).toEqual([]);
        expect(deps.restPass.mock.calls[0][0].events).toEqual([{ t0: 2000, t1: 3000 }]);
        expect(deps.restPass.mock.calls[0][0].calibrationMs).toBe(1000);
        expect(trace.rests).toHaveLength(1);
        expect(trace.view).toEqual({ homeRight: expect.any(Boolean), player1Light: true });
        expect(progress[0]).toEqual({ stage: 'dice', part: 'read', done: 5, total: 10, durationMs: 10_000 });
        expect(log.filter((l) => l.startsWith('close'))).toEqual(['close thumbnails', 'close dice', 'close rests']);
    });

    test('given the match within the video, only the frames of that interval are read', async () => {
        const { deps } = fakes();
        reader.color = 1;
        await computeTrace({ src: 'v.mp4', key: 'k', calibration: CALIBRATION, interval: { startMs: 2000, endMs: 4000 }, deps });
        const times = deps.dicePass.mock.calls[0][0].times;
        expect(times.length).toBeGreaterThan(0);
        expect(Math.min(...times)).toBeGreaterThanOrEqual(2000);
        expect(Math.max(...times)).toBeLessThanOrEqual(4000);
    });

    test('a thumbnail store that cannot be cleared does not cost the trace', async () => {
        const { deps } = fakes();
        reader.color = 1;
        deps.openThumbnails = async () =>
            /** @type {any} */ ({
                close: () => {},
                clear: async () => {
                    throw new DOMException('gone', 'UnknownError');
                }
            });
        const { trace } = await computeTrace({ src: 'v.mp4', key: 'k', calibration: CALIBRATION, deps });
        expect(trace.rests).toHaveLength(1);
    });

    test('failed, the thumbnails it kept are cleared all the same', async () => {
        const { deps, log } = fakes();
        reader.color = 1;
        deps.events = vi.fn(async () => {
            throw new Error('no events');
        });
        await expect(computeTrace({ src: 'v.mp4', key: 'k', calibration: CALIBRATION, deps })).rejects.toThrow('no events');
        expect(log).toContain('clear thumbnails');
    });

    test('bounds past the end of the media stop it with a word of its own, before any pass', async () => {
        const { deps } = fakes();
        reader.color = 1;
        await expect(computeTrace({ src: 'v.mp4', key: 'k', calibration: CALIBRATION, interval: { startMs: 99_000_000, endMs: null }, deps })).rejects.toBeInstanceOf(IntervalOutsideVideoError);
        expect(deps.dicePass).not.toHaveBeenCalled();
    });

    test('a calibration click on no checker stops it with a word the panel can act on', async () => {
        const { deps } = fakes();
        reader.color = null;
        await expect(computeTrace({ src: 'v.mp4', key: 'k', calibration: CALIBRATION, deps })).rejects.toBeInstanceOf(CalibrationColorError);
        expect(deps.restPass).not.toHaveBeenCalled();
    });

    test('a calibration click on no checker, met by the first provisional trace, stops it there', async () => {
        const { deps, log } = fakes();
        reader.color = null;
        const prefix = { radius: 3, ms: new Int32Array([0]), peaks: new Float32Array(24), logp: new Float32Array(8 * 21), black: [], endMs: null };
        deps.dicePass.mockImplementation(async (/** @type {any} */ o) => handsOver(o, prefix, [40_000, 100_000], log)());
        await expect(computeTrace({ src: 'v.mp4', key: 'k', calibration: CALIBRATION, onpartial: () => {}, deps })).rejects.toBeInstanceOf(CalibrationColorError);
        expect(log).not.toContain('passed over');
        expect(log).not.toContain('dice');
    });

    test('a failed calibration of a provisional trace leaves no worker behind, and the whole trace comes', async () => {
        const { deps, log } = fakes();
        reader.color = 1;
        reader.lanes.length = 0;
        reader.openAtCreation.length = 0;
        const prefix = { radius: 3, ms: new Int32Array([0]), peaks: new Float32Array(24), logp: new Float32Array(8 * 21), black: [], endMs: null };
        let refused = 2;
        const grab = vi.fn(async () => {
            if (refused-- > 0) throw new Error('the video stalled');
            return picture();
        });
        deps.createCapture = () => ({ width: 2, height: 2, phaseMs: 0, grab });
        deps.dicePass.mockImplementation(async (/** @type {any} */ o) => handsOver(o, prefix, [40_000, 100_000], log)());
        const { trace } = await computeTrace({ src: 'v.mp4', key: 'k', calibration: CALIBRATION, onpartial: () => {}, deps });
        expect(log.filter((l) => l === 'passed over')).toHaveLength(2);
        expect(trace.view).toEqual({ homeRight: true, player1Light: true });
        expect(reader.openAtCreation).toEqual([0, 0, 0]);
        expect(reader.lanes.every((l) => l.closed)).toBe(true);
    });

    test('an ordinary provisional failure is not one the whole trace would meet', async () => {
        const { deps } = fakes();
        reader.color = 1;
        await computeTrace({ src: 'v.mp4', key: 'k', calibration: CALIBRATION, onpartial: () => {}, deps });
        const { lasting } = deps.dicePass.mock.calls[0][0];
        expect([lasting(new Error('not a trace of observations')), lasting(new CalibrationColorError()), lasting(new DOMException('full', 'QuotaExceededError'))]).toEqual([false, true, true]);
    });

    test('stopped, it reads no more and closes what it opened', async () => {
        const { deps, log } = fakes();
        reader.color = 1;
        const control = new AbortController();
        deps.dicePass.mockImplementation(async (/** @type {any} */ _o) => {
            control.abort(new DOMException('cancelled', 'AbortError'));
            control.signal.throwIfAborted();
            return /** @type {any} */ (null);
        });
        await expect(computeTrace({ src: 'v.mp4', key: 'k', calibration: CALIBRATION, signal: control.signal, deps })).rejects.toThrow('cancelled');
        expect(deps.events).not.toHaveBeenCalled();
        expect(log).toContain('close dice');
        expect(log).toContain('clear thumbnails');
    });

    test('gives the capture a way to open the video again, which is of no use once it is over', async () => {
        const { deps, log } = fakes();
        reader.color = 1;
        const createCapture = vi.fn(deps.createCapture);
        await computeTrace({ src: 'v.mp4', key: 'k', calibration: CALIBRATION, deps: { ...deps, createCapture } });
        const { renew } = /** @type {any} */ (createCapture.mock.calls[0])[1];
        await expect(renew(new Error('broken'))).rejects.toThrow('closed');
        expect(log.filter((l) => l === 'video')).toHaveLength(1);
    });
});
