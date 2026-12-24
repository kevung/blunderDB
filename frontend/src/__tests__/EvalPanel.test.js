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
import { evalCache, evalCacheKey } from '../services/evalCache.js';
import EvalPanel from '../components/EvalPanel.svelte';
import { analysisStrip } from '../services/clipboardService.js';
import { tick } from 'svelte';

const handlers = vi.hoisted(() => /** @type {Record<string, (e: any) => void>} */ ({}));
const GAMMONNET = { engine: 'gammonNet', level: '2-ply', pruneK: 12, candidates: 10 };
const GREBE = { engine: 'Grebe', level: 'Quick', pruneK: 0, candidates: 10 };
const display = { settings: GAMMONNET };
const evaluatePositionImmediate = vi.fn();
const startEvaluationAtRest = vi.fn();
const startPlaysEvaluationAtRest = vi.fn();
const saveDisplayPly = vi.fn();
const cancelEvaluationAtRest = vi.fn();

vi.mock('../../wailsjs/go/gui/App.js', () => ({
    EvaluatePositionImmediate: (/** @type {any[]} */ ...a) => evaluatePositionImmediate(...a),
    AnalysisEngines: vi.fn().mockResolvedValue([
        { name: 'gammonNet', levels: [0, 1, 2, 3, 4].map((n) => ({ name: `${n}-ply` })) },
        { name: 'Grebe', levels: [{ name: 'Quick' }, { name: 'Smart' }] }
    ]),
    StartEngineEvaluation: (/** @type {any[]} */ ...a) => startEvaluationAtRest(...a),
    StartEnginePlaysEvaluation: (/** @type {any[]} */ ...a) => startPlaysEvaluationAtRest(...a),
    CancelEvaluationAtRest: (/** @type {any[]} */ ...a) => cancelEvaluationAtRest(...a)
}));
vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetEpcChallenge: vi.fn().mockResolvedValue(false),
    SaveEpcChallenge: vi.fn().mockResolvedValue(undefined),
    GetDisplaySettings: () => Promise.resolve(display.settings),
    SaveDisplayEngine: (/** @type {any[]} */ ...a) => saveDisplayPly(...a),
    GetGammonNetPruneK: vi.fn().mockResolvedValue(12),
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
    evaluatePositionImmediate.mockReset();
    startEvaluationAtRest.mockReset().mockResolvedValue(undefined);
    startPlaysEvaluationAtRest.mockReset().mockResolvedValue(undefined);
    saveDisplayPly.mockReset();
    cancelEvaluationAtRest.mockReset().mockResolvedValue(undefined);
    display.settings = GAMMONNET;
});

