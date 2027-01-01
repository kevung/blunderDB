/**
 * La passe des repos : avant chaque jet que les dés montrent, le plateau au repos, lu par le lecteur de
 * pions. Elle vient après la passe des dés, dont Go tire les événements (`TranscriptionEvents`).
 */

import { BlackFrameError } from './frameCapture.js';
import { chooseRest, REST_THUMBNAIL_VERSION, restInstants, restThumbnail } from './geometry/index.js';
import { CHECKER_MODELS } from './nets/models.js';
import { forgivingStore, openPassStore } from './passStore.js';
import { logger } from '../utils/logger.js';

/**
 * @typedef {import('./pixels.js').Raster} Raster
 * @typedef {import('./assistPass.js').BoardReading} BoardReading
 * @typedef {{ t0: number, t1: number }} DiceEvent `assist.Event`
 *
 * @typedef {BoardReading & { previousEndMs: number | null, rollMs: number, ms: number }} Rest
 *   l'image de l'instant `ms`, prise entre la fin de l'événement précédent et le jet
 *
 * @typedef {object} Comparer les images d'une fenêtre, comparées par leurs vignettes ; `choose` rend l'image la plus proche
 *   de la médiane et oublie la fenêtre. Elles n'ont pas à rester sur le fil de la page : une heure sans événement en pèse 276 Mo.
 * @property {(image: Raster) => Promise<void>} add
 * @property {(thumbnail: Uint8Array) => Promise<void>} addThumbnail la vignette d'une image, déjà faite
 * @property {() => Promise<{ index: number } | null>} choose
 *
 * @typedef {{ signature: string }} RestPassHead ce dont les lectures dépendent
 * @typedef {{ ms: number, previousEndMs: number | null, rest: Rest | null }} StoredRest
 *   `ms` : le jet ; `rest` est null quand l'image choisie ne montre pas le plateau, ou qu'il n'y en a pas
 * @typedef {import('./passStore.js').PassStore<RestPassHead, StoredRest>} RestStore
 * @typedef {import('./passStore.js').PassStore<{ signature: string }, { ms: number, thumbnail: Uint8Array }>} ThumbnailStore
 *   les vignettes des images que la passe des dés a lues : la passe des repos n'a plus à les reprendre
 */

/** Le comparateur du fil appelant, pour ce qui n'a pas de Worker. @returns {Comparer} */
export function inlineComparer() {
    /** @type {Uint8Array[]} */
    let thumbnails = [];
    return {
        async add(image) {
            thumbnails.push(restThumbnail(image));
        },
        async addThumbnail(thumbnail) {
            thumbnails.push(thumbnail);
        },
        async choose() {
            const chosen = chooseRest(thumbnails);
            thumbnails = [];
            return chosen;
        }
    };
}

export const REST_DB_NAME = 'blunderdb-vision-rests';
export const THUMBNAIL_DB_NAME = 'blunderdb-vision-thumbnails';

/** Les vignettes d'une fenêtre se relisent par tranches : une heure sans événement en pèse 276 Mo. */
const THUMBNAIL_CHUNK = 240;

/** À augmenter quand le calcul change à poids égaux (recalage) : les repos d'avant sont relus. */
const CHAIN_VERSION = 2;

/**
 * @param {string} pass @param {{ indexedDB?: IDBFactory }} [options] @returns {Promise<RestStore>}
 */
export const openRestStore = (pass, options) => openPassStore(REST_DB_NAME, pass, options);

/**
 * Les vignettes de `pass` prises par `capture` aux instants `times` ; celles d'une autre prise, et
 * celles des autres passes, sont oubliées : elles ne servent qu'au calcul en cours. Un magasin qui
 * échoue ne fait pas échouer la passe (undefined s'il ne s'ouvre pas) : les repos reprennent les images.
 *
 * @param {string} pass @param {{ width: number, height: number, phaseMs: number }} capture @param {number[]} times
 * @param {{ indexedDB?: IDBFactory }} [options] @returns {Promise<ThumbnailStore | undefined>}
 */
export async function openThumbnailStore(pass, { width, height, phaseMs }, times, options) {
    try {
        const store = forgivingStore(await openPassStore(THUMBNAIL_DB_NAME, pass, options), 'thumbnail');
        await store.clearOthers();
        const signature = JSON.stringify([REST_THUMBNAIL_VERSION, width, height, phaseMs, times.length, times[times.length - 1]]);
        if ((await store.head().catch(() => undefined))?.signature !== signature) {
            await store.clear();
            await store.putHead({ signature }).catch(() => {});
        }
        return store;
    } catch (cause) {
        logger.warn('vision: no thumbnail store, the rest pass takes the frames again:', cause);
        return undefined;
    }
}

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
 * @param {Comparer} [options.comparer] celui des Workers pour une vraie vidéo
 * @param {(progress: { done: number, total: number }) => void} [options.onProgress]
 * @param {AbortSignal} [options.signal]
 * @param {ThumbnailStore} [options.thumbnails] celles de la passe des dés ; une image qui n'y est pas est reprise
 * @returns {Promise<Rest[]>}
 */
export async function runRestPass({ capture, events, corners, calibrationMs, read, store, comparer = inlineComparer(), onProgress = () => {}, signal, thumbnails: given }) {
    const thumbnails = given && forgivingStore(given, 'thumbnail');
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
            stored = { ms: t0, previousEndMs, rest: await restOf({ grab: capture.grab, read, comparer, thumbnails, previousEndMs, rollMs: t0, signal }) };
            signal?.throwIfAborted();
            await store.put([stored]);
        }
        if (stored.rest) rests.push(stored.rest);
        onProgress({ done: i + 1, total: events.length });
    }
    return rests;
}

/**
 * @param {{ comparer: Comparer, grab: (ms: number, signal?: AbortSignal) => Promise<Raster>, read: (image: Raster) => Promise<BoardReading | null>, thumbnails?: ThumbnailStore, previousEndMs: number | null, rollMs: number, signal?: AbortSignal }} options
 * @returns {Promise<Rest | null>}
 */
async function restOf({ grab, read, comparer, thumbnails, previousEndMs, rollMs, signal }) {
    /** @type {number[]} */
    const instants = [];
    const wanted = restInstants(previousEndMs, rollMs);
    try {
        for (let k = 0; k < wanted.length; k += THUMBNAIL_CHUNK) {
            const part = wanted.slice(k, k + THUMBNAIL_CHUNK);
            const kept = new Map(thumbnails ? (await thumbnails.between(part[0], part[part.length - 1])).map((t) => [t.ms, t.thumbnail]) : []);
            signal?.throwIfAborted();
            for (const ms of part) {
                const thumbnail = kept.get(ms);
                if (thumbnail) {
                    instants.push(ms);
                    await comparer.addThumbnail(thumbnail);
                    continue;
                }
                const image = await pictureAt(grab, ms, signal);
                if (!image) continue;
                instants.push(ms);
                await comparer.add(image);
            }
        }
    } catch (err) {
        await comparer.choose().catch(() => {});
        throw err;
    }
    const chosen = await comparer.choose();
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
