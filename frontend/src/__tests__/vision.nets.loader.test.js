import { afterEach, describe, expect, it, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { createModelLoader } from '../vision/nets/models.js';
import { parseSafetensors } from '../vision/nets/safetensors.js';

/** @typedef {{ dtype: string, shape: number[], bytes: Uint8Array }} Entry */

/** @param {Record<string, Entry>} tensors @param {Record<string, string>} [metadata] */
function write(tensors, metadata = {}) {
    let offset = 0;
    /** @type {Record<string, unknown>} */
    const header = { __metadata__: metadata };
    for (const [name, { dtype, shape, bytes }] of Object.entries(tensors)) {
        header[name] = { dtype, shape, data_offsets: [offset, offset + bytes.length] };
        offset += bytes.length;
    }
    const json = new TextEncoder().encode(JSON.stringify(header));
    const file = new Uint8Array(8 + json.length + offset);
    new DataView(file.buffer).setBigUint64(0, BigInt(json.length), true);
    file.set(json, 8);
    let at = 8 + json.length;
    for (const { bytes } of Object.values(tensors)) {
        file.set(bytes, at);
        at += bytes.length;
    }
    return file.buffer;
}

const reader = () => new Uint8Array(readFileSync(join(__dirname, '..', '..', 'public', 'vision', 'dice-reader-a.v0.safetensors'))).buffer;

/** The reader's own tensors, so that a test can spoil one of them. */
function readerTensors() {
    /** @type {Record<string, Entry>} */
    const entries = {};
    for (const [name, { shape, data }] of parseSafetensors(reader()).tensors) entries[name] = { dtype: 'F32', shape, bytes: new Uint8Array(data.buffer) };
    return entries;
}

/** @param {ArrayBuffer} buffer */
const loadReader = (buffer) => createModelLoader([async () => buffer]).load('dice-reader-a');

afterEach(() => vi.unstubAllGlobals());

describe('safetensors', () => {
    it('reads float16: normal, subnormal, negative, zero and largest', () => {
        const halves = new Uint16Array([0x3c00, 0x0001, 0xc100, 0x8000, 0x7bff]);
        const { tensors } = parseSafetensors(write({ a: { dtype: 'F16', shape: [5], bytes: new Uint8Array(halves.buffer) } }));
        expect(Array.from(/** @type {any} */ (tensors.get('a')).data)).toEqual([1, 2 ** -24, -2.5, -0, 65504]);
    });

    it('refuses an unknown type, a wrong extent and a truncated file', () => {
        expect(() => parseSafetensors(write({ a: { dtype: 'I8', shape: [1], bytes: new Uint8Array(1) } }))).toThrow(/unsupported type/);
        expect(() => parseSafetensors(write({ a: { dtype: 'F32', shape: [2], bytes: new Uint8Array(4) } }))).toThrow(/wrong extent/);
        expect(() => parseSafetensors(reader().slice(0, -4))).toThrow(/wrong extent/);
        expect(() => parseSafetensors(new ArrayBuffer(4))).toThrow(/truncated/);
    });

    it.each([NaN, Infinity, -Infinity])('refuses a %s value, in either type', (value) => {
        const single = new Uint8Array(new Float32Array([1, value]).buffer);
        const half = new Uint8Array(new Uint16Array([0x3c00, Number.isNaN(value) ? 0x7e00 : value > 0 ? 0x7c00 : 0xfc00]).buffer);
        expect(() => parseSafetensors(write({ a: { dtype: 'F32', shape: [2], bytes: single } }))).toThrow(/a: value 1 is not finite/);
        expect(() => parseSafetensors(write({ a: { dtype: 'F16', shape: [2], bytes: half } }))).toThrow(/a: value 1 is not finite/);
    });
});

describe('model loader', () => {
    it('fetches version 0 from the bundle, once', async () => {
        const fetched = vi.fn(async () => new Response(reader()));
        vi.stubGlobal('fetch', fetched);
        const loader = createModelLoader();
        expect(await loader.load('dice-reader-a')).toBe(await loader.load('dice-reader-a', 0));
        expect(fetched.mock.calls).toEqual([['/vision/dice-reader-a.v0.safetensors']]);
    });

    it('asks each source in turn and says when none has the version', async () => {
        const loader = createModelLoader([async () => null, async (_, version) => (version === 3 ? reader() : null)]);
        expect((await loader.load('dice-reader-a', 3)).outputs).toBe(7);
        await expect(loader.load('dice-reader-a', 4)).rejects.toThrow(/version 4/);
    });

    it('retries after a failure', async () => {
        let calls = 0;
        const loader = createModelLoader([
            async () => {
                if (calls++ === 0) throw new Error('offline');
                return reader();
            }
        ]);
        await expect(loader.load('dice-reader-a')).rejects.toThrow('offline');
        expect((await loader.load('dice-reader-a')).outputs).toBe(7);
    });

    it('refuses a file of another kind, or with a missing, extra or misshapen tensor', async () => {
        const metadata = { kind: 'dice-reader-a' };
        const tensors = readerTensors();
        const { 'conv0.bias': bias, ...missing } = tensors;
        await expect(loadReader(write(tensors, { kind: 'bar' }))).rejects.toThrow(/a bar model/);
        await expect(loadReader(write(missing, metadata))).rejects.toThrow(/conv0.bias/);
        await expect(loadReader(write({ ...tensors, extra: bias }, metadata))).rejects.toThrow(/unexpected tensor extra/);
        await expect(loadReader(write({ ...tensors, 'conv0.bias': { ...bias, shape: [4, 4] } }, metadata))).rejects.toThrow(/conv0.bias/);
    });

    it('refuses an input that is not a whole number of crops', async () => {
        const model = await loadReader(reader());
        expect(() => model.read(new Uint8Array(1000))).toThrow(/whole number/);
    });
});
