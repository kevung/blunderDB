// pasteOrientationSetting.js — how a position pasted from XG is drawn (Settings > Interface): as
// the source drew it, or its player on roll at the bottom. Display only, read at every redraw
// (moverSideShownStore): the paste records the source's side whatever the setting.
import { writable } from 'svelte/store';
import { GetPasteOrientation, SavePasteOrientation } from '../../wailsjs/go/main/Config.js';
import { logger } from '../utils/logger.js';
import { moverSideChosenStore } from '../stores/boardOrientationStore.js';

export const PASTE_ORIENTATIONS = /** @type {const} */ (['source', 'mover_bottom']);

/** @type {import('svelte/store').Writable<'source' | 'mover_bottom'>} */
export const pasteOrientationStore = writable('source');

/** @param {unknown} mode @returns {'source' | 'mover_bottom'} */
function sanitize(mode) {
    return mode === 'mover_bottom' ? 'mover_bottom' : 'source';
}

/** Loads the persisted choice into pasteOrientationStore. */
export async function initPasteOrientation() {
    try {
        pasteOrientationStore.set(sanitize(await GetPasteOrientation()));
    } catch (err) {
        logger.error('could not read the paste orientation:', err);
    }
}

/**
 * Chooses how pasted positions are drawn and persists it. The latest gesture wins: a side
 * chosen by hand this session gives way, so the change shows at once.
 * @param {string} mode
 */
export function setPasteOrientation(mode) {
    const next = sanitize(mode);
    moverSideChosenStore.set(false);
    pasteOrientationStore.set(next);
    SavePasteOrientation(next).catch((err) => logger.error('could not save the paste orientation:', err));
}
