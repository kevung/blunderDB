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
 * Workers answering at once: the third radius scores best, and a reading says which frame it came from
 * and which background it was given.
 * @param {ReturnType<typeof fakeCapture>} capture
 * @param {{ kinds?: string[], delay?: number }} [options] `delay`: ms before a reading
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
            if (delay && m.kind === 'read') setTimeout(answer, delay);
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
    it('reads every instant once, in order, with the one background', async () => {
        const capture = fakeCapture();
        const { create, made } = fakeWorkers(capture);
        /** @type {string[]} */
        const stages = [];
        const cache = await run({ capture, createWorker: create, onProgress: ({ stage, done, total }) => void (done === total && stages.push(`${stage} ${total}`)) });
        expect(cache.radius).toBe(RADII[2]);
        expect(Array.from(cache.ms)).toEqual(TIMES);
        expect(TIMES.every((_, i) => cache.peaks[i * 24] === i && cache.logp[i * 56] === 0)).toBe(true);
        expect(stages).toEqual(['scale 80', 'background 30', 'read 1600']);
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

    it('takes its settings in the two minutes from the calibration, and nothing further', async () => {
        const capture = fakeCapture();
        await run({ capture, settingsMs: 100000, createWorker: fakeWorkers(capture).create });
        const settings = capture.grabbed.slice(0, 80 + 30);
        expect(capture.grabbed[80 + 30]).toBe(0);
        expect(Math.min(...settings)).toBe(100000);
        expect(Math.max(...settings)).toBeLessThan(100000 + SETTINGS_MS);

        // Calibrated near the end, the window is moved back to hold before it.
        expect(settingsWindow(TIMES, 390000)).toEqual(TIMES.filter((ms) => ms >= TIMES[TIMES.length - 1] - SETTINGS_MS && ms < TIMES[TIMES.length - 1]));
        expect(settingsWindow(TIMES.slice(0, 100), 0)).toEqual(TIMES.slice(0, 100));
    });

    it('hands what it read so far to onRead, chunk by chunk, before reading on', async () => {
        const capture = fakeCapture();
        /** @type {[number, number, number][]} */
        const seen = [];
        const cache = await run({
            capture,
            createWorker: fakeWorkers(capture).create,
            chunkMs: 60000,
            async onRead(prefix, to) {
                seen.push([to, prefix.ms.length, capture.grabbed.filter((ms) => ms > to).length]);
            }
        });
        expect(seen.map(([to]) => to)).toEqual([59750, 119750, 179750, 239750, 299750, 359750, 399750]);
        // Each prefix is every instant up to its end, and nothing was read beyond it but the settings.
        expect(seen.map(([to, n]) => n === TIMES.filter((ms) => ms <= to).length)).toEqual(seen.map(() => true));
        expect(seen[0][2]).toBeLessThanOrEqual(80 + 30);
        expect(Array.from(cache.ms)).toEqual(TIMES);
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
