import { get, writable } from 'svelte/store';
import { GetBoardColors, SaveBoardColors } from '../../wailsjs/go/main/Config.js';
import { logger } from '../utils/logger.js';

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

/** @typedef {keyof typeof DEFAULT_BOARD_COLORS} BoardColorKey */
/** @typedef {Partial<Record<BoardColorKey, string>>} BoardColorsInput */

export const BOARD_COLOR_KEYS = /** @type {BoardColorKey[]} */ (Object.keys(DEFAULT_BOARD_COLORS));

export const boardColorsStore = writable({ ...DEFAULT_BOARD_COLORS });

// `pinned` : les clés dérivées que l'utilisateur a réglées, seules enregistrées. `themeBoard` : la
// palette du thème courant. Une clé non réglée prend la valeur du thème quand il la distingue de sa
// source ; sinon elle suit la source de la palette affichée, réglée ou non.
/** @type {Set<string>} */
let pinned = new Set();
/** @type {Record<string, string> | null} */
let themeBoard = null;

/** @param {Record<string, string>} palette */
function persistable(palette) {
    const out = { ...palette };
    for (const key of Object.keys(DERIVED_FROM)) if (!pinned.has(key)) delete out[key];
    return out;
}

/** @param {Record<string, string>} palette */
function save(palette) {
    SaveBoardColors(persistable(palette)).catch((err) => logger.error('Failed to save board colors:', err));
}

/** @param {Record<string, string>} palette */
function resolveDerived(palette) {
    for (const [key, from] of Object.entries(DERIVED_FROM)) {
        if (!pinned.has(key)) palette[key] = themeBoard && themeBoard[key] !== themeBoard[from] ? themeBoard[key] : palette[from];
    }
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

// Load persisted colours at startup. Falls back to defaults on any error. A saved bar or outline
// equal to what the current theme gives is not a setting: older builds saved the whole palette,
// theme values included. Call it after `useThemeBoard`, which tells what the theme gives.
export async function initBoardColors() {
    try {
        const persisted = await GetBoardColors();
        const { out, given } = sanitize(persisted);
        pinned = new Set();
        /** @type {Record<string, string>} */
        const following = { ...out };
        resolveDerived(following);
        pinned = new Set(
            Object.keys(DERIVED_FROM).filter((key) => {
                const value = out[/** @type {BoardColorKey} */ (key)];
                return given.has(key) && value !== following[key] && value !== themeBoard?.[key];
            })
        );
        resolveDerived(out);
        boardColorsStore.set(out);
    } catch (err) {
        logger.error('Failed to load board colors, using defaults:', err);
        pinned = new Set();
        const next = { ...DEFAULT_BOARD_COLORS };
        resolveDerived(next);
        boardColorsStore.set(next);
    }
}

// Ce que le thème courant donne à la barre et au contour, sans appliquer sa palette ni rien
// enregistrer : au démarrage, la palette de l'utilisateur prime, mais une clé qu'il n'a pas
// réglée suit le thème.
/** @param {BoardColorsInput} colors */
export function useThemeBoard(colors) {
    themeBoard = themePalette(colors);
    boardColorsStore.update((current) => {
        const next = { ...current };
        resolveDerived(next);
        return next;
    });
}

// Update a single colour and persist the whole palette.
/**
 * @param {string} key
 * @param {string} value
 */
export function setBoardColor(key, value) {
    if (!(/** @type {string[]} */ (BOARD_COLOR_KEYS).includes(key))) return;
    boardColorsStore.update((current) => {
        const next = { ...current, [key]: value };
        if (key in DERIVED_FROM) pinned.add(key);
        resolveDerived(next);
        save(next);
        return next;
    });
}

// Restore the default palette and persist it; the bar and outline go back to the current theme.
export function resetBoardColors() {
    const next = { ...DEFAULT_BOARD_COLORS };
    pinned = new Set();
    resolveDerived(next);
    boardColorsStore.set(next);
    save(next);
}

// Applique la palette d'un thème ; une barre ou un contour réglés par l'utilisateur sont conservés,
// et la valeur du thème pour les autres n'est jamais enregistrée. L'onglet Couleurs garde le dernier mot (ADR-0038).
/** @param {BoardColorsInput} colors */
export function applyBoardPalette(colors) {
    const { out } = sanitize(colors);
    const current = /** @type {Record<string, string>} */ (get(boardColorsStore));
    themeBoard = themePalette(colors);
    for (const key of Object.keys(DERIVED_FROM)) {
        if (pinned.has(key)) out[/** @type {BoardColorKey} */ (key)] = current[key];
    }
    resolveDerived(out);
    boardColorsStore.set(out);
    save(out);
}
