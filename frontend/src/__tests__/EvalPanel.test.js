/**
 * The mounted Eval panel. The verdict CTRL-S stores beside the board is the engine's own output
 * for the board on screen (evalVerdictStore), never the panel's display shapes. The image copy
 * (C-X C-X) reads the panel's live evaluation through evalAnalysisStore, since analysisStore
 * describes another position in EVAL mode. The candidate list walks with the keyboard exactly as
 * the analysis panel does (doc/source/raccourcis.rst): keyboardService withholds j/k/arrows
 * app-wide while selectedMoveStore is set, so a panel that shows candidates must handle them
 * itself. A position already evaluated deeper shows that answer again without a search; the depth
 * selector re-runs the position, or only the selected plays, without touching the
 * configuration, and rows from several depths each name theirs.
 */
import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { get } from 'svelte/store';
import { statusBarModeStore } from '../stores/uiStore.js';
import { positionStore, emptyPosition } from '../stores/positionStore.js';
import { evalVerdictStore, evalAnalysisStore, selectedMoveStore } from '../stores/analysisStore.js';
import { evalCache } from '../services/evalCache.js';
import EvalPanel from '../components/EvalPanel.svelte';
import { analysisStrip } from '../services/clipboardService.js';
import { tick } from 'svelte';

const handlers = vi.hoisted(() => /** @type {Record<string, (e: any) => void>} */ ({}));
const QUICK = { engine: 'Grebe', level: 'Quick', candidates: 10 };
const SMART = { engine: 'Grebe', level: 'Smart', candidates: 10 };
const display = { settings: QUICK };
const evaluateInstantly = vi.fn();
const startEvaluationAtRest = vi.fn();
const startRerun = vi.fn();
const startPlaysEvaluationAtRest = vi.fn();
const saveDisplayPly = vi.fn();
const cancelEvaluationAtRest = vi.fn();

vi.mock('../../wailsjs/go/gui/App.js', () => ({
    EvaluateInstantly: (/** @type {any[]} */ ...a) => evaluateInstantly(...a),
    AnalysisEngines: vi.fn().mockResolvedValue([
        { name: 'Grebe', levels: [{ name: 'Quick' }, { name: 'Smart' }] },
        { name: 'Other', levels: [{ name: 'Quick' }] }
    ]),
    StartRefinedEvaluation: (/** @type {any[]} */ ...a) => startEvaluationAtRest(...a),
    StartEngineEvaluation: (/** @type {any[]} */ ...a) => startRerun(...a),
    StartEnginePlaysEvaluation: (/** @type {any[]} */ ...a) => startPlaysEvaluationAtRest(...a),
    CancelEvaluationAtRest: (/** @type {any[]} */ ...a) => cancelEvaluationAtRest(...a)
}));
vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetEpcChallenge: vi.fn().mockResolvedValue(false),
    SaveEpcChallenge: vi.fn().mockResolvedValue(undefined),
    GetDisplaySettings: () => Promise.resolve(display.settings),
    SaveDisplayEngine: (/** @type {any[]} */ ...a) => saveDisplayPly(...a),
    GetGammonNetCandidates: vi.fn().mockResolvedValue(10)
}));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({
    EventsOn: vi.fn((/** @type {string} */ name, /** @type {(e: any) => void} */ fn) => {
        handlers[name] = fn;
        return () => {};
    }),
    BrowserOpenURL: vi.fn()
}));

beforeEach(() => {
    evaluateInstantly.mockReset();
    startEvaluationAtRest.mockReset().mockResolvedValue(undefined);
    startRerun.mockReset().mockResolvedValue(undefined);
    startPlaysEvaluationAtRest.mockReset().mockResolvedValue(undefined);
    saveDisplayPly.mockReset();
    cancelEvaluationAtRest.mockReset().mockResolvedValue(undefined);
    display.settings = QUICK;
});

