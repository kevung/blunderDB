/**
 * La passe des dés : toute la vidéo, une image tous les quarts de seconde, lue par plusieurs
 * Workers et gardée au fil de l'eau. Trois étapes : le rayon (80 images, notées à chaque échelle) et
 * le fond (médiane de 30 images), tous deux pris dans les deux minutes qui suivent la calibration,
 * puis chaque image, dans l'ordre de la vidéo. Rien n'est réglé sur la suite : la lecture peut avancer
 * au fil de la vidéo, sans rien attendre de ce qui vient après.
 */

import { BlackFrameError } from './frameCapture.js';
import { createLane } from './lane.js';
import { CLASSES, DICE_MODELS, medianMap, PEAKS, RADII, scoreRadius } from './nets/dice.js';
import { logger } from '../utils/logger.js';

/**
 * @typedef {import('./pixels.js').Raster} Raster
 * @typedef {import('./diceStore.js').DiceStore} DiceStore
 * @typedef {import('./diceStore.js').StoredReading} StoredReading
 * @typedef {import('./nets/dice.js').DiceReading} DiceReading
 *
 * @typedef {object} DiceCache le cache de dés de la trace d'observations, une ligne par image lue
 * @property {number} radius
 * @property {Int32Array} ms
 * @property {Float32Array} peaks PEAKS × (x, y, hauteur) par image, en pixels de l'image capturée
 * @property {Float32Array} logp PEAKS × CLASSES par image
 * @property {number[]} black instants où la vidéo est noire, absents des lignes
 * @property {number | null} endMs premier instant demandé où la vidéo n'a plus d'image alors que le son
 *   continue, null si elle en a jusqu'au bout. Rien n'est lu ensuite : loin de la durée, c'est à signaler
 *
 * @typedef {{ stage: 'scale' | 'background' | 'read', done: number, total: number }} DiceProgress
 */

/** À augmenter quand le calcul change à poids égaux : les caches d'avant sont refaits. */
const CHAIN_VERSION = 2;

const SAMPLES = 80;
const BACKGROUND_SAMPLES = 30;
/** Les réglages se prennent là : assez pour des médianes stables, assez peu pour lire tôt. */
export const SETTINGS_MS = 120000;
/** Images confiées d'avance à chaque Worker : de quoi l'occuper, sans empiler des images. */
const QUEUED = 2;
/** Lectures gardées en mémoire avant une écriture : ce qu'une coupure peut faire perdre. */
const BATCH = 40;

/** @returns {Worker} */
const spawn = () => new Worker(new URL('./diceWorker.js', import.meta.url), { type: 'module' });

/** Un cœur pour la page, un pour le décodage ; au-delà de quatre, c'est la capture qui limite. */
const defaultWorkers = () => Math.min(4, Math.max(1, (globalThis.navigator?.hardwareConcurrency ?? 4) - 2));

/**
 * Capture les images l'une après l'autre et confie chacune à `handle`, au plus `QUEUED` en attente
 * par Worker. Rend la main quand toutes sont traitées ; la première erreur arrête tout.
 *
 * @param {object} options
 * @param {number[]} options.times
 * @param {(ms: number) => Promise<Raster>} options.grab
 * @param {ReturnType<typeof createLane>[]} options.lanes
 * @param {(ms: number, image: Raster | null, lane: ReturnType<typeof createLane>) => Promise<void>} options.handle
 *   `image` est null quand elle est noire ou après la dernière de la vidéo
 * @param {AbortSignal} [options.signal]
 */
async function feed({ times, grab, lanes, handle, signal }) {
    /** @type {Set<Promise<void>>} */
    const running = new Set();
    /** @type {{ err: unknown } | null} */
    let failure = null;
    for (const ms of times) {
        signal?.throwIfAborted();
        const image = await grab(ms).catch((err) => {
            if (err instanceof BlackFrameError && err.reason !== 'unpainted') return null;
            throw err;
        });
        const lane = lanes.reduce((best, l) => (l.load < best.load ? l : best));
        const job = handle(ms, image, lane)
            .catch((err) => void (failure ??= { err }))
            .finally(() => running.delete(job));
        running.add(job);
        while (running.size >= lanes.length * QUEUED && !failure) await Promise.race(running);
        if (failure) break;
    }
    await Promise.all(running);
    if (failure) throw /** @type {{ err: unknown }} */ (failure).err;
    signal?.throwIfAborted();
}

