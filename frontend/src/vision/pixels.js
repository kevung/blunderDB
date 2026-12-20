/**
 * Les opérations d'image de la chaîne des dés, arrondis compris : les réseaux ont appris sur ce que
 * rend OpenCV (`resize`, `cvtColor`, `warpAffine`), et un niveau de gris de différence déplace
 * leurs sorties. Entrée RGBA (celle d'un canvas), sortie en luminance 8 bits.
 */

/**
 * @typedef {{ data: Uint8Array | Uint8ClampedArray, width: number, height: number }} Raster
 *   quatre octets par pixel (RGBA) ou un seul (luminance), selon la fonction
 */

/** Arrondi au plus proche, les demis vers le pair. @param {number} v */
export function roundHalfEven(v) {
    const r = Math.round(v);
    return r - v === 0.5 && r % 2 !== 0 ? r - 1 : r;
}

/** Luminance en virgule fixe sur 15 bits. @param {number} r @param {number} g @param {number} b */
const luma = (r, g, b) => (9798 * r + 19235 * g + 3735 * b + 16384) >> 15;

/**
 * Les deux échantillons voisins et leurs poids sur 11 bits, par position de sortie.
 *
 * @param {number} size @param {number} source @param {number} step
 * @param {boolean} snap hors de l'image, tout le poids va au bord ; sinon la fraction est gardée,
 *   les deux voisins étant le bord : OpenCV fait l'un en largeur et l'autre en hauteur, et
 *   l'arrondi en dépend
 */
function linearTaps(size, source, step, snap) {
    const low = new Int32Array(size);
    const high = new Int32Array(size);
    const weightLow = new Int32Array(size);
    const weightHigh = new Int32Array(size);
    for (let i = 0; i < size; i++) {
        const at = Math.fround((i + 0.5) * step - 0.5);
        const cell = Math.floor(at);
        const part = snap && (cell < 0 || cell >= source - 1) ? 0 : at - cell;
        low[i] = Math.min(Math.max(cell, 0), source - 1);
        high[i] = Math.min(Math.max(cell + 1, 0), source - 1);
        weightLow[i] = roundHalfEven(Math.fround(1 - part) * 2048);
        weightHigh[i] = roundHalfEven(part * 2048);
    }
    return { low, high, weightLow, weightHigh };
}

/** Agrandissement bilinéaire. @param {Raster} image @param {number} width @param {number} height @param {number} step */
function enlarge({ data, width: w, height: h }, width, height, step) {
    const x = linearTaps(width, w, step, true);
    const y = linearTaps(height, h, step, false);
    const out = new Uint8Array(width * height);
    let top = new Int32Array(width * 3);
    let bottom = new Int32Array(width * 3);
    let topRow = -1;
    let bottomRow = -1;
    const fill = (/** @type {Int32Array} */ line, /** @type {number} */ row) => {
        const start = row * w * 4;
        for (let i = 0, d = 0; i < width; i++, d += 3) {
            const p = start + x.low[i] * 4;
            const q = start + x.high[i] * 4;
            const a = x.weightLow[i];
            const b = x.weightHigh[i];
            line[d] = (data[p] * a + data[q] * b) >> 4;
            line[d + 1] = (data[p + 1] * a + data[q + 1] * b) >> 4;
            line[d + 2] = (data[p + 2] * a + data[q + 2] * b) >> 4;
        }
    };
    for (let j = 0, o = 0; j < height; j++) {
        if (topRow !== y.low[j]) {
            if (bottomRow === y.low[j]) {
                [top, bottom] = [bottom, top];
                bottomRow = -1;
            } else fill(top, y.low[j]);
            topRow = y.low[j];
        }
        if (bottomRow !== y.high[j]) fill(bottom, (bottomRow = y.high[j]));
        const a = y.weightLow[j];
        const b = y.weightHigh[j];
        for (let i = 0, d = 0; i < width; i++, d += 3)
            out[o++] = luma(
                (((a * top[d]) >> 16) + ((b * bottom[d]) >> 16) + 2) >> 2,
                (((a * top[d + 1]) >> 16) + ((b * bottom[d + 1]) >> 16) + 2) >> 2,
                (((a * top[d + 2]) >> 16) + ((b * bottom[d + 2]) >> 16) + 2) >> 2
            );
    }
    return { data: out, width, height };
}

/**
 * Par position de sortie, les échantillons couverts et la part de chacun.
 * @param {number} size @param {number} source @param {number} step
 */
function areaTaps(size, source, step) {
    const taps = [];
    for (let i = 0; i < size; i++) {
        const from = i * step;
        const to = from + step;
        const covered = Math.min(step, source - from);
        const last = Math.min(Math.floor(to), source - 1);
        const first = Math.min(Math.ceil(from), last);
        /** @type {number[]} */
        const weights = [];
        let start = first;
        if (first - from > 1e-3) {
            start = first - 1;
            weights.push(Math.fround((first - from) / covered));
        }
        for (let k = first; k < last; k++) weights.push(Math.fround(1 / covered));
        if (to - last > 1e-3) weights.push(Math.fround(Math.min(to - last, 1, covered) / covered));
        taps.push({ start, weights });
    }
    return taps;
}

