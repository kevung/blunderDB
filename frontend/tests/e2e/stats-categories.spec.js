/**
 * stats-categories.spec.js — les catégories mesurables du panneau Stats
 *
 * Tableau de bord : liste étiquetée, lignes masquées dépliables, case « Viser » qui remplit la
 * jauge de l'objectif, comptes qui ouvrent leurs positions. Ventilations : la matrice.
 */

import { test, expect } from '@playwright/test';
import { installWailsMock, getWailsCalls } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { showcaseStatsResult } from './helpers/showcase.js';
import { showcasePlayerNames } from './helpers/showcasePlayers.js';

const exact = { Exact: true, Precision: 1, Doubtful: 0, Judged: 0 };
const group = (over) => ({ Decisions: 120, Errors: 9, PR: 6, Contribution: 0.4, CI: 0.1, BasePR: 7, Excess: 0.05, Precision: exact, Hidden: [], ...over });
const categories = {
    NumDecisions: 1000,
    ThresholdMP: 50,
    MinErrors: 5,
    MinPrecision: 0.85,
    PR: 5.2,
    BasePR: 6.9,
    BaseDecisions: 90000,
    Ratio: 0.75,
    GameType: '',
    Groups: [
        group({ Key: 'fam:h1s0|checker:blots', Axis: 'fam', Structure: 'h1s0', Kind: 'checker', Theme: 'blots', Precision: { Exact: false, Precision: 1, Doubtful: 0.2, Judged: 15 } }),
        group({
            Key: 'fam:bar_self|checker:gammon',
            Axis: 'fam',
            Structure: 'bar_self',
            Kind: 'checker',
            Theme: 'gammon',
            Precision: { Exact: false, Precision: 0.8, Doubtful: 0.2, Judged: 15 },
            Hidden: ['precision']
        }),
        group({ Key: 'cell:race|even', Axis: 'cell', Structure: 'race', PipBand: 'even' })
    ],
    Plans: [{ GameType: 'holding', Errors: 30, Precision: { Exact: false, Precision: 0.93, Doubtful: 0.29, Judged: 24 } }],
    Matches: [
        { MatchID: 1, Date: '2025-01-01', Decisions: 50, SumErrorMP: 600, PR: 6, RollingPR: 6 },
        { MatchID: 2, Date: '2025-01-08', Decisions: 50, SumErrorMP: 400, PR: 4, RollingPR: 5 }
    ],
    Trend: { SlopePerWeek: -1, From: '2025-01-01', To: '2025-01-08', Matches: 2 }
};

test.beforeEach(async ({ page }) => {
    await installWailsMock(
        page,
        openLibraryMock({ database: { ComputeStats: showcaseStatsResult, GetAllPlayerNames: showcasePlayerNames, GetPlayerTable: [], ComputeCategoryStats: categories, CategoryPositionIDs: [1, 2] } })
    );
    await page.goto('/');
    await expect(page.getByTestId('status-bar')).toContainText('3 / 3');
    await page.getByTestId('tab-stats').click();
});

test('la liste étiquetée cache l’imprécis, vise une faiblesse et ouvre ses positions', async ({ page }) => {
    const list = page.getByTestId('stats-categories');
    await expect(list.getByTestId('cat-row')).toHaveCount(1);
    await list.getByTestId('cat-hidden-toggle').click();
    await expect(list.getByTestId('cat-row')).toHaveCount(2);

    await list.getByTestId('cat-aim').first().check();
    await expect(page.getByTestId('cat-aimed')).toContainText('0.050');

    await list.getByTestId('cat-errors').first().click();
    await expect.poll(async () => (await getWailsCalls(page, 'CategoryPositionIDs')).length).toBe(1);
});

test('la matrice structure × écart de pips est dans Ventilations', async ({ page }) => {
    await page.locator('.stats-panel [role="tab"]', { hasText: 'Breakdowns' }).click();
    await expect(page.getByTestId('cat-matrix')).toBeVisible();
    await expect(page.getByTestId('cat-cell-errors')).toHaveCount(1);
});
