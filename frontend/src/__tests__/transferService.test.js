import { describe, it, expect, vi, beforeEach } from 'vitest';
import { get, writable } from 'svelte/store';

vi.mock('../../wailsjs/go/gui/App.js', () => ({ TransferToGroup: vi.fn(), SetLibraryGroupLocked: vi.fn(), CopyPositionToGroup: vi.fn(), UndoPositionCopy: vi.fn() }));
vi.mock('../services/databaseService.js', () => ({ setStatusBarMessage: vi.fn() }));
vi.mock('../stores/libraryGroupStore.js', () => ({
    tabGroupsStore: writable([
        { id: 1, path: '/libs/mine.db' },
        { id: 2, path: '/libs/club.db' }
    ]),
    groupName: (/** @type {string} */ path) => (path.split('/').pop() || '').replace(/\.db$/, '')
}));
vi.mock('../stores/libraryCountsStore.js', () => ({ refreshLibraryCounts: vi.fn() }));

import { TransferToGroup, SetLibraryGroupLocked, CopyPositionToGroup, UndoPositionCopy } from '../../wailsjs/go/gui/App.js';
import { setStatusBarMessage } from '../services/databaseService.js';
import { tabGroupsStore } from '../stores/libraryGroupStore.js';
import { transferBasketStore, lockedGroupsStore, forgetTransferGroup, transferHistoryStore } from '../stores/transferBasketStore.js';
import { groupIdsStore, activeGroupId, groupActivityStore, takeActivity, groupSwitchingStore, librariesWrittenStore } from '../stores/groupActivityStore.js';
import { matchPanelRefreshTriggerStore, dbMutationCounterStore } from '../stores/uiStore.js';
import { elsewhereStore } from '../stores/elsewhereStore.js';
import { positionStore, emptyPosition } from '../stores/positionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { batchesOf, transferToGroup, toggleBasket, pourBasket, toggleGroupLock, dropTransferItem, addToBasket, undoPaneCopy } from '../services/transferService.js';

const done = { receipt: 0, group: 2, positions: 1, matches: 1, tournaments: 0, alreadyHeld: 0, collections: 0, lessons: 0, decks: 0, errors: [], cancelled: false };
const lastMessage = () => vi.mocked(setStatusBarMessage).mock.calls.at(-1)?.[0];

