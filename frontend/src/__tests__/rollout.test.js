/**
 * Les rollouts du panneau Analyse : chaque composant est monté, les appels Wails sont simulés.
 * Vérifie la sélection de coups (Ctrl/Maj+clic), le menu contextuel qui lance ou annule, le
 * réglage gardé dans la configuration, la barre de progression, le résultat porté par la ligne
 * du coup, le refus d'une base en lecture seule et la commande (dont le lot sur la liste).
 */
import { describe, test, expect, vi, beforeEach, afterEach, onTestFinished } from 'vitest';
import { render, screen, cleanup, fireEvent, waitFor } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';
import { analysisOf, checkerMoveOf } from './helpers/fixtures.js';

const FAST = { truncation: 7, min_games: 108, max_games: 216, jsd_limit: 3, ply: 0, candidates: 5, seed: 1, workers: 0 };
const STANDARD = { truncation: 11, min_games: 324, max_games: 1296, jsd_limit: 3, ply: 0, candidates: 5, seed: 1, workers: 0 };

/** @type {Record<string, (e?: any) => void>} */
const handlers = {};
const startRollout = vi.fn((/** @type {any[]} */ ..._args) => Promise.resolve(/** @type {number | undefined} */ (undefined)));
const startIDs = vi.fn((/** @type {any[]} */ ..._args) => Promise.resolve(/** @type {number | undefined} */ (undefined)));
const cancelRollout = vi.fn((/** @type {any[]} */ ..._args) => {});
const countIDs = vi.fn((/** @type {any[]} */ ..._args) => Promise.resolve(42));
const rolloutStatus = vi.fn((/** @type {any[]} */ ..._args) => Promise.resolve(/** @type {Record<string, any>} */ ({ running: false })));
const loadRollouts = vi.fn((/** @type {any[]} */ ..._args) => Promise.resolve(/** @type {object[]} */ ([])));
const confirmAction = vi.fn((/** @type {any[]} */ ..._args) => Promise.resolve(true));

vi.mock('../../wailsjs/go/gui/App.js', () => ({
    StartRollout: (/** @type {any[]} */ ...a) => startRollout(...a),
    StartRolloutIDs: (/** @type {any[]} */ ...a) => startIDs(...a),
    CancelRollout: (/** @type {any[]} */ ...a) => cancelRollout(...a),
    CountRolloutIDs: (/** @type {any[]} */ ...a) => countIDs(...a),
    RolloutStatus: (/** @type {any[]} */ ...a) => rolloutStatus(...a),
    RolloutPresets: () =>
        Promise.resolve([
            { name: 'fast', settings: FAST },
            { name: 'standard', settings: STANDARD }
        ])
}));
vi.mock('../../wailsjs/go/database/Database.js', () => ({ LoadRollouts: (/** @type {any[]} */ ...a) => loadRollouts(...a) }));
const saveChoice = vi.fn((/** @type {any[]} */ ..._args) => Promise.resolve());
const getChoice = vi.fn((/** @type {any[]} */ ..._args) => Promise.resolve({ preset: '', custom: null }));
vi.mock('../../wailsjs/go/main/Config.js', () => ({ GetRolloutChoice: (/** @type {any[]} */ ...a) => getChoice(...a), SaveRolloutChoice: (/** @type {any[]} */ ...a) => saveChoice(...a) }));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({
    EventsOn: vi.fn((name, cb) => {
        handlers[name] = cb;
        return () => {};
    })
}));
const displayedIDs = vi.fn((/** @type {any[]} */ ..._args) => [3, 5, 8]);
vi.mock('../services/modeMachine.js', async (importOriginal) => ({ ...(await importOriginal()), withDisplayedPositionIDs: (/** @type {(ids: number[]) => unknown} */ run) => run(displayedIDs()) }));
const copyImage = vi.fn((/** @type {any[]} */ ..._args) => {});
vi.mock('../services/clipboardService.js', async (importOriginal) => ({ ...(await importOriginal()), copyBoardWithAnalysisImage: (/** @type {any[]} */ ...a) => copyImage(...a) }));
vi.mock('../services/confirmService.js', async (importOriginal) => ({ ...(await importOriginal()), confirmAction: (/** @type {any[]} */ ...a) => confirmAction(...a) }));

