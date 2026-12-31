/**
 * StatusBar.svelte: store mutations reach the DOM, the command line, and the blunder link.
 */

import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, cleanup, fireEvent, waitFor } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';

const countPositions = vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve(12));
// The full-surface mock: StatusBar starts the background match-stats fill once a library is
// loaded, and a binding missing from a partial mock would reject outside any test.
vi.mock('../../wailsjs/go/database/Database.js', async () => {
    const { createDatabaseMock } = await import('../__mocks__/wails.js');
    return createDatabaseMock({
        LoadCommandHistory: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve([])),
        GetDatabaseStatsEstimate: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve({ position_count: 10, match_count: 1, blunder_count: 340, approximate: [] })),
        GetLibrarySettings: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve({ errorThresholdMP: 80, blunderThresholdMP: 175 })),
        CountPositionsByFilters: (/** @type {any[]} */ ...a) => countPositions(...a),
        CountPositions: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve(10)),
        ListPositionIDs: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve([])),
        LoadDocumentReleve: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve('{}')),
        DocumentSheet: vi.fn((/** @type {unknown[]} */ ..._args) =>
            Promise.resolve([
                { rank: 1, state: 'sure' },
                { rank: 2, state: 'to-verify' },
                { rank: 3, state: 'uncertain', verified: true }
            ])
        )
    });
});
vi.mock('../../wailsjs/go/gui/App.js', () => ({
    ListJobs: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve([])),
    JobCores: vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve(null))
}));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({ EventsOn: vi.fn((/** @type {unknown[]} */ ..._args) => () => {}) }));
const processCommand = vi.fn();
vi.mock('../commandProcessor.js', () => ({ processCommand: (/** @type {any[]} */ ...a) => processCommand(...a) }));

// Loaded first, alone: StatusBar's graph imports these bindings from several modules at once,
// and two concurrent first loads would each run the async factory and wait on each other.
import '../../wailsjs/go/database/Database.js';
import { EventsOn } from '../../wailsjs/runtime/runtime.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { positionsStore, matchContextStore } from '../stores/positionStore.js';
import { refreshLibraryCounts } from '../stores/libraryCountsStore.js';
import { libraryRereadStore } from '../stores/groupActivityStore.js';
import StatusBar from '../components/StatusBar.svelte';
import { statusBarTextStore, currentPositionIndexStore, showCommandInputStore, commandTextStore } from '../stores/uiStore.js';
import { jobsStore, jobsPanelOpenStore } from '../stores/jobsStore.js';
import { commandHistoryStore } from '../stores/commandHistoryStore.js';
import { LoadCommandHistory } from '../../wailsjs/go/database/Database.js';

// ── Helpers ──────────────────────────────────────────────────────────────────

/** Stub de position minimal satisfaisant les gardes de StatusBar. */
function makePosition(overrides = {}) {
    return {
        cube: { owner: -1, value: 0 },
        score: [-1, -1],
        move_type: 'checker',
        game_number: 1,
        ...overrides
    };
}

function resetStores() {
    statusBarTextStore.set('');
    currentPositionIndexStore.set(0);
    positionsStore.set([]);
    showCommandInputStore.set(false);
    commandHistoryStore.set([]);
    commandTextStore.set('');
    matchContextStore.set({
        isMatchMode: false,
        matchID: null,
        movePositions: [],
        currentIndex: 0,
        player1Name: '',
        player2Name: ''
    });
}

// ── Suite ────────────────────────────────────────────────────────────────────

