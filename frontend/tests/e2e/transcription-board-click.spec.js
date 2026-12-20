/**
 * Un coup de la transcription joué au clic sur le plateau principal (ADR-0086) : le même pion des
 * deux dés, quel que soit le chemin que le moteur a retenu, et le dé exact d'abord en sortie.
 */

import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { dieAt, pointAt } from './helpers/boardPoints.js';
import { installTranscriptionEngine, resetGestures, sentGestures } from './helpers/transcriptionDraft.js';

/**
 * Ouvre le brouillon sur la position de `opts`, et saisit le jet.
 * @param {import('@playwright/test').Page} page
 * @param {{ board: Record<number, [number, number]>, plays: string[] }} opts
 * @param {number[]} roll
 */
async function openOnRoll(page, opts, roll) {
    await installWailsMock(page, openLibraryMock());
    await installTranscriptionEngine(page, opts);
    await page.goto('/');
    await page.locator('[data-testid="tab-transcription"]').click();
    await page.locator('#transcriptionPanel tbody tr').first().click();
    await expect(page.locator('#transcriptionPanel .draft-bar')).toBeVisible();
    for (const die of roll) await page.keyboard.press(`Digit${die}`);
    await expect(page.locator('#transcriptionPanel table.checker-table tbody tr')).toHaveCount(opts.plays.length);
    await resetGestures(page);
}

/**
 * @param {import('@playwright/test').Page} page
 * @param {number} point
 */
async function clickPoint(page, point) {
    const { x, y } = await pointAt(page, point);
    await page.mouse.click(x, y);
}

/**
 * Valide d'un clic sur les dés et rend les pas enregistrés.
 * @param {import('@playwright/test').Page} page
 */
async function recordedSteps(page) {
    const die = await dieAt(page);
    await page.mouse.click(die.x, die.y);
    await expect.poll(async () => (await sentGestures(page)).map((g) => g.Kind)).toContain('validate');
    const play = (await sentGestures(page)).find((g) => g.Kind === 'enter_play');
    // Un coup légal : aucun plateau à dire.
    expect(play?.BoardAfter).toBeNull();
    return play?.Steps.map((/** @type {any} */ s) => [s.from, s.to]);
}

test('4-2 : deux clics sur le même pion jouent 8/4 4/2, que le moteur écrit 8/6 6/2', async ({ page }) => {
    await openOnRoll(page, { board: { 8: [1, 0], 6: [2, 0], 19: [3, 1] }, plays: ['8/6 6/2', '8/4 6/4', '6/2 6/4'] }, [4, 2]);
    await clickPoint(page, 8);
    await clickPoint(page, 4);
    expect(await recordedSteps(page)).toEqual([
        [8, 4],
        [4, 2]
    ]);
});

test('4-3 en sortie : un clic sur la case 3 la sort du 3, et le 4 reste pour la case 4', async ({ page }) => {
    await openOnRoll(page, { board: { 4: [1, 0], 3: [2, 0], 19: [3, 1] }, plays: ['4/off 3/off', '4/1 3/off'] }, [4, 3]);
    await clickPoint(page, 3);
    await clickPoint(page, 4);
    expect(await recordedSteps(page)).toEqual([
        [3, -1],
        [4, -1]
    ]);
});
