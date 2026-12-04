/**
 * searchEncounterToken.test.js — #362
 *
 * `s n>3` (les rencontres, #282) marchait en ligne de commande et ne faisait
 * rien dans l'application : l'analyseur JS ne produisait pas le champ et la
 * charge utile ne le portait pas, si bien que la recherche partait sans lui et
 * rendait tout. Ce test suit le jeton de la barre de commande jusqu'à l'appel
 * du backend, sans raccourci : processCommand → loadPositionsByFilters →
 * CountPositionsByFilters.
 */

import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach } from 'vitest';

const bindings = vi.hoisted(() => ({
    SaveComment: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve()),
    ClearCommandHistory: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve()),
    SaveSearchHistory: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve()),
    ListPositionIDs: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve([])),
    LoadPositionsByIDs: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve([])),
    CountPositionsByFilters: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve(0)),
    SearchPositionIDs: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve([])),
    CancelSearch: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve()),
    LoadAnalysis: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve(null)),
    LoadComment: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve('')),
    SaveLastVisitedPosition: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve()),
    GetLastVisitedMatch: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve(null))
}));

vi.mock('../../wailsjs/go/database/Database.js', () => bindings);
vi.mock('../services/databaseService.js', () => ({
    setStatusBarMessage: vi.fn(),
    warningMessageStore: { subscribe: vi.fn(), set: vi.fn(), update: vi.fn() }
}));
vi.mock('../services/sessionService.js', () => ({ saveSessionState: vi.fn() }));
vi.mock('../services/confirmService.js', () => ({
    confirmAction: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve(true)),
    confirmModalStore: { subscribe: (/** @type {Function} */ run) => (run(null), () => {}) }
}));

import { processCommand, initCommandProcessor } from '../commandProcessor.js';
import { loadPositionsByFilters } from '../services/positionService.js';
import { statusBarModeStore, currentPositionIndexStore } from '../stores/uiStore.js';
import { databasePathStore } from '../stores/databaseStore.js';

async function searchFromCommandBar(/** @type {string} */ command) {
    let pending;
    initCommandProcessor({
        onLoadPositionsByFilters: (opts) => {
            pending = loadPositionsByFilters(opts);
            return pending;
        }
    });
    processCommand(command);
    expect(pending, `${command} never reached loadPositionsByFilters`).toBeDefined();
    await pending;
    expect(bindings.SearchPositionIDs).toHaveBeenCalledTimes(1);
    return /** @type {{ encounterFilter: string, noContactFilter: boolean }} */ (bindings.SearchPositionIDs.mock.calls[0][0]);
}

beforeEach(() => {
    vi.clearAllMocks();
    databasePathStore.set('/tmp/lib.db');
    statusBarModeStore.set('NORMAL');
    currentPositionIndexStore.set(-1);
});

describe('le jeton n, de la barre de commande au backend (#362)', () => {
    test('s n>3 envoie encounterFilter', async () => {
        const payload = await searchFromCommandBar('s n>3');
        expect(must(payload).encounterFilter).toBe('n>3');
    });

    test('la forme bornée voyage telle quelle, le compte exact est déplié', async () => {
        expect(must(await searchFromCommandBar('s n2,5')).encounterFilter).toBe('n2,5');
        vi.clearAllMocks();
        expect(must(await searchFromCommandBar('s n4')).encounterFilter).toBe('n4,4');
    });

    test('nc ne se confond pas avec n', async () => {
        const payload = await searchFromCommandBar('s nc');
        expect(must(payload).noContactFilter).toBe(true);
        expect(must(payload).encounterFilter).toBe('');
    });
});
