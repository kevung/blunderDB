// imageExportSetting.js — the persisted palette of exported board images (Settings > Interface):
// as on screen, or the light theme's whatever the screen shows.
import { writable, get } from 'svelte/store';
import { GetImageExport, SaveImageExport } from '../../wailsjs/go/main/Config.js';
import { boardColorsStore } from '../stores/boardColorsStore.js';
import { boardMarksStore } from '../stores/themeStore.js';
import { THEMES, marksForBoard } from '../utils/themes.js';
import { IMAGE_EXPORT_MODES, exportPalette, lightExportPalette, boardRecolour } from '../utils/exportPalette.js';
import { logger } from '../utils/logger.js';

export const imageExportStore = writable(/** @type {string} */ ('screen'));

/** @param {unknown} mode @returns {string} */
function sanitize(mode) {
    return IMAGE_EXPORT_MODES.includes(/** @type {any} */ (mode)) ? /** @type {string} */ (mode) : 'screen';
}

/** Loads the persisted choice into imageExportStore. */
export async function initImageExport() {
    try {
        imageExportStore.set(sanitize(await GetImageExport()));
    } catch (err) {
        logger.error('could not read the image export palette:', err);
    }
}

/** Chooses the palette: applies it at once and persists it. @param {string} mode */
export function setImageExport(mode) {
    const next = sanitize(mode);
    imageExportStore.set(next);
    SaveImageExport(next).catch((err) => logger.error('could not save the image export palette:', err));
}

/**
 * The look of the next exported image: its palette, and for the light background how the board's
 * on-screen colours turn into the light theme's (null: the board as shown).
 *
 * @returns {{ palette: import('../utils/exportPalette.js').ExportPalette, recolour: Map<string, string> | null }}
 */
export function imageExportLook() {
    if (get(imageExportStore) !== 'light') return { palette: exportPalette(), recolour: null };
    const light = { board: THEMES.light.board, marks: marksForBoard(THEMES.light.marks, THEMES.light.board) };
    return { palette: lightExportPalette(), recolour: boardRecolour(get(boardColorsStore), get(boardMarksStore), light) };
}
