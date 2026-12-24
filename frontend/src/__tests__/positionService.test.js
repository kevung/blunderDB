import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { domain } from '../../wailsjs/go/models.js';

const bindings = vi.hoisted(() => ({
    LoadAllPositions: vi.fn(() => Promise.resolve([])),
    LoadAnalysis: vi.fn(),
    LoadComment: vi.fn(() => Promise.resolve('')),
    LoadPositionView: vi.fn(),
    ListPositionIDs: vi.fn(() => Promise.resolve([])),
    LoadPositionsByIDs: vi.fn(() => Promise.resolve([])),
    LoadPositionIDsByFilters: vi.fn(() => Promise.resolve([])),
    SaveLastVisitedPosition: vi.fn(() => Promise.resolve()),
    ComputeEPCFromPosition: vi.fn(),
    GetLastVisitedMatch: vi.fn(() => Promise.resolve(null)),
    GetMatchMovePositions: vi.fn(() => Promise.resolve([]))
}));

vi.mock('../../wailsjs/go/database/Database.js', () => bindings);
vi.mock('../services/databaseService.js', () => ({
    setStatusBarMessage: vi.fn(),
    warningMessageStore: { subscribe: vi.fn(), set: vi.fn(), update: vi.fn() }
}));
vi.mock('../services/sessionService.js', () => ({ saveSessionState: vi.fn() }));
vi.mock('../services/confirmService.js', async (importOriginal) => ({
    ...(await importOriginal()),
    confirmAction: vi.fn(() => Promise.resolve(true))
}));

import { duplicatePositionId, scoreOfPlayedPosition, showDatesAndMetadata, showPosition, refreshShownAnalysis, loadAnalysisForPosition, updateEPC } from '../services/positionService.js';
import { showDatesAndMetadata as direct } from '../services/metadataStatus.js';
import { statusBarTextStore, statusBarModeStore, currentPositionIndexStore, commentTextStore } from '../stores/uiStore.js';
import { positionsStore, positionStore, matchContextStore } from '../stores/positionStore.js';
import { analysisStore, emptyAnalysis } from '../stores/analysisStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { analysisOf } from './helpers/fixtures.js';
import { tableData as metTable } from '../stores/metTable';
import { takePoint2LiveTable } from '../stores/takePoint2LiveTable';
import { gammonValue2Table } from '../stores/gammonValue2Table';
import { takePoint4LastTable } from '../stores/takePoint4LastTable';
import { gammonValue4Table } from '../stores/gammonValue4Table';
import { formatDateTime } from '../utils/format.js';
import { tMsg } from '../i18n';

const ComputeEPCFromPosition = bindings.ComputeEPCFromPosition;

/**
 * Éditer une position jusqu'à la rendre identique à une autre est refusé par le
 * backend (storage.DuplicatePositionError, « this position already exists (id N) »).
 * Le service lit le numéro dans ce message pour afficher un texte traduit qui
 * nomme la position existante ; tout autre message reste une erreur générique.
 */
describe('refusals read from the backend', () => {
    describe('duplicatePositionId', () => {
        test('reads the existing id out of the backend refusal', () => {
            expect(duplicatePositionId(new Error('sqlite: update position: this position already exists (id 42)'))).toBe(42);
            expect(duplicatePositionId('this position already exists (id 7)')).toBe(7);
        });

        test('is null for any other error', () => {
            expect(duplicatePositionId(new Error('sqlite: update position: database is locked'))).toBeNull();
            expect(duplicatePositionId('UNIQUE constraint failed: position.zobrist_hash')).toBeNull();
            expect(duplicatePositionId(undefined)).toBeNull();
        });
    });

    describe('scoreOfPlayedPosition', () => {
        test('recognises the refusal to rewrite the score of a played position', () => {
            expect(scoreOfPlayedPosition(new Error("sqlite: update position: storage: invalid argument: the position was played in a match, its score is the game's"))).toBe(true);
            expect(scoreOfPlayedPosition(new Error('sqlite: update position: database is locked'))).toBe(false);
            expect(scoreOfPlayedPosition(undefined)).toBe(false);
        });
    });
});

/**
 * Ctrl-G : la ligne de statut lit chaque table statique à (score − décalage) ;
 * un score hors table donne « N/A ». Les valeurs attendues sont lues dans les
 * tables elles-mêmes pour que le test suive leurs données.
 */
