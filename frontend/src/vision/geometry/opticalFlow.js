// Corners of a picture and where they went in another one: Shi-Tomasi corners, then pyramidal
// Lucas-Kanade. The settings and the fixed-point steps are those of the OpenCV functions the
// campaign judged the registration with; pixel centres are at integer coordinates.

/** Side of the tracked window, and the margin around a level that lets it overhang the picture. */
const WINDOW = 21;
const HALF_WINDOW = 10;
const LEVELS = 4;
const MAX_STEPS = 30;
const STEP_EPSILON = 0.01;
/** Below this mean eigenvalue a window has no texture in some direction and cannot be followed. */
const MIN_EIGENVALUE = 1e-4;
/** Interpolation weights on 14 bits; luminance keeps 5 of them, gradients none. */
const WEIGHT_ONE = 1 << 14;
const GRADIENT_SCALE = 1 / (1 << 20);

/**
 * @typedef {{ data: ArrayLike<number>, width: number, height: number }} Luma one byte per pixel
 * @typedef {{ width: number, height: number, stride: number, luma: Uint8Array, dx: Int16Array, dy: Int16Array }} Level
 *   planes with a margin of WINDOW pixels: luminance mirrored, gradients zero
 * @typedef {Level[]} Pyramid full size first
 */

/** Index mirrored about the border pixel, which is not repeated. @param {number} i @param {number} n */
function mirror(i, n) {
    if (n === 1) return 0;
    const at = Math.abs(i) % (2 * n - 2);
    return at < n ? at : 2 * n - 2 - at;
}

/**
 * Strongest corners first, at least `distance` pixels apart.
 *
 * @param {Luma} image
 * @param {(x: number, y: number) => boolean} inside where corners may be taken
 * @param {{ count: number, quality: number, distance: number }} options `quality`: weakest corner kept, as a share of the strongest
 * @returns {[number, number][]}
 */
export function findCorners(image, inside, { count, quality, distance }) {
    const { width: w, height: h } = image;
    const strength = cornerStrength(image);
    const allowed = new Uint8Array(w * h);
    let strongest = 0;
    for (let y = 0, i = 0; y < h; y++)
        for (let x = 0; x < w; x++, i++)
            if (inside(x, y)) {
                allowed[i] = 1;
                strongest = Math.max(strongest, strength[i]);
            }
    const weakest = strongest * quality;
    /** @type {number[]} */
    const peaks = [];
    for (let y = 1; y < h - 1; y++)
        for (let x = 1; x < w - 1; x++) {
            const i = y * w + x;
            if (allowed[i] && strength[i] > weakest && isPeak(strength, i, w)) peaks.push(i);
        }
    peaks.sort((a, b) => strength[b] - strength[a] || b - a);

    /** @type {[number, number][]} */
    const corners = [];
    for (const i of peaks) {
        const x = i % w;
        const y = (i - x) / w;
        if (corners.some(([u, v]) => (u - x) ** 2 + (v - y) ** 2 < distance ** 2)) continue;
        corners.push([x, y]);
        if (corners.length === count) break;
    }
    return corners;
}

/** @param {Float32Array} strength @param {number} i @param {number} w */
function isPeak(strength, i, w) {
    for (const row of [i - w, i, i + w]) for (let n = row - 1; n <= row + 1; n++) if (strength[n] > strength[i]) return false;
    return true;
}

/** Smaller eigenvalue of the 3×3 gradient covariance, up to a constant factor. @param {Luma} image */
function cornerStrength({ data, width: w, height: h }) {
    const planes = [0, 1, 2].map(() => new Float64Array(w * h));
    for (let y = 0, i = 0; y < h; y++) {
        const [up, mid, down] = [mirror(y - 1, h) * w, y * w, mirror(y + 1, h) * w];
        for (let x = 0; x < w; x++, i++) {
            const [l, r] = [mirror(x - 1, w), mirror(x + 1, w)];
            const dx = data[up + r] + 2 * data[mid + r] + data[down + r] - data[up + l] - 2 * data[mid + l] - data[down + l];
            const dy = data[down + l] + 2 * data[down + x] + data[down + r] - data[up + l] - 2 * data[up + x] - data[up + r];
            planes[0][i] = dx * dx;
            planes[1][i] = dx * dy;
            planes[2][i] = dy * dy;
        }
    }
    const [xx, xy, yy] = planes.map((plane) => boxSum(plane, w, h));
    const out = new Float32Array(w * h);
    for (let i = 0; i < out.length; i++) out[i] = (xx[i] + yy[i]) / 2 - Math.hypot((xx[i] - yy[i]) / 2, xy[i]);
    return out;
}

