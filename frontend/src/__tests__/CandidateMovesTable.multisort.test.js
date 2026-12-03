import { describe, test, expect, vi, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';

const { default: CandidateMovesTable } = await import('../components/CandidateMovesTable.svelte');

const moves = [
    { move: '24/20', equity: 0.1, equityError: 0 },
    { move: '13/9', equity: 0.05, equityError: 0.05 }
];

describe('CandidateMovesTable: multi-criteria headers', () => {
    afterEach(cleanup);

    test('Shift+click reports the modifier and the rank shows in the header', async () => {
        const onSort = vi.fn();
        const { container } = render(CandidateMovesTable, {
            props: {
                moves,
                onSort,
                sortKeys: [
                    { column: 'equity', direction: 'desc' },
                    { column: 'error', direction: 'asc' }
                ]
            }
        });
        const heads = [...container.querySelectorAll('th.sortable')];
        const texts = heads.map((h) => h.textContent.trim());
        expect(texts.some((s) => s.endsWith('1'))).toBe(true);
        expect(texts.some((s) => s.endsWith('2'))).toBe(true);
        await fireEvent.click(heads[0], { shiftKey: true });
        await fireEvent.click(heads[0]);
        expect(onSort.mock.calls.map((c) => c[1])).toEqual([true, false]);
    });
});
