import 'fake-indexeddb/auto';
import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { runDicePass } from '../vision/dicePass.js';
import { openDiceStore } from '../vision/diceStore.js';
import { createDiceChain, medianMap, RADII, scoreRadius } from '../vision/nets/dice.js';
import { averageReaders } from '../vision/nets/models.js';
import { realWorkers, rememberingLoader } from './fixtures/vision/diceWorker.js';

const FIXTURE = JSON.parse(readFileSync(join(__dirname, 'fixtures', 'vision', 'f0', 'synthetic-dice-chain.json'), 'utf8'));
const TOLERANCE = 1e-3;
// The Winograd kernel sums in float32, in another order than torch: the log-probabilities move a little more.
const LOGP_TOLERANCE = 5e-3;

/** @param {{ b64: string }} a */
const bytes = (a) => new Uint8Array(Buffer.from(a.b64, 'base64'));
const [COUNT, HEIGHT, WIDTH] = FIXTURE.images_bgr.shape;
const BGR = bytes(FIXTURE.images_bgr);
const IMAGES = Array.from({ length: COUNT }, (_, n) => {
    const data = new Uint8ClampedArray(WIDTH * HEIGHT * 4).fill(255);
    for (let i = 0, p = n * WIDTH * HEIGHT * 3; i < data.length; i += 4, p += 3) data.set([BGR[p + 2], BGR[p + 1], BGR[p]], i);
    return { data, width: WIDTH, height: HEIGHT };
});
const TIMES = Array.from({ length: FIXTURE.instants }, (_, k) => k * FIXTURE.pas_ms);
/** The synthetic video: a few images repeated, others from the second five-minute slice on. @param {number} ms */
const imageAt = (ms) => ((ms / FIXTURE.pas_ms) % FIXTURE.periode) + (ms >= 300000 ? FIXTURE.periode : 0);

/** @param {ArrayLike<number>} a @param {ArrayLike<number>} b */
const gap = (a, b) => Array.from(a).reduce((m, v, i) => Math.max(m, Math.abs(v - b[i])), 0);
/** @param {Float32Array} row */
const argmax = (row) => row.indexOf(Math.max(...row));

// The reference is the Python chain, unchanged, run on the same drawn images (ADR-0110).
describe('dice chain against the Python chain', { timeout: 30000 }, () => {
    const loader = rememberingLoader();

    it('scores every radius alike', async () => {
        const reader = averageReaders([await loader.load('dice-reader-a'), await loader.load('dice-reader-b')]);
        const chain = createDiceChain({ detector: await loader.load('dice-detector'), reader });
        const sample = TIMES.filter((_, i) => i % (TIMES.length / 80) === 0).map(imageAt);
        const scores = RADII.map((radius) => {
            const lumas = IMAGES.map((image) => chain.scale(image, radius));
            const maps = lumas.map(chain.detect);
            const background = medianMap(sample.map((n) => maps[n].data));
            const readings = lumas.map((luma, n) => chain.read(luma, maps[n], background, radius));
            return scoreRadius(sample.map((n) => readings[n]));
        });
        expect(scores).toHaveLength(FIXTURE.notes.length);
        expect(gap(scores, FIXTURE.notes)).toBeLessThanOrEqual(1e-5);
    });

    it('a radius is scored on the two peaks that read best, not on the two highest', () => {
        const peaks = new Float32Array(24).fill(1e-3);
        const logp = new Float32Array(56);
        [
            [0.9, 0.1],
            [0.5, 0.9],
            [0.48, 1e-6]
        ].forEach(([height, reject], i) => {
            peaks[i * 3 + 2] = height;
            logp[i * 7 + 6] = Math.log(reject);
        });
        expect(scoreRadius([{ peaks, logp }])).toBeCloseTo(0.9, 6);
    });

    it('the pass picks the same radius, peaks and readings on the whole video', async () => {
        const store = await openDiceStore('synthetic');
        const capture = { width: WIDTH, height: HEIGHT, phaseMs: 62, grab: async (/** @type {number} */ ms) => IMAGES[imageAt(ms)] };
        const cache = await runDicePass({ capture, times: TIMES, store, workers: 3, createWorker: realWorkers(loader) });
        store.close();
        expect(cache.radius).toBe(FIXTURE.des.rayon);
        expect(Array.from(cache.ms)).toEqual(TIMES);

        const instants = new Int32Array(bytes(FIXTURE.des.ms).buffer);
        const peaks = new Float32Array(bytes(FIXTURE.des.P).buffer);
        const logp = new Float32Array(bytes(FIXTURE.des.lp).buffer);
        const row = new Map(Array.from(instants, (ms, i) => [imageAt(ms), i]));
        expect(row.size).toBe(COUNT);
        let place = 0;
        let delta = 0;
        let changed = 0;
        TIMES.forEach((ms, i) => {
            const j = /** @type {number} */ (row.get(imageAt(ms)));
            place = Math.max(place, gap(cache.peaks.subarray(i * 24, i * 24 + 24), peaks.subarray(j * 24, j * 24 + 24)));
            for (let k = 0; k < 8; k++) {
                const got = cache.logp.subarray((i * 8 + k) * 7, (i * 8 + k + 1) * 7);
                const want = logp.subarray((j * 8 + k) * 7, (j * 8 + k + 1) * 7);
                delta = Math.max(delta, gap(got, want));
                if (argmax(got) !== argmax(want)) changed++;
            }
        });
        expect(place).toBeLessThanOrEqual(TOLERANCE);
        expect(delta).toBeLessThanOrEqual(LOGP_TOLERANCE);
        expect(changed).toBe(0);
    });
});
