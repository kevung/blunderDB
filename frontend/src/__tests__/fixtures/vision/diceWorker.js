// In-process stand-ins for the Workers of the dice pass, and the real networks for them.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { createDiceWorkerCore } from '../../../vision/diceWorkerCore.js';
import { buildModel } from '../../../vision/nets/models.js';

const WEIGHTS = join(__dirname, '..', '..', '..', '..', 'public', 'vision');

/**
 * The bundled networks, each remembering what it was asked: a synthetic video repeats a few
 * images, and computing them again would take minutes.
 * @returns {ReturnType<typeof import('../../../vision/nets/models.js').createModelLoader>}
 */
export function rememberingLoader() {
    /** @template T @param {(bytes: Uint8Array, ...rest: any[]) => T} compute */
    const remember = (compute) => {
        /** @type {Map<string, T>} */
        const known = new Map();
        return (/** @type {Uint8Array} */ bytes, /** @type {any[]} */ ...rest) => {
            const key = Buffer.from(bytes.buffer, bytes.byteOffset, bytes.byteLength).toString('latin1') + rest;
            let answer = known.get(key);
            if (!answer) known.set(key, (answer = compute(bytes, ...rest)));
            return answer;
        };
    };
    /** @type {Map<string, any>} */
    const models = new Map();
    const load = (/** @type {any} */ kind) => {
        if (!models.has(kind)) {
            const model = /** @type {any} */ (buildModel(kind, new Uint8Array(readFileSync(join(WEIGHTS, `${kind}.v0.safetensors`))).buffer));
            if (model.detect) models.set(kind, { ...model, detect: remember(model.detect) });
            else {
                const one = remember((crop) => model.read(crop));
                const size = model.width * model.height;
                const read = (/** @type {Uint8Array} */ crops) =>
                    Float32Array.from({ length: (crops.length / size) * model.outputs }, (_, i) => one(crops.subarray(Math.floor(i / 7) * size, (Math.floor(i / 7) + 1) * size))[i % 7]);
                models.set(kind, { ...model, read });
            }
        }
        return models.get(kind);
    };
    return /** @type {any} */ ({ load: async (/** @type {any} */ kind) => load(kind) });
}

/**
 * A Worker in this thread. @param {(message: any, post: (message: object) => void) => unknown} handle
 */
export function fakeWorker(handle) {
    const worker = {
        /** @type {((e: { data: any }) => void) | null} */
        onmessage: null,
        onerror: null,
        terminated: false,
        /** @param {any} message */
        postMessage: (message) => void handle(message, (data) => setTimeout(() => worker.terminated || worker.onmessage?.({ data }), 0)),
        terminate: () => void (worker.terminated = true)
    };
    return /** @type {Worker & { terminated: boolean }} */ (/** @type {unknown} */ (worker));
}

/** Workers running the real core. @param {ReturnType<typeof rememberingLoader>} loader */
export function realWorkers(loader) {
    return () => {
        /** @type {(message: object) => void} */
        let reply = () => {};
        const core = createDiceWorkerCore({ post: (m) => reply(m), loader });
        return fakeWorker((message, post) => {
            reply = post;
            return core.handle(message);
        });
    };
}