const { positionStore } = await import('../stores/positionStore.js');
const { databasePathStore } = await import('../stores/databaseStore.js');
const { rolloutStore, rolloutChoiceStore, idleRollout } = await import('../stores/rolloutStore.js');
const { analysisStore, selectedMoveStore, emptyAnalysis } = await import('../stores/analysisStore.js');
const { statusBarTextStore } = await import('../stores/uiStore.js');
const { activeGroupId, groupSwitchingStore, libraryReplaced } = await import('../stores/groupActivityStore.js');
const RolloutResults = (await import('../components/RolloutResults.svelte')).default;
const RolloutSettings = (await import('../components/RolloutSettings.svelte')).default;
const RolloutStrip = (await import('../components/RolloutStrip.svelte')).default;
const AnalysisPanel = (await import('../components/AnalysisPanel.svelte')).default;
const { runRolloutCommand, toggleRollout, initRolloutChoice, chosenSettings, settingsForWire } = await import('../services/rolloutService.js');
const { canonicalMove, candidateMarksHits, resolveBoard } = await import('../utils/moveNotation.js');
const { rolloutsByMove, rolloutFor } = await import('../utils/rolloutRows.js');

const stored = (over = {}) => ({
    analysisEngine: 'blunderDB rollout v1 / gammonNet v1.2.1',
    analysisDepth: 'Rollout 216 games (0-ply, truncated 7)',
    signature: 'sig-A',
    kind: 'moves',
    settings: { jsdLimit: 3 },
    games: 216,
    stop: 'jsd',
    cubefulBias: true,
    exactBearoff: false,
    candidates: [
        { move: '8/7 13/7*', equity: 0.123, stdErr: 0.004, ci95: 0.008, games: 216, jsd: 0 },
        { move: '24/18 13/11', equity: 0.05, stdErr: 0.005, ci95: 0.01, games: 108, jsd: 3.4 }
    ],
    ...over
});

beforeEach(() => {
    vi.clearAllMocks();
    rolloutStore.set(idleRollout());
    rolloutChoiceStore.set({ preset: 'standard', engine: '', custom: null });
    databasePathStore.set('/tmp/x.db');
    positionStore.update((p) => ({ ...p, id: 7 }));
    displayedIDs.mockReturnValue([3, 5, 8]);
    loadRollouts.mockResolvedValue([]);
    rolloutStatus.mockResolvedValue({ running: false });
    analysisStore.set(emptyAnalysis());
    selectedMoveStore.set(null);
});
afterEach(() => cleanup());

const MOVES = [
    checkerMoveOf({ move: '13/7* 8/7', equity: 0.13, equityError: 0, analysisDepth: '3', analysisEngine: 'XG' }),
    checkerMoveOf({ move: '24/18 13/11', equity: 0.05, equityError: -0.08, analysisDepth: '3', analysisEngine: 'XG' }),
    checkerMoveOf({ move: '13/11 13/7', equity: 0.01, equityError: -0.12, analysisDepth: '3', analysisEngine: 'XG' })
];

function withCheckerAnalysis() {
    analysisStore.set(analysisOf({ analysisType: 'CheckerMove', checkerAnalysis: { moves: MOVES } }));
}

/** The row of a play in the candidate moves table. */
const row = (/** @type {string} */ move) => /** @type {HTMLElement} */ (document.querySelector(`tr[data-move="${move}"]`));

async function renderPanel() {
    const view = render(AnalysisPanel, { props: { onClose: vi.fn() } });
    await tick();
    return view;
}

describe('canonicalMove', () => {
    test.each([
        ['13/7', '13/8 8/7'],
        ['24/22(2)', '24/23(2) 23/22(2)'],
        ['6/3 3/1', '6/3* 3/1'],
        ['8/5 6/5', '6/5 8/5'],
        ['bar/22 13/11', 'bar/24 24/22 13/11'],
        ['6/off', '6/2 2/off'],
        ['8/5*/4', '8/5 5/4']
    ])('%s and %s are one play', (a, b) => {
        expect(canonicalMove(a)).toBe(canonicalMove(b));
    });
    test('different plays stay different', () => {
        expect(canonicalMove('13/7')).not.toBe(canonicalMove('13/8 6/5'));
    });
});

/**
 * The starting position, Black (0) on roll with dice, White (1) blots on the given points and
 * point 1 emptied unless named.
 * @param {[number, number]} dice
 * @param {number[]} blots
 */
function opening(dice, blots = [], { keep1 = false } = {}) {
    const points = Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 }));
    for (const [i, n] of [
        [24, 2],
        [13, 5],
        [8, 3],
        [6, 5]
    ])
        points[i] = { checkers: n, color: 0 };
    for (const [i, n] of [
        [1, 2],
        [12, 5],
        [17, 3],
        [19, 5]
    ])
        points[i] = { checkers: n, color: 1 };
    if (!keep1) points[1] = { checkers: 0, color: -1 };
    for (const b of blots) points[b] = { checkers: 1, color: 1 };
    return { board: { points, bearoff: [0, 0] }, dice, player_on_roll: 0 };
}