describe('EvalPanel — verdict', () => {
    const move = { index: 0, move: '13/7 8/5', analysisDepth: 'Quick', equity: 0.12 };
    const cube = { analysisDepth: 'Quick', cubefulNoDoubleEquity: 0.8, cubefulDoubleTakeEquity: 1.1, cubefulDoublePassEquity: 1.0 };

    describe('EvalPanel exposes its verdict for CTRL-S', () => {
        beforeEach(() => {
            // Each test evaluates the same board afresh: none inherits another's answer.
            evalCache.clear();
            vi.useFakeTimers();
            statusBarModeStore.set('EVAL');
        });

        afterEach(() => {
            cleanup();
            vi.runOnlyPendingTimers();
            vi.useRealTimers();
            statusBarModeStore.set('NORMAL');
        });

        test('dice set: the moves, tagged with the board they describe', async () => {
            evaluateInstantly.mockResolvedValue({ moves: [move] });
            positionStore.set({ ...emptyPosition(), dice: [3, 3] });
            render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);

            const verdict = must(get(evalVerdictStore));
            expect(verdict.signature).toBe(JSON.stringify(get(positionStore)));
            expect(verdict.analysis).toEqual({ analysisType: 'CheckerMove', checkerAnalysis: { moves: [move] } });
            expect(verdict.metId).toBe(0);
        });

        test('no dice: the cube record as the engine gave it, without the panel facts', async () => {
            evaluateInstantly.mockResolvedValue({ cube, cubeVerdict: 'double_take', preRoll: { playerWinChance: 0.7 } });
            positionStore.set({ ...emptyPosition(), dice: [0, 0] });
            render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);

            expect(must(get(evalVerdictStore)).analysis).toEqual({ analysisType: 'DoublingCube', doublingCubeAnalysis: cube });
        });

        test('a declined position and a left panel leave nothing to store', async () => {
            evaluateInstantly.mockResolvedValue({ refused: true });
            positionStore.set({ ...emptyPosition(), dice: [0, 0] });
            render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);
            expect(get(evalVerdictStore)).toBeNull();

            evaluateInstantly.mockResolvedValue({ moves: [move] });
            positionStore.set({ ...emptyPosition(), dice: [3, 3] });
            await vi.advanceTimersByTimeAsync(0);
            expect(get(evalVerdictStore)).not.toBeNull();
            statusBarModeStore.set('NORMAL');
            await vi.advanceTimersByTimeAsync(0);
            expect(get(evalVerdictStore)).toBeNull();
        });

        test('the metId of the result travels with the verdict', async () => {
            evaluateInstantly.mockResolvedValue({ moves: [move], metId: 5 });
            positionStore.set({ ...emptyPosition(), dice: [3, 3] });
            render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);

            expect(must(get(evalVerdictStore)).metId).toBe(5);
        });

        test('a late "done" from a search a newer gesture superseded is dropped', async () => {
            // The instant answer is not the level asked: it shows, and is not kept.
            const zero = { ...move, analysisDepth: 'Instant' };
            const stale = { ...zero, move: '24/18 13/10' };
            const fresh = { ...zero, move: '8/2 6/3' };
            evaluateInstantly.mockResolvedValue({ moves: [zero] });
            positionStore.set({ ...emptyPosition(), dice: [3, 3] });
            render(EvalPanel);
            await vi.advanceTimersByTimeAsync(600); // the at-rest search of board A starts
            expect(startEvaluationAtRest).toHaveBeenCalled();
            const staleTag = must(startEvaluationAtRest.mock.calls.at(-1))[2];

            evaluateInstantly.mockResolvedValue({ moves: [fresh] });
            positionStore.set({ ...emptyPosition(), dice: [6, 5] }); // board B
            await vi.advanceTimersByTimeAsync(0);
            const boardB = JSON.stringify(get(positionStore));

            handlers['gammonnet-eval:done']({ moves: [stale], tag: staleTag });
            await vi.advanceTimersByTimeAsync(0);

            expect(must(get(evalAnalysisStore)).checkerAnalysis.moves).toEqual([fresh]);
            expect(get(evalVerdictStore)).toBeNull();

            await vi.advanceTimersByTimeAsync(600); // board B's own at-rest search
            const freshTag = must(startEvaluationAtRest.mock.calls.at(-1))[2];
            expect(freshTag).not.toBe(staleTag);
            handlers['gammonnet-eval:step']({ moves: [fresh], provisional: true, tag: freshTag });
            await vi.advanceTimersByTimeAsync(0);
            expect(get(evalVerdictStore)).toBeNull();
            const deeper = { ...fresh, analysisDepth: 'Quick' };
            handlers['gammonnet-eval:done']({ moves: [deeper], tag: freshTag });
            await vi.advanceTimersByTimeAsync(0);

            const verdict = must(get(evalVerdictStore));
            expect(verdict.signature).toBe(boardB);
            expect(verdict.analysis.checkerAnalysis?.moves).toEqual([deeper]);
        });
    });
});

