// boardDirectionSetting.js — the way the checkers travel (Settings > Interface), held as the
// side of the bearoff trays: trays on the right, the player at the bottom moves counterclockwise;
// on the left, clockwise. The setting, Ctrl+Left / Ctrl+Right and the board's menu are one choice,
// persisted whichever made it. Display only.
import { GetBearoffSide, SaveBearoffSide } from '../../wailsjs/go/main/Config.js';
import { logger } from '../utils/logger.js';
import { boardOrientationStore } from '../stores/boardOrientationStore.js';

export const BEAROFF_SIDES = /** @type {const} */ (['right', 'left']);

/** @param {unknown} side @returns {'left' | 'right'} */
function sanitize(side) {
    return side === 'left' ? 'left' : 'right';
}

/** Loads the persisted side into boardOrientationStore. */
export async function initBoardDirection() {
    try {
        boardOrientationStore.set(sanitize(await GetBearoffSide()));
    } catch (err) {
        logger.error('could not read the direction of play:', err);
    }
}

/**
 * Turns every board that way and persists it.
 * @param {string} side
 */
export function setBoardDirection(side) {
    const next = sanitize(side);
    boardOrientationStore.set(next);
    // Deferred so that a missing binding rejects instead of throwing into the key handler.
    Promise.resolve()
        .then(() => SaveBearoffSide(next))
        .catch((err) => logger.error('could not save the direction of play:', err));
}