describe('StatusBar — réactivité', () => {
    beforeEach(resetStores);
    afterEach(cleanup);

    // ── Test 1 : rendu initial ───────────────────────────────────────────────
    test('T1 — rendu initial : texte de statut visible dans le DOM', () => {
        statusBarTextStore.set('Ready');
        render(StatusBar);

        // La valeur initiale du store doit apparaître dans .info-message
        expect(screen.getByText('Ready')).toBeInTheDocument();
    });

    // ── Test 2 : réactivité du texte ─────────────────────────────────────────
    test('T2 — mutation de statusBarTextStore reflétée dans le DOM', async () => {
        statusBarTextStore.set('Initial text');
        render(StatusBar);

        statusBarTextStore.set('Hello world');
        await tick();

        expect(screen.getByText('Hello world')).toBeInTheDocument();
    });

    // ── Test 3 : réactivité du compteur de positions ─────────────────────────
    test('T3 — mutation de positionsStore + currentPositionIndexStore affiche X / N', async () => {
        render(StatusBar);

        positionsStore.set([makePosition(), makePosition(), makePosition()]);
        currentPositionIndexStore.set(1); // index 1 → affiche "2 / 3"
        await tick();

        // .position-info doit afficher "2 / 3"
        const posInfo = document.querySelector('.position-info');
        expect(posInfo).not.toBeNull();
        expect(must(posInfo).textContent.trim()).toBe('2 / 3');
    });

    test.each(['done', 'cancelled', 'error'])('a batch %s has the position on screen read again', (end) => {
        render(StatusBar);
        const heard = must(vi.mocked(EventsOn).mock.calls.findLast(([name]) => name === `gammonnet-batch:${end}`))[1];
        const before = get(libraryRereadStore);
        heard({ evaluated: 2, refused: 0, failed: 0, engine: 'Grebe', group: 0 });
        expect(get(libraryRereadStore)).toBe(before + 1);
    });

    test('a batch names its engine, with its rollout, and says the built-in table first', () => {
        render(StatusBar);
        const done = must(vi.mocked(EventsOn).mock.calls.findLast(([name]) => name === 'gammonnet-batch:done'))[1];
        done({ evaluated: 2, refused: 1, failed: 0, engine: 'Grebe' });
        expect(get(statusBarTextStore)).toMatchObject({ i18nKey: 'eval.batchDone', i18nParams: { engine: 'Grebe', refused: 1 } });
        done({ evaluated: 2, refused: 0, failed: 0, engine: 'Grebe', rollout: 'fast' });
        expect(get(statusBarTextStore)).toMatchObject({ i18nKey: 'eval.batchDone', i18nParams: { engine: 'Grebe Rollout (Fast)' } });
        done({ evaluated: 2, builtInMet: 2, refused: 1, refusedRange: 1, failed: 0, engine: 'Grebe' });
        expect(get(statusBarTextStore)).toMatchObject({ i18nKey: 'eval.batchDoneBuiltInMet', i18nParams: { builtInMet: 2, refused: 1 } });
    });

    test('un lot relancé sans rien à faire le dit, sans compte nul', () => {
        render(StatusBar);
        const done = must(vi.mocked(EventsOn).mock.calls.findLast(([name]) => name === 'gammonnet-batch:done'))[1];
        done({ evaluated: 0, refused: 0, failed: 0, caughtUp: true, engine: 'Grebe' });
        expect(get(statusBarTextStore)).toMatchObject({ i18nKey: 'calculs.nothingLeft' });
    });

    // ── Test 4 : latence de mise à jour ──────────────────────────────────────

    // ── Test 5 : canari de régression (deux mutations successives) ───────────

    // ── Test 6 : showCommandInputStore true → LoadCommandHistory + input visible ──
    test('T6 — showCommandInputStore.set(true) → LoadCommandHistory appelée et input affiché', async () => {
        vi.mocked(LoadCommandHistory).mockClear();
        render(StatusBar);

        showCommandInputStore.set(true);
        await tick();

        expect(LoadCommandHistory).toHaveBeenCalledOnce();
        expect(document.querySelector('.command-input')).toBeInTheDocument();
    });

    test("T6b — la ligne de commande prend le focus sans attendre l'historique", async () => {
        // Keys typed right after Space must land in the input while the history is still loading.
        vi.mocked(LoadCommandHistory).mockImplementationOnce(() => new Promise(() => {}));
        render(StatusBar);

        showCommandInputStore.set(true);
        await tick();
        await tick();

        expect(document.activeElement).toBe(document.querySelector('.command-input'));
    });

    // ── Test 7 : showCommandInputStore false → input masqué ─────────────────
    test('T7 — showCommandInputStore.set(false) → input absent du DOM', async () => {
        showCommandInputStore.set(true);
        render(StatusBar);
        await tick();

        expect(document.querySelector('.command-input')).toBeInTheDocument();

        showCommandInputStore.set(false);
        await tick();

        expect(document.querySelector('.command-input')).not.toBeInTheDocument();
    });

    // ── Test 8 : mutation commandHistoryStore → ArrowUp navigue dans le nouvel historique ──
    test('T8 — mutation de commandHistoryStore reflétée dans la navigation ArrowUp (pas de closure stale)', async () => {
        showCommandInputStore.set(true);
        const { container } = render(StatusBar);
        await tick();

        /** @type {any} */ (commandHistoryStore).set(['cmd_new', 'cmd_old']);
        await tick();

        const input = container.querySelector('.command-input');
        fireEvent.keyDown(must(input), { code: 'ArrowUp' });
        await tick();

        expect(get(commandTextStore)).toBe('cmd_new');
    });

    // ── Test 9 : aria-live est scopé au message, pas à toute la barre (#204) ──
    test('T9 — role="status"/aria-live vivent sur .info-message, pas sur .status-bar', () => {
        statusBarTextStore.set('Ready');
        const { container } = render(StatusBar);

        const bar = container.querySelector('.status-bar');
        expect(must(bar).getAttribute('role')).toBeNull();
        expect(must(bar).getAttribute('aria-live')).toBeNull();

        const message = container.querySelector('.info-message');
        expect(must(message).getAttribute('role')).toBe('status');
        expect(must(message).getAttribute('aria-live')).toBe('polite');
    });

    test('aucun reste de commentaire dans le texte de la barre', async () => {
        const { container } = render(StatusBar);
        await tick();
        expect(container.textContent).not.toContain('-->');
    });

    test('puce Calculs : une seule, avec les comptes, et un clic ouvre le panneau', async () => {
        const job = { ended: 0, yielded: false, kind: 'rollout', label: 'x', library: 0, priority: 'requested', done: 1, total: 4, position: 0, pausable: true, cancelable: true };
        jobsStore.set([
            { ...job, id: 1, state: 'running' },
            { ...job, id: 2, state: 'waiting', position: 1 }
        ]);
        render(StatusBar);
        await tick();
        const chip = screen.getByTestId('jobs-chip');
        expect(chip.textContent).toContain('1');
        expect(screen.queryByTestId('jobs-chip-yielded')).toBeNull();
        jobsStore.set([
            { ...job, id: 1, state: 'running', yielded: true },
            { ...job, id: 2, state: 'waiting', position: 1 }
        ]);
        await tick();
        expect(screen.getByTestId('jobs-chip-yielded')).toBeTruthy();
        // A paused task is neither at work nor waiting.
        jobsStore.set([
            { ...job, id: 1, state: 'running' },
            { ...job, id: 2, state: 'paused', position: 1 }
        ]);
        await tick();
        expect(screen.getByTestId('jobs-chip-paused').textContent).toContain('1');
        expect(chip.textContent).toMatch(/\b0\b/);
        await fireEvent.click(chip);
        expect(get(jobsPanelOpenStore)).toBe(true);
        await fireEvent.click(chip);
        expect(get(jobsPanelOpenStore)).toBe(false);
        // An analysis already looked at leaves a way back to its result.
        jobsStore.set([{ ...job, id: 3, kind: 'analysis', state: 'done', ended: 1 }]);
        await tick();
        expect(screen.getByTestId('jobs-chip-last')).toBeTruthy();
        jobsStore.set([]);
        await tick();
        expect(screen.queryByTestId('jobs-chip')).toBeNull();
    });

    test("puce de la vérification de document inachevée : ce qui reste à traiter, et Fermer l'oublie", async () => {
        localStorage.setItem('blunderdb.documentImport.resume', JSON.stringify({ path: '/docs/livre.pdf', title: 'Livre', rank: 2 }));
        render(StatusBar);
        const chip = await screen.findByTestId('document-resume-chip');
        expect(chip.textContent).toContain('Livre');
        expect(chip.textContent).toContain('1');
        await fireEvent.click(/** @type {HTMLElement} */ (chip.querySelectorAll('button')[1]));
        expect(screen.queryByTestId('document-resume-chip')).toBeNull();
        expect(localStorage.getItem('blunderdb.documentImport.resume')).toBeNull();
    });
});

