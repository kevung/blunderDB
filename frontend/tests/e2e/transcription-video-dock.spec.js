/**
 * transcription-video-dock.spec.js — la barre du dock vidéo, dans un vrai navigateur, quand
 * l'interface est agrandie et la vidéo tournée de côté : l'image reste dans sa boîte, et chaque
 * bouton de la barre reçoit son clic au lieu de la vidéo.
 */

import { test, expect } from '@playwright/test';
import { fileURLToPath } from 'node:url';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { installTranscriptionEngine } from './helpers/transcriptionDraft.js';

// A one-second clip whose container turns it a quarter (display matrix), as a phone records.
const TURNED_VIDEO = fileURLToPath(new URL('./fixtures/turned-video.mp4', import.meta.url));

/** @param {import('@playwright/test').Page} page */
async function openSidewaysVideo(page) {
    await page.route('**/__e2e/video', (route) => route.fulfill({ path: TURNED_VIDEO, contentType: 'video/mp4' }));
    await installWailsMock(page, openLibraryMock({ config: { GetPanelPosition: 'bottom', GetUIScale: 130 } }));
    await installTranscriptionEngine(page, { video: '/videos/match.mp4' });
    await page.goto('/');
    await page.locator('[data-testid="tab-transcription"]').click();
    await page.locator('#transcriptionPanel tbody tr').first().click();
    await expect(page.locator('[data-testid="video-pane"]')).toHaveAttribute('data-status', 'ready');
    await page.locator('#transcriptionPanel').focus();
    for (let i = 0; i < 3; i++) await page.keyboard.press('o');
    await expect(video(page)).toHaveAttribute('data-rotation', '270');
}

const video = (/** @type {import('@playwright/test').Page} */ page) => page.locator('[data-testid="video-pane"] video');
const dock = (/** @type {import('@playwright/test').Page} */ page) => page.locator('[data-testid="video-dock"]');

/** The turned video's box against its pane's, in window pixels. */
async function overflow(/** @type {import('@playwright/test').Page} */ page) {
    return video(page).evaluate((el) => {
        const v = el.getBoundingClientRect();
        const p = /** @type {HTMLElement} */ (el.closest('.video-pane')).getBoundingClientRect();
        return Math.max(p.left - v.left, p.top - v.top, v.right - p.right, v.bottom - p.bottom);
    });
}

for (const placement of ['board', 'panel']) {
    test(`à 130 %, la vidéo tournée de côté tient dans sa boîte et la barre répond (${placement})`, async ({ page }) => {
        await openSidewaysVideo(page);
        if ((await dock(page).getAttribute('data-placement')) !== placement) await page.locator('[data-testid="video-placement"]').click();
        await expect(dock(page)).toHaveAttribute('data-placement', placement);
        // La taille de la boîte est mesurée par un observateur de redimensionnement : elle suit le changement de placement d'un cycle.
        await expect.poll(() => overflow(page)).toBeLessThanOrEqual(1);
        // Le clic de la souris, pas un événement synthétique : il va à ce qui est dessus.
        await page.locator('[data-testid="video-dock"] [data-testid="video-rotate"]').click();
        await expect(video(page)).toHaveAttribute('data-rotation', '0');
    });
}

test('à 130 %, avec la vidéo de côté, placement, côté, théâtre et rotation du théâtre répondent', async ({ page }) => {
    await openSidewaysVideo(page);
    const before = await dock(page).getAttribute('data-placement');
    await page.locator('[data-testid="video-placement"]').click();
    await expect(dock(page)).not.toHaveAttribute('data-placement', /** @type {string} */ (before));
    if ((await dock(page).getAttribute('data-placement')) !== 'board') await page.locator('[data-testid="video-placement"]').click();
    await expect(dock(page)).toHaveAttribute('data-placement', 'board');
    const stage = page.locator('[data-testid="video-stage"]');
    const x = (await stage.boundingBox())?.x ?? 0;
    await page.locator('[data-testid="video-swap-side"]').click();
    await expect.poll(async () => Math.abs(((await stage.boundingBox())?.x ?? 0) - x)).toBeGreaterThan(50);
    await page.locator('[data-testid="video-theatre"]').click();
    await expect(page.locator('[data-testid="transcription-theatre"]')).toBeVisible();
    await page.locator('[data-testid="transcription-theatre"] [data-testid="video-rotate"]').click();
    await expect(video(page)).toHaveAttribute('data-rotation', '0');
});
