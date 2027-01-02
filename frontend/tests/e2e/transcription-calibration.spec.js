/**
 * La calibration du plateau, dans un vrai navigateur et sur une vidéo dessinée
 * (fixtures/board-play.py) : le schéma montre le coin attendu sans gêner les clics, les clics sont
 * numérotés et reliés sur l'image, un échec se reprend par ↶, les pions fantômes restent jusqu'à la
 * lecture. L'image tournée passe par la vraie transformation CSS.
 *
 *     SCREENSHOT=1 npx playwright test calibration
 *
 * régénère l'image du manuel.
 */

import path from 'node:path';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { installTranscriptionEngine } from './helpers/transcriptionDraft.js';
import { optimise } from './helpers/screenshotTools.js';

const VIDEO = readFileSync(fileURLToPath(new URL('./fixtures/board-play.mp4', import.meta.url)));
const IMAGE = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../doc/source/img/calibration_schema.png');
/** The board of the drawing, in fractions of its 640×480 picture. @returns {[number, number]} */
const at = (/** @type {number} */ x, /** @type {number} */ y) => [(40 + x * 0.84) / 640, (25 + y * 0.84) / 480];
const CORNERS = [at(660, 520), at(360, 520), at(300, 520), at(0, 520), at(0, 0), at(300, 0), at(360, 0), at(660, 0)];
const CHECKER = at(225, 498);

/** The player's own video: the reader of the checker's colour opens another. */
const player = (/** @type {import('@playwright/test').Page} */ page) => page.locator('[data-testid="video-pane"] video');

/** @param {import('@playwright/test').Page} page @param {{ rotation?: number }} [options] */
async function open(page, { rotation = 0 } = {}) {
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
    await installTranscriptionEngine(page, { video: '/videos/board.mp4' });
    await page.addInitScript(() => localStorage.setItem('blunderdb.transcription.assistantAvailable', 'on'));
    await page.goto('/');
    await page.locator('[data-testid="tab-transcription"]').click();
    await page.locator('#transcriptionPanel tbody tr').first().click();
    await expect(page.locator('[data-testid="video-pane"]')).toHaveAttribute('data-status', 'ready');
    for (let turned = 0; turned < rotation; turned += 90) await page.locator('[data-testid="video-rotate"]').click();
    await expect(player(page)).toHaveAttribute('data-rotation', String(rotation));
    await page.locator('[data-testid="calibration-start"]').click();
}

/** Where a fraction of the picture is on screen, from the video as the browser lays it out. */
async function onScreen(/** @type {import('@playwright/test').Page} */ page, /** @type {number[]} */ f) {
    return player(page).evaluate(
        (el, [fx, fy]) => {
            const v = /** @type {HTMLVideoElement} */ (el);
            const s = Math.min(v.offsetWidth / v.videoWidth, v.offsetHeight / v.videoHeight);
            const local = [(fx - 0.5) * v.videoWidth * s, (fy - 0.5) * v.videoHeight * s];
            const m = new DOMMatrix(getComputedStyle(v).transform);
            const r = v.getBoundingClientRect();
            return [r.left + r.width / 2 + m.a * local[0] + m.c * local[1], r.top + r.height / 2 + m.b * local[0] + m.d * local[1]];
        },
        [f[0], f[1]]
    );
}

async function click(/** @type {import('@playwright/test').Page} */ page, /** @type {number[]} */ f) {
    const [x, y] = await onScreen(page, f);
    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.mouse.up();
}

const byId = (/** @type {import('@playwright/test').Page} */ page, /** @type {string} */ id) => page.locator(`[data-testid="${id}"]`);
const saved = (/** @type {import('@playwright/test').Page} */ page) =>
    page.evaluate(() => JSON.parse(localStorage.getItem('blunderdb.transcription.videoCalibrations.42') ?? 'null')?.items?.[0] ?? null);

