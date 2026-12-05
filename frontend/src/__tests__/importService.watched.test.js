import { setMatchContext } from './helpers/matchContext.js';
import { partial } from './helpers/partial.js';
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { importServiceMocks } from './helpers/importServiceMocks.js';
import { get } from 'svelte/store';

// A watched folder imports without moving the user: mode, active search, tab,
// current position and board stay where they were.

const ImportXGMatch = vi.fn();
const ImportXGPPosition = vi.fn();
const loadAllPositions = vi.fn();

// The backend pipeline, played by the one-file mocks: same outcomes, one call.
const ImportFiles = vi.fn(async (paths) => {
    const summary = { succeeded: 0, skipped: 0, failed: 0, errors: /** @type {{ file: string, message: string }[]} */ ([]), hadMatches: false, lastPositionID: 0, cancelled: false };
    for (const path of paths) {
        try {
            if (path.endsWith('.xgp')) {
                summary.lastPositionID = await ImportXGPPosition(path);
            } else {
                await ImportXGMatch(path);
                summary.hadMatches = true;
            }
            summary.succeeded++;
        } catch (error) {
            summary.failed++;
            summary.errors.push({ file: path, message: error instanceof Error ? error.message : String(error) });
        }
    }
    return summary;
});

const mocks = importServiceMocks({ ImportFiles, ImportXGMatch, ImportXGPPosition, loadAllPositions });
vi.mock('../../wailsjs/go/gui/App.js', () => mocks.app);
vi.mock('../../wailsjs/go/main/Config.js', () => mocks.config);
vi.mock('../../wailsjs/go/database/Database.js', () => mocks.database);
vi.mock('../../wailsjs/runtime/runtime.js', () => mocks.runtime);
vi.mock('../services/databaseService.js', () => mocks.databaseService);
vi.mock('../services/positionService.js', () => mocks.positionService);
const { importWatchedFiles } = await import('../services/importService.js');
const { activeTabStore, currentPositionIndexStore, statusBarModeStore } = await import('../stores/uiStore.js');
const { positionStore, matchContextStore } = await import('../stores/positionStore.js');

beforeEach(() => {
    vi.clearAllMocks();
    activeTabStore.set('analysis');
    currentPositionIndexStore.set(5);
    statusBarModeStore.set('EDIT');
    setMatchContext({ isMatchMode: true, matchID: 9, movePositions: [matchMove({ move_id: 1 }), matchMove({ move_id: 2 })], currentIndex: 1, player1Name: 'a', player2Name: 'b' });
    positionStore.set(positionData({ id: 77 }));
});

/** @typedef {import('../../wailsjs/go/models').domain.MatchMovePosition} MatchMovePosition */
const matchMove = /** @type {(v: import('./helpers/partial.js').DeepPartial<MatchMovePosition>) => MatchMovePosition} */ (partial);
const positionData = /** @type {(v: import('./helpers/partial.js').DeepPartial<import('../stores/positionStore.js').PositionData>) => import('../stores/positionStore.js').PositionData} */ (partial);

describe('importWatchedFiles', () => {
    test('a match and a position leave mode, tab, index, match context and board alone', async () => {
        ImportXGMatch.mockResolvedValue(3);
        ImportXGPPosition.mockResolvedValue(42);

        const r = await importWatchedFiles(['/w/a.xg', '/w/b.xgp']);

        expect(r).toEqual({ succeeded: 2, skipped: 0, failed: 0 });
        expect(loadAllPositions).not.toHaveBeenCalled();
        expect(get(activeTabStore)).toBe('analysis');
        expect(get(currentPositionIndexStore)).toBe(5);
        expect(get(statusBarModeStore)).toBe('EDIT');
        expect(get(matchContextStore).matchID).toBe(9);
        expect(get(positionStore).id).toBe(77);
    });
});
