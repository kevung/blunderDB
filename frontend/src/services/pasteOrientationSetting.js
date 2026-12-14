// pasteOrientationSetting.js — the persisted orientation of a position pasted from XG (Settings >
// Interface): as the source drew it, or its player on roll at the bottom.
import { writable } from 'svelte/store';
import { GetPasteOrientation, SavePasteOrientation } from '../../wailsjs/go/main/Config.js';
import { logger } from '../utils/logger.js';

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

/** Chooses the orientation of the next pastes and persists it. @param {string} mode */
export function setPasteOrientation(mode) {
    const next = sanitize(mode);
    pasteOrientationStore.set(next);
    SavePasteOrientation(next).catch((err) => logger.error('could not save the paste orientation:', err));
}
