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
const ATTEMPTS = 6;
/** Pause avant la deuxième recherche, doublée à chaque nouvelle. */
const RETRY_MS = 100;
/** Pour savoir si les images s'arrêtent à un instant, on en cherche plus loin, puis avant. */
const PROBES = 8;
const PROBE_ATTEMPTS = 2;
/** Instants sondés un à un juste après, avant de s'espacer jusqu'à la fin. */
const NEAR_PROBES = 12;
/** Le plus clair des pixels d'une image noire : au-delà, il y a quelque chose à voir. */
const BLACK_LEVEL = 8;
/** Éléments ouverts de suite pour une panne qui dure, avant de rendre la main. */
const RENEWALS = 3;
/** Images rendues d'affilée qui font d'une panne une affaire close : la suivante est une autre. */
const SETTLED_IMAGES = 10;
/** Instants illisibles de suite au-delà desquels la vidéo ne se lit plus. */
const UNREADABLE_RUN = 8;

/**
 * Aucune image à cet instant. `reason` dit si c'est un fait de la vidéo, que l'appelant peut mettre
 * de côté (`black` : elle est noire ; `ended` : ses images s'arrêtent avant, le son durant plus
 * longtemps ; `unreadable` : aucun élément n'arrive à le lire, alors qu'ils en lisent d'autres), ou une
 * panne (`unpainted` : le navigateur n'a rien peint).
 */
export class BlackFrameError extends Error {
    /** @param {number} ms @param {'black' | 'ended' | 'unreadable' | 'unpainted'} reason */
    constructor(ms, reason) {
        super(
            {
                black: `vision: the video is black at ${ms} ms`,
                ended: `vision: the video has no frame left at ${ms} ms`,
                unreadable: `vision: the video cannot be read at ${ms} ms`,
                unpainted: `vision: no frame was painted at ${ms} ms`
            }[reason]
        );
        this.name = 'BlackFrameError';
        this.ms = ms;
        this.reason = reason;
    }
}

/** La vidéo n'est pas restée à l'instant demandé : elle est lue ou déplacée par ailleurs. */
export class VideoBusyError extends Error {
    /** @param {number} ms @param {number} currentTime */
    constructor(ms, currentTime) {
        super(`vision: the video was played or moved by someone else while reading ${ms} ms (now at ${Math.round(currentTime * 1000)} ms)`);
        this.name = 'VideoBusyError';
        this.ms = ms;
    }
}

/**
 * L'élément est tombé, ou ne répond plus : rien de ce qu'il montre ensuite ne dit quoi que ce soit de
 * la vidéo.
 */
export class VideoFailedError extends Error {
    /** @param {string} what @param {HTMLVideoElement} video */
    constructor(what, video) {
        super(`vision: ${what} at ${Math.round(video.currentTime * 1000)} ms${video.error ? ` (${video.error.code}: ${video.error.message})` : ''}`);
        this.name = 'VideoFailedError';
    }
}

/** La vidéo ne se laisse pas lire, par opposition à ce qui se fait de ses images. @param {unknown} err */
export const isVideoFailure = (err) => err instanceof VideoFailedError || err instanceof VideoBusyError || err instanceof BlackFrameError;

/**
 * Taille des images lues : le petit côté à 480, l'autre à l'échelle, arrondi au pair comme ffmpeg
 * (`scale=-2:480`, qui donne 854 et non 852 pour du 1280×720). Les images portrait de la campagne
 * sont une vidéo de 480×640 prise telle quelle : 480 y est la largeur.
 * @param {number} videoWidth
 * @param {number} videoHeight
 * @param {number} [lines]
 */
