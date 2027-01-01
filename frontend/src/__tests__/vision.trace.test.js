import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { IDBFactory } from 'fake-indexeddb';
import 'fake-indexeddb/auto';
import { beforeEach, describe, expect, it } from 'vitest';
import { BlackFrameError } from '../vision/frameCapture.js';
import { CHECKER_MODELS } from '../vision/nets/models.js';
import { restThumbnail } from '../vision/geometry/index.js';
import { openRestStore, openThumbnailStore, runRestPass } from '../vision/restPass.js';
import { buildTrace } from '../vision/trace.js';

/** @type {IDBFactory} */
let idb;
beforeEach(() => {
    idb = new IDBFactory();
});

/** @type {[number, number][]} */
const CORNERS = Array.from({ length: 8 }, (_, i) => [i / 8, i / 9]);

/**
 * A grey video, whose `hands` show white; `fails` says which instants have no picture.
 * @param {{ hands?: number[], fails?: (ms: number) => 'black' | 'ended' | 'unpainted' | null }} [options]
 */
function fakeCapture({ hands = [], fails = () => null } = {}) {
    const state = {
        width: 160,
        height: 120,
        phaseMs: 62,
        /** @type {number[]} */
        grabbed: [],
        async grab(/** @type {number} */ ms) {
            state.grabbed.push(ms);
            const reason = fails(ms);
            if (reason) throw new BlackFrameError(ms, reason);
            const data = new Uint8ClampedArray(160 * 120 * 4).fill(hands.includes(ms) ? 255 : 100);
            return { data, width: 160, height: 120, ms };
        }
    };
    return state;
}

const board = (/** @type {any} */ image) => Promise.resolve({ points: Float32Array.of(image.ms), bar: Float32Array.of(1), seen: Float32Array.of(1) });

/** @param {Partial<Parameters<typeof runRestPass>[0]>} options */
async function run(options) {
    const store = await openRestStore('video', { indexedDB: idb });
    try {
        return await runRestPass(/** @type {any} */ ({ corners: CORNERS, calibrationMs: 500, read: board, store, ...options }));
    } finally {
        store.close();
    }
}

/** The frame times of the dice pass over the fake video. */
const FRAMES = Array.from({ length: 84 }, (_, i) => i * 250);

const EVENTS = [
    { t0: 5000, t1: 8000 },
    { t0: 12000, t1: 15000 },
    { t0: 20000, t1: 21000 }
];

