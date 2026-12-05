/**
 * emptyAnalysis() is the single source of the "no analysis" record, shared by App.svelte
 * (library emptied) and databaseService (database closed or reopened).
 */
import { describe, test, expect } from 'vitest';
import { get } from 'svelte/store';
import { analysisStore, emptyAnalysis } from '../stores/analysisStore.js';

describe('emptyAnalysis', () => {
    test('is the store initial value', () => {
        expect(get(analysisStore)).toEqual(emptyAnalysis());
    });

    test('returns a fresh object on each call', () => {
        const a = emptyAnalysis();
        const b = emptyAnalysis();
        expect(a).not.toBe(b);
        expect(a.doublingCubeAnalysis).not.toBe(b.doublingCubeAnalysis);
        expect(a.checkerAnalysis.moves).not.toBe(b.checkerAnalysis.moves);
    });
});
