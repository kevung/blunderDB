/**
 * Le coup du Bot rejoué au plateau : ses pions en vol, qu'un clic ou une touche pose aussitôt, et
 * la Trace qu'il laisse jusqu'au geste suivant du joueur.
 */
import { describe, test, expect, beforeEach, afterEach, vi } from 'vitest';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    CreateDuel: vi.fn(),
    OpenDuel: vi.fn(),
    SuspendDuel: vi.fn(),
    PlayDuel: vi.fn(),
    FlagDuel: vi.fn(),
    StopDuel: vi.fn(),
    ListDuels: vi.fn(() => Promise.resolve([])),
    DuelOffer: vi.fn()
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({ LegalMoves: vi.fn(() => Promise.resolve([])), StartGammonNetMatchBatch: vi.fn() }));
vi.mock('../../wailsjs/go/main/Config.js', () => ({ GetGammonNetAnalysisPly: vi.fn(), GetGammonNetPruneK: vi.fn(), GetDuelForm: vi.fn(), SaveDuelForm: vi.fn() }));

import { PlayDuel } from '../../wailsjs/go/database/Database.js';
import { duelStore, duelBoardStore, duelAnimatingStore, duelFlightStore, duelTraceStore } from '../stores/duelStore.js';
import { quizPlayStore } from '../stores/quizPlayStore.js';
import { decide, duelBoardPress, duelKeyGuard, forgetDuel } from '../services/duelService.js';
import { openingPosition } from './helpers/opening.js';

const before = { ...openingPosition([7, 7]), dice: [6, 3], player_on_roll: 1, decision_type: 0 };
const afterBoard = structuredClone(before.board);
afterBoard.points[1] = { checkers: 1, color: 1 };
afterBoard.points[7] = { checkers: 1, color: 1 };
const steps = [{ from: 1, to: 7 }];

function result() {
    return {
        state: { id: 4, revision: 8, sides: [{ kind: 'external' }, { kind: 'bot' }], awaiting: { side: 0, kind: 'cube', position: { ...before, board: afterBoard, dice: [0, 0], player_on_roll: 0 } } },
        sheet: {
            document: { actions: [{ side: 1, kind: 'checker', dice: [6, 3], steps }] },
            actions: [{ index: 0, side: 1, kind: 'checker', has_position: true, before, after: afterBoard }]
        }
    };
}

beforeEach(() => {
    duelBoardStore.set({ prompt: null });
    duelAnimatingStore.set(false);
    quizPlayStore.set(null);
    duelTraceStore.set(null);
    duelStore.set({ state: { id: 4, revision: 7, sides: [{ kind: 'external' }, { kind: 'bot' }], awaiting: { side: 0, kind: 'cube', position: before } }, sheet: { actions: [] } });
    vi.mocked(PlayDuel).mockResolvedValue(/** @type {any} */ (result()));
});

afterEach(() => {
    forgetDuel();
    vi.clearAllMocks();
});

describe("the Bot's replay", () => {
    test('flies the checkers, and a click lands them at once', async () => {
        const played = decide('roll');
        await vi.waitFor(() => expect(get(duelFlightStore)).not.toBeNull());
        expect(get(duelAnimatingStore)).toBe(true);
        expect(duelBoardPress({ kind: 'point', point: 3 })).toBe(true);
        const t0 = performance.now();
        await played;
        expect(performance.now() - t0).toBeLessThan(200);
        expect(get(duelFlightStore)).toBeNull();
        expect(get(duelAnimatingStore)).toBe(false);
        expect(get(duelTraceStore)).toEqual({ from: [1], to: [7] });
    });

    test('a key lands them too, and the next gesture clears the Trace', async () => {
        const played = decide('roll');
        await vi.waitFor(() => expect(get(duelAnimatingStore)).toBe(true));
        duelKeyGuard(new KeyboardEvent('keydown', { key: 'x' }));
        await played;
        expect(get(duelTraceStore)).toEqual({ from: [1], to: [7] });
        vi.mocked(PlayDuel).mockResolvedValue(/** @type {any} */ (null));
        await decide('roll');
        expect(get(duelTraceStore)).toBeNull();
    });

    test('a modifier alone does not hurry the Bot', async () => {
        const played = decide('roll');
        await vi.waitFor(() => expect(get(duelFlightStore)).not.toBeNull());
        duelKeyGuard(new KeyboardEvent('keydown', { key: 'Shift' }));
        expect(get(duelFlightStore)).not.toBeNull();
        duelKeyGuard(new KeyboardEvent('keydown', { key: 'Enter' }));
        await played;
    });
});
