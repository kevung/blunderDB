// Registration of a frame on the one the board was calibrated on: the camera moves during a match,
// the corners were clicked once. Corners of the calibration frame are followed into the frame and
// back, and the homography fitted on those that moved together sends the frame onto the calibration one.

import { toLuma } from '../pixels.js';
import { applyHomography, hartley, invertHartley, invertHomography, multiplyHomographies, solveLinear } from './homography.js';
import { buildPyramid, findCorners, trackPoints } from './opticalFlow.js';

const CORNERS = Object.freeze({ count: 400, quality: 0.01, distance: 7 });
/** The corners are taken on the board and a little around it: the table it lies on moves with it, the players do not. */
const OUTLINE_SCALE = 1.12;
/** A corner followed into the frame and back lands this close to where it started, in pixels. */
const MAX_RETURN = 1;
/** Fewer corners than this, followed or in agreement, locate nothing. */
const MIN_POINTS = 10;
/** Distance to its place under which a corner agrees with a movement, in pixels. */
const MAX_ERROR = 3;
const CONFIDENCE = 0.995;
const MAX_DRAWS = 2000;
const REFINEMENTS = 10;
/** The board may shrink or grow by this in area; past it the camera was moved and the corners have to be clicked again. */
const MAX_AREA_CHANGE = 2;

/**
 * @typedef {[number, number]} Point
 * @typedef {import('./tables.js').Frame} Frame
 * @typedef {import('./tables.js').Tables} Tables
 * @typedef {{ width: number, height: number, outline: Point[], corners: Point[], pyramid: import('./opticalFlow.js').Pyramid }} RegistrationReference
 * @typedef {{ homography: number[] | null, points: number, inliers: number }} Registration
 *   `homography`: frame → calibration frame, as `rectifyBoard` takes it. null: the board was not
 *   found, and the frame must not be read as if the camera had not moved. `points`: corners followed
 *   both ways; `inliers`: those that agree on the homography, 0 without one to judge
 */

/**
 * What registering needs of the calibration frame, computed once.
 * @param {Frame} frame
 * @param {Tables} tables corners on that frame
 * @returns {RegistrationReference}
 */
export function prepareRegistration(frame, tables) {
    const luma = toLuma(checked(frame));
    const outline = convexHull([...tables.left, ...tables.right]);
    const [cx, cy] = [0, 1].map((axis) => outline.reduce((sum, p) => sum + p[axis], 0) / outline.length);
    const area = outline.map(([x, y]) => /** @type {Point} */ ([Math.trunc((x - cx) * OUTLINE_SCALE + cx), Math.trunc((y - cy) * OUTLINE_SCALE + cy)]));
    return { width: frame.width, height: frame.height, outline, corners: findCorners(luma, (x, y) => isWithin(area, x, y), CORNERS), pyramid: buildPyramid(luma) };
}

/**
 * Same frames, same homography: the draws are seeded.
 * @param {RegistrationReference} reference
 * @param {Frame} frame of the calibration frame's size
 * @returns {Registration}
 */
export function registerFrame(reference, frame) {
    if (frame.width !== reference.width || frame.height !== reference.height)
        throw new RangeError(`registerFrame: ${frame.width}×${frame.height} frame, ${reference.width}×${reference.height} expected`);
    const pyramid = buildPyramid(toLuma(checked(frame)));
    const there = trackPoints(reference.pyramid, pyramid, reference.corners);
    const followed = there.flatMap((at, i) => (at ? [{ at, corner: reference.corners[i] }] : []));
    const back = trackPoints(
        pyramid,
        reference.pyramid,
        followed.map(({ at }) => at)
    );
    const kept = followed.filter(({ corner }, i) => {
        const home = back[i];
        return home && Math.hypot(home[0] - corner[0], home[1] - corner[1]) < MAX_RETURN;
    });
    const points = kept.length;
    if (points < MIN_POINTS) return { homography: null, points, inliers: 0 };
    const found = agreeOnHomography(
        kept.map(({ at }) => at),
        kept.map(({ corner }) => corner)
    );
    if (!found) return { homography: null, points, inliers: 0 };
    const sound = found.inliers >= MIN_POINTS && keepsBoard(reference.outline, found.H);
    return { homography: sound ? found.H : null, points, inliers: found.inliers };
}

/** @param {Frame} frame */
function checked(frame) {
    if (frame.data.length !== frame.width * frame.height * 4) throw new RangeError('registration: RGBA frame expected');
    return frame;
}

