/**
 * Le Worker du flux d'images (`frameStream.js`) : lit le fichier par plages, décode la piste vidéo
 * par WebCodecs dans l'ordre et rend, pour chaque instant demandé, l'image que `<video>` montrerait
 * après une recherche à cet instant : la dernière dont l'instant d'affichage ne le dépasse pas.
 *
 * Messages reçus : `open` { src, width, height, phaseMs, durationMs, endMarginMs, stepMs, ahead },
 * `want` { ms, again }, `close`. Envoyés : `ready`, `frame` { ms, us, data }, `none` { ms }, `failed` { reason },
 * et `debug` si `open` le demande (page de banc).
 */

import { readVideoIndex } from './mp4Index.js';
import { frameConverter } from './yuv.js';

/** Octets lus d'un coup : quelques secondes de vidéo. */
const READ_BYTES = 4 << 20;
/** Images confiées au décodeur sans qu'il les ait rendues. */
const DECODE_QUEUE = 8;
/** Images en attente de conversion : au-delà, le décodage attend. */
const CONVERT_QUEUE = 3;
/** Un instant si loin après la dernière image n'en a plus : au `<video>` d'en juger. */
const PAST_END_US = 1e6;

/** @type {any} */
let config = null;
/** @type {import('./mp4Index.js').VideoIndex | null} */
let index = null;
/** @type {VideoDecoder | null} */
let decoder = null;
/** @type {(frame: VideoFrame) => Promise<ImageData>} */
let convert;
let failed = false;

/** Instants à rendre, croissants : ms demandée et son instant d'affichage visé (µs). @type {{ ms: number, us: number }[]} */
let pending = [];
/** Instants déjà demandés au flux en cours, rendus ou non. */
let asked = new Set();
let aheadUpTo = -1;
/** La dernière demande de la page : des demandes qui se suivent sur la grille font lire d'avance. @type {number | null} */
let lastWant = null;
/** Les images clés, dans l'ordre. @type {Int32Array} */
let keys = new Int32Array(0);
/** Les instants de toutes les images, croissants. @type {Float64Array} */
let shown = new Float64Array(0);
/** L'instant de l'image clé d'où part le flux en cours. */
let startUs = -Infinity;
let startIndex = 0;
/** Prochaine image à confier au décodeur. */
let next = 0;
/** La dernière image rendue par le décodeur. @type {VideoFrame | null} */
let previous = null;
/** Ce qui est confié au décodeur appartient au flux de ce numéro ; un redémarrage l'incrémente. */
let run = 0;
let converting = 0;
/** @type {Promise<void>} */
let conversions = Promise.resolve();
/** @type {(() => void) | null} */
let wake = null;
let pumping = false;

/** @param {any} message @param {Transferable[]} [transfer] */
const send = (message, transfer = []) => postMessage(message, { transfer });
const nudge = () => {
    const w = wake;
    wake = null;
    w?.();
};

/** @param {unknown} reason */
function fail(reason) {
    if (failed) return;
    failed = true;
    send({ type: 'failed', reason: String(reason instanceof Error ? reason.message : reason) });
    try {
        decoder?.close();
    } catch {
        // Already closed by its own error.
    }
    previous?.close();
    previous = null;
    nudge();
}

/** @param {number} ms */
const targetUs = (ms) => Math.round(Math.min(ms + config.phaseMs, config.durationMs - config.endMarginMs) * 1000);

/** @param {number} start @param {number} end */
async function readRange(start, end) {
    const response = await fetch(config.src, { headers: { Range: `bytes=${start}-${end}` } });
    if (response.status !== 206 && response.status !== 200) throw new Error(`vision: the video answers ${response.status}`);
    const bytes = new Uint8Array(await response.arrayBuffer());
    const total = /\/(\d+)$/.exec(response.headers.get('Content-Range') ?? '');
    if (response.status === 200) return { bytes: bytes.subarray(start, end + 1), size: bytes.length };
    return { bytes, size: total ? Number(total[1]) : Infinity };
}

/** Rend `frame` pour `target`, sans attendre la conversion. @param {VideoFrame} frame @param {{ ms: number }} target */
function emit(frame, target) {
    const copy = frame.clone();
    const mine = run;
    converting++;
    conversions = conversions
        .then(async () => {
            if (failed || mine !== run) return;
            const image = await convert(copy);
            if (mine === run) send({ type: 'frame', ms: target.ms, us: copy.timestamp, data: image.data.buffer, width: image.width, height: image.height }, [image.data.buffer]);
        })
        .catch(fail)
        .finally(() => {
            copy.close();
            converting--;
            nudge();
        });
}

