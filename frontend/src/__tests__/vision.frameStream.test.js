import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
import { BlackFrameError, createFrameCapture } from '../vision/frameCapture.js';
import { openFrameStream } from '../vision/frameStream.js';
import { parseMoov, readVideoIndex } from '../vision/mp4Index.js';
import { frameConverter } from '../vision/yuv.js';
import { fakeBenchVideo, recordingCanvas } from './fixtures/vision/benchVideo.js';

// jsdom has no ImageData.
class TestImageData {
    /** @param {Uint8ClampedArray | number} data @param {number} width @param {number} [height] */
    constructor(data, width, height) {
        if (typeof data === 'number') [data, width, height] = [new Uint8ClampedArray(data * width * 4), data, width];
        this.data = data;
        this.width = width;
        this.height = height;
    }
}
beforeAll(() => vi.stubGlobal('ImageData', TestImageData));
afterAll(() => vi.unstubAllGlobals());

// --- MP4 boxes -------------------------------------------------------------------------------

/** @param {number[]} words big-endian 32-bit */
const u32 = (...words) => words.flatMap((w) => [(w >>> 24) & 255, (w >>> 16) & 255, (w >>> 8) & 255, w & 255]);
const ascii = (/** @type {string} */ s) => [...s].map((c) => c.charCodeAt(0));
/** @param {string} type @param {...(number[] | Uint8Array)} parts */
function box(type, ...parts) {
    const body = parts.flatMap((p) => [...p]);
    return Uint8Array.from([...u32(8 + body.length), ...ascii(type), ...body]);
}
const full = (/** @type {string} */ type, /** @type {number[]} */ ...words) => box(type, u32(0, ...words));

/**
 * Four frames, two chunks, B-frame reordering and an edit list that delays the track by 500 ms
 * and skips its first 40 units.
 */
function movie() {
    const avcC = box('avcC', [1, 0x64, 0x00, 0x1f, 0xff]);
    const visual = [...new Array(24).fill(0), 0, 64, 0, 48, ...new Array(50).fill(0)];
    const stbl = box(
        'stbl',
        box('stsd', u32(0, 1), box('avc1', visual, avcC)),
        full('stts', 1, 4, 40),
        full('ctts', 3, 1, 40, 1, 120, 2, 0),
        full('stsc', 1, 1, 2, 1),
        full('stsz', 0, 4, 10, 20, 30, 40),
        full('stco', 2, 1000, 5000),
        full('stss', 2, 1, 3)
    );
    const mdia = box('mdia', full('mdhd', 0, 0, 1000, 160), full('hdlr', 0, ...[0x76696465]), box('minf', stbl));
    const edts = box('edts', full('elst', 2, 500, 0xffffffff, 0x00010000, 160, 40, 0x00010000));
    return box('moov', full('mvhd', 0, 0, 1000, 660), box('trak', edts, mdia));
}

describe('MP4 index', () => {
    it('places every frame in the file and on the clock of the <video>', () => {
        const index = /** @type {import('../vision/mp4Index.js').VideoIndex} */ (parseMoov(movie()));
        expect(index.codec).toBe('avc1.64001f');
        expect([index.width, index.height]).toEqual([64, 48]);
        expect([...index.offset]).toEqual([1000, 1010, 5000, 5030]);
        expect([...index.size]).toEqual([10, 20, 30, 40]);
        expect([...index.us]).toEqual([500000, 620000, 540000, 580000]);
        expect([...index.key]).toEqual([1, 0, 1, 0]);
    });

    it('finds the movie box behind the others by reading ranges', async () => {
        const file = Uint8Array.from([...box('ftyp', ascii('isom')), ...box('free', new Array(100).fill(0)), ...movie()]);
        const read = vi.fn(async (/** @type {number} */ a, /** @type {number} */ b) => ({ bytes: file.slice(a, b + 1), size: file.length }));
        expect((await readVideoIndex(read))?.us.length).toBe(4);
        expect(read.mock.calls.every(([a, b]) => b - a < 1024)).toBe(true);
    });

    it('refuses what is not H.264', () => {
        const moov = movie();
        const at = [...moov].findIndex((_, i) => String.fromCharCode(...moov.subarray(i, i + 4)) === 'avc1');
        moov.set(ascii('hvc1'), at);
        expect(parseMoov(moov)).toBeNull();
    });
});

// --- YUV → RGBA ------------------------------------------------------------------------------

