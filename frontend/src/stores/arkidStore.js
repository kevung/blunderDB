// How the interface shows the ArkID notation (Settings > ArkID), and the letter hovered in the
// bar above the board. The offered values mirror config.go, default first.
import { writable } from 'svelte/store';

export const ARKID_BARS = ['never', 'always'];
export const ARKID_FORMS = ['compact', 'expanded'];
export const BOARD_LABELS = ['numbers', 'letters', 'both'];

/** @typedef {{ bar: string, form: string, labels: string }} ArkIDDisplay */

/** @type {ArkIDDisplay} */
export const DEFAULT_ARKID_DISPLAY = { bar: ARKID_BARS[0], form: ARKID_FORMS[0], labels: BOARD_LABELS[0] };

export const arkidDisplayStore = writable({ ...DEFAULT_ARKID_DISPLAY });

/** The ArkID letter under the pointer in the bar, as written (its case names the side), or null. */
export const arkHighlightStore = writable(/** @type {string | null} */ (null));
