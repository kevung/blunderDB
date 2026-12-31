/**
 * Les images d'une vidéo lues d'un seul flux : le fichier est lu par plages, dans l'ordre, et décodé
 * par WebCodecs dans un Worker (`frameStreamWorker.js`). Une recherche du `<video>` coûte une requête
 * à chaque instant, et WebKitGTK n'en sert vite qu'en copiant toute la vidéo sur le disque ; le flux
 * ne demande que ce qu'il décode, une fois.
 *
 * Il ne remplace pas le `<video>` : il le double. `frame` rend `null` dès qu'il ne sait pas (conteneur
 * autre que MP4 / MOV, codec autre que H.264, WebCodecs absent, panne, instant au-delà des images), et
 * l'appelant demande alors l'instant au `<video>`. Une fois en panne, il ne sert plus rien.
 *
 * WebCodecs a gelé tout le processus web sur une machine : un gel ne se rattrape pas par un délai. Le
 * premier essai est donc noté avant d'être tenté et effacé dès qu'une image arrive ; une trace restée
 * d'un lancement précédent fait renoncer au flux.
 */

/** Une image demandée qui n'arrive pas dans ce délai met le flux en panne. */
const FRAME_TIMEOUT_MS = 20000;
/**
 * Écart au-delà duquel une image rendue n'est pas celle de l'instant demandé : le flux s'est trompé
 * d'horloge, et il est écarté.
 */
const MAX_LAG_US = 1e6;
/** Instants sautés de suite par le décodeur au-delà desquels il ne sert plus. */
const MISSED_RUN = 24;
/** Instants de la grille lus d'avance. */
const AHEAD = 12;
const GUARD_KEY = 'blunderdb.vision.frameStream';

/** @returns {Worker} */
const spawn = () => new Worker(new URL('./frameStreamWorker.js', import.meta.url), { type: 'module' });

/**
 * La trace de l'essai de WebCodecs, gardée d'un lancement à l'autre.
 * @typedef {{ get(): string | null, set(value: string | null): void }} Guard
 * @type {Guard}
 */
const storedGuard = {
    get: () => {
        try {
            return globalThis.localStorage?.getItem(GUARD_KEY) ?? null;
        } catch {
            return null;
        }
    },
    set: (value) => {
        try {
            if (value === null) globalThis.localStorage?.removeItem(GUARD_KEY);
            else globalThis.localStorage?.setItem(GUARD_KEY, value);
        } catch {
            // Without storage, the guard only lasts this session.
        }
    }
};

/**
 * @typedef {object} FrameStream
 * @property {(ms: number, signal?: AbortSignal) => Promise<ImageData | null>} frame l'image de l'instant
 *   `ms` (même règle que `seekTime`), ou `null` si le flux ne la donne pas ; rejette seulement sur
 *   annulation
 * @property {() => { served: number, maxLagUs: number, missed: number, lastMiss: { ms: number, got: number, want: number } | null, failure: string | null }} stats images
 *   rendues, plus grand écart entre l'instant visé et celui de l'image rendue, instants sautés par le
 *   décodeur, cause de la panne
 * @property {() => void} close
 */

/**
 * @param {string} src l'adresse du fichier, servie par plages
 * @param {object} options
 * @param {number} options.width taille des images rendues
 * @param {number} options.height
 * @param {number} options.durationMs
 * @param {number} options.phaseMs voir `seekTime`
 * @param {number} options.endMarginMs une recherche s'arrête si loin avant la fin
 * @param {number} options.stepMs la grille des instants lus d'avance
 * @param {() => Worker} [options.createWorker]
 * @param {Guard} [options.guard]
 * @returns {FrameStream}
 */