describe('EvalPanel — verdict', () => {
    const move = { index: 0, move: '13/7 8/5', analysisDepth: '2-ply', equity: 0.12 };
    const cube = { analysisDepth: '2-ply', cubefulNoDoubleEquity: 0.8, cubefulDoubleTakeEquity: 1.1, cubefulDoublePassEquity: 1.0 };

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
            evaluatePositionImmediate.mockResolvedValue({ moves: [move] });
            positionStore.set({ ...emptyPosition(), dice: [3, 3] });
            render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);

            const verdict = must(get(evalVerdictStore));
            expect(verdict.signature).toBe(JSON.stringify(get(positionStore)));
            expect(verdict.analysis).toEqual({ analysisType: 'CheckerMove', checkerAnalysis: { moves: [move] } });
            expect(verdict.metId).toBe(0);
        });

        test('no dice: the cube record as the engine gave it, without the panel facts', async () => {
            evaluatePositionImmediate.mockResolvedValue({ cube, cubeVerdict: 'double_take', preRoll: { playerWinChance: 0.7 } });
            positionStore.set({ ...emptyPosition(), dice: [0, 0] });
            render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);

            expect(must(get(evalVerdictStore)).analysis).toEqual({ analysisType: 'DoublingCube', doublingCubeAnalysis: cube });
        });

        test('a declined position and a left panel leave nothing to store', async () => {
            evaluatePositionImmediate.mockResolvedValue({ refused: true });
            positionStore.set({ ...emptyPosition(), dice: [0, 0] });
            render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);
            expect(get(evalVerdictStore)).toBeNull();

            evaluatePositionImmediate.mockResolvedValue({ moves: [move] });
            positionStore.set({ ...emptyPosition(), dice: [3, 3] });
            await vi.advanceTimersByTimeAsync(0);
            expect(get(evalVerdictStore)).not.toBeNull();
            statusBarModeStore.set('NORMAL');
            await vi.advanceTimersByTimeAsync(0);
            expect(get(evalVerdictStore)).toBeNull();
        });

        test('the metId of the result travels with the verdict', async () => {
            evaluatePositionImmediate.mockResolvedValue({ moves: [move], metId: 5 });
            positionStore.set({ ...emptyPosition(), dice: [3, 3] });
            render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);

            expect(must(get(evalVerdictStore)).metId).toBe(5);
        });

        test('a late "done" from a search a newer gesture superseded is dropped', async () => {
            // The immediate tier answers at 0-ply: a deeper answer would already stand in the cache.
            const zero = { ...move, analysisDepth: '0-ply' };
            const stale = { ...zero, move: '24/18 13/10' };
            const fresh = { ...zero, move: '8/2 6/3' };
            evaluatePositionImmediate.mockResolvedValue({ moves: [zero] });
            positionStore.set({ ...emptyPosition(), dice: [3, 3] });
            render(EvalPanel);
            await vi.advanceTimersByTimeAsync(600); // the at-rest search of board A starts
            expect(startEvaluationAtRest).toHaveBeenCalled();
            const staleTag = must(startEvaluationAtRest.mock.calls.at(-1))[2];

            evaluatePositionImmediate.mockResolvedValue({ moves: [fresh] });
            positionStore.set({ ...emptyPosition(), dice: [6, 5] }); // board B
            await vi.advanceTimersByTimeAsync(0);
            const boardB = JSON.stringify(get(positionStore));

            handlers['gammonnet-eval:done']({ moves: [stale], tag: staleTag });
            await vi.advanceTimersByTimeAsync(0);

            let verdict = must(get(evalVerdictStore));
            expect(verdict.signature).toBe(boardB);
            expect(verdict.analysis.checkerAnalysis?.moves).toEqual([fresh]);

            await vi.advanceTimersByTimeAsync(600); // board B's own at-rest search
            const freshTag = must(startEvaluationAtRest.mock.calls.at(-1))[2];
            expect(freshTag).not.toBe(staleTag);
            const deeper = { ...fresh, analysisDepth: '3-ply' };
            handlers['gammonnet-eval:done']({ moves: [deeper], tag: freshTag });
            await vi.advanceTimersByTimeAsync(0);

            verdict = must(get(evalVerdictStore));
            expect(verdict.signature).toBe(boardB);
            expect(verdict.analysis.checkerAnalysis?.moves).toEqual([deeper]);
        });
    });
});

