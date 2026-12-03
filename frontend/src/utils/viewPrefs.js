// Display settings the viewer keeps per subject (a match, say), in the interface's own storage and
// never in a database: nothing is recorded on the recipient's side and a display choice is not
// exported. One namespace holds one kind of setting; it keeps the most recently used keys only, so
// browsing a large library does not grow it without bound. A storage that throws (private window,
// blocked site data) only means the setting is not remembered.

export const VIEW_PREFS_LIMIT = 200;

const PREFIX = 'blunderdb.viewPrefs.';

/**
 * @template T
 * @param {string} namespace one kind of setting, e.g. 'matchLegend'
 * @param {number} [limit]
 */
export function viewPrefs(namespace, limit = VIEW_PREFS_LIMIT) {
    const storageKey = PREFIX + namespace;

    /** @returns {[string, T][]} least recently used first */
    function load() {
        try {
            const parsed = JSON.parse(globalThis.localStorage?.getItem(storageKey) ?? '[]');
            return Array.isArray(parsed) ? parsed.filter((e) => Array.isArray(e) && e.length === 2) : [];
        } catch {
            return [];
        }
    }
    /** @param {[string, T][]} entries */
    function save(entries) {
        try {
            globalThis.localStorage?.setItem(storageKey, JSON.stringify(entries.slice(-limit)));
        } catch {
            // Not remembered: the setting starts from its default next time.
        }
    }

    return {
        /**
         * The setting kept for a key, or undefined. Reading counts as a use.
         * @param {string | number} key
         * @returns {T | undefined}
         */
        get(key) {
            const k = String(key);
            const entries = load();
            const i = entries.findIndex(([e]) => e === k);
            if (i < 0) return undefined;
            const [entry] = entries.splice(i, 1);
            save([...entries, entry]);
            return entry[1];
        },
        /**
         * @param {string | number} key
         * @param {T} value
         */
        set(key, value) {
            const k = String(key);
            save([...load().filter(([e]) => e !== k), [k, value]]);
        },
        /** @param {string | number} key */
        delete(key) {
            const k = String(key);
            save(load().filter(([e]) => e !== k));
        }
    };
}