for (const rotation of [0, 90, 180, 270])
    test(`vidéo tournée de ${rotation}° : le schéma suit les clics sans jamais les gêner, les fantômes restent jusqu’à la lecture`, async ({ page }) => {
        await open(page, { rotation });
        // Clicked as the screen shows them: turned, the board of the drawing has another bottom player.
        const turn = (/** @type {number[]} */ [x, y]) => (rotation === 90 ? [y, 1 - x] : rotation === 180 ? [1 - x, 1 - y] : rotation === 270 ? [1 - y, x] : [x, y]);
        const corners = CORNERS.map(turn);
        const schema = byId(page, 'calibration-schema');
        await expect(player(page)).not.toHaveAttribute('controls');
        for (const [i, c] of corners.entries()) {
            await expect(schema).toHaveAttribute('data-next', String([1, 6, 7, 12, 13, 18, 19, 24][i]));
            await click(page, c);
            await expect(byId(page, 'calibration-click')).toHaveCount(i + 1);
            const [box, loupe] = [await schema.boundingBox(), await byId(page, 'calibration-loupe').boundingBox()];
            if (!box || !loupe) throw new Error('the diagram and the loupe are on screen');
            const [x, y] = await onScreen(page, c);
            expect(x > box.x && x < box.x + box.width && y > box.y && y < box.y + box.height).toBe(false);
            expect(box.x < loupe.x + loupe.width && loupe.x < box.x + box.width && box.y < loupe.y + loupe.height && loupe.y < box.y + box.height).toBe(false);
            const bar = await page.locator('.calib-bar').boundingBox();
            if (!bar) throw new Error('the bar is on screen');
            expect(x > bar.x && x < bar.x + bar.width && y > bar.y && y < bar.y + bar.height, 'the bar clears the corner').toBe(false);
            const last = byId(page, 'calibration-click').last();
            const dot = await last.boundingBox();
            if (!dot) throw new Error('the click is drawn');
            expect(Math.hypot(dot.x + dot.width / 2 - x, dot.y + dot.height / 2 - y)).toBeLessThan(2);
        }
        await expect(schema).toHaveAttribute('data-home', 'right');
        await expect(byId(page, 'calibration-schema-checker')).toBeVisible();
        await click(page, turn(CHECKER));
        await expect(schema).toHaveCount(0);
        await expect(player(page)).toHaveAttribute('controls');
        await expect(byId(page, 'calibration-ghost')).toHaveCount(30);
        const made = await saved(page);
        for (const [i, c] of corners.entries()) for (const k of [0, 1]) expect(Math.abs(made.corners[i][k] - c[k])).toBeLessThan(0.004);
        await player(page).evaluate((v) => /** @type {HTMLVideoElement} */ (v).play());
        await expect(byId(page, 'calibration-ghost')).toHaveCount(0);
    });

test('un coin hors de l’image se clique dans la marge ; des coins refusés se reprennent par ↶', async ({ page }) => {
    await open(page);
    const [, c6, c7, c12, , c18, c19] = CORNERS;
    const [cut1, cut13, cut24] = [
        [1.03, CORNERS[0][1]],
        [CORNERS[4][0], -0.03],
        [1.03, CORNERS[7][1]]
    ];
    // 18 and 19 the wrong way round.
    for (const c of [cut1, c6, c7, c12, cut13, c19, c18, cut24]) await click(page, c);
    await expect(byId(page, 'calibration-failed')).toBeVisible();
    await expect(byId(page, 'calibration-click')).toHaveCount(8);
    await expect(byId(page, 'calibration-schema-checker')).toHaveCount(0);
    for (let i = 0; i < 3; i++) await byId(page, 'calibration-undo').click();
    await expect(byId(page, 'calibration-failed')).toHaveCount(0);
    await expect(byId(page, 'calibration-schema')).toHaveAttribute('data-next', '18');
    for (const c of [c18, c19, cut24]) await click(page, c);
    // Off a point, the checker alone is asked again.
    await click(page, at(330, 260));
    await expect(byId(page, 'calibration-failed')).toBeVisible();
    await click(page, CHECKER);
    const made = await saved(page);
    expect(made.corners[0][0]).toBeGreaterThan(1.02);
    expect(made.corners[4][1]).toBeLessThan(-0.02);
});

