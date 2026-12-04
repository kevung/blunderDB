import { writable } from 'svelte/store';
import { libraryOnScreenMark, libraryStillOnScreen } from '../stores/libraryEpoch.js';
import { tMsg } from '../i18n';

/**
 * Promise-based confirm/cancel dialog (WarningModal in "confirm" mode). Kept
 * apart from the exclusive `activeModal` store so it can layer over a modal
 * that triggers a destructive action instead of replacing it. null, or
 * { message, confirmLabel, cancelLabel } while pending.
 */
/** @typedef {{ message: string, confirmLabel: string, cancelLabel: string, choices: {value: string, label: string, primary?: boolean}[], tone: 'danger' | 'primary' }} ConfirmRequest */

export const confirmModalStore = writable(/** @type {ConfirmRequest | null} */ (null));

/** @type {((result: unknown) => void) | null} */
let pendingResolve = null;

/**
 * Show a confirm/cancel dialog; resolves to whether the user confirmed. A call
 * still pending when a new one starts resolves false first, so a stale
 * confirmation never fires. So does one answered after another library came
 * on screen: what it confirms names rows (ids read, a list counted) of the
 * library left, and acting on them would write into the one coming; the status
 * bar then says the answer was dropped.
 *
 * @param {string} message
 * @param {{confirmLabel?: string, cancelLabel?: string, choices?: {value: string, label: string, primary?: boolean}[], tone?: 'danger' | 'primary'}} [options]
 *   `tone: 'primary'` for a gesture that deletes nothing (the confirm button is not red).
 * @returns {Promise<boolean>}
 */
export function confirmAction(message, { confirmLabel = '', cancelLabel = '', choices = [], tone = 'danger' } = {}) {
    if (pendingResolve) {
        const resolvePrevious = pendingResolve;
        pendingResolve = null;
        resolvePrevious(false);
    }
    confirmModalStore.set({ message, confirmLabel, cancelLabel, choices, tone });
    const mark = libraryOnScreenMark();
    return new Promise((resolve) => {
        pendingResolve = (/** @type {unknown} */ answer) => {
            // A yes turned into a no says so: the user answered yes and sees nothing happen.
            if (answer && !libraryStillOnScreen(mark)) {
                // Imported late: uiStore derives from confirmModalStore.
                void import('../stores/uiStore.js').then(({ statusBarTextStore }) => statusBarTextStore.set(tMsg('libraryGroups.answerDropped')));
                answer = false;
            }
            resolve(/** @type {boolean} */ (answer));
        };
    });
}

/**
 * A dialog with several answers (and a cancel): resolves to the chosen
 * `value`, or null when dismissed. `primary` marks the one Enter picks.
 *
 * @param {string} message
 * @param {{value: string, label: string, primary?: boolean}[]} choices
 * @param {{cancelLabel?: string}} [options]
 * @returns {Promise<string | null>}
 */
export async function chooseAction(message, choices, { cancelLabel = '' } = {}) {
    const answer = await confirmAction(message, { cancelLabel, choices });
    return typeof answer === 'string' ? answer : null;
}

/** @param {unknown} result */
export function resolveConfirm(result) {
    confirmModalStore.set(null);
    const resolve = pendingResolve;
    pendingResolve = null;
    resolve?.(result);
}
