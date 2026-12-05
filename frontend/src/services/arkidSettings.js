// arkidSettings.js — the persisted ArkID display (Settings > ArkID).
import { get } from 'svelte/store';
import { GetArkIDDisplay, SaveArkIDDisplay } from '../../wailsjs/go/main/Config.js';
import { arkidDisplayStore, ARKID_BARS, ARKID_FORMS, BOARD_LABELS } from '../stores/arkidStore.js';
import { logger } from '../utils/logger.js';

/**
 * Each field kept when offered, its default otherwise.
 * @param {any} d
 * @returns {import('../stores/arkidStore.js').ArkIDDisplay}
 */
export function sanitizeArkIDDisplay(d) {
    /** @param {string[]} offered @param {unknown} v */
    const pick = (offered, v) => (offered.includes(/** @type {string} */ (v)) ? /** @type {string} */ (v) : offered[0]);
    return { bar: pick(ARKID_BARS, d?.bar), form: pick(ARKID_FORMS, d?.form), labels: pick(BOARD_LABELS, d?.labels) };
}

/** Loads the persisted display into arkidDisplayStore. */
export async function initArkIDDisplay() {
    try {
        arkidDisplayStore.set(sanitizeArkIDDisplay(await GetArkIDDisplay()));
    } catch (err) {
        logger.error('could not read the ArkID display:', err);
    }
}

/**
 * Changes some fields: applied at once and persisted.
 * @param {Partial<import('../stores/arkidStore.js').ArkIDDisplay>} patch
 */
export function setArkIDDisplay(patch) {
    const next = sanitizeArkIDDisplay({ ...get(arkidDisplayStore), ...patch });
    arkidDisplayStore.set(next);
    SaveArkIDDisplay(next).catch((err) => logger.error('could not save the ArkID display:', err));
}
