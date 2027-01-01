/**
 * Les couches des réseaux de vision, sans DOM. Une activation est un Float32Array plan par plan
 * (C, H, W) ; les sommes se font en float64. La convolution de Winograd passe par le noyau WebAssembly
 * SIMD de winograd.c là où il se charge, au bit près comme le JS, qui reste le repli. Une couche
 * réutilise ses tampons : sa sortie ne vaut que jusqu'à son prochain appel.
 */

import { WINOGRAD_WASM } from './winograd.wasm.js';
import { logger } from '../../utils/logger.js';

/**
 * @typedef {{ data: Float32Array, channels: number, height: number, width: number }} Volume
 * @typedef {import('./safetensors.js').Tensor} Tensor
 */

/** Largeur d'un panneau de poids : quatre sorties par passage tiennent dans les registres. */
const PANEL = 4;

/** Tuiles de Winograd traitées ensemble, pour que leurs transformées restent en cache. */
const TILE_BATCH = 24;

/** @param {number} n */
const padded = (n) => Math.ceil(n / PANEL) * PANEL;

/**
 * Un tampon gardé d'un appel à l'autre, agrandi au besoin.
 *
 * @template {Float32Array | Float64Array} T
 * @param {new (length: number) => T} Type
 */
function scratch(Type) {
    let buffer = new Type(0);
    return (/** @type {number} */ length) => (buffer.length >= length ? buffer : (buffer = new Type(length)));
}

/**
 * Poids (sorties × entrées) entrelacés par panneaux de quatre sorties.
 *
 * @param {number} outputs @param {number} inputs
 * @param {(output: number, input: number) => number} at
 */
function pack(outputs, inputs, at) {
    const packed = new Float64Array(padded(outputs) * inputs);
    for (let o = 0; o < outputs; o++) {
        const panel = (o - (o % PANEL)) * inputs;
        for (let i = 0; i < inputs; i++) packed[panel + i * PANEL + (o % PANEL)] = at(o, i);
    }
    return packed;
}

/**
 * Produit de `rows` lignes de `inputs` valeurs par des poids entrelacés : `out` reçoit des lignes
 * de `outputs` valeurs (un multiple de PANEL). Deux lignes par quatre sorties, sans écriture
 * intermédiaire : c'est là que passe tout le temps de calcul.
 *
 * @param {Float64Array} a @param {number} aStart @param {number} rows @param {number} inputs
 * @param {Float64Array} w @param {number} wStart @param {number} outputs
 * @param {Float64Array} out @param {number} outStart
 */
function multiply(a, aStart, rows, inputs, w, wStart, outputs, out, outStart) {
    for (let o = 0; o < outputs; o += PANEL) {
        const panel = wStart + o * inputs;
        let r = 0;
        for (; r + 1 < rows; r += 2) {
            let p = aStart + r * inputs;
            let q = p + inputs;
            let s0 = 0;
            let s1 = 0;
            let s2 = 0;
            let s3 = 0;
            let t0 = 0;
            let t1 = 0;
            let t2 = 0;
            let t3 = 0;
            for (let k = panel, end = panel + inputs * PANEL; k < end; k += PANEL) {
                const x = a[p++];
                const y = a[q++];
                const w0 = w[k];
                const w1 = w[k + 1];
                const w2 = w[k + 2];
                const w3 = w[k + 3];
                s0 += x * w0;
                s1 += x * w1;
                s2 += x * w2;
                s3 += x * w3;
                t0 += y * w0;
                t1 += y * w1;
                t2 += y * w2;
                t3 += y * w3;
            }
            const d = outStart + r * outputs + o;
            const e = d + outputs;
            out[d] = s0;
            out[d + 1] = s1;
            out[d + 2] = s2;
            out[d + 3] = s3;
            out[e] = t0;
            out[e + 1] = t1;
            out[e + 2] = t2;
            out[e + 3] = t3;
        }
        if (r < rows) {
            let p = aStart + r * inputs;
            let s0 = 0;
            let s1 = 0;
            let s2 = 0;
            let s3 = 0;
            for (let k = panel, end = panel + inputs * PANEL; k < end; k += PANEL) {
                const x = a[p++];
                s0 += x * w[k];
                s1 += x * w[k + 1];
                s2 += x * w[k + 2];
                s3 += x * w[k + 3];
            }
            const d = outStart + r * outputs + o;
            out[d] = s0;
            out[d + 1] = s1;
            out[d + 2] = s2;
            out[d + 3] = s3;
        }
    }
}