describe('transferService', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        transferBasketStore.set([]);
        lockedGroupsStore.set(new Set());
        groupIdsStore.set([1, 2]);
        activeGroupId.set(1);
        groupActivityStore.set(new Map());
        databasePathStore.set('/libs/mine.db');
        positionStore.set({ ...emptyPosition(), id: 7 });
        transferHistoryStore.set([]);
        vi.mocked(TransferToGroup).mockResolvedValue(done);
    });

    it('copies a position dropped on the other split pane straight in, and offers to take it back', async () => {
        vi.mocked(CopyPositionToGroup).mockResolvedValue({ ...done, matches: 0, receipt: 3 });
        dropTransferItem({ pane: 2 }, { group: 1, kind: 'position', id: 7, label: '#7' });
        await vi.waitFor(() => expect(get(transferHistoryStore)).toEqual([{ dst: 2, receipt: 3, name: 'club' }]));
        expect(CopyPositionToGroup).toHaveBeenCalledWith(1, 7, 2);
        expect(TransferToGroup).not.toHaveBeenCalled();
        expect(lastMessage()).toEqual(expect.objectContaining({ i18nKey: 'transfer.done' }));
        expect(await undoPaneCopy()).toBe(true);
        expect(UndoPositionCopy).toHaveBeenCalledWith(3);
        expect(get(transferHistoryStore)).toEqual([]);
        expect(lastMessage()).toEqual(expect.objectContaining({ i18nKey: 'transfer.undone' }));
    });

    it('keeps every copy of the session and takes them back newest first', async () => {
        vi.mocked(CopyPositionToGroup)
            .mockResolvedValueOnce({ ...done, matches: 0, receipt: 3 })
            .mockResolvedValueOnce({ ...done, matches: 0, receipt: 4 });
        dropTransferItem({ pane: 2 }, { group: 1, kind: 'position', id: 7, label: '#7' });
        await vi.waitFor(() => expect(get(transferHistoryStore)).toHaveLength(1));
        dropTransferItem({ pane: 2 }, { group: 1, kind: 'position', id: 8, label: '#8' });
        await vi.waitFor(() => expect(get(transferHistoryStore)).toHaveLength(2));
        expect(await undoPaneCopy()).toBe(true);
        expect(UndoPositionCopy).toHaveBeenLastCalledWith(4);
        vi.mocked(UndoPositionCopy).mockRejectedValueOnce('the copied position has changed since the copy');
        expect(await undoPaneCopy()).toBe(false);
        expect(UndoPositionCopy).toHaveBeenLastCalledWith(3);
        expect(get(transferHistoryStore)).toEqual([]);
    });

    it('a tournament and an Anki deck go into their own fields of the batch', () => {
        expect(
            batchesOf([
                { group: 1, kind: 'tournament', id: 5, label: 'Open' },
                { group: 1, kind: 'deck', id: 8, label: 'Primes' }
            ])
        ).toEqual([{ group: 1, positionIDs: [], matchIDs: [], tournamentIDs: [5], collectionIDs: [], lessonIDs: [], deckIDs: [8] }]);
    });

    it('offers nothing to take back when the pane held the position, and a locked pane refuses', async () => {
        vi.mocked(CopyPositionToGroup).mockResolvedValue({ ...done, positions: 0, matches: 0, receipt: 0 });
        dropTransferItem({ pane: 2 }, { group: 1, kind: 'position', id: 7, label: '#7' });
        await vi.waitFor(() => expect(CopyPositionToGroup).toHaveBeenCalled());
        await Promise.resolve();
        expect(get(transferHistoryStore)).toEqual([]);
        lockedGroupsStore.set(new Set([2]));
        vi.mocked(CopyPositionToGroup).mockClear();
        dropTransferItem({ pane: 2 }, { group: 1, kind: 'position', id: 7, label: '#7' });
        await Promise.resolve();
        expect(CopyPositionToGroup).not.toHaveBeenCalled();
        expect(lastMessage()).toEqual(expect.objectContaining({ i18nKey: 'transfer.locked' }));
    });

    it('sends one batch per source group, each id once', () => {
        expect(
            batchesOf([
                { group: 1, kind: 'position', id: 7, label: '' },
                { group: 1, kind: 'position', id: 7, label: '' },
                { group: 1, kind: 'match', id: 3, label: '' },
                { group: 2, kind: 'lesson', id: 4, label: '' }
            ])
        ).toEqual([
            { group: 1, positionIDs: [7], matchIDs: [3], collectionIDs: [], lessonIDs: [], tournamentIDs: [], deckIDs: [] },
            { group: 2, positionIDs: [], matchIDs: [], collectionIDs: [], lessonIDs: [4], tournamentIDs: [], deckIDs: [] }
        ]);
    });

    it('copies a row dropped on another group, and badges that group off screen', async () => {
        dropTransferItem(2, { group: 1, kind: 'match', id: 3, label: 'A – B' });
        await vi.waitFor(() => expect(get(groupActivityStore).get(2)?.state).toBe('done'));
        expect(TransferToGroup).toHaveBeenCalledWith(2, [{ group: 1, positionIDs: [], matchIDs: [3], collectionIDs: [], lessonIDs: [], tournamentIDs: [], deckIDs: [] }]);
    });

    it('keeps the receipt of a match copy that created rows, to take it back', async () => {
        vi.mocked(TransferToGroup).mockResolvedValue({ ...done, receipt: 5 });
        expect(await transferToGroup(2, [{ group: 1, kind: 'match', id: 3, label: '' }])).toBe(true);
        expect(get(transferHistoryStore)).toEqual([{ dst: 2, receipt: 5, name: 'club' }]);
        vi.mocked(UndoPositionCopy).mockResolvedValue(undefined);
        expect(await undoPaneCopy()).toBe(true);
        expect(UndoPositionCopy).toHaveBeenCalledWith(5);
        expect(get(transferHistoryStore)).toEqual([]);
    });

    it('drops nothing on the group the row comes from', () => {
        dropTransferItem(1, { group: 1, kind: 'match', id: 3, label: '' });
        expect(TransferToGroup).not.toHaveBeenCalled();
    });

    it('refuses a locked group and says so, without calling the backend', async () => {
        vi.mocked(SetLibraryGroupLocked).mockResolvedValue(undefined);
        await toggleGroupLock(2);
        expect(SetLibraryGroupLocked).toHaveBeenCalledWith(2, true);
        expect(await transferToGroup(2, [{ group: 1, kind: 'position', id: 7, label: '' }])).toBe(false);
        expect(TransferToGroup).not.toHaveBeenCalled();
        expect(lastMessage()).toEqual(expect.objectContaining({ i18nKey: 'transfer.locked' }));
    });

    it('fills the basket with the position on the board, and the same gesture takes it out', () => {
        toggleBasket();
        expect(get(transferBasketStore)).toEqual([{ group: 1, kind: 'position', id: 7, label: '#7', path: '/libs/mine.db' }]);
        toggleBasket();
        expect(get(transferBasketStore)).toEqual([]);
    });

    it('keeps a draft out of the basket', () => {
        positionStore.set(emptyPosition());
        toggleBasket();
        expect(get(transferBasketStore)).toEqual([]);
        expect(lastMessage()).toEqual(expect.objectContaining({ i18nKey: 'transfer.basketDraft' }));
    });

    it('pours the basket at once and empties what it copied', async () => {
        addToBasket({ group: 1, kind: 'position', id: 7, label: '' });
        addToBasket({ group: 1, kind: 'collection', id: 2, label: '' });
        expect(await pourBasket(2)).toBe(true);
        expect(TransferToGroup).toHaveBeenCalledTimes(1);
        expect(TransferToGroup).toHaveBeenCalledWith(2, [{ group: 1, positionIDs: [7], matchIDs: [], collectionIDs: [2], lessonIDs: [], tournamentIDs: [], deckIDs: [] }]);
        expect(get(transferBasketStore)).toEqual([]);
    });

    it('keeps the basket when the transfer fails', async () => {
        vi.mocked(TransferToGroup).mockResolvedValue({ ...done, errors: ['boom'] });
        addToBasket({ group: 1, kind: 'position', id: 7, label: '' });
        expect(await pourBasket(2)).toBe(false);
        expect(get(transferBasketStore)).toHaveLength(1);
    });

    it('drops the rows of a group that has since opened another file', async () => {
        addToBasket({ group: 1, kind: 'position', id: 7, label: '' });
        /** @type {import("svelte/store").Writable<any>} */ (tabGroupsStore).set([
            { id: 1, path: '/libs/other.db' },
            { id: 2, path: '/libs/club.db' }
        ]);
        expect(await pourBasket(2)).toBe(false);
        expect(TransferToGroup).not.toHaveBeenCalled();
        expect(get(transferBasketStore)).toEqual([]);
        /** @type {import("svelte/store").Writable<any>} */ (tabGroupsStore).set([
            { id: 1, path: '/libs/mine.db' },
            { id: 2, path: '/libs/club.db' }
        ]);
    });

    it('forgets the rows and the lock of a closed group', () => {
        addToBasket({ group: 2, kind: 'match', id: 1, label: '' });
        lockedGroupsStore.set(new Set([2]));
        forgetTransferGroup(2);
        expect(get(transferBasketStore)).toEqual([]);
        expect(get(lockedGroupsStore).has(2)).toBe(false);
    });
});

