/**
 * The mounted AnalysisPanel: the challenge mask, the rollout key, the time of the played decision,
 * and the focus it takes on mount. A match review switches to the panel only once the move's
 * analysis has loaded, so on a slow machine the mount lands after the user pressed Space: the
 * command line is already open and closes itself on blur, so the panel must not take its caret.
 */
import { describe, test, expect, vi, afterEach, beforeEach } from 'vitest';
import { render, cleanup, fireEvent, waitFor } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';
import { must } from './helpers/must.js';

const db = vi.hoisted(() => ({
    LoadAnalysis: vi.fn(() => Promise.resolve(null)),
    LoadRollouts: vi.fn(() => Promise.resolve([])),
    SaveAnalysis: vi.fn(),
    SavePosition: vi.fn()
}));
vi.mock('../../wailsjs/go/database/Database.js', () => db);

const roll = vi.hoisted(() => ({ toggleRollout: vi.fn() }));
vi.mock('../services/rolloutService.js', async (orig) => ({ ...(await orig()), toggleRollout: roll.toggleRollout }));

import { analysisStore, selectedMoveStore } from '../stores/analysisStore.js';
import { positionStore, emptyPosition, matchContextStore } from '../stores/positionStore.js';
import { trainingSessionStore } from '../stores/trainingTabStore.js';
import { analysisChallengeStore, analysisMaskStore, toggleAnalysisChallenge, revealAnalysis } from '../stores/analysisChallengeStore.js';
import { matchMoveOf } from './helpers/fixtures.js';
import { analysisOfferStore } from '../services/analysisLauncher.js';
import { databasePathStore } from '../stores/databaseStore.js';
import AnalysisPanel from '../components/AnalysisPanel.svelte';

/** @param {number} d1 @param {number} d2 */
const withDice = (d1, d2) => ({ ...emptyPosition(), id: 7, dice: [d1, d2] });

describe('AnalysisPanel — the challenge mask', () => {
    beforeEach(() => {
        positionStore.set(withDice(3, 1));
        analysisStore.set(
            /** @type {any} */ ({
                checkerAnalysis: {
                    moves: [
                        { move: '8/5 6/5', equity: 0.1 },
                        { move: '24/21 13/11', equity: -0.05 }
                    ]
                },
                analysisType: 'CheckerMove'
            })
        );
    });

    afterEach(() => {
        cleanup();
        analysisChallengeStore.set(false);
        trainingSessionStore.set(null);
    });

    test('off, the analysis shows', async () => {
        const { container } = render(AnalysisPanel);
        await tick();
        expect(container.querySelector('.answer-mask')).toBeNull();
        expect(container.textContent).toContain('8/5 6/5');
    });

    test('on, a grey zone covers the analysis until clicked', async () => {
        toggleAnalysisChallenge();
        const { container } = render(AnalysisPanel);
        await tick();
        const mask = /** @type {HTMLElement} */ (container.querySelector('button.answer-mask'));
        expect(mask).not.toBeNull();
        expect(container.textContent).not.toContain('8/5 6/5');
        await fireEvent.click(mask);
        expect(container.querySelector('.answer-mask')).toBeNull();
        expect(container.textContent).toContain('8/5 6/5');
    });

    test('the mask comes back on the next position, not on a repaint of the same one', async () => {
        toggleAnalysisChallenge();
        const { container } = render(AnalysisPanel);
        await tick();
        await fireEvent.click(/** @type {HTMLElement} */ (container.querySelector('button.answer-mask')));
        positionStore.set({ ...get(positionStore) });
        await tick();
        expect(container.querySelector('.answer-mask')).toBeNull();
        positionStore.set(withDice(6, 5));
        await tick();
        expect(container.querySelector('button.answer-mask')).not.toBeNull();
    });

    test('a position left then come back to is masked again', async () => {
        toggleAnalysisChallenge();
        const { container } = render(AnalysisPanel);
        await tick();
        await fireEvent.click(/** @type {HTMLElement} */ (container.querySelector('button.answer-mask')));
        const a = get(positionStore);
        positionStore.set(withDice(6, 5));
        await tick();
        positionStore.set({ ...a });
        await tick();
        expect(container.querySelector('button.answer-mask')).not.toBeNull();
    });

    test('revealing writes nothing to the database', async () => {
        toggleAnalysisChallenge();
        revealAnalysis();
        expect(get(analysisMaskStore)).toBeNull();
        expect(db.SaveAnalysis).not.toHaveBeenCalled();
        expect(db.SavePosition).not.toHaveBeenCalled();
    });

    test('an open training question keeps its inert mask, challenge or not', async () => {
        trainingSessionStore.set(/** @type {any} */ ({ exercise: 'decision', question: {}, revealed: false }));
        toggleAnalysisChallenge();
        revealAnalysis();
        const { container } = render(AnalysisPanel);
        await tick();
        expect(get(analysisMaskStore)).toBe('training');
        expect(container.querySelector('.answer-mask.inert')).not.toBeNull();
        expect(container.querySelector('button.answer-mask')).toBeNull();
    });
});

