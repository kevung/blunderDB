import { writable } from 'svelte/store';

/**
 * Side of the bearoff trays on the board ('left' | 'right'), changed by Ctrl+Left / Ctrl+Right.
 * One source for every board drawn on screen, so the theatre's mini board follows the main one.
 * @type {import('svelte/store').Writable<'left' | 'right'>}
 */
export const boardOrientationStore = writable('right');

/**
 * Where a library position draws its player on roll ('bottom' | 'top'), changed by Ctrl+Down /
 * Ctrl+Up and set by an XG paste to XG's own orientation (O on top). Display only: the stored
 * position, its hash and its analysis are the same either way. Matches, Duel, transcription and
 * the scratch boards keep their own rule (services/boardOrientation.js).
 * @type {import('svelte/store').Writable<'bottom' | 'top'>}
 */
export const moverSideStore = writable('bottom');
