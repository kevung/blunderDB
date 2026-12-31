import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

// The worker's rule, under the timings of a real decoder: frames come out later than they go in,
// and the page asks while earlier answers are still on their way.

const FRAMES = 600;
const FRAME_US = 41_667;
const KEY_EVERY = 15;
const SIZE = 4;

/** @param {number[]} words */
const u32 = (...words) => words.flatMap((w) => [(w >>> 24) & 255, (w >>> 16) & 255, (w >>> 8) & 255, w & 255]);
const ascii = (/** @type {string} */ s) => [...s].map((c) => c.charCodeAt(0));
/** @param {string} type @param {...(number[] | Uint8Array)} parts */
function box(type, ...parts) {
    const body = parts.flatMap((p) => [...p]);
    return [...u32(8 + body.length), ...ascii(type), ...body];
}
const full = (/** @type {string} */ type, /** @type {number[]} */ ...words) => box(type, u32(0, ...words));

/** A file of FRAMES frames of SIZE bytes, one chunk each, after the movie box; byte 0 of a frame is its number modulo 256. */
function file() {
    const keys = Array.from({ length: Math.ceil(FRAMES / KEY_EVERY) }, (_, i) => i * KEY_EVERY + 1);
    const build = (/** @type {number} */ dataAt) => {
        const visual = [...new Array(24).fill(0), 0, 2, 0, 2, ...new Array(50).fill(0)];
        const stbl = box(
            'stbl',
            box('stsd', u32(0, 1), box('avc1', visual, box('avcC', [1, 0x64, 0, 0x1f]))),
            full('stts', 1, FRAMES, FRAME_US),
            full('stsc', 1, 1, 1, 1),
            full('stsz', SIZE, FRAMES),
            full('stco', FRAMES, ...Array.from({ length: FRAMES }, (_, i) => dataAt + i * SIZE)),
            full('stss', keys.length, ...keys)
        );
        const mdia = box('mdia', full('mdhd', 0, 0, 1_000_000, 0), full('hdlr', 0, 0x76696465), box('minf', stbl));
        return box('moov', full('mvhd', 0, 0, 1000, 0), box('trak', mdia));
    };
    const size = build(0).length;
    const moov = build(size);
    const data = Array.from({ length: FRAMES * SIZE }, (_, i) => Math.floor(i / SIZE) & 255);
    return Uint8Array.from([...moov, ...data]);
}

class FakeFrame {
    /** @param {number} timestamp */
    constructor(timestamp) {
        this.timestamp = timestamp;
        this.format = 'I420';
        this.displayWidth = 2;
        this.displayHeight = 2;
        this.visibleRect = { width: 2, height: 2 };
        this.colorSpace = { fullRange: false };
    }
    clone() {
        return new FakeFrame(this.timestamp);
    }
    close() {}
    allocationSize() {
        return 6;
    }
    /** @param {Uint8Array} out */
    async copyTo(out) {
        out.fill(128);
        return [
            { offset: 0, stride: 2 },
            { offset: 4, stride: 1 },
            { offset: 5, stride: 1 }
        ];
    }
}

/** Decodes in order, each frame out a few turns of the event loop later. */
class FakeDecoder {
    /** @param {{ output: (frame: FakeFrame) => void, error: (err: unknown) => void }} init */
    constructor({ output }) {
        this.output = output;
        this.state = 'unconfigured';
        this.decodeQueueSize = 0;
        /** @type {Promise<void>} */
        this.done = Promise.resolve();
        this.lastKey = false;
    }
    configure() {
        this.state = 'configured';
    }
    /** @param {{ type: string, timestamp: number }} chunk */
    decode(chunk) {
        if (this.state !== 'configured') throw new Error('closed');
        if (!this.lastKey && chunk.type !== 'key') throw new Error('a delta first');
        this.lastKey = true;
        this.decodeQueueSize++;
        this.done = this.done.then(async () => {
            await new Promise((resolve) => setTimeout(resolve, 0));
            this.decodeQueueSize--;
            if (this.state === 'configured' && Math.random() >= FakeDecoder.drop) this.output(new FakeFrame(chunk.timestamp));
        });
    }
    flush() {
        return this.done;
    }
    close() {
        this.state = 'closed';
    }
}
/** Share of frames a loaded decoder drops. */
FakeDecoder.drop = 0;
/** @type {any} */ (FakeDecoder).isConfigSupported = async () => ({ supported: true });

