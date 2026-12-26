// Where the calibration's diagram stands over the video, and which way round it is drawn.

import { homeOnRight, TABLE_CORNERS } from '../vision/geometry/index.js';

/** The diagram's own size, in px. */
export const SCHEMA = Object.freeze({ w: 174, h: 160 });
/** Room kept free around the pointer. */
const REACH = 48;

/**
 * @typedef {{ x: number, y: number }} Spot
 * @typedef {Spot & { w: number, h: number }} Rect
 */

/**
 * Whether the bottom player bears off on the right of the screen, as far as the corners tell: his
 * near side runs from point 1 towards point 12.
 * @param {ReadonlyArray<readonly number[]>} corners those clicked, in the order of TABLE_CORNERS, as fractions of the picture
 * @param {{ w: number, h: number }} pic the unturned picture on screen
 * @param {number} rotation clockwise, 0, 90, 180 or 270
 * @returns {boolean | null} null while they do not tell
 */
export function clickedHomeOnRight(corners, pic, rotation) {
    if (corners.length < 2) return null;
    const last = corners[Math.min(corners.length, 4) - 1];
    const [dx, dy] = [(last[0] - corners[0][0]) * pic.w, (last[1] - corners[0][1]) * pic.h];
    const a = (rotation * Math.PI) / 180;
    const right = dx * Math.cos(a) - dy * Math.sin(a);
    const down = dx * Math.sin(a) + dy * Math.cos(a);
    if (Math.abs(right) > Math.abs(down)) return right < 0;
    return corners.length === TABLE_CORNERS.length ? homeOnRight(corners) : null;
}

/** The diagram's scale in a pane: small ones keep most of the picture in sight. @param {number} w @param {number} h */
export function schemaScale(w, h) {
    return Math.max(0.6, Math.min(1.2, (0.4 * w) / SCHEMA.w, (0.5 * h) / SCHEMA.h));
}

/** @param {Rect} a @param {Rect} b */
const overlap = (a, b) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;

/** @param {Rect} r @param {Spot} p */
const distance = (r, p) => Math.hypot(Math.max(r.x - p.x, 0, p.x - r.x - r.w), Math.max(r.y - p.y, 0, p.y - r.y - r.h));

/**
 * Where the diagram goes: it stays put until the pointer or the loupe comes to it, then takes the
 * place furthest from the pointer.
 * @param {{ w: number, h: number }} pane
 * @param {{ w: number, h: number }} size the diagram on screen
 * @param {Spot | null} pointer
 * @param {Rect | null} loupe
 * @param {{ top: number, bottom: number }} inset kept for the bar
 * @param {Spot | null} [current]
 * @returns {Spot}
 */
export function placeSchema(pane, size, pointer, loupe, inset, current = null) {
    const free = (/** @type {Spot} */ s) => !loupe || !overlap({ ...s, ...size }, loupe);
    const away = (/** @type {Spot} */ s) => (pointer ? distance({ ...s, ...size }, pointer) : Infinity);
    if (current && free(current) && away(current) >= REACH) return current;
    const [left, right] = [8, Math.max(8, pane.w - size.w - 8)];
    const [top, bottom] = [inset.top, Math.max(inset.top, pane.h - size.h - inset.bottom)];
    const spots = [
        { x: left, y: bottom },
        { x: right, y: bottom },
        { x: left, y: top },
        { x: right, y: top }
    ];
    // A low pane: the loupe's side is taken from top to bottom, the diagram goes beside it.
    if (loupe) spots.push({ x: loupe.x > pane.w / 2 ? loupe.x - size.w - 8 : loupe.x + loupe.w + 8, y: top });
    const possible = spots.filter(free);
    return (possible.length ? possible : spots).reduce((best, s) => (away(s) > away(best) ? s : best));
}
