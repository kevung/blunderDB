/** The colour of the checker clicked: asked as the assistant asks it, and nothing left open behind. */
import { describe, test, expect, vi } from 'vitest';
import { readCheckerColor } from '../services/checkerColor.js';

/** @param {any} result @param {{ grab?: any, signal?: AbortSignal }} [over] */
function read(result, { grab = async () => ({ width: 2, height: 1, data: new Uint8ClampedArray(8) }), signal } = {}) {
    const video = document.createElement('video');
    Object.defineProperty(video, 'videoWidth', { value: 320 });
    video.load = () => {};
    document.body.appendChild(video);
    const worker = /** @type {any} */ ({ terminate: vi.fn() });
    worker.postMessage = vi.fn((/** @type {any} */ m) => result !== undefined && queueMicrotask(() => worker.onmessage({ data: { id: m.id, result } })));
    const color = readCheckerColor({
        src: 'x',
        corners: [[0, 0]],
        player1: { at: [0.5, 0.5], ms: 500 },
        signal,
        createVideo: () => video,
        createWorker: () => worker,
        createCapture: /** @type {any} */ (() => ({ grab }))
    });
    return { color, video, worker };
}

describe('the colour of the checker a calibration points at', () => {
    test.each([
        [1, 'light'],
        [0, 'dark'],
        [null, null]
    ])('the reader answers %s: %s', async (answer, expected) => {
        const r = read(answer);
        await expect(r.color).resolves.toBe(expected);
        expect(r.worker.postMessage.mock.calls[0][0]).toMatchObject({ kind: 'calibrate', at: [0.5, 0.5] });
        expect(r.worker.terminate).toHaveBeenCalled();
        expect(r.video.isConnected).toBe(false);
    });

    test('given up while the reader works, it ends at once', async () => {
        const control = new AbortController();
        const r = read(undefined, { signal: control.signal });
        await vi.waitFor(() => expect(r.worker.postMessage).toHaveBeenCalled());
        control.abort();
        await expect(r.color).rejects.toThrow();
        expect(r.video.isConnected).toBe(false);
    });

    test('no picture, no reader started and the video gone', async () => {
        const r = read(1, {
            grab: async () => {
                throw new Error('black');
            }
        });
        await expect(r.color).rejects.toThrow('black');
        expect(r.worker.postMessage).not.toHaveBeenCalled();
        expect(r.video.isConnected).toBe(false);
    });
});