export function frameSize(videoWidth, videoHeight, lines = FRAME_LINES) {
    if (!(videoWidth > 0 && videoHeight > 0)) throw new Error('vision: video size unknown');
    const other = (/** @type {number} */ long, /** @type {number} */ short) => Math.round((long * lines) / (2 * short)) * 2;
    return videoWidth < videoHeight ? { width: lines, height: other(videoHeight, videoWidth) } : { width: other(videoWidth, videoHeight), height: lines };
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
        const fail = () => end(() => reject(new VideoFailedError('the seek failed', video)));
        const abort = () => end(() => reject(signal?.reason));
        const timer = setTimeout(() => end(() => reject(new VideoFailedError('the seek timed out', video))), SEEK_TIMEOUT_MS);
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

/** `count` instants (ms) régulièrement répartis de `from` compris à `to` exclu. @param {number} from @param {number} to @param {number} count */
const spread = (from, to, count) => Array.from({ length: to > from ? count : 0 }, (_, i) => Math.floor(from + ((to - from) * i) / count));

/** Les instants à sonder après `ms`. @param {number} ms @param {number} durationMs */
function later(ms, durationMs) {
    const step = 1000 / FRAME_RATE;
    const near = Array.from({ length: NEAR_PROBES }, (_, i) => ms + (i + 1) * step).filter((t) => t < durationMs);
    return [...near, ...spread(ms + (NEAR_PROBES + 1) * step, durationMs, PROBES)];
}

/** @param {number} width @param {number} height */
const pageCanvas = (width, height) => Object.assign(document.createElement('canvas'), { width, height });

/**
 * Ce que montre l'image, et son empreinte (FNV-1a des pixels) : deux empreintes différentes sont
 * deux images différentes ; deux égales, sans doute la même.
 * @param {Uint8ClampedArray} data @returns {{ look: 'unpainted' | 'black' | 'ok', print: number }}
 */
function content(data) {
    let bright = false;
    let print = 0x811c9dc5;
    for (let i = 0; i < data.length; i += 4) {
        if (data[i + 3] !== 255) return { look: 'unpainted', print: 0 };
        bright ||= data[i] > BLACK_LEVEL || data[i + 1] > BLACK_LEVEL || data[i + 2] > BLACK_LEVEL;
        print = Math.imul(print ^ (data[i] | (data[i + 1] << 8) | (data[i + 2] << 16)), 0x01000193);
    }
    return { look: bright ? 'ok' : 'black', print };
}

/**
 * Le preneur d'images d'une vidéo. Ce que l'appelant doit garantir :
 *
 * - un `<video>` à lui seul : il le met en pause et déplace son instant. Lu ou déplacé par ailleurs,
 *   l'élément fait rejeter par `VideoBusyError` ;
 * - cet élément dans le document et à l'écran, éventuellement sous `visibility: hidden`. WebKitGTK
 *   ne peint que ce qui est dans la fenêtre : hors du document, déplacé hors de la fenêtre ou en
 *   `display: none`, aucune image n'en sort (`BlackFrameError`, `unpainted`) ;
 * - un seul preneur par élément : les appels à `grab` s'attendent entre eux, pas d'un preneur à
 *   l'autre.
 *
 * Un élément tombé en panne ne s'en remet pas, alors qu'un neuf lit le même instant : avec `renew`, il
 * est remplacé et l'instant redemandé, `RENEWALS` fois de suite au plus.
 *
 * @param {HTMLVideoElement} first métadonnées chargées
 * @param {object} [options]
 * @param {number} [options.phaseMs]
 * @param {(width: number, height: number) => HTMLCanvasElement} [options.createCanvas]
 * @param {(cause: unknown, signal?: AbortSignal) => Promise<HTMLVideoElement>} [options.renew] se défait de
 *   l'élément en place et en ouvre un autre sur la même vidéo, métadonnées chargées
 */
export function createFrameCapture(first, { phaseMs = FRAME_PHASE_MS, createCanvas = pageCanvas, renew } = {}) {
    let video = first;
    const { duration } = video;
    const { width, height } = frameSize(video.videoWidth, video.videoHeight);
    const canvas = createCanvas(width, height);
    const context = /** @type {CanvasRenderingContext2D | null} */ (canvas.getContext('2d', { willReadFrequently: true }));
    if (!context) throw new Error('vision: no 2d context');
    const ctx = context;
    ctx.imageSmoothingEnabled = true;
    ctx.imageSmoothingQuality = 'high';
    /** @type {Promise<unknown>} */
    let last = Promise.resolve();
    /** Le premier instant connu sans plus d'image (ms). */
    let end = Infinity;
    /** Ce qui a mis l'élément en place hors d'usage. @type {unknown} */
    let broken = null;
    let renewals = 0;
    let images = 0;
    /** Le dernier instant rendu. @type {number | null} */
    let lastRead = null;
    let unreadable = 0;
    /** L'empreinte de l'image que l'élément montre, quand on la connaît. @type {number | null} */
    let shownPrint = null;

    /** Un élément neuf. @param {unknown} cause @param {AbortSignal} [signal] */
    async function replace(cause, signal) {
        broken = cause;
        images = 0;
        while (renew && renewals < RENEWALS) {
            renewals++;
            try {
                video = await renew(broken, signal);
                shownPrint = null;
                broken = null;
                return;
            } catch (err) {
                // Stopped by the caller, the opening says nothing of the video.
                if (signal?.aborted) renewals--;
                signal?.throwIfAborted();
                broken = err;
            }
        }
        // The next request is a new one, with its own replacements.
        renewals = 0;
        throw broken;
    }

    /** `attempt`, l'élément tombé en route étant remplacé. @param {number} ms @param {number} attempts @param {AbortSignal} [signal] */
    async function picture(ms, attempts, signal) {
        for (;;) {
            if (broken) await replace(broken, signal);
            try {
                const image = await attempt(ms, attempts, signal);
                if (++images >= SETTLED_IMAGES) renewals = 0;
                return image;
            } catch (err) {
                const failed = err instanceof VideoFailedError ? err : video.error && new VideoFailedError('the video failed', video);
                if (!failed || signal?.aborted) throw err;
                if (!renew) throw failed;
                broken = failed;
            }
        }
    }

    /**
     * L'image peinte sur le canvas, lue.
     * @returns {{ image: ImageData, look: 'unpainted' | 'black' | 'ok', print: number }}
     */
    function draw() {
        // Nothing painted must not read as the previous frame.
        ctx.clearRect(0, 0, width, height);
        ctx.drawImage(video, 0, 0, width, height);
        const image = ctx.getImageData(0, 0, width, height);
        return { image, ...content(image.data) };
    }

    /**
     * L'image de l'instant `ms`, en au plus `attempts` recherches, de plus en plus espacées : une
     * machine chargée peut mettre des secondes à peindre.
     *
     * Attendre la présentation coûte un tour d'affichage par image, et le délai entier quand la page
     * n'en signale pas. L'image lue dès `seeked` est gardée si elle n'est pas celle que l'élément
     * montrait avant la recherche : un affichage en retard ne peut montrer que celle-là. Identique,
     * noire ou vide, elle est relue après la présentation, comme avant.
     * @param {number} ms @param {number} attempts @param {AbortSignal} [signal] @returns {Promise<ImageData>}
     */
    async function attempt(ms, attempts, signal) {
        const t = Math.min(seekTime(ms, phaseMs), duration - END_MARGIN);
        let seen = '';
        for (let n = 0; n < attempts; n++) {
            if (n > 0) await pause(RETRY_MS * 2 ** (n - 1));
            signal?.throwIfAborted();
            video.pause();
            const before = shownPrint;
            // Until this seek is drawn, what the element shows is unknown.
            shownPrint = null;
            const presented = presentation(video, t);
            let drawn;
            try {
                const arrived = settled(video, signal);
                video.currentTime = t;
                await arrived;
                if (video.seeking || Math.abs(video.currentTime - t) > 1e-3) {
                    seen = 'moved';
                    continue;
                }
                drawn = before === null ? null : draw();
                if (!drawn || drawn.look !== 'ok' || drawn.print === before) {
                    await presented.expire();
                    if (video.seeking || Math.abs(video.currentTime - t) > 1e-3) {
                        seen = 'moved';
                        continue;
                    }
                    drawn = draw();
                }
            } finally {
                presented.cancel();
            }
            shownPrint = drawn.print;
            const last = seen;
            seen = drawn.look;
            if (seen === 'ok') return drawn.image;
            // Read twice alike, a black frame is the video's own.
            if (seen === 'black' && last === 'black') throw new BlackFrameError(ms, 'black');
        }
        throw seen === 'moved' ? new VideoBusyError(ms, video.currentTime) : new BlackFrameError(ms, 'unpainted');
    }

    /** Un de ces instants montre-t-il quelque chose ? @param {number[]} instants @param {AbortSignal} [signal] */
    async function anyPainted(instants, signal) {
        for (const ms of instants) {
            const painted = await picture(ms, PROBE_ATTEMPTS, signal).then(
                () => true,
                (err) => {
                    if (err instanceof BlackFrameError) return err.reason === 'black';
                    throw err;
                }
            );
            if (painted) return true;
        }
        return false;
    }

    /** @param {number} ms @param {AbortSignal} [signal] @returns {Promise<ImageData>} */
    async function take(ms, signal) {
        if (ms >= end) throw new BlackFrameError(ms, 'ended');
        for (let confirmed = false, renewed = false; ;) {
            try {
                return await picture(ms, ATTEMPTS, signal);
            } catch (err) {
                if (!(err instanceof BlackFrameError) || err.reason !== 'unpainted') throw err;
                // A frame further on: this one is missing in the middle, and gets a last chance.
                if (await anyPainted(later(ms, Math.min(duration * 1000, end)), signal)) return picture(ms, ATTEMPTS, signal);
                // None before either: the browser has stopped painting, which must not pass for a
                // short video.
                const paints = await anyPainted(spread(0, ms, PROBES), signal);
                if (!paints && (!renew || renewed)) throw err;
                if (paints && confirmed) {
                    end = ms;
                    throw new BlackFrameError(ms, 'ended');
                }
                // An earlier frame shows that the browser paints now, not that it did while the
                // others were sought: the end takes a second round, between two such frames, and
                // from an element that has shown nothing yet.
                confirmed = paints;
                if (renew && !renewed) {
                    renewed = true;
                    await replace(err, signal);
                }
            }
        }
    }

    /**
     * `take`, une panne qui tient à l'instant n'étant pas celle de la vidéo : un autre instant se lit,
     * et celui-là, redemandé, met de nouveau en panne tous les éléments.
     * @param {number} ms @param {AbortSignal} [signal] @returns {Promise<ImageData>}
     */
    async function read(ms, signal) {
        for (let again = false; ; again = true) {
            try {
                const image = await take(ms, signal);
                lastRead = ms;
                unreadable = 0;
                return image;
            } catch (err) {
                signal?.throwIfAborted();
                if (!renew || !(err instanceof VideoFailedError)) throw err;
                if (again && ++unreadable <= UNREADABLE_RUN) throw new BlackFrameError(ms, 'unreadable');
                if (again) throw err;
                const elsewhere = lastRead ?? (ms < duration * 500 ? duration * 500 : 0);
                // One new element tells: a video that no longer reads anywhere is not to be waited for twice.
                renewals = RENEWALS - 1;
                if (!(await anyPainted([elsewhere], signal).catch(() => false))) throw err;
            }
        }
    }

    return {
        width,
        height,
        phaseMs,
        /** La dernière image rendue, telle que dessinée. */
        canvas,
        /**
         * L'image de l'instant `ms`, en RGBA ; les appels se suivent, jamais deux recherches à la
         * fois. Rejette par `BlackFrameError` s'il n'y en a pas, par `VideoBusyError` si la vidéo ne
         * reste pas en place.
         * @param {number} ms @param {AbortSignal} [signal] @returns {Promise<ImageData>}
         */
        grab(ms, signal) {
            const image = last.then(() => read(ms, signal));
            last = image.catch(() => {});
            return image;
        }
    };
}