/** Réduction par moyenne de surface, sommes en float32. @param {Raster} image @param {number} width @param {number} height @param {number} step */
function shrink({ data, width: w, height: h }, width, height, step) {
    const f = Math.fround;
    const xs = areaTaps(width, w, step);
    const ys = areaTaps(height, h, step);
    const out = new Uint8Array(width * height);
    const sums = new Float32Array(width * 3);
    for (let j = 0, o = 0; j < height; j++) {
        sums.fill(0);
        ys[j].weights.forEach((wy, k) => {
            const line = (ys[j].start + k) * w * 4;
            for (let i = 0, d = 0; i < width; i++, d += 3) {
                const { start, weights } = xs[i];
                let r = 0;
                let g = 0;
                let b = 0;
                for (let n = 0, p = line + start * 4; n < weights.length; n++, p += 4) {
                    r = f(r + f(data[p] * weights[n]));
                    g = f(g + f(data[p + 1] * weights[n]));
                    b = f(b + f(data[p + 2] * weights[n]));
                }
                sums[d] += f(r * wy);
                sums[d + 1] += f(g * wy);
                sums[d + 2] += f(b * wy);
            }
        });
        for (let d = 0; d < sums.length; d += 3) out[o++] = luma(roundHalfEven(sums[d]), roundHalfEven(sums[d + 1]), roundHalfEven(sums[d + 2]));
    }
    return { data: out, width, height };
}

/**
 * Image couleur mise à l'échelle puis passée en luminance, dans cet ordre.
 * @param {Raster} image RGBA @param {number} scale @returns {Raster}
 */
export function scaledLuma(image, scale) {
    const width = roundHalfEven(image.width * scale);
    const height = roundHalfEven(image.height * scale);
    return (scale < 1 ? shrink : enlarge)(image, width, height, 1 / scale);
}

/** Luminance à l'échelle de l'image. @param {{ data: ArrayLike<number>, width: number, height: number }} image RGBA @returns {Raster} */
export function toLuma({ data, width, height }) {
    const out = new Uint8Array(width * height);
    for (let i = 0, p = 0; i < out.length; i++, p += 4) out[i] = luma(data[p], data[p + 1], data[p + 2]);
    return { data: out, width, height };
}

/**
 * Luminance à mi-échelle. Un côté impair est arrondi au pair ; sa dernière case, si elle déborde,
 * ne moyenne que les pixels présents.
 * @param {Raster} image @returns {Raster}
 */
export function halve({ data, width: w, height: h }) {
    const width = roundHalfEven(w / 2);
    const height = roundHalfEven(h / 2);
    const out = new Uint8Array(width * height);
    for (let y = 0, o = 0; y < height; y++)
        for (let x = 0; x < width; x++, o++) {
            const p = 2 * y * w + 2 * x;
            const wide = 2 * x + 1 < w;
            const tall = 2 * y + 1 < h;
            if (wide && tall) out[o] = (data[p] + data[p + 1] + data[p + w] + data[p + w + 1] + 2) >> 2;
            else if (wide || tall) out[o] = roundHalfEven((data[p] + data[wide ? p + 1 : p + w]) / 2);
            else out[o] = data[p];
        }
    return { data: out, width, height };
}

/**
 * Écrit dans `out`, à `start`, le carré de `size` pixels dont le pixel (size/2, size/2) tombe sur
 * (x, y), bilinéaire en float32, bords répétés.
 * @param {Raster} image luminance @param {number} x @param {number} y @param {number} size
 * @param {Uint8Array} out @param {number} start
 */
export function cropAround({ data, width, height }, x, y, size, out, start) {
    const f = Math.fround;
    const dx = -f(size / 2 - x);
    const dy = -f(size / 2 - y);
    const clampX = (/** @type {number} */ v) => (v < 0 ? 0 : v < width ? v : width - 1);
    const clampY = (/** @type {number} */ v) => (v < 0 ? 0 : v < height ? v : height - 1);
    for (let j = 0, o = start; j < size; j++) {
        const sy = f(j + dy);
        const y0 = Math.floor(sy);
        const b = f(sy - y0);
        const top = clampY(y0) * width;
        const bottom = clampY(y0 + 1) * width;
        for (let i = 0; i < size; i++, o++) {
            const sx = f(i + dx);
            const x0 = Math.floor(sx);
            const a = f(sx - x0);
            const left = clampX(x0);
            const right = clampX(x0 + 1);
            const u = f(data[top + left] + a * (data[top + right] - data[top + left]));
            const v = f(data[bottom + left] + a * (data[bottom + right] - data[bottom + left]));
            out[o] = roundHalfEven(f(u + b * f(v - u)));
        }
    }
}
