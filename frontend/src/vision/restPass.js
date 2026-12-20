/**
 * La passe des repos : avant chaque jet que les dés montrent, le plateau au repos, lu par le lecteur de
 * pions. Elle vient après la passe des dés, dont Go tire les événements (`TranscriptionEvents`).
 */

import { BlackFrameError } from './frameCapture.js';
import { chooseRest, restInstants, restThumbnail } from './geometry/index.js';
import { CHECKER_MODELS } from './nets/models.js';
import { openPassStore } from './passStore.js';

/**
 * @typedef {import('./pixels.js').Raster} Raster
 * @typedef {import('./assistPass.js').BoardReading} BoardReading
 * @typedef {{ t0: number, t1: number }} DiceEvent `assist.Event`
 *
 * @typedef {BoardReading & { previousEndMs: number | null, rollMs: number, ms: number }} Rest
 *   l'image de l'instant `ms`, prise entre la fin de l'événement précédent et le jet
 *
 * @typedef {{ signature: string }} RestPassHead ce dont les lectures dépendent
 * @typedef {{ ms: number, previousEndMs: number | null, rest: Rest | null }} StoredRest
 *   `ms` : le jet ; `rest` est null quand l'image choisie ne montre pas le plateau, ou qu'il n'y en a pas
 * @typedef {import('./passStore.js').PassStore<RestPassHead, StoredRest>} RestStore
 */

export const REST_DB_NAME = 'blunderdb-vision-rests';

/** À augmenter quand le calcul change à poids égaux (recalage) : les repos d'avant sont relus. */
const CHAIN_VERSION = 2;

/**
 * @param {string} pass @param {{ indexedDB?: IDBFactory }} [options] @returns {Promise<RestStore>}
 */
export const openRestStore = (pass, options) => openPassStore(REST_DB_NAME, pass, options);

/**
 * Lit le plateau avant chaque événement, ou ce qu'il en manque dans `store`, et rend les repos dans
 * l'ordre de la vidéo. Un événement sans image lisible n'a pas de repos. Annulée, elle rejette avec la
 * raison du signal ; ce qui est lu reste gardé, et le même appel reprend la suite.
 *
 * @param {object} options
 * @param {{ width: number, height: number, phaseMs: number, grab: (ms: number, signal?: AbortSignal) => Promise<Raster> }} options.capture
 * @param {DiceEvent[]} options.events croissants
 * @param {[number, number][]} options.corners les coins de la calibration, dont `read` dépend
 * @param {number} options.calibrationMs l'image où ils ont été cliqués, sur laquelle `read` recale les autres
 * @param {(image: Raster) => Promise<BoardReading | null>} options.read null quand le plateau n'est pas retrouvé
 * @param {RestStore} options.store
 * @param {(progress: { done: number, total: number }) => void} [options.onProgress]
 * @param {AbortSignal} [options.signal]
 * @returns {Promise<Rest[]>}
 */
export async function runRestPass({ capture, events, corners, calibrationMs, read, store, onProgress = () => {}, signal }) {
    signal?.throwIfAborted();
    const signature = JSON.stringify([CHAIN_VERSION, CHECKER_MODELS, capture.width, capture.height, capture.phaseMs, corners, calibrationMs]);
    if ((await store.head())?.signature !== signature) {
        await store.clear();
        await store.putHead({ signature });
    }
    const kept = new Map((await store.readings()).map((stored) => [stored.ms, stored]));
    /** @type {Rest[]} */
    const rests = [];
    for (const [i, { t0 }] of events.entries()) {
        signal?.throwIfAborted();
        const previousEndMs = i > 0 ? events[i - 1].t1 : null;
        let stored = kept.get(t0);
        // The window starts where the previous event ends: after another one, it is another rest.
        if (stored?.previousEndMs !== previousEndMs) {
            stored = { ms: t0, previousEndMs, rest: await restOf({ grab: capture.grab, read, previousEndMs, rollMs: t0, signal }) };
            signal?.throwIfAborted();
            await store.put([stored]);
        }
        if (stored.rest) rests.push(stored.rest);
        onProgress({ done: i + 1, total: events.length });
    }
    return rests;
}

/**
 * @param {{ grab: (ms: number, signal?: AbortSignal) => Promise<Raster>, read: (image: Raster) => Promise<BoardReading | null>, previousEndMs: number | null, rollMs: number, signal?: AbortSignal }} options
 * @returns {Promise<Rest | null>}
 */
async function restOf({ grab, read, previousEndMs, rollMs, signal }) {
    /** @type {number[]} */
    const instants = [];
    /** @type {Uint8Array[]} */
    const thumbnails = [];
    for (const ms of restInstants(previousEndMs, rollMs)) {
        const image = await pictureAt(grab, ms, signal);
        if (!image) continue;
        instants.push(ms);
        thumbnails.push(restThumbnail(image));
    }
    const chosen = chooseRest(thumbnails);
    if (!chosen) return null;
    // Minutes can pass before a roll: the frames are compared by their thumbnails and only the chosen one is taken again.
    const ms = instants[chosen.index];
    const image = await pictureAt(grab, ms, signal);
    const board = image && (await read(image));
    return board && { previousEndMs, rollMs, ms, points: board.points, bar: board.bar, seen: board.seen };
}

/**
 * @param {(ms: number, signal?: AbortSignal) => Promise<Raster>} grab @param {number} ms @param {AbortSignal} [signal]
 * @returns {Promise<Raster | null>} null quand la vidéo ne montre rien à cet instant
 */
async function pictureAt(grab, ms, signal) {
    try {
        return await grab(ms, signal);
    } catch (err) {
        if (err instanceof BlackFrameError && err.reason !== 'unpainted') return null;
        throw err;
    }
}
