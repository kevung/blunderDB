/**
 * positionService.enterEvalMode.test.js
 *
 * Vérifie que :
 *   - enterEvalMode positionne statusBarModeStore à 'EVAL' AVANT positionStore.
 *   - exitEvalMode réinitialise statusBarModeStore à 'NORMAL' AVANT de restaurer
 *     positionStore (évite que l'effet EVAL se re-déclenche sur la position
 *     restaurée alors que le mode est encore 'EVAL').
 *   - enterEvalMode est idempotent (pas de double set si déjà en mode EVAL).
 *
 * Stratégie : on importe les vrais stores Svelte (partagés avec le module
 * positionService) et on espionne leur méthode `.set` via vi.spyOn pour
 * capturer l'ordre des appels. Les espions appellent l'implémentation originale
 * pour que get() reflète la bonne valeur. On mock uniquement les dépendances
 * Wails et databaseService (E/S asynchrones).
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { get } from 'svelte/store';

// ── Mocks Wails (doivent précéder les imports des modules qui les utilisent) ──
// showPosition fuses analysis and comment into one call; the tests keep steering the analysis through LoadAnalysis.
const loadAnalysisMock = vi.hoisted(() => vi.fn());

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    LoadAllPositions: vi.fn(() => Promise.resolve([])),
    DeletePosition: vi.fn(),
    DeleteAnalysis: vi.fn(),
    UpdatePosition: vi.fn(),
    SaveAnalysis: vi.fn(),
    LoadAnalysis: loadAnalysisMock,
    LoadPositionView: vi.fn(async (id) => ({ analysis: await loadAnalysisMock(id), comment: '' })),
    LoadPositionIDsByFilters: vi.fn(() => Promise.resolve([])),
    ComputeEPCFromPosition: vi.fn(() => Promise.resolve({})),
    SaveLastVisitedPosition: vi.fn(),
    GetLastVisitedMatch: vi.fn(() => Promise.resolve(null)),
    GetMatchMovePositions: vi.fn(() => Promise.resolve([])),
    SaveEditPosition: vi.fn(),
    SaveFilter: vi.fn(),
    LoadComment: vi.fn(() => Promise.resolve(''))
}));

// Mock databaseService (tire App.js, Config.js, runtime.js via ses propres imports)
vi.mock('../services/databaseService.js', () => ({
    setStatusBarMessage: vi.fn(),
    warningMessageStore: { subscribe: vi.fn(), set: vi.fn(), update: vi.fn() }
}));

// ── Stores réels (partagés avec positionService via le cache de modules) ──────
import { statusBarModeStore, statusBarTextStore, currentPositionIndexStore, activeTabStore } from '../stores/uiStore.js';
import { positionStore, positionsStore, emptyPosition } from '../stores/positionStore.js';
import { analysisStore } from '../stores/analysisStore.js';
import { epcDataStore } from '../stores/epcStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { LoadAnalysis } from '../../wailsjs/go/database/Database.js';

// ── Module testé ──────────────────────────────────────────────────────────────
import { enterEvalMode, exitEvalMode, sendPositionToEval } from '../services/positionService.js';
import { domain } from '../../wailsjs/go/models.js';

// ── Helpers ───────────────────────────────────────────────────────────────────

/** Position factice représentant une vraie partie, à sauvegarder avant EVAL. */
function makeRealPosition(id = 99) {
    return {
        id,
        board: {
            points: Array(26)
                .fill(null)
                .map(() => ({ checkers: 0, color: -1 })),
            bearoff: [3, 3]
        },
        cube: { owner: -1, value: 1 },
        dice: [3, 1],
        score: [0, 0],
        player_on_roll: 0,
        decision_type: 0,
        has_jacoby: 0,
        has_beaver: 0
    };
}

/** Réinitialise les stores à un état cohérent avant chaque test. */
function resetStores() {
    databasePathStore.set('/tmp/test.db');
    statusBarModeStore.set('NORMAL');
    statusBarTextStore.set('');
    currentPositionIndexStore.set(0);
    positionStore.set(emptyPosition());
    positionsStore.set([]);
    epcDataStore.set({ bottomEPC: null, topEPC: null, race: null, error: null });
}

/**
 * Installe des espions call-through sur les .set de plusieurs stores.
 * Chaque appel à .set enregistre une entrée { store, value } dans callOrder.
 * Les espions appellent l'implémentation originale pour que get() soit à jour.
 * Retourne les spy objects pour permettre mockClear() dans les tests.
 */
