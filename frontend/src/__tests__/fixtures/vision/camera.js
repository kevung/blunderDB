// A textured table drawn by numbers and the same one after the camera moved, as export/recalage_js.py
// and export/geometrie_js.py draw them: what follows a board across frames is tried on a known movement.

import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { applyHomography, invertHomography } from '../../../vision/geometry/homography.js';

const read = (/** @type {string} */ name) => JSON.parse(readFileSync(join(__dirname, 'f0', name), 'utf8'));
export const FIXTURE = read('synthetic-registration.json');
export const { largeur: width, hauteur: height, disques } = read('synthetic-geometry.json').image;
export const TABLES = { left: FIXTURE.tables.G, right: FIXTURE.tables.D };
const CORNERS = [...TABLES.left, ...TABLES.right];

/** @typedef {{ width: number, height: number, data: Uint8ClampedArray }} Picture */

/** The picture export/geometrie_js.py draws. @returns {Picture} */
export function calibrationPicture() {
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

/**
 * The same scene after the camera moved, a rectangle of it having moved otherwise.
 * @param {Picture} from @param {number[]} [movement] homography from the moved picture to the other @returns {Picture}
 */
export function movedPicture({ data: from }, movement = FIXTURE.mouvement) {
    const [a, b, c, d, e, f, g, h, i] = movement;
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
export function sha({ data }) {
    const bgr = new Uint8Array(width * height * 3);
    for (let p = 0, o = 0; p < data.length; p += 4) for (let c = 2; c >= 0; c--) bgr[o++] = data[p + c];
    return createHash('sha256').update(bgr).digest('hex');
}

/** Largest distance between the board's corners brought into the frame by both homographies. @param {number[]} H @param {number[]} K */
export function cornerGap(H, K) {
    const [a, b] = [H, K].map((M) => CORNERS.map((p) => applyHomography(/** @type {number[]} */ (invertHomography(M)), p)));
    return Math.max(...a.map(([x, y], i) => Math.hypot(x - b[i][0], y - b[i][1])));
}
