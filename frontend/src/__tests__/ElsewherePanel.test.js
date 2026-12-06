// @ts-nocheck — doublures de test : les signatures typées (Wails, stores) exigent des objets complets.
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/gui/App.js', () => ({
    ElsewhereObjectInGroups: vi.fn(async () => []),
    TransferToGroup: vi.fn(),
    PlanTransferToGroup: vi.fn(async () => null),
    SetLibraryGroupLocked: vi.fn(),
    CopyPositionToGroup: vi.fn(),
    UndoPositionCopy: vi.fn()
}));
vi.mock('../../wailsjs/go/database/Database.js', () => ({ CountPositions: vi.fn(async () => 12) }));
vi.mock('../services/databaseService.js', () => ({ setStatusBarMessage: vi.fn(), createBaseBeside: vi.fn(), openDatabaseInNewGroup: vi.fn() }));
vi.mock('../services/elsewhereService.js', async (orig) => ({ ...(await orig()), loadElsewhere: vi.fn() }));
vi.mock('../services/positionLoader.js', () => ({ openPositionIDs: vi.fn() }));
vi.mock('../services/positionSheetService.js', () => ({ openIdsPrint: vi.fn() }));
vi.mock('../services/diagramService.js', () => ({ renderPositionSVG: vi.fn(() => '') }));
vi.mock('../stores/libraryCountsStore.js', () => ({ refreshLibraryCounts: vi.fn() }));
vi.mock('../stores/libraryGroupStore.js', async (orig) => {
    const { writable } = await import('svelte/store');
    return { ...(await orig()), tabGroupsStore: writable([]), activateGroup: vi.fn(async () => true) };
});

import { createBaseBeside, openDatabaseInNewGroup } from '../services/databaseService.js';
import { groupIdsStore, activeGroupId } from '../stores/groupActivityStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { exchangeToStore } from '../stores/transferBasketStore.js';
import ElsewherePanel from '../components/ElsewherePanel.svelte';

describe('ElsewherePanel', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        activeGroupId.set(1);
        exchangeToStore.set(0);
        databasePathStore.set('/libs/mine.db');
    });
    afterEach(cleanup);

    it('alone, it keeps the exchange bar, and « New base » makes the base created the destination', async () => {
        groupIdsStore.set([1]);
        vi.mocked(createBaseBeside).mockResolvedValue(2);
        const { getByTestId, queryByTestId } = render(ElsewherePanel);
        expect(getByTestId('elsewhere-alone')).toBeTruthy();
        expect(getByTestId('exchange-bar')).toBeTruthy();
        expect(queryByTestId('elsewhere-open-more')).toBeNull();
        await fireEvent.click(getByTestId('elsewhere-new-base'));
        await vi.waitFor(() => expect(get(exchangeToStore)).toBe(2));
    });

    it('beside another base, a base is opened or created from under the bar', async () => {
        groupIdsStore.set([1, 2]);
        vi.mocked(createBaseBeside).mockResolvedValue(0);
        const { getByTestId, queryByTestId } = render(ElsewherePanel);
        expect(queryByTestId('elsewhere-alone')).toBeNull();
        await fireEvent.click(getByTestId('elsewhere-open-more'));
        expect(openDatabaseInNewGroup).toHaveBeenCalledTimes(1);
        await fireEvent.click(getByTestId('elsewhere-new-base'));
        await vi.waitFor(() => expect(createBaseBeside).toHaveBeenCalledTimes(1));
        expect(get(exchangeToStore)).toBe(0);
    });

    it('with no base open there is no bar', () => {
        groupIdsStore.set([1]);
        databasePathStore.set('');
        const { queryByTestId } = render(ElsewherePanel);
        expect(queryByTestId('exchange-bar')).toBeNull();
        expect(queryByTestId('elsewhere-new-base')).toBeNull();
    });
});