test('l’image se choisit avant le premier coin, sans les contrôles du lecteur', async ({ page }) => {
    await open(page);
    const now = () => player(page).evaluate((v) => /** @type {HTMLVideoElement} */ (v).currentTime);
    await byId(page, 'calibration-frame').fill('8000');
    await expect.poll(now).toBeCloseTo(8, 1);
    await byId(page, 'calibration-back').click();
    await expect.poll(now).toBeCloseTo(7, 1);
    // A click is ignored while the player seeks, and the ⏳ follows that state by an event: ask the video.
    await expect.poll(() => player(page).evaluate((v) => /** @type {HTMLVideoElement} */ (v).seeking)).toBe(false);
    await click(page, CORNERS[0]);
    await expect(byId(page, 'calibration-frame')).toHaveCount(0);
    for (const c of [...CORNERS.slice(1), CHECKER]) await click(page, c);
    expect((await saved(page)).player1.ms).toBe(7000);
    // Read by the assistant's own reader, on the picture of that instant.
    await expect(byId(page, 'calibration-color')).toHaveAttribute('data-color', 'light', { timeout: 20000 });
});

for (const zoom of [1, 1.25])
    test(`au théâtre, le petit plateau montre les clics sans les gêner puis reprend sa place (zoom ${zoom})`, async ({ page }) => {
        await open(page);
        await byId(page, 'calibration-cancel').click();
        await page.evaluate((z) => document.documentElement.style.setProperty('--ui-scale', String(z)), zoom);
        await page.locator('#transcriptionPanel').focus();
        await page.keyboard.press('F11');
        const board = byId(page, 'theatre-board');
        const home = await board.boundingBox();
        await byId(page, 'theatre-board-hide').click();
        await byId(page, 'calibration-start').click();
        const marks = byId(page, 'theatre-board-calibration');
        for (const [i, c] of CORNERS.entries()) {
            await expect(marks).toHaveAttribute('data-next', String([1, 6, 7, 12, 13, 18, 19, 24][i]));
            await expect(byId(page, 'calibration-schema')).toHaveCount(0);
            await click(page, c);
            await expect(byId(page, 'calibration-click')).toHaveCount(i + 1);
            const box = await board.boundingBox();
            const [x, y] = await onScreen(page, c);
            if (!box) throw new Error('the mini board is on screen');
            expect(x > box.x && x < box.x + box.width && y > box.y && y < box.y + box.height).toBe(false);
        }
        await expect(byId(page, 'calibration-schema-checker')).toBeVisible();
        // Undone and cancelled from the keyboard, the theatre stays.
        await page.keyboard.press('Escape');
        await expect(marks).toHaveCount(0);
        await expect(board).toHaveCount(0);
        await byId(page, 'theatre-board-show').click();
        const back = await board.boundingBox();
        for (const k of /** @type {const} */ (['x', 'y', 'width', 'height'])) expect(Math.abs((back?.[k] ?? 0) - (home?.[k] ?? 0))).toBeLessThan(2);
    });

test('F11 en pleine calibration : le petit plateau se range dans le nouveau volet sans attendre la souris', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('blunderdb.theatre.board', JSON.stringify({ x: 0, y: 1, size: 'm' })));
    await open(page);
    for (const c of CORNERS.slice(0, 3)) await click(page, c);
    await page.keyboard.press('F11');
    const board = byId(page, 'theatre-board');
    await expect(byId(page, 'theatre-board-calibration')).toHaveAttribute('data-next', '12');
    // Its place, bottom left, is over the corner of point 12.
    const [x] = await onScreen(page, CORNERS[3]);
    await expect.poll(async () => (await board.boundingBox())?.x ?? 0).toBeGreaterThan(x);
    const [box, view] = [await board.boundingBox(), page.viewportSize()];
    if (!box || !view) throw new Error('the mini board is on screen');
    expect(box.x + box.width).toBeLessThanOrEqual(view.width);
    expect(box.y + box.height).toBeLessThanOrEqual(view.height);
});

test('image du manuel', async ({ page }) => {
    test.skip(!process.env.SCREENSHOT, 'Capture documentaire : lancer avec SCREENSHOT=1');
    await open(page);
    for (const c of CORNERS.slice(0, 2)) await click(page, c);
    const [x, y] = await onScreen(page, CORNERS[2]);
    await page.mouse.move(x, y);
    await byId(page, 'video-pane').screenshot({ path: IMAGE, scale: 'css', animations: 'disabled' });
    optimise(IMAGE);
});
