// The exchange bar of the « Autres bases » panel: what leaves (the position on screen, the list
// browsed, the lot, the whole base) into which open base, previewed by the backend on the same
// batches the copy sends (PlanTransferToGroup → the export plan, sorted by what the destination
// holds), then copied through the one transfer (transferService.js). Both leave behind the same
// families, keyed as the transfer command's flags.
import { get } from 'svelte/store';
import { PlanTransferToGroup } from '../../wailsjs/go/gui/App.js';
import { activeGroupId, activateGroup } from '../stores/libraryGroupStore.js';
import { positionStore, listedIds } from '../stores/positionStore.js';
import { batchesOf, copyPositionToPane, transferBatches, pourBasket, liveBasketItems } from './transferService.js';
import { openPositionIDs } from './positionLoader.js';

/** @typedef {'position' | 'list' | 'lot' | 'all'} ExchangeWhat */
/** @typedef {import('./transferService.js').TransferBatch} TransferBatch */

/** @param {number} group @returns {TransferBatch} */
const batch = (group) => ({ group, positionIDs: [], matchIDs: [], tournamentIDs: [], collectionIDs: [], lessonIDs: [], deckIDs: [] });

/**
 * The batches what names, as the backend takes them, leaving the families of without behind;
 * none when there is nothing to send (a draft on the board, an empty lot).
 * @param {ExchangeWhat} what
 * @param {string[]} [without]
 * @returns {Promise<TransferBatch[]>}
 */
export async function exchangeBatches(what, without = []) {
    const batches = await namedBatches(what);
    return without.length > 0 ? batches.map((b) => ({ ...b, without })) : batches;
}

/**
 * @param {ExchangeWhat} what
 * @returns {Promise<TransferBatch[]>}
 */
async function namedBatches(what) {
    const here = get(activeGroupId);
    switch (what) {
        case 'position': {
            const id = get(positionStore)?.id;
            return id ? [{ ...batch(here), positionIDs: [id] }] : [];
        }
        case 'list': {
            const ids = await listedIds();
            return ids.length > 0 ? [{ ...batch(here), positionIDs: ids }] : [];
        }
        case 'lot':
            return batchesOf(liveBasketItems());
        case 'all':
            return [{ ...batch(here), whole: true }];
    }
    return [];
}

/**
 * What copying what into dst would add there and find already there; null when there is nothing
 * to send.
 * @param {ExchangeWhat} what
 * @param {number} dst
 * @param {string[]} [without] the families left behind
 * @returns {Promise<import('../../wailsjs/go/models').gui.TransferPlan | null>}
 */
export async function planExchange(what, dst, without = []) {
    const batches = (await exchangeBatches(what, without)).filter((b) => b.group !== dst);
    if (batches.length === 0) return null;
    return PlanTransferToGroup(dst, /** @type {any} */ (batches));
}

/**
 * Copies what into the base of group dst, leaving the families of without behind. The position
 * alone, with every family it carries, goes as the panel's own copy does, with its receipt; one of
 * them left behind, it goes through the transfer and the status bar tells the account. Of the lot,
 * the rows that leave (leaves) leave the lot once copied.
 * @param {ExchangeWhat} what
 * @param {number} dst
 * @param {string[]} [without] the families left behind, those the choice can carry only
 * @param {(item: import('./transferService.js').TransferItem) => boolean} [leaves]
 */
export async function copyExchange(what, dst, without = [], leaves = () => true) {
    if (what === 'lot') return pourBasket(dst, without, leaves);
    if (what === 'position' && without.length > 0) return transferBatches(dst, await exchangeBatches(what, without), { say: true });
    if (what === 'position') {
        const id = get(positionStore)?.id;
        if (!id) return false;
        return copyPositionToPane(dst, { group: get(activeGroupId), kind: 'position', id, label: `#${id}` });
    }
    return transferBatches(dst, await exchangeBatches(what, without));
}

/**
 * Opens positions named in several bases: those of the base on screen first, else those of the
 * first base that names some, which comes on screen.
 * @param {{ group: number, ids: number[] }[]} groups
 */
async function openGroupPositions(groups) {
    const withIds = groups.filter((g) => g.ids.length > 0);
    const g = withIds.find((x) => x.group === get(activeGroupId)) ?? withIds[0];
    if (!g) return false;
    if (g.group !== get(activeGroupId) && !(await activateGroup(g.group))) return false;
    openPositionIDs(g.ids);
    return true;
}

/**
 * Opens the lot's positions, or one row's when given: a match, a tournament, a collection or a
 * lesson in the lot is not a position and opens nothing here.
 * @param {import('./transferService.js').TransferItem[]} items
 */
export function openLotPositions(items) {
    /** @type {Map<number, number[]>} */
    const byGroup = new Map();
    for (const i of items) if (i.kind === 'position') byGroup.set(i.group, [...(byGroup.get(i.group) ?? []), i.id]);
    return openGroupPositions([...byGroup].map(([group, ids]) => ({ group, ids })));
}

/**
 * Opens the positions behind one count of the plan: those of the base on screen first, else those
 * of the first base they come from, which comes on screen.
 * @param {import('../../wailsjs/go/models').gui.TransferPlan | null} plan
 * @param {'added' | 'held'} family
 */
export function openPlanned(plan, family) {
    return openGroupPositions((plan?.groups ?? []).map((g) => ({ group: g.group, ids: g[family] ?? [] })));
}
