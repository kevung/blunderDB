// A `<video>` stand-in for the bench frame export: a seek fires `seeked` on the next tick (or
// `error` at `failAt`), and the canvas encodes the instant it was drawn at, so a test reads which
// frame was written.
import { vi } from 'vitest';

/**
 * @param {{ width: number, height: number, duration: number, currentTime?: number, failAt?: number }} o
 */
export function fakeBenchVideo({ width, height, duration, currentTime = 0, failAt = NaN }) {
    const target = new EventTarget();
    let t = currentTime;
    const video = Object.assign(target, {
        videoWidth: width,
        videoHeight: height,
        duration,
        currentSrc: 'file:///v.mp4',
        paused: false,
        /** @type {number[]} */
        seeks: [],
        pause() {
            video.paused = true;
        }
    });
    // Object.assign would copy the accessor's value, not the accessor.
    Object.defineProperty(video, 'currentTime', {
        get: () => t,
        set: (/** @type {number} */ v) => {
            t = v;
            video.seeks.push(Math.round(v * 1000) / 1000);
            const fail = Math.abs(v - failAt) < 1e-9;
            setTimeout(() => target.dispatchEvent(new Event(fail ? 'error' : 'seeked')), 0);
        }
    });
    return /** @type {HTMLVideoElement & { seeks: number[] }} */ (/** @type {unknown} */ (video));
}

export function recordingCanvas() {
    /** @type {{ drawn: number }} */
    const state = { drawn: NaN };
    const ctx = {
        imageSmoothingEnabled: false,
        imageSmoothingQuality: 'low',
        drawImage: vi.fn((/** @type {any} */ video) => {
            state.drawn = video.currentTime;
        })
    };
    const rec = {
        ctx,
        size: { width: 0, height: 0 },
        /** @param {number} width @param {number} height */
        create(width, height) {
            rec.size = { width, height };
            return /** @type {HTMLCanvasElement} */ (
                /** @type {unknown} */ ({ width, height, getContext: () => ctx, toDataURL: () => `data:image/png;base64,PNG@${Math.round(state.drawn * 1000) / 1000}` })
            );
        }
    };
    return rec;
}
