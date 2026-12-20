// The two tables of the board, rectified side by side with the bar between them, and the bands
// the checker and bar readers take from them. The readers were trained on what OpenCV produces
// from the same frame, so sampling, rounding and band margins are part of their input contract:
// a nicer interpolation here would read worse. A frame reaches them reduced to FRAME_LINES, the
// size they were trained and measured at. Pixel centres are at integer coordinates.

import { applyHomography, computeHomography, invertMatrix, multiplyHomographies, solveLinear } from './homography.js';

/** Lines of a frame, as `frameSize` reduces it; a portrait frame may have them as columns. */
const FRAME_LINES = 480;

/** Rectified board: left table, bar, right table. */
const TABLE_WIDTH = 300;
const BAR_WIDTH = 60;
const HEIGHT = 520;
const HALF = HEIGHT / 2;
export const BOARD_SIZE = Object.freeze({ width: 2 * TABLE_WIDTH + BAR_WIDTH, height: HEIGHT });

/** Every band is this wide once reduced; it shows its neighbours on both sides. */
const BAND_WIDTH = 40;
const POINT_WIDTH = TABLE_WIDTH / 6;
const POINT_MARGIN = 15;
const BAR_MARGIN = 10;
const POINT_HEIGHT = 128;
const BAR_HEIGHT = 2 * POINT_HEIGHT;

export const IDENTITY = Object.freeze([1, 0, 0, 0, 1, 0, 0, 0, 1]);

/**
 * @typedef {[number, number]} Point
 * @typedef {{ width: number, height: number, data: ArrayLike<number> }} Frame RGBA, as a canvas gives it, reduced to 480 lines (`frameSize`)
 * @typedef {{ left: Point[], right: Point[] }} Tables corners of each table in the frame's pixels: top left,
 *   top right, bottom right, bottom left, as seen with the bottom player's side down
 * @typedef {{ bgr: Uint8Array, seen: Uint8Array }} RectifiedBoard `BOARD_SIZE` pixels; `seen` is 1 where the frame covers the board
 * @typedef {{ points: Uint8Array, bar: Uint8Array, seen: Float64Array }} Bands
 *   `points`: 24 BGR bands of 40×128 end to end, top row then bottom row, left to right, each with the board's edge first;
 *   `bar`: one BGR band of 40×256; `seen`: share of each point's band the frame covers
 */

/**
 * Points whose outer corner is clicked to calibrate both tables, walking round the board in the
 * bottom player's numbering.
 */
export const TABLE_CORNERS = Object.freeze([1, 6, 7, 12, 13, 18, 19, 24]);

/**
 * The tables seen from the bottom player's side, whichever way his home lies.
 *
 * @param {ReadonlyArray<readonly number[]>} corners in the order of TABLE_CORNERS, as fractions of the picture
 * @param {number} width frame size in pixels
 * @param {number} height
 * @returns {Tables | null} null when the corners cannot be two tables side by side
 */
export function tablesFromCorners(corners, width, height) {
    if (corners.length !== TABLE_CORNERS.length) return null;
    const p = /** @type {Point[]} */ (corners.map(([x, y]) => [x * width - 0.5, y * height - 0.5]));
    const [c1, c6, c7, c12, c13, c18, c19, c24] = p;
    const tables = homeOnRight(corners) ? { left: [c13, c18, c7, c12], right: [c19, c24, c1, c6] } : { left: [c24, c19, c6, c1], right: [c18, c13, c12, c7] };
    // Corners of the bar clicked the wrong way round still make three convex panels: one is turned over.
    const sound = panels(tables).every((panel) => signedArea(panel.corners) > 0 && panelHomography(panel));
    return sound ? tables : null;
}

/**
 * Whether the bottom player bears off on the right of the tables `tablesFromCorners` gives.
 * @param {ReadonlyArray<readonly number[]>} corners in the order of TABLE_CORNERS
 */
export function homeOnRight(corners) {
    return signedArea([0, 3, 4, 7].map((i) => /** @type {Point} */ ([corners[i][0], corners[i][1]]))) > 0;
}

/** Positive when the points turn clockwise on screen. @param {Point[]} quad */
function signedArea(quad) {
    return quad.reduce((sum, [x, y], i) => {
        const [u, v] = quad[(i + 1) % quad.length];
        return sum + x * v - u * y;
    }, 0);
}

/**
 * The band a checker stands in, numbered as `Bands.points`.
 * @param {ReadonlyArray<readonly number[]>} corners in the order of TABLE_CORNERS
 * @param {readonly number[]} at both as fractions of the picture
 * @returns {number | null} null on the bar or off the board
 */
export function bandAt(corners, at) {
    const tables = tablesFromCorners(corners, 1, 1);
    if (!tables) return null;
    for (const panel of panels(tables)) {
        const H = panelHomography(panel);
        if (!H || panel.width === BAR_WIDTH) continue;
        const [x, y] = applyHomography(H, [at[0] - 0.5, at[1] - 0.5]);
        if (!(x >= 0 && x < TABLE_WIDTH && y >= 0 && y < HEIGHT)) continue;
        return (y < HALF ? 0 : 12) + (panel.x > 0 ? 6 : 0) + Math.floor(x / POINT_WIDTH);
    }
    return null;
}