/** @param {Raster} image @returns {[object, Transferable[]]} */
const send = (image) => [{ image: { data: image.data, width: image.width, height: image.height } }, [image.data.buffer]];

/**
 * Lit les dés de toute la vidéo, ou ce qu'il en manque dans `store`, et rend le cache complet.
 * Annulée, elle rejette avec la raison du signal ; ce qui est lu reste gardé, et le même appel
 * reprend la suite.
 *
 * @param {object} options
 * @param {{ width: number, height: number, phaseMs: number, grab: (ms: number, signal?: AbortSignal) => Promise<Raster> }} options.capture
 *   `frameCapture.js` ; l'image rendue est cédée à la passe
 * @param {number[]} options.times les instants à lire, croissants (`frameTimes`)
 * @param {DiceStore} options.store
 * @param {number} [options.workers]
 * @param {() => Worker} [options.createWorker]
 * @param {(progress: DiceProgress) => void} [options.onProgress]
 * @param {AbortSignal} [options.signal]
 * @param {import('./restPass.js').ThumbnailStore} [options.thumbnails] reçoit la vignette de chaque image lue, que la
 *   passe des repos compare sans reprendre l'image
 * @param {number} [options.settingsMs] l'image de la calibration : les réglages se prennent à partir d'elle
 * @param {number} [options.chunkMs] la lecture rend la main à `onRead` toutes les `chunkMs` de vidéo lue
 * @param {(prefix: DiceCache, readToMs: number) => Promise<void>} [options.onRead] les dés lus jusqu'à
 *   `readToMs` compris, dans l'ordre ; la lecture attend sa fin pour reprendre, et sa première erreur l'arrête
 * @returns {Promise<DiceCache>}
 */
export async function runDicePass({ capture, times, store, workers = defaultWorkers(), createWorker = spawn, onProgress = () => {}, signal, thumbnails, settingsMs = 0, chunkMs = Infinity, onRead }) {
    signal?.throwIfAborted();
    const window = settingsWindow(times, settingsMs);
    const signature = JSON.stringify([CHAIN_VERSION, DICE_MODELS, capture.width, capture.height, capture.phaseMs, times.length, times[times.length - 1], SETTINGS_MS, window[0]]);
    let head = await store.head();
    if (head?.signature !== signature) {
        await store.clear();
        head = { signature };
    }
    let { rows, endMs, unread } = review(head, await store.readings(), times);
    if (unread.length > 0) {
        /** @type {ReturnType<typeof createLane>[]} */
        const lanes = [];
        // A frame being computed is not worth waiting for: closing the lanes rejects it.
        const stop = () => lanes.forEach((lane) => lane.close());
        signal?.addEventListener('abort', stop, { once: true });
        /** @type {Set<number>} */
        const ended = new Set();
        /** Ce que la vidéo ne laisse pas lire : ni noir ni gardé, une prochaine passe le redemandera. @type {Set<number>} */
        const unreadable = new Set();
        const grab = (/** @type {number} */ ms) =>
            capture.grab(ms, signal).catch((err) => {
                if (err instanceof BlackFrameError && err.reason === 'ended') ended.add(ms);
                else ended.delete(ms);
                if (err instanceof BlackFrameError && err.reason === 'unreadable') unreadable.add(ms);
                throw err;
            });
        const context = { lanes, grab, signal };
        try {
            while (lanes.length < workers) lanes.push(createLane(createWorker()));
            if (head.radius === undefined) {
                head.radius = await chooseRadius(context, window, onProgress);
                await store.putHead(head);
            }
            if (!head.backgrounds) {
                head.backgrounds = await takeBackground(context, window, head.radius, onProgress);
                await store.putHead(head);
            }
            const radius = head.radius;
            const out = { store, ended, unreadable, thumbnails };
            // The second round seeks again what an earlier pass took for past the last picture, when
            // this one found a picture further on. Still contradicted, an instant stays unread.
            for (let round = 0; round < 2 && unread.length > 0; round++) {
                for (const part of chunks(unread, round === 0 ? chunkMs : Infinity)) {
                    const done = times.length - unread.length + unread.indexOf(part[0]);
                    await readAll(context, part, radius, head.backgrounds, out, times.length, done, onProgress);
                    if (round > 0 || !onRead) continue;
                    const to = part[part.length - 1];
                    const seen = review(head, await store.readings(), times);
                    await onRead(
                        assemble(
                            radius,
                            seen.rows.filter((r) => r.ms <= to),
                            seen.endMs !== null && seen.endMs <= to ? seen.endMs : null
                        ),
                        to
                    );
                    signal?.throwIfAborted();
                }
                ({ rows, endMs, unread } = review(head, await store.readings(), times));
                unread = unread.filter((ms) => !unreadable.has(ms));
            }
        } catch (err) {
            signal?.throwIfAborted();
            throw err;
        } finally {
            signal?.removeEventListener('abort', stop);
            stop();
        }
    }
    return assemble(/** @type {number} */ (head.radius), rows, endMs);
}

