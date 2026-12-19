// The calibrations of a draft's video: eight corners and a checker of player 1, named, kept per draft on this
// machine like the angle and the instant the video resumes at. A convenience of the viewer,
// never written to the database. Clicks are fractions of the picture ([0,1], the unturned
// image), so they survive a resize of the pane and a rotation of the video.

import { GRID_W, GRID_H } from '../vision/overlay.js';
import { BAR_WIDTH, FIELD_HEIGHT, FIELD_WIDTH, applyHomography, boardZones, calibrateBoard, checkerCenter, computeHomography, tablesFromCorners } from '../vision/geometry/index.js';

const KEY_PREFIX = 'blunderdb.transcription.videoCalibrations.';

/**
 * @typedef {[number, number]} Click
 * @typedef {{ x: number, y: number, w: number, h: number }} Rect
 * @typedef {{ at: Click, ms: number }} CheckerMark a checker of player 1 and the instant of the video it was clicked on
 * @typedef {{ name: string, clicks: Click[], modelToImage: number[], corners?: Click[], player1?: CheckerMark, overlay?: Rect }} Calibration
 *   `clicks`: the field's four corners in the order of the model's, and the homography they give; `corners`: those of both
 *   tables in the order of TABLE_CORNERS, absent with `player1` from a calibration made before the assistant; `overlay`: the
 *   stream overlay's zone when traced; all in fractions of the picture
 * @typedef {{ items: Calibration[], active: string | null }} CalibrationSet
 */

/** How far off the picture a corner may lie, as a share of it: cameras often cut the board's edge. */
export const CORNER_MARGIN = 0.05;

/** @param {unknown} v @param {number} [margin] */
function validClick(v, margin = 0) {
    return Array.isArray(v) && v.length === 2 && v.every((n) => typeof n === 'number' && Number.isFinite(n) && n >= -margin && n <= 1 + margin);
}

/** @param {unknown} v */
const validCorner = (v) => validClick(v, CORNER_MARGIN);

/** @param {unknown} r @returns {r is Rect} a non-empty rectangle inside the picture */
function validRect(r) {
    const o = /** @type {any} */ (r);
    if (!o || ![o.x, o.y, o.w, o.h].every((n) => typeof n === 'number' && Number.isFinite(n))) return false;
    return o.x >= 0 && o.y >= 0 && o.w > 0 && o.h > 0 && o.x + o.w <= 1 && o.y + o.h <= 1;
}

/** @param {unknown} m @returns {m is CheckerMark} */
function validMark(m) {
    const o = /** @type {any} */ (m);
    return !!o && validClick(o.at) && Number.isFinite(o.ms) && o.ms >= 0;
}

/**
 * What eight corners calibrate, in the order of TABLE_CORNERS.
 * @param {Click[]} corners
 * @returns {{ clicks: Click[], modelToImage: number[], corners: Click[] } | null} null when they cannot be a board
 */
export function calibrateTables(corners) {
    if (!tablesFromCorners(corners, 1, 1)) return null;
    const clicks = [corners[0], corners[3], corners[4], corners[7]];
    const board = calibrateBoard(clicks);
    return board.ok ? { clicks, modelToImage: board.modelToImage, corners } : null;
}

/**
 * The overlay's zone, from fractions of the picture to whole pixels of the core's reduced frame
 * (the outer pixels it touches); null when it is under the hash grid there (fewer pixels than cells says nothing).
 * @param {Rect | undefined} r
 * @param {number} width
 * @param {number} height
 * @returns {Rect | null}
 */
export function overlayInFrame(r, width, height) {
    if (!r) return null;
    const x = Math.max(0, Math.floor(r.x * width));
    const y = Math.max(0, Math.floor(r.y * height));
    const w = Math.min(width, Math.ceil((r.x + r.w) * width)) - x;
    const h = Math.min(height, Math.ceil((r.y + r.h) * height)) - y;
    return w >= GRID_W && h >= GRID_H ? { x, y, w, h } : null;
}

