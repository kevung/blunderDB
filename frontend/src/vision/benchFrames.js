/**
 * Images de la webview pour le banc de fidélité, en PNG. Elles sont injectées dans la chaîne
 * Python inchangée pour mesurer l'écart de source (original lu par la webview contre réencodage
 * x264 lu par ffmpeg) ; c'est `frameCapture.js`, la capture des passes, qui les lit.
 */

import { BlackFrameError, createFrameCapture } from './frameCapture.js';

/**
 * Lit chaque instant de `times` (ms) et passe l'image à `write` en PNG base64 (sans préfixe
 * `data:`). Une image noire est écrite comme une autre ; les instants qui suivent la dernière image
 * de la vidéo n'en ont pas. La vidéo est mise en pause ; l'instant courant est rendu à la fin.
 * @param {object} options
 * @param {HTMLVideoElement} options.video
 * @param {readonly number[]} options.times
 * @param {(ms: number, base64Png: string) => Promise<void> | void} options.write
 * @param {number} [options.phaseMs]
 * @param {(done: number, total: number) => void} [options.onProgress]
 * @param {AbortSignal} [options.signal]
 * @param {(width: number, height: number) => HTMLCanvasElement} [options.createCanvas]
 * @returns {Promise<{ written: number, endMs: number | null }>} le nombre d'images écrites, et le premier
 *   instant demandé après la dernière image de la vidéo, null si elle en a jusqu'au bout
 */
export async function exportBenchFrames({ video, times, write, phaseMs, onProgress = () => {}, signal, createCanvas }) {
    const capture = createFrameCapture(video, { phaseMs, createCanvas });
    const back = video.currentTime;
    let written = 0;
    /** @type {number | null} */
    let endMs = null;
    try {
        for (const ms of times) {
            if (signal?.aborted) break;
            try {
                await capture.grab(ms);
            } catch (err) {
                const reason = err instanceof BlackFrameError ? err.reason : null;
                if (reason === 'ended') {
                    endMs = ms;
                    break;
                }
                if (reason !== 'black') throw err;
            }
            await write(ms, capture.canvas.toDataURL('image/png').slice('data:image/png;base64,'.length));
            written++;
            onProgress(written, times.length);
        }
    } finally {
        video.currentTime = back;
    }
    return { written, endMs };
}
