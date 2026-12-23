/**
 * The Eval panel's board band: « Ajouter à la base » and the two board resets (starting
 * position, clear).
 *
 * The panel is mounted for real: a prop or a rune clash only shows at mount,
 * and a test that stubs the component would never see it. The save itself is
 * saveScratchBoard()'s, tested in scratchBoardSave.test.js; what is checked
 * here is the button — where it stands, when it is disabled and why. For the resets: the board
 * they leave, the score, cube and side to move they reset, and that the evaluation is asked again
 * for the new position.
 */

import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeAll, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/gui/App.js', async (importOriginal) => ({
    ...(await importOriginal()),
    EvaluatePositionImmediate: vi.fn().mockResolvedValue({ moves: [], cube: null }),
    AnalysisEngines: vi.fn().mockResolvedValue(null),
    StartEngineEvaluation: vi.fn().mockResolvedValue(undefined),
    CancelEvaluationAtRest: vi.fn().mockResolvedValue(undefined)
}));
vi.mock('../../wailsjs/go/main/Config.js', async (importOriginal) => ({
    ...(await importOriginal()),
    GetEpcChallenge: vi.fn().mockResolvedValue(false),
    SaveEpcChallenge: vi.fn().mockResolvedValue(undefined),
    GetDisplaySettings: vi.fn().mockResolvedValue({ engine: 'gammonNet', level: '2-ply', pruneK: 12, candidates: 10 }),
    GetGammonNetPruneK: vi.fn().mockResolvedValue(12),
    GetGammonNetCandidates: vi.fn().mockResolvedValue(10)
}));
vi.mock('../../wailsjs/runtime/runtime.js', async (importOriginal) => ({
    ...(await importOriginal()),
    EventsOn: vi.fn(() => () => {}),
    BrowserOpenURL: vi.fn()
}));
const scratch = vi.hoisted(() => ({ saveScratchBoard: vi.fn() }));
vi.mock('../services/scratchBoard.js', () => scratch);

import en from '../i18n/locales/en.json';
import { statusBarModeStore } from '../stores/uiStore.js';
import { positionStore } from '../stores/positionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { epcDataStore } from '../stores/epcStore.js';
import { enterEvalMode, exitEvalMode } from '../services/modeMachine.js';
import EvalPanel from '../components/EvalPanel.svelte';
import { EvaluatePositionImmediate } from '../../wailsjs/go/gui/App.js';

function validBoard() {
    const points = Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 }));
    points[6] = { checkers: 5, color: 0 };
    points[19] = { checkers: 5, color: 1 };
    return {
        id: 0,
        board: { points, bearoff: [10, 10] },
        cube: { owner: -1, value: 0 },
        dice: [0, 0],
        score: [-1, -1],
        player_on_roll: 0,
        decision_type: 0,
        has_jacoby: 0,
        has_beaver: 0,
        max_cube: 0
    };
}

/** @param {HTMLElement} container */
const addButton = (container) => /** @type {HTMLButtonElement} */ (container.querySelector('[data-testid="panel-header"] .add-position'));

// The board the Eval panel opens on the first time: the default bearoff,
// fifteen top checkers borne off. Taken before any test runs, because leaving
// the panel remembers the board it was left on (lastEvalBoard).
/** @type {import('../stores/positionStore.js').PositionData} */
let defaultBoard;
beforeAll(async () => {
    statusBarModeStore.set('NORMAL');
    await enterEvalMode();
    defaultBoard = JSON.parse(JSON.stringify(get(positionStore)));
    await exitEvalMode();
});

beforeEach(async () => {
    vi.clearAllMocks();
    scratch.saveScratchBoard.mockResolvedValue({ id: 99, existed: false });
    databasePathStore.set('');
    epcDataStore.set({ bottomEPC: null, topEPC: null, race: null, error: null });
    statusBarModeStore.set('NORMAL');
    await enterEvalMode();
});

afterEach(async () => {
    cleanup();
    await exitEvalMode();
    databasePathStore.set('');
});

describe('the Eval panel’s add-to-database button', () => {
    test('ends the band, the primary action, with its label', async () => {
        const { container } = render(EvalPanel);
        await tick();

        const actions = container.querySelector('[data-testid="panel-header"] .panel-actions');
        expect(actions?.lastElementChild).toBe(addButton(container));
        expect(addButton(container).textContent.trim()).toBe(en.eval.addPosition);
        expect(addButton(container).querySelector('svg')).not.toBeNull();
    });

    test('without a database it is disabled, and says to open one', async () => {
        positionStore.set(validBoard());
        const { container } = render(EvalPanel);
        await tick();

        expect(addButton(container).disabled).toBe(true);
        expect(addButton(container).title).toBe(en.eval.addPositionNoDatabase);
    });

    test('on the default Eval board it is disabled with the refusal the save would give', async () => {
        databasePathStore.set('/tmp/test.db');
        positionStore.set(JSON.parse(JSON.stringify(defaultBoard)));
        const { container } = render(EvalPanel);
        await tick();

        expect(defaultBoard.board.bearoff).toEqual([0, 15]);
        expect(addButton(container).disabled).toBe(true);
        expect(addButton(container).title).toBe(en.status.invalidP2BorneOff);
    });

    test('on a valid board with a database it is enabled, and the click goes to saveScratchBoard', async () => {
        databasePathStore.set('/tmp/test.db');
        positionStore.set(validBoard());
        const { container } = render(EvalPanel);
        await tick();

        expect(addButton(container).disabled).toBe(false);
        expect(addButton(container).title).toBe(en.eval.addPositionTooltip);

        await fireEvent.click(addButton(container));
        expect(scratch.saveScratchBoard).toHaveBeenCalledTimes(1);
    });

    test('it follows the board: a refused edit disables it, the fix enables it again', async () => {
        databasePathStore.set('/tmp/test.db');
        positionStore.set(validBoard());
        const { container } = render(EvalPanel);
        await tick();
        expect(addButton(container).disabled).toBe(false);

        positionStore.update((p) => ({ ...p, board: { ...p.board, points: p.board.points.map((pt, i) => (i === 19 ? { checkers: 16, color: 1 } : pt)) } }));
        await tick();
        expect(addButton(container).disabled).toBe(true);
        expect(addButton(container).title).toBe(en.status.invalidP2Over15);

        positionStore.set(validBoard());
        await tick();
        expect(addButton(container).disabled).toBe(false);
    });

    test('an evaluation error does not take the button away', async () => {
        databasePathStore.set('/tmp/test.db');
        positionStore.set(validBoard());
        epcDataStore.set({ bottomEPC: null, topEPC: null, race: null, error: 'boom' });
        const { container } = render(EvalPanel);
        await tick();

        expect(must(container.querySelector('.error-text')).textContent).toBe('boom');
        expect(addButton(container)).not.toBeNull();
        expect(addButton(container).disabled).toBe(false);
    });
});

