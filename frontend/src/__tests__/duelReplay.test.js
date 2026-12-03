/**
 * Le coup du Bot rejoué au plateau : ses pions en vol, qu'un clic ou une touche pose aussitôt, et
 * rien d'imposé au joueur au-delà : le geste parti se voit, le coup suivant s'arme sans attente.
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
import { LegalMoves } from '../../wailsjs/go/gui/App.js';
import { duelStore, duelBoardStore, duelAnimatingStore, duelFlightStore, duelPendingStore, duelAnimationStore } from '../stores/duelStore.js';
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
    duelAnimationStore.set('normal');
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
    });

    test('a key lands them too', async () => {
        const played = decide('roll');
        await vi.waitFor(() => expect(get(duelAnimatingStore)).toBe(true));
        const t0 = performance.now();
        duelKeyGuard(new KeyboardEvent('keydown', { key: 'x' }));
        await played;
        expect(performance.now() - t0).toBeLessThan(200);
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

describe('the wait after a gesture', () => {
    test('the gesture shows as pending while the Arbiter and the Bot answer', async () => {
        /** @type {(v: any) => void} */
        let answer = () => {};
        vi.mocked(PlayDuel).mockReturnValue(/** @type {any} */ (new Promise((resolve) => (answer = resolve))));
        duelAnimationStore.set('off');
        const played = decide('roll');
        expect(get(duelPendingStore)).toBe(true);
        answer(result());
        await played;
        expect(get(duelPendingStore)).toBe(false);
    });

    test('without animation the Bot’s play is shown once, briefly', async () => {
        duelAnimationStore.set('off');
        const t0 = performance.now();
        await decide('roll');
        const spent = performance.now() - t0;
        expect(spent).toBeGreaterThanOrEqual(300);
        expect(spent).toBeLessThan(600);
        expect(get(duelFlightStore)).toBeNull();
    });

    test('the player’s legal plays are asked before the replay ends', async () => {
        const human = { ...before, board: afterBoard, dice: [4, 2], player_on_roll: 0 };
        const r = result();
        r.state.awaiting = { side: 0, kind: 'move', position: human };
        vi.mocked(PlayDuel).mockResolvedValue(/** @type {any} */ (r));
        const played = decide('roll');
        await vi.waitFor(() => expect(get(duelFlightStore)).not.toBeNull());
        expect(LegalMoves).toHaveBeenCalledWith(human);
        duelKeyGuard(new KeyboardEvent('keydown', { key: 'x' }));
        await played;
        expect(get(quizPlayStore)).not.toBeNull();
    });
});
