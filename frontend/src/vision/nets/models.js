/**
 * Les réseaux figés de l'assistant de transcription, chacun nommé par sa sorte et sa version. La
 * version 0 est celle du binaire (`public/vision/`) ; une autre vient d'une source ajoutée au
 * chargeur. Les entrées sont des octets, dans la mise en page de l'apprentissage ; un modèle se
 * charge et s'exécute aussi bien dans un Worker. Ce que rendent `read` et `detect` est un tableau
 * neuf, que l'appel suivant ne touche pas.
 */

import { attentionPool, conv, linear, logSoftmax, maxPool } from './layers.js';
import { parseSafetensors } from './safetensors.js';

/**
 * @typedef {import('./layers.js').Volume} Volume
 * @typedef {import('./safetensors.js').Tensor} Tensor
 *
 * @typedef {object} BandReader Lecteur d'une bande redressée, octets BGR entrelacés.
 * @property {number} height @property {number} width
 * @property {number} outputs valeurs rendues par bande
 * @property {(bands: Uint8Array | Uint8ClampedArray) => Float32Array} read bandes mises bout à bout →
 *   log-probabilités, `outputs` par bande
 *
 * @typedef {object} DiceReader Lecteur d'une vignette de dé 32×32 en luminance.
 * @property {number} height @property {number} width
 * @property {number} outputs six valeurs de dé puis le rejet
 * @property {(crops: Uint8Array | Uint8ClampedArray) => Float32Array} read
 *
 * @typedef {object} DiceDetector
 * @property {number} stride pixels de l'entrée par case de la carte
 * @property {(luma: Uint8Array | Uint8ClampedArray, width: number, height: number) => { data: Float32Array, width: number, height: number }} detect
 *   image en luminance à mi-échelle → probabilité de dé par case
 *
 * @typedef {{ checkers: BandReader, bar: BandReader, 'dice-detector': DiceDetector, 'dice-reader-a': DiceReader, 'dice-reader-b': DiceReader }} Models
 * @typedef {keyof Models} ModelKind
 *
 * @typedef {(kind: ModelKind, version: number) => Promise<ArrayBuffer | null>} ModelSource
 *   les octets safetensors d'un modèle, ou null si la source ne l'a pas
 */

/** @typedef {(index: number, options?: object) => any} LayerOf */

/** Les réseaux par sorte : les formes attendues, puis le montage. */
const KINDS = {
    checkers: { conv: caseConvs(), linear: caseLinears(128, [3, 15]), build: buildCheckers },
    bar: { conv: caseConvs(), linear: caseLinears(256, [5, 5]), build: buildBar },
    'dice-detector': { conv: [...chain(1, 16, 24, 32, 48, 48, 48), [1, 48, 1, 1]], linear: [], build: buildDiceDetector },
    'dice-reader-a': { conv: [...chain(1, 16, 32, 64, 64), [1, 64, 1, 1]], linear: [[7, 64]], build: buildDiceReader },
    'dice-reader-b': { conv: [...chain(1, 16, 32, 64, 64), [1, 64, 1, 1]], linear: [[7, 64]], build: buildDiceReader }
};

/** Les réseaux du lecteur de pions et leur version : une lecture du plateau ne vaut que pour eux. */
export const CHECKER_MODELS = /** @type {const} */ ({ checkers: 0, bar: 0 });

export const MODEL_KINDS = /** @type {ModelKind[]} */ (Object.keys(KINDS));

/** Formes d'une suite de convolutions 3×3. @param {...number} channels */
function chain(...channels) {
    return channels.slice(1).map((out, i) => [out, channels[i], 3, 3]);
}

function caseConvs() {
    return chain(3, 24, 24, 48, 48, 64, 64, 96, 96);
}

/** @param {number} height @param {number[]} heads */
function caseLinears(height, heads) {
    return [[128, 96 * (height / 16) * 2], ...heads.map((k) => [k, 128])];
}

/** Les quatre blocs communs aux cases et à la barre. @param {LayerOf} convAt @param {LayerOf} linearAt */
function caseBody(convAt, linearAt, /** @type {number} */ height) {
    const width = 40;
    const layers = [0, 2, 4, 6].flatMap((i) => [convAt(i), convAt(i + 1), maxPool()]);
    const dense = linearAt(0, { relu: true });
    const planes = new Float32Array(3 * height * width);
    const plane = height * width;
    return {
        height,
        width,
        /** @param {Uint8Array | Uint8ClampedArray} bands @param {number} n */
        features(bands, n) {
            for (let i = 0, p = n * plane * 3; i < plane; i++) for (let c = 0; c < 3; c++) planes[c * plane + i] = (bands[p++] / 255 - 0.45) / 0.25;
            return dense(run(layers, { data: planes, channels: 3, height, width }).data);
        }
    };
}

