/**
 * Un Worker qu'on interroge : chaque demande porte un `id` et reçoit `{ id, result }` ou
 * `{ id, error }`. Fermée ou en panne, la voie rejette tout ce qui attend.
 *
 * @param {Worker} worker
 */
export function createLane(worker) {
    let next = 0;
    let load = 0;
    /** @type {Error | null} */
    let broken = null;
    /** @type {Map<number, { resolve: (value: any) => void, reject: (err: Error) => void }>} */
    const waiting = new Map();
    worker.onmessage = ({ data }) => {
        const request = waiting.get(data.id);
        waiting.delete(data.id);
        if (data.error === undefined) request?.resolve(data.result);
        else request?.reject(new Error(data.error));
    };
    const fail = (/** @type {Error} */ err) => {
        broken = err;
        for (const { reject } of waiting.values()) reject(err);
        waiting.clear();
    };
    worker.onerror = (e) => fail(new Error(`vision: worker: ${e.message || 'failed to start'}`));
    return {
        get load() {
            return load;
        },
        /** @param {object} message @param {Transferable[]} [transfer] @returns {Promise<any>} */
        async ask(message, transfer = []) {
            if (broken) throw broken;
            load++;
            try {
                return await new Promise((resolve, reject) => {
                    waiting.set(next, { resolve, reject });
                    worker.postMessage({ ...message, id: next++ }, transfer);
                });
            } finally {
                load--;
            }
        },
        close() {
            worker.terminate();
            fail(new Error('vision: worker closed'));
        }
    };
}
