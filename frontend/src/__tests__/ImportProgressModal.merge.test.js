import { describe, test, expect, afterEach, vi } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';

vi.mock('../../wailsjs/go/gui/App.js', () => ({
    TransferFamilies: vi.fn(async () => [
        { key: 'analysis', default: true, mergeDefault: true, carriedBy: [], withPositions: true, rows: '' },
        { key: 'lessons', default: true, mergeDefault: true, carriedBy: [], withPositions: false, rows: 'lesson' },
        { key: 'filters', default: false, mergeDefault: true, carriedBy: [], withPositions: false, rows: '' }
    ])
}));

import ImportProgressModal from '../components/ImportProgressModal.svelte';
import { must } from './helpers/must.js';
import { emptyImportResult } from '../stores/importModalStore.js';

/** The merge of a file (ADR-0125): its families, on by the merge's defaults, and counts that open what they count. */
describe('the merge of a file', () => {
    afterEach(cleanup);

    const analysis = { toAdd: 2, toMerge: 3, toSkip: 1, total: 6, matches: 0, matchesKnown: 0, importPath: '/f.db', mergeIDs: [4, 5, 6], skipIDs: [9] };

    test('offers the families with the merge defaults: the filters go', async () => {
        const { getByTestId } = render(ImportProgressModal, { visible: true, mode: 'preview', analysis, without: null });
        await vi.waitFor(() => getByTestId('merge-families-toggle'));
        expect(getByTestId('merge-families-toggle').textContent).toContain('3/3');
        await fireEvent.click(getByTestId('merge-families-toggle'));
        const filters = /** @type {HTMLInputElement} */ (getByTestId('merge-families-filters'));
        expect(filters.checked).toBe(true);
        await fireEvent.click(filters);
        await tick();
        expect(filters.checked).toBe(false);
        expect(getByTestId('merge-families-toggle').textContent).toContain('2/3');
    });

    test('a count of positions the base holds opens them', async () => {
        const onOpenPositions = vi.fn();
        const { getByTestId } = render(ImportProgressModal, { visible: true, mode: 'preview', analysis, without: [], onOpenPositions });
        await fireEvent.click(getByTestId('import-merge-count'));
        expect(onOpenPositions).toHaveBeenCalledWith([4, 5, 6]);
        await fireEvent.click(getByTestId('import-skip-count'));
        expect(onOpenPositions).toHaveBeenLastCalledWith([9]);
    });

    test('the account opens the positions it added and the panels of the rows it merged', async () => {
        const onOpenPositions = vi.fn();
        const onOpen = vi.fn();
        const result = { ...emptyImportResult(), added: 2, merged: 1, skipped: 0, total: 3, matches: 1, matchesKnown: 0, lessons: 1, filters: 2, createdPositionIDs: [11, 12] };
        const { getByTestId, queryByTestId } = render(ImportProgressModal, { visible: true, mode: 'completed', result, without: [], onOpenPositions, onOpen });
        await fireEvent.click(getByTestId('result-added-count'));
        expect(onOpenPositions).toHaveBeenCalledWith([11, 12]);
        await fireEvent.click(getByTestId('result-matches-count'));
        expect(onOpen).toHaveBeenCalledWith('matches');
        await fireEvent.click(getByTestId('result-lessons-count'));
        expect(onOpen).toHaveBeenLastCalledWith('collections');
        await fireEvent.click(must(getByTestId('result-filters-count')));
        expect(onOpen).toHaveBeenLastCalledWith('search');
        expect(queryByTestId('result-decks')).toBeNull();
    });
});