/** @param {((v: Volume) => Volume)[]} layers @param {Volume} input */
function run(layers, input) {
    return layers.reduce((v, layer) => layer(v), input);
}

/** @param {{ length: number }} bytes @param {number} size @returns {number} */
function count(bytes, size) {
    if (bytes.length % size !== 0) throw new Error(`vision: ${bytes.length} bytes are not a whole number of ${size}-byte inputs`);
    return bytes.length / size;
}

/** Ce que l'apprentissage écrit pour une combinaison impossible (une case vide à un pion, etc.). */
const IMPOSSIBLE = -1e4;

/**
 * Log-probabilité jointe (couleur, nombre) d'une case : 3 couleurs (vide, foncée, claire) × 16
 * nombres. Le nombre est ordinal, P(n ≥ k) rendue décroissante. Les arrondis float32 sont ceux de
 * l'apprentissage : près du plancher 1e-6, une différence de probabilités ne tient qu'à eux.
 *
 * @param {Float32Array} color @param {Float32Array} atLeast @param {Float32Array} out @param {number} start
 */
function cellLogProbabilities(color, atLeast, out, start) {
    const logColor = logSoftmax(color);
    const p = new Float32Array(16);
    let previous = 1;
    let sum = 0;
    for (let n = 0; n < 16; n++) {
        const next = n < 15 ? Math.min(previous, Math.fround(1 / Math.fround(1 + Math.fround(Math.exp(-atLeast[n]))))) : 0;
        p[n] = Math.max(Math.fround(previous - next), 1e-6);
        sum += p[n];
        previous = next;
    }
    out.fill(IMPOSSIBLE, start, start + 48);
    out[start] = logColor[0] + Math.log(p[0] / sum);
    for (let c = 1; c < 3; c++) for (let n = 1; n < 16; n++) out[start + c * 16 + n] = logColor[c] + Math.log(p[n] / sum);
}

/** @param {LayerOf} convAt @param {LayerOf} linearAt @returns {BandReader} */
function buildCheckers(convAt, linearAt) {
    const { height, width, features } = caseBody(convAt, linearAt, 128);
    const color = linearAt(1);
    const atLeast = linearAt(2);
    return {
        height,
        width,
        outputs: 48,
        read(bands) {
            const total = count(bands, height * width * 3);
            const out = new Float32Array(total * 48);
            for (let n = 0; n < total; n++) {
                const f = features(bands, n);
                cellLogProbabilities(color(f), atLeast(f), out, n * 48);
            }
            return out;
        }
    };
}

/** Deux couleurs (foncée, claire) × 0 à 4 pions. @param {LayerOf} convAt @param {LayerOf} linearAt @returns {BandReader} */
function buildBar(convAt, linearAt) {
    const { height, width, features } = caseBody(convAt, linearAt, 256);
    const heads = [linearAt(1), linearAt(2)];
    return {
        height,
        width,
        outputs: 10,
        read(bands) {
            const total = count(bands, height * width * 3);
            const out = new Float32Array(total * 10);
            for (let n = 0; n < total; n++) {
                const f = features(bands, n);
                heads.forEach((head, c) => out.set(logSoftmax(head(f)), n * 10 + c * 5));
            }
            return out;
        }
    };
}

/** @param {Uint8Array | Uint8ClampedArray} bytes @param {number} start @param {Float32Array} out @param {number} length */
function unit(bytes, start, out, length) {
    for (let i = 0; i < length; i++) out[i] = bytes[start + i] / 255;
    return out;
}

/** @param {LayerOf} convAt @returns {DiceDetector} */
function buildDiceDetector(convAt) {
    const layers = [convAt(0, { stride: 2 }), convAt(1), convAt(2, { stride: 2 }), convAt(3, { dilation: 2 }), convAt(4), convAt(5, { dilation: 2 }), convAt(6, { relu: false })];
    let plane = new Float32Array(0);
    return {
        stride: 4,
        detect(luma, width, height) {
            if (luma.length !== width * height) throw new Error(`vision: ${luma.length} bytes for a ${width}x${height} luma image`);
            if (plane.length !== luma.length) plane = new Float32Array(luma.length);
            const map = run(layers, { data: unit(luma, 0, plane, luma.length), channels: 1, height, width });
            const cells = map.height * map.width;
            const data = new Float32Array(cells);
            for (let i = 0; i < cells; i++) data[i] = 1 / (1 + Math.exp(-map.data[i]));
            return { data, width: map.width, height: map.height };
        }
    };
}