describe('plays are matched by the board they leave', () => {
    // 4-1, a blot on 2, point 1 empty: both carry a checker from 6 to 1, the second hits on 2.
    const blot2 = opening([4, 1], [2]);
    test('resolveBoard follows the written steps and reads the hits in the dialect', () => {
        expect(resolveBoard(blot2, '6/5 5/1', true)).not.toBe(resolveBoard(blot2, '6/2* 2/1', true));
        expect(resolveBoard(blot2, '6/2 2/1', false)).toBe(resolveBoard(blot2, '6/2* 2/1', true));
        expect(resolveBoard(blot2, '6/2 2/1', true)).toBeNull();
        expect(resolveBoard(blot2, '6/5* 5/1', false)).toBeNull();
        expect(resolveBoard(blot2, '6/1', false)).toBeNull();
        expect(resolveBoard(blot2, '6/1', true)).toBe(resolveBoard(blot2, '6/5 5/1', true));
        expect(resolveBoard(blot2, '2/1 6/2*', true)).toBe(resolveBoard(blot2, '6/2* 2/1', true));
    });
    /** @param {any} position @param {string[]} moves @param {any} [record] */
    const rolled = (position, moves, record) =>
        rolloutsByMove({
            position,
            ...(record
                ? { stored: [{ ...record, kind: 'moves', candidates: moves.map((move, i) => ({ move, equity: i, ci95: 0, stdErr: 0, jsd: 0, games: 1 })) }] }
                : { live: moves.map((move, i) => ({ move, equity: i, ci95: 0, stdErr: 0, jsd: 0, games: 1 })) })
        });
    test("an unmarked row finds the rollout of its own play, not the other one's", () => {
        const rows = rolled(blot2, ['6/5 5/1', '6/2* 2/1']);
        expect(rolloutFor(rows, '6/2 2/1', false, blot2)?.candidate.move).toBe('6/2* 2/1');
        expect(rolloutFor(rows, '6/5/1', true, blot2)?.candidate.move).toBe('6/5 5/1');
        expect(rolloutFor(rows, '6/1', false, blot2)).toBeUndefined();
    });
    test('a hit on 5 is not the rollout of a play through 2', () => {
        const both = opening([4, 1], [5, 2]);
        const rows = rolled(both, ['6/2* 2/1']);
        expect(rolloutFor(rows, '6/5* 5/1', true, both)).toBeUndefined();
        expect(rolloutFor(rows, '6/2 2/1', false, both)?.candidate.move).toBe('6/2* 2/1');
    });
    test('one hit is not two', () => {
        const two = opening([4, 1], [5, 1], { keep1: true });
        const rows = rolled(two, ['6/5* 5/1*', '6/2 2/1*']);
        expect(rolloutFor(rows, '6/2/1*', true, two)?.candidate.move).toBe('6/2 2/1*');
        expect(rolloutFor(rows, '6/5*/1*', true, two)?.candidate.move).toBe('6/5* 5/1*');
        expect(rolloutFor(rows, '6/2/1', true, two)).toBeUndefined();
    });
    test('an unmarked hit finds the marked rollout', () => {
        const hit7 = opening([6, 2], [7], { keep1: true });
        const rows = rolled(hit7, ['24/18 13/11', '13/7* 13/11']);
        expect(rolloutFor(rows, '13/7 13/11', false, hit7)?.candidate.move).toBe('13/7* 13/11');
    });
    test('a stored rollout named without marks keeps its column', () => {
        const rows = rolled(blot2, ['6/2 2/1', '6/5 5/1'], { analysisEngine: 'blunderDB rollout v1 / gammonNet v1.7.0' });
        expect(rolloutFor(rows, '6/2* 2/1', true, blot2)?.candidate.move).toBe('6/2 2/1');
        expect(rolloutFor(rows, '6/5 5/1', true, blot2)?.candidate.move).toBe('6/5 5/1');
    });
    test('a stored name that may leave two boards is the rollout of the row written so', () => {
        // XG's "6/1" goes through 5; read leniently, it may also hit on 2.
        const rows = rolled(blot2, ['6/1', '13/9 6/5'], { analysisEngine: 'blunderDB rollout v1 / gammonNet v1.7.0' });
        expect(rolloutFor(rows, '6/1', true, blot2)?.candidate.move).toBe('6/1');
        expect(rolloutFor(rows, '6/2* 2/1', true, blot2)).toBeUndefined();
        expect(rolloutFor(rows, '6/5 5/1', true, blot2)).toBeUndefined();
    });
    test('the dialect is the engine, not the stars of its rows', () => {
        const marks = candidateMarksHits([
            { move: '6/2/1', analysisEngine: 'XG' },
            { move: '6/3* 3/1', analysisEngine: 'GNUbg' },
            { move: '24/18', analysisEngine: 'Other' }
        ]);
        expect(marks).toEqual({ XG: true, GNUbg: false, Other: false });
        // XG's 6/2/1 hits nothing: through the blot on 2, it is no play at all.
        expect(rolloutFor(rolled(blot2, ['6/2* 2/1']), '6/2/1', marks.XG, blot2)).toBeUndefined();
    });
});

