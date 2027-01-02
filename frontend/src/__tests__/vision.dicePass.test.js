import { IDBFactory } from 'fake-indexeddb';
import 'fake-indexeddb/auto';
import { beforeEach, describe, expect, it } from 'vitest';
import { runDicePass, SETTINGS_MS, settingsWindow } from '../vision/dicePass.js';
import { openDiceStore } from '../vision/diceStore.js';
import { BlackFrameError } from '../vision/frameCapture.js';
import { DICE_MODELS, RADII } from '../vision/nets/dice.js';
import { openThumbnailStore } from '../vision/restPass.js';
import { fakeWorker } from './fixtures/vision/diceWorker.js';

const TIMES = Array.from({ length: 1600 }, (_, k) => k * 250);

/** @type {IDBFactory} */
let idb;
beforeEach(() => {
    idb = new IDBFactory();
});

/** A capture whose frames carry their instant, and which counts what is out at once. */
function fakeCapture() {
    const state = {
        width: 4,
        height: 2,
        phaseMs: 62,
        /** @type {number[]} */
        grabbed: [],
        out: 0,
        most: 0,
        /** @type {(ms: number) => void} */
        before: () => {},
        async grab(/** @type {number} */ ms) {
            state.before(ms);
            state.grabbed.push(ms);
            state.most = Math.max(state.most, ++state.out);
            return { data: Float32Array.of(ms / 250), width: 4, height: 2 };
        }
    };
    return state;
}

/**
 * Workers answering at once: the third radius scores best, a map is worth its slice, and a reading
 * says which frame and which slice it came from.
 * @param {ReturnType<typeof fakeCapture>} capture
 * @param {{ kinds?: string[], delay?: number | ((ms: number) => number) }} [options] `delay`: ms before a reading, or
 *   those of the frame at this instant
 */
function fakeWorkers(capture, { kinds = [], delay = 0 } = {}) {
    /** @type {ReturnType<typeof fakeWorker>[]} */
    const made = [];
    const create = () => {
        let held = 0;
        const worker = fakeWorker((m, post) => {
            kinds.push(m.kind);
            /** @type {Record<string, () => any>} */
            const answers = {
                sample: () => (held++, RADII.map(() => new Float32Array(1))),
                score: () => RADII.map((_, i) => Array.from({ length: held }, () => ({ peaks: new Float32Array(24).fill(0.5), logp: new Float32Array(56).fill(i === 2 ? -5 : -1) }))),
                map: () => Float32Array.of(Math.floor(m.image.data[0] / 1200)),
                prepare: () => null,
                read: () => ({ peaks: new Float32Array(24).fill(m.image.data[0]), logp: new Float32Array(56).fill(m.slice), thumbnail: m.thumbnail ? Uint8Array.of(m.image.data[0]) : undefined })
            };
            const result = answers[m.kind]();
            const answer = () => {
                if (m.image) capture.out--;
                post({ id: m.id, result });
            };
            const wait = m.kind !== 'read' ? 0 : typeof delay === 'function' ? delay(m.image.data[0] * 250) : delay;
            if (wait) setTimeout(answer, wait);
            else answer();
        });
        made.push(worker);
        return worker;
    };
    return { create, made };
}

/** @param {Omit<Partial<Parameters<typeof runDicePass>[0]>, 'capture'> & { capture: ReturnType<typeof fakeCapture> }} options */
async function run(options) {
    const store = await openDiceStore('video', { indexedDB: idb });
    try {
        return await runDicePass(/** @type {any} */ ({ times: TIMES, workers: 3, store, ...options }));
    } finally {
        store.close();
    }
}

