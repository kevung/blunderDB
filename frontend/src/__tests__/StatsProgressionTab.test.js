/**
 * The real StatsProgressionTab (chart.js mocked out): its datasets, its click and drill-down
 * wiring, and the progression goal (read at mount, drawn as a target line, a refused save shown).
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, screen, fireEvent } from '@testing-library/svelte';

/** @type {any} */
let lastLineConfig = null;
/** @type {any} */
let lastScatterConfig = null;

class FakeChart {
    constructor(/** @type {HTMLCanvasElement} */ canvas, /** @type {any} */ config) {
        if (config.type === 'line') lastLineConfig = config;
        else lastScatterConfig = config;
    }
    destroy() {}
}

vi.mock('../components/stats/charts/chartjs.js', () => ({
    loadChart: () => Promise.resolve(FakeChart)
}));

vi.mock('../services/positionLoader.js', () => ({
    loadPositionsFromTournament: vi.fn(),
    loadPositionsFromMatch: vi.fn(),
    openTournamentInPanel: vi.fn(),
    openMatchInPanel: vi.fn()
}));

const db = vi.hoisted(() => ({
    LoadGoal: vi.fn(),
    SaveGoal: vi.fn(),
    ClearGoal: vi.fn()
}));
vi.mock('../../wailsjs/go/database/Database.js', () => db);

import StatsProgressionTab from '../components/stats/StatsProgressionTab.svelte';
import { loadPositionsFromTournament, openTournamentInPanel, openMatchInPanel } from '../services/positionLoader.js';
import { partial } from './helpers/partial.js';

/** @typedef {import('../stores/statsStore.js').StatsResult} statsResult_T */
const statsResult = /** @type {(v: import('./helpers/partial.js').DeepPartial<statsResult_T>) => statsResult_T} */ (partial);

beforeEach(() => db.LoadGoal.mockResolvedValue(null));

afterEach(() => {
    cleanup();
    lastLineConfig = null;
    lastScatterConfig = null;
    vi.clearAllMocks();
});

/** Poll until a chart has been constructed. */
async function waitFor(/** @type {() => any} */ getConfig) {
    for (let i = 0; i < 50; i++) {
        if (getConfig()) return;
        await new Promise((r) => setTimeout(r, 0));
    }
    throw new Error('chart was never constructed');
}

const TOURNAMENTS = [
    { ID: 1, Name: 'Open de Paris', Date: '2025-01-10', PR: 3.5, MWC: 0.021, NumDecisions: 120 },
    { ID: 2, Name: 'Monte Carlo BG', Date: '2025-04-05', PR: 2.8, MWC: 0.017, NumDecisions: 95 },
    { ID: 3, Name: 'World Cup 2025', Date: '2025-09-20', PR: 4.1, MWC: 0.025, NumDecisions: 200 }
];

const MATCHES = [
    { ID: 10, Date: '2025-01-15T12:00:00Z', PlayerName: 'Alice', PR: 3.2, MWC: 0.019, NumDecisions: 40 },
    { ID: 11, Date: '2025-02-20T15:30:00Z', PlayerName: 'Bob', PR: 5.0, MWC: 0.031, NumDecisions: 28 }
];

const RESULT = statsResult({ PerTournament: TOURNAMENTS, PerMatch: MATCHES });

describe('StatsProgressionTab — empty state', () => {
    test('no result: shows the empty-state message, no chart built', async () => {
        render(StatsProgressionTab, { props: { result: null, metric: 'pr' } });
        expect(screen.getByText(/no data for the filtered period/i)).toBeTruthy();
        await new Promise((r) => setTimeout(r, 0));
        expect(lastLineConfig).toBeNull();
    });

    test('empty tournaments and matches: also treated as empty', async () => {
        render(StatsProgressionTab, { props: { result: statsResult({ PerTournament: [], PerMatch: [] }), metric: 'pr' } });
        expect(screen.getByText(/no data for the filtered period/i)).toBeTruthy();
    });
});

