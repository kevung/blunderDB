/**
 * The Database binding as a mounted AnkiPanel reads it, shared by the AnkiPanel tests. A file
 * passes the deck it plays (position ids, stats, collections) and mocks it with
 * `vi.mock(path, async () => (await import('./helpers/ankiPanelHarness.js')).ankiDatabaseMock({...}))`.
 */
import { vi } from 'vitest';
import { tick } from 'svelte';

/**
 * @param {{ ids?: number[], stats?: object, collections?: object[] }} [deck]
 */
export function ankiDatabaseMock({
    ids = [10],
    stats = { newCount: 2, learningCount: 0, reviewCount: 1, totalCount: 3, dueCount: 2 },
    collections = [{ id: 7, name: 'Openings', positionCount: 3 }]
} = {}) {
    return {
        CreateAnkiDeck: vi.fn(() => Promise.resolve(1)),
        GetAllAnkiDecks: vi.fn(() => Promise.resolve([])),
        UpdateAnkiDeck: vi.fn(() => Promise.resolve()),
        UpdateAnkiDeckParams: vi.fn(() => Promise.resolve()),
        GetAnkiDefaults: vi.fn(() => Promise.resolve({ newPerDay: 50, sessionLimit: null, dayStartHour: 4, requestRetention: 0.9, maximumInterval: 365, enableFuzz: true })),
        SaveAnkiDefaults: vi.fn(() => Promise.resolve()),
        DeleteAnkiDeck: vi.fn(() => Promise.resolve()),
        SyncAnkiDeck: vi.fn(() => Promise.resolve()),
        SyncAnkiDeckWithPositions: vi.fn(() => Promise.resolve()),
        GetAnkiDeckStats: vi.fn(() => Promise.resolve(stats)),
        CountAnkiDeckPositions: vi.fn(() => Promise.resolve(ids.length)),
        ListAnkiDeckPositionIDs: vi.fn((/** @type {number} */ _deck, offset = 0, limit = 0) => Promise.resolve(ids.slice(offset, limit > 0 ? offset + limit : undefined))),
        IndexOfAnkiDeckPosition: vi.fn((/** @type {number} */ _deck, /** @type {number} */ id) => Promise.resolve(ids.indexOf(id))),
        CountAnkiDeckFilteredPositions: vi.fn(() => Promise.resolve(ids.length)),
        ListAnkiDeckFilteredPositionIDs: vi.fn(() => Promise.resolve(ids)),
        IndexOfAnkiDeckFilteredPosition: vi.fn(() => Promise.resolve(0)),
        GetNextAnkiCard: vi.fn(() => Promise.resolve(null)),
        GetRandomAnkiCard: vi.fn(() => Promise.resolve(null)),
        ReviewAnkiCard: vi.fn(() => Promise.resolve(null)),
        UndoAnkiReview: vi.fn(() => Promise.resolve(null)),
        GetLinkedAnkiCard: vi.fn(() => Promise.resolve(null)),
        ResetAnkiDeck: vi.fn(() => Promise.resolve()),
        GetAnkiDeckRetention: vi.fn(() => Promise.resolve({ sampleSize: 0, observedRetention: 0, targetRetention: 0.9 })),
        GetAllCollections: vi.fn(() => Promise.resolve(collections)),
        LoadPositionIDsByFilters: vi.fn(() => Promise.resolve([])),
        LoadCommandHistory: vi.fn(() => Promise.resolve([])),
        SaveCommand: vi.fn(() => Promise.resolve()),
        ExplainDecision: vi.fn(() => Promise.resolve({ theme: 'passive', costMp: 111, best: '13/7 8/7' })),
        ExportAnkiPackage: vi.fn(() => Promise.resolve({ name: 'Alpha', notes: 3, total: 3, truncated: false }))
    };
}

/** Lets the panel's chained awaits and effects land. */
export async function settle(n = 8) {
    for (let i = 0; i < n; i++) await tick();
}
