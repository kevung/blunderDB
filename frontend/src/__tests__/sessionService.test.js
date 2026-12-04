/**
 * sessionService.test.js
 *
 * La restauration de session tourne au démarrage, juste après l'ouverture de la
 * base : un échec silencieux ouvre l'app sur un état faux (liste vide, index
 * hors bornes, recherche « active » sans positions). Ces tests figent les
 * quatre issues : pas de session → bibliothèque entière ; session complète →
 * positions et index restaurés dans les stores ; base ou binding défaillant →
 * repli sur la bibliothèque sans exception ; sauvegarde à la fermeture.
 */

import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

const { bindings, searchState, positionService, setStatusBarMessage } = vi.hoisted(() => {
    const searchState = { lastSearchCommand: '', lastSearchPosition: null, hasActiveSearch: false };
    return {
        searchState,
        bindings: {
            SaveSessionState: vi.fn(),
            LoadSessionState: vi.fn(),
            ListPositionIDs: vi.fn(),
            CountPositions: vi.fn(),
            IndexOfPosition: vi.fn(),
            LoadPositionIDsByFilters: vi.fn(),
            CountPositionsByFilters: vi.fn(),
            SearchPositionIDs: vi.fn(),
            IndexOfPositionByFilters: vi.fn(),
            RankPositionIDsByFilters: vi.fn()
        },
        positionService: {
            getSearchState: () => ({ ...searchState }),
            setSearchState: vi.fn((next) => Object.assign(searchState, next)),
            loadAllPositions: vi.fn(() => Promise.resolve())
        },
        setStatusBarMessage: vi.fn()
    };
});

vi.mock('../../wailsjs/go/database/Database.js', () => bindings);
vi.mock('../../wailsjs/go/main/Config.js', () => ({ GetLikeLimit: vi.fn().mockResolvedValue(10) }));
vi.mock('../services/positionService.js', () => positionService);
vi.mock('../services/databaseService.js', () => ({ setStatusBarMessage }));
const { restoreDirection } = vi.hoisted(() => ({ restoreDirection: vi.fn() }));
vi.mock('../stores/directionStore.js', () => ({ restoreDirection, directionSessionState: () => ({ openId: 3, tabs: { 3: 'standings' } }) }));

import { saveSessionState, restoreSessionState } from '../services/sessionService.js';
import { useLibrary } from '../__mocks__/wails.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { positionsStore } from '../stores/positionStore.js';
import { currentPositionIndexStore } from '../stores/uiStore.js';
import { lastSearchStore } from '../stores/searchHistoryStore.js';
import { groupSwitchingStore } from '../stores/groupActivityStore.js';

const pos = (/** @type {number} */ id) => ({ id, board: { points: [], bearoff: [0, 0] }, dice: [1, 2], score: [0, 0] });
const library = [pos(1), pos(2), pos(3)];
const searchBoard = { board: { points: [{ checkers: 2, color: 0 }] } };

beforeEach(() => {
    vi.clearAllMocks();
    Object.assign(searchState, { lastSearchCommand: '', lastSearchPosition: null, hasActiveSearch: false });
    databasePathStore.set('/tmp/lib.db');
    positionsStore.set([]);
    currentPositionIndexStore.set(-1);
    lastSearchStore.set({ command: 'stale', position: '{}' });
    useLibrary(
        bindings,
        library.map((p) => p.id)
    );
    bindings.SaveSessionState.mockResolvedValue(undefined);
});