/** @param {VideoFrame} frame */
function output(frame) {
    if (failed || frame.timestamp === null) return frame.close();
    if (config.debug && (!previous || frame.timestamp - previous.timestamp > 50000))
        send({ type: 'debug', what: 'output', ts: frame.timestamp, prev: previous?.timestamp ?? null, next, q: decoder?.decodeQueueSize });
    while (pending.length && pending[0].us < frame.timestamp) {
        const target = /** @type {{ ms: number, us: number }} */ (pending.shift());
        const candidate = previous ?? frame;
        // A decoder may drop frames under load: what came out before is then another picture.
        if (candidate.timestamp === expected(target.us)) emit(candidate, target);
        else send({ type: 'none', ms: target.ms, missing: true, got: candidate.timestamp, want: expected(target.us) });
    }
    previous?.close();
    previous = frame;
    nudge();
}

/** L'instant de l'image qu'une recherche à `us` montre : la dernière qui ne le dépasse pas. @param {number} us */
function expected(us) {
    let lo = 0;
    let hi = shown.length - 1;
    while (lo < hi) {
        const mid = (lo + hi + 1) >> 1;
        if (shown[mid] <= us) lo = mid;
        else hi = mid - 1;
    }
    return shown[lo];
}

/** La dernière image clé qui s'affiche au plus tard à `us`. @param {number} us */
function keyBefore(us) {
    const own = /** @type {import('./mp4Index.js').VideoIndex} */ (index);
    let lo = 0;
    let hi = keys.length - 1;
    while (lo < hi) {
        const mid = (lo + hi + 1) >> 1;
        if (own.us[keys[mid]] <= us) lo = mid;
        else hi = mid - 1;
    }
    return keys.length ? keys[lo] : 0;
}

/** Le décodeur, neuf, à partir de l'image clé `key`. @param {number} key */
function restart(key) {
    const own = /** @type {import('./mp4Index.js').VideoIndex} */ (index);
    run++;
    previous?.close();
    previous = null;
    pending = [];
    asked = new Set();
    aheadUpTo = -1;
    next = key;
    startIndex = key;
    startUs = own.us[key];
    // A decoder of its own: frames of the previous one already on their way must not be taken for
    // frames of this run.
    if (decoder && decoder.state !== 'closed') decoder.close();
    const mine = run;
    decoder = new VideoDecoder({
        output: (frame) => (mine === run ? output(frame) : frame.close()),
        error: (err) => void (mine === run && fail(err))
    });
    decoder.configure({ codec: own.codec, description: own.description, codedWidth: own.width, codedHeight: own.height });
}

/** L'instant de la dernière image rendue, ou de la première à venir : rien d'avant ne sortira plus. */
const decodedUs = () => (previous ? previous.timestamp : startUs);

/** @param {number} ms @param {boolean} again la page a écarté l'image qu'elle redemande */
function want(ms, again) {
    if (failed) return;
    if (again && !pending.some((p) => p.ms === ms)) asked.delete(ms);
    const sequential = lastWant !== null && ms - lastWant === config.stepMs;
    lastWant = ms;
    const add = (/** @type {number} */ at) => {
        if (asked.has(at) || at >= config.durationMs) return;
        // Already passed, it is asked for again when its turn comes.
        if (at !== ms && expected(targetUs(at)) < decodedUs()) return;
        asked.add(at);
        const target = { ms: at, us: targetUs(at) };
        const i = pending.findIndex((p) => p.us > target.us);
        pending.splice(i < 0 ? pending.length : i, 0, target);
    };
    if (!asked.has(ms)) {
        const us = targetUs(ms);
        const key = keyBefore(us);
        // Behind what is decoded, or past a key frame not yet given to the decoder: starting again
        // from that key decodes less than going on.
        if (expected(us) < decodedUs() || key > next) {
            if (config.debug) send({ type: 'debug', what: 'restart', ms, us, key, keyUs: index?.us[key], decodedUs: decodedUs(), next });
            restart(key);
        }
        add(ms);
    }
    // Calls that follow each other on the grid: the next ones are read ahead.
    if (sequential && ms % config.stepMs === 0) {
        for (let at = Math.max(ms, aheadUpTo) + config.stepMs; at <= ms + config.ahead * config.stepMs; at += config.stepMs) add(at);
        aheadUpTo = Math.max(aheadUpTo, ms + config.ahead * config.stepMs);
    }
    pump();
}

