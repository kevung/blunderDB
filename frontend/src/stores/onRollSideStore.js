import { derived } from 'svelte/store';
import { statusBarModeStore } from './uiStore.js';
import { positionStore, matchContextStore } from './positionStore.js';
import { transcriptionBoardSwapStore } from './transcriptionStore.js';
import { moverSideStore, moverSideChosenStore, sourceMoverSideStore } from './boardOrientationStore.js';
import { pasteOrientationStore } from '../services/pasteOrientationSetting.js';
import { databasePathStore } from './databaseStore.js';
import { boardIsMirrored, onRollScreenSide } from '../services/boardOrientation.js';

/**
 * Where the board draws the player on roll of the position on screen. In order:
 * 1. a side chosen by hand this session (Ctrl+Up / Ctrl+Down, the board's menu) holds for every
 *    position, until the paste-orientation setting is changed;
 * 2. a position with a source orientation follows the setting: as the source drew it, or its
 *    player on roll at the bottom;
 * 3. any other position follows the session preference.
 * Changing the setting redraws at once, both ways. The position before a pasted one, still on
 * screen while the pasted one loads, keeps its own rule: the source orientation names its
 * position.
 * @type {import('svelte/store').Readable<'bottom' | 'top'>}
 */
export const moverSideShownStore = derived(
    [moverSideStore, moverSideChosenStore, pasteOrientationStore, sourceMoverSideStore, positionStore, databasePathStore],
    ([preference, chosen, setting, src, position, path]) => {
        if (chosen) return preference;
        if (src?.side && src.path === path && src.positionId === position?.id) return setting === 'mover_bottom' ? 'bottom' : src.side;
        return preference;
    }
);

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