/**
 * Ce que les lectures gardées disent de la fin des images. Un instant « après la dernière image » suivi
 * d'une image lue n'y était pas : il est à relire.
 * @param {import('./diceStore.js').DicePassHead} head @param {StoredReading[]} readings @param {number[]} times
 */
function review(head, readings, times) {
    const ended = (/** @type {StoredReading} */ r) => r.peaks.length === 0 && (r.ended ?? r.ms >= (head.endMs ?? Infinity));
    const lastPicture = readings.reduce((last, r) => (r.peaks.length > 0 ? r.ms : last), -Infinity);
    const rows = readings.filter((r) => !ended(r) || r.ms > lastPicture);
    const read = new Set(rows.map((r) => r.ms));
    return { rows, endMs: rows.find(ended)?.ms ?? null, unread: times.filter((ms) => !read.has(ms)) };
}

/** @typedef {Pick<Parameters<typeof feed>[0], 'lanes' | 'grab' | 'signal'>} Context */

/**
 * Les instants où se prennent les réglages : `SETTINGS_MS` depuis la calibration, avancés pour tenir
 * avant la fin de la vidéo.
 * @param {number[]} times @param {number} settingsMs @returns {number[]}
 */
export function settingsWindow(times, settingsMs) {
    const last = times[times.length - 1];
    const start = Math.max(times[0], Math.min(settingsMs, last - SETTINGS_MS));
    const from = times.findIndex((ms) => ms >= start);
    const to = times.findIndex((ms) => ms >= start + SETTINGS_MS);
    return times.slice(from, to < 0 ? undefined : to);
}

/** `count` instants répartis sur `times`, au pas entier. @param {number[]} times @param {number} count */
const spread = (times, count) => {
    const step = Math.max(Math.floor(times.length / count), 1);
    return times.filter((_, i) => i % step === 0).slice(0, count);
};

/** Les instants à lire, par morceaux de `chunkMs` de vidéo. @param {number[]} times @param {number} chunkMs */
function chunks(times, chunkMs) {
    /** @type {number[][]} */
    const parts = [];
    for (const ms of times) {
        const last = parts[parts.length - 1];
        if (last && ms < last[0] - (last[0] % chunkMs) + chunkMs) last.push(ms);
        else parts.push([ms]);
    }
    return parts;
}

/** @param {Context} context @param {number[]} window @param {(p: DiceProgress) => void} onProgress */
async function chooseRadius(context, window, onProgress) {
    const sample = spread(window, SAMPLES);
    /** Les cartes, par rayon puis par image. @type {Float32Array[][]} */
    const maps = RADII.map(() => []);
    let done = 0;
    await feed({
        ...context,
        times: sample,
        async handle(_ms, image, lane) {
            if (image) {
                const [message, transfer] = send(image);
                const own = await lane.ask({ kind: 'sample', ...message }, transfer);
                own.forEach((/** @type {Float32Array} */ map, /** @type {number} */ i) => maps[i].push(map));
            }
            onProgress({ stage: 'scale', done: ++done, total: sample.length });
        }
    });
    if (maps[0].length === 0) throw new BlackFrameError(sample[0], 'black');
    const backgrounds = maps.map(medianMap);
    maps.length = 0;
    const parts = await Promise.all(context.lanes.map((lane) => lane.ask({ kind: 'score', backgrounds })));
    const scores = RADII.map((_, i) => scoreRadius(parts.flatMap((part) => part[i])));
    return RADII[scores.indexOf(Math.max(...scores))];
}