/** @param {unknown} c @returns {c is Calibration} */
function validCalibration(c) {
    const o = /** @type {any} */ (c);
    return (
        !!o &&
        typeof o.name === 'string' &&
        o.name !== '' &&
        Array.isArray(o.clicks) &&
        o.clicks.length === 4 &&
        o.clicks.every(validCorner) &&
        Array.isArray(o.modelToImage) &&
        o.modelToImage.length === 9 &&
        o.modelToImage.every((/** @type {unknown} */ n) => typeof n === 'number' && Number.isFinite(n))
    );
}

/**
 * @param {string | number | null | undefined} draftId
 * @returns {CalibrationSet}
 */
export function loadCalibrations(draftId) {
    const empty = { items: [], active: null };
    if (draftId == null || draftId === '') return empty;
    try {
        const raw = JSON.parse(localStorage.getItem(KEY_PREFIX + String(draftId)) ?? 'null');
        if (!raw || !Array.isArray(raw.items)) return empty;
        /** @type {Calibration[]} */
        const items = [];
        for (const c of raw.items)
            if (validCalibration(c) && !items.some((i) => i.name === c.name))
                items.push({
                    name: c.name,
                    clicks: c.clicks.map((p) => /** @type {Click} */ ([p[0], p[1]])),
                    modelToImage: c.modelToImage.slice(),
                    ...(Array.isArray(c.corners) && c.corners.every(validCorner) && calibrateTables(c.corners) && validMark(c.player1)
                        ? { corners: c.corners.map((p) => /** @type {Click} */ ([p[0], p[1]])), player1: { at: /** @type {Click} */ ([c.player1.at[0], c.player1.at[1]]), ms: c.player1.ms } }
                        : {}),
                    ...(validRect(c.overlay) ? { overlay: { x: c.overlay.x, y: c.overlay.y, w: c.overlay.w, h: c.overlay.h } } : {})
                });
        const active = items.some((i) => i.name === raw.active) ? raw.active : (items[0]?.name ?? null);
        return { items, active };
    } catch (_e) {
        return empty;
    }
}

/**
 * @param {string | number | null | undefined} draftId
 * @param {CalibrationSet} set
 */
export function saveCalibrations(draftId, set) {
    if (draftId == null || draftId === '') return;
    try {
        if (set.items.length === 0) localStorage.removeItem(KEY_PREFIX + String(draftId));
        else localStorage.setItem(KEY_PREFIX + String(draftId), JSON.stringify(set));
    } catch (_e) {
        /* storage refused: the calibration lasts until the pane closes */
    }
}

/**
 * A name not yet used: "base", then "base 2", "base 3"…
 * @param {Calibration[]} items
 * @param {string} base
 */
export function freeName(items, base) {
    let name = base;
    for (let n = 2; items.some((i) => i.name === name); n++) name = `${base} ${n}`;
    return name;
}

/**
 * Where the picture lies in a box that shows it whole (object-fit: contain), in box pixels, once
 * scaled about the box's centre.
 * @param {number} boxW
 * @param {number} boxH
 * @param {number} mediaW natural width; 0 when unknown, the picture then fills the box
 * @param {number} mediaH
 * @param {number} [scale]
 * @returns {{ x: number, y: number, w: number, h: number }}
 */
export function pictureRect(boxW, boxH, mediaW, mediaH, scale = 1) {
    const known = mediaW > 0 && mediaH > 0 && boxW > 0 && boxH > 0;
    const s = known ? Math.min(boxW / mediaW, boxH / mediaH) : 1;
    const w = (known ? mediaW : boxW) * s * scale;
    const h = (known ? mediaH : boxH) * s * scale;
    return { x: (boxW - w) / 2, y: (boxH - h) / 2, w, h };
}

/**
 * A pointer position, relative to the centre of the turned element, as a fraction of the
 * unturned picture. `dx`,`dy` are measured on screen; the element turns clockwise by `rotation`.
 * @param {number} dx
 * @param {number} dy
 * @param {number} rotation 0, 90, 180 or 270
 * @param {{ x: number, y: number, w: number, h: number }} pic in element pixels
 * @param {number} boxW element width (unturned)
 * @param {number} boxH
 * @param {number} [margin] share of the picture accepted around it
 * @returns {Click | null} null further out
 */