describe('restoreSessionState', () => {
    test('la Direction laissée ouverte est rendue à restoreDirection, après les vues', async () => {
        bindings.LoadSessionState.mockResolvedValue({ viewsJSON: JSON.stringify({ direction: { openId: 3, tabs: { 3: 'standings' } } }) });

        await restoreSessionState();

        expect(restoreDirection).toHaveBeenCalledWith({ openId: 3, tabs: { 3: 'standings' } });
    });

    test('saveSessionState écrit la Direction dans les vues de la session', async () => {
        await saveSessionState();
        const saved = bindings.SaveSessionState.mock.calls[0][0];
        expect(JSON.parse(saved.viewsJSON).direction).toEqual({ openId: 3, tabs: { 3: 'standings' } });
    });

    test('sans session enregistrée : état de recherche vierge et bibliothèque entière', async () => {
        bindings.LoadSessionState.mockResolvedValue(null);

        await restoreSessionState();

        expect(positionService.setSearchState).toHaveBeenCalledWith({ lastSearchCommand: '', lastSearchPosition: null, hasActiveSearch: false });
        expect(get(lastSearchStore)).toBeNull();
        expect(positionService.loadAllPositions).toHaveBeenCalledTimes(1);
        expect(setStatusBarMessage).not.toHaveBeenCalled();
    });

    const viewsOf = (/** @type {Record<string, unknown>} */ view) => JSON.stringify({ nextViewId: 2, activeViewId: 1, views: [{ id: 1, name: '#1', positionIndex: 0, ...view }] });

    test('session de recherche : la requête est rejouée, la position courante retrouvée par id', async () => {
        const payload = { searchText: 'p>10' };
        const result = [3, 2, 1];
        bindings.CountPositionsByFilters.mockResolvedValue(result.length);
        bindings.SearchPositionIDs.mockImplementation(async (_p, offset, limit) => result.slice(offset, limit > 0 ? offset + limit : undefined));
        bindings.IndexOfPositionByFilters.mockImplementation(async (_p, id) => result.indexOf(id));
        bindings.LoadSessionState.mockResolvedValue({
            hasActiveSearch: true,
            lastSearchCommand: 's p>10',
            lastSearchPosition: JSON.stringify(searchBoard),
            viewsJSON: viewsOf({ origin: { kind: 'search', payload }, positionId: 2, positionIndex: 0 })
        });

        await restoreSessionState();

        // Browsed by windows, never fetched whole; a first window shorter than a page is the
        // whole result, so nothing is counted.
        expect(bindings.SearchPositionIDs).toHaveBeenCalledWith(payload, 0, positionsStore.firstPageSize());
        expect(bindings.CountPositionsByFilters).not.toHaveBeenCalled();
        expect(bindings.LoadPositionIDsByFilters).not.toHaveBeenCalled();
        expect(get(positionsStore)).toMatchObject({ ids: null, length: 3, paged: true });
        expect(get(currentPositionIndexStore)).toBe(1);
        expect(searchState).toEqual({ lastSearchCommand: 's p>10', lastSearchPosition: searchBoard, hasActiveSearch: true });
        expect(setStatusBarMessage).toHaveBeenCalledWith({ i18nKey: 'status.sessionRestoredViews', i18nParams: null });
        expect(positionService.loadAllPositions).not.toHaveBeenCalled();
    });

    test('un grand résultat est rejoué comme une recherche : première fenêtre, sans compte ni rang', async () => {
        const size = positionsStore.firstPageSize();
        const result = Array.from({ length: 3 * size }, (_, i) => i + 1);
        bindings.SearchPositionIDs.mockImplementation(async (_p, offset, limit) => result.slice(offset, limit > 0 ? offset + limit : undefined));
        // A full scan each: the restore must not wait for them.
        bindings.CountPositionsByFilters.mockReturnValue(new Promise(() => {}));
        bindings.IndexOfPositionByFilters.mockReturnValue(new Promise(() => {}));
        bindings.LoadSessionState.mockResolvedValue({
            viewsJSON: viewsOf({ origin: { kind: 'search', payload: { searchText: 'w>50' } }, positionId: 2 * size, positionIndex: 7 })
        });

        let done = false;
        const restore = restoreSessionState().then(() => (done = true));
        await Promise.race([restore, new Promise((resolve) => setTimeout(resolve, 100))]);

        expect(done).toBe(true);
        expect(bindings.CountPositionsByFilters).not.toHaveBeenCalled();
        expect(bindings.IndexOfPositionByFilters).not.toHaveBeenCalled();
        expect(get(positionsStore)).toMatchObject({ length: size, paged: true });
        expect(get(currentPositionIndexStore)).toBe(7);
    });

    test('une vue de match ou de collection revient sur la bibliothèque en mode NORMAL', async () => {
        const { statusBarModeStore } = await import('../stores/uiStore.js');
        statusBarModeStore.set('NORMAL');
        bindings.LoadSessionState.mockResolvedValue({ viewsJSON: viewsOf({ mode: 'MATCH', previousMode: 'COLLECTION' }) });

        await restoreSessionState();

        expect(get(statusBarModeStore)).toBe('NORMAL');
    });

    test('vue étoilée d’une version antérieure : pas de recherche, le refus nomme la forme', async () => {
        const payload = { likeFilter: true, likeTargetId: 42, likeMaxDistance: 0, likeWidened: true };
        bindings.LoadSessionState.mockResolvedValue({
            lastSearchCommand: 's like42*',
            viewsJSON: viewsOf({ origin: { kind: 'search', payload }, positionId: 2 })
        });

        await restoreSessionState();

        expect(bindings.RankPositionIDsByFilters).not.toHaveBeenCalled();
        expect(bindings.SearchPositionIDs).not.toHaveBeenCalled();
        expect(get(positionsStore)).toMatchObject({ ids: null, length: 3, paged: true });
        expect(get(currentPositionIndexStore)).toBe(1);
        expect(setStatusBarMessage).toHaveBeenLastCalledWith({ i18nKey: 'similar.widenedRefused', i18nParams: { token: 'like42*' } });
    });

    test('recherche devenue vide : repli sur la bibliothèque', async () => {
        bindings.CountPositionsByFilters.mockResolvedValue(0);
        bindings.SearchPositionIDs.mockResolvedValue([]);
        bindings.LoadSessionState.mockResolvedValue({ viewsJSON: viewsOf({ origin: { kind: 'search', payload: {} }, positionId: 2 }) });

        await restoreSessionState();

        expect(get(positionsStore)).toMatchObject({ ids: null, length: 3, paged: true });
        expect(get(currentPositionIndexStore)).toBe(1);
    });

    test('vue de bibliothèque : position retrouvée par id', async () => {
        bindings.LoadSessionState.mockResolvedValue({ viewsJSON: viewsOf({ origin: { kind: 'library' }, positionId: 3 }) });

        await restoreSessionState();

        expect(get(positionsStore)).toMatchObject({ ids: null, length: 3, paged: true });
        expect(get(currentPositionIndexStore)).toBe(2);
        expect(bindings.CountPositionsByFilters).not.toHaveBeenCalled();
    });

    test('id disparu : l’index enregistré, ramené dans les bornes', async () => {
        bindings.LoadSessionState.mockResolvedValue({ viewsJSON: viewsOf({ positionId: 99, positionIndex: 9 }) });

        await restoreSessionState();

        expect(get(currentPositionIndexStore)).toBe(2);
    });

    test('binding en erreur : repli sur la bibliothèque, sans exception', async () => {
        bindings.LoadSessionState.mockRejectedValue(new Error('database is locked'));

        await expect(restoreSessionState()).resolves.toBeUndefined();

        expect(positionService.loadAllPositions).toHaveBeenCalledTimes(1);
    });

    test('session illisible (JSON corrompu) : repli sur la bibliothèque, sans exception', async () => {
        bindings.LoadSessionState.mockResolvedValue({ hasActiveSearch: true, lastPositionIds: [1], lastSearchPosition: '{not json' });

        await expect(restoreSessionState()).resolves.toBeUndefined();

        expect(positionService.loadAllPositions).toHaveBeenCalledTimes(1);
    });
});

