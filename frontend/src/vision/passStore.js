/**
 * Ce qu'une passe garde, dans IndexedDB : cela reste sur le poste, hors base et jamais exporté avec
 * elle. Une passe est nommée par l'appelant (l'identité de la vidéo) ; elle a un en-tête et une
 * lecture par instant, ce qui permet de la reprendre où elle s'est arrêtée.
 */

/**
 * @template Head
 * @template {{ ms: number }} Reading
 * @typedef {object} PassStore
 * @property {() => Promise<Head | undefined>} head
 * @property {(head: Head) => Promise<void>} putHead
 * @property {() => Promise<number[]>} instants les instants déjà lus, croissants
 * @property {(readings: Reading[]) => Promise<void>} put
 * @property {() => Promise<Reading[]>} readings par instant croissant
 * @property {(from: number, to: number) => Promise<Reading[]>} between celles des instants de `from` à `to` compris, croissants
 * @property {() => Promise<void>} clear
 * @property {() => void} close
 */

/** @template T @param {IDBRequest<T>} request @returns {Promise<T>} */
function result(request) {
    return new Promise((resolve, reject) => {
        request.onsuccess = () => resolve(request.result);
        request.onerror = () => reject(request.error);
    });
}

/** @param {IDBTransaction} tx @returns {Promise<void>} */
function committed(tx) {
    return new Promise((resolve, reject) => {
        tx.oncomplete = () => resolve();
        tx.onerror = () => reject(tx.error);
        tx.onabort = () => reject(tx.error ?? new Error('vision: pass store transaction aborted'));
    });
}

/**
 * @param {string} database @param {string} pass @param {{ indexedDB?: IDBFactory }} [options]
 * @returns {Promise<PassStore<any, any>>}
 */
export async function openPassStore(database, pass, { indexedDB = globalThis.indexedDB } = {}) {
    const open = indexedDB.open(database, 1);
    open.onupgradeneeded = () => {
        open.result.createObjectStore('heads');
        open.result.createObjectStore('readings');
    };
    const db = await result(open);
    const all = IDBKeyRange.bound([pass, -Infinity], [pass, Infinity]);
    const store = (/** @type {'heads' | 'readings'} */ name) => db.transaction(name, 'readonly').objectStore(name);
    return {
        head: () => result(store('heads').get(pass)),
        putHead(head) {
            const tx = db.transaction('heads', 'readwrite');
            tx.objectStore('heads').put(head, pass);
            return committed(tx);
        },
        async instants() {
            const keys = await result(store('readings').getAllKeys(all));
            return keys.map((key) => /** @type {[string, number]} */ (key)[1]);
        },
        put(readings) {
            const tx = db.transaction('readings', 'readwrite');
            for (const reading of readings) tx.objectStore('readings').put(reading, [pass, reading.ms]);
            return committed(tx);
        },
        readings: () => result(store('readings').getAll(all)),
        between: (from, to) => result(store('readings').getAll(IDBKeyRange.bound([pass, from], [pass, to]))),
        clear() {
            const tx = db.transaction(['heads', 'readings'], 'readwrite');
            tx.objectStore('heads').delete(pass);
            tx.objectStore('readings').delete(all);
            return committed(tx);
        },
        close: () => db.close()
    };
}