// `r` is the random position everywhere; the rollout is Shift+R.
describe('AnalysisPanel — the rollout key', () => {
    beforeEach(() => {
        roll.toggleRollout.mockClear();
        positionStore.set({ ...emptyPosition(), id: 7, dice: [3, 1] });
        analysisStore.set(/** @type {any} */ ({ checkerAnalysis: { moves: [{ move: '8/5 6/5', equity: 0.1 }] }, analysisType: 'CheckerMove' }));
    });
    afterEach(() => cleanup());

    test('r leaves the event to the global dispatcher (random position)', async () => {
        const { container } = render(AnalysisPanel);
        await tick();
        const panel = /** @type {HTMLElement} */ (container.querySelector('#analysisPanel'));
        const ev = new KeyboardEvent('keydown', { key: 'r', bubbles: true, cancelable: true });
        panel.dispatchEvent(ev);
        expect(roll.toggleRollout).not.toHaveBeenCalled();
        expect(ev.defaultPrevented).toBe(false);
    });

    test('Shift+R starts the rollout', async () => {
        const { container } = render(AnalysisPanel);
        await tick();
        const panel = /** @type {HTMLElement} */ (container.querySelector('#analysisPanel'));
        await fireEvent.keyDown(panel, { key: 'R', shiftKey: true });
        expect(roll.toggleRollout).toHaveBeenCalledTimes(1);
    });
});

const ctx = (/** @type {import("./helpers/matchContext.js").MatchContext["movePositions"]} */ movePositions) => ({
    isMatchMode: true,
    matchID: 1,
    movePositions,
    currentIndex: 0,
    player1Name: 'A',
    player2Name: 'B'
});

describe('AnalysisPanel — the time of the played decision', () => {
    afterEach(() => {
        cleanup();
        matchContextStore.set({ isMatchMode: false, matchID: null, movePositions: [], currentIndex: 0, player1Name: '', player2Name: '' });
    });

    test('shown discreetly in match review when recorded', async () => {
        matchContextStore.set(ctx([matchMoveOf({ move_type: 'checker', decision_ms: 5200, cube_decision_ms: 1000, position: {} })]));
        const { container } = render(AnalysisPanel);
        await tick();
        expect(must(container.querySelector('[data-testid="played-time"]')).textContent).toContain('◇ 1.0 s · 5.2 s');
    });

    test('absent, not zero, when unknown', async () => {
        matchContextStore.set(ctx([matchMoveOf({ move_type: 'checker', position: {} })]));
        const { container } = render(AnalysisPanel);
        await tick();
        expect(container.querySelector('[data-testid="played-time"]')).toBeNull();
    });
});

const nextMacrotask = () => new Promise((resolve) => setTimeout(resolve, 0));

describe('AnalysisPanel: focus on mount', () => {
    afterEach(() => {
        cleanup();
        document.body.innerHTML = '';
        matchContextStore.set({ isMatchMode: false, matchID: null, movePositions: [], currentIndex: 0, player1Name: '', player2Name: '' });
    });

    test('takes the keyboard when nothing else holds it', async () => {
        matchContextStore.set({ isMatchMode: false, matchID: null, movePositions: [], currentIndex: 0, player1Name: '', player2Name: '' });
        render(AnalysisPanel, { props: { onClose: vi.fn() } });
        await nextMacrotask();

        expect(document.activeElement?.id).toBe('analysisPanel');
    });

    test('does not take the caret from the command line opened just before', async () => {
        const commandLine = document.createElement('input');
        commandLine.className = 'command-input';
        document.body.appendChild(commandLine);
        commandLine.focus();

        render(AnalysisPanel, { props: { onClose: vi.fn() } });
        await nextMacrotask();

        expect(document.activeElement).toBe(commandLine);
    });
});

describe('AnalysisPanel — the facts table follows the board’s orientation', () => {
    afterEach(async () => {
        cleanup();
        const { moverSideStore } = await import('../stores/boardOrientationStore.js');
        moverSideStore.set('bottom');
    });

    test('CTRL-HAUT puts the player on roll’s chances on the top row, as on the board', async () => {
        const { moverSideStore } = await import('../stores/boardOrientationStore.js');
        positionStore.set({ ...emptyPosition(), id: 9, decision_type: 1, cube: { owner: -1, value: 1 }, score: [7, 7] });
        analysisStore.set(
            /** @type {any} */ ({
                analysisType: 'DoublingCube',
                doublingCubeAnalysis: { playerWinChances: 69.61, opponentWinChances: 30.39, cubelessNoDoubleEquity: 0.394 }
            })
        );
        /** @param {Element} c @param {'bottom' | 'top'} side */
        const winOn = (c, side) => must(must(c.querySelector(`.facts-table .player-indicator.${side}`)).closest('tr')).querySelector('.main-value')?.textContent;

        const { container } = render(AnalysisPanel);
        await tick();
        expect(winOn(container, 'bottom')).toBe('69.61');

        moverSideStore.set('top');
        await tick();
        expect(winOn(container, 'top')).toBe('69.61');
        expect(winOn(container, 'bottom')).toBe('30.39');
    });
});