describe('saveSessionState (à la fermeture)', () => {
    test('persiste un descripteur : taille indépendante du nombre de positions', async () => {
        Object.assign(searchState, { lastSearchCommand: 's p>10', lastSearchPosition: searchBoard, hasActiveSearch: true });
        const sizes = [];
        for (const n of [10, 100000]) {
            vi.clearAllMocks();
            positionsStore.setIds(Array.from({ length: n }, (_, i) => i + 1));
            currentPositionIndexStore.set(3);
            await saveSessionState();
            const saved = bindings.SaveSessionState.mock.calls[0][0];
            expect(saved).toMatchObject({ lastPositionIds: [], lastPositionIndex: 3, hasActiveSearch: true, lastSearchCommand: 's p>10' });
            expect(JSON.parse(saved.lastSearchPosition)).toEqual(searchBoard);
            expect(JSON.parse(saved.viewsJSON).views[0].positionId).toBe(4);
            sizes.push(JSON.stringify(saved).length);
        }
        expect(sizes[1]).toBe(sizes[0]);
        expect(sizes[1]).toBeLessThan(4000);
    });

    test('sans base ouverte : rien n’est écrit', async () => {
        databasePathStore.set('');

        await saveSessionState();

        expect(bindings.SaveSessionState).not.toHaveBeenCalled();
    });

    test('binding en erreur : ne lève pas', async () => {
        bindings.SaveSessionState.mockRejectedValue(new Error('disk full'));

        await expect(saveSessionState()).resolves.toBeUndefined();
    });
});

describe('saveSessionState during a switch', () => {
    test('writes nothing while the handle may already carry the library coming', async () => {
        groupSwitchingStore.set(true);
        try {
            await saveSessionState();
        } finally {
            groupSwitchingStore.set(false);
        }
        expect(bindings.SaveSessionState).not.toHaveBeenCalled();
    });
});
