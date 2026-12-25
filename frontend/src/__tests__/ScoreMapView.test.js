// @ts-nocheck
import { evalCache } from '../services/evalCache.js';
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { render, fireEvent } from '@testing-library/svelte';
import { get } from 'svelte/store';

const handlers = vi.hoisted(() => /** @type {Record<string, (e: any) => void>} */ ({}));
const app = vi.hoisted(() => ({
    StartScoreMap: vi.fn().mockResolvedValue(undefined),
    CancelScoreMap: vi.fn().mockResolvedValue(undefined),
    StartRefinedEvaluation: vi.fn().mockResolvedValue(undefined),
    CancelEvaluationAtRest: vi.fn().mockResolvedValue(undefined)
}));
vi.mock('../../wailsjs/go/gui/App.js', () => app);
vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetDisplaySettings: vi.fn().mockResolvedValue({ engine: 'Grebe', level: 'Smart', pruneK: 0, candidates: 8 }),
    GetMapMatchLength: vi.fn().mockResolvedValue(3)
}));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({
    EventsOn: vi.fn((name, fn) => {
        handlers[name] = fn;
        return () => {};
    })
}));
vi.mock('../services/modeMachine.js', () => ({ sendPositionToEval: vi.fn(), toggleEvalMode: vi.fn() }));

import ScoreMapView from '../components/ScoreMapView.svelte';
import ScoreCellDetail from '../components/ScoreCellDetail.svelte';
import { positionStore, emptyPosition } from '../stores/positionStore.js';
import { evalViewStore, mapMatchLengthStore } from '../stores/mapStore.js';
import { selectedMoveStore } from '../stores/analysisStore.js';
import { sendPositionToEval } from '../services/modeMachine.js';
import { must } from './helpers/must.js';

function cells(n) {
    const out = [];
    for (let mine = 1; mine <= n; mine++)
        for (let theirs = 1; theirs <= n; theirs++) {
            const move = mine === theirs ? '8/5 6/5' : '24/21 13/11';
            out.push({ awayOnRoll: mine, awayOpponent: theirs, ply: 2, crawford: mine === 1 && theirs > 1, move, equity: 0.1, secondMove: '13/10', secondEquity: 0.05, gap: mine === 2 ? 0.005 : 0.1 });
        }
    return out;
}