describe('frame stream worker', () => {
    /** @type {any[]} */
    let sent;
    beforeEach(async () => {
        vi.resetModules();
        sent = [];
        const bytes = file();
        vi.stubGlobal('VideoDecoder', FakeDecoder);
        vi.stubGlobal(
            'EncodedVideoChunk',
            class {
                /** @param {any} init */
                constructor(init) {
                    Object.assign(this, init);
                }
            }
        );
        vi.stubGlobal(
            'ImageData',
            class {
                /** @param {number} w @param {number} h */
                constructor(w, h) {
                    this.width = w;
                    this.height = h;
                    this.data = new Uint8ClampedArray(w * h * 4);
                }
            }
        );
        vi.stubGlobal('postMessage', (/** @type {any} */ m) => sent.push(m));
        vi.stubGlobal('fetch', async (/** @type {string} */ _url, /** @type {any} */ { headers }) => {
            const [, a, b] = /bytes=(\d+)-(\d+)/.exec(headers.Range) ?? [];
            const end = Math.min(Number(b), bytes.length - 1);
            await new Promise((resolve) => setTimeout(resolve, 0));
            return { status: 206, headers: { get: () => `bytes ${a}-${end}/${bytes.length}` }, arrayBuffer: async () => bytes.slice(Number(a), end + 1).buffer };
        });
        await import('../vision/frameStreamWorker.js');
    });
    afterEach(async () => {
        message({ type: 'close' });
        await new Promise((resolve) => setTimeout(resolve, 50));
        vi.unstubAllGlobals();
        FakeDecoder.drop = 0;
    });

    const message = (/** @type {any} */ data) => /** @type {any} */ (self).onmessage({ data });
    const durationMs = (FRAMES * FRAME_US) / 1000;
    const open = () => message({ type: 'open', src: 'x', width: 2, height: 2, phaseMs: 62, durationMs, endMarginMs: 10, stepMs: 250, ahead: 12 });
    /** What a seek to `ms` shows: the last frame whose instant does not pass it. @param {number} ms */
    const shown = (ms) => Math.floor(Math.round(Math.min(ms + 62, durationMs - 10) * 1000) / FRAME_US) * FRAME_US;
    /** @param {number} ms */
    async function ask(ms, again = false) {
        message({ type: 'want', ms, again });
        await vi.waitFor(() => expect(sent.some((m) => m.ms === ms)).toBe(true), { timeout: 5000, interval: 1 });
        const answer = sent.filter((m) => m.ms === ms).at(-1);
        return answer.us ?? null;
    }

    it('gives for every instant the frame a seek would show, read in order, skipped ahead and back', async () => {
        await open();
        expect(sent.find((m) => m.type === 'failed')).toBeUndefined();
        const instants = [...Array.from({ length: 40 }, (_, i) => i * 250), 15000, 15250, 15500, 2000, 2250, 24000];
        for (const ms of instants) expect(await ask(ms, ms === 2000 || ms === 2250)).toBe(shown(ms));
        const wrong = sent.filter((m) => m.type === 'frame' && m.us !== shown(m.ms));
        expect(wrong).toEqual([]);
    });

    it('serves the page the frame of each instant while it asks in order at its own pace', async () => {
        const { openFrameStream } = await import('../vision/frameStream.js');
        /** @type {any} */
        const shim = { postMessage: (/** @type {any} */ m) => setTimeout(() => message(m), 0), terminate: () => {} };
        vi.stubGlobal('postMessage', (/** @type {any} */ m) => {
            sent.push(m);
            setTimeout(() => shim.onmessage?.({ data: m }), Math.random() * 3);
        });
        const frames = openFrameStream('x', { width: 2, height: 2, durationMs, phaseMs: 62, endMarginMs: 10, stepMs: 250, createWorker: () => shim, guard: { get: () => 'ok', set: () => {} } });
        for (let ms = 250; ms < 20000; ms += 250) {
            const image = await frames.frame(ms);
            expect(image).not.toBeNull();
            await new Promise((resolve) => setTimeout(resolve, Math.random() * 12));
        }
        expect(frames.stats()).toMatchObject({ failure: null, missed: 0 });
        expect(sent.filter((m) => m.type === 'frame' && m.us !== shown(m.ms))).toEqual([]);
    }, 20000);

    it('gives no frame rather than another one when the decoder drops frames', async () => {
        FakeDecoder.drop = 0.3;
        await open();
        for (let ms = 0; ms < 10000; ms += 250) await ask(ms);
        const answers = sent.filter((m) => m.type === 'frame' || m.type === 'none');
        expect(answers.filter((m) => m.type === 'frame' && m.us !== shown(m.ms))).toEqual([]);
        expect(answers.filter((m) => m.type === 'none').length).toBeGreaterThan(0);
        expect(answers.filter((m) => m.type === 'none').every((m) => m.missing)).toBe(true);
    });

    it('starts again for an earlier instant asked before the decoder gave anything', async () => {
        await open();
        message({ type: 'want', ms: 15000, again: false });
        expect(await ask(250)).toBe(shown(250));
        expect(await ask(15000, true)).toBe(shown(15000));
        expect(sent.filter((m) => m.type === 'none')).toEqual([]);
    });
});
