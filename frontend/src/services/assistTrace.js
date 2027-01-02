/**
 * assistTrace.js — la trace d'observations d'une vidéo, de bout en bout : les dés de toute la
 * vidéo, les événements que Go en tire, puis le plateau au repos avant chacun (ADR-0126). Une seule
 * fois par vidéo et par calibration : les passes gardent ce qu'elles ont lu, et la reprendre rend la
 * même trace sans relire. Annulée, elle rejette et ne laisse ni Worker ni `<video>`.
 *
 * La vidéo se lit dans l'ordre. Toutes les `CHUNK_MS` de vidéo lue, les événements sont tirés de ce
 * qui est lu, les repos des événements que la suite ne peut plus changer sont lus, et une trace
 * partielle part vers `onpartial`. Les premières, `PROVISIONAL_MS` de vidéo, sont lues avec des
 * réglages pris près de la calibration, pour proposer avant que les réglages de toute la vidéo soient
 * faits ; la lecture réglée sur toute la vidéo les remplace. La trace finale est celle d'une lecture
 * d'un seul tenant : les repos lus en route sont repris de leur magasin, ceux d'un événement qui a
 * changé sont relus.
 */

import { TranscriptionEvents } from '../../wailsjs/go/database/Database.js';
import { createFrameCapture, frameTimes } from '../vision/frameCapture.js';
import { hiddenVideo, videoSource } from '../vision/hiddenVideo.js';
import { createLane } from '../vision/lane.js';
import { openDiceStore } from '../vision/diceStore.js';
import { runDicePass } from '../vision/dicePass.js';
import { openRestStore, openThumbnailStore, runRestPass } from '../vision/restPass.js';
import { buildTrace } from '../vision/trace.js';
import { homeOnRight } from '../vision/geometry/index.js';
import { logger } from '../utils/logger.js';

/**
 * @typedef {{ stage: 'prepare' | 'dice' | 'events' | 'rests', part?: 'scale' | 'background' | 'read', done: number, total: number, durationMs: number }} TraceProgress
 * @typedef {{ diceMs: number, eventsMs: number, restsMs: number, partialMs: number, firstPartialMs: number | null, firstSettledPartialMs: number | null }} TraceTimings
 *   `partialMs` : ce que les traces partielles ont pris, compté aussi dans `diceMs` ; `firstPartialMs` :
 *   du début à la première trace partielle qui a des repos ; `firstSettledPartialMs` : à la première
 *   lue avec les réglages de toute la vidéo
 * @typedef {{ trace: import('../vision/trace.js').Trace, readToMs: number, provisional: boolean }} PartialTrace
 *   `provisional` : lue avec les réglages de la calibration, pas encore ceux de toute la vidéo
 */

/** La lecture rend une trace provisoire toutes les `CHUNK_MS` de vidéo lue. */
export const CHUNK_MS = 60000;
/** Le début de la vidéo lu avec les réglages de la calibration, le temps que se fassent ceux de toute la vidéo. */
export const PROVISIONAL_MS = 2 * CHUNK_MS;
/** Un événement qui finit à moins de `SETTLED_MS` de ce qui est lu peut encore changer : son repos attend. */
export const SETTLED_MS = 20000;

/** Le plateau de la calibration n'a pas de pion du joueur 1 là où l'utilisateur a cliqué. */
export class CalibrationColorError extends Error {
    constructor() {
        super('vision: no player 1 checker at the calibration click');
        this.name = 'CalibrationColorError';
    }
}

/**
 * Ce qu'une trace provisoire rencontre et que la trace réglée rencontrera aussi : la couleur du clic de calibration,
 * le quota du stockage.
 * @param {unknown} cause
 */
const failsWholeTrace = (cause) => cause instanceof CalibrationColorError || (cause instanceof DOMException && cause.name === 'QuotaExceededError');

