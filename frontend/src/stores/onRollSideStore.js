import { derived } from 'svelte/store';
import { statusBarModeStore } from './uiStore.js';
import { positionStore, matchContextStore } from './positionStore.js';
import { transcriptionBoardSwapStore } from './transcriptionStore.js';
import { moverSideStore, sourceMoverSideStore } from './boardOrientationStore.js';
import { databasePathStore } from './databaseStore.js';
import { boardIsMirrored, onRollScreenSide } from '../services/boardOrientation.js';

/**
 * Where the board draws the player on roll of the position on screen: the source's orientation
 * while its pasted position is shown in its library, the preference otherwise. The position
 * before it, still on screen while the pasted one loads, keeps the preference. The source is
 * dropped the first time another position is shown after the pasted one, or another library,
 * so coming back to the pasted position shows the preference too.
 * @type {import('svelte/store').Readable<'bottom' | 'top'>}
 */
export const moverSideShownStore = derived([moverSideStore, sourceMoverSideStore, positionStore, databasePathStore], ([preference, src, position, path]) => {
    if (!src) return preference;
    if (path === src.path) {
        if (position?.id === src.positionId) {
            // A mark on the value, not a set(): the shown side does not change.
            src.shown = true;
            return src.side;
        }
        if (!src.shown) return preference;
    }
    sourceMoverSideStore.set(null);
    return preference;
});

/**
 * Whether the main board draws its model position mirrored: the same decision Board.svelte
 * takes, from the same stores, so a panel never disagrees with the board.
 * @type {import('svelte/store').Readable<boolean>}
 */
export const boardMirroredStore = derived(
    [statusBarModeStore, positionStore, matchContextStore, transcriptionBoardSwapStore, moverSideShownStore],
    ([mode, position, matchContext, transcriptionSwap, moverSide]) => boardIsMirrored({ mode, position, matchContext, transcriptionSwap, moverOnTop: moverSide === 'top' })
);

/**
 * The screen side of the player on roll on the main board: 0 bottom, 1 top — the `onRoll` the
 * facts tables take.
 * @type {import('svelte/store').Readable<0 | 1>}
 */
export const onRollSideStore = derived([positionStore, boardMirroredStore], ([position, mirrored]) => onRollScreenSide(position, mirrored));
