import { describe, expect, it } from 'vitest';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { chooseRest, cutBands, rectifyBoard, restThumbnail } from '../vision/geometry/index.js';
import { createModelLoader } from '../vision/nets/models.js';

const FIXTURE = JSON.parse(readFileSync(join(__dirname, 'fixtures', 'vision', 'f0', 'synthetic-geometry.json'), 'utf8'));
const WEIGHTS = join(__dirname, '..', '..', 'public', 'vision');

const sha = (/** @type {Uint8Array} */ a) => createHash('sha256').update(a).digest('hex');
const floats = (/** @type {{ b64: string }} */ a) => new Float32Array(new Uint8Array(Buffer.from(a.b64, 'base64')).buffer);

/** The picture export/geometrie_js.py draws, whole numbers only. @param {number} [seed] @param {boolean} [hand] */
function picture(seed = 0, hand = false) {
    const { largeur: width, hauteur: height, disques } = FIXTURE.image;
    const color = new Int16Array(width * height * 3);
    for (let y = 0, o = 0; y < height; y++) for (let x = 0; x < width; x++) for (let c = 0; c < 3; c++) color[o++] = 70 + 30 * c + ((3 * x + 5 * y) % 17);
    for (const [a, b, r, ...bgr] of disques)
        for (let y = Math.max(b - r, 0); y <= Math.min(b + r, height - 1); y++)
            for (let x = Math.max(a - r, 0); x <= Math.min(a + r, width - 1); x++) {
                const d = (x - a) ** 2 + (y - b) ** 2;
                if (d <= r * r) for (let c = 0; c < 3; c++) color[(y * width + x) * 3 + c] = d <= (r - 2) ** 2 ? bgr[c] : bgr[c] >> 1;
            }
    if (hand) for (let y = 120; y < 400; y++) for (let x = 80; x < 520; x++) color.set([90, 120, 190], (y * width + x) * 3);
    const data = new Uint8ClampedArray(width * height * 4).fill(255);
    for (let y = 0, p = 0; y < height; y++)
        for (let x = 0; x < width; x++, p++) {
            const noise = (((((x * 7919 + y * 104729 + seed * 1299709) % 65521) * 48271) % 65521) % 9) - 4;
            for (let c = 0; c < 3; c++) data[p * 4 + 2 - c] = color[p * 3 + c] + noise;
        }
    return { width, height, data };
}

/** @param {Float32Array} got @param {Float32Array} want @param {number} classes */
function expectSameReading(got, want, classes) {
    expect(got.length).toBe(want.length);
    const argmax = (/** @type {Float32Array} */ row) => row.indexOf(Math.max(...row));
    for (let r = 0; r < want.length; r += classes) {
        const [a, b] = [got.subarray(r, r + classes), want.subarray(r, r + classes)];
        expect(argmax(a)).toBe(argmax(b));
        expect(Math.max(...a.map((v, i) => Math.abs(v - b[i])))).toBeLessThanOrEqual(1e-3);
    }
}

// The readers amplify a grey level: the port gives the reference's bytes, not a close picture. The
// reference itself is OpenCV 5 on AVX2; its sampling order, hence a few roundings, follows the processor.
describe('board geometry against the campaign chain', () => {
    const loader = createModelLoader([async (kind, version) => new Uint8Array(readFileSync(join(WEIGHTS, `${kind}.v${version}.safetensors`))).buffer]);

    it.each([
        ['on the calibration frame', 0],
        ['through a registration homography', 1],
        ['from corners between two pixels', 2]
    ])(
        'same board, bands and readings %s',
        async (_name, i) => {
            const want = FIXTURE.cas[i];
            const board = rectifyBoard(picture(), { left: want.tables.G, right: want.tables.D }, want.recalage ?? undefined);
            if (!board) throw new Error('fixture: the corners are a board');
            expect(sha(board.bgr)).toBe(want.plateau);
            const bands = cutBands(board);
            expect(sha(bands.points)).toBe(want.cases);
            expect(sha(bands.bar)).toBe(want.barre);
            bands.seen.forEach((v, n) => expect(v).toBeCloseTo(want.vu[n], 12));
            expectSameReading((await loader.load('checkers')).read(bands.points), floats(want.logp), 48);
            expectSameReading((await loader.load('bar')).read(bands.bar), floats(want.logpb), 5);
        },
        30_000
    );

    it('same picture at rest, without the hand', () => {
        const { mains, images, vignette, choisie, ecart } = FIXTURE.repos;
        const thumbnails = Array.from({ length: images }, (_, k) => restThumbnail(picture(k, mains.includes(k))));
        expect(sha(thumbnails[2])).toBe(vignette);
        const rest = chooseRest(thumbnails);
        expect(rest?.index).toBe(choisie);
        expect(rest?.distance).toBeCloseTo(ecart, 4);
    });
});
