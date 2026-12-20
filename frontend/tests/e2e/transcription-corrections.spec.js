/**
 * Les corrections qui touchent plus d'une Action : changer de camp d'ici à la fin de la partie, au
 * clic droit.
 */

import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { installTranscriptionEngine, sentGestures, sentKinds } from './helpers/transcriptionDraft.js';

const panel = '#transcriptionPanel';

/** @param {import('@playwright/test').Page} page */
async function open(page) {
    await installWailsMock(page, openLibraryMock());
    await installTranscriptionEngine(page);
    await page.goto('/');
    await page.locator('[data-testid="tab-transcription"]').click();
    await page.locator(`${panel} tbody tr`).first().click();
    await expect(page.locator(`${panel} .draft-bar`)).toBeVisible();
}

test('clic droit sur un coup : changer de camp jusqu’à la fin de la partie', async ({ page }) => {
    await open(page);
    await page.locator(`${panel} .transcript-col [data-index="4"]`).first().click({ button: 'right' });
    const entry = page.locator('.context-menu').getByText('Change side from here to the end of the game');
    await expect(entry).toBeVisible();
    await entry.click();
    await expect.poll(() => sentKinds(page)).toEqual(['cursor_to', 'flip_onward']);
    expect((await sentGestures(page))[0].At).toBe(4);
});
