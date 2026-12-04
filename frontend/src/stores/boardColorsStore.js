import { writable } from 'svelte/store';
import { GetBoardColors, SaveBoardColors } from '../../wailsjs/go/main/Config.js';
import { logger } from '../utils/logger.js';
import { THEMES } from '../utils/themes.js';

// User-customisable board palette. Defaults mirror the historical hard-coded
// values in Board.svelte (and DefaultBoardColors() in config.go).
export const DEFAULT_BOARD_COLORS = {
    background: '#f0f0f0',
    border: '#333333',
    point1: '#d9d9d9',
    point2: '#a6a6a6',
    checker1: '#333333',
    checker2: '#ffffff',
    dice: '#ffffff',
    diceDot: '#000000',
    cube: '#ffffff',
    bar: '#f0f0f0',
    outline: '#333333'
};

// Les clés qu'une palette enregistrée avant leur existence n'a pas : la barre et le contour
// suivent le fond et la bordure de cette palette, ce qui était leur rendu.
const DERIVED_FROM = /** @type {const} */ ({ bar: 'background', outline: 'border' });

// Les palettes que Graphite, Nuit et Monochrome donnaient avant leur tapis moyen. Une ancienne
// configuration enregistrait la palette entière du thème choisi : leurs valeurs sont celles d'un
// thème, jamais un réglage. La barre et le contour suivaient le fond et la bordure.
const SUPERSEDED_THEME_BOARDS = Object.freeze([
    // Graphite, des versions publiées.
    { background: '#2a2a2a', border: '#8a8a8a', point1: '#3d3d3d', point2: '#565656', checker1: '#111111', checker2: '#dcdcdc', dice: '#dcdcdc', diceDot: '#111111', cube: '#dcdcdc' },
    // Graphite, Nuit et Monochrome au tapis sombre.
    { background: '#4a4c52', border: '#16171a', point1: '#6a6d74', point2: '#8e9199', checker1: '#18191c', checker2: '#f0f0f2', dice: '#f0f0f2', diceDot: '#18191c', cube: '#f0f0f2' },
    { background: '#3b4a60', border: '#0d1219', point1: '#5d6f8a', point2: '#8395b0', checker1: '#0f141c', checker2: '#eef3fa', dice: '#eef3fa', diceDot: '#0f141c', cube: '#eef3fa' },
    { background: '#4a4a4a', border: '#141414', point1: '#6b6b6b', point2: '#909090', checker1: '#161616', checker2: '#f2f2f2', dice: '#f2f2f2', diceDot: '#161616', cube: '#f2f2f2' }
]);

/** @param {unknown} v */
const norm = (v) => (typeof v === 'string' ? v.trim().toLowerCase() : '');

/** @typedef {keyof typeof DEFAULT_BOARD_COLORS} BoardColorKey */
/** @typedef {Partial<Record<BoardColorKey, string>>} BoardColorsInput */

export const BOARD_COLOR_KEYS = /** @type {BoardColorKey[]} */ (Object.keys(DEFAULT_BOARD_COLORS));

export const boardColorsStore = writable({ ...DEFAULT_BOARD_COLORS });

// La palette affichée = le plateau du thème résolu + les réglages de l'utilisateur. `settings` : les
// couleurs réglées dans l'onglet Couleurs, seules tenues pour siennes ; toute autre clé suit le
// thème. `themeBoard` : la palette du thème résolu (null avant le premier thème : la palette par
// défaut). Une barre ou un contour non réglés prennent la valeur du thème quand il la distingue
// de sa source ; sinon ils suivent la source affichée, réglée ou non.
/** @type {Record<string, string>} */
let settings = {};
/** @type {Record<string, string> | null} */
let themeBoard = null;

function compose() {
    const base = themeBoard ?? themePalette({});
    const out = { ...DEFAULT_BOARD_COLORS };
    for (const key of BOARD_COLOR_KEYS) if (!(key in DERIVED_FROM)) out[key] = settings[key] ?? base[key];
    for (const [key, from] of /** @type {[BoardColorKey, BoardColorKey][]} */ (Object.entries(DERIVED_FROM))) {
        out[key] = settings[key] ?? (base[key] !== base[from] ? base[key] : out[from]);
    }
    return out;
}

// Ce qui est enregistré : la palette affichée, que lit une version antérieure, et `set`, la liste
// des clés réglées, qui seule dit à celle-ci ce qui est un réglage. Une barre ou un contour non
// réglés restent absents : une version antérieure les ferait suivre le fond et la bordure.
/** @param {Record<string, string>} palette */
function persistable(palette) {
    /** @type {Record<string, string | string[]>} */
    const out = { ...palette };
    for (const key of Object.keys(DERIVED_FROM)) if (!(key in settings)) delete out[key];
    out.set = Object.keys(settings);
    return out;
}

