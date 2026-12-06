/**
 * sendActions.js — the handlers of actionCatalog.js's « Envoyer » group, on any object a menu is
 * opened on: copy it to another open base, add it to the lot, add a position to a collection.
 * The copies go through transferService.js, with the same history to take them back.
 */

import { get } from 'svelte/store';
import { activeGroupId, libraryMark, writingOnLibrary } from '../stores/groupActivityStore.js';
import { tabGroupsStore } from '../stores/libraryGroupStore.js';
import { collectionsStore } from '../stores/collectionStore.js';
import { copyToGroup, transferToGroup, addToBasket } from './transferService.js';
import { setStatusBarMessage } from './databaseService.js';
import { AddPositionToCollection } from '../../wailsjs/go/database/Database.js';
import { logger } from '../utils/logger.js';
import { t, tMsg } from '../i18n';

/** The open bases other than the one on screen, by name. @returns {{ id: number, name: string }[]} */
export function otherBases() {
    const active = get(activeGroupId);
    return get(tabGroupsStore)
        .filter((g) => g.id !== active)
        .map((g) => ({ id: g.id, name: g.name || get(t)('libraryGroups.unnamed') }));
}

/**
 * The context and handlers of the send group for one row of the base on screen. A menu opened on
 * a row of a multiple selection sends the whole selection, in one transfer to a base.
 * @param {import('../stores/transferBasketStore.js').TransferKind} kind
 * @param {number} id
 * @param {string} label
 * @param {{ id: number, label: string }[]} [selection] the rows selected with Ctrl/Shift+click
 * @returns {{ otherBases: { id: number, name: string }[], collections?: { id: number, name: string }[], do: Record<string, (arg?: any) => any> }}
 */
export function sendContext(kind, id, label, selection = []) {
    const rows = selection.length > 1 && selection.some((r) => r.id === id) ? selection : [{ id, label }];
    const items = () => rows.map((r) => ({ group: get(activeGroupId), kind, id: r.id, label: r.label }));
    /** @type {Record<string, (arg?: any) => any>} */
    const handlers = {
        copyTo: (/** @type {number} */ dst) => (rows.length === 1 ? copyToGroup(dst, items()[0]) : transferToGroup(dst, items())),
        addToLot: () => items().forEach(addToBasket)
    };
    if (kind !== 'position') return { otherBases: otherBases(), do: handlers };
    // The menu reads the id and the collections now and acts on a later click.
    const mark = libraryMark();
    handlers.addToCollection = async (/** @type {{ id: number, name: string }} */ c) => {
        try {
            if (!(await writingOnLibrary(mark, async () => (await AddPositionToCollection(c.id, id), true)))) return;
            setStatusBarMessage(tMsg('collection.positionAdded'));
        } catch (error) {
            logger.error('adding the position to a collection failed:', error);
            setStatusBarMessage(tMsg('transfer.failed', { error: String(error) }));
        }
    };
    const collections = get(collectionsStore).map((c) => ({ id: c.id, name: c.name }));
    return { otherBases: otherBases(), collections, do: handlers };
}