/**
 * Convolution directe, noyau impair quelconque, bords à zéro, taille conservée au pas près.
 *
 * @param {Tensor} weight (sorties, entrées, k, k) @param {Tensor} bias
 * @param {{ stride?: number, relu?: boolean }} [options]
 * @returns {(input: Volume) => Volume}
 */
function directConv(weight, bias, { stride = 1, relu = true } = {}) {
    const [outputs, inputs, k] = weight.shape;
    const patch = inputs * k * k;
    const weights = pack(outputs, patch, (o, i) => weight.data[o * patch + i]);
    const wide = padded(outputs);
    const pad = (k - 1) / 2;
    const rowsBuffer = scratch(Float64Array);
    const sumsBuffer = scratch(Float64Array);
    const outBuffer = scratch(Float32Array);

    return ({ data, height, width }) => {
        const h = Math.ceil(height / stride);
        const w = Math.ceil(width / stride);
        const plane = h * w;
        const rows = rowsBuffer(w * patch);
        const sums = sumsBuffer(w * wide);
        const out = outBuffer(outputs * plane);
        for (let y = 0; y < h; y++) {
            let n = 0;
            for (let x = 0; x < w; x++) {
                const left = x * stride - pad;
                for (let i = 0; i < inputs; i++) {
                    for (let v = y * stride - pad, vEnd = v + k; v < vEnd; v++) {
                        const line = (i * height + v) * width;
                        for (let u = left; u < left + k; u++) rows[n++] = v >= 0 && v < height && u >= 0 && u < width ? data[line + u] : 0;
                    }
                }
            }
            multiply(rows, 0, w, patch, weights, 0, wide, sums, 0);
            for (let o = 0; o < outputs; o++) {
                const b = bias.data[o];
                for (let x = 0, d = o * plane + y * w, s = o; x < w; x++, d++, s += wide) {
                    const z = sums[s] + b;
                    out[d] = relu && z < 0 ? 0 : z;
                }
            }
        }
        return { data: out, channels: outputs, height: h, width: w };
    };
}

/** Transformée du noyau 3×3 pour Winograd F(4×4, 3×3), aux points 0, ±1, ±2 et l'infini. */
const KERNEL_TRANSFORM = [
    [1 / 4, 0, 0],
    [-1 / 6, -1 / 6, -1 / 6],
    [-1 / 6, 1 / 6, -1 / 6],
    [1 / 24, 1 / 12, 1 / 6],
    [1 / 24, -1 / 12, 1 / 6],
    [0, 0, 1]
];

/** Transformée d'une ligne de six valeurs, en place. @param {Float64Array} t @param {number} p @param {number} s le pas */
function forwardLine(t, p, s) {
    const a = t[p];
    const b = t[p + s];
    const c = t[p + 2 * s];
    const d = t[p + 3 * s];
    const e = t[p + 4 * s];
    const f = t[p + 5 * s];
    const m = e - 4 * c;
    const n = d - 4 * b;
    const u = e - c;
    const v = 2 * (d - b);
    t[p] = 4 * a - 5 * c + e;
    t[p + s] = m + n;
    t[p + 2 * s] = m - n;
    t[p + 3 * s] = u + v;
    t[p + 4 * s] = u - v;
    t[p + 5 * s] = 4 * b - 5 * d + f;
}

/** Retour à quatre valeurs, en place. @param {Float64Array} t @param {number} p @param {number} s le pas */
function inverseLine(t, p, s) {
    const a = t[p];
    const b = t[p + s];
    const c = t[p + 2 * s];
    const d = t[p + 3 * s];
    const e = t[p + 4 * s];
    const m = b + c;
    const n = b - c;
    const u = d + e;
    const v = d - e;
    const last = n + 8 * v + t[p + 5 * s];
    t[p] = a + m + u;
    t[p + s] = n + 2 * v;
    t[p + 2 * s] = m + 4 * u;
    t[p + 3 * s] = last;
}

/**
 * Le noyau SIMD, un par fil : sa mémoire ne sert qu'à lui, et aucune sortie ne la désigne, car la
 * faire grandir invalide toutes les vues posées dessus. null là où WebAssembly SIMD manque.
 */