export function pointerToPicture(dx, dy, rotation, pic, boxW, boxH, margin = 0) {
    const a = (-rotation * Math.PI) / 180;
    const lx = dx * Math.cos(a) - dy * Math.sin(a) + boxW / 2;
    const ly = dx * Math.sin(a) + dy * Math.cos(a) + boxH / 2;
    const fx = (lx - pic.x) / pic.w;
    const fy = (ly - pic.y) / pic.h;
    if (!(Math.min(fx, fy) >= -margin && Math.max(fx, fy) <= 1 + margin)) return null;
    return [Math.round(fx * 1e6) / 1e6, Math.round(fy * 1e6) / 1e6];
}

/**
 * The homography in fractions of the picture, carried to pixels of a picture w by h.
 * @param {number[]} H
 * @param {number} w
 * @param {number} h
 */
export function scaleHomography(H, w, h) {
    return [H[0] * w, H[1] * w, H[2] * w, H[3] * h, H[4] * h, H[5] * h, H[6], H[7], H[8]];
}

/**
 * The opening position, in the bottom player's numbering: 'near' is the bottom player's
 * checkers, 'far' the opponent's. It is not symmetric under a mirror or a half-turn of the
 * board, so ghosts drawn from it tell a wrong click order from a right one.
 * @type {Readonly<Record<number, ['near' | 'far', number]>>}
 */
export const OPENING = Object.freeze({
    24: ['near', 2],
    13: ['near', 5],
    8: ['near', 3],
    6: ['near', 5],
    1: ['far', 2],
    12: ['far', 5],
    17: ['far', 3],
    19: ['far', 5]
});

/**
 * The homographies of the bottom player's home half and outer half. Each half is carried by its own
 * corners when they are known, so that a misplaced corner of the bar shows on the ghosts.
 * @param {Calibration} c
 * @returns {{ home: number[], outer: number[] }}
 */
export function halfHomographies({ modelToImage, corners }) {
    const whole = { home: modelToImage, outer: modelToImage };
    if (!corners) return whole;
    const [c1, c6, c7, c12, c13, c18, c19, c24] = corners;
    const half = (/** @type {number} */ x0, /** @type {Click[]} */ quad) => {
        const x1 = x0 + (FIELD_WIDTH - BAR_WIDTH) / 2;
        const r = computeHomography(
            [
                [x0, 0],
                [x1, 0],
                [x1, FIELD_HEIGHT],
                [x0, FIELD_HEIGHT]
            ],
            quad
        );
        return r.ok ? r.H : modelToImage;
    };
    return { home: half(0, [c1, c6, c19, c24]), outer: half((FIELD_WIDTH + BAR_WIDTH) / 2, [c7, c12, c13, c18]) };
}

/**
 * Outlines (16 points, image coordinates) of the opening position's checkers.
 * @param {{ home: number[], outer: number[] }} halves model → image
 * @returns {{ id: string, side: 'near' | 'far', points: [number, number][] }[]}
 */
export function ghostCheckers(halves) {
    const out = [];
    for (const z of boardZones()) {
        if (z.kind !== 'point') continue;
        const entry = OPENING[Number(z.id.slice(6))];
        if (!entry) continue;
        const modelToImage = z.base[0] < FIELD_WIDTH / 2 ? halves.home : halves.outer;
        for (let k = 0; k < entry[1]; k++) {
            const [cx, cy] = checkerCenter(z, k);
            /** @type {[number, number][]} */
            const points = [];
            for (let i = 0; i < 16; i++) {
                const a = (i / 16) * 2 * Math.PI;
                points.push(applyHomography(modelToImage, [cx + 0.5 * Math.cos(a), cy + 0.5 * Math.sin(a)]));
            }
            out.push({ id: `${z.id}:${k}`, side: entry[0], points });
        }
    }
    return out;
}