describe('Ctrl-G status line', () => {
    function setPosition(/** @type {number[]} */ score, /** @type {number} */ cubeValue) {
        positionsStore.set([{ id: 1, score, cube: { owner: -1, value: cubeValue } }]);
        currentPositionIndexStore.set(0);
    }

    beforeEach(() => {
        statusBarTextStore.set('');
        analysisStore.set(analysisOf({ creationDate: '2026-09-01T10:00:00Z', lastModifiedDate: '2026-09-02T11:30:00Z' }));
    });

    describe('showDatesAndMetadata', () => {
        test('est ré-exportée par positionService', () => {
            expect(showDatesAndMetadata).toBe(direct);
        });

        test('videau centré : MET, take points à 2 et gammon values 1/2', () => {
            setPosition([5, 5], 0);
            showDatesAndMetadata();
            const text = get(statusBarTextStore);
            expect(text).toContain(`met: ${metTable[4][4].toFixed(1)}`);
            expect(text).toContain(`tp2_live: ${takePoint2LiveTable[3][3].toFixed(1)}`);
            expect(text).toContain(`gv2: ${gammonValue2Table[2][3].toFixed(2)}`);
            expect(text).not.toContain('tp4_');
        });

        test('videau à 2 : take points à 4 et gammon values 2/4', () => {
            setPosition([7, 6], 1);
            showDatesAndMetadata();
            const text = get(statusBarTextStore);
            expect(text).toContain(`tp4_last: ${takePoint4LastTable[4][3].toFixed(0)}`);
            expect(text).toContain(`gv4: ${gammonValue4Table[2][4].toFixed(2)}`);
            expect(text).not.toContain('tp2_');
        });

        test('score hors table : N/A, sans lever', () => {
            setPosition([1, 1], 0);
            showDatesAndMetadata();
            const text = get(statusBarTextStore);
            expect(text).toContain(`met: ${metTable[0][0].toFixed(1)}`);
            expect(text).toContain('tp2_live: N/A');
            expect(text).toContain('gv1: N/A');
        });

        test('sans position courante : mention explicite après les dates', () => {
            positionsStore.set([]);
            currentPositionIndexStore.set(-1);
            showDatesAndMetadata();
            // The date is formatted per the active UI language (#213), not a
            // fixed ISO-like order — build the expected substring the same way
            // metadataStatus.js does rather than pinning one locale's rendering.
            const created = formatDateTime('2026-09-01T10:00:00Z');
            expect(get(statusBarTextStore)).toContain(created);
            expect(get(statusBarTextStore)).toContain(' | ');
        });

        test('sans analyse datée : message « pas de base »', () => {
            analysisStore.set(emptyAnalysis());
            setPosition([5, 5], 0);
            showDatesAndMetadata();
            expect(get(statusBarTextStore)).not.toContain('met:');
        });
    });
});

/**
 * showPosition : les réponses de LoadPositionView reviennent dans le
 * désordre quand une touche de navigation est maintenue ; seule la dernière
 * position demandée écrit les stores d'analyse et de commentaire.
 */