/**
 * The colour of the checkers of a band known to hold some.
 * @param {Float32Array} logProbabilities what the checker reader gives for the 24 bands
 * @param {number} band
 * @returns {0 | 1} 0 dark, 1 light
 */
export function checkerColor(logProbabilities, band) {
    const [dark, light] = [1, 2].map((color) => {
        const start = (band * 3 + color) * 16;
        return logProbabilities.subarray(start, start + 16).reduce((sum, lp) => sum + Math.exp(lp), 0);
    });
    return light > dark ? 1 : 0;
}

/** @param {{ corners: Point[], width: number }} panel @returns {number[] | null} frame → panel */
function panelHomography({ corners, width }) {
    /** @type {Point[]} */
    const panel = [
        [0, 0],
        [width, 0],
        [width, HEIGHT],
        [0, HEIGHT]
    ];
    if (!computeHomography(corners, panel).ok) return null;
    // The reference takes float32 corners and multiplies them in float32 before solving in float64:
    // corners between two pixels round differently any other way.
    const f = Math.fround;
    const equations = [0, 1].flatMap((axis) =>
        corners.map((corner, i) => {
            const [x, y, to] = [f(corner[0]), f(corner[1]), panel[i][axis]];
            return axis === 0 ? [x, y, 1, 0, 0, 0, -f(x * to), -f(y * to)] : [0, 0, 0, x, y, 1, -f(x * to), -f(y * to)];
        })
    );
    const h = solveLinear(
        equations,
        [0, 1].flatMap((axis) => panel.map((p) => p[axis]))
    );
    return h && [...h, 1];
}

/** @param {Tables} tables @returns {{ corners: Point[], x: number, width: number }[]} */
function panels({ left, right }) {
    return [
        { corners: left, x: 0, width: TABLE_WIDTH },
        { corners: [left[1], right[0], right[3], left[2]], x: TABLE_WIDTH, width: BAR_WIDTH },
        { corners: right, x: TABLE_WIDTH + BAR_WIDTH, width: TABLE_WIDTH }
    ];
}

/**
 * @param {Frame} frame
 * @param {Tables} tables on the frame the calibration was made on
 * @param {ReadonlyArray<number>} [registration] homography from this frame to that one
 * @returns {RectifiedBoard | null} null when the corners cannot be a board
 */
export function rectifyBoard(frame, tables, registration = IDENTITY) {
    if (frame.height !== FRAME_LINES && frame.width !== FRAME_LINES) throw new RangeError(`rectifyBoard: ${frame.width}×${frame.height} frame, ${FRAME_LINES} lines expected`);
    if (frame.data.length !== frame.width * frame.height * 4) throw new RangeError('rectifyBoard: RGBA frame expected');
    const bgr = new Uint8Array(BOARD_SIZE.width * HEIGHT * 3);
    const seen = new Uint8Array(BOARD_SIZE.width * HEIGHT);
    for (const panel of panels(tables)) {
        const toPanel = panelHomography(panel);
        const toFrame = toPanel && invertMatrix(multiplyHomographies(toPanel, registration));
        if (!toFrame) return null;
        warpPanel(frame, toFrame, panel.x, panel.width, bgr, seen);
    }
    return { bgr, seen };
}

/** OpenCV samples a row by blocks of this many pixels, and the rest of it one by one. */
const BLOCK = 16;

/**
 * Bilinear sampling of one panel, black beyond the frame. The order of the float32 operations is
 * the reference's, which is not the same in the blocks and in the rest of a row: on a panel, some
 * hundred pixels would otherwise round the other way, and the readers amplify one grey level.
 *
 * @param {Frame} frame @param {number[]} H panel → frame, at the scale its inversion gives
 * @param {number} x0 @param {number} width @param {Uint8Array} bgr @param {Uint8Array} seen
 */