/** @param {Float64Array} plane @param {number} w @param {number} h */
function boxSum(plane, w, h) {
    const rows = new Float64Array(w * h);
    for (let y = 0, i = 0; y < h; y++) for (let x = 0; x < w; x++, i++) rows[i] = plane[i] + plane[y * w + mirror(x - 1, w)] + plane[y * w + mirror(x + 1, w)];
    const out = new Float64Array(w * h);
    for (let y = 0, i = 0; y < h; y++) for (let x = 0; x < w; x++, i++) out[i] = rows[i] + rows[mirror(y - 1, h) * w + x] + rows[mirror(y + 1, h) * w + x];
    return out;
}

/** @param {Luma} image @returns {Pyramid} */
export function buildPyramid(image) {
    const levels = [buildLevel(image)];
    for (let plane = image; levels.length < LEVELS;) {
        plane = reduce(plane);
        if (plane.width <= WINDOW || plane.height <= WINDOW) break;
        levels.push(buildLevel(plane));
    }
    return levels;
}

/** Half size after a 5×5 binomial blur. @param {Luma} image @returns {Luma} */
function reduce({ data, width: w, height: h }) {
    const width = (w + 1) >> 1;
    const height = (h + 1) >> 1;
    const columns = Array.from({ length: width }, (_, x) => [-2, -1, 0, 1, 2].map((d) => mirror(2 * x + d, w)));
    const rows = new Int32Array(width * h);
    for (let y = 0, o = 0; y < h; y++)
        for (let x = 0; x < width; x++, o++) {
            const [a, b, c, d, e] = columns[x];
            const at = y * w;
            rows[o] = data[at + a] + data[at + e] + 4 * (data[at + b] + data[at + d]) + 6 * data[at + c];
        }
    const out = new Uint8Array(width * height);
    for (let y = 0, o = 0; y < height; y++) {
        const [a, b, c, d, e] = [-2, -1, 0, 1, 2].map((s) => mirror(2 * y + s, h) * width);
        for (let x = 0; x < width; x++, o++) out[o] = (rows[a + x] + rows[e + x] + 4 * (rows[b + x] + rows[d + x]) + 6 * rows[c + x] + 128) >> 8;
    }
    return { data: out, width, height };
}

/** @param {Luma} image @returns {Level} */
function buildLevel({ data, width, height }) {
    const stride = width + 2 * WINDOW;
    const size = stride * (height + 2 * WINDOW);
    const luma = new Uint8Array(size);
    for (let y = -WINDOW, o = 0; y < height + WINDOW; y++) {
        const row = mirror(y, height) * width;
        for (let x = -WINDOW; x < width + WINDOW; x++) luma[o++] = data[row + mirror(x, width)];
    }
    const dx = new Int16Array(size);
    const dy = new Int16Array(size);
    for (let y = 0; y < height; y++)
        for (let x = 0, i = (y + WINDOW) * stride + WINDOW; x < width; x++, i++) {
            const [u, d] = [i - stride, i + stride];
            dx[i] = 3 * (luma[u + 1] + luma[d + 1] - luma[u - 1] - luma[d - 1]) + 10 * (luma[i + 1] - luma[i - 1]);
            dy[i] = 3 * (luma[d - 1] + luma[d + 1] - luma[u - 1] - luma[u + 1]) + 10 * (luma[d] - luma[u]);
        }
    return { width, height, stride, luma, dx, dy };
}

/**
 * Where each point of one picture is in another of the same size.
 * @param {Pyramid} from
 * @param {Pyramid} to
 * @param {ReadonlyArray<readonly [number, number]>} points
 * @returns {([number, number] | null)[]} null for a point without texture or gone out of the picture
 */
export function trackPoints(from, to, points) {
    const patch = { luma: new Int16Array(WINDOW * WINDOW), dx: new Int16Array(WINDOW * WINDOW), dy: new Int16Array(WINDOW * WINDOW) };
    return points.map((point) => {
        /** @type {[number, number]} */
        const at = [point[0] / 2 ** from.length, point[1] / 2 ** from.length];
        let followed = false;
        for (let l = from.length - 1; l >= 0; l--) {
            at[0] *= 2;
            at[1] *= 2;
            // A coarse level may fail where the next one succeeds: only the full size one decides.
            followed = trackLevel(from[l], to[l], point[0] / 2 ** l, point[1] / 2 ** l, at, patch);
        }
        return followed ? at : null;
    });
}