describe('out-of-order position views', () => {
    const pos = (/** @type {number} */ id) => ({ id, board: { points: [], bearoff: [0, 0] }, cube: { owner: -1, value: 0 }, dice: [1, 2], score: [3, 3], player_on_roll: 0, decision_type: 0 });

    // A reply the test resolves by hand, at the moment of its choosing.
    function deferred() {
        /** @type {(value?: unknown) => void} */
        let resolve = () => {};
        const promise = new Promise((r) => (resolve = r));
        return { promise, resolve };
    }

    beforeEach(() => {
        vi.clearAllMocks();
        matchContextStore.set({ isMatchMode: false, matchID: null, movePositions: [], currentIndex: 0, player1Name: '', player2Name: '' });
        statusBarModeStore.set('NORMAL');
        databasePathStore.set('/tmp/test.db');
    });

    describe('showPosition', () => {
        test('sans base ouverte, le plateau brouillon se montre sans rien demander au backend', async () => {
            databasePathStore.set('');
            await showPosition({ id: 0, dice: [3, 1] });
            expect(bindings.LoadPositionView).not.toHaveBeenCalled();
            expect(get(positionStore).dice).toEqual([3, 1]);
            expect(get(commentTextStore)).toBe('');
        });

        // Sans elles, la comparaison des moteurs n'a que la liste fusionnée à lire.
        test('les sources de chaque moteur arrivent au panneau', async () => {
            const saved = JSON.parse(readFileSync(resolve(__dirname, '../../../testdata/two_engine_analysis.json'), 'utf8'));
            bindings.LoadPositionView.mockResolvedValue({ analysis: domain.PositionAnalysis.createFrom(saved), comment: '' });
            await showPosition(pos(1));
            expect(get(analysisStore).allCheckerAnalyses.map((s) => s.analysisEngine)).toEqual(['gammonNet', 'Grebe']);
        });

        test('une analyse périmée, arrivée après la suivante, est ignorée', async () => {
            const replies = { 1: deferred(), 2: deferred() };
            bindings.LoadPositionView.mockImplementation((/** @type {1 | 2} */ id) => replies[id].promise);

            const first = showPosition(pos(1));
            const second = showPosition(pos(2));

            replies[2].resolve({ analysis: { positionId: 2, xgid: 'N2' }, comment: 'note 2' });
            await second;
            replies[1].resolve({ analysis: { positionId: 1, xgid: 'N1' }, comment: 'note 1' });
            await first;

            expect(get(positionStore).id).toBe(2);
            expect(get(analysisStore).positionId).toBe(2);
            expect(get(commentTextStore)).toBe('note 2');
        });

        test('une analyse périmée, arrivée avant la suivante, est ignorée aussi', async () => {
            const a1 = deferred();
            const a2 = deferred();
            bindings.LoadPositionView.mockImplementation((id) => (id === 1 ? a1.promise : a2.promise));

            const first = showPosition(pos(1));
            const second = showPosition(pos(2));
            a1.resolve({ analysis: { positionId: 1 }, comment: '' });
            await first;
            expect(get(analysisStore).positionId).not.toBe(1);

            a2.resolve({ analysis: { positionId: 2 }, comment: '' });
            await second;
            expect(get(analysisStore).positionId).toBe(2);
        });

        test("l'analyse écrite par un lot arrive sur la position affichée, sans toucher au commentaire", async () => {
            bindings.LoadPositionView.mockResolvedValue({ analysis: null, comment: '' });
            await showPosition(pos(1));
            commentTextStore.set('en cours de frappe');
            bindings.LoadAnalysis.mockResolvedValue({ positionId: 1, analysisType: 'CheckerMove', playedMove: '8/5' });
            await refreshShownAnalysis();
            expect(get(analysisStore)).toMatchObject({ positionId: 1, analysisType: 'CheckerMove', playedMove: '8/5' });
            expect(get(commentTextStore)).toBe('en cours de frappe');
            const before = get(analysisStore);
            await refreshShownAnalysis();
            expect(get(analysisStore)).toBe(before);
        });

        test('dans un match, le coup joué reste celui de la décision affichée', async () => {
            bindings.LoadPositionView.mockResolvedValue({ analysis: null, comment: '' });
            statusBarModeStore.set('MATCH');
            matchContextStore.set({
                isMatchMode: true,
                matchID: 4,
                movePositions: /** @type {any} */ ([{ move_number: 5, checker_move: '24/20', cube_action: '' }]),
                currentIndex: 0,
                player1Name: '',
                player2Name: ''
            });
            await showPosition(pos(1));
            bindings.LoadAnalysis.mockResolvedValue({ positionId: 1, playedMove: '8/5' });
            await refreshShownAnalysis();
            statusBarModeStore.set('NORMAL');
            expect(get(analysisStore)).toMatchObject({ positionId: 1, playedMove: '24/20' });
        });

        test('un plateau édité ne reçoit pas une analyse de la bibliothèque', async () => {
            bindings.LoadPositionView.mockResolvedValue({ analysis: null, comment: '' });
            await showPosition(pos(1));
            statusBarModeStore.set('EDIT');
            await refreshShownAnalysis();
            statusBarModeStore.set('NORMAL');
            expect(bindings.LoadAnalysis).not.toHaveBeenCalled();
        });

        test('loadAnalysisForPosition respecte le même jeton', async () => {
            const a1 = deferred();
            bindings.LoadAnalysis.mockImplementation((id) => (id === 1 ? a1.promise : Promise.resolve({ positionId: 2 })));
            bindings.LoadPositionView.mockResolvedValue({ analysis: { positionId: 2 }, comment: '' });

            const stale = loadAnalysisForPosition(pos(1));
            await showPosition(pos(2));
            a1.resolve({ positionId: 1 });
            await stale;

            expect(get(analysisStore).positionId).toBe(2);
        });
    });
});

/**
 * The EPC refresh follows every edit of the Eval board. It clears its own
 * error from the status bar, never the message the edit itself has just
 * posted (a paste, a copy).
 */
describe('EPC refresh', () => {
    beforeEach(() => {
        ComputeEPCFromPosition.mockReset();
    });

    describe('updateEPC and the status bar', () => {
        test.each([
            ['with race data', { bottom: { epc: { epc: 8.1 } }, top: null, race: null }],
            ['without', {}]
        ])('%s: a message just posted stays up', async (_, result) => {
            ComputeEPCFromPosition.mockResolvedValue(result);
            statusBarTextStore.set(tMsg('status.positionPastedClipboard'));
            await updateEPC({});
            expect(get(statusBarTextStore)).toEqual(tMsg('status.positionPastedClipboard'));
        });

        test('its own earlier error is cleared once the refresh succeeds', async () => {
            ComputeEPCFromPosition.mockRejectedValueOnce(new Error('boom'));
            await updateEPC({});
            expect(get(statusBarTextStore)).toEqual(tMsg('commands.epcErrorComputing'));
            ComputeEPCFromPosition.mockResolvedValue({});
            await updateEPC({});
            expect(get(statusBarTextStore)).toBe('');
        });
    });
});
