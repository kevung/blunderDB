import 'fake-indexeddb/auto';
import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { runDicePass, settingsWindow } from '../vision/dicePass.js';
import { openDiceStore } from '../vision/diceStore.js';
import { createDiceChain, medianMap, RADII, scoreRadius } from '../vision/nets/dice.js';
import { averageReaders } from '../vision/nets/models.js';
import { realWorkers, rememberingLoader } from './fixtures/vision/diceWorker.js';

const FIXTURE = JSON.parse(readFileSync(join(__dirname, 'fixtures', 'vision', 'f0', 'synthetic-dice-chain.json'), 'utf8'));
const TOLERANCE = 1e-3;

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

    // The pass takes its settings in the window after the calibration, where the Python chain takes them over the
    // whole video: its readings are those of the same networks given that window's radius and background.
    it('the pass reads every frame with the radius and the background of its window', async () => {
        const reader = averageReaders([await loader.load('dice-reader-a'), await loader.load('dice-reader-b')]);
        const chain = createDiceChain({ detector: await loader.load('dice-detector'), reader });
        const window = settingsWindow(TIMES, 0);
        const spread = (/** @type {number} */ count) =>
            window
                .filter((_, i) => i % Math.max(Math.floor(window.length / count), 1) === 0)
                .slice(0, count)
                .map(imageAt);
        const scores = RADII.map((radius) => {
            const lumas = IMAGES.map((image) => chain.scale(image, radius));
            const maps = lumas.map(chain.detect);
            const sample = spread(80);
            const background = medianMap(sample.map((n) => maps[n].data));
            return scoreRadius(sample.map((n) => chain.read(lumas[n], maps[n], background, radius)));
        });
        const radius = RADII[scores.indexOf(Math.max(...scores))];
        const lumas = IMAGES.map((image) => chain.scale(image, radius));
        const maps = lumas.map(chain.detect);
        const background = medianMap(spread(30).map((n) => maps[n].data));

        const store = await openDiceStore('synthetic');
        const capture = { width: WIDTH, height: HEIGHT, phaseMs: 62, grab: async (/** @type {number} */ ms) => IMAGES[imageAt(ms)] };
        const cache = await runDicePass({ capture, times: TIMES, store, workers: 3, createWorker: realWorkers(loader) });
        store.close();
        expect(cache.radius).toBe(radius);
        expect(Array.from(cache.ms)).toEqual(TIMES);
        let delta = 0;
        TIMES.forEach((ms, i) => {
            const n = imageAt(ms);
            const want = chain.read(lumas[n], maps[n], background, radius);
            delta = Math.max(delta, gap(cache.peaks.subarray(i * 24, i * 24 + 24), want.peaks), gap(cache.logp.subarray(i * 56, i * 56 + 56), want.logp));
        });
        expect(delta).toBeLessThanOrEqual(TOLERANCE);
    });
});
