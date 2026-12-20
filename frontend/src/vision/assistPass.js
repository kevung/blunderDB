/**
 * La passe du coup : ce que le plateau montre après un jet, image de repos par image de repos,
 * dans l'ordre de la vidéo. Elle ne décide de rien : le coup se choisit en Go, sur ses lectures.
 */

import { BlackFrameError } from './frameCapture.js';
import { chooseRest, restInstants, restThumbnail } from './geometry/index.js';

/**
 * @typedef {import('./pixels.js').Raster} Raster
 * @typedef {(ms: number, signal?: AbortSignal) => Promise<Raster>} Grab `frameCapture.js`
 * @typedef {{ points: Float32Array, bar: Float32Array, seen: Float32Array }} BoardReading
 */

/** Une image de repos par fenêtre : assez longue pour qu'une main qui passe y soit minoritaire. */
export const WINDOW_MS = 3000;
const STEP_MS = 500;
/** Les dés roulent encore et personne n'a touché un pion. */
const AFTER_ROLL_MS = 1000;
/** Au-delà, le jet suivant a été manqué ou la partie est arrêtée. */
const HORIZON_MS = 120000;
/** Images comparées au plus pour le repos d'avant le jet : une longue réflexion n'en demande pas plus. */
const KNOWN_FRAMES = 12;

/**
 * L'image la plus proche de la médiane des instants, parmi celles qui montrent quelque chose.
 * @param {Grab} grab @param {number[]} instants @param {AbortSignal} signal
 * @returns {Promise<{ ms: number, image: Raster | null, ended: boolean }>}
 */
async function restOf(grab, instants, signal) {
    /** @type {{ ms: number, image: Raster }[]} */
    const frames = [];
    let ended = false;
    for (const ms of instants) {
        try {
            frames.push({ ms, image: await grab(ms, signal) });
        } catch (err) {
            if (!(err instanceof BlackFrameError) || err.reason === 'unpainted') throw err;
            if (err.reason === 'ended') {
                ended = true;
                break;
            }
        }
    }
    const rest = chooseRest(frames.map(({ image }) => restThumbnail(image)));
    return rest ? { ...frames[rest.index], ended } : { ms: instants[0], image: null, ended };
}

/**
 * Le plateau au repos juste avant le jet, celui que le brouillon connaît.
 * @param {{ grab: Grab, previousEndMs: number | null, rollMs: number, signal: AbortSignal }} options
 */
export function restBeforeRoll({ grab, previousEndMs, rollMs, signal }) {
    return restOf(grab, restInstants(previousEndMs, rollMs).slice(-KNOWN_FRAMES), signal);
}

/**
 * Lit le plateau fenêtre après fenêtre depuis le jet. La capture d'une fenêtre recouvre la lecture
 * de la précédente ; `onReading` les reçoit une à une, dans l'ordre, et arrête la passe en rendant
 * vrai. Rejette si la vidéo ne se laisse pas lire, ou annulée.
 *
 * @param {object} options
 * @param {Grab} options.grab
 * @param {(image: Raster) => Promise<BoardReading | null>} options.read null quand le plateau n'est pas retrouvé
 * @param {number} options.rollMs
 * @param {number | null} options.nextRollMs le jet suivant, s'il est déjà au brouillon
 * @param {number} options.durationMs
 * @param {(reading: (BoardReading & { ms: number }) | null, readToMs: number) => Promise<boolean>} options.onReading
 *   `null` pour une fenêtre sans image ou sans plateau retrouvé ; `readToMs` : ce qui précède est lu
 * @param {AbortSignal} options.signal
 */
export async function readAfterRoll({ grab, read, rollMs, nextRollMs, durationMs, onReading, signal }) {
    const end = Math.min(nextRollMs ?? Infinity, rollMs + HORIZON_MS, durationMs);
    /** @type {Promise<boolean>} */
    let reading = Promise.resolve(false);
    let failed = false;
    const take = async (/** @type {number} */ ms, /** @type {Raster | null} */ image, /** @type {number} */ to) => {
        const board = image && (await read(image));
        signal.throwIfAborted();
        return onReading(board && { ...board, ms }, to);
    };
    try {
        for (let from = rollMs + AFTER_ROLL_MS; from < end && !failed; from += WINDOW_MS) {
            const to = Math.min(from + WINDOW_MS, end);
            const instants = [];
            for (let ms = from; ms < to; ms += STEP_MS) instants.push(Math.round(ms / 250) * 250);
            const rest = await restOf(grab, instants, signal);
            if (await reading) return;
            reading = take(rest.ms, rest.image, to);
            reading.catch(() => void (failed = true));
            if (rest.ended) break;
        }
    } finally {
        // Whatever stopped the capture, no reading outlives the pass.
        await reading.catch((err) => {
            if (failed) throw err;
        });
    }
}