describe('AnalysisPanel — CTRL-HAUT / CTRL-BAS with a move selected', () => {
    afterEach(async () => {
        cleanup();
        const { moverSideStore } = await import('../stores/boardOrientationStore.js');
        moverSideStore.set('bottom');
        selectedMoveStore.set(null);
    });

    test('the board turns, the selection stays put; a bare arrow still walks the list', async () => {
        positionStore.set({ ...emptyPosition(), id: 7, dice: [3, 1] });
        analysisStore.set(
            /** @type {any} */ ({
                checkerAnalysis: {
                    moves: [
                        { move: '8/5 6/5', equity: 0.1 },
                        { move: '24/21 13/11', equity: -0.05 }
                    ]
                },
                analysisType: 'CheckerMove'
            })
        );
        const { container } = render(AnalysisPanel);
        await tick();
        selectedMoveStore.set('8/5 6/5');
        await tick();
        const panel = must(container.querySelector('#analysisPanel'));

        await fireEvent.keyDown(panel, { key: 'ArrowDown', ctrlKey: true });
        expect(get(selectedMoveStore)).toBe('8/5 6/5');

        await fireEvent.keyDown(panel, { key: 'ArrowDown' });
        expect(get(selectedMoveStore)).toBe('24/21 13/11');
    });
});

describe('AnalysisPanel — the cube decision before the play on screen', () => {
    afterEach(() => {
        cleanup();
        matchContextStore.update((c) => ({ ...c, isMatchMode: false, movePositions: [], currentIndex: 0 }));
    });

    test('every engine that judged it is loaded, not only the primary one', async () => {
        const cube = (/** @type {string} */ analysisEngine) => ({ analysisEngine, analysisDepth: '2-ply', bestCubeAction: 'No Double' });
        const LoadAnalysis = vi.fn(() => Promise.resolve({ doublingCubeAnalysis: cube('Grebe'), allCubeAnalyses: [cube('Grebe'), cube('gammonNet')] }));
        // The panel imports the binding on demand, past the module mock: answer below it.
        vi.stubGlobal('go', { database: { Database: { LoadAnalysis } } });
        analysisStore.set(/** @type {any} */ ({ analysisType: 'CheckerMove', checkerAnalysis: { moves: [{ move: '8/5 6/5', equity: 0.1 }] }, allCubeAnalyses: [] }));
        const move = (/** @type {string} */ move_type, /** @type {number} */ move_number) => /** @type {any} */ ({ game_number: 1, move_number, move_type, position: withDice(3, 1) });
        matchContextStore.update((c) => ({ ...c, isMatchMode: true, movePositions: [move('cube', 4), move('checker', 5)], currentIndex: 1 }));
        render(AnalysisPanel);
        try {
            await vi.waitFor(() => expect(get(analysisStore).allCubeAnalyses?.map((a) => a.analysisEngine)).toEqual(['Grebe', 'gammonNet']));
        } finally {
            vi.unstubAllGlobals();
        }
    });
});

describe('AnalysisPanel — a position without analysis', () => {
    const GetPositionMatchMoves = vi.fn();
    beforeEach(() => {
        // The panel imports the binding on demand, past the module mock: answer below it.
        GetPositionMatchMoves.mockReset().mockResolvedValue([]);
        vi.stubGlobal('go', { database: { Database: { GetPositionMatchMoves } } });
        databasePathStore.set('/tmp/a.db');
        analysisStore.set(/** @type {any} */ ({ checkerAnalysis: { moves: [] } }));
        positionStore.set(withDice(3, 1));
    });
    afterEach(() => {
        cleanup();
        vi.unstubAllGlobals();
        analysisOfferStore.set(null);
        databasePathStore.set('');
    });

    test('offers to analyse the match that plays it', async () => {
        GetPositionMatchMoves.mockResolvedValueOnce([{ match_id: 4 }]);
        const { getByTestId } = render(AnalysisPanel);
        await waitFor(() => getByTestId('empty-extra'));
        await fireEvent.click(getByTestId('empty-extra'));
        expect(get(analysisOfferStore)?.reach).toEqual({ matches: [4] });
    });

    test('offers no match when none plays it', async () => {
        const { queryByTestId } = render(AnalysisPanel);
        await waitFor(() => expect(GetPositionMatchMoves).toHaveBeenCalledWith(7));
        await tick();
        expect(queryByTestId('empty-extra')).toBeNull();
    });
});
