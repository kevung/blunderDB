import { beforeAll, describe, expect, it } from 'vitest';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { prepareRegistration, registerFrame } from '../vision/geometry/index.js';
import { applyHomography, invertHomography } from '../vision/geometry/homography.js';
import { buildPyramid, trackPoints } from '../vision/geometry/opticalFlow.js';
import { toLuma } from '../vision/pixels.js';

const read = (/** @type {string} */ name) => JSON.parse(readFileSync(join(__dirname, 'fixtures', 'vision', 'f0', name), 'utf8'));
const FIXTURE = read('synthetic-registration.json');
const { largeur: width, hauteur: height, disques } = read('synthetic-geometry.json').image;
const TABLES = { left: FIXTURE.tables.G, right: FIXTURE.tables.D };
const CORNERS = [...TABLES.left, ...TABLES.right];

/** @typedef {{ width: number, height: number, data: Uint8ClampedArray }} Picture */

/** The picture export/geometrie_js.py draws. @returns {Picture} */
function calibrationPicture() {
    const data = new Uint8ClampedArray(width * height * 4).fill(255);
    for (let y = 0, p = 0; y < height; y++)
        for (let x = 0; x < width; x++, p += 4) {
            let color = [0, 1, 2].map((c) => 70 + 30 * c + ((3 * x + 5 * y) % 17));
            for (const [a, b, r, ...bgr] of disques) {
                const d = (x - a) ** 2 + (y - b) ** 2;
                if (d <= r * r) color = d <= (r - 2) ** 2 ? bgr : bgr.map((/** @type {number} */ v) => v >> 1);
            }
            const noise = (((((x * 7919 + y * 104729) % 65521) * 48271) % 65521) % 9) - 4;
            for (let c = 0; c < 3; c++) data[p + 2 - c] = color[c] + noise;
        }
    return { width, height, data };
}

/** The same scene after the camera moved, a rectangle of it having moved otherwise. @param {Picture} from @returns {Picture} */
function movedPicture({ data: from }) {
    const [a, b, c, d, e, f, g, h, i] = FIXTURE.mouvement;
    const [x0, y0, x1, y1, dx, dy] = FIXTURE.main;
    const data = new Uint8ClampedArray(width * height * 4).fill(255);
    for (let y = 0, p = 0; y < height; y++)
        for (let x = 0; x < width; x++, p += 4) {
            const w = g * x + h * y + i;
            const hand = x >= x0 && x < x1 && y >= y0 && y < y1;
            const u = Math.floor(((a * x + b * y + c) * 16) / w) + (hand ? 16 * dx : 0);
            const v = Math.floor(((d * x + e * y + f) * 16) / w) + (hand ? 16 * dy : 0);
            const [iu, iv, fu, fv] = [u >> 4, v >> 4, u & 15, v & 15];
            const seen = iu >= 0 && iv >= 0 && iu + 1 < width && iv + 1 < height;
            const q = (iv * width + iu) * 4;
            for (let k = 0; k < 3; k++) {
                const top = from[q + k] * (16 - fu) + from[q + 4 + k] * fu;
                const bottom = from[q + width * 4 + k] * (16 - fu) + from[q + width * 4 + 4 + k] * fu;
                data[p + k] = seen ? (top * (16 - fv) + bottom * fv + 128) >> 8 : 0;
            }
        }
    return { width, height, data };
}

/** sha256 of the picture as OpenCV holds it, BGR. @param {Picture} picture */
function sha({ data }) {
    const bgr = new Uint8Array(width * height * 3);
    for (let p = 0, o = 0; p < data.length; p += 4) for (let c = 2; c >= 0; c--) bgr[o++] = data[p + c];
    return createHash('sha256').update(bgr).digest('hex');
}

/** Largest distance between the board's corners brought into the frame by both homographies. @param {number[]} H @param {number[]} K */
function cornerGap(H, K) {
    const [a, b] = [H, K].map((M) => CORNERS.map((p) => applyHomography(/** @type {number[]} */ (invertHomography(M)), p)));
    return Math.max(...a.map(([x, y], i) => Math.hypot(x - b[i][0], y - b[i][1])));
}

