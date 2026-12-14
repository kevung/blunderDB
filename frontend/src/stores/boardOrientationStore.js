import { writable } from 'svelte/store';

/**
 * Side of the bearoff trays on the board ('left' | 'right'), changed by Ctrl+Left / Ctrl+Right.
 * One source for every board drawn on screen, so the theatre's mini board follows the main one.
 * @type {import('svelte/store').Writable<'left' | 'right'>}
 */
export const boardOrientationStore = writable('right');

/**
 * The user's preference for where a library position draws its player on roll ('bottom' |
 * 'top'), set by Ctrl+Down / Ctrl+Up or the board's menu for the session (chooseMoverSide).
 * Display only: the stored position, its hash and its analysis are the same either way.
 * Matches, Duel, transcription and the scratch boards keep their own rule
 * (services/boardOrientation.js).
 * @type {import('svelte/store').Writable<'bottom' | 'top'>}
 */
export const moverSideStore = writable('bottom');

/**
 * Whether the user chose the side by hand (Ctrl+Up / Ctrl+Down, the board's menu) since the
 * session began or the paste-orientation setting last changed: the last gesture wins, so the
 * choice then holds for every position, a pasted one included, until the setting is changed.
 * @type {import('svelte/store').Writable<boolean>}
 */
export const moverSideChosenStore = writable(false);

/** The session gesture: the side for every library position until the setting changes. @param {'bottom' | 'top'} side */
export function chooseMoverSide(side) {
    moverSideStore.set(side);
    moverSideChosenStore.set(true);
}

/**
 * The orientation the software a position was pasted from gave it — the side of its screen
 * where it drew the player on roll — for the position `positionId` of the library at `path`,
 * as read from the library (services/sourceOrientation.js) or written by the paste. `side` is
 * null for a position with none. moverSideShownStore reads it only while that position is the
 * one on screen.
 * @type {import('svelte/store').Writable<{ positionId: number, path: string, side: 'bottom' | 'top' | null } | null>}
 */
export const sourceMoverSideStore = writable(null);
