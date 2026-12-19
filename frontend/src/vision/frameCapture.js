/**
 * Les images d'une vidéo à des instants choisis, pour les passes qui la lisent en entier : mêmes
 * instants et même taille que l'extraction de la campagne (`extract.py` : ffmpeg `scale=-2:480`,
 * `fps=8`, une image sur deux), puisque les réseaux ont appris dessus.
 *
 * Une image n'est rendue que si elle est bien celle de l'instant demandé. Sous WebKitGTK, deux
 * recherches qui se chevauchent décalent tout : le `seeked` de la première arrive pendant que la
 * seconde vide l'affichage, `drawImage` ne peint alors rien, et l'appelant qui enchaîne sur ce
 * signal garde ce retard jusqu'à la fin. D'où une recherche à la fois, un canvas effacé avant
 * chaque dessin et le contrôle de ce qui a été peint.
 *
 * Aucune importation : la page de banc automatique charge ce module par son URL.
 */

/** Cadence des images retenues par `extract.py`. */
export const FRAME_RATE = 4;
export const FRAME_LINES = 480;

/** Juste sous la moitié d'un créneau de 8 img/s (voir `seekTime`). */
export const FRAME_PHASE_MS = 62;

/** Attente d'une recherche, avant de la déclarer perdue. */
const SEEK_TIMEOUT_MS = 10000;
/**
 * Attente de la présentation après `seeked`. Une page masquée n'en signale aucune : passé ce
 * délai, l'image est lue quand même, et contrôlée.
 */
const PRESENT_TIMEOUT_MS = 150;
/** La durée d'une image à 8 img/s : l'image montrée à `t` a commencé au plus tôt tout ce temps avant. */
const FRAME_SPAN = 0.125;
/** Une recherche jusqu'à la durée elle-même ne montre rien : on s'arrête dans la dernière image. */
const END_MARGIN = 0.01;
const ATTEMPTS = 5;
const RETRY_MS = 100;
/** Le plus clair des pixels d'une image noire : au-delà, il y a quelque chose à voir. */
const BLACK_LEVEL = 8;

/** Aucune image lisible à cet instant. */
export class BlackFrameError extends Error {
    /** @param {number} ms @param {boolean} painted vrai si la vidéo elle-même est noire, faux si le navigateur n'a rien peint */
    constructor(ms, painted) {
        super(painted ? `vision: the video is black at ${ms} ms` : `vision: no frame was painted at ${ms} ms`);
        this.name = 'BlackFrameError';
        this.ms = ms;
        this.painted = painted;
    }
}

/**
 * Taille de `scale=-2:<lines>` : la hauteur imposée, la largeur à l'échelle arrondie au pair
 * comme ffmpeg (`round(w·lines / (2·h)) · 2`), qui donne 854 et non 852 pour du 1280×720.
 * @param {number} videoWidth
 * @param {number} videoHeight
 * @param {number} [lines]
 */
export function frameSize(videoWidth, videoHeight, lines = FRAME_LINES) {
    if (!(videoWidth > 0 && videoHeight > 0)) throw new Error('vision: video size unknown');
    return { width: Math.round((videoWidth * lines) / (2 * videoHeight)) * 2, height: lines };
}

/**
 * Les instants (ms) des images de `extract.py` : `k · 1000 / fps` strictement avant la fin, où
 * il n'y a plus d'image.
 * @param {number} durationS
 * @param {number} [fps]
 * @returns {number[]}
 */
export function frameTimes(durationS, fps = FRAME_RATE) {
    if (!(durationS > 0) || !(fps > 0)) return [];
    /** @type {number[]} */
    const out = [];
    for (let ms = 0; ms < durationS * 1000; ms = Math.round((out.length * 1000) / fps)) out.push(ms);
    return out;
}

/**
 * L'instant à demander à `<video>` pour l'image `ms`. Le filtre `fps` de ffmpeg (arrondi au
 * plus proche) retient pour le créneau `ms` la dernière image dont l'instant précède
 * `ms + ½ créneau de 8 img/s` ; un seek, lui, montre l'image dont l'instant précède la cible.
 * La phase aligne l'un sur l'autre ; 0 la retire.
 * @param {number} ms
 * @param {number} [phaseMs]
 */
export function seekTime(ms, phaseMs = FRAME_PHASE_MS) {
    return (ms + phaseMs) / 1000;
}

/** @param {number} ms */
const pause = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * La fin de la recherche en cours.
 * @param {HTMLVideoElement} video @param {AbortSignal} [signal] @returns {Promise<void>}
 */
function settled(video, signal) {
    return new Promise((resolve, reject) => {
        const end = (/** @type {() => void} */ settle) => {
            clearTimeout(timer);
            video.removeEventListener('seeked', done);
            video.removeEventListener('error', fail);
            signal?.removeEventListener('abort', abort);
            settle();
        };
        // `seeked` may be the one of an earlier seek, the element still being busy with ours.
        const done = () => void (video.seeking || end(resolve));
        const fail = () => end(() => reject(new Error('vision: seek failed')));
        const abort = () => end(() => reject(signal?.reason));
        const timer = setTimeout(() => end(() => reject(new Error('vision: seek timed out'))), SEEK_TIMEOUT_MS);
        video.addEventListener('seeked', done);
        video.addEventListener('error', fail);
        signal?.addEventListener('abort', abort);
    });
}

