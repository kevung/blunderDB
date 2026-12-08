import { describe, it, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/gui/App.js', () => ({
    TransferToGroup: vi.fn(),
    PlanTransferToGroup: vi.fn(),
    SetLibraryGroupLocked: vi.fn(),
    CopyPositionToGroup: vi.fn(),
    UndoPositionCopy: vi.fn()
}));
vi.mock('../services/databaseService.js', () => ({ setStatusBarMessage: vi.fn() }));
vi.mock('../services/positionLoader.js', () => ({ openPositionIDs: vi.fn() }));
vi.mock('../stores/libraryCountsStore.js', () => ({ refreshLibraryCounts: vi.fn() }));
vi.mock('../stores/libraryGroupStore.js', async (orig) => {
    const { writable } = await import('svelte/store');
    return { ...(await orig()), tabGroupsStore: writable([]), activateGroup: vi.fn(async () => true) };
});
vi.mock('../stores/positionStore.js', async (orig) => ({ ...(await orig()), listedIds: vi.fn(async () => [4, 5]) }));

import { TransferToGroup, PlanTransferToGroup, CopyPositionToGroup } from '../../wailsjs/go/gui/App.js';
import { openPositionIDs } from '../services/positionLoader.js';
import { activateGroup, tabGroupsStore } from '../stores/libraryGroupStore.js';
import { groupIdsStore, activeGroupId } from '../stores/groupActivityStore.js';
import { positionStore, emptyPosition, listedIds } from '../stores/positionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { transferBasketStore, lockedGroupsStore } from '../stores/transferBasketStore.js';
import { exchangeBatches, planExchange, copyExchange, openPlanned } from '../services/exchangeService.js';

const empty = { positionIDs: [], matchIDs: [], tournamentIDs: [], collectionIDs: [], lessonIDs: [], deckIDs: [] };
const done = { receipt: 0, group: 2, positions: 1, matches: 0, tournaments: 0, alreadyHeld: 0, collections: 0, lessons: 0, errors: [], cancelled: false };

describe('exchangeService', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        /** @type {any} */ (tabGroupsStore).set(
            /** @type {any} */ ([
                { id: 1, path: '/libs/mine.db' },
                { id: 2, path: '/libs/club.db' },
                { id: 3, path: '/libs/cours.db' }
            ])
        );
        groupIdsStore.set([1, 2, 3]);
        activeGroupId.set(1);
        lockedGroupsStore.set(new Set());
        transferBasketStore.set([]);
        databasePathStore.set('/libs/mine.db');
        positionStore.set({ ...emptyPosition(), id: 7 });
        vi.mocked(TransferToGroup).mockResolvedValue(/** @type {any} */ (done));
        vi.mocked(CopyPositionToGroup).mockResolvedValue(/** @type {any} */ (done));
    });

    it('names, for each choice, the batches the copy and its preview send', async () => {
        expect(await exchangeBatches('position')).toEqual([{ group: 1, ...empty, positionIDs: [7] }]);
        expect(await exchangeBatches('list')).toEqual([{ group: 1, ...empty, positionIDs: [4, 5] }]);
        expect(await exchangeBatches('all')).toEqual([{ group: 1, ...empty, whole: true }]);
        // A lot row whose group has since opened another file names nothing any more.
        transferBasketStore.set([
            { group: 2, kind: 'match', id: 3, label: '', path: '/libs/club.db' },
            { group: 3, kind: 'position', id: 9, label: '', path: '/libs/old.db' }
        ]);
        expect(await exchangeBatches('lot')).toEqual([{ group: 2, ...empty, matchIDs: [3] }]);
    });

    it('sends nothing for a draft, an empty list or an empty lot', async () => {
        positionStore.set({ ...emptyPosition(), id: 0 });
        vi.mocked(listedIds).mockResolvedValueOnce([]);
        expect(await exchangeBatches('position')).toEqual([]);
        expect(await exchangeBatches('list')).toEqual([]);
        expect(await exchangeBatches('lot')).toEqual([]);
        expect(await planExchange('position', 2)).toBeNull();
        expect(PlanTransferToGroup).not.toHaveBeenCalled();
    });

    it('previews without the destination’s own rows', async () => {
        transferBasketStore.set([
            { group: 2, kind: 'position', id: 3, label: '', path: '/libs/club.db' },
            { group: 1, kind: 'position', id: 8, label: '', path: '/libs/mine.db' }
        ]);
        vi.mocked(PlanTransferToGroup).mockResolvedValue(/** @type {any} */ ({ positions: 1, added: 1, held: 0, groups: [] }));
        await planExchange('lot', 2);
        expect(PlanTransferToGroup).toHaveBeenCalledWith(2, [{ group: 1, ...empty, positionIDs: [8] }]);
    });

    it('copies the position alone with its receipt, the whole base as one batch, the lot out of the lot', async () => {
        await copyExchange('position', 2);
        expect(CopyPositionToGroup).toHaveBeenCalledWith(1, 7, 2);

        await copyExchange('all', 3);
        expect(TransferToGroup).toHaveBeenLastCalledWith(3, [{ group: 1, ...empty, whole: true }]);

        transferBasketStore.set([{ group: 1, kind: 'position', id: 8, label: '', path: '/libs/mine.db' }]);
        expect(await copyExchange('lot', 2)).toBe(true);
        expect(TransferToGroup).toHaveBeenLastCalledWith(2, [{ group: 1, ...empty, positionIDs: [8] }]);
        expect(get(transferBasketStore)).toEqual([]);
    });

    it('a locked destination takes nothing', async () => {
        lockedGroupsStore.set(new Set([2]));
        expect(await copyExchange('all', 2)).toBe(false);
        expect(TransferToGroup).not.toHaveBeenCalled();
    });

    it('a count of the preview opens its positions, in the base on screen first', async () => {
        const plan = /** @type {any} */ ({
            positions: 3,
            added: 2,
            held: 1,
            groups: [
                { group: 2, added: [11], held: [] },
                { group: 1, added: [5], held: [6] }
            ]
        });
        await openPlanned(plan, 'added');
        expect(activateGroup).not.toHaveBeenCalled();
        expect(openPositionIDs).toHaveBeenLastCalledWith([5]);

        plan.groups[1].added = [];
        await openPlanned(plan, 'added');
        expect(activateGroup).toHaveBeenCalledWith(2);
        expect(openPositionIDs).toHaveBeenLastCalledWith([11]);

        expect(await openPlanned(plan, 'held')).toBe(true);
        expect(await openPlanned(null, 'held')).toBe(false);
    });
});
