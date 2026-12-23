import { depthRank } from '../utils/depthLabel.js';
import { describe, test, expect } from 'vitest';
import { nextSort } from '../utils/tableSort.js';

describe('nextSort', () => {
    test('switching to a different column uses defaultDir (asc by default)', () => {
        expect(nextSort(null, 'asc', 'date')).toEqual({ column: 'date', direction: 'asc' });
        expect(nextSort('player1', 'desc', 'date')).toEqual({ column: 'date', direction: 'asc' });
    });

    test('switching column honours an explicit defaultDir', () => {
        expect(nextSort(null, 'asc', 'equity', { defaultDir: 'desc' })).toEqual({ column: 'equity', direction: 'desc' });
    });

    test('same column ascending → descending', () => {
        expect(nextSort('date', 'asc', 'date', { tristate: true })).toEqual({ column: 'date', direction: 'desc' });
        expect(nextSort('equity', 'asc', 'equity')).toEqual({ column: 'equity', direction: 'desc' });
    });

    test('tristate: same column descending → unsorted', () => {
        expect(nextSort('date', 'desc', 'date', { tristate: true })).toEqual({ column: null, direction: 'asc' });
    });

    test('two-state (no tristate): same column descending → ascending', () => {
        expect(nextSort('equity', 'desc', 'equity')).toEqual({ column: 'equity', direction: 'asc' });
    });
});

import { nextSortKeys, sortRank, compareByKeys } from '../utils/tableSort.js';

describe('multi-criteria sort', () => {
    /** @typedef {{ column: string, direction: 'asc' | 'desc' }} Key */
    /** @type {Key[]} */
    const eq = [{ column: 'equity', direction: 'desc' }];
    test('a plain click replaces the criteria', () => {
        expect(nextSortKeys([...eq, { column: 'engine', direction: 'asc' }], 'move')).toEqual([{ column: 'move', direction: 'asc' }]);
    });
    test('a plain click on the only criterion reverses it', () => {
        expect(nextSortKeys([{ column: 'equity', direction: 'asc' }], 'equity', { defaultDir: 'desc' })).toEqual(eq);
    });
    test('shift appends, then reverses', () => {
        const two = nextSortKeys(eq, 'engine', { additive: true });
        expect(two).toEqual([...eq, { column: 'engine', direction: 'asc' }]);
        expect(nextSortKeys(two, 'engine', { additive: true })[1].direction).toBe('desc');
    });
    test('ranks only with several criteria', () => {
        expect(sortRank(eq, 'equity')).toBe(0);
        const two = [...eq, { column: 'engine', direction: 'asc' }];
        expect(sortRank(two, 'engine')).toBe(2);
        expect(sortRank(two, 'move')).toBe(0);
    });
    test('compares by criteria in order', () => {
        const cols = { engine: { key: 'e', type: 'string' }, error: { key: 'x', type: 'number' } };
        const rows = [
            { e: 'b', x: 1 },
            { e: 'a', x: 2 },
            { e: 'a', x: 1 }
        ];
        rows.sort(
            compareByKeys(
                [
                    { column: 'engine', direction: 'asc' },
                    { column: 'error', direction: 'desc' }
                ],
                cols
            )
        );
        expect(rows.map((r) => r.e + r.x)).toEqual(['a2', 'a1', 'b1']);
    });
    test('depths sort by their common rank, not as text', () => {
        const rows = ['2-ply', 'Rollout', '10-ply', '', 'Quick', 'XG Roller++', 'XG Roller+', 'XG Roller', 'Smart', 'Book', '3', '0-ply'].map((d) => ({ d }));
        rows.sort(compareByKeys([{ column: 'depth', direction: 'asc' }], { depth: { key: 'd', type: 'number', rank: depthRank } }));
        expect(rows.map((r) => r.d)).toEqual(['', '0-ply', 'Quick', '2-ply', 'Smart', '3', '10-ply', 'Book', 'XG Roller', 'XG Roller+', 'XG Roller++', 'Rollout']);
    });
});
