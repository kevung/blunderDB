// The picture of the board at rest before a roll: among the frames between the last move and the
// roll, the one closest to their pixelwise median. A hand present less than half the time is
// absent from the median, so a frame that shows it loses.

const THUMB_WIDTH = 160;
const THUMB_HEIGHT = 120;

const STEP_MS = 250;
const AFTER_PREVIOUS_MS = 500;
const BEFORE_ROLL_MS = 1500;
const SHORTEST_MS = 1000;
const FALLBACK_MS = 4000;

/**
 * Instants of the frames to compare, every 250 ms, none before the video starts. A roll too early
 * for any window leaves the first frame alone.
 * @param {number | null} previousEndMs end of the previous event, null before the first
 * @param {number} rollMs start of the roll
 * @returns {number[]}
 */
export function restInstants(previousEndMs, rollMs) {
    const last = rollMs - BEFORE_ROLL_MS;
    let first = (previousEndMs ?? 0) + AFTER_PREVIOUS_MS;
    if (previousEndMs === null || last - first < SHORTEST_MS) first = rollMs - FALLBACK_MS;
    const instants = [];
    for (let ms = Math.ceil(first / STEP_MS) * STEP_MS; ms <= last; ms += STEP_MS) if (ms >= 0) instants.push(ms);
    return instants.length > 0 ? instants : [0];
}

/** Raise when restThumbnail changes: the thumbnails kept before it are dropped. */
export const REST_THUMBNAIL_VERSION = 1;

/**
 * The 160×120 luminance a frame is compared by; a window's frames need not stay in memory.
 * @param {import('./tables.js').Frame} frame RGBA
 * @returns {Uint8Array}
 */
export function restThumbnail({ width, height, data }) {
    if (data.length !== width * height * 4) throw new RangeError('restThumbnail: RGBA frame expected');
    const out = new Uint8Array(THUMB_WIDTH * THUMB_HEIGHT);
    const luma = (/** @type {number} */ x, /** @type {number} */ y) => {
        const p = (y * width + x) * 4;
        return (data[p] * 9798 + data[p + 1] * 19235 + data[p + 2] * 3735 + 16384) >> 15;
    };
    const xs = taps(width, THUMB_WIDTH);
    const ys = taps(height, THUMB_HEIGHT);
    for (let j = 0, o = 0; j < THUMB_HEIGHT; j++)
        for (let i = 0; i < THUMB_WIDTH; i++) {
            const [x, ax] = xs[i];
            const [y, ay] = ys[j];
            const x1 = Math.min(x + 1, width - 1);
            const y1 = Math.min(y + 1, height - 1);
            const top = luma(x, y) * (2048 - ax) + luma(x1, y) * ax;
            const bottom = luma(x, y1) * (2048 - ax) + luma(x1, y1) * ax;
            out[o++] = ((((top >> 4) * (2048 - ay)) >> 16) + (((bottom >> 4) * ay) >> 16) + 2) >> 2;
        }
    return out;
}

// Weights in 1/2048 and the two truncations are the reference's integer arithmetic.
/** Bilinear taps along one axis: first pixel, weight of the next one in 1/2048. @param {number} from @param {number} to @returns {[number, number][]} */
function taps(from, to) {
    return Array.from({ length: to }, (_, i) => {
        const p = Math.max((i + 0.5) * (from / to) - 0.5, 0);
        const x = Math.min(Math.floor(p), from - 1);
        return [x, Math.round((p - x) * 2048)];
    });
}

/**
 * The frame closest to the median of its window.
 * @param {Uint8Array[]} thumbnails in time order
 * @returns {{ index: number, distance: number } | null} mean grey levels from the median; null for an empty window
 */
export function chooseRest(thumbnails) {
    const n = thumbnails.length;
    if (n === 0) return null;
    const sums = new Float64Array(n);
    const values = new Uint8Array(n);
    for (let p = 0; p < thumbnails[0].length; p++) {
        for (let k = 0; k < n; k++) values[k] = thumbnails[k][p];
        values.sort();
        const median = (values[(n - 1) >> 1] + values[n >> 1]) / 2;
        for (let k = 0; k < n; k++) sums[k] += Math.abs(thumbnails[k][p] - median);
    }
    let index = 0;
    for (let k = 1; k < n; k++) if (sums[k] < sums[index]) index = k;
    return { index, distance: sums[index] / thumbnails[0].length };
}