/**
 * Le fond, médiane des cartes de `BACKGROUND_SAMPLES` images de la fenêtre des réglages.
 * @param {Context} context @param {number[]} window @param {number} radius @param {(p: DiceProgress) => void} onProgress
 * @returns {Promise<[number, Float32Array][]>}
 */
async function takeBackground(context, window, radius, onProgress) {
    const sample = spread(window, BACKGROUND_SAMPLES);
    /** @type {Float32Array[]} */
    const maps = [];
    let done = 0;
    await feed({
        ...context,
        times: sample,
        async handle(_ms, image, lane) {
            if (image) {
                const [message, transfer] = send(image);
                maps.push(await lane.ask({ kind: 'map', radius, ...message }, transfer));
            }
            onProgress({ stage: 'background', done: ++done, total: sample.length });
        }
    });
    if (maps.length === 0) throw new BlackFrameError(sample[0], 'black');
    return [[0, medianMap(maps)]];
}

/**
 * @param {Context} context @param {number[]} missing @param {number} radius
 * @param {[number, Float32Array][]} backgrounds
 * @param {{ store: DiceStore, ended: Set<number>, unreadable: Set<number>, thumbnails?: import('./restPass.js').ThumbnailStore }} out
 *   `ended` : les instants après la dernière image
 * @param {number} total
 * @param {number} done les instants déjà lus, pour la progression
 * @param {(p: DiceProgress) => void} onProgress
 */
async function readAll(context, missing, radius, backgrounds, out, total, done, onProgress) {
    const { store, ended, unreadable } = out;
    await Promise.all(context.lanes.map((lane) => lane.ask({ kind: 'prepare', radius, backgrounds })));
    const slice = backgrounds[0][0];
    /** @type {StoredReading[]} */
    let pending = [];
    /** @type {{ ms: number, thumbnail: Uint8Array }[]} */
    let seen = [];
    const flush = async () => {
        const batch = pending;
        const shown = seen;
        pending = [];
        seen = [];
        if (batch.length > 0) await store.put(batch);
        // The thumbnails only spare the rest pass some seeking: a full quota stops them, not the dice.
        if (shown.length > 0 && out.thumbnails)
            await out.thumbnails.put(shown).catch((/** @type {unknown} */ cause) => {
                logger.warn('vision: thumbnails are no longer kept:', cause);
                out.thumbnails = undefined;
            });
    };
    try {
        await feed({
            ...context,
            times: missing,
            async handle(ms, image, lane) {
                /** @type {DiceReading} */
                let reading = { peaks: new Float32Array(0), logp: new Float32Array(0) };
                if (image) {
                    const [message, transfer] = send(image);
                    const read = await lane.ask({ kind: 'read', slice, thumbnail: Boolean(out.thumbnails), ...message }, transfer);
                    reading = read;
                    if (read.thumbnail) seen.push({ ms, thumbnail: read.thumbnail });
                }
                if (!unreadable.has(ms)) pending.push({ ms, peaks: reading.peaks, logp: reading.logp, ended: !image && ended.has(ms) });
                onProgress({ stage: 'read', done: ++done, total });
                if (pending.length >= BATCH) await flush();
            }
        });
    } finally {
        await flush();
    }
}

/** @param {number} radius @param {StoredReading[]} readings @param {number | null} endMs @returns {DiceCache} */
function assemble(radius, readings, endMs) {
    const rows = readings.filter((r) => r.peaks.length > 0);
    const peaks = new Float32Array(rows.length * PEAKS * 3);
    const logp = new Float32Array(rows.length * PEAKS * CLASSES);
    rows.forEach((row, i) => {
        peaks.set(row.peaks, i * PEAKS * 3);
        logp.set(row.logp, i * PEAKS * CLASSES);
    });
    const black = readings.filter((r) => r.peaks.length === 0 && r.ms < (endMs ?? Infinity)).map((r) => r.ms);
    return { radius, ms: Int32Array.from(rows, (r) => r.ms), peaks, logp, black, endMs };
}