/** The Match's interval holds no instant of the media: nothing to read. */
export class IntervalOutsideVideoError extends Error {
    constructor() {
        super('vision: the match interval lies outside the video');
        this.name = 'IntervalOutsideVideoError';
    }
}

/** @returns {Worker} */
const spawnChecker = () => new Worker(new URL('../vision/checkerWorker.js', import.meta.url), { type: 'module' });

/**
 * @param {object} options
 * @param {string} options.src l'URL que lit le lecteur du panneau
 * @param {string} options.key ce à quoi les passes rattachent ce qu'elles gardent : le brouillon et sa vidéo
 * @param {{ corners: [number, number][], player1: { at: [number, number], ms: number } }} options.calibration
 * @param {import('../utils/videoBounds.js').VideoBounds} [options.interval] le match dans la vidéo : les images
 *   hors de l'intervalle ne sont pas lues
 * @param {(progress: TraceProgress) => void} [options.onprogress]
 * @param {(partial: PartialTrace) => void} [options.onpartial] chaque trace provisoire, dans l'ordre
 * @param {AbortSignal} [options.signal]
 * @param {any} [options.deps] ce que les tests remplacent
 * @returns {Promise<{ trace: import('../vision/trace.js').Trace, timings: TraceTimings }>}
 */
export async function computeTrace({ src, key, calibration, interval, onprogress = () => {}, onpartial, signal, deps = {} }) {
    const {
        createVideo = hiddenVideo,
        createWorker = spawnChecker,
        createCapture = createFrameCapture,
        openDice = openDiceStore,
        openRests = openRestStore,
        openThumbnails = openThumbnailStore,
        dicePass = runDicePass,
        restPass = runRestPass,
        events = (/** @type {string} */ trace) => TranscriptionEvents(trace),
        now = () => performance.now()
    } = deps;
    const { corners, player1 } = calibration;
    signal?.throwIfAborted();
    const source = videoSource(src, createVideo);
    let lane = /** @type {ReturnType<typeof createLane> | null} */ (null);
    /** @type {{ close: () => void }[]} */
    const stores = [];
    /** @type {import('../vision/restPass.js').ThumbnailStore | undefined} */
    let thumbnails;
    try {
        const video = await source.open(signal);
        const capture = createCapture(video, {
            renew: (/** @type {unknown} */ cause, /** @type {AbortSignal | undefined} */ s) => {
                logger.warn('the video of the assistant is opened again:', cause);
                return source.reopen(s);
            }
        });
        const duration = video.duration;
        const durationMs = duration * 1000;
        const timings = { diceMs: 0, eventsMs: 0, restsMs: 0, partialMs: 0, firstPartialMs: /** @type {number | null} */ (null), firstSettledPartialMs: /** @type {number | null} */ (null) };
        const start = now();

        /** @type {ReturnType<typeof createLane> | null} */
        let own = null;
        const ask = (/** @type {any} */ image, /** @type {object} */ message) =>
            /** @type {ReturnType<typeof createLane>} */ (own).ask({ ...message, image: { data: image.data, width: image.width, height: image.height } }, [image.data.buffer]);
        /** @type {{ homeRight: boolean, player1Light: boolean } | null} */
        let view = null;
        const viewOf = async () => {
            if (view) return view;
            own ??= lane = createLane(createWorker());
            try {
                const color = await ask(await capture.grab(player1.ms, signal), { kind: 'calibrate', corners, at: player1.at });
                signal?.throwIfAborted();
                if (color === null) throw new CalibrationColorError();
                return (view = { homeRight: homeOnRight(corners), player1Light: color === 1 });
            } catch (cause) {
                // A worker left behind by a failed calibration is never asked again: the next call starts its own.
                own?.close();
                own = lane = null;
                throw cause;
            }
        };
        /** @type {import('../vision/restPass.js').RestStore | null} */
        let restStore = null;
        const restsOf = async (/** @type {{ t0: number, t1: number }[]} */ found, /** @type {(p: any) => void} */ onProgress) => {
            if (!restStore) stores.push((restStore = await openRests(key)));
            const worker = /** @type {ReturnType<typeof createLane>} */ (own);
            return restPass({
                capture,
                events: found.map((e) => ({ t0: e.t0, t1: e.t1 })),
                corners,
                calibrationMs: player1.ms,
                read: (/** @type {any} */ image) => ask(image, { kind: 'board' }),
                comparer: {
                    add: (/** @type {any} */ image) => ask(image, { kind: 'thumbnail' }),
                    addThumbnail: (/** @type {Uint8Array} */ thumbnail) => worker.ask({ kind: 'thumbnail', thumbnail }, [thumbnail.buffer]),
                    choose: () => worker.ask({ kind: 'choose' })
                },
                store: restStore,
                thumbnails,
                signal,
                onProgress
            });
        };
        /** @param {import('../vision/dicePass.js').DiceCache} prefix @param {number} readToMs @param {boolean} provisional */
        const partial = async (prefix, readToMs, provisional) => {
            const t = now();
            const found = await events(JSON.stringify(buildTrace({ durationMs: readToMs + 1, dice: prefix })));
            signal?.throwIfAborted();
            const settled = found.filter((/** @type {any} */ e) => e.t1 + SETTLED_MS <= readToMs);
            if (settled.length > 0) {
                const view = await viewOf();
                const rests = await restsOf(settled, () => {});
                const trace = buildTrace({ durationMs: readToMs + 1, dice: prefix, view, rests });
                timings.firstPartialMs ??= now() - start;
                if (!provisional) timings.firstSettledPartialMs ??= now() - start;
                onpartial?.({ trace, readToMs, provisional });
            }
            timings.partialMs += now() - t;
        };

        let t = now();
        const diceStore = await openDice(key);
        stores.push(diceStore);
        // The rest pass compares the frames the dice pass read by their thumbnails, without seeking them again.
        const from = interval?.startMs ?? -Infinity;
        const to = interval?.endMs ?? Infinity;
        const times = frameTimes(duration).filter((ms) => ms >= from && ms <= to);
        if (times.length === 0) throw new IntervalOutsideVideoError();
        thumbnails = await openThumbnails(key, capture, times);
        const dice = await dicePass({
            capture,
            times,
            store: diceStore,
            thumbnails,
            settingsMs: player1.ms,
            chunkMs: onpartial ? CHUNK_MS : Infinity,
            provisionalMs: onpartial ? PROVISIONAL_MS : 0,
            onRead: onpartial ? partial : undefined,
            lasting: failsWholeTrace,
            signal,
            onProgress: (/** @type {any} */ p) => onprogress({ stage: 'dice', part: p.stage, done: p.done, total: p.total, durationMs })
        });
        timings.diceMs = now() - t;

        t = now();
        onprogress({ stage: 'events', done: 0, total: 1, durationMs });
        const found = await events(JSON.stringify(buildTrace({ durationMs, dice })));
        signal?.throwIfAborted();
        timings.eventsMs = now() - t;

        const seen = await viewOf();
        t = now();
        const rests = await restsOf(found, (/** @type {any} */ p) => onprogress({ stage: 'rests', ...p, durationMs }));
        timings.restsMs = now() - t;
        return { trace: buildTrace({ durationMs, dice, view: seen, rests }), timings };
    } finally {
        lane?.close();
        // The thumbnails serve this computation only, finished, stopped or failed: read rests stay in their store, and
        // another calibration takes the frames again. Not awaited, so a failing clear cannot cost the trace; the database
        // closes once the clear is committed.
        if (thumbnails) {
            const unclear = (/** @type {unknown} */ cause) => logger.warn('vision: thumbnails not cleared:', cause);
            try {
                thumbnails.clear().catch(unclear);
            } catch (cause) {
                unclear(cause);
            }
            thumbnails.close();
        }
        stores.forEach((s) => s.close());
        source.close();
    }
}