const kernel = loadKernel();

// Once per thread: where WebAssembly SIMD is missing, or where a synchronous compile is refused (WebView2 on the
// main thread beyond 4 kB), the networks run about three times slower, which the journal should say.
function loadKernel() {
    try {
        const bytes = Uint8Array.from(atob(WINOGRAD_WASM), (c) => c.charCodeAt(0));
        if (!WebAssembly.validate(bytes)) {
            logger.warn('vision: no WebAssembly SIMD, the convolutions run in JS');
            return null;
        }
        const exports = /** @type {any} */ (new WebAssembly.Instance(new WebAssembly.Module(bytes), {}).exports);
        exports._initialize();
        /** @type {WebAssembly.Memory} */
        const memory = exports.memory;
        let top = exports.__heap_base.value;
        logger.log('vision: the convolutions run in the WebAssembly SIMD kernel');
        return {
            winograd: /** @type {(...args: number[]) => void} */ (exports.winograd),
            /** Réserve `bytes` octets ; rien ne se rend. @param {number} bytes */
            alloc(bytes) {
                const at = (top + 15) & ~15;
                top = at + bytes;
                if (top > memory.buffer.byteLength) memory.grow(Math.ceil((top - memory.buffer.byteLength) / 65536));
                return at;
            },
            /** @param {number} at @param {number} length */
            view: (at, length) => new Float32Array(memory.buffer, at, length),
            /** @param {number} at @param {number} length */
            view64: (at, length) => new Float64Array(memory.buffer, at, length)
        };
    } catch (cause) {
        logger.warn('vision: the SIMD kernel does not load, the convolutions run in JS:', cause);
        return null;
    }
}

let simd = kernel !== null;

/**
 * Choisit le noyau des convolutions créées ensuite : SIMD si `on` et s'il s'est chargé, sinon JS.
 * Rend le choix d'avant. Pour comparer les deux.
 *
 * @param {boolean} on
 */
export function useSimd(on) {
    const before = simd;
    simd = on && kernel !== null;
    return before;
}

/**
 * Winograd F(4×4, 3×3) par le noyau SIMD, mêmes tuiles et même transformée que winogradConv. Les poids
 * vont par panneaux de huit sorties ; entrée et sortie sont copiées, la mémoire du noyau restant à lui.
 *
 * @param {NonNullable<typeof kernel>} k
 * @param {Tensor} weight @param {Tensor} bias @param {number} dilation
 * @returns {(input: Volume) => Volume}
 */
function simdWinogradConv(k, weight, bias, dilation) {
    const [outputs, inputs] = weight.shape;
    const wide = Math.ceil(outputs / 8) * 8;
    const spectrum = wide * inputs;
    const weightsAt = k.alloc(8 * 36 * spectrum);
    const weights = k.view64(weightsAt, 36 * spectrum);
    for (let f = 0; f < 36; f++) {
        const row = KERNEL_TRANSFORM[Math.floor(f / 6)];
        const column = KERNEL_TRANSFORM[f % 6];
        for (let o = 0; o < outputs; o++)
            for (let i = 0; i < inputs; i++) {
                let s = 0;
                for (let v = 0; v < 3; v++) for (let u = 0; u < 3; u++) s += row[v] * column[u] * weight.data[((o * inputs + i) * 3 + v) * 3 + u];
                weights[f * spectrum + (o - (o % 8)) * inputs + i * 8 + (o % 8)] = s;
            }
    }
    const biasAt = k.alloc(4 * outputs);
    k.view(biasAt, outputs).set(bias.data.subarray(0, outputs));
    const tilesAt = k.alloc(8 * 36 * TILE_BATCH * inputs);
    const sumsAt = k.alloc(8 * 36 * TILE_BATCH * wide);
    let inAt = 0;
    let inLength = 0;
    let outAt = 0;
    let outLength = 0;
    const outBuffer = scratch(Float32Array);

    return ({ data, height, width }) => {
        const plane = height * width;
        if (inLength < inputs * plane) inAt = k.alloc(4 * (inLength = inputs * plane));
        if (outLength < outputs * plane) outAt = k.alloc(4 * (outLength = outputs * plane));
        k.view(inAt, inputs * plane).set(data.length > inputs * plane ? data.subarray(0, inputs * plane) : data);
        k.winograd(inAt, height, width, inputs, outputs, dilation, weightsAt, biasAt, tilesAt, sumsAt, outAt);
        const out = outBuffer(outputs * plane);
        out.set(k.view(outAt, outputs * plane));
        return { data: out, channels: outputs, height, width };
    };
}