/** A 4×2 I420 frame: uniform luma, the given chroma columns. @param {number} y @param {number[]} u */
function frame(y, u, format = 'I420') {
    const planes = Uint8Array.from([...new Array(8).fill(y), ...u, 128, 128]);
    return /** @type {VideoFrame} */ (
        /** @type {unknown} */ ({
            format,
            displayWidth: 4,
            displayHeight: 2,
            visibleRect: { width: 4, height: 2 },
            colorSpace: { matrix: 'bt709', fullRange: false },
            allocationSize: () => planes.length,
            copyTo: async (/** @type {Uint8Array} */ out) => {
                out.set(planes);
                return [
                    { offset: 0, stride: 4 },
                    { offset: 8, stride: 2 },
                    { offset: 10, stride: 2 }
                ];
            }
        })
    );
}

describe('frame conversion', () => {
    it('stretches studio range to full range, in BT.601 whatever the stream says', async () => {
        const convert = frameConverter(4, 2);
        expect([...(await convert(frame(16, [128, 128]))).data.slice(0, 4)]).toEqual([0, 0, 0, 255]);
        expect([...(await convert(frame(235, [128, 128]))).data.slice(0, 4)]).toEqual([255, 255, 255, 255]);
        // BT.601 as GStreamer rounds it: B = 1.164 (Y − 16) + 2.018 (U − 128); BT.709 would give 2.112.
        const blue = await convert(frame(126, [178, 178]));
        expect(blue.data[2]).toBe(Math.round((126 - 16) * 1.164 + 2.018 * 50));
    });

    it('interpolates chroma between the sample sites, as the <video> renders it', async () => {
        const image = await convert4([128, 168]);
        const blue = [0, 1, 2, 3].map((x) => image.data[x * 4 + 2]);
        const at = (/** @type {number} */ u) => Math.round((126 - 16) * 1.164 + 2.018 * (u - 128));
        expect(blue).toEqual([at(128), at(138), at(158), at(168)]);
    });

    it('refuses a pixel format it does not know', async () => {
        await expect(frameConverter(4, 2)(frame(16, [128, 128], 'RGBA'))).rejects.toThrow(/RGBA/);
    });
});

/** @param {number[]} u */
const convert4 = (u) => frameConverter(4, 2)(frame(126, u));

// --- the stream, page side -------------------------------------------------------------------

class FakeWorker {
    constructor() {
        /** @type {any[]} */
        this.sent = [];
        this.terminated = false;
        /** @type {((event: { data: any }) => void) | null} */
        this.onmessage = null;
        /** @type {((event: any) => void) | null} */
        this.onerror = null;
    }
    /** @param {any} message */
    postMessage(message) {
        this.sent.push(message);
    }
    terminate() {
        this.terminated = true;
    }
    /** @param {any} data */
    answer(data) {
        this.onmessage?.({ data });
    }
    /** @param {number} ms @param {number} us */
    give(ms, us) {
        this.answer({ type: 'frame', ms, us, data: new Uint8ClampedArray(8).fill(200).buffer, width: 2, height: 1 });
    }
}

function memoryGuard(/** @type {string | null} */ value = null) {
    const guard = { value, get: () => guard.value, set: (/** @type {string | null} */ v) => void (guard.value = v) };
    return guard;
}

/** @param {{ guard?: ReturnType<typeof memoryGuard> }} [options] */
function stream({ guard = memoryGuard() } = {}) {
    const worker = new FakeWorker();
    const frames = openFrameStream('http://127.0.0.1:1/media/x', {
        width: 2,
        height: 1,
        durationMs: 60000,
        phaseMs: 62,
        endMarginMs: 10,
        stepMs: 250,
        createWorker: () => /** @type {Worker} */ (/** @type {unknown} */ (worker)),
        guard
    });
    return { worker, frames, guard };
}

