/**
 * moveAssistant.js — le coup d'un jet saisi, lu sur la vidéo (ADR-0126, tranche P2). Une passe à la
 * fois, sur un `<video>` à elle ; un jet plus récent ou une frappe l'annule, et rien de ce qu'elle
 * avait en route n'arrive plus. Elle ne touche pas au brouillon : le panneau reçoit le verdict et le
 * moteur le coup, par un geste ordinaire.
 */

import { createFrameCapture } from '../vision/frameCapture.js';
import { createLane } from '../vision/lane.js';
import { readAfterRoll, restBeforeRoll } from '../vision/assistPass.js';
import { homeOnRight } from '../vision/geometry/index.js';
import { logger } from '../utils/logger.js';

/**
 * @typedef {{ steps: { from: number, to: number }[] | null, state: 'sure' | 'check', reason?: string, ms: number, answered: boolean }} Verdict
 * @typedef {{ key: string, position: any, rollMs: number, previousEndMs: number | null, nextRollMs: number | null }} Roll
 *   `key` : ce à quoi le verdict se rattache ; `position` : avant le jet, dés et camp au trait posés
 * @typedef {'color' | 'orientation' | 'draft' | 'unreadable'} Problem
 * @typedef {{ key: string, reading: boolean, verdict: Verdict | null, readToMs: number, problem?: Problem }} MoveReading
 */

const METADATA_TIMEOUT_MS = 15000;

/** @returns {Worker} */
const spawn = () => new Worker(new URL('../vision/checkerWorker.js', import.meta.url), { type: 'module' });

/**
 * Le `<video>` de la passe. WebKitGTK ne peint que ce qui est dans la fenêtre et n'est pas en
 * `display: none` : il y est, transparent à la souris et invisible.
 * @param {string} src @returns {HTMLVideoElement}
 */
function hiddenVideo(src) {
    const video = document.createElement('video');
    video.crossOrigin = 'anonymous';
    video.muted = true;
    video.preload = 'auto';
    video.tabIndex = -1;
    video.setAttribute('aria-hidden', 'true');
    video.dataset.testid = 'assist-video';
    video.style.cssText = 'position:fixed;left:0;bottom:0;width:160px;height:90px;visibility:hidden;pointer-events:none;z-index:-1';
    video.src = src;
    document.body.appendChild(video);
    return video;
}

/** @param {HTMLVideoElement} video @returns {Promise<void>} */
function metadata(video) {
    if (video.videoWidth > 0) return Promise.resolve();
    return new Promise((resolve, reject) => {
        const timer = setTimeout(() => reject(new Error('vision: the video does not load')), METADATA_TIMEOUT_MS);
        video.addEventListener('loadedmetadata', () => (clearTimeout(timer), resolve()), { once: true });
        video.addEventListener('error', () => (clearTimeout(timer), reject(new Error('vision: the video does not load'))), { once: true });
    });
}

const rounded = (/** @type {Float32Array} */ values) => Array.from(values, (v) => Math.round(v * 1e4) / 1e4);

/** @param {{ points: Float32Array, bar: Float32Array, seen: Float32Array }} r @param {number} ms */
const payload = (r, ms) => ({ ms, points: rounded(r.points), bar: rounded(r.bar), seen: rounded(r.seen) });
const notFound = (/** @type {number} */ ms) => ({ ms, points: [], bar: [], seen: [], notFound: true });

/**
 * @param {object} options
 * @param {string} options.src l'URL que lit le lecteur du panneau
 * @param {{ corners: [number, number][], player1: { at: [number, number], ms: number } }} options.calibration
 * @param {(request: any) => Promise<any>} options.decide `ReadTranscribedPlay`
 * @param {(reading: MoveReading) => void} options.onreading
 * @param {(src: string) => HTMLVideoElement} [options.createVideo]
 * @param {() => Worker} [options.createWorker]
 * @param {typeof createFrameCapture} [options.createCapture]
 */
