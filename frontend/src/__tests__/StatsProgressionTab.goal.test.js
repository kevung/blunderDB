/**
 * StatsProgressionTab.goal.test.js — l'objectif de progression, monté dans le
 * vrai composant : relu à l'ouverture, tracé en ligne de cible sur le graphique
 * par match, et l'échec d'un enregistrement s'affiche au lieu de se taire.
 */

import { describe, test, expect, vi, afterEach } from 'vitest';
import { render, cleanup, screen, fireEvent } from '@testing-library/svelte';

/** @type {any} */
let lastScatterConfig = null;

class FakeChart {
    constructor(/** @type {HTMLCanvasElement} */ _canvas, /** @type {any} */ config) {
        if (config.type !== 'line') lastScatterConfig = config;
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
import { partial } from './helpers/partial.js';

const RESULT = /** @type {any} */ (
    partial({
        PerTournament: [],
        PerMatch: [
            { ID: 10, Date: '2025-01-15T12:00:00Z', PR: 3.2, MWC: 0.019, NumDecisions: 40 },
            { ID: 11, Date: '2025-02-20T15:30:00Z', PR: 5.0, MWC: 0.031, NumDecisions: 28 }
        ]
    })
);

async function until(/** @type {() => any} */ cond) {
    for (let i = 0; i < 50; i++) {
        if (cond()) return;
        await new Promise((r) => setTimeout(r, 0));
    }
    throw new Error('condition never met');
}

afterEach(() => {
    cleanup();
    lastScatterConfig = null;
    vi.clearAllMocks();
});

describe('StatsProgressionTab — objectif', () => {
    test("relit l'objectif enregistré et trace la ligne de cible", async () => {
        db.LoadGoal.mockResolvedValue({ target: 4, weeks: 8, setAt: '2025-01-01' });
        render(StatsProgressionTab, { props: { result: RESULT, metric: 'pr' } });

        await until(() => lastScatterConfig?.data.datasets.length === 2);
        const line = lastScatterConfig.data.datasets[1];
        expect(line.data.map((/** @type {any} */ p) => p.y)).toEqual([4, 4]);
        expect(line.showLine).toBe(true);
    });

    test('sans objectif, pas de ligne de cible', async () => {
        db.LoadGoal.mockResolvedValue(null);
        render(StatsProgressionTab, { props: { result: RESULT, metric: 'pr' } });
        await until(() => lastScatterConfig);
        expect(lastScatterConfig.data.datasets).toHaveLength(1);
    });

    test("un enregistrement refusé affiche l'erreur et laisse le formulaire ouvert", async () => {
        db.LoadGoal.mockResolvedValue(null);
        db.SaveGoal.mockRejectedValue(new Error('boom'));
        render(StatsProgressionTab, { props: { result: RESULT, metric: 'pr' } });

        await fireEvent.click(await screen.findByText(/set a goal/i));
        await fireEvent.click(screen.getByText('Apply'));

        const alert = await screen.findByRole('alert');
        expect(alert.textContent).toContain('boom');
        expect(screen.getByLabelText(/weeks/i)).toBeTruthy();
    });
});