describe('RolloutResults', () => {
    test('shows equity, 95 % CI and JSD per candidate, and the Configuration', () => {
        render(RolloutResults, { props: { rollouts: [stored()], isMoney: true } });
        expect(screen.getByText('+0.123')).toBeTruthy();
        expect(screen.getAllByText(/Equity \((money|match)\)/).length).toBeGreaterThan(0);
        expect(screen.getByText('±0.008')).toBeTruthy();
        expect(screen.getByText('3.4')).toBeTruthy();
        expect(screen.getByText('sig-A')).toBeTruthy();
        expect(screen.getByText('blunderDB rollout v1 / gammonNet v1.2.1')).toBeTruthy();
        expect(screen.getByTestId('rollout-bias')).toBeTruthy();
    });

    test('a cube rollout names its actions and the verdict', () => {
        const cube = stored({ kind: 'cube', bestCubeAction: 'No double', jsdDouble: 4.2, jsdTake: 0, candidates: [{ move: 'No double', equity: 0.5, stdErr: 0.01, ci95: 0.02, games: 100, jsd: 0 }] });
        render(RolloutResults, { props: { rollouts: [cube] } });
        expect(screen.getByText('No Double')).toBeTruthy();
        expect(screen.getByTestId('rollout-cube-verdict')).toBeTruthy();
    });
});

describe('RolloutSettings', () => {
    test('Fast is chosen and persisted', async () => {
        render(RolloutSettings);
        await fireEvent.click(await screen.findByTestId('rollout-preset-fast'));
        expect(get(rolloutChoiceStore).preset).toBe('fast');
        expect(saveChoice).toHaveBeenCalledWith({ preset: 'fast', engine: '', custom: null });
    });

    test('Custom exposes every setting and persists the edited values', async () => {
        render(RolloutSettings);
        await waitFor(() => expect(screen.getByText(/1296 games|1296/)).toBeTruthy());
        await fireEvent.click(screen.getByTestId('rollout-preset-custom'));
        for (const key of ['truncation', 'min_games', 'max_games', 'jsd_limit', 'ply', 'candidates', 'seed', 'workers']) {
            expect(screen.getByTestId('rollout-' + key)).toBeTruthy();
        }
        await fireEvent.change(screen.getByTestId('rollout-max_games'), { target: { value: '720' } });
        const last = saveChoice.mock.calls[saveChoice.mock.calls.length - 1][0];
        expect(last.preset).toBe('custom');
        expect(last.custom.max_games).toBe(720);
        expect(last.custom.seed).toBe(1);
    });

    test('a seed beyond what JavaScript holds exactly is shown, not saved', async () => {
        const { container } = render(RolloutSettings);
        await waitFor(() => expect(screen.getByTestId('rollout-preset-custom')).toBeTruthy());
        await fireEvent.click(screen.getByTestId('rollout-preset-custom'));
        saveChoice.mockClear();
        await fireEvent.change(await screen.findByTestId('rollout-seed'), { target: { value: '18014398509481984' } });
        expect(saveChoice).not.toHaveBeenCalled();
        expect(container.querySelector('.note.error')?.textContent).toMatch(/seed/i);
    });

    test('the engine is kept across the presets and goes with what is started', async () => {
        render(RolloutSettings);
        await fireEvent.click(await screen.findByTestId('rollout-engine-Grebe'));
        await fireEvent.click(await screen.findByTestId('rollout-preset-fast'));
        const choice = get(rolloutChoiceStore);
        expect(saveChoice).toHaveBeenLastCalledWith({ preset: 'fast', engine: 'Grebe', custom: null });
        const presets = /** @type {any} */ ({ fast: { max_games: 216 }, standard: { max_games: 1296 } });
        expect(chosenSettings(choice, presets)).toMatchObject({ engine: 'Grebe', max_games: 216 });
        expect(settingsForWire(chosenSettings(choice, presets)).engine).toBe('Grebe');
    });

    test('the persisted choice is read back at start', async () => {
        getChoice.mockResolvedValueOnce({ preset: 'fast', custom: null });
        await initRolloutChoice();
        expect(get(rolloutChoiceStore).preset).toBe('fast');
    });
});

