/**
 * transcription-retime.spec.js — recaler l'instant d'un coup dans un vrai navigateur : le coup
 * tenu reste sous le Cursor pendant que la vidéo est parcourue, `v` pose l'instant, Échap
 * abandonne, et le suivi reprend ensuite.
 */

import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { installTranscriptionEngine, sentGestures, resetGestures } from './helpers/transcriptionDraft.js';

// A filmed board: each decision owns half a second of it.
const VIDEO = readFileSync(fileURLToPath(new URL('./fixtures/board-play.mp4', import.meta.url)));
const TICKS = Array.from({ length: 10 }, (_, i) => 500 + i * 500);

/** @type {(page: import('@playwright/test').Page, seconds: number) => Promise<void>} */
const seek = (page, seconds) =>
    page.locator('[data-testid="video-pane"] video').evaluate((v, s) => {
        /** @type {HTMLVideoElement} */ (v).currentTime = s;
    }, seconds);
const cell = (/** @type {import('@playwright/test').Page} */ page, /** @type {number} */ i) => page.locator(`#transcriptionPanel .cell[data-index="${i}"]`);
const hold = (/** @type {import('@playwright/test').Page} */ page) => page.locator('[data-testid="repere-hold"]');
/** The follower reads the clock four times a second: two of its ticks pass. */
const followerTicks = (/** @type {import('@playwright/test').Page} */ page) => page.evaluate(() => new Promise((done) => setTimeout(done, 600)));

test.beforeEach(async ({ page }) => {
    await page.route('**/__e2e/video', (route) => {
        const [, from, to] = /bytes=(\d+)-(\d*)/.exec(route.request().headers().range ?? '') ?? [];
        const start = Number(from ?? 0);
        const end = to ? Number(to) : VIDEO.length - 1;
        return route.fulfill({
            status: from === undefined ? 200 : 206,
            contentType: 'video/mp4',
            headers: { 'Accept-Ranges': 'bytes', ...(from === undefined ? {} : { 'Content-Range': `bytes ${start}-${end}/${VIDEO.length}` }) },
            body: VIDEO.subarray(start, end + 1)
        });
    });
    await installWailsMock(page, openLibraryMock({ config: { GetPanelPosition: 'side', GetPanelWidth: 420 } }));
    await installTranscriptionEngine(page, { video: '/videos/board.mp4', ticks: TICKS });
    await page.goto('/');
    await page.locator('[data-testid="tab-transcription"]').click();
    await page.locator('#transcriptionPanel tbody tr').first().click();
    await expect(page.locator('[data-testid="video-pane"]')).toHaveAttribute('data-status', 'ready');
    await cell(page, 2).click();
    await expect(cell(page, 2)).toHaveAttribute('aria-current', 'true');
    await page.keyboard.press('c');
    await expect(hold(page)).toHaveAttribute('aria-pressed', 'true');
    await resetGestures(page);
});

test('le coup tenu reste sous le curseur, `v` pose l’instant et le lâche', async ({ page }) => {
    for (const s of [3.75, 0.6, 4.5]) {
        await seek(page, s);
        await followerTicks(page);
    }
    await expect(cell(page, 2)).toHaveAttribute('aria-current', 'true');
    expect(await sentGestures(page)).toEqual([]);
    await page.keyboard.press('v');
    await expect.poll(() => sentGestures(page)).toEqual([{ Kind: 'set_timecode', TickMS: 4500, HasTick: true }]);
    await expect(hold(page)).toHaveAttribute('aria-pressed', 'false');
});

test('Échap abandonne sans rien écrire, et le curseur suit de nouveau la vidéo', async ({ page }) => {
    await seek(page, 3.75);
    await followerTicks(page);
    await page.keyboard.press('Escape');
    await expect(hold(page)).toHaveAttribute('aria-pressed', 'false');
    await seek(page, 4.25);
    await expect.poll(async () => (await sentGestures(page)).map((g) => g.Kind)).toEqual(['seek_cursor']);
});
