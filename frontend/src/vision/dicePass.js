/**
 * La passe des dés : toute la vidéo, une image tous les quarts de seconde, lue par plusieurs
 * Workers et gardée au fil de l'eau. Trois étapes, celles de la chaîne de la campagne : le rayon
 * (80 images réparties, notées à chaque échelle), le fond (une image sur quarante, médiane par
 * tranche de cinq minutes), puis chaque image.
 */

import { BlackFrameError } from './frameCapture.js';
import { CLASSES, DICE_MODELS, medianMap, PEAKS, RADII, scoreRadius } from './nets/dice.js';

/**
 * @typedef {import('./pixels.js').Raster} Raster
 * @typedef {import('./diceStore.js').DiceStore} DiceStore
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
const CHAIN_VERSION = 1;

const SAMPLES = 80;
const BACKGROUND_STEP = 40;
const SLICE_MS = 300000;
/** Une tranche plus courte emprunte le fond de la plus proche. */
const SLICE_MIN_MAPS = 10;
/** Images confiées d'avance à chaque Worker : de quoi l'occuper, sans empiler des images. */
const QUEUED = 2;
/** Lectures gardées en mémoire avant une écriture : ce qu'une coupure peut faire perdre. */
const BATCH = 40;

/** @returns {Worker} */
const spawn = () => new Worker(new URL('./diceWorker.js', import.meta.url), { type: 'module' });

/** Un cœur pour la page, un pour le décodage ; au-delà de quatre, c'est la capture qui limite. */
const defaultWorkers = () => Math.min(4, Math.max(1, (globalThis.navigator?.hardwareConcurrency ?? 4) - 2));

/** @param {Worker} worker */
function createLane(worker) {
    let next = 0;
    let load = 0;
    /** @type {Error | null} */
    let broken = null;
    /** @type {Map<number, { resolve: (value: any) => void, reject: (err: Error) => void }>} */
    const waiting = new Map();
    worker.onmessage = ({ data }) => {
        const request = waiting.get(data.id);
        waiting.delete(data.id);
        if (data.error === undefined) request?.resolve(data.result);
        else request?.reject(new Error(data.error));
    };
    const fail = (/** @type {Error} */ err) => {
        broken = err;
        for (const { reject } of waiting.values()) reject(err);
        waiting.clear();
    };
    worker.onerror = (e) => fail(new Error(`vision: dice worker: ${e.message || 'failed to start'}`));
    return {
        get load() {
            return load;
        },
        /** @param {object} message @param {Transferable[]} [transfer] @returns {Promise<any>} */
        async ask(message, transfer = []) {
            if (broken) throw broken;
            load++;
            try {
                return await new Promise((resolve, reject) => {
                    waiting.set(next, { resolve, reject });
                    worker.postMessage({ ...message, id: next++ }, transfer);
                });
            } finally {
                load--;
            }
        },
        close() {
            worker.terminate();
            fail(new Error('vision: dice worker closed'));
        }
    };
}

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
 * @returns {Promise<DiceCache>}
 */
export async function runDicePass({ capture, times, store, workers = defaultWorkers(), createWorker = spawn, onProgress = () => {}, signal }) {
    signal?.throwIfAborted();
    const signature = JSON.stringify([CHAIN_VERSION, DICE_MODELS, capture.width, capture.height, capture.phaseMs, times.length, times[times.length - 1]]);
    let head = await store.head();
    if (head?.signature !== signature) {
        await store.clear();
        head = { signature };
    }
    const read = new Set(await store.instants());
    const missing = times.filter((ms) => !read.has(ms));
    if (missing.length > 0) {
        /** @type {ReturnType<typeof createLane>[]} */
        const lanes = [];
        // A frame being computed is not worth waiting for: closing the lanes rejects it.
        const stop = () => lanes.forEach((lane) => lane.close());
        signal?.addEventListener('abort', stop, { once: true });
        const pass = head;
        const grab = (/** @type {number} */ ms) =>
            capture.grab(ms, signal).catch(async (err) => {
                // Kept before the readings it explains, which a resumed pass does not seek again.
                if (err instanceof BlackFrameError && err.reason === 'ended' && ms < (pass.endMs ?? Infinity)) {
                    pass.endMs = ms;
                    await store.putHead(pass);
                }
                throw err;
            });
        const context = { lanes, grab, signal };
        try {
            while (lanes.length < workers) lanes.push(createLane(createWorker()));
            if (head.radius === undefined) {
                head.radius = await chooseRadius(context, times, onProgress);
                await store.putHead(head);
            }
            if (!head.backgrounds) {
                head.backgrounds = await takeBackgrounds(context, times, head.radius, onProgress);
                await store.putHead(head);
            }
            await readAll(context, missing, head.radius, head.backgrounds, store, times.length, onProgress);
        } catch (err) {
            signal?.throwIfAborted();
            throw err;
        } finally {
            signal?.removeEventListener('abort', stop);
            stop();
        }
    }
    return assemble(head, await store.readings());
}

