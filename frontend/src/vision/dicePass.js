/**
 * La passe des dés : toute la vidéo, une image tous les quarts de seconde, lue par plusieurs
 * Workers et gardée au fil de l'eau. Trois étapes, celles de la chaîne de la campagne : le rayon
 * (80 images réparties, notées à chaque échelle), le fond (une image sur quarante, médiane par
 * tranche de cinq minutes), puis chaque image.
 *
 * Ces réglages demandent toute la vidéo. Pour proposer tôt, une lecture provisoire peut la précéder :
 * rayon et fond pris dans les deux minutes qui suivent la calibration, puis le début de la vidéo lu
 * avec eux. Ses lectures ne sont pas gardées ; la lecture réglée sur toute la vidéo les remplace, et
 * c'est elle seule qui fait le cache.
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
 * @typedef {{ stage: 'scale' | 'background' | 'read', done: number, total: number, provisional?: boolean }} DiceProgress
 *   `provisional` : la lecture provisoire, que la lecture réglée sur toute la vidéo reprend ensuite
 */

/** À augmenter quand le calcul change à poids égaux : les caches d'avant sont refaits. */
const CHAIN_VERSION = 1;

const SAMPLES = 80;
const BACKGROUND_STEP = 40;
const SLICE_MS = 300000;
/** Une tranche plus courte emprunte le fond de la plus proche. */
const SLICE_MIN_MAPS = 10;
const BACKGROUND_SAMPLES = 30;
/** Les réglages provisoires se prennent là : assez pour des médianes stables, assez peu pour lire tôt. */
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
 * @param {number} [options.settingsMs] l'image de la calibration : les réglages provisoires se prennent à partir d'elle
 * @param {number} [options.provisionalMs] la vidéo lue d'abord avec les réglages provisoires, depuis son début
 * @param {number} [options.chunkMs] la lecture rend la main à `onRead` toutes les `chunkMs` de vidéo lue
 * @param {(prefix: DiceCache, readToMs: number, provisional: boolean) => Promise<void>} [options.onRead] les dés lus
 *   jusqu'à `readToMs` compris, dans l'ordre ; la lecture attend sa fin pour reprendre. L'erreur d'une trace
 *   provisoire ne coûte qu'elle : la lecture continue ; celle d'une trace réglée arrête la passe. Les préfixes réglés
 *   sur toute la vidéo ne partent qu'au-delà du dernier provisoire
 * @param {(cause: unknown) => boolean} [options.lasting] dit d'une erreur de trace provisoire que la trace réglée la
 *   rencontrera aussi : elle arrête la passe tout de suite plutôt qu'au bout de la lecture
 * @returns {Promise<DiceCache>}
 */