/**
 * La présentation de l'image de l'instant `t`, ou la fin du délai ; `expire` l'arme.
 * @param {HTMLVideoElement} video @param {number} t
 */
function presentation(video, t) {
    if (typeof video.requestVideoFrameCallback !== 'function') return { expire: () => pause(PRESENT_TIMEOUT_MS), cancel: () => {} };
    let handle = 0;
    const shown = new Promise((resolve) => {
        const next = () => {
            handle = video.requestVideoFrameCallback((_now, { mediaTime }) => {
                // A frame of the instant before can still be delivered once the seek has begun.
                if (t - mediaTime < FRAME_SPAN && mediaTime - t < FRAME_SPAN / 2) resolve(undefined);
                else next();
            });
        };
        next();
    });
    return { expire: () => Promise.race([shown, pause(PRESENT_TIMEOUT_MS)]), cancel: () => video.cancelVideoFrameCallback(handle) };
}

/** @param {number} width @param {number} height */
const pageCanvas = (width, height) => Object.assign(document.createElement('canvas'), { width, height });

/** @param {Uint8ClampedArray} data @returns {'unpainted' | 'black' | 'ok'} */
function content(data) {
    let bright = false;
    for (let i = 0; i < data.length; i += 4) {
        if (data[i + 3] !== 255) return 'unpainted';
        bright ||= data[i] > BLACK_LEVEL || data[i + 1] > BLACK_LEVEL || data[i + 2] > BLACK_LEVEL;
    }
    return bright ? 'ok' : 'black';
}

/**
 * Le preneur d'images d'une vidéo. Il la met en pause et déplace son instant : il lui faut un
 * élément à lui seul. WebKitGTK ne peint que ce qui est dans la fenêtre : l'élément doit être dans
 * le document, à l'écran, éventuellement sous `visibility: hidden`. Hors du document, déplacé hors
 * de la fenêtre ou en `display: none`, aucune image n'en sort.
 *
 * @param {HTMLVideoElement} video métadonnées chargées
 * @param {{ phaseMs?: number, createCanvas?: (width: number, height: number) => HTMLCanvasElement }} [options]
 */
export function createFrameCapture(video, { phaseMs = FRAME_PHASE_MS, createCanvas = pageCanvas } = {}) {
    const { width, height } = frameSize(video.videoWidth, video.videoHeight);
    const canvas = createCanvas(width, height);
    const context = /** @type {CanvasRenderingContext2D | null} */ (canvas.getContext('2d', { willReadFrequently: true }));
    if (!context) throw new Error('vision: no 2d context');
    const ctx = context;
    ctx.imageSmoothingEnabled = true;
    ctx.imageSmoothingQuality = 'high';
    /** @type {Promise<unknown>} */
    let last = Promise.resolve();

    /** @param {number} t @param {AbortSignal} [signal] */
    async function show(t, signal) {
        const presented = presentation(video, t);
        try {
            const arrived = settled(video, signal);
            video.currentTime = t;
            await arrived;
            await presented.expire();
        } finally {
            presented.cancel();
        }
    }

    /** @param {number} ms @param {AbortSignal} [signal] @returns {Promise<ImageData>} */
    async function take(ms, signal) {
        const t = Math.min(seekTime(ms, phaseMs), video.duration - END_MARGIN);
        let black = false;
        for (let attempt = 1; attempt <= ATTEMPTS; attempt++) {
            signal?.throwIfAborted();
            await show(t, signal);
            if (!video.seeking && Math.abs(video.currentTime - t) < 1e-3) {
                // Nothing painted must not read as the previous frame.
                ctx.clearRect(0, 0, width, height);
                ctx.drawImage(video, 0, 0, width, height);
                const image = ctx.getImageData(0, 0, width, height);
                const seen = content(image.data);
                if (seen === 'ok') return image;
                // Read twice alike, a black frame is the video's own.
                if (seen === 'black' && black) throw new BlackFrameError(ms, true);
                black = seen === 'black';
            }
            await pause(RETRY_MS);
        }
        throw new BlackFrameError(ms, false);
    }

    return {
        width,
        height,
        /** La dernière image rendue, telle que dessinée. */
        canvas,
        /**
         * L'image de l'instant `ms`, en RGBA ; les appels se suivent, jamais deux recherches à la
         * fois. Rejette par `BlackFrameError` si elle est noire ou n'a pas été peinte.
         * @param {number} ms @param {AbortSignal} [signal] @returns {Promise<ImageData>}
         */
        grab(ms, signal) {
            video.pause();
            const image = last.then(() => take(ms, signal));
            last = image.catch(() => {});
            return image;
        }
    };
}
