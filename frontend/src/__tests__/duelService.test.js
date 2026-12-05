/**
 * duelService, at the edges of a Duel. Jouer n'est jamais muet : il lance le Duel — sans base
 * aussi, sans l'enregistrer — ou la barre d'état dit pourquoi. L'abandon du match part après
 * confirmation, au nom du joueur ; l'annulation jette le Duel sans rien écrire. Le Duel se joue
 * pipcount masqué : ni le bouton ni la touche `p` ne le révèlent ; la préférence revient à sa sortie.
 */
import { describe, test, expect, beforeEach, vi } from 'vitest';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    CreateDuel: vi.fn(),
    OpenDuel: vi.fn(),
    SuspendDuel: vi.fn(() => Promise.resolve()),
    PlayDuel: vi.fn(),
    FlagDuel: vi.fn(),
    StopDuel: vi.fn(() => Promise.resolve(null)),
    ForfeitDuel: vi.fn(() => Promise.resolve(null)),
    ListDuels: vi.fn(() => Promise.resolve([])),
    DuelOffer: vi.fn(),
    HoldLibrary: vi.fn(() => Promise.resolve(1)),
    ReleaseLibrary: vi.fn(() => Promise.resolve())
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({ LegalMoves: vi.fn(() => Promise.resolve([])), StartGammonNetMatchBatch: vi.fn() }));
vi.mock('../../wailsjs/go/main/Config.js', () => ({ GetGammonNetAnalysisPly: vi.fn(), GetGammonNetPruneK: vi.fn(), GetDuelForm: vi.fn(), SaveDuelForm: vi.fn(() => Promise.resolve()) }));
vi.mock('../services/confirmService.js', async (importOriginal) => ({ ...(await importOriginal()), confirmAction: vi.fn() }));
vi.mock('../services/modeMachine.js', () => ({ enterDuelMode: vi.fn(() => Promise.resolve()), exitDuelMode: vi.fn(() => Promise.resolve()) }));

import { CreateDuel, OpenDuel, HoldLibrary, StopDuel, ForfeitDuel } from '../../wailsjs/go/database/Database.js';
import { confirmAction } from '../services/confirmService.js';
import { duelStore } from '../stores/duelStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { statusBarTextStore, pipcountVisibleStore, showPipcountStore, duelPipcountHiddenStore } from '../stores/uiStore.js';
import { togglePipcount } from '../services/tabToggles.js';
import { startDuel, resumeDuel, suspendDuel, confirmForfeitDuel, confirmCancelDuel } from '../services/duelService.js';
import { normalizeForm, DEFAULT_FORM } from '../services/duel.js';

beforeEach(() => {
    vi.clearAllMocks();
    statusBarTextStore.set('');
});

/** @returns {any} */
function said() {
    return get(statusBarTextStore);
}

describe('Jouer', () => {
    test('without a library, the game is played, never recorded, and no library is held', async () => {
        databasePathStore.set('');
        vi.mocked(CreateDuel).mockResolvedValueOnce(/** @type {any} */ ({ state: null }));
        await startDuel(normalizeForm({ record: true }), []);
        expect(CreateDuel).toHaveBeenCalledTimes(1);
        expect(vi.mocked(CreateDuel).mock.calls[0][0]).toMatchObject({ discardAtEnd: true });
        expect(HoldLibrary).not.toHaveBeenCalled();
    });

    test('with a library, recording follows the form', async () => {
        databasePathStore.set('/tmp/lib.db');
        vi.mocked(CreateDuel).mockResolvedValueOnce(/** @type {any} */ ({ state: null }));
        await startDuel(normalizeForm({ record: true }), []);
        expect(vi.mocked(CreateDuel).mock.calls[0][0]).toMatchObject({ discardAtEnd: false });
    });

    test('while the Arbiter has not answered, a second press says to wait', async () => {
        databasePathStore.set('/tmp/lib.db');
        /** @type {(v: any) => void} */
        let answer = () => {};
        vi.mocked(CreateDuel).mockReturnValueOnce(/** @type {any} */ (new Promise((r) => (answer = r))));
        const first = startDuel(normalizeForm({}), []);
        await vi.waitFor(() => expect(CreateDuel).toHaveBeenCalledTimes(1));
        await startDuel(normalizeForm({}), []);
        expect(CreateDuel).toHaveBeenCalledTimes(1);
        expect(said()?.i18nKey).toBe('duel.busy');
        answer(null);
        await first;
    });

    test('a refusal is said with its reason', async () => {
        databasePathStore.set('/tmp/lib.db');
        vi.mocked(CreateDuel).mockRejectedValueOnce('cadence refused');
        await startDuel(normalizeForm({}), []);
        expect(said()?.i18nKey).toBe('duel.refused');
        expect(said()?.i18nParams?.error).toContain('cadence refused');
    });
});

