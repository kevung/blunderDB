/**
 * assistTrace.js — la trace d'une vidéo de bout en bout : les passes dans l'ordre, la couleur et le
 * sens du plateau, les images comparées hors de la page, et rien qui survive à l'arrêt.
 */

import { describe, test, expect, vi } from 'vitest';

const reader = vi.hoisted(() => ({ color: /** @type {number | null} */ (1) }));
vi.mock('../../wailsjs/go/database/Database.js', () => ({ TranscriptionEvents: vi.fn() }));

import { computeTrace, CalibrationColorError, IntervalOutsideVideoError } from '../services/assistTrace.js';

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
    createLane: () => ({
        ask: vi.fn(async (/** @type {any} */ m) =>
            m.kind === 'calibrate'
                ? reader.color
                : m.kind === 'choose'
                  ? { index: 0 }
                  : m.kind === 'thumbnail'
                    ? 1
                    : { points: new Float32Array(2), bar: new Float32Array(1), seen: new Float32Array(1) }
        ),
        close: vi.fn()
    })
}));

describe('computeTrace', () => {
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
