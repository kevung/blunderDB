// sourceOrientation.js — the source orientation of the position on screen, read from the library
// as the board moves from one position to another, and recorded by a paste. Kept per library in
// memory too, so that coming back to a position draws it at once, without a round trip.
import { get, derived } from 'svelte/store';
import { SourceMoverSide, SetSourceMoverSide } from '../../wailsjs/go/database/Database.js';
import { sourceMoverSideStore } from '../stores/boardOrientationStore.js';
import { positionStore, matchContextStore } from '../stores/positionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { statusBarModeStore } from '../stores/uiStore.js';
import { moverSideApplies } from './boardOrientation.js';
import { logger } from '../utils/logger.js';

/** @type {Map<number, 'bottom' | 'top' | null>} the sides read or written, for cachePath only */
const cache = new Map();
let cachePath = '';

/** @param {string} path */
function cacheFor(path) {
    if (path !== cachePath) {
        cache.clear();
        cachePath = path;
    }
    return cache;
}

/** @param {unknown} side @returns {'bottom' | 'top' | null} */
function sanitize(side) {
    return side === 'top' || side === 'bottom' ? side : null;
}

/**
 * Records where the source drew the player on roll of a pasted position: in the library, so that
 * the position is drawn the same way when the board comes back to it, and on screen at once. A
 * later paste of the same position replaces it.
 * @param {number} positionId
 * @param {'bottom' | 'top'} side
 */
export async function recordSourceOrientation(positionId, side) {
    const path = get(databasePathStore);
    cacheFor(path).set(positionId, side);
    sourceMoverSideStore.set({ positionId, path, side });
    try {
        await SetSourceMoverSide(positionId, side);
    } catch (err) {
        logger.error('could not record the source orientation:', err);
    }
}

/**
 * Follows the position on screen and loads its source orientation, where the player-on-roll
 * side applies (a library position: not a match, Duel, transcription or scratch board).
 * @returns {() => void} stops following
 */
export function followSourceOrientation() {
    const shown = derived([positionStore, databasePathStore, statusBarModeStore, matchContextStore], ([position, path, mode, matchContext]) =>
        position?.id > 0 && path && moverSideApplies({ mode, matchContext }) ? `${path}\n${position.id}` : ''
    );
    return shown.subscribe((key) => {
        if (!key) return;
        const path = key.slice(0, key.lastIndexOf('\n'));
        const positionId = Number(key.slice(key.lastIndexOf('\n') + 1));
        const known = cacheFor(path);
        if (known.has(positionId)) {
            sourceMoverSideStore.set({ positionId, path, side: known.get(positionId) ?? null });
            return;
        }
        SourceMoverSide(positionId)
            .then((side) => {
                // A paste recorded meanwhile is newer than this read.
                if (cachePath !== path || known.has(positionId)) return;
                known.set(positionId, sanitize(side));
                if (get(shown) === key) sourceMoverSideStore.set({ positionId, path, side: sanitize(side) });
            })
            .catch((err) => logger.error('could not read the source orientation:', err));
    });
}
