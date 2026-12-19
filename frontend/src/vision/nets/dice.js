/**
 * La chaîne des dés mesurée par la campagne : l'image est ramenée à une échelle où un dé fait
 * toujours la même taille, le détecteur rend une carte dont on soustrait le fond médian, et les
 * huit plus hauts pics sont lus. Sans DOM : s'exécute dans un Worker comme dans un test.
 */

import { cropAround, halve, scaledLuma } from '../pixels.js';

/**
 * @typedef {import('../pixels.js').Raster} Raster
 * @typedef {{ data: Float32Array, width: number, height: number }} DiceMap
 * @typedef {object} DiceReading
 * @property {Float32Array} peaks huit pics (x, y, hauteur), du plus haut au plus bas, en pixels de
 *   l'image d'origine
 * @property {Float32Array} logp huit fois sept log-probabilités : les valeurs 1 à 6, puis le rejet
 */

/** Les réseaux de la chaîne et leur version : un cache de lectures ne vaut que pour eux. */
export const DICE_MODELS = /** @type {const} */ ({ 'dice-detector': 0, 'dice-reader-a': 0, 'dice-reader-b': 0 });

/** Pics gardés par image. */
export const PEAKS = 8;
/** Valeurs par pic, le rejet compris. */
export const CLASSES = 7;

/** Les rayons de pion essayés, en pixels de l'image ; l'échelle de travail en fait 20 pixels. */
export const RADII = [12, 14, 16, 18, 20, 22, 24, 26, 28, 30, 32, 34, 38];
const WORKING_RADIUS = 20;

/** Poids du rejet dans le choix des deux pics qui notent un rayon. */
const REJECT_WEIGHT = 0.05;

const f = Math.fround;

/** Somme en float32 dans l'ordre de numpy, par moitiés à partir de huit valeurs. @param {number[]} v */
function sum32(v) {
    if (v.length < 8) return v.reduce((s, x) => f(s + x), 0);
    const head = f(f(f(v[0] + v[1]) + f(v[2] + v[3])) + f(f(v[4] + v[5]) + f(v[6] + v[7])));
    return v.slice(8).reduce((s, x) => f(s + x), head);
}

/**
 * Les pics d'une carte moins son fond, en cases. Chaque pic efface ses voisins immédiats ; sa
 * position est le barycentre de ces neuf cases.
 * @param {DiceMap} map @param {Float32Array} background
 */
function findPeaks({ data, width, height }, background) {
    const left = data.map((v, i) => Math.min(Math.max(f(v - background[i]), 0), 1));
    const peaks = [];
    for (let n = 0; n < PEAKS; n++) {
        let top = 0;
        for (let i = 1; i < left.length; i++) if (left[i] > left[top]) top = i;
        const cx = top % width;
        const cy = (top - cx) / width;
        const value = left[top];
        /** @type {number[]} */
        const weights = [];
        let sx = 0;
        let sy = 0;
        for (let y = Math.max(cy - 1, 0); y < Math.min(cy + 2, height); y++)
            for (let x = Math.max(cx - 1, 0); x < Math.min(cx + 2, width); x++) {
                const w = Math.max(left[y * width + x], f(1e-6));
                weights.push(w);
                sx += x * w;
                sy += y * w;
                left[y * width + x] = -1;
            }
        const total = sum32(weights);
        peaks.push({ x: sx / total, y: sy / total, value });
    }
    return peaks;
}

/** Médiane de cases homologues ; la moyenne des deux du milieu quand le nombre est pair. @param {Float32Array[]} maps */
export function medianMap(maps) {
    const row = new Float32Array(maps.length);
    const middle = maps.length >> 1;
    return maps[0].map((_, i) => {
        for (let k = 0; k < maps.length; k++) row[k] = maps[k][i];
        row.sort();
        return maps.length % 2 ? row[middle] : f(f(row[middle - 1] + row[middle]) / 2);
    });
}

/**
 * La note d'un rayon sur un échantillon d'images : au troisième quartile, la certitude que les deux
 * pics retenus portent bien chacun une valeur.
 * @param {DiceReading[]} readings
 */
export function scoreRadius(readings) {
    const scores = readings
        .map(({ peaks, logp }) => {
            const reject = Array.from({ length: PEAKS }, (_, i) => Math.exp(logp[i * CLASSES + CLASSES - 1]));
            const rank = reject.map((r, i) => Math.log(Math.max(peaks[i * 3 + 2], 1e-3)) - REJECT_WEIGHT * Math.log(Math.max(r, 1e-6)));
            const [first, second] = rank.map((_, i) => i).sort((a, b) => rank[b] - rank[a]);
            return 1 - Math.max(reject[first], reject[second]);
        })
        .sort((a, b) => a - b);
    const at = 0.75 * (scores.length - 1);
    const low = Math.floor(at);
    return scores[low] + (at - low) * (scores[Math.min(low + 1, scores.length - 1)] - scores[low]);
}

/**
 * @param {{ detector: import('./models.js').DiceDetector, reader: import('./models.js').DiceReader }} models
 */
export function createDiceChain({ detector, reader }) {
    const size = reader.width;
    const crops = new Uint8Array(PEAKS * size * size);
    /** Pixels de l'échelle de travail par case : la carte voit l'image à mi-échelle. */
    const cell = detector.stride * 2;
    return {
        /** L'image à l'échelle de travail d'un rayon. @param {Raster} image RGBA @param {number} radius @returns {Raster} */
        scale: (image, radius) => scaledLuma(image, WORKING_RADIUS / radius),
        /** @param {Raster} luma @returns {DiceMap} */
        detect(luma) {
            const half = halve(luma);
            return detector.detect(half.data, half.width, half.height);
        },
        /** @param {Raster} luma @param {DiceMap} map @param {Float32Array} background @param {number} radius @returns {DiceReading} */
        read(luma, map, background, radius) {
            const scale = f(WORKING_RADIUS / radius);
            const peaks = new Float32Array(PEAKS * 3);
            findPeaks(map, background).forEach(({ x, y, value }, i) => {
                const px = x * cell + cell / 2;
                const py = y * cell + cell / 2;
                cropAround(luma, px, py, size, crops, i * size * size);
                peaks.set([f(px) / scale, f(py) / scale, value], i * 3);
            });
            return { peaks, logp: reader.read(crops) };
        }
    };
}
