import { describe, expect, it } from 'vitest';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { chooseRest, cutBands, rectifyBoard, restThumbnail } from '../vision/geometry/index.js';
import { createModelLoader } from '../vision/nets/models.js';

const FIXTURE = JSON.parse(readFileSync(join(__dirname, 'fixtures', 'vision', 'f0', 'synthetic-geometry.json'), 'utf8'));
const WEIGHTS = join(__dirname, '..', '..', 'public', 'vision');
const TABLES = { left: FIXTURE.tables.G, right: FIXTURE.tables.D };

const sha = (/** @type {Uint8Array} */ a) => createHash('sha256').update(a).digest('hex');
const floats = (/** @type {{ b64: string }} */ a) => new Float32Array(new Uint8Array(Buffer.from(a.b64, 'base64')).buffer);

/** The picture export/geometrie_js.py draws, whole numbers only. @param {number} [seed] @param {boolean} [hand] */
function picture(seed = 0, hand = false) {
    const { largeur: width, hauteur: height, disques } = FIXTURE.image;
    const data = new Uint8ClampedArray(width * height * 4);
    for (let y = 0; y < height; y++)
        for (let x = 0; x < width; x++) {
            let bgr = [0, 1, 2].map((c) => 70 + 30 * c + ((3 * x + 5 * y) % 17));
            for (const [a, b, r, ...color] of disques) {
                const d = (x - a) ** 2 + (y - b) ** 2;
                if (d <= (r - 2) ** 2) bgr = color;
                else if (d <= r * r) bgr = color.map((/** @type {number} */ v) => v >> 1);
            }
            if (hand && y >= 60 && y < 200 && x >= 40 && x < 260) bgr = [90, 120, 190];
            const noise = (((((x * 7919 + y * 104729 + seed * 1299709) % 65521) * 48271) % 65521) % 9) - 4;
            data.set([bgr[2] + noise, bgr[1] + noise, bgr[0] + noise, 255], (y * width + x) * 4);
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

// The readers amplify a grey level: the port gives the reference's bytes, not a close picture.
describe('board geometry against the campaign chain', () => {
    const loader = createModelLoader([async (kind, version) => new Uint8Array(readFileSync(join(WEIGHTS, `${kind}.v${version}.safetensors`))).buffer]);

    it.each([
        ['on the calibration frame', 0],
        ['through a registration homography', 1]
    ])('same board, bands and readings %s', async (_name, i) => {
        const want = FIXTURE.cas[i];
        const board = rectifyBoard(picture(), TABLES, want.recalage ?? undefined);
        if (!board) throw new Error('fixture: the corners are a board');
        expect(sha(board.bgr)).toBe(want.plateau);
        const bands = cutBands(board);
        expect(sha(bands.points)).toBe(want.cases);
        expect(sha(bands.bar)).toBe(want.barre);
        bands.seen.forEach((v, n) => expect(v).toBeCloseTo(want.vu[n], 12));
        expectSameReading((await loader.load('checkers')).read(bands.points), floats(want.logp), 48);
        expectSameReading((await loader.load('bar')).read(bands.bar), floats(want.logpb), 5);
    });

    it('same picture at rest, without the hand', () => {
        const { mains, images, vignette, choisie, ecart } = FIXTURE.repos;
        const thumbnails = Array.from({ length: images }, (_, k) => restThumbnail(picture(k, mains.includes(k))));
        expect(sha(thumbnails[2])).toBe(vignette);
        const rest = chooseRest(thumbnails);
        expect(rest?.index).toBe(choisie);
        expect(rest?.distance).toBeCloseTo(ecart, 4);
    });
});
