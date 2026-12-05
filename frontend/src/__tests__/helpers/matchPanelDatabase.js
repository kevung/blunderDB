/**
 * The Database binding as the Match panel calls it, every answer empty: a test names only the
 * calls its case depends on. Used from a `vi.mock` factory, which is hoisted above the imports:
 * `vi.mock(path, async () => (await import('./helpers/matchPanelDatabase.js')).matchPanelDatabase({ ... }))`.
 */
import { vi } from 'vitest';

/** @param {Record<string, any>} [overrides] */
export function matchPanelDatabase(overrides = {}) {
    return {
        ListMatches: vi.fn(() => Promise.resolve([])),
        CountMatches: vi.fn(() => Promise.resolve(1)),
        GetMatchByID: vi.fn(() => Promise.resolve(null)),
        GetAllTournaments: vi.fn(() => Promise.resolve([])),
        ListTranscriptions: vi.fn(() => Promise.resolve([])),
        TrashMatch: vi.fn(() => Promise.resolve()),
        UpdateMatch: vi.fn(() => Promise.resolve()),
        UpdateMatchComment: vi.fn(() => Promise.resolve()),
        GetMatchMovePositions: vi.fn(() => Promise.resolve([])),
        GetGamesByMatch: vi.fn(() => Promise.resolve([])),
        GetMatchDetailStats: vi.fn(() => Promise.resolve(null)),
        GetMatchMoveGrades: vi.fn(() => Promise.resolve([])),
        GetMatchTimeSummary: vi.fn(() => Promise.resolve(null)),
        GetMatchOrigin: vi.fn(() => Promise.resolve(null)),
        LoadAnalysis: vi.fn(() => Promise.resolve(null)),
        SetMatchTournamentByName: vi.fn(() => Promise.resolve()),
        SwapMatchPlayers: vi.fn(() => Promise.resolve()),
        SaveLastVisitedPosition: vi.fn(() => Promise.resolve()),
        LoadCommandHistory: vi.fn(() => Promise.resolve([])),
        SaveCommand: vi.fn(() => Promise.resolve()),
        ...overrides
    };
}