describe('StatsProgressionTab — tournament line chart', () => {
    test('renders the real PR values and truncated labels', async () => {
        render(StatsProgressionTab, { props: { result: RESULT, metric: 'pr' } });
        await waitFor(() => lastLineConfig);

        expect(lastLineConfig.data.labels).toEqual(['Open de Paris', 'Monte Carlo BG', 'World Cup 2025']);
        expect(lastLineConfig.data.datasets[0].data).toEqual([3.5, 2.8, 4.1]);
        expect(lastLineConfig.data.datasets[0].label).toBe('PR');
    });

    test('switches to MWC values and label when metric=mwc', async () => {
        render(StatsProgressionTab, { props: { result: RESULT, metric: 'mwc' } });
        await waitFor(() => lastLineConfig);

        expect(lastLineConfig.data.datasets[0].data).toEqual([0.021, 0.017, 0.025]);
        expect(lastLineConfig.data.datasets[0].label).toBe('MWC loss');
    });

    test('clicking a tournament point opens a context menu whose actions drill down', async () => {
        render(StatsProgressionTab, { props: { result: RESULT, metric: 'pr' } });
        await waitFor(() => lastLineConfig);

        lastLineConfig.options.onClick({ native: { clientX: 10, clientY: 20 } }, [{ datasetIndex: 0, index: 1 }]);
        await new Promise((r) => setTimeout(r, 0));

        const openPositionsBtn = screen.getByText('Open positions');
        await fireEvent.click(openPositionsBtn);
        expect(loadPositionsFromTournament).toHaveBeenCalledWith(2);

        // Re-open the menu and use the other action this time.
        lastLineConfig.options.onClick({ native: { clientX: 10, clientY: 20 } }, [{ datasetIndex: 0, index: 0 }]);
        await new Promise((r) => setTimeout(r, 0));
        await fireEvent.click(screen.getByText('Open tournament'));
        expect(openTournamentInPanel).toHaveBeenCalledWith(1);
    });
});

describe('StatsProgressionTab — single tournament fallback', () => {
    const single = statsResult({ PerTournament: [TOURNAMENTS[0]], PerMatch: [] });

    test('shows a card instead of a chart, with the PR value and grade', async () => {
        render(StatsProgressionTab, { props: { result: single, metric: 'pr' } });
        await new Promise((r) => setTimeout(r, 0));

        expect(screen.getByText('3.50')).toBeTruthy();
        expect(screen.getByText('Open de Paris')).toBeTruthy();
        expect(screen.getByText('Expert')).toBeTruthy();
        expect(lastLineConfig).toBeNull();
    });

    test('the card buttons drill down to the tournament', async () => {
        render(StatsProgressionTab, { props: { result: single, metric: 'pr' } });

        await fireEvent.click(screen.getByText('Open tournament'));
        expect(openTournamentInPanel).toHaveBeenCalledWith(1);

        await fireEvent.click(screen.getByText('Open positions'));
        expect(loadPositionsFromTournament).toHaveBeenCalledWith(1);
    });
});

describe('StatsProgressionTab — match scatter chart', () => {
    test('renders one point per match with clamped radii and the real PR values', async () => {
        render(StatsProgressionTab, { props: { result: RESULT, metric: 'pr' } });
        await waitFor(() => lastScatterConfig);

        expect(lastScatterConfig.data.datasets[0].data.map((/** @type {{ y: number }} */ p) => p.y)).toEqual([3.2, 5.0]);
        for (const r of lastScatterConfig.data.datasets[0].pointRadius) {
            expect(r).toBeGreaterThanOrEqual(4);
            expect(r).toBeLessThanOrEqual(12);
        }
    });

    test('clicking a match point opens a context menu whose actions drill down', async () => {
        render(StatsProgressionTab, { props: { result: RESULT, metric: 'pr' } });
        await waitFor(() => lastScatterConfig);

        lastScatterConfig.options.onClick({ native: { clientX: 5, clientY: 5 } }, [{ datasetIndex: 0, index: 0 }]);
        await new Promise((r) => setTimeout(r, 0));

        await fireEvent.click(screen.getByText('Open match'));
        expect(openMatchInPanel).toHaveBeenCalledWith(10);
    });
});