/**
 * @param {Record<string, { set: (value: never) => void }>} storeMap
 * @param {Array<{ store: string, value: unknown }>} callOrder
 * @returns {Record<string, import('vitest').MockInstance>}
 */
function installSetSpies(storeMap, callOrder) {
    /** @type {Record<string, import('vitest').MockInstance>} */
    const spies = {};
    for (const [name, store] of Object.entries(storeMap)) {
        const origSet = store.set; // référence à l'implémentation originale
        spies[name] = vi.spyOn(store, 'set').mockImplementation((/** @type {never} */ v) => {
            callOrder.push({ store: name, value: v });
            origSet(v); // propagation réelle : get() reste cohérent
        });
    }
    return spies;
}

// ── Tests enterEvalMode ────────────────────────────────────────────────────────

describe('enterEvalMode — ordre des set', () => {
    /** @type {Array<{ store: string, value: unknown }>} */
    let callOrder;
    /** @type {Record<string, import('vitest').MockInstance>} */
    let spies;

    beforeEach(() => {
        resetStores();
        callOrder = [];
        spies = installSetSpies({ statusBarModeStore, positionStore, positionsStore }, callOrder);
    });

    afterEach(() => {
        vi.restoreAllMocks();
    });

    test('T1 — statusBarModeStore(EVAL) est appelé avant positionStore', () => {
        enterEvalMode();

        const modeIdx = callOrder.findIndex((c) => c.store === 'statusBarModeStore' && c.value === 'EVAL');
        const posIdx = callOrder.findIndex((c) => c.store === 'positionStore');

        expect(modeIdx, 'statusBarModeStore.set("EVAL") doit avoir eu lieu').toBeGreaterThanOrEqual(0);
        expect(posIdx, 'positionStore.set doit avoir eu lieu').toBeGreaterThanOrEqual(0);
        expect(modeIdx, 'mode doit être défini avant position').toBeLessThan(posIdx);
    });

    test('T2 — statusBarModeStore(EVAL) est appelé avant positionsStore', () => {
        enterEvalMode();

        const modeIdx = callOrder.findIndex((c) => c.store === 'statusBarModeStore' && c.value === 'EVAL');
        const posListIdx = callOrder.findIndex((c) => c.store === 'positionsStore');

        expect(modeIdx).toBeGreaterThanOrEqual(0);
        expect(posListIdx).toBeGreaterThanOrEqual(0);
        expect(modeIdx).toBeLessThan(posListIdx);
    });

    test('T3 — idempotent : second appel ignoré si déjà en mode EVAL', () => {
        // Premier appel réel (via les espions call-through)
        enterEvalMode();
        // Le store reflète maintenant 'EVAL' grâce au call-through
        expect(get(statusBarModeStore)).toBe('EVAL');

        // Réinitialiser les compteurs
        callOrder.length = 0;
        for (const spy of Object.values(spies)) spy.mockClear();

        // Second appel : doit retourner immédiatement (mode déjà EVAL)
        enterEvalMode();

        expect(spies.statusBarModeStore).not.toHaveBeenCalled();
        expect(spies.positionStore).not.toHaveBeenCalled();
        expect(spies.positionsStore).not.toHaveBeenCalled();
    });
});

// ── Tests exitEvalMode ─────────────────────────────────────────────────────────