describe('rest pass', () => {
    it('reads the board before each event, between the previous one and the roll', async () => {
        const capture = fakeCapture({ hands: [8500, 1000] });
        const rests = await run({ capture, events: EVENTS });
        // The first of the pictures alike, the one with the hand left out.
        expect(rests.map(({ previousEndMs, rollMs, ms }) => [previousEndMs, rollMs, ms])).toEqual([
            [null, 5000, 1250],
            [8000, 12000, 8750],
            [15000, 20000, 15500]
        ]);
        expect(rests.map(({ points }) => points[0])).toEqual([1250, 8750, 15500]);
    });

    it('compares every picture of a window through the comparer it is given, capped at none', async () => {
        const seen = /** @type {number[]} */ ([]);
        /** @type {number[]} */
        let window = [];
        const comparer = {
            add: async (/** @type {any} */ image) => void window.push(image.ms),
            addThumbnail: async () => {},
            choose: async () => {
                seen.push(window.length);
                const out = { index: window.length - 1 };
                window = [];
                return out;
            }
        };
        const rests = await run({
            capture: fakeCapture(),
            events: [
                { t0: 5000, t1: 6000 },
                { t0: 600000, t1: 601000 }
            ],
            comparer
        });
        // Ten minutes without an event: one picture every 250 ms, none left out.
        expect(seen[1]).toBeGreaterThan(2000);
        expect(rests).toHaveLength(2);
    });

    it('with the thumbnails of the dice pass, only the chosen pictures are sought, and the rests are the same', async () => {
        const hands = [8500, 1000];
        const alone = fakeCapture({ hands });
        const want = await run({ capture: alone, events: EVENTS });

        const capture = fakeCapture({ hands });
        const thumbnails = /** @type {any} */ (await openThumbnailStore('video', capture, FRAMES, { indexedDB: idb }));
        const kept = [];
        // 9000 ms has none: the pass takes that picture itself.
        for (let ms = 0; ms < 21000; ms += 250) if (ms !== 9000) kept.push({ ms, thumbnail: restThumbnail(await fakeCapture({ hands }).grab(ms)) });
        await thumbnails.put(kept);
        idb = new IDBFactory();
        const got = await run({ capture, events: EVENTS, thumbnails });
        expect(got).toEqual(want);
        expect(capture.grabbed).toEqual([1250, 9000, 8750, 15500]);
        expect(alone.grabbed).toHaveLength(36);

        // Taken by another capture, they are not this one's.
        const other = /** @type {any} */ (await openThumbnailStore('video', { ...capture, phaseMs: 0 }, FRAMES, { indexedDB: idb }));
        expect(await other.between(0, 21000)).toEqual([]);
    });

    it('thumbnails of another sampling, or of another pass, are forgotten on opening', async () => {
        const capture = fakeCapture();
        const kept = [{ ms: 0, thumbnail: new Uint8Array(1) }];
        const first = /** @type {any} */ (await openThumbnailStore('video', capture, FRAMES, { indexedDB: idb }));
        await first.put(kept);
        first.close();
        const shorter = /** @type {any} */ (await openThumbnailStore('video', capture, FRAMES.slice(0, 40), { indexedDB: idb }));
        expect(await shorter.between(0, 21000)).toEqual([]);
        await shorter.put(kept);
        shorter.close();
        const draft = /** @type {any} */ (await openThumbnailStore('other draft', capture, FRAMES, { indexedDB: idb }));
        draft.close();
        const back = /** @type {any} */ (await openThumbnailStore('video', capture, FRAMES.slice(0, 40), { indexedDB: idb }));
        expect(await back.between(0, 21000)).toEqual([]);
        back.close();
    });

    it('a thumbnail store that fails costs seeking, not rests', async () => {
        const hands = [8500, 1000];
        const want = await run({ capture: fakeCapture({ hands }), events: EVENTS });
        idb = new IDBFactory();
        const failing = /** @type {any} */ ({
            between: async () => {
                throw new DOMException('gone', 'UnknownError');
            }
        });
        expect(await run({ capture: fakeCapture({ hands }), events: EVENTS, thumbnails: failing })).toEqual(want);
    });

    it('a finished pass is read back without a picture, and a moved event is read again', async () => {
        await run({ capture: fakeCapture(), events: EVENTS });
        const same = fakeCapture();
        expect((await run({ capture: same, events: EVENTS })).length).toBe(3);
        expect(same.grabbed).toEqual([]);

        const moved = fakeCapture();
        const rests = await run({ capture: moved, events: [EVENTS[0], { t0: 12000, t1: 16000 }, EVENTS[2]] });
        expect(rests[2]).toMatchObject({ previousEndMs: 16000, ms: 16500 });
        expect(Math.min(...moved.grabbed)).toBe(16500);
    });

    it('what is read is worth its networks only', async () => {
        await run({ capture: fakeCapture(), events: EVENTS });
        const store = await openRestStore('video', { indexedDB: idb });
        const signature = (await store.head())?.signature;
        store.close();
        expect(Object.keys(CHECKER_MODELS)).toEqual(['checkers', 'bar']);
        for (const [kind, version] of Object.entries(CHECKER_MODELS)) expect(signature).toContain(`"${kind}":${version}`);
    });

    it.each([
        ['other corners', { corners: CORNERS.map(([x, y]) => /** @type {[number, number]} */ ([x, y + 0.01])) }],
        ['the same corners on another picture', { calibrationMs: 750 }]
    ])('%s: what was read is dropped', async (_what, calibration) => {
        await run({ capture: fakeCapture(), events: EVENTS });
        const capture = fakeCapture();
        await run({ capture, events: EVENTS, ...calibration });
        expect(capture.grabbed.length).toBeGreaterThan(0);
    });

    it('readings made before the pictures were registered are not read back', async () => {
        const capture = fakeCapture();
        const store = await openRestStore('video', { indexedDB: idb });
        await store.putHead({ signature: JSON.stringify([1, CHECKER_MODELS, capture.width, capture.height, capture.phaseMs, CORNERS]) });
        await store.put(EVENTS.map(({ t0 }, i) => ({ ms: t0, previousEndMs: i > 0 ? EVENTS[i - 1].t1 : null, rest: null })));
        store.close();
        expect(await run({ capture, events: EVENTS })).toHaveLength(3);
    });

    it('an event without a readable picture has no rest, and is not sought again', async () => {
        const blank = { fails: (/** @type {number} */ ms) => (ms > 8000 && ms < 12000 ? /** @type {const} */ ('black') : null) };
        const rests = await run({ capture: fakeCapture(blank), events: EVENTS });
        expect(rests.map((r) => r.rollMs)).toEqual([5000, 20000]);
        const again = fakeCapture(blank);
        await run({ capture: again, events: EVENTS });
        expect(again.grabbed).toEqual([]);
    });

    it('a board that is not found gives no rest', async () => {
        expect(await run({ capture: fakeCapture(), events: EVENTS, read: async () => null })).toEqual([]);
    });

    it('a picture the browser does not paint stops the pass instead of reading as none', async () => {
        const capture = fakeCapture({ fails: (ms) => (ms === 9000 ? 'unpainted' : null) });
        await expect(run({ capture, events: EVENTS })).rejects.toMatchObject({ reason: 'unpainted' });
    });

    it('a cancelled pass keeps what it read', async () => {
        const ac = new AbortController();
        await expect(run({ capture: fakeCapture(), events: EVENTS, signal: ac.signal, onProgress: () => ac.abort() })).rejects.toMatchObject({ name: 'AbortError' });
        const capture = fakeCapture();
        await run({ capture, events: EVENTS });
        expect(Math.min(...capture.grabbed)).toBe(8500);
    });
});

