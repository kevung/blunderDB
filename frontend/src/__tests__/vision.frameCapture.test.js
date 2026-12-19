import { describe, expect, it, vi } from 'vitest';
import { BlackFrameError, createFrameCapture } from '../vision/frameCapture.js';
import { fakeBenchVideo, recordingCanvas } from './fixtures/vision/benchVideo.js';

/** @param {Partial<Parameters<typeof fakeBenchVideo>[0]>} [options] */
function open(options) {
    const video = fakeBenchVideo({ width: 1280, height: 720, duration: 60, ...options });
    const canvas = recordingCanvas();
    return { video, canvas, capture: createFrameCapture(video, { createCanvas: canvas.create }) };
}

/** The instant of the frame an image shows. @param {Promise<ImageData>} image */
const at = async (image) => /** @type {any} */ (await image).at;

describe('frame capture', () => {
    it('gives the frame of each instant, at the size of the networks', async () => {
        const { video, capture, canvas } = open();
        expect([capture.width, capture.height]).toEqual([854, 480]);
        expect(await at(capture.grab(1000))).toBeCloseTo(1.062, 9);
        expect(await at(capture.grab(250))).toBeCloseTo(0.312, 9);
        expect(video.paused).toBe(true);
        expect(canvas.ctx.imageSmoothingQuality).toBe('high');
    });

    // Under WebKitGTK this is what turned every later frame black: the capture kept listening to
    // the `seeked` of the seek before its own.
    it('waits for a seek begun by someone else, then makes its own', async () => {
        const { video, capture } = open({ seekMs: 200 });
        video.currentTime = 30;
        expect(await at(capture.grab(1000))).toBeCloseTo(1.062, 9);
        expect(video.seeks).toEqual([30, 1.062]);
    });

    it('seeks again when another seek moved the video meanwhile', async () => {
        const { video, capture } = open();
        const image = capture.grab(1000);
        await Promise.resolve();
        video.currentTime = 30;
        expect(await at(image)).toBeCloseTo(1.062, 9);
    });

    it('never runs two seeks at once', async () => {
        const { video, capture } = open();
        const instants = await Promise.all([0, 250, 500].map((ms) => at(capture.grab(ms))));
        expect(instants.map((t) => Math.round(t * 1000))).toEqual([62, 312, 562]);
        expect(video.seeks).toEqual([0.062, 0.312, 0.562]);
    });

    it('asks again for a frame the browser did not paint, and never hands the previous one', async () => {
        const { video, capture } = open({ look: (_t, seek) => (seek === 2 ? 'unpainted' : 'ok') });
        await capture.grab(0);
        expect(await at(capture.grab(250))).toBeCloseTo(0.312, 9);
        expect(video.seeks).toEqual([0.062, 0.312, 0.312]);
    });

    it('refuses a frame that is never painted', async () => {
        const { capture } = open({ look: () => 'unpainted' });
        const refused = await capture.grab(250).catch((err) => err);
        expect(refused).toBeInstanceOf(BlackFrameError);
        expect(refused).toMatchObject({ ms: 250, painted: false });
        expect(refused.message).toMatch(/no frame was painted at 250 ms/);
    });

    it('refuses a black frame of the video, and goes on with the next', async () => {
        const { capture } = open({ look: (t) => (t < 1 ? 'black' : 'ok') });
        await expect(capture.grab(250)).rejects.toMatchObject({ name: 'BlackFrameError', painted: true });
        expect(await at(capture.grab(1000))).toBeCloseTo(1.062, 9);
    });

    it('looks twice before calling a frame black', async () => {
        const { capture } = open({ look: (_t, seek) => (seek === 1 ? 'black' : 'ok') });
        expect(await at(capture.grab(1000))).toBeCloseTo(1.062, 9);
    });

    it('reads a hidden page, which announces no frame', async () => {
        const { capture } = open({ presents: false });
        expect(await at(capture.grab(1000))).toBeCloseTo(1.062, 9);
    });

    it('reads the last instant, whose phase falls past the end', async () => {
        const { capture } = open({ duration: 1.03, look: (t) => (t < 1.03 ? 'ok' : 'unpainted') });
        expect(await at(capture.grab(1000))).toBeCloseTo(1.02, 9);
    });

    it('waits for the frame itself, not for the end of the seek nor for the frame before', async () => {
        const { capture } = open({ late: true });
        await capture.grab(0);
        expect(await at(capture.grab(250))).toBeCloseTo(0.312, 9);
    });

    it('stops waiting when aborted', async () => {
        const { video, capture } = open({ stuckAt: 0.312 });
        const ac = new AbortController();
        const image = capture.grab(250, ac.signal);
        await vi.waitFor(() => expect(video.seeks).toEqual([0.312]));
        ac.abort(new Error('enough'));
        await expect(image).rejects.toThrow('enough');
    });
});
