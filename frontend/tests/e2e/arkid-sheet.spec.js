/**
 * arkid-sheet.spec.js — the ArkID in the bar above the board and its sheet: `arkid ?` opens the
 * sheet on the position shown, the pill copies, and hovering one of its letters marks the board.
 */

import { test, expect } from '@playwright/test';
import { installWailsMock, getWailsCalls } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';

const ARKID = '[34]65:x2(ySQmLhfA)S3Qm3L3hf3';

test.beforeEach(async ({ page }) => {
    await installWailsMock(
        page,
        openLibraryMock({
            config: { GetArkIDDisplay: { bar: 'always', form: 'compact', labels: 'numbers' } },
            app: { ArkID: ARKID },
            runtime: { ClipboardSetText: true }
        })
    );
    await page.goto('/');
    await expect(page.getByTestId('status-bar')).toContainText('3 / 3');
});

test('`arkid ?` opens the sheet on the position shown', async ({ page }) => {
    await page.keyboard.press('Space');
    await page.locator('.command-input').fill('arkid ?');
    await page.keyboard.press('Enter');
    const sheet = page.getByTestId('arkid-sheet');
    await expect(sheet).toBeVisible();
    await expect(page.getByTestId('arkid-sheet-compact')).toHaveText(ARKID);
    await expect(sheet).toContainText('Armadillo');
    await expect(sheet).toContainText('Zebra');
});

test('the pill shows the ArkID, copies it and opens the sheet', async ({ page }) => {
    const pill = page.getByTestId('arkid-pill');
    await expect(pill).toContainText(ARKID);

    await pill.locator('[data-letter="y"]').first().hover();
    await expect(pill.locator('.hl')).toHaveCount(1);

    await pill.getByRole('button', { name: ARKID }).click();
    await expect(page.getByTestId('status-bar')).toContainText('ArkID copied');
    expect((await getWailsCalls(page, 'ArkID')).some((c) => c.args[1] === false)).toBe(true);

    await pill.getByRole('button', { name: 'ArkID sheet' }).click();
    await expect(page.getByTestId('arkid-sheet')).toBeVisible();
});