/**
 * @param {number} length
 * @param {any[]} sides
 */
function open(length, sides) {
    duelStore.set({
        state: { id: 4, revision: 7, header: { match_length: length, player1: 'Alice', player2: 'Bot' }, sides, awaiting: { side: 0, kind: 'cube', position: { cube: { value: 1 } } } },
        sheet: { actions: [] }
    });
}

describe('ending a Duel', () => {
    test('forfeit names the winner, then forfeits for the human Side', async () => {
        open(5, [{ kind: 'bot' }, { kind: 'external' }]);
        vi.mocked(confirmAction).mockResolvedValue(true);
        await confirmForfeitDuel();
        expect(vi.mocked(confirmAction).mock.calls[0][0]).toContain('Alice');
        expect(ForfeitDuel).toHaveBeenCalledWith(4, 7, 1);
    });

    test('in money, the confirmation tells the single at the cube', async () => {
        open(0, [{ kind: 'external' }, { kind: 'bot' }]);
        vi.mocked(confirmAction).mockResolvedValue(true);
        await confirmForfeitDuel();
        // The cube holds its exponent: 1 is a cube of 2.
        expect(vi.mocked(confirmAction).mock.calls[0][0]).toContain('single (2 pt)');
        expect(ForfeitDuel).toHaveBeenCalledWith(4, 7, 0);
    });

    test('nothing leaves when the forfeit is not confirmed', async () => {
        open(5, [{ kind: 'external' }, { kind: 'bot' }]);
        vi.mocked(confirmAction).mockResolvedValue(false);
        await confirmForfeitDuel();
        expect(ForfeitDuel).not.toHaveBeenCalled();
    });

    test('cancel throws the Duel away once confirmed', async () => {
        open(5, [{ kind: 'external' }, { kind: 'bot' }]);
        vi.mocked(confirmAction).mockResolvedValue(true);
        await confirmCancelDuel();
        expect(StopDuel).toHaveBeenCalledWith(4, 7, false);
    });
});

const pipState = {
    id: 1,
    revision: 1,
    header: { match_length: 5 },
    sides: [{ kind: 'external' }, { kind: 'bot' }],
    awaiting: { side: 0, kind: 'cube', position: { board: { points: [] }, dice: [0, 0] } }
};

const pipcountSetup = () => {
    databasePathStore.set('/tmp/lib.db');
    showPipcountStore.set(true);
    duelPipcountHiddenStore.set(false);
};

describe('the pipcount during a Duel', () => {
    beforeEach(pipcountSetup);

    test('hidden by the form, neither the button nor the shortcut shows it; the preference comes back', async () => {
        vi.mocked(CreateDuel).mockResolvedValue(/** @type {any} */ ({ state: pipState, sheet: { actions: [] } }));
        await startDuel({ ...DEFAULT_FORM, pipcount: false }, []);
        expect(get(pipcountVisibleStore)).toBe(false);
        togglePipcount();
        expect(get(pipcountVisibleStore)).toBe(false);
        togglePipcount();
        expect(get(pipcountVisibleStore)).toBe(false);
        await suspendDuel();
        expect(get(pipcountVisibleStore)).toBe(true);
        expect(get(showPipcountStore)).toBe(true);
    });

    test('shown by the form, the preference rules as ever', async () => {
        vi.mocked(OpenDuel).mockResolvedValue(/** @type {any} */ ({ state: pipState, sheet: { actions: [] } }));
        await resumeDuel(1, { ...DEFAULT_FORM, pipcount: true });
        expect(get(pipcountVisibleStore)).toBe(true);
        togglePipcount();
        expect(get(pipcountVisibleStore)).toBe(false);
        await suspendDuel();
    });
});