describe('RolloutStrip', () => {
    test('is there only while a rollout runs, with its games and Cancel', async () => {
        render(RolloutStrip, { props: { here: true } });
        expect(screen.queryByTestId('rollout-progress')).toBeNull();
        const { ensureRolloutEvents } = await import('../services/rolloutService.js');
        ensureRolloutEvents();
        handlers['rollout:progress']({ job: 1, positionId: 7, games: 108, maxGames: 216, candidates: [] });
        await tick();
        expect(screen.getByTestId('rollout-progress').textContent).toContain('108/216');
        await fireEvent.click(screen.getByTestId('rollout-cancel'));
        expect(cancelRollout).toHaveBeenCalled();
        handlers['rollout:cancelled']({ job: 1, positionId: 7, result: null });
        await tick();
        expect(screen.queryByTestId('rollout-progress')).toBeNull();
    });

    test('a batch shows its position count; its end is said in the status bar', async () => {
        render(RolloutStrip, { props: { here: true } });
        handlers['rollout-batch:started']({ job: 1, total: 5 });
        handlers['rollout-batch:progress']({ job: 1, done: 2, total: 5, positionId: 9, games: 36, maxGames: 216 });
        await tick();
        expect(screen.getByTestId('rollout-progress').textContent).toContain('2');
        handlers['rollout-batch:done']({ job: 1, total: 5, rolledOut: 4, refused: 1, failed: 0, signature: 's' });
        await tick();
        expect(get(statusBarTextStore)).toEqual({ i18nKey: 'rollout.batchDone', i18nParams: { rolledOut: 4, total: 5, refused: 1, failed: 0 } });
        expect(screen.queryByTestId('rollout-progress')).toBeNull();
    });

    test('an error is shown, then goes', async () => {
        rolloutStore.set({ ...idleRollout(), error: 'boom' });
        render(RolloutStrip, { props: { here: true, errorMs: 20 } });
        expect(screen.getByTestId('rollout-error').textContent).toContain('boom');
        await waitFor(() => expect(screen.queryByTestId('rollout-error')).toBeNull());
    });
});