/** Ce qui est lu du fichier et pas encore donné au décodeur. @type {{ run: number, first: number, end: number, from: number, bytes: Uint8Array } | null} */
let chunk = null;

/** Images données au décodeur et pas encore rendues (ni sautées). */
function inFlight() {
    if (!previous) return next - startIndex;
    // Rank of the last frame shown: without reordering, its place in decoding order too.
    let lo = 0;
    let hi = shown.length - 1;
    while (lo < hi) {
        const mid = (lo + hi + 1) >> 1;
        if (shown[mid] <= previous.timestamp) lo = mid;
        else hi = mid - 1;
    }
    return next - (lo + 1);
}

async function pump() {
    if (pumping) return;
    pumping = true;
    try {
        const own = /** @type {import('./mp4Index.js').VideoIndex} */ (index);
        while (!failed && pending.length) {
            const dec = /** @type {VideoDecoder} */ (decoder);
            // The decoder takes whatever it is given and drops frames when it falls behind: no more
            // is given than it has shown it can keep up with.
            // Nor past the frame that settles the last instant asked: the next instants read ahead
            // must still be ahead of the decoder when they come.
            const enough = next > 0 && next <= own.us.length && own.us[next - 1] > pending[pending.length - 1].us;
            if (enough || dec.decodeQueueSize > DECODE_QUEUE || inFlight() > DECODE_QUEUE || converting > CONVERT_QUEUE) {
                await new Promise((resolve) => {
                    wake = () => resolve(undefined);
                    setTimeout(wake, 20);
                });
                continue;
            }
            if (next >= own.us.length) {
                const mine = run;
                await dec.flush().catch(() => {});
                if (mine !== run || failed) continue;
                // Past the last frame, the last one is still what a seek would show.
                for (const target of pending.splice(0)) {
                    if (previous && previous.timestamp === expected(target.us) && target.us - previous.timestamp <= PAST_END_US) emit(previous, target);
                    else send({ type: 'none', ms: target.ms });
                }
                continue;
            }
            if (!chunk || chunk.run !== run || next < chunk.first || next >= chunk.end) {
                let end = next;
                const from = own.offset[next];
                let to = from;
                while (end < own.us.length && own.offset[end] >= from && own.offset[end] + own.size[end] - from <= READ_BYTES && end - next < 256) {
                    to = Math.max(to, own.offset[end] + own.size[end]);
                    end++;
                }
                if (end === next) {
                    end = next + 1;
                    to = from + own.size[next];
                }
                const mine = run;
                const { bytes } = await readRange(from, to - 1);
                if (mine !== run || failed) continue;
                chunk = { run, first: next, end, from, bytes };
            }
            const at = own.offset[next] - chunk.from;
            dec.decode(new EncodedVideoChunk({ type: own.key[next] ? 'key' : 'delta', timestamp: own.us[next], data: chunk.bytes.subarray(at, at + own.size[next]) }));
            next++;
        }
    } catch (err) {
        fail(err);
    } finally {
        pumping = false;
    }
}

/** L'ouverture en cours : les demandes arrivées avant attendent l'index. @type {Promise<void>} */
let opening = Promise.resolve();

self.onmessage = async ({ data }) => {
    if (data.type === 'want') {
        await opening;
        if (!index || failed) return;
        return want(data.ms, data.again === true);
    }
    if (data.type === 'close') {
        // Nothing more is sent: the page is done with the stream.
        failed = true;
        previous?.close();
        previous = null;
        if (decoder && decoder.state !== 'closed') decoder.close();
        return nudge();
    }
    if (data.type !== 'open') return;
    opening = open(data);
};

/** @param {any} data */
async function open(data) {
    try {
        config = data;
        if (typeof VideoDecoder !== 'function') throw new Error('vision: no VideoDecoder');
        index = await readVideoIndex(readRange);
        if (!index) throw new Error('vision: not an MP4 / MOV video in H.264');
        const support = await VideoDecoder.isConfigSupported({ codec: index.codec, description: index.description, codedWidth: index.width, codedHeight: index.height });
        if (!support.supported) throw new Error(`vision: ${index.codec} is not decoded here`);
        convert = frameConverter(config.width, config.height);
        const own = index;
        keys = Int32Array.from(own.key.keys()).filter((i) => own.key[i] === 1);
        shown = Float64Array.from(own.us).sort();
        restart(0);
        send({ type: 'ready', frames: index.us.length });
    } catch (err) {
        fail(err);
    }
}