/** Is the board still a board in the frame, seen from the same side and about as large?
 * @param {Point[]} outline @param {number[]} H */
function keepsBoard(outline, H) {
    const toFrame = invertHomography(H);
    if (!toFrame) return false;
    const [a, b, c] = toFrame.slice(6);
    // A point sent beyond the horizon comes back on the other side with a plausible place.
    if (!outline.every(([x, y]) => (a * x + b * y + c) * c > 0)) return false;
    const change = area(outline.map((p) => applyHomography(toFrame, p))) / area(outline);
    return change > 1 / MAX_AREA_CHANGE && change < MAX_AREA_CHANGE;
}

/** Signed: positive when the points turn clockwise on screen. @param {Point[]} polygon */
function area(polygon) {
    return polygon.reduce((sum, p, i) => sum + cross([0, 0], p, polygon[(i + 1) % polygon.length]), 0) / 2;
}

/** @param {readonly number[]} o @param {readonly number[]} a @param {readonly number[]} b */
function cross(o, a, b) {
    return (a[0] - o[0]) * (b[1] - o[1]) - (a[1] - o[1]) * (b[0] - o[0]);
}

/** Clockwise on screen, no three vertices aligned. @param {Point[]} points @returns {Point[]} */
function convexHull(points) {
    const sorted = [...points].sort((p, q) => p[0] - q[0] || p[1] - q[1]);
    const half = (/** @type {Point[]} */ list) => {
        /** @type {Point[]} */
        const chain = [];
        for (const p of list) {
            while (chain.length > 1 && cross(chain[chain.length - 2], chain[chain.length - 1], p) <= 0) chain.pop();
            chain.push(p);
        }
        return chain.slice(0, -1);
    };
    return [...half(sorted), ...half(sorted.reverse())];
}

/** A pixel the border crosses counts. @param {Point[]} polygon clockwise on screen @param {number} x @param {number} y */
function isWithin(polygon, x, y) {
    return polygon.every((p, i) => {
        const q = polygon[(i + 1) % polygon.length];
        return cross(p, q, [x, y]) >= -Math.max(Math.abs(q[0] - p[0]), Math.abs(q[1] - p[1])) / 2;
    });
}

/**
 * Which corners moved together is asked of a similarity, by RANSAC; the homography is then fitted on
 * those by least squares. The camera hardly moves, so its movement is nearly a similarity, whereas
 * four corners on the rim or the table, at another height than the board, draw a homography many
 * others agree on and which sends the part of the board without corners far from its place.
 * @param {Point[]} from @param {Point[]} to
 * @returns {{ H: number[], inliers: number } | null}
 */
export function agreeOnHomography(from, to) {
    const n = from.length;
    if (n < 4) return null;
    const draw = drawer();
    /** @type {number[]} */
    let best = [];
    for (let i = 0, draws = MAX_DRAWS; i < draws; i++) {
        const two = drawTwo(draw, n);
        const S = fitSimilarity(pick(from, two), pick(to, two));
        if (!S) continue;
        const agree = agreeing(S, from, to);
        if (agree.length <= Math.max(best.length, 1)) continue;
        best = agree;
        draws = Math.min(draws, drawsNeeded(agree.length / n));
    }
    const S = fitSimilarity(pick(from, best), pick(to, best));
    const together = S ? agreeing(S, from, to) : [];
    if (together.length < 4) return null;
    const H = refine(pick(from, together), pick(to, together));
    return H && { H, inliers: agreeing(H, from, to).length };
}

/** @param {Point[]} points @param {number[]} which */
const pick = (points, which) => which.map((i) => points[i]);

/** Draws after which two points that agree have come out together with CONFIDENCE. @param {number} share of points that agree */
function drawsNeeded(share) {
    const miss = 1 - share ** 2;
    return miss <= 0 ? 0 : Math.round(Math.log(1 - CONFIDENCE) / Math.log(miss));
}

/** Whole numbers below n, always the same sequence: OpenCV's generator and its seed. */
function drawer() {
    let state = 0xffffffffffffffffn;
    return (/** @type {number} */ n) => {
        state = (state & 0xffffffffn) * 4164903690n + (state >> 32n);
        return Number(state & 0xffffffffn) % n;
    };
}

/** Two different whole numbers below n. @param {(n: number) => number} draw @param {number} n */
function drawTwo(draw, n) {
    const first = draw(n);
    let second = draw(n);
    while (second === first) second = draw(n);
    return [first, second];
}

