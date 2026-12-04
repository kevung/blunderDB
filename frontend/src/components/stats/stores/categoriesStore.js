import { writable, get } from 'svelte/store';
import { ComputeCategoryStats, CategoryPositionIDs } from '../../../../wailsjs/go/database/Database.js';
import { loadPositionsFromSelection } from '../../../services/positionLoader.js';

// The measurable categories of the filter: structure, pip gap and theme, against the library at
// the player's level. Fetched only while a tab that shows them is open.

export const categoriesStore = writable(/** @type {any} */ (null));
export const categoriesLoadingStore = writable(false);
export const categoriesErrorStore = writable(/** @type {string|null} */ (null));
/** The plan of play the categories are narrowed to ('' = all). */
export const categoriesPlanStore = writable('');
/** The filter the categories were computed under: their counts open positions under it. */
export const categoriesFilterStore = writable(/** @type {any} */ (null));
/** Keys of the groups ticked « Viser », whose excess fills the goal gauge. */
export const categoriesAimedStore = writable(/** @type {Set<string>} */ (new Set()));

/** @type {string|null} */
let _cachedKey = null;
let _seq = 0;
/** @type {{ filter: any, key: string|number } | null} */
let _last = null;

/**
 * @param {any} filter
 * @param {string|number} invalidationKey
 */
export async function refreshCategories(filter, invalidationKey) {
    _last = { filter, key: invalidationKey };
    const plan = get(categoriesPlanStore);
    const key = JSON.stringify(filter) + '||' + plan + '||' + invalidationKey;
    if (key === _cachedKey && get(categoriesStore) !== null) return;
    _cachedKey = key;
    const seq = ++_seq;
    categoriesLoadingStore.set(true);
    categoriesErrorStore.set(null);
    try {
        const res = await ComputeCategoryStats(filter, plan);
        if (seq !== _seq) return;
        categoriesFilterStore.set(filter);
        categoriesStore.set(res);
        if (res?.ReferencePending) followReference(filter, plan, seq);
    } catch (err) {
        if (seq !== _seq) return;
        _cachedKey = null;
        categoriesErrorStore.set(/** @type {any} */ (err)?.message ?? String(err));
        categoriesStore.set(null);
    } finally {
        if (seq === _seq) categoriesLoadingStore.set(false);
    }
}

/** How often the panel asks again while the library's reference is computed. */
export const REFERENCE_POLL_MS = 1000;

/**
 * Ask again, without the loading state, until the library's reference is there: the player's
 * own rows stay shown meanwhile, and the backend reads them from its cache.
 * @param {any} filter
 * @param {string} plan
 * @param {number} seq
 */
function followReference(filter, plan, seq) {
    setTimeout(async () => {
        if (seq !== _seq) return;
        try {
            const res = await ComputeCategoryStats(filter, plan);
            if (seq !== _seq) return;
            categoriesStore.set(res);
            if (res?.ReferencePending) followReference(filter, plan, seq);
        } catch (err) {
            if (seq !== _seq) return;
            _cachedKey = null;
            categoriesErrorStore.set(/** @type {any} */ (err)?.message ?? String(err));
        }
    }, REFERENCE_POLL_MS);
}

/**
 * Open the positions behind a group: its errors, or every decision it is counted over.
 * @param {string} key
 * @param {boolean} errorsOnly
 */
export async function openCategoryPositions(key, errorsOnly) {
    const filter = get(categoriesFilterStore);
    if (!filter) return;
    const ids = await CategoryPositionIDs(filter, get(categoriesPlanStore), key, errorsOnly);
    loadPositionsFromSelection(ids ?? []);
}

/** @param {string} key */
export function toggleAimed(key) {
    categoriesAimedStore.update((s) => {
        const next = new Set(s);
        if (next.has(key)) next.delete(key);
        else next.add(key);
        return next;
    });
}

/**
 * Narrow the categories to one plan of play ('' = all) and recompute them.
 * @param {string} gameType
 */
export function setCategoriesPlan(gameType) {
    categoriesPlanStore.set(gameType);
    if (_last) refreshCategories(_last.filter, _last.key);
}
