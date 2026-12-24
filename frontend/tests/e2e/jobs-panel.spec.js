/**
 * jobs-panel.spec.js
 *
 * Le volet Calculs se range à côté du plateau, qui reste utilisable ; il garde son en-tête en
 * place et défile par une seule zone, sans défilement horizontal, sur un écran large ou étroit.
 */

import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';

const base = { yielded: false, library: 1, priority: 'requested', position: 0, pausable: true, cancelable: true };
const detail = { engine: 'Grebe', level: 'Smart', cover: 'missing', evaluated: 120, errors: 14, refused: 6, refusedBeaver: 2, refusedTable: 2, refusedRange: 1, refusedOther: 1, failed: 3 };
const jobs = [
    {
        ...base,
        id: 50,
        kind: 'analysis',
        label: 'Ann – Bob',
        state: 'error',
        error: 'a reason as long as the engine cares to make it, '.repeat(6),
        done: 129,
        total: 200,
        pausable: false,
        cancelable: false,
        detail
    },
    ...[1, 2, 3].map((id) => ({ ...base, id, kind: 'rollout', label: `Position ${id} avec un libellé assez long pour déborder`, state: 'running', done: id, total: 100 })),
    ...[1, 2, 3, 4, 5].map((p) => ({ ...base, id: 10 + p, kind: 'gammonnet-match', label: `Match ${p}`, state: p === 3 ? 'paused' : 'waiting', done: 0, total: 50, position: p, pausable: false })),
    ...Array.from({ length: 30 }, (_, k) => ({ ...base, id: 100 + k, kind: 'export', label: `Terminé ${k}`, state: 'done', done: 5, total: 5, pausable: false, cancelable: false }))
];

for (const [width, height] of [
    [1024, 640],
    [600, 600]
]) {
    test(`one scrolling zone, no horizontal overflow at ${width}×${height}`, async ({ page }) => {
        await page.setViewportSize({ width, height });
        await installWailsMock(page, openLibraryMock({ app: { ListJobs: jobs, JobCores: { used: 3, total: 8 } } }));
        await page.goto('/');
        await page.getByTestId('jobs-chip').click();
        const toggles = page.getByTestId('jobs-ended-toggle');
        await expect(toggles).toHaveCount(2);
        for (const toggle of await toggles.all()) if ((await toggle.getAttribute('aria-expanded')) === 'false') await toggle.click();
        await expect(page.getByTestId('job-row')).toHaveCount(39);

        const scrolling = await page.evaluate(() => {
            const panel = /** @type {HTMLElement} */ (document.querySelector('[data-testid="jobs-panel"]'));
            return [panel, ...panel.querySelectorAll('*')]
                .filter((e) => e.scrollHeight > e.clientHeight + 1 && /auto|scroll/.test(getComputedStyle(e).overflowY))
                .map((e) => /** @type {HTMLElement} */ (e).dataset.testid || e.className);
        });
        expect(scrolling).toEqual(['jobs-scroll']);

        const outside = await page.evaluate(() => {
            const scroll = /** @type {HTMLElement} */ (document.querySelector('[data-testid="jobs-scroll"]'));
            const right = scroll.getBoundingClientRect().left + scroll.clientWidth;
            return [...scroll.querySelectorAll('*')].filter((e) => e.getBoundingClientRect().right > right + 1).length;
        });
        expect(outside).toBe(0);
        await expect(page.getByTestId('jobs-head')).toBeInViewport();

        // The page itself never overflows, and the board keeps its place beside the panel.
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
        await expect(page.locator('.modal-overlay')).toHaveCount(0);
    });
}

test('the board answers while the panel is open', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await installWailsMock(page, openLibraryMock({ app: { ListJobs: jobs, JobCores: { used: 3, total: 8 } } }));
    await page.goto('/');
    await page.getByTestId('jobs-chip').click();
    const panel = page.getByTestId('jobs-panel');
    await expect(panel).toBeVisible();
    await expect(page.getByTestId('jobs-analyses').getByTestId('job-row').first()).toContainText('Position 3');

    const [board, drawer] = [await page.locator('#backgammon-board').boundingBox(), await panel.boundingBox()];
    expect(board && drawer && board.x + board.width <= drawer.x + 1).toBe(true);
    const status = page.getByTestId('status-bar');
    await expect(status).toContainText('3 / 3');
    await page.keyboard.press('ArrowLeft');
    await expect(status).toContainText('2 / 3');
    await expect(panel).toBeVisible();
});