/** @param {Record<string, string>} palette */
function save(palette) {
    SaveBoardColors(/** @type {any} */ (persistable(palette))).catch((/** @type {unknown} */ err) => logger.error('Failed to save board colors:', err));
}

function publish() {
    const next = compose();
    boardColorsStore.set(next);
    return next;
}

// Keep only known keys and fall back to defaults for missing/empty values.
/** @param {BoardColorsInput | null | undefined} colors */
function sanitize(colors) {
    const out = { ...DEFAULT_BOARD_COLORS };
    const given = /** @type {Set<string>} */ (new Set());
    if (colors && typeof colors === 'object') {
        for (const key of BOARD_COLOR_KEYS) {
            if (typeof colors[key] === 'string' && colors[key].trim() !== '') {
                out[key] = colors[key];
                given.add(key);
            }
        }
    }
    return { out, given };
}

// A theme that leaves a derived key out lets it follow its source.
/** @param {BoardColorsInput} colors */
function themePalette(colors) {
    const { out, given } = sanitize(colors);
    /** @type {Record<string, string>} */
    const palette = out;
    for (const [key, from] of Object.entries(DERIVED_FROM)) if (!given.has(key)) palette[key] = palette[from];
    return palette;
}

// Les valeurs qu'un thème connu, actuel ou remplacé, donne à chaque clé.
function knownThemeValues() {
    const boards = [...Object.values(THEMES).map((t) => t.board), ...SUPERSEDED_THEME_BOARDS, DEFAULT_BOARD_COLORS].map((b) => themePalette(b));
    if (themeBoard) boards.push(themeBoard);
    /** @type {Record<string, Set<string>>} */
    const known = {};
    for (const key of BOARD_COLOR_KEYS) known[key] = new Set(boards.map((b) => norm(b[key])));
    return known;
}

// Une configuration antérieure enregistrait la palette entière, valeurs du thème comprises, sans dire
// lesquelles l'utilisateur avait réglées. Une clé égale à la valeur qu'un thème connu donne à cette
// clé est tenue pour celle d'un thème : une couleur choisie au sélecteur ne retombe pas par hasard
// sur la valeur exacte d'un thème pour la même clé. Toute autre valeur est un réglage, conservé.
// Une barre ou un contour égaux à leur source enregistrée la suivaient : ils la suivent encore.
/**
 * @param {Record<string, string>} out
 * @param {Set<string>} given
 */
function legacySettings(out, given) {
    const known = knownThemeValues();
    /** @type {Record<string, string>} */
    const found = {};
    for (const key of BOARD_COLOR_KEYS) {
        if (!given.has(key) || known[key].has(norm(out[key]))) continue;
        const from = /** @type {Record<string, BoardColorKey>} */ (DERIVED_FROM)[key];
        if (from && norm(out[key]) === norm(out[from])) continue;
        found[key] = out[key];
    }
    return found;
}

// Load persisted colours at startup; call it after `useThemeBoard`, which tells what the theme
// gives. A configuration that lists its settings is read as such; an older one is sorted by
// `legacySettings` and rewritten once in the new form. Falls back to the theme on any error.
export async function initBoardColors() {
    try {
        const persisted = /** @type {(BoardColorsInput & {set?: unknown}) | null | undefined} */ (await GetBoardColors());
        const { out, given } = sanitize(persisted);
        if (persisted && Array.isArray(persisted.set)) {
            settings = {};
            for (const key of persisted.set) if (given.has(key)) settings[key] = out[/** @type {BoardColorKey} */ (key)];
            publish();
            return;
        }
        settings = legacySettings(out, given);
        const next = publish();
        if (given.size > 0) save(next);
    } catch (err) {
        logger.error('Failed to load board colors, using defaults:', err);
        settings = {};
        publish();
    }
}

// Le plateau du thème résolu, sans rien enregistrer : au démarrage et quand le bureau bascule sous
// `system`. Les réglages de l'utilisateur priment, le reste suit le thème.
/** @param {BoardColorsInput} colors */
export function useThemeBoard(colors) {
    themeBoard = themePalette(colors);
    publish();
}

// Règle une couleur : elle devient un réglage de l'utilisateur, qui prime sur tout thème.
/**
 * @param {string} key
 * @param {string} value
 */
export function setBoardColor(key, value) {
    if (!(/** @type {string[]} */ (BOARD_COLOR_KEYS).includes(key))) return;
    settings = { ...settings, [key]: value };
    save(publish());
}

// Efface les réglages : le plateau redevient celui du thème courant.
export function resetBoardColors() {
    settings = {};
    save(publish());
}

// Applique la palette d'un thème choisi ; les réglages de l'utilisateur sont conservés et la
// valeur du thème n'est jamais enregistrée comme un réglage. L'onglet Couleurs garde le dernier mot (ADR-0038).
/** @param {BoardColorsInput} colors */
export function applyBoardPalette(colors) {
    themeBoard = themePalette(colors);
    save(publish());
}