beforeEach(() => {
    processCommand.mockClear();
    countPositions.mockClear();
});
afterEach(() => {
    cleanup();
    positionsStore.setIds([]);
});

describe('StatusBar — lien des blunders', () => {
    test('le clic lance la recherche au seuil de la bibliothèque', async () => {
        databasePathStore.set('/tmp/x.db');
        render(StatusBar);
        await waitFor(() => screen.getByTitle(/175/));
        const link = screen.getByTestId('count-blunders-total');
        await fireEvent.click(link);
        expect(processCommand).toHaveBeenCalledWith('s E>175');
    });

    test("une liste qui n'est pas la bibliothèque montre ses blunders puis le total", async () => {
        databasePathStore.set('/tmp/x.db');
        positionsStore.setIds([3, 4, 5]);
        await refreshLibraryCounts();
        render(StatusBar);
        const link = await waitFor(() => screen.getByTestId('count-blunders'));
        await waitFor(() => expect(link.textContent).toContain('12 / 340'));
        expect(countPositions).toHaveBeenCalledWith({ moveErrorFilter: 'E>175', restrictToPositionIDs: '3,4,5' });
        expect(screen.getByTestId('count-blunders-list').getAttribute('title')).toMatch(/12.*175/);
        expect(screen.getByTestId('count-blunders-total').getAttribute('title')).toMatch(/340.*175/);
    });

    test('les deux chiffres lancent deux recherches distinctes', async () => {
        databasePathStore.set('/tmp/x.db');
        positionsStore.setIds([3, 4, 5]);
        await refreshLibraryCounts();
        render(StatusBar);
        const list = await waitFor(() => screen.getByTestId('count-blunders-list'));
        await fireEvent.click(list);
        expect(processCommand).toHaveBeenLastCalledWith('ss E>175');
        await fireEvent.click(screen.getByTestId('count-blunders-total'));
        expect(processCommand).toHaveBeenLastCalledWith('s E>175');
        expect(processCommand).toHaveBeenCalledTimes(2);
    });

    test('la bibliothèque entière ne montre que le total', async () => {
        databasePathStore.set('/tmp/x.db');
        const { openLibrary } = await import('../stores/positionStore.js');
        await openLibrary();
        await refreshLibraryCounts();
        render(StatusBar);
        const link = await waitFor(() => screen.getByTestId('count-blunders-total'));
        expect(link.textContent).toContain('340');
        expect(screen.queryByTestId('count-blunders-list')).toBeNull();
    });
});

describe("StatusBar — témoin de l'assistant", () => {
    afterEach(async () => {
        cleanup();
        const { transcriptionAssistProgressStore } = await import('../stores/transcriptionStore.js');
        transcriptionAssistProgressStore.set(null);
    });

    test('hors de la Transcription, il dit où en est la lecture et y ramène', async () => {
        const { activeTabStore } = await import('../stores/uiStore.js');
        const { transcriptionAssistProgressStore } = await import('../stores/transcriptionStore.js');
        activeTabStore.set('position');
        transcriptionAssistProgressStore.set({ stage: 'dice', part: 'read', done: 50, total: 100, durationMs: 60_000, id: 1, key: 'k' });
        render(StatusBar);
        const chip = await waitFor(() => screen.getByTestId('status-assist'));
        expect(chip.textContent).toMatch(/\d+ %/);
        await fireEvent.click(chip);
        expect(get(activeTabStore)).toBe('transcription');
        await tick();
        expect(screen.queryByTestId('status-assist')).toBeNull();
    });
});