describe('dice pass', () => {
    it('reads every instant once, in order, with the background of its slice', async () => {
        const capture = fakeCapture();
        const { create, made } = fakeWorkers(capture);
        /** @type {string[]} */
        const stages = [];
        const cache = await run({ capture, createWorker: create, onProgress: ({ stage, done, total }) => void (done === total && stages.push(`${stage} ${total}`)) });
        expect(cache.radius).toBe(RADII[2]);
        expect(Array.from(cache.ms)).toEqual(TIMES);
        expect(TIMES.every((_, i) => cache.peaks[i * 24] === i && cache.logp[i * 56] === (i < 1200 ? 0 : 1))).toBe(true);
        expect(stages).toEqual(['scale 80', 'background 40', 'read 1600']);
        expect(made.map((w) => w.terminated)).toEqual([true, true, true]);
    });

    it('keeps at most two frames per worker out at once', async () => {
        const capture = fakeCapture();
        await run({ capture, times: TIMES.slice(0, 600), createWorker: fakeWorkers(capture, { delay: 3 }).create });
        // The one more is the frame in the hand of the capture.
        expect(capture.most).toBeGreaterThan(3);
        expect(capture.most).toBeLessThanOrEqual(3 * 2 + 1);
    });

    it('a cancelled pass keeps what it read, and the next one only reads the rest', async () => {
        const capture = fakeCapture();
        const ac = new AbortController();
        const first = fakeWorkers(capture);
        const onProgress = (/** @type {any} */ { stage, done }) => void (stage === 'read' && done === 500 && ac.abort());
        await expect(run({ capture, createWorker: first.create, onProgress, signal: ac.signal })).rejects.toMatchObject({ name: 'AbortError' });
        expect(first.made.every((w) => w.terminated)).toBe(true);

        const store = await openDiceStore('video', { indexedDB: idb });
        const kept = await store.instants();
        store.close();
        expect(kept.length).toBeGreaterThanOrEqual(500);
        expect(kept.length).toBeLessThan(510);

        const again = fakeCapture();
        /** @type {string[]} */
        const kinds = [];
        /** @type {number[]} */
        const starts = [];
        const cache = await run({ capture: again, createWorker: fakeWorkers(again, { kinds }).create, onProgress: ({ done }) => void starts.push(done) });
        expect(again.grabbed).toEqual(TIMES.filter((ms) => !kept.includes(ms)));
        expect(new Set(kinds)).toEqual(new Set(['prepare', 'read']));
        expect(starts[0]).toBe(kept.length + 1);
        expect(Array.from(cache.ms)).toEqual(TIMES);
        expect(TIMES.every((_, i) => cache.peaks[i * 24] === i)).toBe(true);
    });

    it('an instant the video does not give is neither black nor the end, and only the next pass asks for it again', async () => {
        const capture = fakeCapture();
        const refused = TIMES[701];
        capture.before = (ms) => {
            if (ms === refused) throw new BlackFrameError(ms, 'unreadable');
        };
        const cache = await run({ capture, createWorker: fakeWorkers(capture).create });
        expect(Array.from(cache.ms)).toEqual(TIMES.filter((ms) => ms !== refused));
        expect([cache.black, cache.endMs]).toEqual([[], null]);

        const again = fakeCapture();
        const whole = await run({ capture: again, createWorker: fakeWorkers(again).create });
        expect(again.grabbed).toEqual([refused]);
        expect(Array.from(whole.ms)).toEqual(TIMES);
    });

    it('stopped while it prepares, it keeps the slices whose background is made', async () => {
        const cut = fakeCapture();
        let background = false;
        cut.before = (ms) => {
            if (background && ms >= 350000) throw new Error('the video failed');
        };
        const onProgress = (/** @type {any} */ { stage }) => void (background = stage === 'background');
        await expect(run({ capture: cut, createWorker: fakeWorkers(cut).create, onProgress })).rejects.toThrow('the video failed');

        const again = fakeCapture();
        /** @type {string[]} */
        const kinds = [];
        /** @type {any[]} */
        const progress = [];
        const cache = await run({ capture: again, createWorker: fakeWorkers(again, { kinds }).create, onProgress: (p) => void progress.push(p) });
        expect(kinds).not.toContain('sample');
        expect(kinds.filter((k) => k === 'map')).toHaveLength(10);
        expect(progress[0]).toEqual({ stage: 'background', done: 31, total: 40 });
        expect(TIMES.every((_, i) => cache.peaks[i * 24] === i && cache.logp[i * 56] === (i < 1200 ? 0 : 1))).toBe(true);
    });

    it('hands what it read so far to onRead, chunk by chunk, before reading on', async () => {
        const capture = fakeCapture();
        /** @type {[number, number, number, boolean][]} */
        const seen = [];
        const cache = await run({
            capture,
            createWorker: fakeWorkers(capture).create,
            chunkMs: 60000,
            async onRead(prefix, to, provisional) {
                seen.push([to, prefix.ms.length, capture.grabbed.filter((ms) => ms > to).length, provisional]);
            }
        });
        expect(seen.map(([to]) => to)).toEqual([59750, 119750, 179750, 239750, 299750, 359750, 399750]);
        expect(seen.every(([to, n, , provisional]) => !provisional && n === TIMES.filter((ms) => ms <= to).length)).toBe(true);
        // Nothing was read beyond a prefix but the settings.
        expect(seen[0][2]).toBeLessThanOrEqual(80 + 40);
        expect(Array.from(cache.ms)).toEqual(TIMES);
    });

    it('reads the start first with the settings of the calibration, then the whole video as without it', async () => {
        const plain = fakeCapture();
        const expected = await run({ capture: plain, createWorker: fakeWorkers(plain).create });
        idb = new IDBFactory();

        const capture = fakeCapture();
        /** @type {[number, boolean, number][]} */
        const seen = [];
        const cache = await run({
            capture,
            createWorker: fakeWorkers(capture).create,
            settingsMs: 100000,
            provisionalMs: 120000,
            chunkMs: 60000,
            async onRead(prefix, to, provisional) {
                seen.push([to, provisional, prefix.ms.length]);
            }
        });
        expect(seen.map(([to, provisional]) => `${to} ${provisional}`)).toEqual([
            '59750 true',
            '119750 true',
            '119750 false',
            '179750 false',
            '239750 false',
            '299750 false',
            '359750 false',
            '399750 false'
        ]);
        // Before the first proposals, only the two minutes from the calibration were sought.
        const settings = capture.grabbed.slice(0, 80 + 30);
        expect(Math.min(...settings)).toBe(100000);
        expect(Math.max(...settings)).toBeLessThan(100000 + SETTINGS_MS);
        expect(capture.grabbed.slice(80 + 30, 80 + 30 + 240)).toEqual(TIMES.slice(0, 240));
        expect(settingsWindow(TIMES, 390000)).toEqual(TIMES.filter((ms) => ms >= TIMES[TIMES.length - 1] - SETTINGS_MS && ms < TIMES[TIMES.length - 1]));

        expect(cache.radius).toBe(expected.radius);
        expect([Array.from(cache.ms), Array.from(cache.peaks), Array.from(cache.logp)]).toEqual([Array.from(expected.ms), Array.from(expected.peaks), Array.from(expected.logp)]);
        // The cache holds the settled readings only: a new pass reads nothing and proposes nothing provisional.
        const again = fakeCapture();
        /** @type {boolean[]} */
        const later = [];
        await run({
            capture: again,
            createWorker: fakeWorkers(again).create,
            settingsMs: 100000,
            provisionalMs: 120000,
            chunkMs: 60000,
            onRead: async (_p, _to, provisional) => void later.push(provisional)
        });
        expect([again.grabbed.length, later.length]).toEqual([0, 0]);
    });

    it('bounded to part of the video, it reads and proposes within the bounds, calibrated before them or not', async () => {
        const times = TIMES.filter((ms) => ms >= 150000 && ms <= 350000);
        const plain = fakeCapture();
        const expected = await run({ capture: plain, times, createWorker: fakeWorkers(plain).create });
        idb = new IDBFactory();
        const capture = fakeCapture();
        /** @type {[number, boolean][]} */
        const seen = [];
        const cache = await run({
            capture,
            times,
            createWorker: fakeWorkers(capture).create,
            settingsMs: 50000,
            provisionalMs: 120000,
            chunkMs: 60000,
            async onRead(prefix, to, provisional) {
                seen.push([to, provisional]);
                expect(Array.from(prefix.ms).every((ms) => ms >= times[0] && ms <= to)).toBe(true);
            }
        });
        expect(seen.map(([to, provisional]) => `${to} ${provisional}`)).toEqual(['179750 true', '239750 true', '269750 true', '299750 false', '350000 false']);
        expect(capture.grabbed.slice(0, 80 + 30).every((ms) => ms >= times[0] && ms < times[0] + SETTINGS_MS)).toBe(true);
        expect(settingsWindow(times, 900000).every((ms) => ms >= times[times.length - 1] - SETTINGS_MS)).toBe(true);
        expect([Array.from(cache.ms), Array.from(cache.peaks), Array.from(cache.logp)]).toEqual([Array.from(expected.ms), Array.from(expected.peaks), Array.from(expected.logp)]);
    });

    it('hands provisional readings over by instant, whatever order the workers answer in', async () => {
        const capture = fakeCapture();
        /** @type {number[][]} */
        const prefixes = [];
        await run({
            capture,
            createWorker: fakeWorkers(capture, { delay: (ms) => (ms % 1000 === 0 ? 4 : 0) }).create,
            settingsMs: 100000,
            provisionalMs: 120000,
            chunkMs: 60000,
            async onRead(prefix, _to, provisional) {
                if (provisional) prefixes.push(Array.from(prefix.ms));
            }
        });
        expect(prefixes.length).toBe(2);
        expect(prefixes.map((ms) => ms.every((v, i) => i === 0 || ms[i - 1] < v))).toEqual([true, true]);
    });

    it('a failing provisional trace costs itself only: the reading goes on to the same cache', async () => {
        const plain = fakeCapture();
        const expected = await run({ capture: plain, createWorker: fakeWorkers(plain).create });
        idb = new IDBFactory();
        const capture = fakeCapture();
        /** @type {number[]} */
        const asked = [];
        const cache = await run({
            capture,
            createWorker: fakeWorkers(capture).create,
            settingsMs: 100000,
            provisionalMs: 120000,
            chunkMs: 60000,
            async onRead(_prefix, to, provisional) {
                asked.push(to);
                if (provisional) throw new Error('not a trace of observations');
            }
        });
        expect(asked.length).toBe(8);
        expect([Array.from(cache.ms), Array.from(cache.peaks), Array.from(cache.logp)]).toEqual([Array.from(expected.ms), Array.from(expected.peaks), Array.from(expected.logp)]);
    });

    it('a failing settled trace ends the pass with its error', async () => {
        const capture = fakeCapture();
        /** @type {boolean[]} */
        const asked = [];
        const pass = run({
            capture,
            createWorker: fakeWorkers(capture).create,
            settingsMs: 100000,
            provisionalMs: 120000,
            chunkMs: 60000,
            async onRead(_prefix, _to, provisional) {
                asked.push(provisional);
                if (!provisional) throw new Error('not a trace of observations');
            }
        });
        await expect(pass).rejects.toThrow('not a trace of observations');
        expect(asked.filter((p) => !p)).toHaveLength(1);
    });

    it('a provisional failure the whole trace would meet too ends the pass at once', async () => {
        const capture = fakeCapture();
        /** @type {number[]} */
        const asked = [];
        const pass = run({
            capture,
            createWorker: fakeWorkers(capture).create,
            settingsMs: 100000,
            provisionalMs: 120000,
            chunkMs: 60000,
            lasting: (cause) => cause instanceof RangeError,
            async onRead(_prefix, to) {
                asked.push(to);
                throw new RangeError('no player 1 checker');
            }
        });
        await expect(pass).rejects.toThrow('no player 1 checker');
        expect(asked).toHaveLength(1);
        // Past the first provisional part, the pass proper would have grabbed every instant.
        expect(capture.grabbed.length).toBeLessThan(TIMES.length);
    });

    it('stopped while a trace is computed, the pass ends on the abort', async () => {
        const capture = fakeCapture();
        const ac = new AbortController();
        /** @type {number[]} */
        const asked = [];
        const pass = run({
            capture,
            createWorker: fakeWorkers(capture).create,
            settingsMs: 100000,
            provisionalMs: 120000,
            chunkMs: 60000,
            signal: ac.signal,
            async onRead(_prefix, to) {
                asked.push(to);
                ac.abort(new DOMException('cancelled', 'AbortError'));
                throw new Error('the trace saw the abort');
            }
        });
        await expect(pass).rejects.toMatchObject({ name: 'AbortError' });
        expect(asked).toHaveLength(1);
    });

    it('keeps the thumbnail of every picture it reads, for the rest pass', async () => {
        const capture = fakeCapture();
        const thumbnails = /** @type {any} */ (await openThumbnailStore('video', capture, TIMES, { indexedDB: idb }));
        const cache = await run({ capture, createWorker: fakeWorkers(capture).create, thumbnails });
        const kept = await thumbnails.between(0, Infinity);
        expect(kept.map((/** @type {any} */ t) => t.ms)).toEqual(Array.from(cache.ms));
        expect(kept.every((/** @type {any} */ t) => t.thumbnail.length === 1)).toBe(true);
    });

    // A full quota under WebKitGTK: the thumbnails only spare the rest pass some seeking, the dice are read the same.
    it('a thumbnail store that refuses to write changes nothing to the dice', async () => {
        const capture = fakeCapture();
        const want = await run({ capture, createWorker: fakeWorkers(capture).create });
        idb = new IDBFactory();
        const again = fakeCapture();
        let puts = 0;
        const thumbnails = /** @type {any} */ ({
            put: async () => {
                puts++;
                throw new DOMException('full', 'QuotaExceededError');
            }
        });
        expect(await run({ capture: again, createWorker: fakeWorkers(again).create, thumbnails })).toEqual(want);
        expect(puts).toBe(1);
    });

    it('a finished pass is read back without a worker nor a frame', async () => {
        const capture = fakeCapture();
        const cache = await run({ capture, createWorker: fakeWorkers(capture).create });
        const again = await run({
            capture: fakeCapture(),
            createWorker: () => {
                throw new Error('no worker expected');
            }
        });
        expect(again).toEqual(cache);
    });

    it('a cache of another sampling is dropped', async () => {
        const capture = fakeCapture();
        await run({ capture, createWorker: fakeWorkers(capture).create });
        const shorter = fakeCapture();
        const cache = await run({ capture: shorter, times: TIMES.slice(0, 900), createWorker: fakeWorkers(shorter).create });
        expect(cache.ms).toHaveLength(900);
        expect(shorter.grabbed.length).toBeGreaterThan(900);
    });

    it('two videos do not share a cache', async () => {
        const capture = fakeCapture();
        await run({ capture, createWorker: fakeWorkers(capture).create });
        const other = await openDiceStore('video 2', { indexedDB: idb });
        expect([await other.head(), await other.instants()]).toEqual([undefined, []]);
        other.close();
    });

    it('black frames of the video are set aside, and not sought again', async () => {
        const capture = fakeCapture();
        const { create } = fakeWorkers(capture);
        capture.before = (ms) => {
            if (ms < 2000) throw new BlackFrameError(ms, 'black');
        };
        const cache = await run({ capture, createWorker: create });
        expect([cache.black, cache.endMs]).toEqual([TIMES.slice(0, 8), null]);
        expect(Array.from(cache.ms)).toEqual(TIMES.slice(8));
        const again = fakeCapture();
        expect((await run({ capture: again, createWorker: create })).black).toEqual(cache.black);
        expect(again.grabbed).toEqual([]);
    });

    it('instants past the last picture are set aside, sampled ones included, and not sought again', async () => {
        const capture = fakeCapture();
        const { create } = fakeWorkers(capture);
        const end = 200000;
        capture.before = (ms) => {
            if (ms >= end) throw new BlackFrameError(ms, 'ended');
        };
        const cache = await run({ capture, createWorker: create });
        expect(Array.from(cache.ms)).toEqual(TIMES.filter((ms) => ms < end));
        expect([cache.black, cache.endMs]).toEqual([[], end]);
        const again = fakeCapture();
        expect(await run({ capture: again, createWorker: create })).toEqual(cache);
        expect(again.grabbed).toEqual([]);
    });

    it('a pass cancelled past the last picture still knows where it was', async () => {
        const capture = fakeCapture();
        const { create } = fakeWorkers(capture);
        const ac = new AbortController();
        capture.before = (ms) => {
            if (ms >= 200000) throw new BlackFrameError(ms, 'ended');
        };
        const onProgress = (/** @type {any} */ { stage, done }) => void (stage === 'read' && done === 1000 && ac.abort());
        await expect(run({ capture, createWorker: create, onProgress, signal: ac.signal })).rejects.toMatchObject({ name: 'AbortError' });
        const cache = await run({ capture, createWorker: create });
        expect([cache.ms.length, cache.black, cache.endMs]).toEqual([800, [], 200000]);
    });

    it('a picture read further on undoes an end set by an interrupted pass', async () => {
        const capture = fakeCapture();
        const ac = new AbortController();
        capture.before = (ms) => {
            if (ms >= 200000) throw new BlackFrameError(ms, 'ended');
        };
        const onProgress = (/** @type {any} */ { stage, done }) => void (stage === 'read' && done === 1000 && ac.abort());
        await expect(run({ capture, createWorker: fakeWorkers(capture).create, onProgress, signal: ac.signal })).rejects.toMatchObject({ name: 'AbortError' });
        const again = fakeCapture();
        const cache = await run({ capture: again, createWorker: fakeWorkers(again).create });
        expect([Array.from(cache.ms), cache.black, cache.endMs]).toEqual([TIMES, [], null]);
    });

    it('a finished cache whose end is followed by pictures reads again what it took for the end', async () => {
        const first = fakeCapture();
        await run({ capture: first, createWorker: fakeWorkers(first).create });
        // As caches were written before their readings said which were past the end.
        const store = await openDiceStore('video', { indexedDB: idb });
        const none = new Float32Array(0);
        await store.putHead({ .../** @type {any} */ (await store.head()), endMs: 200000 });
        await store.put([1000, 200000, 200250].map((ms) => ({ ms, peaks: none, logp: none })));
        store.close();

        const stuck = fakeCapture();
        stuck.before = (ms) => {
            throw new BlackFrameError(ms, 'ended');
        };
        const doubtful = await run({ capture: stuck, createWorker: fakeWorkers(stuck).create });
        expect([doubtful.ms.length, doubtful.black, doubtful.endMs]).toEqual([1597, [1000], null]);

        const again = fakeCapture();
        const cache = await run({ capture: again, createWorker: fakeWorkers(again).create });
        expect(again.grabbed).toEqual([200000, 200250]);
        expect([cache.ms.length, cache.black, cache.endMs]).toEqual([1599, [1000], null]);
    });

    it('a cache is worth its networks and its capture only', async () => {
        const capture = fakeCapture();
        await run({ capture, createWorker: fakeWorkers(capture).create });
        const store = await openDiceStore('video', { indexedDB: idb });
        const signature = (await store.head())?.signature;
        store.close();
        for (const [kind, version] of Object.entries(DICE_MODELS)) expect(signature).toContain(`"${kind}":${version}`);
        const shifted = Object.assign(fakeCapture(), { phaseMs: 0 });
        await run({ capture: shifted, createWorker: fakeWorkers(shifted).create });
        expect(shifted.grabbed.length).toBeGreaterThanOrEqual(TIMES.length);
    });

    it('a worker that cannot be made closes those made before it', async () => {
        const capture = fakeCapture();
        const { create, made } = fakeWorkers(capture);
        const createWorker = () => {
            if (made.length === 1) throw new Error('no more workers');
            return create();
        };
        await expect(run({ capture, createWorker })).rejects.toThrow('no more workers');
        expect(made.map((w) => w.terminated)).toEqual([true]);
    });

    it('a frame the browser does not paint stops the pass', async () => {
        const capture = fakeCapture();
        const { create, made } = fakeWorkers(capture);
        capture.before = (ms) => {
            if (ms === 250) throw new BlackFrameError(ms, 'unpainted');
        };
        await expect(run({ capture, createWorker: create })).rejects.toThrow(/no frame was painted/);
        expect(made.every((w) => w.terminated)).toBe(true);
    });

    it('an error in a worker stops the pass with its message', async () => {
        const capture = fakeCapture();
        const create = () => fakeWorker((m, post) => post({ id: m.id, error: 'vision: HTTP 404' }));
        await expect(run({ capture, createWorker: create })).rejects.toThrow('vision: HTTP 404');
    });

    it('cancelling does not wait for a busy worker', async () => {
        const ac = new AbortController();
        const pass = run({ capture: fakeCapture(), createWorker: () => fakeWorker(() => setTimeout(() => ac.abort(), 20)), signal: ac.signal });
        await expect(pass).rejects.toMatchObject({ name: 'AbortError' });
    });

    it('a worker that does not start stops the pass', async () => {
        const capture = fakeCapture();
        const create = () => {
            const worker = fakeWorker(() => setTimeout(() => worker.onerror?.(/** @type {any} */ ({ message: '' })), 0));
            return worker;
        };
        await expect(run({ capture, createWorker: create })).rejects.toThrow(/failed to start/);
    });
});
