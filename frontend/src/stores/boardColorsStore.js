import { writable } from 'svelte/store';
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
    for (const [key, from] of Object.entries(DERIVED_FROM)) {
        if (!given.has(key)) out[/** @type {BoardColorKey} */ (key)] = out[from];
    }
    return out;
}

// Load persisted colours at startup. Falls back to defaults on any error.
export async function initBoardColors() {
    try {
        const persisted = await GetBoardColors();
        boardColorsStore.set(sanitize(persisted));
    } catch (err) {
        logger.error('Failed to load board colors, using defaults:', err);
        boardColorsStore.set({ ...DEFAULT_BOARD_COLORS });
    }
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
        SaveBoardColors(next).catch((err) => logger.error('Failed to save board colors:', err));
        return next;
    });
}

// Restore the default palette and persist it.
export function resetBoardColors() {
    const next = { ...DEFAULT_BOARD_COLORS };
    boardColorsStore.set(next);
    SaveBoardColors(next).catch((err) => logger.error('Failed to save board colors:', err));
}

// Applique et persiste la palette d'un thème ; l'onglet Couleurs garde le dernier mot (ADR-0038).
/** @param {BoardColorsInput} colors */
export function applyBoardPalette(colors) {
    const next = sanitize(colors);
    boardColorsStore.set(next);
    SaveBoardColors(next).catch((err) => logger.error('Failed to save board colors:', err));
}
