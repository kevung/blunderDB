/**
 * Le cache de la passe des dés, dans IndexedDB : il reste sur le poste, hors base et jamais exporté
 * avec elle. Une passe est nommée par l'appelant (l'identité de la vidéo) ; elle a un en-tête et une
 * lecture par instant, ce qui permet de la reprendre où elle s'est arrêtée.
 */

export const DICE_DB_NAME = 'blunderdb-vision-dice';

/**
 * @typedef {object} DicePassHead
 * @property {string} signature ce dont les lectures dépendent ; un en-tête d'une autre signature est périmé
 * @property {number} [radius]
 * @property {[number, Float32Array][]} [backgrounds] le fond de chaque tranche de la vidéo
 * @property {number} [endMs] le premier instant demandé après la dernière image, si elles s'arrêtent avant
 *
 * @typedef {{ ms: number, peaks: Float32Array, logp: Float32Array }} StoredReading
 *   tableaux vides pour un instant sans image : noire, ou après la dernière
 *
 * @typedef {object} DiceStore
 * @property {() => Promise<DicePassHead | undefined>} head
 * @property {(head: DicePassHead) => Promise<void>} putHead
 * @property {() => Promise<number[]>} instants les instants déjà lus, croissants
 * @property {(readings: StoredReading[]) => Promise<void>} put
 * @property {() => Promise<StoredReading[]>} readings par instant croissant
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
        tx.onabort = () => reject(tx.error ?? new Error('vision: dice cache transaction aborted'));
    });
}

/**
 * @param {string} pass @param {{ indexedDB?: IDBFactory }} [options] @returns {Promise<DiceStore>}
 */
export async function openDiceStore(pass, { indexedDB = globalThis.indexedDB } = {}) {
    const open = indexedDB.open(DICE_DB_NAME, 1);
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
        clear() {
            const tx = db.transaction(['heads', 'readings'], 'readwrite');
            tx.objectStore('heads').delete(pass);
            tx.objectStore('readings').delete(all);
            return committed(tx);
        },
        close: () => db.close()
    };
}