function warpPanel({ data, width: w, height: h }, H, x0, width, bgr, seen) {
    const f = Math.fround;
    const M = Float32Array.from(H);
    const blocks = width - (width % BLOCK);
    for (let y = 0; y < HEIGHT; y++) {
        const [yx, yy, yw] = [f(M[1] * y), f(M[4] * y), f(M[7] * y)];
        const [bx, by, bw] = [f(yx + M[2]), f(yy + M[5]), f(yw + M[8])];
        for (let x = 0; x < width; x++) {
            const block = x < blocks;
            const s = block ? f(M[6] * x + bw) : f(f(M[6] * x + yw) + M[8]);
            const px = f((block ? f(M[0] * x + bx) : f(f(M[0] * x + yx) + M[2])) / s);
            const py = f((block ? f(M[3] * x + by) : f(f(M[3] * x + yy) + M[5])) / s);
            const ix = Math.floor(px);
            const iy = Math.floor(py);
            if (!(ix >= -1 && ix < w && iy >= -1 && iy < h)) continue;
            const out = y * BOARD_SIZE.width + x0 + x;
            const nx = Math.round(px);
            const ny = Math.round(py);
            if (nx >= 0 && nx < w && ny >= 0 && ny < h) seen[out] = 1;
            const ax = f(px - ix);
            const ay = f(py - iy);
            const left = ix >= 0;
            const right = ix + 1 < w;
            const top = iy >= 0;
            const bottom = iy + 1 < h;
            const at = (iy * w + ix) * 4;
            for (let c = 0; c < 3; c++) {
                const p = at + 2 - c;
                const p00 = top && left ? data[p] : 0;
                const p01 = top && right ? data[p + 4] : 0;
                const p10 = bottom && left ? data[p + 4 * w] : 0;
                const p11 = bottom && right ? data[p + 4 * w + 4] : 0;
                const v0 = f(ax * (p01 - p00) + p00);
                const v1 = f(ax * (p11 - p10) + p10);
                bgr[out * 3 + c] = roundHalfEven(f(ay * f(v1 - v0) + v0));
            }
        }
    }
}

/** @param {number} v non-negative */
function roundHalfEven(v) {
    const n = Math.floor(v);
    const r = v - n;
    return r > 0.5 || (r === 0.5 && n % 2 === 1) ? n + 1 : n;
}

/** @param {RectifiedBoard} board @returns {Bands} */
export function cutBands({ bgr, seen }) {
    const size = POINT_HEIGHT * BAND_WIDTH * 3;
    const points = new Uint8Array(24 * size);
    const bar = new Uint8Array(BAR_HEIGHT * BAND_WIDTH * 3);
    const share = new Float64Array(24);
    for (let n = 0; n < 24; n++) {
        const column = n % 12;
        const x = column * POINT_WIDTH + (column >= 6 ? BAR_WIDTH : 0) - POINT_MARGIN;
        const bottomRow = n >= 12;
        reduceBand(bgr, x, bottomRow ? HEIGHT - 1 : 0, bottomRow ? -1 : 1, HALF, POINT_HEIGHT, points.subarray(n * size, (n + 1) * size));
        share[n] = seenShare(seen, x, bottomRow ? HALF : 0);
    }
    reduceBand(bgr, TABLE_WIDTH - BAR_MARGIN, 0, 1, HEIGHT, BAR_HEIGHT, bar);
    return { points, bar, seen: share };
}

/** Source rows feeding each reduced row, with their weights. @param {number} from @param {number} to */
function rowWeights(from, to) {
    const scale = from / to;
    return Array.from({ length: to }, (_, j) => {
        const [start, end] = [j * scale, Math.min((j + 1) * scale, from)];
        /** @type {{ row: number, weight: number }[]} */
        const rows = [];
        for (let row = Math.floor(start); row < end; row++) {
            const covered = Math.min(row + 1, end) - Math.max(row, start);
            if (covered > 1e-3) rows.push({ row, weight: Math.fround(covered / Math.min(scale, from - start)) });
        }
        return rows;
    });
}

const ROWS = new Map([HALF, HEIGHT].map((from) => [from, rowWeights(from, (from * POINT_HEIGHT) / HALF)]));

/**
 * Area-averaged reduction of an 80-pixel wide band to 40; columns beyond the board are black.
 *
 * @param {Uint8Array} bgr @param {number} x @param {number} y first row @param {1 | -1} step
 * @param {number} from @param {number} to @param {Uint8Array} out
 */
function reduceBand(bgr, x, y, step, from, to, out) {
    const f = Math.fround;
    const rows = /** @type {{ row: number, weight: number }[][]} */ (ROWS.get(from));
    const at = (/** @type {number} */ row, /** @type {number} */ column, /** @type {number} */ c) =>
        column < 0 || column >= BOARD_SIZE.width ? 0 : bgr[((y + step * row) * BOARD_SIZE.width + column) * 3 + c];
    for (let j = 0, o = 0; j < to; j++)
        for (let i = 0; i < BAND_WIDTH; i++)
            for (let c = 0; c < 3; c++) {
                let sum = 0;
                for (const { row, weight } of rows[j]) sum = f(sum + f(weight * f(0.5 * at(row, x + 2 * i, c) + 0.5 * at(row, x + 2 * i + 1, c))));
                out[o++] = roundHalfEven(sum);
            }
}

/** @param {Uint8Array} seen @param {number} x @param {number} y */
function seenShare(seen, x, y) {
    const width = POINT_WIDTH + 2 * POINT_MARGIN;
    let sum = 0;
    for (let j = y; j < y + HALF; j++) for (let i = Math.max(x, 0); i < Math.min(x + width, BOARD_SIZE.width); i++) sum += seen[j * BOARD_SIZE.width + i];
    return sum / (width * HALF);
}
