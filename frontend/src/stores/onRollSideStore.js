import { derived } from 'svelte/store';
import { statusBarModeStore } from './uiStore.js';
import { positionStore, matchContextStore } from './positionStore.js';
import { transcriptionBoardSwapStore } from './transcriptionStore.js';
import { moverSideStore } from './boardOrientationStore.js';
import { boardIsMirrored, onRollScreenSide } from '../services/boardOrientation.js';

/**
 * Whether the main board draws its model position mirrored: the same decision Board.svelte
 * takes, from the same stores, so a panel never disagrees with the board.
 * @type {import('svelte/store').Readable<boolean>}
 */
export const boardMirroredStore = derived(
    [statusBarModeStore, positionStore, matchContextStore, transcriptionBoardSwapStore, moverSideStore],
    ([mode, position, matchContext, transcriptionSwap, moverSide]) => boardIsMirrored({ mode, position, matchContext, transcriptionSwap, moverOnTop: moverSide === 'top' })
);

/**
 * The screen side of the player on roll on the main board: 0 bottom, 1 top — the `onRoll` the
 * facts tables take.
 * @type {import('svelte/store').Readable<0 | 1>}
 */
export const onRollSideStore = derived([positionStore, boardMirroredStore], ([position, mirrored]) => onRollScreenSide(position, mirrored));
