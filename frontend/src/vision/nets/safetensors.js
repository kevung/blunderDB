/**
 * Lecture d'un fichier safetensors : la longueur de l'en-tête (u64), l'en-tête JSON, puis les
 * tableaux petit-boutistes. F16 et F32, rendus en Float32Array ; tout autre type et toute valeur non finie sont refusés.
 */

/**
 * @typedef {{ shape: number[], data: Float32Array }} Tensor
 * @typedef {{ metadata: Record<string, string>, tensors: Map<string, Tensor> }} TensorFile
 */

/** @param {number} h @returns {number} */
export function float16ToNumber(h) {
    const sign = h & 0x8000 ? -1 : 1;
    const exponent = (h >> 10) & 0x1f;
    const fraction = h & 0x3ff;
    if (exponent === 0) return sign * fraction * 2 ** -24;
    if (exponent === 31) return fraction ? NaN : sign * Infinity;
    return sign * (1024 + fraction) * 2 ** (exponent - 25);
}

/** @type {Record<string, { size: number, read: (view: DataView, offset: number) => number }>} */
const DTYPES = {
    F16: { size: 2, read: (view, o) => float16ToNumber(view.getUint16(o, true)) },
    F32: { size: 4, read: (view, o) => view.getFloat32(o, true) }
};

/** @param {ArrayBuffer} buffer @returns {TensorFile} */
export function parseSafetensors(buffer) {
    const view = new DataView(buffer);
    const headerLength = buffer.byteLength >= 8 ? Number(view.getBigUint64(0, true)) : Infinity;
    const start = 8 + headerLength;
    if (start > buffer.byteLength) throw new Error('safetensors: truncated header');
    const { __metadata__: metadata = {}, ...entries } = JSON.parse(new TextDecoder().decode(new Uint8Array(buffer, 8, headerLength)));

    /** @type {Map<string, Tensor>} */
    const tensors = new Map();
    for (const [name, { dtype, shape, data_offsets: offsets }] of Object.entries(entries)) {
        const type = DTYPES[dtype];
        if (!type) throw new Error(`safetensors: ${name}: unsupported type ${dtype}`);
        const length = shape.reduce((/** @type {number} */ a, /** @type {number} */ b) => a * b, 1);
        const [from, to] = offsets;
        if (to - from !== length * type.size || start + to > buffer.byteLength) throw new Error(`safetensors: ${name}: wrong extent`);
        const data = new Float32Array(length);
        for (let i = 0; i < length; i++) {
            data[i] = type.read(view, start + from + i * type.size);
            if (!Number.isFinite(data[i])) throw new Error(`safetensors: ${name}: value ${i} is not finite`);
        }
        tensors.set(name, { shape, data });
    }
    return { metadata, tensors };
}
