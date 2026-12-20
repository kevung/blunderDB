/** Le cache de la passe des dés, gardé par `passStore.js`. */

import { openPassStore } from './passStore.js';

export const DICE_DB_NAME = 'blunderdb-vision-dice';

/**
 * @typedef {object} DicePassHead
 * @property {string} signature ce dont les lectures dépendent ; un en-tête d'une autre signature est périmé
 * @property {number} [radius]
 * @property {[number, Float32Array][]} [backgrounds] le fond de chaque tranche de la vidéo
 * @property {number} [endMs] le premier instant demandé après la dernière image, si elles s'arrêtent avant
 *
 * @typedef {{ ms: number, peaks: Float32Array, logp: Float32Array }} StoredReading
 *   tableaux vides pour un instant sans image : noire, ou après la dernière
 *
 * @typedef {import('./passStore.js').PassStore<DicePassHead, StoredReading>} DiceStore
 */

/**
 * @param {string} pass @param {{ indexedDB?: IDBFactory }} [options] @returns {Promise<DiceStore>}
 */
export const openDiceStore = (pass, options) => openPassStore(DICE_DB_NAME, pass, options);
