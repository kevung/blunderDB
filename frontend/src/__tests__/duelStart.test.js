/**
 * Jouer n'est jamais muet : il lance le Duel ou la barre d'état dit pourquoi — sans base, pendant
 * qu'une réponse est attendue, ou quand l'Arbitre refuse.
 */
import { describe, test, expect, beforeEach, vi } from 'vitest';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    CreateDuel: vi.fn(),
    OpenDuel: vi.fn(),
    SuspendDuel: vi.fn(),
    PlayDuel: vi.fn(),
    FlagDuel: vi.fn(),
    StopDuel: vi.fn(),
    ForfeitDuel: vi.fn(),
    ListDuels: vi.fn(() => Promise.resolve([])),
    DuelOffer: vi.fn(),
    HoldLibrary: vi.fn(() => Promise.resolve(1)),
    ReleaseLibrary: vi.fn(() => Promise.resolve())
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({ LegalMoves: vi.fn(), StartGammonNetMatchBatch: vi.fn() }));
vi.mock('../../wailsjs/go/main/Config.js', () => ({ GetGammonNetAnalysisPly: vi.fn(), GetGammonNetPruneK: vi.fn(), GetDuelForm: vi.fn(), SaveDuelForm: vi.fn() }));

import { CreateDuel } from '../../wailsjs/go/database/Database.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { statusBarTextStore } from '../stores/uiStore.js';
import { startDuel } from '../services/duelService.js';
import { normalizeForm } from '../services/duel.js';

/** @returns {any} */
function said() {
    return get(statusBarTextStore);
}

beforeEach(() => {
    vi.clearAllMocks();
    statusBarTextStore.set('');
});

describe('Jouer', () => {
    test('without a library, it says one is needed and calls nothing', async () => {
        databasePathStore.set('');
        await startDuel(normalizeForm({}), []);
        expect(CreateDuel).not.toHaveBeenCalled();
        expect(said()?.i18nKey).toBe('duel.noDatabase');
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