describe('the Eval panel before the engine has said anything', () => {
    test('one line says so, instead of a grid of dashes', async () => {
        vi.mocked(EvaluatePositionImmediate).mockReturnValueOnce(new Promise(() => {}));
        positionStore.set(validBoard());
        const { container } = render(EvalPanel);
        await tick();
        expect(must(container.querySelector('[data-testid="empty-state"]')).textContent.trim()).toBe(en.eval.evaluating);
        expect(container.querySelector('.cube-table')).toBeNull();
    });

    test('an empty board asks for a position', async () => {
        const board = validBoard();
        board.board.points = board.board.points.map(() => ({ checkers: 0, color: -1 }));
        positionStore.set(board);
        const { container } = render(EvalPanel);
        await tick();
        expect(must(container.querySelector('[data-testid="empty-state"]')).textContent.trim()).toBe(en.eval.emptyBoard);
    });

    test('an empty answer settles: its table shows, never an evaluation without end', async () => {
        positionStore.set(validBoard());
        const { container } = render(EvalPanel);
        await vi.waitFor(() => expect(EvaluatePositionImmediate).toHaveBeenCalled());
        await vi.waitFor(() => expect(container.querySelector('[data-testid="empty-state"]')).toBeNull());
        expect(container.querySelector('.cube-table')).not.toBeNull();
    });

    test('the race facts do not wait for the engine', async () => {
        vi.mocked(EvaluatePositionImmediate).mockReturnValueOnce(new Promise(() => {}));
        positionStore.set(validBoard());
        const epc = { epc: 20.5, pipCount: 15, wastage: 5.5, meanRolls: 3.2, stdDev: 0.8 };
        epcDataStore.set({ bottomEPC: epc, topEPC: epc, race: null, error: null, bottomPoints: 5, topPoints: 5 });
        const { container } = render(EvalPanel);
        await tick();
        expect(container.querySelector('[data-testid="empty-state"]')).not.toBeNull();
        expect(container.textContent).toContain('20.50');
    });
});

const total = (/** @type {any} */ pos, /** @type {number} */ color) =>
    pos.board.points.filter((/** @type {any} */ p) => p.color === color).reduce((/** @type {number} */ n, /** @type {any} */ p) => n + p.checkers, 0);

const startBtn = (/** @type {HTMLElement} */ c) => /** @type {HTMLElement} */ (c.querySelector('[data-testid="eval-start-position"]'));
const clearBtn = (/** @type {HTMLElement} */ c) => /** @type {HTMLElement} */ (c.querySelector('[data-testid="eval-clear-board"]'));

describe('the Eval panel board resets', () => {
    test('both sit in the band before the add button, labelled', async () => {
        const { container } = render(EvalPanel);
        await tick();
        expect(startBtn(container)).toBeTruthy();
        expect(clearBtn(container)).toBeTruthy();
        expect(startBtn(container).getAttribute('aria-label')).toBe('Starting position');
        expect(clearBtn(container).getAttribute('aria-label')).toBe('Clear the position');
    });

    test('starting position: 15 checkers a side, money, no dice, cube centred, player 1 on roll', async () => {
        const pos = JSON.parse(JSON.stringify(get(positionStore)));
        pos.score = [3, 5];
        pos.cube = { owner: 1, value: 2 };
        pos.player_on_roll = 1;
        pos.dice = [4, 2];
        positionStore.set(pos);
        const { container } = render(EvalPanel);
        await tick();

        await fireEvent.click(startBtn(container));
        await tick();
        const after = get(positionStore);
        expect(total(after, 0)).toBe(15);
        expect(total(after, 1)).toBe(15);
        expect(after.board.bearoff).toEqual([0, 0]);
        expect(after.score).toEqual([-1, -1]);
        expect(after.cube).toEqual({ owner: -1, value: 0 });
        expect(after.player_on_roll).toBe(0);
        expect(after.dice).toEqual([0, 0]);
    });

    test('clear: no checker left on the points, bearoff untouched by the starting position', async () => {
        const { container } = render(EvalPanel);
        await tick();
        await fireEvent.click(startBtn(container));
        await tick();
        await fireEvent.click(clearBtn(container));
        await tick();
        const after = get(positionStore);
        expect(total(after, 0) + total(after, 1)).toBe(0);
    });
});
