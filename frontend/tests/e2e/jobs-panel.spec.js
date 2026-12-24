/**
 * jobs-panel.spec.js
 *
 * Le panneau Calculs garde son en-tête en place et défile par une seule zone, sans
 * défilement horizontal, qu'il soit large (une ligne par tâche, colonnes alignées d'un groupe
 * à l'autre) ou étroit (deux lignes).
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
        const toggle = page.getByTestId('jobs-ended-toggle');
        await expect(toggle).toHaveAttribute('aria-expanded', 'false');
        await toggle.click();
        await expect(page.getByTestId('job-row')).toHaveCount(39);

        const scrolling = await page.evaluate(() => {
            const overlay = /** @type {HTMLElement} */ (document.querySelector('.modal-overlay'));
            return [overlay, ...overlay.querySelectorAll('*')]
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

        if (width >= 1024) {
            const columns = await page.evaluate(() =>
                ['job-library', 'job-count'].map(
                    (id) => new Set([...document.querySelectorAll(`[data-testid="${id}"]`)].map((e) => Math.round(e.getBoundingClientRect()[id === 'job-count' ? 'right' : 'left']))).size
                )
            );
            expect(columns).toEqual([1, 1]);
        }
    });
}