/** @typedef {Pick<Parameters<typeof feed>[0], 'lanes' | 'grab' | 'signal'>} Context */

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
 * @param {Context} context @param {number[]} times @param {number} radius
 * @param {(p: DiceProgress) => void} onProgress
 * @returns {Promise<[number, Float32Array][]>}
 */
async function takeBackgrounds(context, times, radius, onProgress) {
    const sample = times.filter((_, i) => i % BACKGROUND_STEP === 0);
    /** @type {Map<number, Float32Array[]>} */
    const slices = new Map();
    let done = 0;
    await feed({
        ...context,
        times: sample,
        async handle(ms, image, lane) {
            if (image) {
                const [message, transfer] = send(image);
                const map = await lane.ask({ kind: 'map', radius, ...message }, transfer);
                const slice = Math.floor(ms / SLICE_MS);
                slices.set(slice, [...(slices.get(slice) ?? []), map]);
            }
            onProgress({ stage: 'background', done: ++done, total: sample.length });
        }
    });
    const full = [...slices].filter(([, maps]) => maps.length >= SLICE_MIN_MAPS).sort(([a], [b]) => a - b);
    if (full.length > 0) return full.map(([slice, maps]) => [slice, medianMap(maps)]);
    const all = [...slices.values()].flat();
    if (all.length === 0) throw new BlackFrameError(sample[0], 'black');
    return [[0, medianMap(all)]];
}

/**
 * @param {Context} context @param {number[]} missing @param {number} radius
 * @param {[number, Float32Array][]} backgrounds @param {DiceStore} store @param {number} total
 * @param {(p: DiceProgress) => void} onProgress
 */
async function readAll(context, missing, radius, backgrounds, store, total, onProgress) {
    await Promise.all(context.lanes.map((lane) => lane.ask({ kind: 'prepare', radius, backgrounds })));
    const nearest = (/** @type {number} */ slice) => backgrounds.reduce((best, [k]) => (Math.abs(k - slice) < Math.abs(best - slice) ? k : best), backgrounds[0][0]);
    /** @type {import('./diceStore.js').StoredReading[]} */
    let pending = [];
    let done = total - missing.length;
    const flush = async () => {
        const batch = pending;
        pending = [];
        if (batch.length > 0) await store.put(batch);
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
                    reading = await lane.ask({ kind: 'read', slice: nearest(Math.floor(ms / SLICE_MS)), ...message }, transfer);
                }
                pending.push({ ms, peaks: reading.peaks, logp: reading.logp });
                onProgress({ stage: 'read', done: ++done, total });
                if (pending.length >= BATCH) await flush();
            }
        });
    } finally {
        await flush();
    }
}

/** @param {import('./diceStore.js').DicePassHead} head @param {import('./diceStore.js').StoredReading[]} readings @returns {DiceCache} */
function assemble({ radius, endMs = Infinity }, readings) {
    const rows = readings.filter((r) => r.peaks.length > 0);
    const peaks = new Float32Array(rows.length * PEAKS * 3);
    const logp = new Float32Array(rows.length * PEAKS * CLASSES);
    rows.forEach((row, i) => {
        peaks.set(row.peaks, i * PEAKS * 3);
        logp.set(row.logp, i * PEAKS * CLASSES);
    });
    const black = readings.filter((r) => r.peaks.length === 0 && r.ms < endMs).map((r) => r.ms);
    return { radius: /** @type {number} */ (radius), ms: Int32Array.from(rows, (r) => r.ms), peaks, logp, black, endMs: endMs === Infinity ? null : endMs };
}
