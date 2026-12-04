/**
 * showPosition : les réponses de LoadPositionView reviennent dans le
 * désordre quand une touche de navigation est maintenue ; seule la dernière
 * position demandée écrit les stores d'analyse et de commentaire.
 */

import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

const bindings = vi.hoisted(() => ({
    LoadAnalysis: vi.fn(),
    LoadPositionView: vi.fn(),
    ListPositionIDs: vi.fn(() => Promise.resolve([])),
    LoadPositionsByIDs: vi.fn(() => Promise.resolve([])),
    LoadPositionIDsByFilters: vi.fn(() => Promise.resolve([])),
    SaveLastVisitedPosition: vi.fn(() => Promise.resolve())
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

import { showPosition, loadAnalysisForPosition } from '../services/positionService.js';
import { analysisStore } from '../stores/analysisStore.js';
import { positionStore } from '../stores/positionStore.js';
import { commentTextStore } from '../stores/uiStore.js';
import { databasePathStore } from '../stores/databaseStore.js';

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
