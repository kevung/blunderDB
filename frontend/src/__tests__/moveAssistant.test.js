/**
 * moveAssistant.test.js — une passe à la fois, liée à son jet : rien de tardif n'arrive, et ce que
 * l'assistant ne peut pas lire est dit, jamais deviné.
 */

import { describe, expect, it, vi } from 'vitest';
import { must } from './helpers/must.js';
import { createMoveAssistant } from '../services/moveAssistant.js';
import { VideoBusyError } from '../vision/frameCapture.js';

vi.mock('../utils/logger.js', () => ({ logger: { warn: vi.fn(), error: vi.fn() } }));

/** @type {[number, number][]} player at the bottom, home on the right */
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
const STEPS = [{ from: 13, to: 10 }];
const SURE = { steps: STEPS, state: 'sure', ms: 12000, answered: false };
const NONE = { steps: null, state: 'check', reason: 'noPlay', ms: 0, answered: false };

/** @param {any} [over] */
function bench({ mark = 1, found = () => true, oriented = true, verdict = SURE, grab, ...over } = {}) {
    /** @type {any[]} */
    const told = [];
    /** @type {any[]} */
    const asked = [];
    const videos = vi.fn(() => {
        const video = document.createElement('video');
        Object.defineProperty(video, 'videoWidth', { value: 320 });
        Object.defineProperty(video, 'duration', { value: 20 });
        video.load = () => {};
        return video;
    });
    const createWorker = () => {
        const worker = /** @type {any} */ ({ terminate: vi.fn() });
        worker.postMessage = (/** @type {any} */ m) => {
            asked.push(m);
            const board = { points: new Float32Array(1152), bar: new Float32Array(10), seen: new Float32Array(24) };
            queueMicrotask(() => worker.onmessage({ data: { id: m.id, result: m.kind === 'calibrate' ? mark : found() ? board : null } }));
        };
        return worker;
    };
    const decide = vi.fn(async (/** @type {any} */ r) => ({ oriented, view: { ...r.view, player1Bottom: false }, verdict: typeof verdict === 'function' ? verdict(r) : verdict }));
    const assistant = createMoveAssistant({
        src: 'x',
        calibration: { corners: CORNERS, player1: { at: [0.5, 0.5], ms: 500 } },
        decide,
        onreading: (r) => told.push(r),
        createVideo: videos,
        createWorker,
        createCapture: /** @type {any} */ (() => ({ grab: grab ?? (async (/** @type {number} */ ms) => ({ ms, width: 160, height: 120, data: new Uint8ClampedArray(160 * 120 * 4).fill(90) })) })),
        ...over
    });
    return { assistant, told, asked, decide, videos };
}

const roll = (key = 'a', rollMs = 10000) => ({ key, position: { dice: [3, 1] }, rollMs, previousEndMs: 5000, nextRollMs: null });
const finished = (/** @type {any[]} */ told, key = 'a') => vi.waitFor(() => expect(told.some((r) => r.key === key && !r.reading)).toBe(true));

