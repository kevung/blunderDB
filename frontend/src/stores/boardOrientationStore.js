import { writable } from 'svelte/store';

/**
 * Side of the bearoff trays on the board ('left' | 'right'), changed by Ctrl+Left / Ctrl+Right.
 * One source for every board drawn on screen, so the theatre's mini board follows the main one.
 * @type {import('svelte/store').Writable<'left' | 'right'>}
 */
export const boardOrientationStore = writable('right');

/**
 * The user's preference for where a library position draws its player on roll ('bottom' |
 * 'top'), set by Ctrl+Down / Ctrl+Up for the session. Display only: the stored position, its
 * hash and its analysis are the same either way. Matches, Duel, transcription and the scratch
 * boards keep their own rule (services/boardOrientation.js).
 * @type {import('svelte/store').Writable<'bottom' | 'top'>}
 */
export const moverSideStore = writable('bottom');

/**
 * The orientation of the software a position was pasted from, for that position only
 * (`positionId` in the library at `path`). The board loads the saved position asynchronously:
 * until it shows it (`shown` false) the previous position keeps the preference, and once shown,
 * moverSideShownStore drops the source as soon as the board shows another position or library.
 * @type {import('svelte/store').Writable<{ positionId: number, path: string, side: 'bottom' | 'top', shown?: boolean } | null>}
 */
export const sourceMoverSideStore = writable(null);