export function openFrameStream(src, { width, height, durationMs, phaseMs, endMarginMs, stepMs, createWorker = spawn, guard = storedGuard }) {
    /** @type {string | null} */
    let failure = null;
    let served = 0;
    let maxLagUs = 0;
    /** Instants que le décodeur n'a pas rendus (images sautées) : demandés au `<video>`. */
    let missed = 0;
    let missedRun = 0;
    /** Le dernier instant sauté : l'image attendue et celle reçue (µs). @type {{ ms: number, got: number, want: number } | null} */
    let lastMiss = null;
    /** @type {Map<number, ImageData | null>} */
    const ready = new Map();
    /** @type {Map<number, (image: ImageData | null) => void>} */
    const waiting = new Map();
    /** Instants rendus puis écartés : les redemander relance le flux. */
    const dropped = new Set();
    /** @type {Worker | null} */
    let worker = null;

    /** @param {string} reason @param {boolean} [hung] the worker stopped answering: the page may freeze */
    const die = (reason, hung = false) => {
        if (failure) return;
        failure = reason;
        if (!hung && guard.get() === 'trying') guard.set(null);
        worker?.terminate();
        worker = null;
        for (const resolve of waiting.values()) resolve(null);
        waiting.clear();
        ready.clear();
    };

    if (guard.get() === 'trying') failure = 'WebCodecs did not answer at a previous launch';
    else {
        try {
            worker = createWorker();
        } catch (err) {
            failure = String(err);
        }
    }
    if (worker) {
        const first = guard.get() !== 'ok';
        if (first) guard.set('trying');
        worker.onmessage = ({ data }) => {
            if (data.type === 'failed') return die(data.reason);
            if (data.type !== 'frame' && data.type !== 'none') return;
            if (data.missing) {
                missed++;
                lastMiss = { ms: data.ms, got: data.got, want: data.want };
                if (++missedRun > MISSED_RUN) return die('the decoder skips the frames asked for');
            } else if (data.type === 'frame') missedRun = 0;
            /** @type {ImageData | null} */
            let image = null;
            if (data.type === 'frame') {
                if (guard.get() !== 'ok') guard.set('ok');
                image = new ImageData(new Uint8ClampedArray(data.data), data.width, data.height);
                const lag = Math.round(Math.min(data.ms + phaseMs, durationMs - endMarginMs) * 1000) - data.us;
                if (Math.abs(lag) > MAX_LAG_US) return die(`the frame given for ${data.ms} ms is shown at ${Math.round(data.us / 1000)} ms`);
                maxLagUs = Math.max(maxLagUs, Math.abs(lag));
            }
            const resolve = waiting.get(data.ms);
            if (resolve) {
                waiting.delete(data.ms);
                resolve(image);
            } else ready.set(data.ms, image);
        };
        worker.onerror = (event) => {
            event.preventDefault?.();
            die(event.message || 'the frame worker failed');
        };
        worker.postMessage({ type: 'open', src, width, height, phaseMs, durationMs, endMarginMs, stepMs, ahead: AHEAD });
    }

    return {
        async frame(ms, signal) {
            signal?.throwIfAborted();
            if (failure || !worker) return null;
            for (const at of ready.keys()) {
                if (at < ms) {
                    ready.delete(at);
                    dropped.add(at);
                }
            }
            if (ready.has(ms)) {
                const image = /** @type {ImageData | null} */ (ready.get(ms));
                ready.delete(ms);
                dropped.add(ms);
                // Told all the same: what is read ahead follows the calls.
                worker.postMessage({ type: 'want', ms, again: false });
                if (image) served++;
                return image;
            }
            const image = await new Promise((resolve, reject) => {
                const settle = (/** @type {() => void} */ then) => {
                    clearTimeout(timer);
                    signal?.removeEventListener('abort', abort);
                    waiting.delete(ms);
                    then();
                };
                const abort = () => settle(() => reject(signal?.reason));
                const timer = setTimeout(() => settle(() => (die('no frame came in time', true), resolve(null))), FRAME_TIMEOUT_MS);
                waiting.set(ms, (img) => settle(() => resolve(img)));
                signal?.addEventListener('abort', abort);
                worker?.postMessage({ type: 'want', ms, again: dropped.delete(ms) });
            });
            dropped.add(ms);
            if (image) served++;
            return image;
        },
        stats: () => ({ served, maxLagUs, missed, lastMiss, failure }),
        close() {
            die('closed');
        }
    };
}