describe('frame stream', () => {
    afterEach(() => vi.useRealTimers());

    it('gives the frame the worker decodes for the instant, and how far it is from it', async () => {
        const { worker, frames, guard } = stream();
        expect(worker.sent[0]).toMatchObject({ type: 'open', width: 2, height: 1, phaseMs: 62 });
        expect(guard.value).toBe('trying');
        const image = frames.frame(1000);
        expect(worker.sent.at(-1)).toEqual({ type: 'want', ms: 1000, again: false });
        worker.give(1000, 1_041_000);
        expect((await image)?.data[0]).toBe(200);
        expect(guard.value).toBe('ok');
        expect(frames.stats()).toMatchObject({ served: 1, maxLagUs: 21_000, missed: 0, failure: null });
    });

    it('serves a frame read ahead without asking, and asks again for one it let go', async () => {
        const { worker, frames } = stream();
        worker.give(1250, 1_300_000);
        worker.give(1500, 1_550_000);
        const asked = worker.sent.length;
        expect(await frames.frame(1500)).not.toBeNull();
        expect(worker.sent.slice(asked)).toEqual([{ type: 'want', ms: 1500, again: false }]);
        const again = frames.frame(1250);
        expect(worker.sent.at(-1)).toEqual({ type: 'want', ms: 1250, again: true });
        worker.give(1250, 1_300_000);
        expect(await again).not.toBeNull();
    });

    it('gives nothing once the worker fails, and lets the next launch try again', async () => {
        const { worker, frames, guard } = stream();
        const image = frames.frame(1000);
        worker.answer({ type: 'failed', reason: 'no VideoDecoder' });
        expect(await image).toBeNull();
        expect(await frames.frame(1250)).toBeNull();
        expect(worker.terminated).toBe(true);
        expect(frames.stats().failure).toBe('no VideoDecoder');
        expect(guard.value).toBeNull();
    });

    it('is dropped when it gives a frame far from the instant asked', async () => {
        const { worker, frames } = stream();
        const image = frames.frame(300000);
        worker.give(300000, 29_400);
        expect(await image).toBeNull();
        expect(frames.stats().failure).toMatch(/shown at 29 ms/);
    });

    it('is not tried again after a launch where WebCodecs never answered', async () => {
        const { worker, frames } = stream({ guard: memoryGuard('trying') });
        expect(worker.sent).toEqual([]);
        expect(await frames.frame(1000)).toBeNull();
    });

    it('gives up on a frame that does not come, and keeps the trace of the hang', async () => {
        vi.useFakeTimers();
        const { frames, guard } = stream();
        const image = frames.frame(1000);
        await vi.advanceTimersByTimeAsync(20000);
        expect(await image).toBeNull();
        expect(frames.stats().failure).toMatch(/in time/);
        // A worker that hangs may be the page that froze: the next launch stays on seeks.
        expect(guard.value).toBe('trying');
    });

    it('stops waiting when the caller stops', async () => {
        const { frames } = stream();
        const controller = new AbortController();
        const image = frames.frame(1000, controller.signal);
        controller.abort(new Error('stop'));
        await expect(image).rejects.toThrow('stop');
    });
});

// --- the capture with a stream ---------------------------------------------------------------

describe('frame capture with a stream', () => {
    /** @param {(ms: number) => any} give */
    function open(give) {
        const video = fakeBenchVideo({ width: 1280, height: 720, duration: 60 });
        const options = vi.fn();
        const capture = createFrameCapture(video, {
            createCanvas: recordingCanvas().create,
            openStream: (o) => (options(o), { frame: async (ms) => give(ms), stats: () => ({ served: 0, maxLagUs: 0, missed: 0, lastMiss: null, failure: null }), close: vi.fn() })
        });
        return { video, capture, options };
    }
    const look = (/** @type {number} */ value, /** @type {number} */ ms) => ({ width: 2, height: 1, data: new Uint8ClampedArray([value, value, value, 255, value, value, value, 255]), at: ms / 1000 });

    // What the fake element shows at any instant.
    const shown = (/** @type {number} */ ms) => ({ width: 2, height: 1, data: new Uint8ClampedArray([0, 0, 0, 255, 90, 80, 70, 255]), streamed: ms });

    it('takes the streamed frames that follow the last one, the first checked against the video', async () => {
        const { video, capture, options } = open(shown);
        expect(options).toHaveBeenCalledWith({ width: 854, height: 480, durationMs: 60000, phaseMs: 62, endMarginMs: 10, stepMs: 250 });
        expect(/** @type {any} */ (await capture.grab(750)).at).toBeCloseTo(0.812, 9);
        expect(/** @type {any} */ (await capture.grab(1000)).streamed).toBe(1000);
        expect(/** @type {any} */ (await capture.grab(1250)).streamed).toBe(1250);
        expect(video.seeks).toEqual([0.812, 1.062]);
        expect(capture.streamStats()).toMatchObject({ agreement: 0, used: true });
        // Far from the last one, an instant is cheaper sought than decoded from a key frame.
        expect(/** @type {any} */ (await capture.grab(9000)).at).toBeCloseTo(9.062, 9);
    });

    it('drops a stream that does not see what the video shows', async () => {
        const { video, capture } = open((ms) => look(200, ms));
        await capture.grab(750);
        expect(/** @type {any} */ (await capture.grab(1000)).at).toBeCloseTo(1.062, 9);
        expect(/** @type {any} */ (await capture.grab(1250)).at).toBeCloseTo(1.312, 9);
        expect(video.seeks).toEqual([0.812, 1.062, 1.312]);
        expect(capture.streamStats()).toMatchObject({ used: false });
    });

    it('seeks for what the stream does not give', async () => {
        const { video, capture } = open(() => null);
        expect(/** @type {any} */ (await capture.grab(1000)).at).toBeCloseTo(1.062, 9);
        expect(video.seeks).toEqual([1.062]);
    });

    it('takes a black streamed frame for the video being black', async () => {
        const { capture } = open((ms) => look(0, ms));
        await capture.grab(750);
        await expect(capture.grab(1000)).rejects.toMatchObject({ name: BlackFrameError.name, reason: 'black' });
    });
});
