/**
 * Images de la webview pour le banc de fidélité : les mêmes instants et la même taille que
 * l'extraction de vision-proto (`extract.py` : ffmpeg `scale=-2:480`, `fps=8`, une image sur
 * deux), lues par `<video>` → canvas. Elles sont injectées dans la chaîne Python inchangée pour
 * mesurer l'écart de source (original lu par la webview contre réencodage x264 lu par ffmpeg).
 *
 * Aucune importation : la page de banc automatique (Playwright) charge ce module seul.
 */

/** Cadence des images retenues par `extract.py` (4 img/s : `fps=8`, une image sur deux). */
export const BENCH_FPS = 4;
export const BENCH_LINES = 480;

/**
 * Taille de `scale=-2:<lines>` : la hauteur imposée, la largeur à l'échelle arrondie au pair
 * comme ffmpeg (`round(w·lines / (2·h)) · 2`), qui donne 854 et non 852 pour du 1280×720.
 * @param {number} videoWidth
 * @param {number} videoHeight
 * @param {number} [lines]
 */
export function benchFrameSize(videoWidth, videoHeight, lines = BENCH_LINES) {
    if (!(videoWidth > 0 && videoHeight > 0)) throw new Error('vision: video size unknown');
    return { width: Math.round((videoWidth * lines) / (2 * videoHeight)) * 2, height: lines };
}

/**
 * Les instants (ms) des images de `extract.py` : `k · 1000 / fps` tant qu'ils tiennent dans la
 * durée.
 * @param {number} durationS
 * @param {number} [fps]
 * @returns {number[]}
 */
export function benchFrameTimes(durationS, fps = BENCH_FPS) {
    if (!(durationS > 0) || !(fps > 0)) return [];
    const n = Math.floor(durationS * fps + 1e-9);
    /** @type {number[]} */
    const out = [];
    for (let k = 0; k <= n; k++) {
        const ms = Math.round((k * 1000) / fps);
        if (ms > durationS * 1000) break;
        out.push(ms);
    }
    return out;
}

/**
 * L'instant à demander à `<video>` pour l'image `ms`. Le filtre `fps` de ffmpeg (arrondi au
 * plus proche) retient pour le créneau `ms` la dernière image dont l'instant précède
 * `ms + ½ créneau de 8 img/s` ; un seek, lui, montre l'image dont l'instant précède la cible.
 * La phase (62 ms par défaut, juste sous 62,5) aligne l'un sur l'autre ; 0 la retire.
 * @param {number} ms
 * @param {number} [phaseMs]
 */
export function benchSeekTime(ms, phaseMs = 62) {
    return (ms + phaseMs) / 1000;
}

/**
 * @param {HTMLVideoElement} video
 * @param {number} t secondes
 * @returns {Promise<void>}
 */
function seekTo(video, t) {
    return new Promise((resolve, reject) => {
        const done = () => {
            video.removeEventListener('seeked', done);
            video.removeEventListener('error', fail);
            resolve();
        };
        const fail = () => {
            video.removeEventListener('seeked', done);
            video.removeEventListener('error', fail);
            reject(new Error('vision: seek failed'));
        };
        video.addEventListener('seeked', done);
        video.addEventListener('error', fail);
        video.currentTime = t;
    });
}

/**
 * Lit chaque instant de `times` (ms) et passe l'image à `write` en PNG base64 (sans préfixe
 * `data:`), taille `benchFrameSize`, lissage du canvas au plus fin. La vidéo est mise en pause ;
 * l'instant courant est rendu à la fin.
 * @param {object} options
 * @param {HTMLVideoElement} options.video
 * @param {readonly number[]} options.times
 * @param {(ms: number, base64Png: string) => Promise<void> | void} options.write
 * @param {number} [options.phaseMs]
 * @param {(done: number, total: number) => void} [options.onProgress]
 * @param {AbortSignal} [options.signal]
 * @param {(width: number, height: number) => HTMLCanvasElement} [options.createCanvas]
 * @returns {Promise<number>} le nombre d'images écrites
 */
export async function exportBenchFrames({ video, times, write, phaseMs = 62, onProgress = () => {}, signal, createCanvas }) {
    const { width, height } = benchFrameSize(video.videoWidth, video.videoHeight);
    const canvas = createCanvas ? createCanvas(width, height) : Object.assign(document.createElement('canvas'), { width, height });
    const ctx = /** @type {CanvasRenderingContext2D | null} */ (canvas.getContext('2d'));
    if (!ctx) throw new Error('vision: no 2d context');
    ctx.imageSmoothingEnabled = true;
    ctx.imageSmoothingQuality = 'high';
    const back = video.currentTime;
    video.pause();
    let n = 0;
    try {
        for (const ms of times) {
            if (signal?.aborted) break;
            await seekTo(video, benchSeekTime(ms, phaseMs));
            ctx.drawImage(video, 0, 0, width, height);
            await write(ms, canvas.toDataURL('image/png').slice('data:image/png;base64,'.length));
            n++;
            onProgress(n, times.length);
        }
    } finally {
        video.currentTime = back;
    }
    return n;
}