describe('EvalPanel — image copy', () => {
    const move = { index: 0, move: '13/7 8/5', analysisDepth: 'Instant', equity: 0.12, playerWinChance: 55, opponentWinChance: 45 };
    const cube = {
        analysisDepth: 'Instant',
        playerWinChances: 70,
        playerGammonChances: 20,
        playerBackgammonChances: 1,
        opponentWinChances: 30,
        opponentGammonChances: 5,
        opponentBackgammonChances: 0,
        cubefulNoDoubleEquity: 0.8,
        cubefulDoubleTakeEquity: 1.1,
        cubefulDoublePassEquity: 1.0
    };

    describe('EvalPanel hands its evaluation to the image copy', () => {
        beforeEach(() => {
            vi.useFakeTimers();
            statusBarModeStore.set('EVAL');
        });

        afterEach(() => {
            cleanup();
            vi.runOnlyPendingTimers();
            vi.useRealTimers();
            statusBarModeStore.set('NORMAL');
        });

        test('checker decision: the candidate moves', async () => {
            evaluateInstantly.mockResolvedValue({ moves: [move] });
            positionStore.set({ ...emptyPosition(), dice: [3, 3] });
            render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);

            const analysis = get(evalAnalysisStore);
            expect(must(analysis).analysisType).toBe('CheckerMove');
            expect(must(analysis).checkerAnalysis.moves).toEqual([move]);
            expect(analysisStrip(analysis)).toEqual({ kind: 'checker', rows: 2 });
        });

        test('cube decision: the record and the panel decision', async () => {
            evaluateInstantly.mockResolvedValue({ cube, cubeVerdict: 'double_take' });
            positionStore.set({ ...emptyPosition(), dice: [0, 0] });
            render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);

            const analysis = get(evalAnalysisStore);
            expect(must(analysis).analysisType).toBe('DoublingCube');
            expect(must(analysis).doublingCubeAnalysis.playerWinChances).toBe(70);
            expect(must(analysis).decision.state).not.toBe('pending');
            expect(analysisStrip(analysis)).toEqual({ kind: 'cube', rows: 6 });
        });

        test('leaving the panel withdraws the evaluation', async () => {
            evaluateInstantly.mockResolvedValue({ moves: [move] });
            positionStore.set({ ...emptyPosition(), dice: [3, 3] });
            render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);
            statusBarModeStore.set('NORMAL');
            await vi.advanceTimersByTimeAsync(0);

            expect(get(evalAnalysisStore)).toBeNull();
        });
    });
});