describe('exitEvalMode — ordre des set', () => {
    /** @type {Array<{ store: string, value: unknown }>} */
    let callOrder;
    /** @type {Record<string, import('vitest').MockInstance>} */
    let spies;

    beforeEach(() => {
        // Préparer un état "en mode EVAL avec position sauvegardée"
        resetStores();
        const realPos = makeRealPosition();
        positionStore.set(realPos);
        positionsStore.set([realPos]);
        currentPositionIndexStore.set(0);

        // Entrer en mode EVAL via la vraie fonction (sans espions actifs)
        enterEvalMode();
        expect(get(statusBarModeStore)).toBe('EVAL');

        // Installer les espions call-through APRÈS enterEvalMode pour ne mesurer
        // que les appels issus de exitEvalMode.
        callOrder = [];
        spies = installSetSpies({ statusBarModeStore, positionStore }, callOrder);
    });

    afterEach(() => {
        vi.restoreAllMocks();
        resetStores();
    });

    test('T4 — statusBarModeStore(NORMAL) est appelé avant positionStore lors du exit', () => {
        exitEvalMode();

        const modeIdx = callOrder.findIndex((c) => c.store === 'statusBarModeStore' && c.value === 'NORMAL');
        const posIdx = callOrder.findIndex((c) => c.store === 'positionStore');

        expect(modeIdx, 'statusBarModeStore.set("NORMAL") doit avoir eu lieu').toBeGreaterThanOrEqual(0);
        expect(posIdx, 'positionStore.set doit avoir eu lieu').toBeGreaterThanOrEqual(0);
        expect(modeIdx, 'mode doit être remis à NORMAL avant la restauration de la position').toBeLessThan(posIdx);
    });

    test('T6 — exitEvalMode recharge l’analyse de la position restaurée (bug X2)', async () => {
        // Sans ce rechargement, le panneau d’analyse restait vide après un aller-retour
        // position → EVAL → analyse (l’effet de nav ne redessine plus en mode match).
        vi.mocked(LoadAnalysis).mockClear();
        vi.mocked(LoadAnalysis).mockResolvedValueOnce(domain.PositionAnalysis.createFrom({ positionId: 99, checkerAnalysis: { moves: [] } }));

        await exitEvalMode();

        // showPosition a été appelée sur la position restaurée (id 99) → analyse rechargée.
        expect(LoadAnalysis).toHaveBeenCalledWith(99);
        expect(get(positionStore).id).toBe(99);
        expect(get(analysisStore).checkerAnalysis).toEqual({ moves: [] });
    });

    test('T5 — exitEvalMode ignoré si mode !== EVAL', () => {
        // Forcer un mode différent (via le spy call-through : store mis à jour)
        spies.statusBarModeStore.mockClear();
        spies.positionStore.mockClear();
        statusBarModeStore.set('NORMAL'); // appel via le spy → store à jour
        callOrder.length = 0;
        spies.statusBarModeStore.mockClear();
        spies.positionStore.mockClear();

        exitEvalMode(); // doit retourner immédiatement (mode !== EVAL)

        // positionStore ne doit pas avoir été touché
        expect(spies.positionStore).not.toHaveBeenCalled();
    });
});

// ── Tests sendPositionToEval ──────────────────────────────────────────────────

describe('sendPositionToEval — ouvrir le panneau Eval sur une position existante', () => {
    beforeEach(() => {
        resetStores();
        activeTabStore.set('analysis');
    });

    afterEach(() => {
        vi.restoreAllMocks();
        resetStores();
    });

    test('T7 — bascule sur l’onglet Eval et y charge la position transmise', () => {
        const studied = makeRealPosition(42);
        positionStore.set(studied);
        positionsStore.set([studied]);

        sendPositionToEval(studied);
        // App.svelte relaie le changement d’onglet vers enterEvalMode() ; le test
        // joue ce relais lui-même.
        expect(get(activeTabStore)).toBe('eval');
        enterEvalMode();

        const board = get(positionStore);
        expect(get(statusBarModeStore)).toBe('EVAL');
        expect(board.board.bearoff, 'la position transmise, pas le bearoff par défaut').toEqual([3, 3]);
        expect(board.dice).toEqual([3, 1]);
        expect(board.id, 'le damier Eval est un brouillon : pas d’id de base').toBe(0);
    });

    test('T8 — la copie est détachée : éditer le damier Eval ne touche pas l’originale', () => {
        const studied = makeRealPosition(42);
        sendPositionToEval(studied);
        enterEvalMode();

        get(positionStore).board.bearoff[0] = 12;
        expect(studied.board.bearoff[0], 'la position d’origine reste intacte').toBe(3);
        expect(studied.id).toBe(42);
    });

    test('T9 — déjà dans Eval : le damier est remplacé sur place', () => {
        enterEvalMode();
        expect(get(statusBarModeStore)).toBe('EVAL');
        expect(get(positionStore).board.bearoff, 'bearoff par défaut du panneau').toEqual([0, 15]);

        sendPositionToEval(makeRealPosition(7));

        expect(get(statusBarModeStore)).toBe('EVAL');
        expect(get(positionStore).board.bearoff).toEqual([3, 3]);
        expect(get(positionStore).id).toBe(0);
    });

    test('T10 — sans position transmise, le panneau garde son bearoff par défaut', () => {
        sendPositionToEval(null);
        expect(get(activeTabStore), 'aucune bascule sur une position absente').toBe('analysis');

        enterEvalMode();
        expect(get(positionStore).board.bearoff).toEqual([0, 15]);
    });
});