describe('reading the play of a roll', () => {
    it('orients itself on the known board once, then sends every reading so far', async () => {
        const b = bench();
        b.assistant.start(roll());
        await finished(b.told);
        const [first, ...rest] = b.decide.mock.calls.map(([r]) => r);
        expect(first.known).toBeTruthy();
        expect(first.view).toEqual({ homeRight: true, player1Bottom: true, player1Light: true });
        expect(rest.map((r) => r.readings.length)).toEqual([1, 2, 3]);
        expect(rest[0].view.player1Bottom).toBe(false);
        expect(b.told.at(-1)).toMatchObject({ key: 'a', verdict: SURE, readToMs: 20000, reading: false });

        b.decide.mockClear();
        b.assistant.start(roll('b'));
        await finished(b.told, 'b');
        expect(b.decide.mock.calls.some(([r]) => r.known)).toBe(false);
        expect(b.asked.filter((m) => m.kind === 'calibrate')).toHaveLength(1);
    });

    it('checks the board again after a roll whose play it did not see', async () => {
        const b = bench({ verdict: NONE });
        b.assistant.start(roll());
        await finished(b.told);
        b.decide.mockClear();
        b.assistant.start(roll('b'));
        await finished(b.told, 'b');
        expect(b.decide.mock.calls[0][0].known).toBeTruthy();
    });

    it('stops reading when the opponent has answered', async () => {
        const b = bench({ verdict: { ...SURE, answered: true } });
        b.assistant.start(roll());
        await finished(b.told);
        expect(b.decide).toHaveBeenCalledTimes(2);
    });

    it('registers on the picture the corners were clicked on, before any other', async () => {
        const grab = vi.fn(async (/** @type {number} */ ms) => ({ ms, width: 160, height: 120, data: new Uint8ClampedArray(160 * 120 * 4).fill(90) }));
        const b = bench({ grab });
        b.assistant.start(roll());
        await finished(b.told);
        expect(grab.mock.calls[0][0]).toBe(500);
        expect(b.asked.map((m) => m.kind)).toEqual(['calibrate', 'board', 'board', 'board', 'board']);
        expect(b.asked[0].corners).toEqual(CORNERS);
    });

    it('a picture whose board is not found is left out, its window read all the same', async () => {
        let boards = 0;
        const b = bench({ found: () => ++boards !== 2 });
        b.assistant.start(roll());
        await finished(b.told);
        expect(b.decide.mock.calls.slice(1).map(([r]) => r.readings.length)).toEqual([1, 2]);
        expect(b.told.at(-1)).toMatchObject({ verdict: SURE, readToMs: 20000 });
    });

    /** Go's answer to a board not found: the play it kept, to check. @param {any} r */
    const doubting = (r) => (r.readings.at(-1)?.notFound ? { ...SURE, state: 'check', reason: 'notFound' } : SURE);

    it('a board not found after one that was read is told to the judge, in its place', async () => {
        let boards = 0;
        const b = bench({ found: () => ++boards !== 3, verdict: doubting });
        b.assistant.start(roll());
        await finished(b.told);
        const sent = must(b.decide.mock.calls.at(-1))[0].readings;
        expect(sent.map((/** @type {any} */ r) => !!r.notFound)).toEqual([false, true, false]);
        expect(sent[1]).toEqual({ ms: 17000, points: [], bar: [], seen: [], notFound: true });
        const read = b.told.filter((r) => r.verdict).map((r) => [r.readToMs, r.verdict.state, r.verdict.reason]);
        expect(read).toEqual([
            [14000, 'sure', undefined],
            [17000, 'check', 'notFound'],
            [20000, 'sure', undefined],
            [20000, 'sure', undefined]
        ]);
    });

    it('a play taken back on pictures whose board is not found never ends sure', async () => {
        let boards = 0;
        const b = bench({ found: () => ++boards <= 2, verdict: doubting });
        b.assistant.start(roll());
        await finished(b.told);
        expect(b.told.at(-1)).toMatchObject({ reading: false, verdict: { steps: STEPS, state: 'check', reason: 'notFound' } });
    });

    it('a board not found leaves a verdict as the judge gives it', async () => {
        let boards = 0;
        const close = { ...SURE, state: 'check', reason: 'close' };
        const b = bench({ found: () => ++boards <= 2, verdict: close });
        b.assistant.start(roll());
        await finished(b.told);
        expect(b.told.filter((r) => r.verdict).map((r) => r.verdict)).toEqual([close, close, close, close]);
    });

    it.each([
        ['before the roll', () => false, 0],
        ['after it', (/** @type {number} */ n) => n === 1, 1]
    ])('board not found %s: unreadable', async (_when, found, decisions) => {
        let boards = 0;
        const b = bench({ found: () => found(++boards) });
        b.assistant.start(roll());
        await finished(b.told);
        expect(b.told.at(-1)).toMatchObject({ problem: 'unreadable', verdict: null });
        expect(b.decide).toHaveBeenCalledTimes(decisions);
    });

    it.each([
        ['color', { mark: null }],
        ['orientation', { oriented: false }],
        [
            'unreadable',
            {
                grab: async () => {
                    throw new VideoBusyError(0, 1);
                }
            }
        ]
    ])('%s: no play', async (problem, options) => {
        const b = bench(options);
        b.assistant.start(roll());
        await finished(b.told);
        expect(b.told.at(-1)).toMatchObject({ problem, verdict: null });
        expect(b.told.every((r) => r.verdict === null)).toBe(true);
    });

    it('a board it knew that no longer matches is a draft apart from the video, not a bad calibration', async () => {
        const b = bench({ verdict: NONE });
        b.assistant.start(roll());
        await finished(b.told);
        b.decide.mockImplementation(async (r) => ({ oriented: false, view: r.view, verdict: NONE }));
        b.assistant.start(roll('b'));
        await finished(b.told, 'b');
        expect(b.told.at(-1)).toMatchObject({ key: 'b', problem: 'draft', verdict: null });
    });

    it('a play found after the roll was left is not told', async () => {
        /** @type {(v: any) => void} */
        let release = () => {};
        const b = bench();
        b.decide.mockImplementation((r) => (r.known ? Promise.resolve({ oriented: true, view: r.view, verdict: NONE }) : new Promise((resolve) => (release = resolve))));
        b.assistant.start(roll());
        await vi.waitFor(() => expect(b.decide).toHaveBeenCalledTimes(2));
        b.assistant.cancel();
        release({ oriented: true, view: {}, verdict: SURE });
        await new Promise((r) => setTimeout(r, 20));
        expect(b.told).toHaveLength(1);
    });

    it('tells nothing of a roll left behind, and keeps one video for all', async () => {
        /** @type {(v: any) => void} */
        let release = () => {};
        const late = new Promise((resolve) => (release = resolve));
        const b = bench();
        b.decide.mockImplementationOnce(() => late);
        b.assistant.start(roll('old'));
        await vi.waitFor(() => expect(b.decide).toHaveBeenCalled());
        b.assistant.start(roll('new'));
        await finished(b.told, 'new');
        release({ oriented: true, view: {}, verdict: SURE });
        await new Promise((r) => setTimeout(r, 20));
        expect(b.told.filter((r) => r.key === 'old').every((r) => r.verdict === null && r.reading)).toBe(true);
        expect(b.videos).toHaveBeenCalledTimes(1);

        const count = b.told.length;
        b.assistant.start(roll('gone'));
        b.assistant.cancel();
        await new Promise((r) => setTimeout(r, 20));
        expect(b.told.slice(count).every((r) => r.reading && !r.verdict)).toBe(true);
    });
});
