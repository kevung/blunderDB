import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { createHash } from 'node:crypto';
import { averageReaders, createModelLoader } from '../vision/nets/models.js';
import { conv, useSimd } from '../vision/nets/layers.js';
import { WINOGRAD_SOURCE_SHA256 } from '../vision/nets/winograd.wasm.js';

const FIXTURES = JSON.parse(readFileSync(join(__dirname, 'fixtures', 'vision', 'f0', 'synthetic-nets.json'), 'utf8'));
const WEIGHTS = join(__dirname, '..', '..', 'public', 'vision');
const TOLERANCE = 1e-3;

/** @typedef {{ shape: number[], b64: string }} Encoded */

/** @param {Encoded} a */
const bytes = (a) => new Uint8Array(Buffer.from(a.b64, 'base64'));

/** @param {Encoded} a */
const floats = (a) => new Float32Array(bytes(a).buffer);

/** @param {ArrayLike<number>} row */
const argmax = (row) => Array.from(row).reduce((best, v, i, all) => (v > all[best] ? i : best), 0);

/**
 * Le plus grand écart et les argmax différents, ligne par ligne.
 *
 * @param {Float32Array} got @param {Float32Array} want @param {number} classes
 */
function compare(got, want, classes) {
    expect(got.length).toBe(want.length);
    let delta = 0;
    let argmaxChanged = 0;
    for (let r = 0; r < got.length; r += classes) {
        const a = got.subarray(r, r + classes);
        const b = want.subarray(r, r + classes);
        for (let i = 0; i < classes; i++) delta = Math.max(delta, Math.abs(a[i] - b[i]));
        if (argmax(a) !== argmax(b)) argmaxChanged++;
    }
    return { delta, argmaxChanged, inputs: got.length / classes };
}

/** @param {ReturnType<typeof compare>} result */
function expectFaithful({ delta, argmaxChanged, inputs }) {
    expect(inputs).toBeGreaterThan(0);
    expect(argmaxChanged).toBe(0);
    expect(delta).toBeLessThanOrEqual(TOLERANCE);
}

// Node has WebAssembly SIMD: without the kernel, every user would get the slow fallback unseen.
it('the SIMD kernel loads', () => {
    expect(useSimd(true)).toBe(true);
});

// The module is committed: a kernel edited without `make vision-wasm` would not be the one that runs.
it('the SIMD kernel is built from its source', () => {
    const source = readFileSync(join(__dirname, '..', 'vision', 'nets', 'winograd.c'));
    expect(createHash('sha256').update(source).digest('hex')).toBe(WINOGRAD_SOURCE_SHA256);
});

// The kernel repeats the float64 operations of the JS in the same order: every decision downstream stays the
// one the JS would make, which a tolerance could not promise. Odd sizes reach the borders and the padded panels.
it('the SIMD kernel computes what the JS computes, bit for bit', () => {
    let seed = 7;
    const random = () => ((seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648) * 2 - 1;
    const tensor = (/** @type {number[]} */ shape) => ({ shape, data: Float32Array.from({ length: shape.reduce((a, b) => a * b) }, random) });
    for (const [inputs, outputs, height, width, dilation] of [
        [3, 13, 23, 37, 1],
        [16, 8, 17, 9, 2],
        [5, 21, 40, 31, 3]
    ]) {
        const weight = tensor([outputs, inputs, 3, 3]);
        const bias = tensor([outputs]);
        const input = { ...tensor([inputs, height, width]), channels: inputs, height, width };
        const before = useSimd(true);
        const simd = Float32Array.from(conv(weight, bias, { dilation })(input).data);
        useSimd(false);
        const js = conv(weight, bias, { dilation })(input).data;
        useSimd(before);
        expect(simd).toEqual(js);
    }
});

// Level 1 of the fidelity bench: torch computed these outputs from the original weights. The SIMD
// kernel and its JS fallback both answer for it.
describe.each([
    ['SIMD', true],
    ['JS', false]
])('vision networks against their torch references, %s', (_, on) => {
    let before = true;
    beforeAll(() => {
        before = useSimd(on);
    });
    afterAll(() => {
        useSimd(before);
    });
    const loader = createModelLoader([async (kind, version) => new Uint8Array(readFileSync(join(WEIGHTS, `${kind}.v${version}.safetensors`))).buffer]);

    it('checker reader', async () => {
        const want = floats(FIXTURES.pions.logp);
        const got = (await loader.load('checkers')).read(bytes(FIXTURES.pions.entrees_bgr));
        expectFaithful(compare(got, want, 48));
    });

    it('bar reader', async () => {
        const got = (await loader.load('bar')).read(bytes(FIXTURES.barre.entrees_bgr));
        expectFaithful(compare(got, floats(FIXTURES.barre.logpb), 5));
    });

    it.each([0, 1])('dice detector, image %i', async (image) => {
        const { entree_luma: luma, carte } = FIXTURES.des.detecteur[image];
        const [height, width] = luma.shape;
        const want = floats(carte);
        const map = (await loader.load('dice-detector')).detect(bytes(luma), width, height);
        expect([map.height, map.width]).toEqual(carte.shape);
        const logs = (/** @type {Float32Array} */ p) => Float32Array.from({ length: 2 * p.length }, (_, k) => Math.log(k % 2 ? p[k >> 1] : 1 - p[k >> 1]));
        expectFaithful(compare(logs(map.data), logs(want), 2));
        expect(argmax(map.data)).toBe(argmax(want));
    });

    it('both dice readers, alone and averaged', async () => {
        const crops = bytes(FIXTURES.des.lecteurs.vignettes);
        const alone = floats(FIXTURES.des.lecteurs.logp_par_lecteur);
        const readers = [await loader.load('dice-reader-a'), await loader.load('dice-reader-b')];
        readers.forEach((reader, i) => expectFaithful(compare(reader.read(crops), alone.slice((i * alone.length) / 2, ((i + 1) * alone.length) / 2), 7)));
        expectFaithful(compare(averageReaders(readers).read(crops), floats(FIXTURES.des.lecteurs.logp), 7));
    });

    // The layers reuse their buffers; a caller keeps what it was given.
    it('an output outlives the next call', async () => {
        const [first, second] = FIXTURES.des.detecteur;
        const detector = await loader.load('dice-detector');
        const detect = (/** @type {any} */ d) => detector.detect(bytes(d.entree_luma), d.entree_luma.shape[1], d.entree_luma.shape[0]).data;
        const map = detect(first);
        const mapBefore = map.slice();
        detect(second);
        expect(map).toEqual(mapBefore);

        const [a, b] = [await loader.load('dice-reader-a'), await loader.load('dice-reader-b')];
        for (const [model, input] of /** @type {const} */ ([
            [await loader.load('checkers'), FIXTURES.pions.entrees_bgr],
            [await loader.load('bar'), FIXTURES.barre.entrees_bgr],
            [a, FIXTURES.des.lecteurs.vignettes],
            [averageReaders([a, b]), FIXTURES.des.lecteurs.vignettes]
        ])) {
            const inputs = bytes(input);
            const size = inputs.length / input.shape[0];
            const out = model.read(inputs.subarray(0, size));
            const before = out.slice();
            expect(model.read(inputs.subarray(size, 2 * size))).not.toEqual(before);
            expect(out).toEqual(before);
        }
    });
});