describe('ScoreMapView', () => {
    beforeEach(() => {
        evalCache.clear();
        vi.clearAllMocks();
        mapMatchLengthStore.set(null);
        evalViewStore.set('scores');
        selectedMoveStore.set(null);
        positionStore.set({ ...emptyPosition(), score: [2, 3], dice: [3, 1] });
    });

    test('draws an N by N grid lettered by play, with a legend and the score framed', async () => {
        const { container } = render(ScoreMapView, { active: true });
        await vi.waitFor(() => expect(app.StartScoreMap).toHaveBeenCalled());
        const [, length, settings, tag] = app.StartScoreMap.mock.calls.at(-1);
        expect([length, settings.level]).toEqual([3, 'Smart']);
        cells(3).forEach((cell, index) => handlers['gammonnet-scoremap:cell']({ tag, index, cell }));
        await Promise.resolve();
        expect(container.querySelectorAll('.cell:not(.blank)')).toHaveLength(9);
        expect(container.querySelectorAll('.legend .key')).toHaveLength(2);
        expect(container.querySelectorAll('.cell.here')).toHaveLength(1);
        expect(container.textContent).toContain('≈');
        // the letter, never the colour alone
        expect(container.querySelector('.cell .glyph').textContent.trim()).toMatch(/^[AB]$/);
    });

    test('hovering a cell shows its play, a click opens its detail and Evaluate goes back to the decision', async () => {
        const { container, getByText } = render(ScoreMapView, { active: true });
        await vi.waitFor(() => expect(app.StartScoreMap).toHaveBeenCalled());
        const tag = must(app.StartScoreMap.mock.calls.at(-1))[3];
        cells(3).forEach((cell, index) => handlers['gammonnet-scoremap:cell']({ tag, index, cell }));
        await Promise.resolve();
        const first = container.querySelector('.cell:not(.blank)');
        await fireEvent.mouseEnter(first);
        expect(get(selectedMoveStore)).toBe('8/5 6/5');
        await fireEvent.mouseLeave(first);
        expect(get(selectedMoveStore)).toBeNull();
        await fireEvent.click(first);
        await fireEvent.click(getByText(/^Évaluer|^Evaluate/));
        expect(sendPositionToEval).toHaveBeenCalled();
        expect(get(evalViewStore)).toBe('decision');
    });

    const candidate = (move, equity) => ({
        move,
        equity,
        equityError: 0,
        analysisDepth: 'Smart',
        analysisEngine: 'Grebe',
        playerWinChance: 0.5,
        playerGammonChance: 0.1,
        playerBackgammonChance: 0,
        opponentWinChance: 0.5,
        opponentGammonChance: 0.1,
        opponentBackgammonChance: 0
    });

    async function openCell(container, index) {
        await fireEvent.click(container.querySelectorAll('.cell:not(.blank)')[index]);
    }

    test("a click evaluates the cell at its own score, an instant answer first, then the panel's level", async () => {
        const { container, getByText } = render(ScoreMapView, { active: true });
        await vi.waitFor(() => expect(app.StartScoreMap).toHaveBeenCalled());
        const tag = must(app.StartScoreMap.mock.calls.at(-1))[3];
        cells(3).forEach((cell, index) => handlers['gammonnet-scoremap:cell']({ tag, index, cell }));
        await Promise.resolve();
        await openCell(container, 1);
        await vi.waitFor(() => expect(app.StartRefinedEvaluation).toHaveBeenCalled());
        const [pos, settings, deepTag] = app.StartRefinedEvaluation.mock.calls.at(-1);
        expect(pos.score).toEqual([1, 2]);
        expect(settings.level).toBe('Smart');
        handlers['gammonnet-eval:step']({ tag: deepTag, provisional: true, moves: [candidate('24/18 13/11', 0.1)] });
        await vi.waitFor(() => expect(getByText('24/18 13/11')).toBeTruthy());
        handlers['gammonnet-eval:done']({ tag: deepTag, moves: [candidate('13/7', 0.2)] });
        await vi.waitFor(() => expect(getByText('13/7')).toBeTruthy());
    });

    test('a search that fails says so and lets the grid go on', async () => {
        const onSettled = vi.fn();
        app.StartRefinedEvaluation.mockClear();
        const { container } = render(ScoreCellDetail, { cell: cells(3)[2], position: get(positionStore), onSettled });
        await vi.waitFor(() => expect(app.StartRefinedEvaluation).toHaveBeenCalled());
        const tag = app.StartRefinedEvaluation.mock.calls.at(-1)[2];
        handlers['gammonnet-eval:error']({ tag: tag - 1, message: 'late' });
        expect(onSettled).not.toHaveBeenCalled();
        handlers['gammonnet-eval:error']({ tag, message: 'no such level' });
        expect(onSettled).toHaveBeenCalledTimes(1);
        await vi.waitFor(() => expect(container.querySelector('[role="alert"]').textContent).toContain('no such level'));
    });

    test('another cell cancels the first evaluation, whose late answer is dropped, and a cell seen again answers from memory', async () => {
        const { container, getByText, queryByText } = render(ScoreMapView, { active: true });
        await vi.waitFor(() => expect(app.StartScoreMap).toHaveBeenCalled());
        const tag = must(app.StartScoreMap.mock.calls.at(-1))[3];
        cells(3).forEach((cell, index) => handlers['gammonnet-scoremap:cell']({ tag, index, cell }));
        await Promise.resolve();
        await openCell(container, 2);
        await vi.waitFor(() => expect(app.StartRefinedEvaluation).toHaveBeenCalledTimes(1));
        const firstTag = app.StartRefinedEvaluation.mock.calls[0][2];
        app.CancelEvaluationAtRest.mockClear();
        await openCell(container, 4);
        expect(app.CancelEvaluationAtRest).toHaveBeenCalled();
        await vi.waitFor(() => expect(app.StartRefinedEvaluation).toHaveBeenCalledTimes(2));
        handlers['gammonnet-eval:done']({ tag: firstTag, moves: [candidate('late/answer', 9)] });
        await Promise.resolve();
        expect(queryByText('late/answer')).toBeNull();
        const secondTag = app.StartRefinedEvaluation.mock.calls[1][2];
        handlers['gammonnet-eval:done']({ tag: secondTag, moves: [candidate('done/second', 0.3)] });
        await vi.waitFor(() => expect(getByText('done/second')).toBeTruthy());
        // back on the second cell: no new search
        await openCell(container, 2);
        await openCell(container, 4);
        await vi.waitFor(() => expect(getByText('done/second')).toBeTruthy());
        expect(app.StartRefinedEvaluation).toHaveBeenCalledTimes(3);
    });

    test('the built-in table and the cells a search answered in the place of an exact table are marked', async () => {
        const { container, queryByTestId, getByTestId } = render(ScoreMapView, { active: true });
        await vi.waitFor(() => expect(app.StartScoreMap).toHaveBeenCalled());
        const tag = must(app.StartScoreMap.mock.calls.at(-1))[3];
        expect(queryByTestId('built-in-table')).toBeNull();
        cells(3).forEach((cell, index) => handlers['gammonnet-scoremap:cell']({ tag, index, builtInMet: true, cell: { ...cell, searched: index === 2 } }));
        await vi.waitFor(() => expect(getByTestId('built-in-table')).toBeTruthy());
        const marked = container.querySelectorAll('.cell.searched');
        expect(marked).toHaveLength(1);
        expect(marked[0].getAttribute('title')).toContain('exact bearoff table');
    });

    test('a refusal is shown, not a grid', async () => {
        const { container } = render(ScoreMapView, { active: true });
        await vi.waitFor(() => expect(app.StartScoreMap).toHaveBeenCalled());
        handlers['gammonnet-scoremap:error']({ tag: must(app.StartScoreMap.mock.calls.at(-1))[3], message: 'nope' });
        await Promise.resolve();
        expect(container.querySelector('[role="alert"]').textContent).toContain('nope');
    });

    test('a view mounted anew takes no answer meant for the one it replaced', async () => {
        const first = render(ScoreMapView, { active: true });
        await vi.waitFor(() => expect(app.StartScoreMap).toHaveBeenCalledTimes(1));
        const old = app.StartScoreMap.mock.calls[0][3];
        first.unmount();
        const { container } = render(ScoreMapView, { active: true });
        await vi.waitFor(() => expect(app.StartScoreMap).toHaveBeenCalledTimes(2));
        expect(app.StartScoreMap.mock.calls[1][3]).toBeGreaterThan(old);
        cells(3).forEach((cell, index) => handlers['gammonnet-scoremap:cell']({ tag: old, index, cell }));
        await Promise.resolve();
        expect(container.querySelectorAll('.cell:not(.blank)')).toHaveLength(0);
    });

    test('an impossible cell opens its detail without Evaluate', async () => {
        const { container, queryByText } = render(ScoreMapView, { active: true });
        await vi.waitFor(() => expect(app.StartScoreMap).toHaveBeenCalled());
        const tag = must(app.StartScoreMap.mock.calls.at(-1))[3];
        const refusal = { refused: true, reason: 'gammonnet: not evaluable: a cube at 4 means…', reasonCode: 'dead_double', reasonCube: 4, reasonAway: 2 };
        cells(3).forEach((cell, index) => handlers['gammonnet-scoremap:cell']({ tag, index, cell: { ...cell, ...refusal } }));
        await Promise.resolve();
        await fireEvent.click(container.querySelector('.cell:not(.blank)'));
        expect(container.querySelector('.detail')).not.toBeNull();
        expect(queryByText(/^Évaluer|^Evaluate/)).toBeNull();
        // The detail says why, in the interface's language, not the engine's text.
        const why = container.querySelector('.detail .reason')?.textContent ?? '';
        expect(why).toMatch(/4/);
        expect(why).toMatch(/2-away/);
        expect(why).not.toMatch(/gammonnet|not evaluable/);
    });

    test('a cube map marks its 1-away lines post-Crawford, not Crawford, and frames no post-Crawford score on a Crawford cell', async () => {
        positionStore.set({ ...emptyPosition(), score: [0, 3], dice: [0, 0] });
        const { container } = render(ScoreMapView, { active: true });
        await vi.waitFor(() => expect(app.StartScoreMap).toHaveBeenCalled());
        const tag = must(app.StartScoreMap.mock.calls.at(-1))[3];
        const cube = cells(3).map((c) => ({ ...c, crawford: false, verdict: 'no_double', noDouble: 0.1, doubleTake: 0.3, doublePass: 1, move: undefined }));
        cube.forEach((cell, index) => handlers['gammonnet-scoremap:cell']({ tag, index, cell }));
        await Promise.resolve();
        const heads = [...container.querySelectorAll('th')].map((th) => th.textContent.trim());
        expect(heads).toContain('1 PC');
        expect(heads).not.toContain('1 C');
        expect([...container.querySelectorAll('th[scope="col"]')].map((th) => th.textContent.trim())).toEqual(['1 PC', '2', '3']);
        expect(container.querySelectorAll('.cell.here')).toHaveLength(1);
    });

    test('a post-Crawford position is not framed on the Crawford cell of a checker map', async () => {
        positionStore.set({ ...emptyPosition(), score: [0, 3], dice: [3, 1] });
        const { container } = render(ScoreMapView, { active: true });
        await vi.waitFor(() => expect(app.StartScoreMap).toHaveBeenCalled());
        const tag = must(app.StartScoreMap.mock.calls.at(-1))[3];
        cells(3).forEach((cell, index) => handlers['gammonnet-scoremap:cell']({ tag, index, cell }));
        await Promise.resolve();
        expect(container.querySelectorAll('.cell.here')).toHaveLength(0);
        expect([...container.querySelectorAll('th[scope="row"]')].some((th) => th.textContent.includes('C'))).toBe(true);
    });
});
