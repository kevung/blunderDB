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
 * @param {{on: any[], off: any[]}} [decoded]
 */
async function openDraft(page, assist, cursor = 0, decoded = undefined) {
    await installWailsMock(page, openLibraryMock({ config: { GetPanelPosition: 'bottom' } }));
    await installTranscriptionEngine(page, { assist, cursor, decoded });
    await page.addInitScript(() => localStorage.setItem('blunderdb.transcription.assistantAvailable', 'on'));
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

test('accepter jusqu’ici s’arrête avant la première non sûre et y mène ; tout retirer ; Terminer avertit', async ({ page }) => {
    await openDraft(page, ASSIST, 8);
    await resetGestures(page);
    await page.locator('[data-testid="assist-accept-upto"]').click();
    // The 6th is the first not sure: the sure 5th is accepted, nothing past the 6th, and the cursor goes to it.
    await expect.poll(async () => (await sentGestures(page)).map((g) => `${g.Kind}:${g.To ?? g.At}`)).toEqual(['assist_accept:6', 'cursor_to:6']);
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

test('l’a priori du moteur : ses coups parcourus, le réglage éteint puis rallumé redécode', async ({ page }) => {
    const check = { state: 'check' };
    const prior = { state: 'check', reason: 'prior', seen: '13/10 6/5' };
    await page.addInitScript(() => localStorage.setItem('blunderdb.transcription.assistant', 'on'));
    await openDraft(page, {}, 0, { on: [check, prior, check, prior, check], off: [check, check, check, check, check] });
    // La demande que l'activation de l'assistant posera : la trace, et le rang d'où partir.
    await page.evaluate(async () => {
        const { transcriptionDecodingStore } = await import('/src/stores/transcriptionStore.js');
        transcriptionDecodingStore.set({ id: 42, trace: {}, at: 5 });
    });
    const asked = () => page.evaluate(() => window.__wailsCalls.filter((c) => c.method === 'StartTranscriptionAssist').map((c) => [JSON.parse(c.args[1]).at, JSON.parse(c.args[1]).noPrior]));
    const priorCount = page.locator('[data-testid="assist-prior"]');
    await expect(priorCount).toContainText('2');
    await expect(page.locator('[data-testid="assist-doubtful"]')).toContainText('5');
    expect(await asked()).toEqual([[5, false]]);
    const changed = page.locator('#transcriptionPanel .cell[data-index="6"]');
    const chosen = (await changed.textContent())?.match(/: (\S+ \S+?)[◇•⚠]/)?.[1] ?? 'aucun coup lu';
    await expect(changed).toHaveAttribute('title', new RegExp(`${chosen}.*13/10 6/5`));

    const lastAt = async () => (await sentGestures(page)).at(-1)?.At;
    await priorCount.click();
    await expect.poll(lastAt).toBe(6);
    await page.keyboard.press('u');
    await expect.poll(lastAt).toBe(8);
    await page.keyboard.press('u');
    await expect.poll(lastAt).toBe(6);
    await page.keyboard.press('Shift+U');
    await expect.poll(lastAt).toBe(8);

    const setPrior = async (/** @type {boolean} */ on) => {
        await page.locator('button[aria-label="Settings"]').click();
        await page.locator('[data-testid="config-engine-prior"]').setChecked(on);
        await page.keyboard.press('Escape');
        await expect(page.locator('.modal-box')).toHaveCount(0);
    };
    await setPrior(false);
    await expect(priorCount).toHaveCount(0);
    await expect(page.locator('[data-testid="assist-doubtful"]')).toContainText('5');
    expect((await asked()).at(-1)).toEqual([5, true]);
    await setPrior(true);
    await expect(priorCount).toContainText('2');
    expect(await asked()).toEqual([
        [5, false],
        [5, true],
        [5, false]
    ]);
});
