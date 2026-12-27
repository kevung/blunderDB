/**
 * checkerColor.js — la couleur du pion du joueur 1 que vient de désigner une calibration, lue comme
 * l'assistant la lira : même image, même réseau, donc même réponse. Sur un `<video>` et un Worker à
 * elle, fermés dès la réponse.
 */

import { createFrameCapture } from '../vision/frameCapture.js';
import { discardVideo, hiddenVideo, metadata } from '../vision/hiddenVideo.js';
import { createLane } from '../vision/lane.js';

const spawn = () => new Worker(new URL('../vision/checkerWorker.js', import.meta.url), { type: 'module' });

/**
 * @param {object} options
 * @param {string} options.src
 * @param {[number, number][]} options.corners
 * @param {{ at: [number, number], ms: number }} options.player1
 * @param {AbortSignal} [options.signal]
 * @param {(src: string) => HTMLVideoElement} [options.createVideo]
 * @param {() => Worker} [options.createWorker]
 * @param {typeof createFrameCapture} [options.createCapture]
 * @returns {Promise<'light' | 'dark' | null>} null sans pion à cet endroit
 */
export async function readCheckerColor({ src, corners, player1, signal, createVideo = hiddenVideo, createWorker = spawn, createCapture = createFrameCapture }) {
    const video = createVideo(src);
    /** @type {ReturnType<typeof createLane> | null} */
    let lane = null;
    try {
        await metadata(video, signal);
        const { data, width, height } = await createCapture(video).grab(player1.ms, signal);
        signal?.throwIfAborted();
        const asked = createLane(createWorker());
        lane = asked;
        signal?.addEventListener('abort', () => asked.close(), { once: true });
        const color = await asked.ask({ kind: 'calibrate', corners, at: player1.at, image: { data, width, height } }, [data.buffer]);
        signal?.throwIfAborted();
        return color === null ? null : color === 1 ? 'light' : 'dark';
    } finally {
        lane?.close();
        discardVideo(video);
    }
}
