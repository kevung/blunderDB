import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/gui/App.js', () => ({
    TransferToGroup: vi.fn(),
    PlanTransferToGroup: vi.fn(),
    TransferFamilies: vi.fn(async () => [
        { key: 'analysis', default: true, withPositions: true },
        { key: 'comments', default: true, withPositions: true },
        { key: 'matches', default: true, carriedBy: ['tournaments'], rows: 'match' },
        { key: 'tournaments', default: true, rows: 'tournament' }
    ]),
    SetLibraryGroupLocked: vi.fn(),
    CopyPositionToGroup: vi.fn(),
    UndoPositionCopy: vi.fn()
}));
vi.mock('../../wailsjs/go/database/Database.js', () => ({ CountPositions: vi.fn(async () => 120) }));
vi.mock('../services/databaseService.js', () => ({ setStatusBarMessage: vi.fn(), createBaseBeside: vi.fn() }));
vi.mock('../services/positionLoader.js', () => ({ openPositionIDs: vi.fn() }));
vi.mock('../services/elsewhereService.js', () => ({ loadElsewhere: vi.fn() }));
vi.mock('../services/positionSheetService.js', () => ({ openIdsPrint: vi.fn() }));
vi.mock('../services/exchangeFileService.js', () => ({ mergeFromFile: vi.fn(), exportToFile: vi.fn() }));
vi.mock('../stores/libraryCountsStore.js', () => ({ refreshLibraryCounts: vi.fn() }));
vi.mock('../stores/libraryGroupStore.js', async (orig) => {
    const { writable } = await import('svelte/store');
    return { ...(await orig()), tabGroupsStore: writable([]), activateGroup: vi.fn(async () => true) };
});

import { TransferToGroup, PlanTransferToGroup, CopyPositionToGroup, TransferFamilies } from '../../wailsjs/go/gui/App.js';
import { mergeFromFile, exportToFile } from '../services/exchangeFileService.js';
import { openPositionIDs } from '../services/positionLoader.js';
import { createBaseBeside, setStatusBarMessage } from '../services/databaseService.js';
import { tabGroupsStore } from '../stores/libraryGroupStore.js';
import { groupIdsStore, activeGroupId } from '../stores/groupActivityStore.js';
import { positionStore, emptyPosition } from '../stores/positionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { transferBasketStore, lockedGroupsStore, exchangeWhatStore, exchangeToStore, exchangeWithoutStore } from '../stores/transferBasketStore.js';
import ExchangeBar from '../components/ExchangeBar.svelte';

const done = { receipt: 0, group: 2, positions: 1, matches: 0, tournaments: 0, alreadyHeld: 0, collections: 0, lessons: 0, errors: [], cancelled: false };

