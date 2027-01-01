// A `<video>` stand-in for the frame readers. A seek empties the display, fires `seeked` on the
// next tick (or `error` at `failAt`) and then presents the frame; a seek begun during another one
// is served after it, and the first `seeked` arrives with the display already emptied, as
// WebKitGTK does. The canvas keeps the instant it was drawn at, so a test reads which frame it got.
import { vi } from 'vitest';

/**
 * @param {object} o
 * @param {number} o.width @param {number} o.height @param {number} o.duration
 * @param {number} [o.currentTime] @param {number} [o.failAt]
 * @param {(t: number, seek: number) => 'ok' | 'black' | 'unpainted'} [o.look] what the frame sought
 *   at `t` by the n-th seek shows
 * @param {boolean} [o.presents] false for a hidden page: no frame callback ever comes
 * @param {boolean} [o.late] the display keeps the frame before until the new one is presented, and
 *   that older frame is announced once more when the seek begins
 * @param {number} [o.seekMs] how long a seek takes
 * @param {number} [o.stuckAt] a seek to this instant never ends
 * @param {number} [o.stuckFrom] @param {number} [o.stuckTo] neither does one in between
 * @param {number} [o.diesAt] the n-th seek breaks the element for good: `error`, then no answer at all
 */
export function fakeBenchVideo({
    width,
    height,
    duration,
    currentTime = 0,
    failAt = NaN,
    look = () => 'ok',
    presents = true,
    late = false,
    seekMs = 0,
    stuckAt = NaN,
    stuckFrom = NaN,
    stuckTo = Infinity,
    diesAt = NaN
}) {
    const target = new EventTarget();
    let t = currentTime;
    let pending = 0;
    /** @type {{ at: number, look: string } | null} the frame on display */
    let shown = { at: currentTime, look: 'ok' };
    /** @type {Map<number, (now: number, meta: { mediaTime: number }) => void>} */
    const callbacks = new Map();
    let handle = 0;
    const announce = (/** @type {number} */ mediaTime) => {
        const due = [...callbacks.values()];
        callbacks.clear();
        for (const callback of due) setTimeout(() => callback(0, { mediaTime }), 0);
    };
    const video = Object.assign(target, {
        videoWidth: width,
        videoHeight: height,
        duration,
        currentSrc: 'file:///v.mp4',
        /** @type {{ code: number, message: string } | null} */
        error: null,
        paused: false,
        /** @type {number[]} */
        seeks: [],
        pause() {
            video.paused = true;
        },
        /** @param {(now: number, meta: { mediaTime: number }) => void} callback */
        requestVideoFrameCallback(callback) {
            callbacks.set(++handle, callback);
            return handle;
        },
        /** @param {number} h */
        cancelVideoFrameCallback(h) {
            callbacks.delete(h);
        }
    });
    // Object.assign would copy an accessor's value, not the accessor.
    Object.defineProperties(video, {
        shown: { get: () => shown },
        seeking: { get: () => pending > 0 },
        currentTime: {
            get: () => t,
            set: (/** @type {number} */ v) => {
                t = v;
                const seek = video.seeks.push(Math.round(v * 1000) / 1000);
                pending++;
                if (Math.abs(v - stuckAt) < 1e-9 || (v >= stuckFrom && v < stuckTo) || seek > diesAt) return;
                if (seek === diesAt) {
                    video.error = { code: 2, message: 'disk full' };
                    setTimeout(() => target.dispatchEvent(new Event('error')), 0);
                    return;
                }
                const before = shown;
                if (!late) shown = null;
                else if (before) announce(before.at);
                setTimeout(() => {
                    pending--;
                    if (Math.abs(v - failAt) < 1e-9) return target.dispatchEvent(new Event('error'));
                    const paint = () => {
                        if (pending === 0) shown = { at: v, look: look(v, seek) };
                    };
                    if (!late) paint();
                    target.dispatchEvent(new Event('seeked'));
                    if (late) setTimeout(() => (paint(), announce(v)), 5);
                    else if (presents) announce(v);
                }, seekMs * pending);
            }
        }
    });
    return /** @type {HTMLVideoElement & { seeks: number[], shown: { at: number, look: string } | null }} */ (/** @type {unknown} */ (video));
}

export function recordingCanvas() {
    /** @type {{ at: number, look: string } | null} */
    let drawn = null;
    const ctx = {
        imageSmoothingEnabled: false,
        imageSmoothingQuality: 'low',
        clearRect: vi.fn(() => {
            drawn = null;
        }),
        // Drawing a video without a frame leaves the canvas as it was.
        drawImage: vi.fn((/** @type {any} */ video) => {
            if (video.shown && video.shown.look !== 'unpainted') drawn = video.shown;
        }),
        getImageData: () => {
            const data = new Uint8ClampedArray(8);
            // Each instant has its own pixels, as a real video's frames do.
            const ms = Math.round((drawn?.at ?? 0) * 1000);
            if (drawn) data.set(drawn.look === 'black' ? [0, 0, 0, 255, 0, 0, 0, 255] : [ms & 255, ms >> 8, 0, 255, 90, 80, 70, 255]);
            return { width: 2, height: 1, data, at: drawn?.at };
        }
    };
    const rec = {
        ctx,
        size: { width: 0, height: 0 },
        /** @param {number} width @param {number} height */
        create(width, height) {
            rec.size = { width, height };
            return /** @type {HTMLCanvasElement} */ (
                /** @type {unknown} */ ({ width, height, getContext: () => ctx, toDataURL: () => `data:image/png;base64,PNG@${Math.round((drawn?.at ?? NaN) * 1000) / 1000}` })
            );
        }
    };
    return rec;
}