describe('StatsProgressionTab — match dates', () => {
    test('places each match on its UTC day, whatever text the backend sends; an undated match is left out', async () => {
        const result = statsResult({
            PerTournament: [],
            PerMatch: [
                { ID: 20, Date: '2025-05-17 00:00:00 +0000 UTC', PR: 3, MWC: 0.02, NumDecisions: 30 },
                { ID: 21, Date: '', PR: 9, MWC: 0.05, NumDecisions: 30 },
                { ID: 22, Date: '2025-06-01', PR: 4, MWC: 0.02, NumDecisions: 30 }
            ]
        });
        render(StatsProgressionTab, { props: { result, metric: 'pr' } });
        await waitFor(() => lastScatterConfig);

        expect(lastScatterConfig.data.datasets[0].data).toEqual([
            { x: Date.UTC(2025, 4, 17), y: 3 },
            { x: Date.UTC(2025, 5, 1), y: 4 }
        ]);
        lastScatterConfig.options.onClick({ native: { clientX: 5, clientY: 5 } }, [{ datasetIndex: 0, index: 1 }]);
        await new Promise((r) => setTimeout(r, 0));
        await fireEvent.click(screen.getByText('Open match'));
        expect(openMatchInPanel).toHaveBeenCalledWith(22);
    });
});

describe('StatsProgressionTab — grade legend', () => {
    test('renders all 6 grade bands', async () => {
        render(StatsProgressionTab, { props: { result: RESULT, metric: 'pr' } });
        const pills = document.querySelectorAll('.grade-pill');
        expect(pills).toHaveLength(6);
        expect(pills[0].textContent).toContain('World Class');
    });
});

const GOAL_RESULT = /** @type {any} */ (
    partial({
        PerTournament: [],
        PerMatch: [
            { ID: 10, Date: '2025-01-15T12:00:00Z', PR: 3.2, MWC: 0.019, NumDecisions: 40 },
            { ID: 11, Date: '2025-02-20T15:30:00Z', PR: 5.0, MWC: 0.031, NumDecisions: 28 }
        ]
    })
);

describe('StatsProgressionTab — objectif', () => {
    test("relit l'objectif enregistré et trace la ligne de cible", async () => {
        db.LoadGoal.mockResolvedValue({ target: 4, weeks: 8, setAt: '2025-01-01' });
        render(StatsProgressionTab, { props: { result: GOAL_RESULT, metric: 'pr' } });

        await waitFor(() => lastScatterConfig?.data.datasets.length === 2);
        const line = lastScatterConfig.data.datasets[1];
        expect(line.data.map((/** @type {any} */ p) => p.y)).toEqual([4, 4]);
        expect(line.showLine).toBe(true);
    });

    test('sans objectif, pas de ligne de cible', async () => {
        db.LoadGoal.mockResolvedValue(null);
        render(StatsProgressionTab, { props: { result: GOAL_RESULT, metric: 'pr' } });
        await waitFor(() => lastScatterConfig);
        expect(lastScatterConfig.data.datasets).toHaveLength(1);
    });

    test("un enregistrement refusé affiche l'erreur et laisse le formulaire ouvert", async () => {
        db.LoadGoal.mockResolvedValue(null);
        db.SaveGoal.mockRejectedValue(new Error('boom'));
        render(StatsProgressionTab, { props: { result: GOAL_RESULT, metric: 'pr' } });

        await fireEvent.click(await screen.findByText(/set a goal/i));
        await fireEvent.click(screen.getByText('Apply'));

        const alert = await screen.findByRole('alert');
        expect(alert.textContent).toContain('boom');
        expect(screen.getByLabelText(/weeks/i)).toBeTruthy();
    });
});