describe('EvalPanel — move navigation', () => {
    const MOVES = [
        { move: '8/5 6/5', equity: 0.1, equityError: 0 },
        { move: '24/21 13/11', equity: 0.05, equityError: -0.05 },
        { move: '13/10 13/11', equity: 0.0, equityError: -0.1 }
    ];

    beforeEach(() => evaluateInstantly.mockResolvedValue({ moves: MOVES, preRoll: null }));

    async function mountWithMoves() {
        const { container } = render(EvalPanel);
        // Let the 0-ply round trip land; the 2-ply escalation stays pending.
        await vi.advanceTimersByTimeAsync(0);
        const panel = container.querySelector('.eval-panel');
        const rows = [...container.querySelectorAll('tbody tr')];
        return { panel, rows };
    }

    describe('EvalPanel candidate-list keyboard navigation', () => {
        beforeEach(() => {
            vi.useFakeTimers();
            statusBarModeStore.set('EVAL');
            positionStore.set(emptyPosition()); // dice [3, 1]: the moves list is shown
            selectedMoveStore.set(null);
        });

        afterEach(() => {
            vi.runOnlyPendingTimers();
            vi.useRealTimers();
            statusBarModeStore.set('NORMAL');
            selectedMoveStore.set(null);
        });

        test('the row before the roll reads in percent, as the move rows below it', async () => {
            // A board of its own: the evaluation is cached by position.
            positionStore.set({ ...emptyPosition(), dice: [4, 2] });
            evaluateInstantly.mockResolvedValue({ moves: MOVES, preRoll: { cubelessEquity: 0.05, playerWinChance: 0.5605, playerGammonChance: 0.1649 } });
            const { container } = render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);
            const row = must(container.querySelector('.baseline-row'));
            expect([...row.querySelectorAll('td')].map((c) => c.textContent)).toEqual(expect.arrayContaining(['56.05', '16.49']));
        });

        test('CTRL-HAUT / CTRL-BAS belong to the board: the selection stays put', async () => {
            const { panel, rows } = await mountWithMoves();
            await fireEvent.click(rows[1]);

            await fireEvent.keyDown(must(panel), { key: 'ArrowDown', ctrlKey: true });
            await fireEvent.keyDown(must(panel), { key: 'ArrowUp', ctrlKey: true });

            expect(get(selectedMoveStore)).toBe(MOVES[1].move);
        });

        test('j/ArrowDown and k/ArrowUp walk the ranking once a move is selected', async () => {
            const { panel, rows } = await mountWithMoves();
            expect(rows).toHaveLength(MOVES.length);

            await fireEvent.click(rows[0]);
            expect(get(selectedMoveStore)).toBe(MOVES[0].move);

            await fireEvent.keyDown(must(panel), { key: 'j' });
            expect(get(selectedMoveStore)).toBe(MOVES[1].move);

            await fireEvent.keyDown(must(panel), { key: 'ArrowDown' });
            expect(get(selectedMoveStore)).toBe(MOVES[2].move);

            // The ends of the list hold.
            await fireEvent.keyDown(must(panel), { key: 'ArrowDown' });
            expect(get(selectedMoveStore)).toBe(MOVES[2].move);

            await fireEvent.keyDown(must(panel), { key: 'k' });
            expect(get(selectedMoveStore)).toBe(MOVES[1].move);

            await fireEvent.keyDown(must(panel), { key: 'ArrowUp' });
            expect(get(selectedMoveStore)).toBe(MOVES[0].move);

            await fireEvent.keyDown(must(panel), { key: 'ArrowUp' });
            expect(get(selectedMoveStore)).toBe(MOVES[0].move);
        });

        test('Escape drops the selection, and nothing moves without one', async () => {
            const { panel, rows } = await mountWithMoves();

            await fireEvent.keyDown(must(panel), { key: 'j' });
            expect(get(selectedMoveStore)).toBeNull();

            await fireEvent.click(rows[1]);
            await fireEvent.keyDown(must(panel), { key: 'Escape' });
            expect(get(selectedMoveStore)).toBeNull();
        });

        test('clicking a row gives the panel the keyboard', async () => {
            const { panel, rows } = await mountWithMoves();

            await fireEvent.click(rows[0]);
            expect(document.activeElement).toBe(panel);
        });
    });
});