export function createMoveAssistant({ src, calibration, decide, onreading, createVideo = hiddenVideo, createWorker = spawn, createCapture = createFrameCapture }) {
    const { corners, player1 } = calibration;
    const homeRight = homeOnRight(corners);
    /** Ouverts à la première passe, partagés par les suivantes ; un échec se retente. @type {ReturnType<typeof open> | null} */
    let opening = null;
    /** @type {(() => void) | null} */
    let close = null;
    /** @type {{ homeRight: boolean, player1Bottom: boolean, player1Light: boolean } | null} */
    let view = null;
    /** Le plateau a déjà été reconnu avec cette calibration : s'il ne l'est plus, le brouillon s'écarte. */
    let recognised = false;
    /** @type {boolean | null} */
    let light = null;
    /** @type {AbortController | null} */
    let running = null;
    let disposed = false;

    async function open() {
        const video = createVideo(src);
        const lane = createLane(createWorker());
        close = () => {
            close = null;
            opening = null;
            // The next Worker has to be shown the calibration picture again.
            light = null;
            lane.close();
            discard(video);
        };
        try {
            await metadata(video);
            return { video, lane, capture: createCapture(video) };
        } catch (err) {
            close?.();
            throw err;
        }
    }

    /** @param {HTMLVideoElement} video */
    function discard(video) {
        video.removeAttribute('src');
        video.load();
        video.remove();
    }

    /** @param {Roll} roll @param {AbortSignal} signal */
    async function pass(roll, signal) {
        const tell = (/** @type {Partial<MoveReading>} */ r) => {
            if (!signal.aborted) onreading({ key: roll.key, reading: false, verdict: null, readToMs: roll.rollMs, ...r });
        };
        tell({ reading: true });
        const { video, lane, capture } = await (opening ??= open());
        signal.throwIfAborted();
        const grab = capture.grab;
        const ask = (/** @type {any} */ image, /** @type {object} */ message) => lane.ask({ ...message, image: { data: image.data, width: image.width, height: image.height } }, [image.data.buffer]);
        const board = (/** @type {any} */ image) => ask(image, { kind: 'board' });

        if (light === null) {
            const color = await ask(await grab(player1.ms, signal), { kind: 'calibrate', corners, at: player1.at });
            signal.throwIfAborted();
            if (color === null) return tell({ problem: 'color' });
            light = color === 1;
        }
        if (!view) {
            const rest = await restBeforeRoll({ grab, previousEndMs: roll.previousEndMs, rollMs: roll.rollMs, signal });
            if (!rest.image) return tell({ problem: 'unreadable' });
            const before = await board(rest.image);
            signal.throwIfAborted();
            if (!before) return tell({ problem: 'unreadable' });
            const known = payload(before, rest.ms);
            const answer = await decide({ position: roll.position, view: { homeRight, player1Bottom: true, player1Light: light }, known, readings: [] });
            signal.throwIfAborted();
            if (!answer.oriented) return tell({ problem: recognised ? 'draft' : 'orientation' });
            recognised = true;
            view = answer.view;
        }
        /** @type {object[]} */
        const readings = [];
        /** @type {Verdict | null} */
        let verdict = null;
        let readToMs = roll.rollMs;
        await readAfterRoll({
            grab,
            read: board,
            rollMs: roll.rollMs,
            nextRollMs: roll.nextRollMs,
            durationMs: video.duration * 1000,
            signal,
            async onReading(reading, to) {
                readToMs = to;
                // Before the first board found, there is no play for an unread picture to cast doubt on.
                if (reading || readings.length > 0) {
                    readings.push(reading ? payload(reading, reading.ms) : notFound(to));
                    const answer = await decide({ position: roll.position, view, readings: [...readings] });
                    signal.throwIfAborted();
                    verdict = answer.verdict;
                }
                tell({ reading: true, verdict, readToMs });
                return verdict?.answered === true;
            }
        });
        signal.throwIfAborted();
        const last = /** @type {Verdict | null} */ (verdict);
        // Nothing the picture shows is a play of this roll: the board may have been turned round, so the next
        // roll checks the board again.
        if (!last?.steps?.length) view = null;
        tell(readings.length > 0 ? { verdict: last, readToMs } : { problem: 'unreadable' });
    }

    function cancel() {
        running?.abort(new DOMException('cancelled', 'AbortError'));
        running = null;
    }

    return {
        /** @param {Roll} roll */
        start(roll) {
            cancel();
            if (disposed) return;
            const own = new AbortController();
            running = own;
            pass(roll, own.signal).catch((err) => {
                if (own.signal.aborted) return;
                logger.warn('reading the play on the video:', err);
                onreading({ key: roll.key, reading: false, verdict: null, readToMs: roll.rollMs, problem: 'unreadable' });
            });
        },
        cancel,
        dispose() {
            disposed = true;
            cancel();
            close?.();
        }
    };
}