describe('registration against the campaign chain', () => {
    /** @type {Picture} */ let calibration;
    /** @type {Picture} */ let moved;
    /** @type {ReturnType<typeof prepareRegistration>} */ let reference;
    beforeAll(() => {
        calibration = calibrationPicture();
        moved = movedPicture(calibration);
        reference = prepareRegistration(calibration, TABLES);
    });

    it('works on the pictures the reference was computed on', () => {
        expect([sha(calibration), sha(moved)]).toEqual([FIXTURE.reference, FIXTURE.image]);
    });

    it('takes the same corners, strongest first', () => {
        expect(reference.corners).toEqual(FIXTURE.coins);
    });

    it('follows each corner to the same place', () => {
        const found = trackPoints(reference.pyramid, buildPyramid(toLuma(moved)), FIXTURE.coins);
        FIXTURE.suivis.forEach((/** @type {number[] | null} */ want, /** @type {number} */ i) => {
            if (want) expect(Math.hypot((found[i]?.[0] ?? NaN) - want[0], (found[i]?.[1] ?? NaN) - want[1])).toBeLessThan(0.01);
        });
    });

    it('gives the same homography, the camera movement and not that of the hand', () => {
        const { homography, points, inliers } = registerFrame(reference, moved);
        if (!homography) throw new Error('the board is in the frame');
        expect(cornerGap(homography, FIXTURE.homographie)).toBeLessThan(0.01);
        expect(cornerGap(homography, FIXTURE.mouvement)).toBeLessThan(0.2);
        expect(Math.abs(points - FIXTURE.points)).toBeLessThanOrEqual(3);
        expect(Math.abs(inliers - FIXTURE.accord)).toBeLessThanOrEqual(3);
        expect(inliers).toBeLessThan(points);
    });

    it('gives the same homography again', () => {
        expect(registerFrame(reference, moved)).toEqual(registerFrame(reference, moved));
    });

    it('says the board is not there rather than that the camera did not move', () => {
        const black = { width, height, data: new Uint8ClampedArray(width * height * 4) };
        expect(registerFrame(reference, black)).toEqual({ homography: null, points: 0, inliers: 0 });
        // Texture of its own: a few corners land somewhere, and no ten of them agree.
        const other = { width, height, data: Uint8ClampedArray.from(black.data, (_, i) => ((((i >> 2) * 7919) % 65521) * 48271) % 251) };
        const lost = registerFrame(reference, other);
        expect(lost.homography).toBeNull();
        expect(lost.inliers).toBeLessThan(10);
    });

    it.each([
        [1.2, true],
        [1.45, false]
    ])('board %f times as wide: accepted %s', (zoom, accepted) => {
        const [w, h] = [320, 240];
        const scene = (/** @type {number} */ z) => {
            const data = new Uint8ClampedArray(w * h * 4);
            for (let i = 0; i < data.length; i++) {
                const p = i >> 2;
                const [x, y] = [((p % w) - w / 2) / z, (Math.floor(p / w) - h / 2) / z];
                data[i] = 128 + 50 * Math.sin(x / 7 + 2 * Math.sin(y / 19)) + 50 * Math.sin(y / 8 + 2 * Math.sin(x / 23));
            }
            return { width: w, height: h, data };
        };
        /** @type {(x0: number, x1: number) => [number, number][]} */
        const table = (x0, x1) => [
            [x0, 70],
            [x1, 70],
            [x1, 170],
            [x0, 170]
        ];
        const { homography, inliers } = registerFrame(prepareRegistration(scene(1), { left: table(100, 155), right: table(165, 220) }), scene(zoom));
        expect(inliers).toBeGreaterThan(30);
        expect(homography !== null).toBe(accepted);
    });

    it('refuses a homography that fewer than ten corners agree on', () => {
        const [w, h] = [320, 240];
        // Sixteen dots, each gone its own way: every corner is followed, no movement explains them.
        const dots = (/** @type {number} */ reach) => {
            const data = new Uint8ClampedArray(w * h * 4).fill(60);
            for (let k = 0; k < 16; k++) {
                const [a, b] = [95 + (k % 4) * 42 + reach * Math.sin(k * 5), 60 + (k >> 2) * 40 + reach * Math.cos(k * k * 3)];
                for (let y = Math.floor(b - 9); y < b + 9; y++)
                    for (let x = Math.floor(a - 9); x < a + 9; x++) data.fill(60 + 180 * Math.exp(-((x - a) ** 2 + (y - b) ** 2) / 8), (y * w + x) * 4, (y * w + x) * 4 + 4);
            }
            return { width: w, height: h, data };
        };
        /** @type {(x0: number, x1: number) => [number, number][]} */
        const table = (x0, x1) => [
            [x0, 50],
            [x1, 50],
            [x1, 190],
            [x0, 190]
        ];
        const { homography, points, inliers } = registerFrame(prepareRegistration(dots(0), { left: table(85, 155), right: table(165, 235) }), dots(10));
        expect(points).toBeGreaterThanOrEqual(10);
        expect(inliers).toBeGreaterThanOrEqual(4);
        expect(inliers).toBeLessThan(10);
        expect(homography).toBeNull();
    });

    it('refuses a frame of another size', () => {
        expect(() => registerFrame(reference, { width: height, height: width, data: moved.data })).toThrow(RangeError);
    });
});