describe('ExchangeBar', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        /** @type {any} */ (tabGroupsStore).set(
            /** @type {any} */ ([
                { id: 1, path: '/libs/mine.db' },
                { id: 2, path: '/libs/club.db' }
            ])
        );
        groupIdsStore.set([1, 2]);
        activeGroupId.set(1);
        lockedGroupsStore.set(new Set());
        transferBasketStore.set([]);
        exchangeWhatStore.set('position');
        exchangeToStore.set(0);
        exchangeWithoutStore.set([]);
        databasePathStore.set('/libs/mine.db');
        positionStore.set({ ...emptyPosition(), id: 7 });
        vi.mocked(PlanTransferToGroup).mockResolvedValue(/** @type {any} */ ({ positions: 3, added: 2, held: 1, groups: [{ group: 1, added: [7, 8], held: [9] }] }));
        vi.mocked(TransferToGroup).mockResolvedValue(/** @type {any} */ (done));
    });
    afterEach(cleanup);

    it('previews the copy into the other base, and each count opens its positions', async () => {
        const { getByTestId } = render(ExchangeBar);
        await vi.waitFor(() => expect(getByTestId('exchange-plan-added').textContent).toBe('2'));
        expect(PlanTransferToGroup).toHaveBeenCalledWith(2, [expect.objectContaining({ group: 1, positionIDs: [7] })]);
        expect(getByTestId('exchange-plan-held').textContent).toBe('1');
        await fireEvent.click(getByTestId('exchange-plan-held'));
        await vi.waitFor(() => expect(openPositionIDs).toHaveBeenCalledWith([9]));
        await vi.waitFor(() => expect(getByTestId('exchange-count-all').textContent).toBe('120'));
    });

    it('a row added to the lot, panel shown or not, chooses the lot and shows it, with the gestures that change it', async () => {
        transferBasketStore.set([{ group: 2, kind: 'match', id: 3, label: 'Alice – Bob', path: '/libs/club.db' }]);
        const { getByTestId, getAllByTestId, queryByTestId } = render(ExchangeBar);
        await vi.waitFor(() => expect(getByTestId('exchange-what-lot').getAttribute('aria-checked')).toBe('true'));
        expect(getAllByTestId('transfer-lot-item')).toHaveLength(1);
        expect(getByTestId('exchange-count-lot').textContent).toBe('1');
        // A match in the lot opens nothing: its count is inert; a position, from its row, opens there.
        expect(getByTestId('exchange-count-lot').getAttribute('aria-disabled')).toBe('true');
        await fireEvent.click(getByTestId('exchange-count-lot'));
        expect(openPositionIDs).not.toHaveBeenCalled();

        // The board's position goes in and out of the lot from the lot itself.
        await fireEvent.click(getByTestId('transfer-lot-toggle'));
        expect(get(transferBasketStore)).toHaveLength(2);
        await fireEvent.click(getByTestId('transfer-lot-open'));
        await vi.waitFor(() => expect(openPositionIDs).toHaveBeenLastCalledWith([7]));
        expect(getByTestId('exchange-count-lot').getAttribute('aria-disabled')).toBe('false');
        expect(getByTestId('transfer-lot-toggle').getAttribute('aria-pressed')).toBe('true');
        await fireEvent.click(getAllByTestId('transfer-lot-remove')[0]);
        expect(get(transferBasketStore)).toHaveLength(1);
        await fireEvent.click(getByTestId('transfer-lot-empty'));
        expect(get(transferBasketStore)).toEqual([]);
        // Emptied, it stays chosen; another choice folds it.
        await fireEvent.click(getByTestId('exchange-what-position'));
        await vi.waitFor(() => expect(queryByTestId('transfer-lot')).toBeNull());
    });

    it('browsing the board re-plans the position, not the whole base', async () => {
        exchangeWhatStore.set('all');
        render(ExchangeBar);
        await vi.waitFor(() => expect(PlanTransferToGroup).toHaveBeenCalledTimes(1));
        positionStore.set({ ...emptyPosition(), id: 8 });
        await new Promise((r) => setTimeout(r, 250));
        expect(PlanTransferToGroup).toHaveBeenCalledTimes(1);
        exchangeWhatStore.set('position');
        await vi.waitFor(() => expect(PlanTransferToGroup).toHaveBeenLastCalledWith(2, [expect.objectContaining({ positionIDs: [8] })]));
    });

    it('copies the whole base in one batch; a protected destination refuses Copy', async () => {
        const { getByTestId } = render(ExchangeBar);
        await fireEvent.click(getByTestId('exchange-what-all'));
        await vi.waitFor(() => expect(getByTestId('exchange-copy').hasAttribute('disabled')).toBe(false));
        await fireEvent.click(getByTestId('exchange-copy'));
        await vi.waitFor(() => expect(TransferToGroup).toHaveBeenCalledWith(2, [expect.objectContaining({ group: 1, whole: true })]));

        lockedGroupsStore.set(new Set([2]));
        await vi.waitFor(() => expect(getByTestId('exchange-copy').hasAttribute('disabled')).toBe(true));
    });

    it('« + New base… » creates a base beside and makes it the destination, the whole base previewed into it', async () => {
        vi.mocked(createBaseBeside).mockImplementation(async () => {
            groupIdsStore.set([1, 2, 3]);
            return 3;
        });
        exchangeWhatStore.set('all');
        const { getByTestId } = render(ExchangeBar);
        const dst = /** @type {HTMLSelectElement} */ (getByTestId('exchange-dst'));
        await fireEvent.click(getByTestId('exchange-new-base'));
        await vi.waitFor(() => expect(PlanTransferToGroup).toHaveBeenLastCalledWith(3, [expect.objectContaining({ group: 1, whole: true })]));
        expect(dst.value).toBe('3');
        await fireEvent.click(getByTestId('exchange-copy'));
        await vi.waitFor(() => expect(TransferToGroup).toHaveBeenCalledWith(3, [expect.objectContaining({ whole: true })]));
    });

    it('walking the destinations, as the arrows on a closed select do, never opens the file dialog', async () => {
        groupIdsStore.set([1, 2, 3]);
        const { getByTestId } = render(ExchangeBar);
        const dst = /** @type {HTMLSelectElement} */ (getByTestId('exchange-dst'));
        expect([...dst.options].map((o) => o.value)).toEqual(['2', '3']);
        await fireEvent.change(dst, { target: { value: '3' } });
        expect(get(exchangeToStore)).toBe(3);
        await fireEvent.change(dst, { target: { value: '2' } });
        expect(createBaseBeside).not.toHaveBeenCalled();
    });

    it('with one base open the bar stays, a new base its only way to a destination; a refused creation changes nothing', async () => {
        groupIdsStore.set([1]);
        vi.mocked(createBaseBeside).mockResolvedValue(0);
        const { getByTestId } = render(ExchangeBar);
        const dst = /** @type {HTMLSelectElement} */ (getByTestId('exchange-dst'));
        expect(dst.value).toBe('0');
        expect(getByTestId('exchange-copy').hasAttribute('disabled')).toBe(true);
        await fireEvent.click(getByTestId('exchange-new-base'));
        await vi.waitFor(() => expect(createBaseBeside).toHaveBeenCalledTimes(1));
        expect(dst.value).toBe('0');
        expect(get(exchangeToStore)).toBe(0);
        expect(PlanTransferToGroup).not.toHaveBeenCalled();
    });

    it('a family a tournament carries stays checked and inert; left behind, it narrows the preview and the copy alike', async () => {
        exchangeWhatStore.set('all');
        const { getByTestId, queryByTestId } = render(ExchangeBar);
        await vi.waitFor(() => expect(getByTestId('exchange-families-toggle').textContent).toContain('4/4'));
        await fireEvent.click(getByTestId('exchange-families-toggle'));
        const matches = /** @type {HTMLInputElement} */ (getByTestId('exchange-families-matches'));
        expect(matches.disabled).toBe(true);
        expect(matches.checked).toBe(true);
        expect(getByTestId('exchange-families-matches-by').textContent).toContain('←');
        await fireEvent.click(getByTestId('exchange-families-tournaments'));
        // Matches still go until their own box is unchecked.
        expect(getByTestId('exchange-families-toggle').textContent).toContain('3/4');
        expect(queryByTestId('exchange-families-matches-by')).toBeNull();
        await fireEvent.click(getByTestId('exchange-families-matches'));
        expect(getByTestId('exchange-families-toggle').textContent).toContain('2/4');
        await vi.waitFor(() => expect(PlanTransferToGroup).toHaveBeenLastCalledWith(2, [expect.objectContaining({ whole: true, without: ['tournaments', 'matches'] })]));
        // The preview's counts still open what they count.
        await vi.waitFor(() => expect(getByTestId('exchange-plan-added').textContent).toBe('2'));
        await fireEvent.click(getByTestId('exchange-plan-added'));
        await vi.waitFor(() => expect(openPositionIDs).toHaveBeenCalledWith([7, 8]));
        await fireEvent.click(getByTestId('exchange-copy'));
        await vi.waitFor(() => expect(TransferToGroup).toHaveBeenCalledWith(2, [expect.objectContaining({ whole: true, without: ['tournaments', 'matches'] })]));
    });

    it('for a position, the families of rows are inert and uncount; left behind, they keep the copy with its receipt', async () => {
        exchangeWithoutStore.set(['tournaments', 'matches']);
        const { getByTestId } = render(ExchangeBar);
        await vi.waitFor(() => expect(getByTestId('exchange-families-toggle').textContent).toContain('2/2'));
        await fireEvent.click(getByTestId('exchange-families-toggle'));
        expect(/** @type {HTMLInputElement} */ (getByTestId('exchange-families-tournaments')).disabled).toBe(true);
        vi.mocked(CopyPositionToGroup).mockResolvedValue(/** @type {any} */ (done));
        await vi.waitFor(() => expect(getByTestId('exchange-copy').hasAttribute('disabled')).toBe(false));
        await fireEvent.click(getByTestId('exchange-copy'));
        await vi.waitFor(() => expect(CopyPositionToGroup).toHaveBeenCalledWith(1, 7, 2));
        expect(TransferToGroup).not.toHaveBeenCalled();
    });

    it('the position on screen, a family of its own left behind, goes through the transfer that honours it and says so', async () => {
        exchangeWithoutStore.set(['comments']);
        const { getByTestId } = render(ExchangeBar);
        await vi.waitFor(() => expect(getByTestId('exchange-copy').hasAttribute('disabled')).toBe(false));
        await fireEvent.click(getByTestId('exchange-copy'));
        await vi.waitFor(() => expect(TransferToGroup).toHaveBeenCalledWith(2, [expect.objectContaining({ positionIDs: [7], without: ['comments'] })]));
        await vi.waitFor(() => expect(setStatusBarMessage).toHaveBeenCalled());
    });

    it('a row of the lot whose family is left behind stays in the lot; nothing left to copy, Copy is off', async () => {
        const match = /** @type {import('../stores/transferBasketStore.js').TransferItem} */ ({ group: 1, kind: 'match', id: 3, label: 'Alice – Bob', path: '/libs/mine.db' });
        const position = /** @type {import('../stores/transferBasketStore.js').TransferItem} */ ({ group: 1, kind: 'position', id: 7, label: '#7', path: '/libs/mine.db' });
        transferBasketStore.set([match, position]);
        exchangeWithoutStore.set(['tournaments', 'matches']);
        const { getByTestId } = render(ExchangeBar);
        await vi.waitFor(() => expect(getByTestId('exchange-families-toggle').textContent).toContain('2/4'));
        await fireEvent.click(getByTestId('exchange-copy'));
        await vi.waitFor(() => expect(TransferToGroup).toHaveBeenCalledWith(2, [expect.objectContaining({ positionIDs: [7], matchIDs: [] })]));
        await vi.waitFor(() => expect(get(transferBasketStore)).toEqual([match]));
        expect(getByTestId('exchange-copy').hasAttribute('disabled')).toBe(true);
    });

    it('families off by default start left behind once, and stay as chosen when the bar comes back', async () => {
        vi.mocked(TransferFamilies).mockResolvedValueOnce(
            /** @type {any} */ ([
                { key: 'analysis', default: true, withPositions: true },
                { key: 'filters', default: false }
            ])
        );
        exchangeWithoutStore.set(/** @type {any} */ (null));
        render(ExchangeBar);
        await vi.waitFor(() => expect(get(exchangeWithoutStore)).toEqual(['filters']));
        cleanup();
        exchangeWithoutStore.set([]);
        vi.mocked(TransferFamilies).mockResolvedValueOnce(
            /** @type {any} */ ([
                { key: 'analysis', default: true, withPositions: true },
                { key: 'filters', default: false }
            ])
        );
        render(ExchangeBar);
        await new Promise((r) => setTimeout(r, 20));
        expect(get(exchangeWithoutStore)).toEqual([]);
    });

    it('a file is the other end: From merges one, File… exports what the bar leaves out', async () => {
        exchangeWithoutStore.set(['lessons']);
        exchangeWhatStore.set('all');
        const { getByTestId } = render(ExchangeBar);
        await fireEvent.click(getByTestId('exchange-from-file'));
        expect(mergeFromFile).toHaveBeenCalled();
        await fireEvent.click(getByTestId('exchange-to-file'));
        expect(exportToFile).toHaveBeenCalledWith(['lessons']);
    });
});