describe('a copy tells every panel of the base it wrote', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        lockedGroupsStore.set(new Set());
        groupIdsStore.set([1, 2]);
        activeGroupId.set(1);
        groupActivityStore.set(new Map());
        transferHistoryStore.set([]);
        takeActivity(2);
    });

    /** @returns {{ promise: Promise<any>, resolve: (v: any) => void }} */
    function deferred() {
        /** @type {(v: any) => void} */
        let resolve = () => {};
        const promise = new Promise((r) => (resolve = r));
        return { promise, resolve };
    }

    it('reads the match list and the statistics again when the base comes on screen before the copy ends', async () => {
        const answer = deferred();
        vi.mocked(TransferToGroup).mockReturnValue(answer.promise);
        const copy = transferToGroup(2, [{ group: 1, kind: 'match', id: 5, label: 'm' }]);
        // The user brings the arriving base forward while the copy still runs.
        takeActivity(2);
        activeGroupId.set(2);
        const matches = get(matchPanelRefreshTriggerStore);
        const mutations = get(dbMutationCounterStore);
        answer.resolve(done);
        await copy;
        expect(get(matchPanelRefreshTriggerStore)).toBe(matches + 1);
        expect(get(dbMutationCounterStore)).toBe(mutations + 1);
    });

    it('a copy ending during a switch away from its base marks the base to read again', async () => {
        activeGroupId.set(2);
        const answer = deferred();
        vi.mocked(TransferToGroup).mockReturnValue(answer.promise);
        const copy = transferToGroup(2, [{ group: 1, kind: 'match', id: 5, label: 'm' }]);
        groupSwitchingStore.set(true);
        const matches = get(matchPanelRefreshTriggerStore);
        answer.resolve(done);
        await copy;
        // The backend may already be bound to the base coming: nothing is read now.
        expect(get(matchPanelRefreshTriggerStore)).toBe(matches);
        groupSwitchingStore.set(false);
        activeGroupId.set(1);
        expect(takeActivity(2).stale).toBe(true);
    });

    it('a copy into a base off screen empties what the base on screen knows of the others', async () => {
        elsewhereStore.set({ key: 'k', view: /** @type {any} */ ({ groups: [] }), loading: false, error: '' });
        const writes = get(librariesWrittenStore);
        vi.mocked(TransferToGroup).mockResolvedValue(done);
        await transferToGroup(2, [{ group: 1, kind: 'match', id: 5, label: 'm' }]);
        expect(get(elsewhereStore).key).toBe('');
        expect(get(librariesWrittenStore)).toBe(writes + 1);
        expect(takeActivity(2).stale).toBe(true);
    });

    it('a copy cancelled half way still reads the arriving base again', async () => {
        activeGroupId.set(2);
        vi.mocked(TransferToGroup).mockResolvedValue({ ...done, cancelled: true });
        const matches = get(matchPanelRefreshTriggerStore);
        await transferToGroup(2, [{ group: 1, kind: 'match', id: 5, label: 'm' }]);
        expect(get(matchPanelRefreshTriggerStore)).toBe(matches + 1);
    });

    it('taking back a copy into a base off screen marks it to read again', async () => {
        transferHistoryStore.set([{ dst: 2, receipt: 9, name: 'club' }]);
        vi.mocked(UndoPositionCopy).mockResolvedValue(undefined);
        expect(await undoPaneCopy()).toBe(true);
        expect(takeActivity(2).stale).toBe(true);
    });
});
