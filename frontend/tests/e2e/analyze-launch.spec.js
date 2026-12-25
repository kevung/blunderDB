/**
 * analyze-launch.spec.js
 *
 * D'un match de la liste au résultat de son analyse : le menu contextuel, la fenêtre de
 * lancement, ce que le moteur reçoit, puis le compte des erreurs qui ouvre ses positions.
 */

import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';

const detail = { engine: 'Grebe', level: 'Smart', cover: 'missing', evaluated: 3, errors: 1, refused: 0, refusedBeaver: 0, refusedTable: 0, refusedRange: 0, refusedOther: 0, failed: 0 };
const ended = {
    id: 4,
    kind: 'analysis',
    label: 'Ann – Bob',
    library: 1,
    priority: 'requested',
    state: 'done',
    done: 3,
    total: 3,
    position: 0,
    yielded: false,
    pausable: false,
    cancelable: false,
    detail
};

test('the command opens the launch on the list browsed', async ({ page }) => {
    await installWailsMock(page, openLibraryMock({ app: { AnalysisScopeIDs: [1, 2], StartAnalysis: 4 } }));
    await page.goto('/');
    await page.keyboard.press('Space');
    await page.keyboard.type('analyze');
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('analyze-form')).toBeVisible();
    await expect(page.getByTestId('analyze-count')).toHaveText('2');
    await expect(page.getByTestId('analyze-time')).toHaveCount(0);
    await expect(page.getByTestId('analyze-go')).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('analyze-form')).toHaveCount(0);
});

test('an ended analysis opens the errors it found', async ({ page }) => {
    await installWailsMock(page, openLibraryMock({ app: { ListJobs: [ended], AnalysisIDs: [2] } }));
    await page.goto('/');
    await page.keyboard.press('Space');
    await page.keyboard.type('jobs');
    await page.keyboard.press('Enter');
    await page.getByTestId('job-part-errors').click();
    const status = page.getByTestId('status-bar');
    await expect(status).toContainText('1 / 1');
    await expect(page.getByTestId('jobs-panel')).toBeVisible();

    await page.keyboard.press('Escape');
    await expect(status).not.toContainText('1 / 1');
});