/**
 * Convolution 3×3 de pas 1 par Winograd F(4×4, 3×3) : quatre fois moins de produits que la forme
 * directe, sans quoi la passe des dés durerait plus longtemps que la vidéo. Une dilatation d
 * revient à d × d grilles entrelacées, convoluées chacune sans dilatation.
 *
 * @param {Tensor} weight (sorties, entrées, 3, 3) @param {Tensor} bias
 * @param {{ dilation?: number }} [options]
 * @returns {(input: Volume) => Volume}
 */
function winogradConv(weight, bias, { dilation = 1 } = {}) {
    if (simd && kernel) return simdWinogradConv(kernel, weight, bias, dilation);
    const [outputs, inputs] = weight.shape;
    const wide = padded(outputs);
    const spectrum = wide * inputs;
    const weights = new Float64Array(36 * spectrum);
    for (let f = 0; f < 36; f++) {
        const row = KERNEL_TRANSFORM[Math.floor(f / 6)];
        const column = KERNEL_TRANSFORM[f % 6];
        const at = (/** @type {number} */ o, /** @type {number} */ i) => {
            let s = 0;
            for (let v = 0; v < 3; v++) for (let u = 0; u < 3; u++) s += row[v] * column[u] * weight.data[((o * inputs + i) * 3 + v) * 3 + u];
            return s;
        };
        weights.set(pack(outputs, inputs, at), f * spectrum);
    }
    const tile = new Float64Array(36);
    const tiles = new Float64Array(36 * TILE_BATCH * inputs);
    const sums = new Float64Array(36 * TILE_BATCH * wide);
    const outBuffer = scratch(Float32Array);

    return ({ data, height, width }) => {
        const plane = height * width;
        const out = outBuffer(outputs * plane);
        const step = 4 * dilation;
        /** Coin haut gauche, dans l'image, des tuiles du lot. @type {number[]} */
        const ys = [];
        /** @type {number[]} */
        const xs = [];

        const flush = () => {
            const n = ys.length;
            for (let t = 0; t < n; t++) {
                const y0 = ys[t] - dilation;
                const x0 = xs[t] - dilation;
                const inside = y0 >= 0 && x0 >= 0 && y0 + 5 * dilation < height && x0 + 5 * dilation < width;
                for (let i = 0; i < inputs; i++) {
                    const base = i * plane;
                    for (let v = 0, m = 0; v < 6; v++) {
                        const y = y0 + v * dilation;
                        const line = base + y * width + x0;
                        if (inside) for (let u = 0; u < 6; u++) tile[m++] = data[line + u * dilation];
                        else
                            for (let u = 0; u < 6; u++) {
                                const x = x0 + u * dilation;
                                tile[m++] = y >= 0 && y < height && x >= 0 && x < width ? data[line + u * dilation] : 0;
                            }
                    }
                    for (let u = 0; u < 6; u++) forwardLine(tile, u, 6);
                    for (let v = 0; v < 36; v += 6) forwardLine(tile, v, 1);
                    for (let f = 0, d = t * inputs + i; f < 36; f++, d += TILE_BATCH * inputs) tiles[d] = tile[f];
                }
            }
            for (let f = 0; f < 36; f++) multiply(tiles, f * TILE_BATCH * inputs, n, inputs, weights, f * spectrum, wide, sums, f * TILE_BATCH * wide);
            for (let t = 0; t < n; t++) {
                const rows = Math.min(4, Math.ceil((height - ys[t]) / dilation));
                const columns = Math.min(4, Math.ceil((width - xs[t]) / dilation));
                for (let o = 0; o < outputs; o++) {
                    const b = bias.data[o];
                    for (let f = 0, s = t * wide + o; f < 36; f++, s += TILE_BATCH * wide) tile[f] = sums[s];
                    for (let u = 0; u < 6; u++) inverseLine(tile, u, 6);
                    for (let v = 0; v < rows; v++) {
                        inverseLine(tile, v * 6, 1);
                        const line = (o * height + ys[t] + v * dilation) * width + xs[t];
                        for (let u = 0; u < columns; u++) {
                            const z = tile[v * 6 + u] + b;
                            out[line + u * dilation] = z < 0 ? 0 : z;
                        }
                    }
                }
            }
            ys.length = 0;
            xs.length = 0;
        };

        for (let dy = 0; dy < dilation; dy++)
            for (let dx = 0; dx < dilation; dx++)
                for (let y = dy; y < height; y += step)
                    for (let x = dx; x < width; x += step) {
                        ys.push(y);
                        xs.push(x);
                        if (ys.length === TILE_BATCH) flush();
                    }
        flush();
        return { data: out, channels: outputs, height, width };
    };
}