/** @param {number[]} H @param {Point[]} from @param {Point[]} to */
function agreeing(H, from, to) {
    /** @type {number[]} */
    const out = [];
    from.forEach((p, i) => {
        const [x, y] = applyHomography(H, p);
        if ((x - to[i][0]) ** 2 + (y - to[i][1]) ** 2 <= MAX_ERROR ** 2) out.push(i);
    });
    return out;
}

/**
 * The turn, scale and shift with the least squared distance; exact for two points. null when the
 * points of one side are all at the same place.
 * @param {Point[]} from @param {Point[]} to @returns {number[] | null}
 */
function fitSimilarity(from, to) {
    const [[ax, ay], [bx, by]] = [from, to].map((points) => [0, 1].map((axis) => points.reduce((sum, p) => sum + p[axis], 0) / points.length));
    let [size, along, across] = [0, 0, 0];
    from.forEach(([px, py], i) => {
        const [x, y, u, v] = [px - ax, py - ay, to[i][0] - bx, to[i][1] - by];
        size += x * x + y * y;
        along += x * u + y * v;
        across += x * v - y * u;
    });
    const [c, s] = [along / size, across / size];
    if (!(Math.hypot(c, s) > 0 && Number.isFinite(c) && Number.isFinite(s))) return null;
    return [c, -s, bx - c * ax + s * ay, s, c, by - s * ax - c * ay, 0, 0, 1];
}

/** @param {Point[]} from @param {Point[]} to */
function fitNormalised(from, to) {
    const system = normalEquations();
    from.forEach(([x, y], i) => {
        const [u, v] = to[i];
        system.add([x, y, 1, 0, 0, 0, -u * x, -u * y], u);
        system.add([0, 0, 0, x, y, 1, -v * x, -v * y], v);
    });
    return system.solve();
}

/**
 * The homography with the least squared distance in pixels, by Gauss-Newton from the linear one.
 * @param {Point[]} from @param {Point[]} to @returns {number[] | null}
 */
function refine(from, to) {
    const [Ts, Td] = [hartley(from), hartley(to)];
    const src = from.map((p) => applyHomography(Ts, p));
    const dst = to.map((p) => applyHomography(Td, p));
    const error = (/** @type {number[]} */ h) =>
        src.reduce((sum, p, i) => {
            const [x, y] = applyHomography([...h, 1], p);
            return sum + (x - dst[i][0]) ** 2 + (y - dst[i][1]) ** 2;
        }, 0);
    const linear = fitNormalised(src, dst);
    if (!linear) return null;
    let h = linear;
    let least = error(h);
    for (let k = 0; k < REFINEMENTS; k++) {
        const system = normalEquations();
        for (let i = 0; i < src.length; i++) {
            const [x, y] = src[i];
            const s = h[6] * x + h[7] * y + 1;
            const [u, v] = applyHomography([...h, 1], src[i]);
            system.add([x / s, y / s, 1 / s, 0, 0, 0, (-u * x) / s, (-u * y) / s], dst[i][0] - u);
            system.add([0, 0, 0, x / s, y / s, 1 / s, (-v * x) / s, (-v * y) / s], dst[i][1] - v);
        }
        const move = system.solve();
        if (!move) break;
        const next = h.map((/** @type {number} */ value, /** @type {number} */ i) => value + move[i]);
        const left = error(next);
        if (!(left < least)) break;
        h = next;
        least = left;
    }
    return unscale(h, Ts, Td);
}

/** @param {number[]} h eight entries between normalised points @param {number[]} Ts @param {number[]} Td @returns {number[] | null} */
function unscale(h, Ts, Td) {
    const H = multiplyHomographies(invertHartley(Td), multiplyHomographies([...h, 1], Ts));
    return H.every(Number.isFinite) && H[8] !== 0 ? H.map((v) => v / H[8]) : null;
}

/** Least squares in eight unknowns, one equation at a time. */
function normalEquations() {
    const A = Array.from({ length: 8 }, () => new Array(8).fill(0));
    const b = new Array(8).fill(0);
    return {
        add(/** @type {number[]} */ row, /** @type {number} */ value) {
            for (let i = 0; i < 8; i++) {
                if (row[i] === 0) continue;
                b[i] += row[i] * value;
                for (let j = 0; j < 8; j++) A[i][j] += row[i] * row[j];
            }
        },
        solve: () => solveLinear(A, b)
    };
}