/**
 * @param {Level} from @param {Level} to @param {number} x @param {number} y point in `from`
 * @param {[number, number]} at guess in `to`, moved in place
 * @param {{ luma: Int16Array, dx: Int16Array, dy: Int16Array }} patch
 */
function trackLevel(from, to, x, y, at, patch) {
    const start = windowAt(from, x - HALF_WINDOW, y - HALF_WINDOW);
    if (!start) return false;
    let xx = 0;
    let xy = 0;
    let yy = 0;
    {
        const { i: origin, w00, w01, w10, w11 } = start;
        const { stride, luma, dx, dy } = from;
        for (let v = 0, o = 0; v < WINDOW; v++)
            for (let u = 0, i = origin + v * stride; u < WINDOW; u++, i++, o++) {
                const d = i + stride;
                const gx = (dx[i] * w00 + dx[i + 1] * w01 + dx[d] * w10 + dx[d + 1] * w11 + 8192) >> 14;
                const gy = (dy[i] * w00 + dy[i + 1] * w01 + dy[d] * w10 + dy[d + 1] * w11 + 8192) >> 14;
                patch.luma[o] = (luma[i] * w00 + luma[i + 1] * w01 + luma[d] * w10 + luma[d + 1] * w11 + 256) >> 9;
                patch.dx[o] = gx;
                patch.dy[o] = gy;
                xx += gx * gx;
                xy += gx * gy;
                yy += gy * gy;
            }
    }
    xx *= GRADIENT_SCALE;
    xy *= GRADIENT_SCALE;
    yy *= GRADIENT_SCALE;
    const det = xx * yy - xy * xy;
    const smaller = (xx + yy - Math.sqrt((xx - yy) ** 2 + 4 * xy * xy)) / (2 * WINDOW * WINDOW);
    if (smaller < MIN_EIGENVALUE || det < 2 ** -23) return false;

    let lastX = 0;
    let lastY = 0;
    for (let step = 0; step < MAX_STEPS; step++) {
        const here = windowAt(to, at[0] - HALF_WINDOW, at[1] - HALF_WINDOW);
        if (!here) return false;
        const { i: origin, w00, w01, w10, w11 } = here;
        const { stride, luma } = to;
        let bx = 0;
        let by = 0;
        for (let v = 0, o = 0; v < WINDOW; v++)
            for (let u = 0, i = origin + v * stride; u < WINDOW; u++, i++, o++) {
                const d = i + stride;
                const diff = ((luma[i] * w00 + luma[i + 1] * w01 + luma[d] * w10 + luma[d + 1] * w11 + 256) >> 9) - patch.luma[o];
                bx += diff * patch.dx[o];
                by += diff * patch.dy[o];
            }
        const moveX = ((xy * by - yy * bx) * GRADIENT_SCALE) / det;
        const moveY = ((xy * bx - xx * by) * GRADIENT_SCALE) / det;
        at[0] += moveX;
        at[1] += moveY;
        if (moveX * moveX + moveY * moveY <= STEP_EPSILON ** 2) break;
        if (step > 0 && Math.abs(moveX + lastX) < STEP_EPSILON && Math.abs(moveY + lastY) < STEP_EPSILON) {
            // Two steps that cancel out: the minimum is between them.
            at[0] -= moveX / 2;
            at[1] -= moveY / 2;
            break;
        }
        lastX = moveX;
        lastY = moveY;
    }
    return windowAt(to, at[0] - HALF_WINDOW, at[1] - HALF_WINDOW) !== null;
}

/**
 * The window whose top left corner is at (x, y): its first pixel and the four bilinear weights.
 * @param {Level} level @param {number} x @param {number} y
 */
function windowAt({ width, height, stride }, x, y) {
    const ix = Math.floor(x);
    const iy = Math.floor(y);
    if (!(ix >= -WINDOW && ix < width && iy >= -WINDOW && iy < height)) return null;
    const a = x - ix;
    const b = y - iy;
    const w00 = Math.round((1 - a) * (1 - b) * WEIGHT_ONE);
    const w01 = Math.round(a * (1 - b) * WEIGHT_ONE);
    const w10 = Math.round((1 - a) * b * WEIGHT_ONE);
    return { i: (iy + WINDOW) * stride + ix + WINDOW, w00, w01, w10, w11: WEIGHT_ONE - w00 - w01 - w10 };
}
