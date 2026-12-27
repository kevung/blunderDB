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
 * Where the diagram goes: it stays put until something to keep in sight or the loupe comes to it, then
 * takes the place furthest from what is to be kept in sight.
 * @param {{ w: number, h: number }} pane
 * @param {{ w: number, h: number }} size the diagram on screen
 * @param {Spot[]} sight what it must not hide: the pointer, the corner expected
 * @param {Rect | null} loupe
 * @param {{ top: number, bottom: number }} inset kept for the bar
 * @param {Spot | null} [current] left as soon as it is no longer one of the pane's places
 * @returns {Spot}
 */
export function placeSchema(pane, { w, h }, sight, loupe, inset, current = null) {
    const free = (/** @type {Spot} */ { x, y }) => !loupe || !overlap({ x, y, w, h }, loupe);
    const away = (/** @type {Spot} */ { x, y }) => Math.min(...sight.map((p) => distance({ x, y, w, h }, p)));
    const [left, right] = [8, Math.max(8, pane.w - w - 8)];
    const [top, bottom] = [inset.top, Math.max(inset.top, pane.h - h - inset.bottom)];
    const edges = [
        { x: left, y: bottom },
        { x: right, y: bottom },
        { x: left, y: top },
        { x: right, y: top }
    ];
    // A low pane: the loupe's side is taken from top to bottom, the diagram goes beside it.
    if (loupe) edges.push({ x: loupe.x > pane.w / 2 ? loupe.x - w - 8 : loupe.x + loupe.w + 8, y: top });
    const [centre, middle] = [(left + right) / 2, (top + bottom) / 2];
    // Over the picture's middle only when every corner of the pane hides something.
    const inner = [
        { x: centre, y: bottom },
        { x: centre, y: top },
        { x: left, y: middle },
        { x: right, y: middle },
        { x: centre, y: middle }
    ];
    if (current && free(current) && away(current) >= REACH && [...edges, ...inner].some((s) => Math.hypot(s.x - current.x, s.y - current.y) < 1)) return current;
    const furthest = (/** @type {Spot[]} */ spots) => spots.reduce((best, s) => (away(s) > away(best) ? s : best));
    for (const spots of [edges, inner]) {
        const clear = spots.filter((s) => free(s) && away(s) > 0);
        if (clear.length) return furthest(clear);
    }
    const possible = edges.filter(free);
    return furthest(possible.length ? possible : edges);
}

/** Where each corner is likely to be in the pane, the bottom player bearing off on the right: a board takes most of the picture. */
const LIKELY = [0.85, 0.5, 0.5, 0.15, 0.15, 0.5, 0.5, 0.85];

/**
 * Where the theatre's board goes while it shows the clicks: where it stands, unless that hides the
 * pointer, the loupe, the bar or the corner expected; then as the diagram.
 * @param {Rect} pane
 * @param {Rect} home where it stands
 * @param {{ done: number, homeRight: boolean, pointer: Spot | null, loupe: Rect | null, bar: Rect | null }} guide in the units of `pane`
 * @param {Spot | null} [current] the place it had to take, if any
 * @returns {Spot | null} null to stay where it stands
 */
export function placeAside(pane, home, { done, homeRight, pointer, loupe, bar }, current = null) {
    const inset = 36;
    const u = LIKELY[done];
    const corner = u === undefined ? null : { x: pane.x + pane.w * (homeRight ? u : 1 - u), y: pane.y + pane.h * (done < 4 ? 0.85 : 0.15) };
    const sight = [pointer, corner].filter((p) => p !== null);
    // Coming back asks for more room than leaving did, or a pointer at the limit makes it jump at every pixel.
    const reach = (/** @type {Spot} */ p) => (current && p === pointer ? 2 * REACH : REACH);
    if (sight.every((p) => distance(home, p) >= reach(p)) && [loupe, bar].every((r) => !r || !overlap(home, r))) return null;
    const inPane = (/** @type {Spot} */ s) => ({ x: s.x - pane.x, y: s.y - pane.y });
    const at = placeSchema(pane, home, sight.map(inPane), loupe && { ...loupe, ...inPane(loupe) }, { top: inset, bottom: inset }, current && inPane(current));
    return { x: at.x + pane.x, y: at.y + pane.y };
}
