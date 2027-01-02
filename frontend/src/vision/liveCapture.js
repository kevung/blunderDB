/**
 * Le direct simulé : une capture qui ne donne une image qu'une fois son instant passé à l'horloge du
 * direct, au rythme réel ou accéléré. Elle note chaque retour en arrière — une image demandée
 * derrière la plus avancée déjà vue — avec sa profondeur : c'est ce qu'un vrai direct, qui ne
 * montre chaque image qu'une fois, devrait tenir en cache. Outil du banc : l'application ne l'appelle pas.
 */

/**
 * @typedef {import('./pixels.js').Raster} Raster
 * @typedef {{ width: number, height: number, phaseMs: number, grab: (ms: number, signal?: AbortSignal) => Promise<Raster> }} Capture
 *
 * @typedef {object} LiveStats
 * @property {number} frontierMs l'instant le plus avancé demandé
 * @property {number} waitedMs le temps passé à attendre que le direct arrive à l'image demandée
 * @property {number} backs les images demandées derrière la frontière
 * @property {number} deepestMs la plus grande profondeur d'un retour
 * @property {number[]} depths la profondeur de chaque retour, en ms
 */

/**
 * @param {Capture} capture
 * @param {object} options
 * @param {number} [options.rate] instants de vidéo par instant d'horloge : 1 au rythme réel
 * @param {number} [options.startMs] l'instant de la vidéo où le direct en est quand la capture naît
 * @param {() => number} [options.now] l'horloge, en ms
 * @param {(ms: number, signal?: AbortSignal) => Promise<void>} [options.wait]
 * @returns {Capture & { stats: LiveStats, liveMs: () => number }}
 */
export function liveCapture(capture, { rate = 1, startMs = 0, now = () => performance.now(), wait = pause } = {}) {
    const origin = now();
    const liveMs = () => startMs + (now() - origin) * rate;
    /** @type {LiveStats} */
    const stats = { frontierMs: -Infinity, waitedMs: 0, backs: 0, deepestMs: 0, depths: [] };
    return {
        get width() {
            return capture.width;
        },
        get height() {
            return capture.height;
        },
        get phaseMs() {
            return capture.phaseMs;
        },
        stats,
        liveMs,
        async grab(ms, signal) {
            const ahead = ms - liveMs();
            if (ahead > 0) {
                const t = now();
                await wait(ahead / rate, signal);
                stats.waitedMs += now() - t;
            }
            if (ms < stats.frontierMs) {
                const depth = stats.frontierMs - ms;
                stats.backs++;
                stats.deepestMs = Math.max(stats.deepestMs, depth);
                stats.depths.push(depth);
            } else stats.frontierMs = ms;
            return capture.grab(ms, signal);
        }
    };
}

/** @param {number} ms @param {AbortSignal} [signal] @returns {Promise<void>} */
function pause(ms, signal) {
    return new Promise((resolve, reject) => {
        signal?.throwIfAborted();
        const done = () => {
            signal?.removeEventListener('abort', stop);
            resolve();
        };
        const id = setTimeout(done, ms);
        const stop = () => {
            clearTimeout(id);
            reject(signal?.reason);
        };
        signal?.addEventListener('abort', stop, { once: true });
    });
}