describe('EvalPanel — image copy', () => {
    const move = { index: 0, move: '13/7 8/5', analysisDepth: '0-ply', equity: 0.12, playerWinChance: 55, opponentWinChance: 45 };
    const cube = {
        analysisDepth: '0-ply',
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
            evaluatePositionImmediate.mockResolvedValue({ moves: [move] });
            positionStore.set({ ...emptyPosition(), dice: [3, 3] });
            render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);

            const analysis = get(evalAnalysisStore);
            expect(must(analysis).analysisType).toBe('CheckerMove');
            expect(must(analysis).checkerAnalysis.moves).toEqual([move]);
            expect(analysisStrip(analysis)).toEqual({ kind: 'checker', rows: 2 });
        });

        test('cube decision: the record and the panel decision', async () => {
            evaluatePositionImmediate.mockResolvedValue({ cube, cubeVerdict: 'double_take' });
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
            evaluatePositionImmediate.mockResolvedValue({ moves: [move] });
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

    beforeEach(() => evaluatePositionImmediate.mockResolvedValue({ moves: MOVES, preRoll: null }));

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
    const at = (/** @type {string} */ depth, /** @type {[string, number][]} */ rows) => rows.map(([move, equity]) => ({ move, equity, analysisDepth: depth }));

    const ZERO = at('0-ply', [
        ['8/5 6/5', 0.2],
        ['24/21 13/11', 0.1],
        ['13/10 13/11', 0.0]
    ]);
    const TWO = at('2-ply', [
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
            evaluatePositionImmediate.mockReset().mockResolvedValue({ moves: ZERO, metId: 0 });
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
            await answer({ moves: TWO }, startEvaluationAtRest);
            return view;
        }

        test('coming back to a position shows its deeper answer, without a search', async () => {
            const { container } = await mountAtRest();
            positionStore.update((p) => ({ ...p, dice: [6, 5] }));
            await vi.advanceTimersByTimeAsync(500);
            expect(startEvaluationAtRest).toHaveBeenCalledTimes(2);

            positionStore.update((p) => ({ ...p, dice: [3, 1] }));
            await vi.advanceTimersByTimeAsync(500);
            expect(startEvaluationAtRest).toHaveBeenCalledTimes(2);
            expect(container.textContent).toContain('2-ply');
            expect(container.textContent).toContain('0.150');
        });

        test('the depth selector re-runs the position at its depth, leaves the configuration, and shows each change', async () => {
            const { container } = await mountAtRest();
            const select = /** @type {HTMLSelectElement} */ (must(container.querySelector('[data-testid="eval-depth"]')));
            expect(select.value).toBe('gammonNet|2-ply');

            await fireEvent.change(select, { target: { value: 'gammonNet|3-ply' } });
            await vi.advanceTimersByTimeAsync(0);
            expect(startEvaluationAtRest).toHaveBeenCalledTimes(2);
            expect(startEvaluationAtRest.mock.calls[1][1]).toEqual({ engine: 'gammonNet', level: '3-ply', pruneK: 12, candidates: 10 });
            expect(saveDisplayPly).not.toHaveBeenCalled();

            await answer(
                {
                    moves: at('3-ply', [
                        ['24/21 13/11', 0.14],
                        ['8/5 6/5', 0.13],
                        ['13/10 13/11', 0.0]
                    ])
                },
                startEvaluationAtRest
            );
            expect(rowMoves(container)[0]).toBe('24/21 13/11');
            const deltas = [...container.querySelectorAll('[data-testid="row-delta"]')].map((c) => c.textContent);
            expect(deltas).toEqual(['+0.020', '−0.020', '−0.010']);
            expect(select.value).toBe('gammonNet|3-ply');

            // A new position goes back to the configured depth.
            positionStore.update((p) => ({ ...p, dice: [6, 5] }));
            await tick();
            expect(select.value).toBe('gammonNet|2-ply');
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
            await fireEvent.change(select, { target: { value: 'gammonNet|4-ply' } });
            await vi.advanceTimersByTimeAsync(0);
            expect(startEvaluationAtRest).toHaveBeenCalledTimes(1);
            expect(startPlaysEvaluationAtRest).toHaveBeenCalledTimes(1);
            const [, { level }, plays] = startPlaysEvaluationAtRest.mock.calls[0];
            expect(level).toBe('4-ply');
            expect(plays).toEqual(['24/21 13/11', '13/10 13/11']);

            await answer(
                {
                    partial: true,
                    moves: at('4-ply', [
                        ['24/21 13/11', 0.18],
                        ['13/10 13/11', 0.02]
                    ])
                },
                startPlaysEvaluationAtRest
            );
            expect(rowMoves(container)).toEqual(['24/21 13/11', '8/5 6/5', '13/10 13/11']);
            const depths = [...container.querySelectorAll('[data-testid="row-depth"]')].map((c) => c.textContent);
            expect(depths).toEqual(['4-ply', '2-ply', '4-ply']);
            const deltas = [...container.querySelectorAll('[data-testid="row-delta"]')].map((c) => c.textContent);
            expect(deltas).toEqual(['+0.060', '', '+0.010']);
            expect(container.textContent).toContain('2–4-ply');
        });

        /** @param {[string, number][]} rows */
        const byGrebe = (rows) => at('Quick', rows).map((m) => ({ ...m, analysisEngine: 'Grebe 1' }));
        const QUICK = byGrebe([
            ['24/21 13/11', 0.16],
            ['8/5 6/5', 0.14]
        ]);

        test('with Grebe on display, gammonNet 0-ply answers the gesture and Grebe replaces it, under its name', async () => {
            display.settings = GREBE;
            const { container } = render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);
            const badge = () => container.querySelector('.badge-evaluated')?.textContent;
            expect(badge()).toBe('gammonNet 0-ply');
            await vi.advanceTimersByTimeAsync(500);
            expect(startEvaluationAtRest.mock.calls[0][1]).toEqual(GREBE);
            await answer({ moves: QUICK }, startEvaluationAtRest);
            expect(badge()).toBe('Grebe 1-ply');
            expect(rowMoves(container)).toEqual(['24/21 13/11', '8/5 6/5']);

            // Back on the position: Grebe's answer again, and no search.
            positionStore.update((p) => ({ ...p, dice: [6, 5] }));
            await vi.advanceTimersByTimeAsync(500);
            positionStore.update((p) => ({ ...p, dice: [3, 1] }));
            await vi.advanceTimersByTimeAsync(500);
            expect(startEvaluationAtRest).toHaveBeenCalledTimes(2);
            expect(badge()).toBe('Grebe 1-ply');
        });

        test('selected plays of one engine are not re-run alone by the other', async () => {
            const { container } = await mountAtRest();
            await fireEvent.click(container.querySelectorAll('tr[data-move]')[1], { ctrlKey: true });
            const select = /** @type {HTMLSelectElement} */ (must(container.querySelector('[data-testid="eval-depth"]')));
            await fireEvent.change(select, { target: { value: 'Grebe|Quick' } });
            await vi.advanceTimersByTimeAsync(0);
            expect(startPlaysEvaluationAtRest).not.toHaveBeenCalled();
            await answer({ moves: QUICK }, startEvaluationAtRest);
            expect(rowMoves(container)).toEqual(['24/21 13/11', '8/5 6/5']);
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
                await answer({ moves: QUICK }, startEvaluationAtRest); // too late
                expect(rowMoves(container)[0]).toBe('8/5 6/5');
            }
        });

        test('a re-run by Grebe is found again by the search at rest', async () => {
            await mountAtRest();
            const select = /** @type {HTMLSelectElement} */ (must(document.querySelector('[data-testid="eval-depth"]')));
            await fireEvent.change(select, { target: { value: 'Grebe|Quick' } });
            await vi.advanceTimersByTimeAsync(0);
            expect(startEvaluationAtRest.mock.calls[1][1]).toEqual(GREBE);
            await answer({ moves: QUICK }, startEvaluationAtRest);

            display.settings = GREBE;
            for (const dice of [
                [6, 5],
                [3, 1]
            ]) {
                positionStore.update((p) => ({ ...p, dice }));
                await vi.advanceTimersByTimeAsync(500);
            }
            expect(startEvaluationAtRest).toHaveBeenCalledTimes(3); // the 6-5 alone
        });

        test('the selector names the configured engine before any search', async () => {
            display.settings = GREBE;
            const { container } = render(EvalPanel);
            await vi.advanceTimersByTimeAsync(0);
            expect(/** @type {HTMLSelectElement} */ (must(container.querySelector('[data-testid="eval-depth"]'))).value).toBe('Grebe|Quick');
            expect(startEvaluationAtRest).not.toHaveBeenCalled();
        });

        test('what Grebe lacks is said by name', async () => {
            display.settings = GREBE;
            positionStore.update((p) => ({ ...p, dice: [0, 0] }));
            const { container } = render(EvalPanel);
            await vi.advanceTimersByTimeAsync(500);
            await answer({ refused: true, refusalReason: 'beaver' }, startEvaluationAtRest);
            expect(container.textContent).toContain('Grebe does not evaluate the beaver');
        });

        test('what gammonNet answers for the default engine shows and saves as its own', async () => {
            display.settings = /** @type {any} */ ({ ...GREBE, unchosen: true });
            const { container } = render(EvalPanel);
            await vi.advanceTimersByTimeAsync(500);
            expect(must(startEvaluationAtRest.mock.lastCall)[1]).toMatchObject({ engine: 'Grebe', unchosen: true });
            const move = { index: 0, move: '8/5 6/5', equity: 0.1, analysisEngine: 'gammonNet 1.0', analysisDepth: '2-ply' };
            await answer({ metId: 3, moves: [move] }, startEvaluationAtRest);
            expect(must(container.querySelector('.eval-engine-badge')).getAttribute('title')).toBe('gammonNet');
            expect(get(evalVerdictStore)).toMatchObject({ metId: 3, analysis: { checkerAnalysis: { moves: [{ analysisEngine: 'gammonNet 1.0' }] } } });
            expect(evalCache.get(evalCacheKey(get(positionStore), GREBE), 3)).toBeUndefined();
        });

        test('the board reset icons stay beside the depth selector', async () => {
            const { container } = await mountAtRest();
            expect(container.querySelector('[data-testid="eval-start-position"]')).not.toBeNull();
            expect(container.querySelector('[data-testid="eval-clear-board"]')).not.toBeNull();
            expect(container.querySelector('[data-testid="eval-depth"]')).not.toBeNull();
        });
    });
});