describe('the candidate moves table', () => {
    test('a plain click keeps the single selection', async () => {
        withCheckerAnalysis();
        await renderPanel();
        await fireEvent.click(row('24/18 13/11'));
        expect(get(selectedMoveStore)).toBe('24/18 13/11');
        await fireEvent.click(row('24/18 13/11'));
        expect(get(selectedMoveStore)).toBe(null);
    });

    test('Ctrl+click picks plays, the menu rolls them out with the chosen preset', async () => {
        withCheckerAnalysis();
        await renderPanel();
        await fireEvent.click(row('13/7* 8/7'));
        await fireEvent.click(row('13/11 13/7'), { ctrlKey: true });
        expect(row('13/7* 8/7').classList.contains('selected')).toBe(true);
        expect(row('13/11 13/7').classList.contains('selected')).toBe(true);
        expect(row('24/18 13/11').classList.contains('selected')).toBe(false);
        await fireEvent.contextMenu(row('13/11 13/7'), { clientX: 10, clientY: 10 });
        const item = await screen.findByText(/Rollout \(gammonNet, Standard\)/);
        await fireEvent.click(item);
        await waitFor(() => expect(startRollout).toHaveBeenCalledTimes(1));
        const req = startRollout.mock.calls[0][0];
        expect(req.moves).toEqual(['13/7* 8/7', '13/11 13/7']);
        expect(req.positionId).toBe(7);
        expect(req.store).toBe(true);
        expect(req.settings.max_games).toBe(1296);
    });

    test('Shift+click extends the selection over the rows on screen', async () => {
        withCheckerAnalysis();
        await renderPanel();
        await fireEvent.click(row('13/7* 8/7'));
        await fireEvent.click(row('13/11 13/7'), { shiftKey: true });
        for (const m of MOVES) expect(row(m.move).classList.contains('selected')).toBe(true);
    });

    test('a right-click on a row outside the selection makes it the selection', async () => {
        withCheckerAnalysis();
        rolloutChoiceStore.set({ preset: 'fast', engine: '', custom: null });
        await renderPanel();
        await fireEvent.click(row('13/7* 8/7'));
        await fireEvent.contextMenu(row('24/18 13/11'), { clientX: 10, clientY: 10 });
        expect(get(selectedMoveStore)).toBe('24/18 13/11');
        await fireEvent.click(await screen.findByText('Rollout (gammonNet, Fast)'));
        await waitFor(() => expect(startRollout).toHaveBeenCalledTimes(1));
        expect(startRollout.mock.calls[0][0].moves).toEqual(['24/18 13/11']);
        expect(startRollout.mock.calls[0][0].settings.max_games).toBe(216);
    });

    test('with no selection, the menu copies the position and its whole analysis, as C-X C-X', async () => {
        withCheckerAnalysis();
        const { container } = await renderPanel();
        await fireEvent.contextMenu(/** @type {HTMLElement} */ (container.querySelector('.analysis-content')), { clientX: 10, clientY: 10 });
        const item = await screen.findByText('Copy position and analysis');
        expect(item.closest('button')?.textContent).toContain('C-X C-X');
        await fireEvent.click(item);
        expect(copyImage).toHaveBeenCalledWith({ moves: [] });
    });

    test('with plays picked, the menu copies the position and those plays only', async () => {
        withCheckerAnalysis();
        await renderPanel();
        await fireEvent.click(row('13/7* 8/7'));
        await fireEvent.click(row('13/11 13/7'), { ctrlKey: true });
        await fireEvent.contextMenu(row('13/11 13/7'), { clientX: 10, clientY: 10 });
        expect(screen.getByText('Copy position and analysis').closest('button')?.textContent).toContain('C-X C-X');
        await fireEvent.click(await screen.findByText('Copy position and selected moves'));
        expect(copyImage).toHaveBeenCalledWith({ moves: ['13/7* 8/7', '13/11 13/7'] });
    });

    test('a single play clicked offers both copies: the whole analysis, and that play', async () => {
        withCheckerAnalysis();
        await renderPanel();
        await fireEvent.click(row('24/18 13/11'));
        await fireEvent.contextMenu(row('24/18 13/11'), { clientX: 10, clientY: 10 });
        await fireEvent.click(await screen.findByText('Copy position and analysis'));
        expect(copyImage).toHaveBeenCalledWith({ moves: [] });
        await fireEvent.contextMenu(row('24/18 13/11'), { clientX: 10, clientY: 10 });
        await fireEvent.click(await screen.findByText('Copy position and selected moves'));
        expect(copyImage).toHaveBeenLastCalledWith({ moves: ['24/18 13/11'] });
    });

    test('a cube decision offers only the whole analysis', async () => {
        analysisStore.set(/** @type {any} */ ({ analysisType: 'DoublingCube', checkerAnalysis: null, doublingCubeAnalysis: { bestCubeAction: 'No double' } }));
        const { container } = await renderPanel();
        await fireEvent.contextMenu(/** @type {HTMLElement} */ (container.querySelector('.analysis-content')), { clientX: 10, clientY: 10 });
        expect(await screen.findByText('Copy position and analysis')).toBeTruthy();
        expect(screen.queryByText('Copy position and selected moves')).toBeNull();
    });

    test('Shift+press on a row does not extend the text selection', async () => {
        withCheckerAnalysis();
        await renderPanel();
        expect(await fireEvent.mouseDown(row('24/18 13/11'), { shiftKey: true })).toBe(false);
        expect(await fireEvent.mouseDown(row('24/18 13/11'))).toBe(true);
    });

    test('while a rollout runs, the menu cancels it', async () => {
        withCheckerAnalysis();
        rolloutStore.set({ ...idleRollout(), job: 1, running: true, kind: 'position', positionId: 7 });
        rolloutStatus.mockResolvedValue({ running: true, job: 1, kind: 'position', positionId: 7, games: 36, maxGames: 216 });
        await renderPanel();
        await fireEvent.contextMenu(row('13/7* 8/7'), { clientX: 10, clientY: 10 });
        await fireEvent.click(await screen.findByText('Cancel the rollout'));
        expect(cancelRollout).toHaveBeenCalled();
        expect(startRollout).not.toHaveBeenCalled();
    });

    test('Shift+R rolls out the selection; Escape cancels the rollout running', async () => {
        withCheckerAnalysis();
        const { container } = await renderPanel();
        await fireEvent.click(row('24/18 13/11'));
        rolloutStatus.mockResolvedValue({ running: true, job: 1, kind: 'position', positionId: 7, games: 0, maxGames: 1296 });
        const panel = /** @type {HTMLElement} */ (container.querySelector('#analysisPanel'));
        await fireEvent.keyDown(panel, { key: 'R', shiftKey: true });
        await waitFor(() => expect(startRollout).toHaveBeenCalledTimes(1));
        expect(startRollout.mock.calls[0][0].moves).toEqual(['24/18 13/11']);
        await waitFor(() => expect(get(rolloutStore).running).toBe(true));
        await fireEvent.keyDown(panel, { key: 'Escape' });
        expect(cancelRollout).toHaveBeenCalled();
    });

    test('a stored rollout is read in the row of its play, in any notation', async () => {
        // 6-1 with a blot on 7: the rollout's "8/7 13/7*" is XG's "13/7* 8/7"; "24/18 13/11" is
        // no play of 6-1, and its row gets no rollout.
        const before = get(positionStore);
        const { board, dice } = opening([6, 1], [7], { keep1: true });
        positionStore.set({ ...before, board, dice, player_on_roll: 0 });
        onTestFinished(() => positionStore.set(before));
        withCheckerAnalysis();
        loadRollouts.mockResolvedValue([stored()]);
        await renderPanel();
        await waitFor(() => expect(screen.getAllByTestId('rollout-cell').length).toBe(1));
        const cell = screen.getAllByTestId('rollout-cell')[0];
        expect(row('13/7* 8/7').contains(cell)).toBe(true);
        expect(cell.textContent).toContain('+0.123');
        expect(cell.textContent).toContain('±0.008');
        expect(cell.getAttribute('title')).toContain('sig-A');
        expect(loadRollouts).toHaveBeenCalledWith(7);
    });

    test('no rollout, no column', async () => {
        withCheckerAnalysis();
        await renderPanel();
        await tick();
        expect(screen.queryByTestId('rollout-cell')).toBeNull();
        expect(screen.queryByTestId('rollout-section')).toBeNull();
    });

    test('a remount finds the running job through RolloutStatus', async () => {
        rolloutStatus.mockResolvedValue({ running: true, job: 2, kind: 'position', positionId: 7, games: 36, maxGames: 216, done: 0, total: 0 });
        await renderPanel();
        await waitFor(() => expect(screen.getByTestId('rollout-progress')).toBeTruthy());
    });
});