export async function runDicePass({
    capture,
    times,
    store,
    workers = defaultWorkers(),
    createWorker = spawn,
    onProgress = () => {},
    signal,
    thumbnails,
    settingsMs = 0,
    provisionalMs = 0,
    chunkMs = Infinity,
    onRead,
    lasting = () => false
}) {
    signal?.throwIfAborted();
    const signature = JSON.stringify([CHAIN_VERSION, DICE_MODELS, capture.width, capture.height, capture.phaseMs, times.length, times[times.length - 1]]);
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
            const out = { store, ended, unreadable, thumbnails };
            let reached = -Infinity;
            /** What `onRead` failed with and the pass must end on, past the catch of the provisional reading. */
            let stopping = /** @type {unknown} */ (undefined);
            // What is proposed early never costs the readings that make the cache: a failure there is told and
            // passed over, the whole trace still comes, unless it would fail the same way.
            const handOver = async (/** @type {DiceCache} */ prefix, /** @type {number} */ to, /** @type {boolean} */ provisional) => {
                try {
                    await onRead?.(prefix, to, provisional);
                } catch (cause) {
                    signal?.throwIfAborted();
                    if (!provisional || lasting(cause)) throw (stopping = cause);
                    logger.warn('vision: a provisional trace failed, the reading goes on:', cause);
                }
            };
            if (onRead && provisionalMs > 0 && !head.backgrounds) {
                const early = times.filter((ms) => ms < times[0] + provisionalMs);
                try {
                    reached = await readProvisional(context, { times, early, settingsMs, chunkMs, out, onProgress, onRead: handOver });
                } catch (cause) {
                    signal?.throwIfAborted();
                    if (cause === stopping) throw cause;
                    logger.warn('vision: the provisional reading failed, the video is read as a whole:', cause);
                }
                signal?.throwIfAborted();
                // What the provisional grabs found holds for them only: the pass proper grabs again.
                ended.clear();
                unreadable.clear();
            }
            if (head.radius === undefined) {
                head.radius = await chooseRadius(context, times, onProgress);
                await store.putHead(head);
            }
            if (!head.backgrounds) {
                head.backgrounds = await takeBackgrounds(context, times, head, store, onProgress);
                delete head.slices;
                await store.putHead(head);
            }
            // The second round seeks again what an earlier pass took for past the last picture, when
            // this one found a picture further on. Still contradicted, an instant stays unread.
            for (let round = 0; round < 2 && unread.length > 0; round++) {
                for (const part of chunks(unread, round === 0 && onRead ? chunkMs : Infinity)) {
                    const done = times.length - unread.length + unread.indexOf(part[0]);
                    await readAll(context, part, head.radius, head.backgrounds, out, times.length, done, onProgress);
                    const to = part[part.length - 1];
                    if (round > 0 || !onRead || to < reached) continue;
                    const seen = review(head, await store.readings(), times);
                    await handOver(prefixOf(head.radius, seen, to), to, false);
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

/** Les lignes lues jusqu'à `to` compris. @param {number} radius @param {ReturnType<typeof review>} seen @param {number} to */
const prefixOf = (radius, seen, to) =>
    assemble(
        radius,
        seen.rows.filter((r) => r.ms <= to),
        seen.endMs !== null && seen.endMs <= to ? seen.endMs : null
    );

/** @typedef {Pick<Parameters<typeof feed>[0], 'lanes' | 'grab' | 'signal'>} Context */

/**
 * Les instants où se prennent les réglages provisoires : `SETTINGS_MS` depuis la calibration, avancés
 * pour tenir avant la fin de la vidéo.
 * @param {number[]} times @param {number} settingsMs @returns {number[]}
 */
export function settingsWindow(times, settingsMs) {
    const last = times[times.length - 1];
    const start = Math.max(times[0], Math.min(settingsMs, last - SETTINGS_MS));
    const from = times.findIndex((ms) => ms >= start);
    const to = times.findIndex((ms) => ms >= start + SETTINGS_MS);
    return times.slice(from, to < 0 ? undefined : to);
}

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

/**
 * Lit `early` avec le rayon et le fond de la fenêtre des réglages, et rend chaque morceau lu à `onRead`.
 * Rien n'est gardé : ces lectures ne valent que jusqu'à celles réglées sur toute la vidéo.
 * @param {Context} context
 * @param {{ times: number[], early: number[], settingsMs: number, chunkMs: number, out: { ended: Set<number>, unreadable: Set<number>, thumbnails?: import('./restPass.js').ThumbnailStore },
 *   onProgress: (p: DiceProgress) => void, onRead: (prefix: DiceCache, readToMs: number, provisional: boolean) => Promise<void> }} options
 * @returns {Promise<number>} le dernier instant rendu
 */
async function readProvisional(context, { times, early, settingsMs, chunkMs, out, onProgress, onRead }) {
    const window = settingsWindow(times, settingsMs);
    const quiet = () => {};
    const radius = await chooseRadius(context, window, quiet);
    const backgrounds = await takeBackground(context, window, radius);
    /** @type {StoredReading[]} */
    const readings = [];
    // The Workers answer in any order; a store hands its readings back by instant, and so does this one.
    const put = async (/** @type {StoredReading[]} */ batch) => {
        readings.push(...batch);
        readings.sort((a, b) => a.ms - b.ms);
    };
    const memory = /** @type {DiceStore} */ (/** @type {unknown} */ ({ put }));
    let reached = -Infinity;
    for (const part of chunks(early, chunkMs)) {
        await readAll(context, part, radius, backgrounds, { ...out, store: memory }, early.length, early.indexOf(part[0]), (p) => onProgress({ ...p, provisional: true }));
        reached = part[part.length - 1];
        await onRead(prefixOf(radius, review({ signature: '' }, readings, times), reached), reached, true);
        context.signal?.throwIfAborted();
    }
    return reached;
}

/**
 * Le fond provisoire, médiane des cartes de `BACKGROUND_SAMPLES` images de la fenêtre des réglages.
 * @param {Context} context @param {number[]} window @param {number} radius
 * @returns {Promise<[number, Float32Array][]>}
 */
async function takeBackground(context, window, radius) {
    const step = Math.max(Math.floor(window.length / BACKGROUND_SAMPLES), 1);
    const sample = window.filter((_, i) => i % step === 0).slice(0, BACKGROUND_SAMPLES);
    /** @type {Float32Array[]} */
    const maps = [];
    await feed({
        ...context,
        times: sample,
        async handle(_ms, image, lane) {
            if (!image) return;
            const [message, transfer] = send(image);
            maps.push(await lane.ask({ kind: 'map', radius, ...message }, transfer));
        }
    });
    if (maps.length === 0) throw new BlackFrameError(sample[0], 'black');
    return [[0, medianMap(maps)]];
}

/** @param {Context} context @param {number[]} times @param {(p: DiceProgress) => void} onProgress */
async function chooseRadius(context, times, onProgress) {
    const step = Math.max(Math.floor(times.length / SAMPLES), 1);
    const sample = times.filter((_, i) => i % step === 0).slice(0, SAMPLES);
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
 * Le fond de chaque tranche ; celui d'une tranche finie est gardé aussitôt, et n'est plus à refaire.
 * @param {Context} context @param {number[]} times @param {import('./diceStore.js').DicePassHead} head
 * @param {DiceStore} store @param {(p: DiceProgress) => void} onProgress
 * @returns {Promise<[number, Float32Array][]>}
 */
async function takeBackgrounds(context, times, head, store, onProgress) {
    const { radius } = head;
    const sliceOf = (/** @type {number} */ ms) => Math.floor(ms / SLICE_MS);
    const kept = new Map(head.slices);
    const all = times.filter((_, i) => i % BACKGROUND_STEP === 0);
    const sample = all.filter((ms) => !kept.has(sliceOf(ms)));
    /** Images encore attendues, par tranche. @type {Map<number, number>} */
    const awaited = new Map();
    for (const ms of sample) awaited.set(sliceOf(ms), (awaited.get(sliceOf(ms)) ?? 0) + 1);
    /** @type {Map<number, Float32Array[]>} */
    const slices = new Map();
    let done = all.length - sample.length;
    await feed({
        ...context,
        times: sample,
        async handle(ms, image, lane) {
            const slice = sliceOf(ms);
            if (image) {
                const [message, transfer] = send(image);
                const map = await lane.ask({ kind: 'map', radius, ...message }, transfer);
                slices.set(slice, [...(slices.get(slice) ?? []), map]);
            }
            const left = /** @type {number} */ (awaited.get(slice)) - 1;
            awaited.set(slice, left);
            const maps = slices.get(slice) ?? [];
            if (left === 0 && maps.length >= SLICE_MIN_MAPS) {
                kept.set(slice, medianMap(maps));
                slices.delete(slice);
                head.slices = [...kept];
                await store.putHead(head);
            }
            onProgress({ stage: 'background', done: ++done, total: all.length });
        }
    });
    if (kept.size > 0) return [...kept].sort(([a], [b]) => a - b);
    const maps = [...slices.values()].flat();
    if (maps.length === 0) throw new BlackFrameError(all[0], 'black');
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
    const nearest = (/** @type {number} */ slice) => backgrounds.reduce((best, [k]) => (Math.abs(k - slice) < Math.abs(best - slice) ? k : best), backgrounds[0][0]);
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
                    const read = await lane.ask({ kind: 'read', slice: nearest(Math.floor(ms / SLICE_MS)), thumbnail: Boolean(out.thumbnails), ...message }, transfer);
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
