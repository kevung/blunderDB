import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { BlackFrameError, createFrameCapture, VideoBusyError, VideoFailedError } from '../vision/frameCapture.js';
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

    it('refuses a black frame of the video, and goes on with the next', async () => {
        const { capture } = open({ look: (t) => (t < 1 ? 'black' : 'ok') });
        await expect(capture.grab(250)).rejects.toMatchObject({ name: 'BlackFrameError', reason: 'black' });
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

    it('does not wait for a presentation once the frame drawn is a new one', async () => {
        vi.useFakeTimers();
        try {
            const { capture } = open({ presents: false });
            const first = capture.grab(0);
            await vi.advanceTimersByTimeAsync(200);
            expect(await at(first)).toBeCloseTo(0.062, 9);
            let got = NaN;
            void at(capture.grab(250)).then((t) => (got = t));
            await vi.advanceTimersByTimeAsync(1);
            expect(got).toBeCloseTo(0.312, 9);
        } finally {
            vi.useRealTimers();
        }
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

/** The outcome of a capture, its pauses skipped. @param {Promise<ImageData>} image @returns {Promise<any>} */
async function outcome(image) {
    const settled = image.then(
        (i) => /** @type {any} */ (i).at,
        (err) => err
    );
    await vi.runAllTimersAsync();
    return settled;
}

describe('frame capture, when nothing is painted', () => {
    beforeEach(() => void vi.useFakeTimers());
    afterEach(() => void vi.useRealTimers());

    it('a browser that never paints is a failure', async () => {
        const { capture } = open({ look: () => 'unpainted' });
        const refused = await outcome(capture.grab(250));
        expect(refused).toBeInstanceOf(BlackFrameError);
        expect(refused).toMatchObject({ ms: 250, reason: 'unpainted' });
        expect(refused.message).toMatch(/no frame was painted at 250 ms/);
    });

    it('a browser that stops painting is a failure, not the end of the video', async () => {
        const { capture } = open({ look: (_t, seek) => (seek > 1 ? 'unpainted' : 'ok') });
        await outcome(capture.grab(0));
        expect(await outcome(capture.grab(250))).toMatchObject({ reason: 'unpainted' });
    });

    // The duration is the one of the container: a sound track can outlast the pictures.
    it.each([20.06, 20.6, 90])('pictures ending at 20 s in a file of %d s end the video there', async (duration) => {
        const { video, capture } = open({ duration, look: (t) => (t < 20 ? 'ok' : 'unpainted') });
        expect(await outcome(capture.grab(19750))).toBeCloseTo(19.812, 9);
        expect(await outcome(capture.grab(20000))).toMatchObject({ name: 'BlackFrameError', ms: 20000, reason: 'ended' });
        const sought = video.seeks.length;
        expect(await outcome(capture.grab(20250))).toMatchObject({ reason: 'ended' });
        expect(video.seeks.length).toBe(sought);
        expect(await outcome(capture.grab(1000))).toBeCloseTo(1.062, 9);
    });

    it('a capture opened past the last picture finds the end too', async () => {
        const { capture } = open({ duration: 90, look: (t) => (t < 20 ? 'ok' : 'unpainted') });
        expect(await outcome(capture.grab(80000))).toMatchObject({ reason: 'ended' });
        expect(await outcome(capture.grab(30000))).toMatchObject({ reason: 'ended' });
    });

    it('a hole in the middle is a failure, and only there', async () => {
        const { capture } = open({ look: (t) => (t > 1 && t < 8 ? 'unpainted' : 'ok') });
        expect(await outcome(capture.grab(1000))).toMatchObject({ reason: 'unpainted' });
        expect(await outcome(capture.grab(8000))).toBeCloseTo(8.062, 9);
    });

    it('a frame slow to come is waited for', async () => {
        let shown = false;
        setTimeout(() => (shown = true), 3000);
        const { capture } = open({ look: () => (shown ? 'ok' : 'unpainted') });
        expect(await outcome(capture.grab(1000))).toBeCloseTo(1.062, 9);
    });

    it('a frame that comes while the end is looked for is given', async () => {
        let asked = 0;
        const { capture } = open({ look: (t) => (Math.abs(t - 1.062) > 1e-9 || ++asked > 6 ? 'ok' : 'unpainted') });
        expect(await outcome(capture.grab(1000))).toBeCloseTo(1.062, 9);
    });

    // Found again only once the later instants have been sought in vain: the earlier ones then show
    // because the browser paints again, not because the pictures end here.
    it.each([1, 3, 8])('painting that comes back at the probe %d of the earlier instants is not the end', async (probe) => {
        let earlier = 0;
        const { capture } = open({ duration: 90, look: (t) => ((earlier += t < 20 ? 1 : 0) > 2 * (probe - 1) ? 'ok' : 'unpainted') });
        expect(await outcome(capture.grab(20000))).toBeCloseTo(20.062, 9);
        expect(await outcome(capture.grab(80000))).toBeCloseTo(80.062, 9);
    });

    it('a browser that stops painting again while the end is confirmed is a failure', async () => {
        let earlier = 0;
        const { capture } = open({ duration: 90, look: (t) => (t < 20 && ++earlier === 1 ? 'ok' : 'unpainted') });
        expect(await outcome(capture.grab(20000))).toMatchObject({ reason: 'unpainted' });
    });

    it('a video moved by someone else is reported as such', async () => {
        const { video, capture } = open();
        video.addEventListener('seeked', () => {
            if (video.currentTime !== 30) video.currentTime = 30;
        });
        const refused = await outcome(capture.grab(1000));
        expect(refused).toBeInstanceOf(VideoBusyError);
        expect(refused.message).toMatch(/played or moved by someone else while reading 1000 ms \(now at 30000 ms\)/);
    });
});

describe('frame capture, when the element breaks', () => {
    beforeEach(() => void vi.useFakeTimers());
    afterEach(() => void vi.useRealTimers());

    /** A capture over a series of elements, others like the last one coming after it. @param {Parameters<typeof open>[0][]} series */
    function openSeries(...series) {
        const make = (/** @type {Parameters<typeof open>[0]} */ options) => fakeBenchVideo({ width: 1280, height: 720, duration: 60, ...options });
        const videos = series.map(make);
        /** @type {any[]} */
        const causes = [];
        const renew = vi.fn(async (/** @type {unknown} */ cause, /** @type {AbortSignal | undefined} */ signal) => {
            signal?.throwIfAborted();
            causes.push(cause);
            return (videos[causes.length] ??= make(series[series.length - 1]));
        });
        return { videos, causes, renew, capture: createFrameCapture(videos[0], { createCanvas: recordingCanvas().create, renew }) };
    }

    it.each([
        ['fails', { diesAt: 3 }, 'the seek failed at 562 ms (2: disk full)'],
        ['no longer answers', { stuckAt: 0.562 }, 'the seek timed out at 562 ms']
    ])('an element that %s is replaced, and the same instant asked again', async (_, options, message) => {
        const { videos, causes, capture } = openSeries(options, {});
        for (const ms of [0, 250, 500, 750]) expect(await outcome(capture.grab(ms))).toBeCloseTo((ms + 62) / 1000, 9);
        expect(causes.map((c) => c.message)).toEqual([`vision: ${message}`]);
        expect(videos[1].seeks).toEqual([0.562, 0.812]);
    });

    it('a failure that lasts is given back with its cause after a few elements, and never as a fact of the video', async () => {
        const { renew, capture } = openSeries({ diesAt: 1 });
        const refused = await outcome(capture.grab(250));
        expect(refused).toBeInstanceOf(VideoFailedError);
        expect(refused).not.toBeInstanceOf(BlackFrameError);
        expect(renew).toHaveBeenCalledTimes(4);
    });

    it('elements that break one after the other, each after a while, do not stop the reading', async () => {
        const { causes, capture } = openSeries(...Array.from({ length: 6 }, () => ({ diesAt: 12 })), {});
        for (let ms = 0; ms < 20000; ms += 250) expect(await outcome(capture.grab(ms))).toBeCloseTo((ms + 62) / 1000, 9);
        expect(causes).toHaveLength(6);
    });

    it('an element that stops painting without a word does not end the video', async () => {
        const { renew, capture } = openSeries({ look: (_t, seek) => (seek > 1 ? 'unpainted' : 'ok') }, {});
        await outcome(capture.grab(0));
        expect(await outcome(capture.grab(250))).toBeCloseTo(0.312, 9);
        expect(renew).toHaveBeenCalledTimes(1);
    });

    it('an element that breaks while the end is looked for leaves the end where it is', async () => {
        const look = (/** @type {number} */ t) => (t < 20 ? 'ok' : 'unpainted');
        const { capture } = openSeries({ duration: 90, look, diesAt: 9 }, { duration: 90, look });
        expect(await outcome(capture.grab(20000))).toMatchObject({ reason: 'ended', ms: 20000 });
        expect(await outcome(capture.grab(19750))).toBeCloseTo(19.812, 9);
    });

    it('stopped while another element loads, it rejects at once, and the next request opens one', async () => {
        const { renew, videos, capture } = openSeries({ diesAt: 1 }, {});
        const ac = new AbortController();
        renew.mockImplementationOnce((_cause, signal) => new Promise((_, reject) => signal?.addEventListener('abort', () => reject(signal.reason))));
        const image = outcome(capture.grab(250, ac.signal));
        await vi.waitFor(() => expect(renew).toHaveBeenCalled());
        ac.abort(new Error('enough'));
        expect(await image).toMatchObject({ message: 'enough' });
        expect(await outcome(capture.grab(250))).toBeCloseTo(0.312, 9);
        expect(videos[1].seeks).toEqual([0.312]);
    });

    it('requests stopped while another element loads leave the next one all its elements', async () => {
        const { renew, capture } = openSeries({ diesAt: 1 }, {});
        renew.mockImplementation((_cause, signal) => new Promise((_, reject) => signal?.addEventListener('abort', () => reject(signal.reason))));
        for (let n = 1; n <= 3; n++) {
            const ac = new AbortController();
            const image = outcome(capture.grab(250, ac.signal));
            await vi.waitFor(() => expect(renew).toHaveBeenCalledTimes(n));
            ac.abort(new Error('enough'));
            await image;
        }
        renew.mockImplementation(async () => /** @type {any} */ (fakeBenchVideo({ width: 1280, height: 720, duration: 60 })));
        expect(await outcome(capture.grab(250))).toBeCloseTo(0.312, 9);
    });

    it('an instant no element can read, others being read, is set aside as such; a whole stretch is a failure', async () => {
        const { capture } = openSeries({ stuckFrom: 1, stuckTo: 1.5 });
        expect(await outcome(capture.grab(750))).toBeCloseTo(0.812, 9);
        for (const ms of [1000, 1250]) expect(await outcome(capture.grab(ms))).toMatchObject({ name: 'BlackFrameError', ms, reason: 'unreadable' });
        expect(await outcome(capture.grab(1500))).toBeCloseTo(1.562, 9);

        const { capture: cut } = openSeries({ stuckFrom: 1 });
        await outcome(cut.grab(0));
        const refused = [];
        for (let ms = 1000; ms < 4000; ms += 250) refused.push(await outcome(cut.grab(ms)));
        expect(refused[0]).toMatchObject({ reason: 'unreadable' });
        expect(refused.at(-1)).toBeInstanceOf(VideoFailedError);
    });
});
