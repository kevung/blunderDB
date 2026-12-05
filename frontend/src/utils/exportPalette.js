// exportPalette.js — the colours an exported board image is painted with. The image has one
// palette: by default what the screen shows (the theme tokens resolved at the moment of the
// export), or, on request, the light theme's for the board, the text around it and the strip.
import { THEMES } from './themes.js';

/** @typedef {{ page: string, surface: string, surfaceAlt: string, text: string, muted: string, border: string, played: string, primary: string }} ExportPalette */

/** @type {Record<keyof ExportPalette, string>} */
const ROLE_TOKENS = {
    page: '--color-page',
    surface: '--color-surface',
    surfaceAlt: '--color-surface-alt',
    text: '--color-text',
    muted: '--color-text-muted',
    border: '--color-border',
    played: '--color-played',
    primary: '--color-primary'
};

/**
 * Resolves the export palette from the tokens applied to `root`; a token the document does not
 * carry (no theme applied yet, a test document) falls back to the Reference theme.
 *
 * @param {HTMLElement | null} [root]
 * @returns {ExportPalette}
 */
export function exportPalette(root = typeof document !== 'undefined' ? document.documentElement : null) {
    const computed = root && typeof getComputedStyle === 'function' ? getComputedStyle(root) : null;
    /** @param {string} token */
    const read = (token) => (computed?.getPropertyValue(token) || root?.style?.getPropertyValue(token) || '').trim() || THEMES.light.ui[token];
    return /** @type {ExportPalette} */ (Object.fromEntries(Object.entries(ROLE_TOKENS).map(([role, token]) => [role, read(token)])));
}

/** The interface's font family, so the strip reads like the panel it copies. */
export function exportFontFamily() {
    if (typeof document === 'undefined' || !document.body || typeof getComputedStyle !== 'function') return 'sans-serif';
    return getComputedStyle(document.body).fontFamily || 'sans-serif';
}

/** The palettes an exported image can be painted in (Settings > Interface). */
export const IMAGE_EXPORT_MODES = /** @type {const} */ (['screen', 'light']);

/**
 * The palette of the light theme, whatever the screen shows: the "light background" export.
 * @returns {ExportPalette}
 */
export function lightExportPalette() {
    return /** @type {ExportPalette} */ (Object.fromEntries(Object.entries(ROLE_TOKENS).map(([role, token]) => [role, THEMES.light.ui[token]])));
}

/**
 * A colour as `r,g,b`, the key both `#rrggbb` and a computed `rgb()` reduce to; null otherwise.
 * @param {string | null | undefined} colour
 */
export function colourKey(colour) {
    const c = (colour ?? '').trim().toLowerCase();
    const hex = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/.exec(c);
    if (hex)
        return hex
            .slice(1)
            .map((h) => parseInt(h, 16))
            .join(',');
    const rgb = /^rgba?\(\s*(\d+)[\s,]+(\d+)[\s,]+(\d+)\s*(?:[,/]\s*(?:1|1\.0+|100%)\s*)?\)$/.exec(c);
    return rgb ? rgb.slice(1, 4).map(Number).join(',') : null;
}

// The board keys by the area they cover: where two keys share a colour on screen, the larger
// area decides what that colour becomes.
const RECOLOUR_ORDER = ['background', 'point1', 'point2', 'checker1', 'checker2', 'bar', 'dice', 'diceDot', 'cube', 'border', 'outline'];

/**
 * How each colour of the board on screen becomes the light theme's: the board palette key by
 * key, then the marks (arrows, halo) the light board would carry.
 *
 * @param {Record<string, string>} board the palette on screen
 * @param {Record<string, string>} marks the marks on screen
 * @param {{ board: Record<string, string>, marks: Record<string, string> }} light
 * @returns {Map<string, string>} colourKey → colour
 */
export function boardRecolour(board, marks, light) {
    /** @type {Map<string, string>} */
    const map = new Map();
    /** @param {Record<string, string>} from @param {Record<string, string>} to @param {string[]} keys */
    const add = (from, to, keys) => {
        for (const key of keys) {
            const k = colourKey(from[key]);
            if (k && to[key] && !map.has(k)) map.set(k, to[key]);
        }
    };
    add(board, light.board, [...RECOLOUR_ORDER, ...Object.keys(board).filter((k) => !RECOLOUR_ORDER.includes(k))]);
    add(marks, light.marks, Object.keys(marks));
    return map;
}
