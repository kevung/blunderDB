/**
 * Un coup seulement montré par la vidéo n'est jamais remplacé (ADR-0092) : le jet tapé part au
 * bout du document, où le Cursor revient. Le coup choisi, lui, se corrige sur place. Et un jet
 * que rien n'a validé est celui du camp qui abandonne.
 */

import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { ACTION_COUNT, installTranscriptionEngine, resetGestures, sentGestures } from './helpers/transcriptionDraft.js';

const VIDEO = readFileSync(fileURLToPath(new URL('./fixtures/board-play.mp4', import.meta.url)));
const TICKS = Array.from({ length: ACTION_COUNT }, (_, i) => 500 + i * 500);

/** @param {any} g */
const label = (g) => (g.Kind === 'enter_die' ? `die ${g.Die}` : g.Kind);
/** @param {import('@playwright/test').Page} page */
const sent = async (page) => (await sentGestures(page)).map(label).filter((k) => k !== 'seek_cursor' && k !== 'select_candidate');
const badge = '[data-testid="transcription-mode"]';
const framed = '#transcriptionPanel .cell.cursor';

/** @param {import('@playwright/test').Page} page @param {number} seconds */
const seek = (page, seconds) =>
    page.locator('[data-testid="video-pane"] video').evaluate((v, s) => {
        /** @type {HTMLVideoElement} */ (v).currentTime = s;
    }, seconds);
/** @param {import('@playwright/test').Page} page */
const videoAt = (page) => page.locator('[data-testid="video-pane"] video').evaluate((v) => /** @type {HTMLVideoElement} */ (v).currentTime);

/** @param {import('@playwright/test').Page} page @param {string} [assistant] */
async function open(page, assistant = 'off') {
    await page.route('**/__e2e/video', (route) => {
        const [, from, to] = /bytes=(\d+)-(\d*)/.exec(route.request().headers().range ?? '') ?? [null, '0', ''];
        const last = to ? Number(to) : VIDEO.length - 1;
        return route.fulfill({
            status: 206,
            contentType: 'video/mp4',
            headers: { 'Accept-Ranges': 'bytes', 'Content-Range': `bytes ${from}-${last}/${VIDEO.length}` },
            body: VIDEO.subarray(Number(from), last + 1)
        });
    });
    await installWailsMock(page, openLibraryMock({ config: { GetPanelPosition: 'bottom' } }));
    await installTranscriptionEngine(page, { video: '/videos/board.mp4', ticks: TICKS });
    await page.addInitScript((on) => localStorage.setItem('blunderdb.transcription.assistant', on), assistant);
    await page.goto('/');
    await page.locator('[data-testid="tab-transcription"]').click();
    await page.locator('#transcriptionPanel tbody tr').first().click();
    await expect(page.locator('[data-testid="video-pane"]')).toHaveAttribute('data-status', 'ready');
    await page.locator('#transcriptionPanel').focus();
}

/** @param {import('@playwright/test').Page} page @param {string} keys */
async function type(page, keys) {
    for (const k of keys.split(' ')) await page.keyboard.press(k);
}

/** Relire : la vidéo revient sur un coup déjà écrit, le Cursor la suit. @param {import('@playwright/test').Page} page */
async function rewatch(page) {
    await seek(page, 5.5);
    await expect.poll(() => videoAt(page)).toBeGreaterThan(5);
    await expect(page.locator(badge)).toHaveAttribute('data-mode', 'entry');
    // L'indicateur suit l'instant une fois par quart de seconde.
    await page.waitForTimeout(600);
    await seek(page, 1.1);
    await expect(page.locator(badge)).toHaveAttribute('data-mode', 'edit');
    await expect(page.locator(framed)).not.toHaveClass(/chosen/);
    await resetGestures(page);
}

for (const assistant of ['off', 'on']) {
    test(`relire puis taper le jet suivant : il part au bout, sans correction (assistant ${assistant})`, async ({ page }) => {
        await open(page, assistant);
        await rewatch(page);
        await type(page, '4 2');
        await expect.poll(() => sent(page)).toEqual(['die 4', 'die 2']);
        await expect(page.locator(badge)).toHaveAttribute('data-mode', 'entry');
        await expect(page.locator(`${framed}.chosen`)).toHaveCount(0);
        const [first] = (await sentGestures(page)).filter((g) => g.Kind === 'enter_die');
        expect(first.TickMS ?? null).toBeNull();
    });
}

test('un coup choisi se distingue du coup montré, et se corrige sur place', async ({ page }) => {
    await open(page);
    await rewatch(page);
    const at = await page.locator(framed).getAttribute('data-index');
    const look = () => page.locator(framed).evaluate((el) => `${getComputedStyle(el).backgroundColor} ${getComputedStyle(el).outline} ${getComputedStyle(el).boxShadow}`);
    const before = await look();
    // La première touche destructrice choisit, la seconde agit.
    await page.keyboard.press('Delete');
    await expect(page.locator(framed)).toHaveClass(/chosen/);
    expect(await sent(page)).toEqual(['cursor_to']);
    expect(await look()).not.toBe(before);
    await type(page, '6 1');
    await expect.poll(() => sent(page)).toEqual(['cursor_to', 'die 6', 'die 1']);
    await expect(page.locator(framed)).toHaveAttribute('data-index', String(at));
});

for (const way of ['End', 'indicateur']) {
    test(`retour au bout par ${way} : le Cursor et la vidéo`, async ({ page }) => {
        await open(page);
        await rewatch(page);
        if (way === 'End') await page.keyboard.press('End');
        else await page.locator(badge).click();
        await expect(page.locator(badge)).toHaveAttribute('data-mode', 'entry');
        await expect.poll(() => videoAt(page)).toBeGreaterThan(5);
        // Le clavier reste au panneau : le jet suivant se tape aussitôt.
        await resetGestures(page);
        await type(page, '4 2');
        await expect.poll(() => sent(page)).toEqual(['die 4', 'die 2']);
    });
}

test('abandonner : sans Entrée celui qui a lancé, après Entrée le joueur suivant', async ({ page }) => {
    await open(page);
    await resetGestures(page);
    await type(page, '5 2 r');
    await expect(page.getByText('Kévin resigns').first()).toBeVisible();
    await page.keyboard.press('1');
    await expect.poll(() => sent(page)).toEqual(['die 5', 'die 2', 'resign']);

    await open(page);
    await resetGestures(page);
    await type(page, '5 2 Enter r');
    await expect(page.getByText('Alice resigns').first()).toBeVisible();
    await page.keyboard.press('1');
    await expect.poll(() => sent(page)).toEqual(['die 5', 'die 2', 'validate', 'resign']);
});

test('la cellule amenée à l’écran reste sous l’en-tête collant du transcript', async ({ page }) => {
    await page.setViewportSize({ width: 1100, height: 480 });
    await open(page);
    await seek(page, 5.5);
    await expect.poll(() => videoAt(page)).toBeGreaterThan(5);
    await page.waitForTimeout(600);
    await seek(page, 1.6);
    await expect(page.locator(badge)).toHaveAttribute('data-mode', 'edit');
    const top = () => page.locator(framed).evaluate((el) => el.getBoundingClientRect().top - (el.closest('table')?.querySelector('th')?.getBoundingClientRect().bottom ?? Infinity));
    await expect.poll(top).toBeGreaterThanOrEqual(0);
});