describe('EvalPanel — depth and cache', () => {
    const at = (/** @type {string} */ depth, /** @type {[string, number][]} */ rows) => rows.map(([move, equity]) => ({ move, equity, analysisDepth: depth, analysisEngine: 'Grebe 1' }));

    const ZERO = at('Instant', [
        ['8/5 6/5', 0.2],
        ['24/21 13/11', 0.1],
        ['13/10 13/11', 0.0]
    ]);
    const ONE = at('Quick', [
        ['8/5 6/5', 0.15],
        ['24/21 13/11', 0.12],
        ['13/10 13/11', 0.01]
    ]);

    /** Answers the search the last Start* call started. @param {any} result @param {any} start */
    async function answer(result, start) {
        const tag = must(start.mock.calls.at(-1)).at(-1);
        handlers['gammonnet-eval:done']({ metId: 0, ...result, tag });
        await tick();
    }

    /** @param {HTMLElement} container */
    const rowMoves = (container) => [...container.querySelectorAll('tr[data-move]')].map((r) => r.getAttribute('data-move'));

    describe('EvalPanel depth, cache and targeted re-run', () => {
        beforeEach(() => {
            vi.useFakeTimers();
            evalCache.clear();
            evaluateInstantly.mockReset().mockResolvedValue({ moves: ZERO, metId: 0 });
            startEvaluationAtRest.mockClear();
            startPlaysEvaluationAtRest.mockClear();
            saveDisplayPly.mockClear();
            statusBarModeStore.set('EVAL');
            positionStore.set(emptyPosition());
            selectedMoveStore.set(null);
        });

        afterEach(() => {
            vi.runOnlyPendingTimers();
            vi.useRealTimers();
            statusBarModeStore.set('NORMAL');
            selectedMoveStore.set(null);
        });

        async function mountAtRest() {
            const view = render(EvalPanel);
            await vi.advanceTimersByTimeAsync(500);
            expect(startEvaluationAtRest).toHaveBeenCalledTimes(1);
            await answer({ moves: ONE }, startEvaluationAtRest);
            return view;
        }

        test('a roll with no legal play says so, without the rows of the roll before', async () => {
            const { container } = await mountAtRest();
            evaluateInstantly.mockResolvedValue({ metId: 0 });
            positionStore.update((p) => ({ ...p, dice: [6, 5] }));
            await vi.advanceTimersByTimeAsync(500);
            const preRoll = { playerWinChance: 0.5, playerGammonChance: 0, playerBackgammonChance: 0, opponentWinChance: 0.5, opponentGammonChance: 0, opponentBackgammonChance: 0, cubelessEquity: 0 };
            await answer({ preRoll }, startEvaluationAtRest);

            expect(rowMoves(container)).toEqual([]);
            expect(container.querySelector('.eval-placeholder')?.textContent).toBe('No legal move for this roll.');
        });

        test('coming back to a position shows its deeper answer, without a search', async () => {
            const { container } = await mountAtRest();
            positionStore.update((p) => ({ ...p, dice: [6, 5] }));
            await vi.advanceTimersByTimeAsync(500);
            expect(startEvaluationAtRest).toHaveBeenCalledTimes(2);

            positionStore.update((p) => ({ ...p, dice: [3, 1] }));
            await vi.advanceTimersByTimeAsync(500);
            expect(startEvaluationAtRest).toHaveBeenCalledTimes(2);
            expect(container.textContent).toContain('Grebe 1-ply (Quick)');
            expect(container.textContent).toContain('0.150');
        });

        test('the depth selector re-runs the position at its depth, leaves the configuration, and shows each change', async () => {
            const { container } = await mountAtRest();
            const select = /** @type {HTMLSelectElement} */ (must(container.querySelector('[data-testid="eval-depth"]')));
            expect(select.value).toBe('Grebe|Quick');

            await fireEvent.change(select, { target: { value: 'Grebe|Smart' } });
            await vi.advanceTimersByTimeAsync(0);
            expect(startRerun).toHaveBeenCalledTimes(1);
            expect(startRerun.mock.calls[0][1]).toEqual(SMART);
            expect(saveDisplayPly).not.toHaveBeenCalled();

            await answer(
                {
                    moves: at('Smart', [
                        ['24/21 13/11', 0.14],
                        ['8/5 6/5', 0.13],
                        ['13/10 13/11', 0.0]
                    ])
                },
                startRerun
            );
            expect(rowMoves(container)[0]).toBe('24/21 13/11');
            const deltas = [...container.querySelectorAll('[data-testid="row-delta"]')].map((c) => c.textContent);
            expect(deltas).toEqual(['+0.020', '−0.020', '−0.010']);
            expect(select.value).toBe('Grebe|Smart');

            // A new position goes back to the configured depth.
            positionStore.update((p) => ({ ...p, dice: [6, 5] }));
            await tick();
            expect(select.value).toBe('Grebe|Quick');
            expect(container.querySelector('[data-testid="row-delta"]')).toBeNull();
        });

        test('with plays selected, only those are re-run; the others keep their rows and depths', async () => {
            const { container } = await mountAtRest();
            const rows = container.querySelectorAll('tr[data-move]');
            await fireEvent.click(rows[1], { ctrlKey: true });
            await fireEvent.click(rows[2], { ctrlKey: true });
            const rerun = must(container.querySelector('[data-testid="eval-rerun"]'));
            expect(rerun.textContent).toContain('2');

            const select = /** @type {HTMLSelectElement} */ (must(container.querySelector('[data-testid="eval-depth"]')));
            await fireEvent.change(select, { target: { value: 'Grebe|Smart' } });
            await vi.advanceTimersByTimeAsync(0);
            expect(startEvaluationAtRest).toHaveBeenCalledTimes(1);
            expect(startPlaysEvaluationAtRest).toHaveBeenCalledTimes(1);
            const [, { level }, plays] = startPlaysEvaluationAtRest.mock.calls[0];
            expect(level).toBe('Smart');
            expect(plays).toEqual(['24/21 13/11', '13/10 13/11']);

            await answer(
                {
                    partial: true,
                    moves: at('Smart', [
                        ['24/21 13/11', 0.18],
                        ['13/10 13/11', 0.02]
                    ])
                },
                startPlaysEvaluationAtRest
            );
            expect(rowMoves(container)).toEqual(['24/21 13/11', '8/5 6/5', '13/10 13/11']);
            const depths = [...container.querySelectorAll('[data-testid="row-depth"]')].map((c) => c.textContent);
            expect(depths).toEqual(['2-ply', '1-ply', '2-ply']);
            const deltas = [...container.querySelectorAll('[data-testid="row-delta"]')].map((c) => c.textContent);
            expect(deltas).toEqual(['+0.060', '', '+0.010']);
            expect(container.textContent).toContain('1–2-ply');
        });

        test('the instant answer shows under its own level until the one asked replaces it', async () => {
            const { container } = render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);
            const badge = () => must(container.querySelector('.badge-evaluated'));
            expect(badge().textContent).toBe('Grebe 0-ply (Instant)');
            expect(badge().getAttribute('title')).toBe('→ Grebe 1-ply (Quick)');
            expect(badge().classList).toContain('provisional');
            await vi.advanceTimersByTimeAsync(500);
            expect(startEvaluationAtRest.mock.calls[0][1]).toEqual(QUICK);
            await answer({ moves: ONE }, startEvaluationAtRest);
            expect(badge().textContent).toBe('Grebe 1-ply (Quick)');
            expect(badge().classList).not.toContain('provisional');
        });

        test('a play selected while the answer is provisional re-runs the whole position, so that none is saved as final', async () => {
            const { container } = render(EvalPanel);
            const button = must(container.querySelector('[data-testid="eval-rerun"]'));
            const badge = () => must(container.querySelector('.badge-evaluated'));
            await vi.advanceTimersByTimeAsync(500);

            // Before the search has answered.
            await fireEvent.click(container.querySelectorAll('tr[data-move]')[1]);
            expect(button.querySelector('.rerun-count')).toBeNull();
            await fireEvent.click(button);
            await vi.advanceTimersByTimeAsync(0);
            expect(startRerun).toHaveBeenCalledTimes(1);

            // Then stopped, the instant rows still on screen: nothing is on its way any more.
            expect(badge().classList).toContain('provisional');
            await fireEvent.click(button);
            expect(badge().textContent).toBe('Grebe 0-ply (Instant)');
            expect(badge().classList).not.toContain('provisional');
            expect(badge().getAttribute('title')).not.toContain('→');
            expect(get(evalVerdictStore)).toBeNull();

            await fireEvent.click(container.querySelectorAll('tr[data-move]')[2]);
            await fireEvent.click(button);
            await vi.advanceTimersByTimeAsync(0);
            expect(startRerun).toHaveBeenCalledTimes(2);
            expect(startPlaysEvaluationAtRest).not.toHaveBeenCalled();
            await answer({ moves: ONE }, startRerun);
            const saved = must(must(get(evalVerdictStore)).analysis.checkerAnalysis).moves;
            expect(new Set(saved.map((/** @type {any} */ m) => m.analysisDepth))).toEqual(new Set(['Quick']));
        });

        test('a score valued with the built-in table in the place of the library one says so', async () => {
            const { container } = await mountAtRest();
            expect(container.querySelector('[data-testid="built-in-table"]')).toBeNull();
            evaluateInstantly.mockResolvedValue({ moves: ZERO, builtInMet: true });
            positionStore.update((p) => ({ ...p, dice: [6, 5] }));
            await vi.advanceTimersByTimeAsync(0);
            expect(container.querySelector('[data-testid="built-in-table"]')).not.toBeNull();
        });

        test('selected plays of one engine are not re-run alone by another', async () => {
            const { container } = await mountAtRest();
            await fireEvent.click(container.querySelectorAll('tr[data-move]')[1], { ctrlKey: true });
            const select = /** @type {HTMLSelectElement} */ (must(container.querySelector('[data-testid="eval-depth"]')));
            await fireEvent.change(select, { target: { value: 'Other|Quick' } });
            await vi.advanceTimersByTimeAsync(0);
            expect(startPlaysEvaluationAtRest).not.toHaveBeenCalled();
            expect(startRerun).toHaveBeenCalledTimes(1);
        });

        test('a re-run in flight is stopped by its button or Escape, the rows on screen staying', async () => {
            const { container } = await mountAtRest();
            const select = must(container.querySelector('[data-testid="eval-depth"]'));
            expect(select.textContent).toContain('2-ply (Smart)');
            const button = must(container.querySelector('[data-testid="eval-rerun"]'));
            const escape = () => fireEvent.keyDown(must(document.activeElement), { key: 'Escape' });
            for (const stop of [() => fireEvent.click(button), escape]) {
                /** @type {HTMLElement} */ (document.activeElement)?.blur();
                await fireEvent.change(select, { target: { value: 'Grebe|Smart' } });
                await vi.advanceTimersByTimeAsync(0);
                expect(button.classList).toContain('running');
                cancelEvaluationAtRest.mockClear();
                await stop();
                expect(cancelEvaluationAtRest).toHaveBeenCalledTimes(1);
                expect(button.classList).not.toContain('running');
                await answer({ moves: at('Smart', [['24/21 13/11', 0.16]]) }, startRerun); // too late
                expect(rowMoves(container)[0]).toBe('8/5 6/5');
            }
        });

        test('a re-run is found again by the search at rest', async () => {
            await mountAtRest();
            const select = /** @type {HTMLSelectElement} */ (must(document.querySelector('[data-testid="eval-depth"]')));
            await fireEvent.change(select, { target: { value: 'Grebe|Smart' } });
            await vi.advanceTimersByTimeAsync(0);
            await answer({ moves: at('Smart', [['24/21 13/11', 0.16]]) }, startRerun);

            display.settings = SMART;
            for (const dice of [
                [6, 5],
                [3, 1]
            ]) {
                positionStore.update((p) => ({ ...p, dice }));
                await vi.advanceTimersByTimeAsync(500);
            }
            expect(startEvaluationAtRest).toHaveBeenCalledTimes(2); // the 6-5, not the 3-1 again
        });

        test('the selector names the configured engine before any search', async () => {
            display.settings = SMART;
            const { container } = render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);
            expect(/** @type {HTMLSelectElement} */ (must(container.querySelector('[data-testid="eval-depth"]'))).value).toBe('Grebe|Smart');
            expect(startEvaluationAtRest).not.toHaveBeenCalled();
        });

        test('what the engine declines is said by name', async () => {
            positionStore.update((p) => ({ ...p, dice: [0, 0] }));
            const { container } = render(EvalPanel);
            await vi.advanceTimersByTimeAsync(500);
            await answer({ refused: true, refusalReason: 'range' }, startEvaluationAtRest);
            expect(container.textContent).toContain('Grebe: match all but decided');
        });

        test('the board reset icons stay beside the depth selector', async () => {
            const { container } = await mountAtRest();
            expect(container.querySelector('[data-testid="eval-start-position"]')).not.toBeNull();
            expect(container.querySelector('[data-testid="eval-clear-board"]')).not.toBeNull();
            expect(container.querySelector('[data-testid="eval-depth"]')).not.toBeNull();
        });
    });
});
