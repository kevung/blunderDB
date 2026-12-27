/** Le cache de la passe des dés, gardé par `passStore.js`. */

import { openPassStore } from './passStore.js';

export const DICE_DB_NAME = 'blunderdb-vision-dice';

/**
 * @typedef {object} DicePassHead
 * @property {string} signature ce dont les lectures dépendent ; un en-tête d'une autre signature est périmé
 * @property {number} [radius]
 * @property {[number, Float32Array][]} [backgrounds] le fond de chaque tranche de la vidéo
 * @property {[number, Float32Array][]} [slices] les fonds déjà faits, tant qu'il en manque
 * @property {number} [endMs] dans les caches dont les lectures ne portent pas `ended` : les vides à partir de là le sont
 *
 * @typedef {{ ms: number, peaks: Float32Array, logp: Float32Array, ended?: boolean }} StoredReading
 *   tableaux vides pour un instant sans image : après la dernière si `ended`, noire sinon
 *
 * @typedef {import('./passStore.js').PassStore<DicePassHead, StoredReading>} DiceStore
 */

/**
 * @param {string} pass @param {{ indexedDB?: IDBFactory }} [options] @returns {Promise<DiceStore>}
 */
export const openDiceStore = (pass, options) => openPassStore(DICE_DB_NAME, pass, options);