describe('guards', () => {
    test('a library another instance holds refuses the rollout, said in the reader language', async () => {
        startRollout.mockRejectedValueOnce(new Error('database is read-only: another blunderDB instance holds it'));
        const err = await toggleRollout(['13/7* 8/7']);
        expect(err).toContain('read-only');
        expect(err).toContain('another blunderDB instance');
        expect(get(rolloutStore).error).toBe(err);
        expect(get(rolloutStore).running).toBe(false);
        expect(JSON.stringify(get(statusBarTextStore))).toContain('read-only');
    });

    test('the end banner of a finished rollout survives a refused start', async () => {
        const done = { type: 'done', positionId: 7, stored: true };
        rolloutStore.update((s) => ({ ...s, job: 3, outcome: done }));
        startRollout.mockRejectedValueOnce(new Error('database is read-only'));
        await toggleRollout(['13/7* 8/7']);
        expect(get(rolloutStore).outcome).toEqual(done);
    });

    test('an event of a replaced job is ignored', async () => {
        const { ensureRolloutEvents } = await import('../services/rolloutService.js');
        ensureRolloutEvents();
        handlers['rollout:progress']({ job: 5, positionId: 7, games: 36, maxGames: 216, candidates: [] });
        handlers['rollout:cancelled']({ job: 4, positionId: 7 });
        expect(get(rolloutStore).running).toBe(true);
        expect(get(rolloutStore).job).toBe(5);
    });

    test('an event without a job number is ignored', () => {
        handlers['rollout:progress']({ positionId: 0, games: 5, maxGames: 10 });
        expect(get(rolloutStore).running).toBe(false);
    });

    test('the end of a rollout reloads what is stored', async () => {
        await renderPanel();
        await tick();
        loadRollouts.mockClear();
        handlers['rollout:done']({ job: 1, positionId: 7, result: {}, stored: true });
        await waitFor(() => expect(loadRollouts).toHaveBeenCalledWith(7));
    });

    test('an unsaved board keeps its result only while that board is on screen', async () => {
        positionStore.update((p) => ({ ...p, id: 0 }));
        await renderPanel();
        await toggleRollout();
        expect(startRollout.mock.calls[0][0].store).toBe(false);
        handlers['rollout:done']({ job: 1, positionId: 0, stored: false, record: stored({ signature: 'unsaved-sig' }) });
        await waitFor(() => expect(screen.getByText('unsaved-sig')).toBeTruthy());
        positionStore.update((p) => ({ ...p, dice: [6, 6] }));
        await waitFor(() => expect(screen.queryByText('unsaved-sig')).toBeNull());
    });
});