/** Two pictures, a black one between them, the pictures ending a second before the sound. */
function smallTrace() {
    const ramp = (/** @type {number} */ n, /** @type {number} */ step) => Float32Array.from({ length: n }, (_, i) => -i * step);
    return buildTrace({
        durationMs: 1999.2,
        dice: { radius: 20, ms: Int32Array.of(0, 500), peaks: ramp(48, 0.5), logp: ramp(112, 0.1), black: [250], endMs: 1000 },
        view: { homeRight: true, player1Light: false },
        rests: [{ previousEndMs: null, rollMs: 750, ms: 0, points: ramp(1152, 0.01), bar: ramp(10, 0.3), seen: new Float32Array(24).fill(1) }]
    });
}

describe('trace', () => {
    it('is the file Go reads in its own test', () => {
        const file = resolve(__dirname, '../../../pkg/blunderdb/assist/testdata/trace.json');
        expect(smallTrace()).toEqual(JSON.parse(readFileSync(file, 'utf8')));
    });

    it('encodes arrays longer than a call can take arguments', () => {
        const ms = Int32Array.from({ length: 50000 }, (_, i) => i);
        const { dice } = buildTrace({ durationMs: 1, dice: { radius: 1, ms, peaks: new Float32Array(0), logp: new Float32Array(0), black: [], endMs: null } });
        expect(new Int32Array(Uint8Array.from(atob(dice.ms), (c) => c.charCodeAt(0)).buffer)).toEqual(ms);
    });
});
