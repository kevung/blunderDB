/**
 * Les Propositions de l'assistant dans le panneau de transcription (ADR-0126) : un brouillon
 * importé avec elles les montre marquées, compte les douteuses, va de l'une à l'autre au clavier,
 * accepte ou retire en bloc par des gestes ordinaires, et avertit à Terminer. Sans Proposition,
 * rien de tout cela n'est à l'écran.
 */

import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { installTranscriptionEngine, resetGestures, sentGestures } from './helpers/transcriptionDraft.js';

const ASSIST = {
    5: { state: 'sure', reason: 'Pions lus nettement' },
    6: { state: 'check', reason: 'Deux lectures proches' },
    8: { state: 'uncertain', reason: 'Plateau caché' },
    9: { state: 'check', reason: 'Pion hors cadre' }
};

/**
 * @param {import('@playwright/test').Page} page
 * @param {Record<number, {state: string, reason?: string}>} assist
 * @param {number} cursor
 */
async function openDraft(page, assist, cursor = 0) {
    await installWailsMock(page, openLibraryMock({ config: { GetPanelPosition: 'bottom' } }));
    await installTranscriptionEngine(page, { assist, cursor });
    await page.goto('/');
    await page.locator('[data-testid="tab-transcription"]').click();
    await page.locator('#transcriptionPanel tbody tr').first().click();
    await expect(page.locator('#transcriptionPanel .draft-bar')).toBeVisible();
}

test('un brouillon importé avec des Propositions : états, compte, navigation du doute', async ({ page }) => {
    await openDraft(page, ASSIST);
    const strip = page.locator('[data-testid="assist-strip"]');
    await expect(strip).toBeVisible();
    await expect(page.locator('[data-testid="assist-doubtful"]')).toContainText('3');
    await expect(page.locator('#transcriptionPanel .cell[data-assist="sure"]')).toHaveCount(1);
    await expect(page.locator('#transcriptionPanel .cell[data-assist="check"]')).toHaveCount(2);
    await expect(page.locator('#transcriptionPanel .cell[data-assist="uncertain"]')).toHaveCount(1);
    await expect(page.locator('#transcriptionPanel .cell[data-index="6"]')).toHaveAttribute('title', /Deux lectures proches/);

    await resetGestures(page);
    await page.locator('#transcriptionPanel').focus();
    await page.keyboard.press('u');
    await expect.poll(async () => (await sentGestures(page)).map((g) => `${g.Kind}:${g.At}`)).toEqual(['cursor_to:6']);
    await page.keyboard.press('u');
    await expect.poll(async () => (await sentGestures(page)).at(-1)?.At).toBe(8);
    await page.keyboard.press('Shift+U');
    await expect.poll(async () => (await sentGestures(page)).at(-1)?.At).toBe(6);
    await expect(page.locator('[data-testid="transcription-mode"]')).toHaveAttribute('data-proposal', 'check');

    await resetGestures(page);
    await page.locator('[data-testid="assist-doubtful"]').click();
    await expect.poll(async () => (await sentGestures(page)).at(-1)?.Kind).toBe('cursor_to');
});

test('accepter jusqu’ici et tout retirer : un geste chacun ; Terminer avertit', async ({ page }) => {
    await openDraft(page, ASSIST, 6);
    await resetGestures(page);
    await page.locator('[data-testid="assist-accept-upto"]').click();
    await expect.poll(async () => await sentGestures(page)).toEqual([{ Kind: 'assist_accept', To: 7 }]);
    await resetGestures(page);
    await page.locator('[data-testid="assist-withdraw-all"]').click();
    await expect.poll(async () => await sentGestures(page)).toEqual([{ Kind: 'assist_withdraw', At: 0, To: 10 }]);

    await page.locator('#transcriptionPanel .bar-exit .primary-btn').click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toContainText('4');
    await expect(dialog).toContainText('3');
});

test('sans Proposition : ni ligne d’aide, ni marque, et la touche u reste libre', async ({ page }) => {
    await openDraft(page, {});
    await expect(page.locator('[data-testid="assist-strip"]')).toHaveCount(0);
    await expect(page.locator('#transcriptionPanel [data-assist]')).toHaveCount(0);
    await resetGestures(page);
    await page.locator('#transcriptionPanel').focus();
    await page.keyboard.press('u');
    expect(await sentGestures(page)).toEqual([]);
});