/**
 * Convolution suivie d'un ReLU (sauf `relu: false`), bords à zéro, taille conservée au pas près.
 * La dilatation ne se combine ni avec un pas, ni avec un noyau autre que 3×3, ni sans ReLU.
 *
 * @param {Tensor} weight @param {Tensor} bias
 * @param {{ stride?: number, dilation?: number, relu?: boolean }} [options]
 * @returns {(input: Volume) => Volume}
 */
export function conv(weight, bias, { stride = 1, dilation = 1, relu = true } = {}) {
    if (weight.shape[2] === 3 && stride === 1 && relu) return winogradConv(weight, bias, { dilation });
    if (dilation !== 1) throw new Error('conv: dilation needs a 3x3 kernel, stride 1 and a ReLU');
    return directConv(weight, bias, { stride, relu });
}

/** Max-pool 2×2 de pas 2 ; une ligne ou une colonne impaire est laissée. @returns {(input: Volume) => Volume} */
export function maxPool() {
    const outBuffer = scratch(Float32Array);
    return ({ data, channels, height, width }) => {
        const h = height >> 1;
        const w = width >> 1;
        const out = outBuffer(channels * h * w);
        let n = 0;
        for (let c = 0; c < channels; c++)
            for (let y = 0; y < h; y++)
                for (let x = 0, p = (c * height + 2 * y) * width; x < w; x++, p += 2) {
                    const a = data[p] > data[p + 1] ? data[p] : data[p + 1];
                    const q = p + width;
                    const b = data[q] > data[q + 1] ? data[q] : data[q + 1];
                    out[n++] = a > b ? a : b;
                }
        return { data: out, channels, height: h, width: w };
    };
}

/**
 * Couche linéaire sur les premières valeurs de `input`.
 *
 * @param {Tensor} weight (sorties, entrées) @param {Tensor} bias @param {{ relu?: boolean }} [options]
 * @returns {(input: Float32Array) => Float32Array}
 */
export function linear(weight, bias, { relu = false } = {}) {
    const [outputs, inputs] = weight.shape;
    const weights = pack(outputs, inputs, (o, i) => weight.data[o * inputs + i]);
    const row = new Float64Array(inputs);
    const sums = new Float64Array(padded(outputs));
    const out = new Float32Array(outputs);
    return (input) => {
        for (let i = 0; i < inputs; i++) row[i] = input[i];
        multiply(row, 0, 1, inputs, weights, 0, sums.length, sums, 0);
        for (let o = 0; o < outputs; o++) {
            const z = sums[o] + bias.data[o];
            out[o] = relu && z < 0 ? 0 : z;
        }
        return out;
    };
}

/** @param {ArrayLike<number>} z @param {number} [length] @returns {Float32Array} */
export function logSoftmax(z, length = z.length) {
    let max = -Infinity;
    for (let i = 0; i < length; i++) if (z[i] > max) max = z[i];
    let sum = 0;
    for (let i = 0; i < length; i++) sum += Math.exp(z[i] - max);
    const shift = max + Math.log(sum);
    return Float32Array.from({ length }, (_, i) => z[i] - shift);
}

/**
 * Moyenne de chaque canal, pondérée par le softmax d'une carte d'attention à un canal.
 *
 * @param {Volume} features @param {Volume} attention @returns {Float32Array}
 */
export function attentionPool({ data, channels, height, width }, attention) {
    const plane = height * width;
    const weights = logSoftmax(attention.data, plane).map(Math.exp);
    const out = new Float32Array(channels);
    for (let c = 0; c < channels; c++) {
        let s = 0;
        for (let i = 0, p = c * plane; i < plane; i++) s += data[p + i] * weights[i];
        out[c] = s;
    }
    return out;
}