/** @param {LayerOf} convAt @param {LayerOf} linearAt @returns {DiceReader} */
function buildDiceReader(convAt, linearAt) {
    const layers = [convAt(0), maxPool(), convAt(1), maxPool(), convAt(2), convAt(3)];
    const attention = convAt(4, { relu: false });
    const dense = linearAt(0);
    const size = 32;
    const plane = new Float32Array(size * size);
    return {
        height: size,
        width: size,
        outputs: 7,
        read(crops) {
            const total = count(crops, plane.length);
            const out = new Float32Array(total * 7);
            for (let n = 0; n < total; n++) {
                const f = run(layers, { data: unit(crops, n * plane.length, plane, plane.length), channels: 1, height: size, width: size });
                out.set(logSoftmax(dense(attentionPool(f, attention(f)))), n * 7);
            }
            return out;
        }
    };
}

/**
 * Plusieurs lecteurs de dés en un : la moyenne de leurs log-probabilités, celle que la chaîne retient.
 *
 * @param {DiceReader[]} readers @returns {DiceReader}
 */
export function averageReaders(readers) {
    const { height, width, outputs } = readers[0];
    return {
        height,
        width,
        outputs,
        read(crops) {
            const all = readers.map((r) => r.read(crops));
            return all[0].map((_, i) => all.reduce((s, lp) => s + lp[i], 0) / all.length);
        }
    };
}

/**
 * Monte un modèle depuis ses octets. Le fichier est refusé entier s'il annonce une autre sorte ou
 * si un tableau manque, est en trop ou n'a pas la forme attendue.
 *
 * @template {ModelKind} K
 * @param {K} kind @param {ArrayBuffer} buffer @returns {Models[K]}
 */
export function buildModel(kind, buffer) {
    const spec = KINDS[kind];
    if (!spec) throw new Error(`vision: unknown model kind ${kind}`);
    const { metadata, tensors } = parseSafetensors(buffer);
    if (metadata.kind !== kind) throw new Error(`vision: a ${metadata.kind} model where ${kind} is expected`);
    const shapes = new Map();
    for (const type of /** @type {const} */ (['conv', 'linear']))
        spec[type].forEach((shape, i) => {
            shapes.set(`${type}${i}.weight`, shape);
            shapes.set(`${type}${i}.bias`, [shape[0]]);
        });
    for (const [name, shape] of shapes) if (String(tensors.get(name)?.shape) !== String(shape)) throw new Error(`vision: ${kind}: ${name} is ${tensors.get(name)?.shape}, not ${shape}`);
    for (const name of tensors.keys()) if (!shapes.has(name)) throw new Error(`vision: ${kind}: unexpected tensor ${name}`);

    const tensor = (/** @type {string} */ name) => /** @type {Tensor} */ (tensors.get(name));
    /** @type {LayerOf} */
    const convAt = (i, options) => conv(tensor(`conv${i}.weight`), tensor(`conv${i}.bias`), options);
    /** @type {LayerOf} */
    const linearAt = (i, options) => linear(tensor(`linear${i}.weight`), tensor(`linear${i}.bias`), options);
    return /** @type {Models[K]} */ (spec.build(convAt, linearAt));
}

/** Les poids du binaire. Le chemin est absolu : un Worker empaqueté ne vit pas à côté de la page. @type {ModelSource} */
export async function bundledSource(kind, version) {
    if (version !== 0) return null;
    const response = await fetch(`${import.meta.env.BASE_URL}vision/${kind}.v0.safetensors`);
    if (!response.ok) throw new Error(`vision: ${kind} weights: HTTP ${response.status}`);
    return response.arrayBuffer();
}

/**
 * Chargeur de modèles : la première source qui a (sorte, version) la sert, et un modèle chargé est
 * gardé. Un échec ne l'est pas.
 *
 * @param {ModelSource[]} [sources]
 */
export function createModelLoader(sources = [bundledSource]) {
    /** @type {Map<string, Promise<any>>} */
    const loaded = new Map();

    /** @param {ModelKind} kind @param {number} version */
    async function fetchModel(kind, version) {
        for (const source of sources) {
            const buffer = await source(kind, version);
            if (buffer) return buildModel(kind, buffer);
        }
        throw new Error(`vision: no ${kind} model in version ${version}`);
    }

    return {
        /**
         * @template {ModelKind} K
         * @param {K} kind @param {number} [version] @returns {Promise<Models[K]>}
         */
        load(kind, version = 0) {
            const key = `${kind}@${version}`;
            let model = loaded.get(key);
            if (!model) {
                model = fetchModel(kind, version);
                loaded.set(key, model);
                model.catch(() => loaded.delete(key));
            }
            return model;
        }
    };
}