describe('command', () => {
    test('rollout fast starts the fast preset; stop cancels', async () => {
        await runRolloutCommand('fast');
        expect(startRollout.mock.calls[0][0].settings).toMatchObject({ max_games: 216, engine: '' });
        await runRolloutCommand('stop');
        expect(cancelRollout).toHaveBeenCalled();
    });

    test('a preset named by the command is played by the chosen engine', async () => {
        rolloutChoiceStore.set({ preset: 'standard', engine: 'Grebe', custom: null });
        await runRolloutCommand('fast');
        expect(startRollout.mock.calls[0][0].settings).toMatchObject({ max_games: 216, engine: 'Grebe' });
    });

    test('a job that ends before the start call returns keeps its outcome', async () => {
        startRollout.mockImplementationOnce(async () => {
            handlers['rollout:done']({ job: 1, positionId: 7, stored: true });
            return 1;
        });
        await runRolloutCommand('fast');
        const s = get(rolloutStore);
        expect(s.running).toBe(false);
        expect(s.outcome).toEqual({ type: 'done', positionId: 7, stored: true });
    });

    test('a batch that ends before the start call returns keeps its outcome', async () => {
        startIDs.mockImplementationOnce(async () => {
            handlers['rollout-batch:done']({ job: 1, total: 3 });
            return 1;
        });
        await runRolloutCommand('search');
        await waitFor(() => expect(startIDs).toHaveBeenCalledTimes(1));
        await waitFor(() => expect(get(rolloutStore).outcome?.type).toBe('batch-done'));
        expect(get(rolloutStore).running).toBe(false);
    });

    test('rollout search rolls out exactly the list on screen, after asking with the total', async () => {
        await runRolloutCommand('search');
        await waitFor(() => expect(startIDs).toHaveBeenCalledTimes(1));
        expect(countIDs.mock.calls[0][0]).toEqual([3, 5, 8]);
        expect(confirmAction.mock.calls[0][0]).toContain('42');
        expect(startIDs.mock.calls[0][0]).toEqual([3, 5, 8]);
        expect(startIDs.mock.calls[0][1].max_games).toBe(1296);
    });

    test('the ids go with the group they were read in', async () => {
        await runRolloutCommand('search');
        await waitFor(() => expect(startIDs).toHaveBeenCalledTimes(1));
        expect(startIDs.mock.calls[0][2]).toBe(get(activeGroupId));
    });

    test('a switch of group during the confirmation refuses the ids read in the group left', async () => {
        const readIn = get(activeGroupId);
        // As switchGroup does: the backend exchanges the handles, then the screen follows.
        confirmAction.mockImplementationOnce(async () => {
            libraryReplaced();
            activeGroupId.set(readIn + 1);
            return true;
        });
        try {
            await runRolloutCommand('search');
            await waitFor(() => expect(confirmAction).toHaveBeenCalled());
            await waitFor(() => expect(get(rolloutStore).error).toContain('another library'));
            expect(startIDs).not.toHaveBeenCalled();
        } finally {
            activeGroupId.set(readIn);
        }
    });

    test('the ids of the list are not sent while a switch rebinds the handle', async () => {
        confirmAction.mockImplementationOnce(async () => {
            groupSwitchingStore.set(true);
            return true;
        });
        try {
            await runRolloutCommand('search');
            await waitFor(() => expect(get(rolloutStore).error).toBeTruthy());
            expect(startIDs).not.toHaveBeenCalled();
        } finally {
            groupSwitchingStore.set(false);
        }
    });

    test('a stored position is not rolled out while a switch rebinds the handle', async () => {
        groupSwitchingStore.set(true);
        try {
            await runRolloutCommand('fast');
            expect(startRollout).not.toHaveBeenCalled();
        } finally {
            groupSwitchingStore.set(false);
        }
    });

    test('declining the confirmation starts nothing', async () => {
        confirmAction.mockResolvedValueOnce(false);
        await runRolloutCommand('search fast');
        await waitFor(() => expect(confirmAction).toHaveBeenCalled());
        expect(startIDs).not.toHaveBeenCalled();
    });

    test('a command asks before replacing a running job', async () => {
        rolloutStore.set({ ...idleRollout(), running: true, kind: 'batch', total: 3 });
        confirmAction.mockResolvedValueOnce(false);
        await runRolloutCommand('fast');
        expect(startRollout).not.toHaveBeenCalled();
        confirmAction.mockResolvedValueOnce(true);
        await runRolloutCommand('fast');
        expect(startRollout).toHaveBeenCalledTimes(1);
    });
});

describe('a stored rollout', () => {
    test('is a write to the library: its lists and statistics read it again', async () => {
        const { ensureRolloutEvents } = await import('../services/rolloutService.js');
        const { dbMutationCounterStore } = await import('../stores/uiStore.js');
        const { get: read } = await import('svelte/store');
        ensureRolloutEvents();
        let before = read(dbMutationCounterStore);
        handlers['rollout:done']({ job: 99, positionId: 7, result: null, stored: false });
        expect(read(dbMutationCounterStore)).toBe(before);
        handlers['rollout:done']({ job: 99, positionId: 7, result: null, stored: true });
        expect(read(dbMutationCounterStore)).toBe(before + 1);
        before = read(dbMutationCounterStore);
        handlers['rollout-batch:done']({ job: 100, total: 5, rolledOut: 4, refused: 1, failed: 0, signature: 's' });
        expect(read(dbMutationCounterStore)).toBe(before + 1);
        before = read(dbMutationCounterStore);
        handlers['rollout-batch:cancelled']({ job: 101, total: 5, rolledOut: 2 });
        expect(read(dbMutationCounterStore)).toBe(before + 1);
    });
});
