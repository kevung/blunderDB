/**
 * transcription-move-reading.spec.js — le coup d'un jet saisi lu sur une vidéo dessinée
 * (fixtures/board-play.py) : la seconde vidéo, les images, la rectification et les réseaux sont les
 * vrais, dans un vrai navigateur ; le choix du coup, en Go, est rejoué ici sur la seule case qu'il
 * change. Le reste de la décision appartient aux tests Go du paquet `assist`.
 */

import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { installTranscriptionEngine, resetGestures, sentGestures } from './helpers/transcriptionDraft.js';

const VIDEO = readFileSync(fileURLToPath(new URL('./fixtures/board-play.mp4', import.meta.url)));
/** The board of the drawing, in pixels of its 640×480 picture. */
const at = (/** @type {number} */ x, /** @type {number} */ y) => [(40 + x * 0.84) / 640, (25 + y * 0.84) / 480];
const CALIBRATION = {
    name: 'table',
    clicks: [at(660, 520), at(0, 520), at(0, 0), at(660, 0)],
    modelToImage: [1, 0, 0, 0, 1, 0, 0, 0, 1],
    corners: [at(660, 520), at(360, 520), at(300, 520), at(0, 520), at(0, 0), at(300, 0), at(360, 0), at(660, 0)],
    player1: { at: at(225, 498), ms: 1000 }
};

/** @param {import('@playwright/test').Page} page @param {any} calibration @param {boolean} [available] */
async function open(page, calibration, available = true) {
    // Ranges, as the media server answers them: without, the browser cannot seek.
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
    if (available) await page.addInitScript(() => localStorage.setItem('blunderdb.transcription.assistantAvailable', 'on'));
    await page.addInitScript((c) => {
        localStorage.setItem('blunderdb.transcription.assistant', 'on');
        localStorage.setItem('blunderdb.transcription.videoCalibrations.42', JSON.stringify({ items: [c], active: c.name }));
        const w = /** @type {any} */ (window);
        w.__requests = [];
        const BOTTOM = 12;
        w.go.database.Database.ReadTranscribedPlay = async (/** @type {any} */ r) => {
            w.__requests.push(r);
            const view = { ...r.view, player1Bottom: true };
            // The 10 point of the player at the bottom holds one light checker once 13/10 is made.
            const start = (BOTTOM + 2) * 48;
            const seen = r.readings.filter((/** @type {any} */ x) => {
                const band = x.points.slice(start, start + 48);
                return band.indexOf(Math.max(...band)) === 2 * 16 + 1;
            });
            return {
                oriented: true,
                view,
                verdict: seen.length
                    ? { steps: (await w.go.database.Database.TranscriptionCandidates(42, 0)).candidates[3].steps, state: 'sure', ms: seen.at(-1).ms, answered: false }
                    : { steps: null, state: 'check', reason: 'noPlay', ms: 0, answered: false }
            };
        };
    }, calibration);
    await page.goto('/');
    await page.locator('[data-testid="tab-transcription"]').click();
    await page.locator('#transcriptionPanel tbody tr').first().click();
    await expect(page.locator('[data-testid="video-pane"]')).toHaveAttribute('data-status', 'ready');
}

/** @param {import('@playwright/test').Page} page */
async function roll31(page) {
    await page.locator('[data-testid="video-pane"] video').evaluate((v) => {
        /** @type {HTMLVideoElement} */ (v).currentTime = 5;
    });
    await page.locator('#transcriptionPanel').focus();
    await page.keyboard.press('3');
    await page.keyboard.press('1');
}

test('le coup joué dans la vidéo passe sous le jet suivant, qui l’écrit en Proposition', async ({ page }) => {
    test.setTimeout(120000);
    await open(page, CALIBRATION);
    await roll31(page);
    const status = page.locator('[data-testid="assist-status"]');
    await expect(status).toHaveAttribute('data-written', 'true', { timeout: 90000 });
    await expect(status).toHaveAttribute('data-state', 'check');
    await expect(status).toContainText('13/10 6/5');
    const requests = await page.evaluate(() => /** @type {any} */ (window).__requests);
    expect(requests[0].known.points).toHaveLength(24 * 48);
    expect(requests[0].view).toMatchObject({ homeRight: true, player1Light: true });
    await expect(page.locator('[data-testid="transcription-mode"]')).toContainText('13/10 6/5');

    expect((await sentGestures(page)).at(-1)).toMatchObject({ Kind: 'select_candidate', Assist: { state: 'check' } });
    await resetGestures(page);
    await page.keyboard.press('6');
    await expect.poll(async () => (await sentGestures(page)).map((g) => [g.Kind, g.Confirmed && 'confirmed'].filter(Boolean).join(' '))).toEqual(['validate', 'enter_die']);
});

test('une calibration d’avant l’assistant mène aux neuf clics', async ({ page }) => {
    await open(page, { ...CALIBRATION, corners: undefined, player1: undefined });
    const status = page.locator('[data-testid="assist-status"]');
    await expect(status).toHaveAttribute('data-state', 'calibrate');
    await status.click();
    await expect(page.locator('[data-testid="calibration-capture"]')).toBeVisible();
});

test('case décochée, rien de la vision ne se voit ni ne se charge ; cochée, tout vient sans redémarrer', async ({ page }) => {
    test.setTimeout(120000);
    /** @type {string[]} */
    const loaded = [];
    page.on('request', (r) => /\.safetensors$/.test(r.url()) && loaded.push(r.url()));
    page.on('worker', (w) => loaded.push(w.url()));
    const set = async (/** @type {boolean} */ on) => {
        await page.locator('button[aria-label="Settings"]').click();
        await page.locator('[data-testid="config-transcription-assistant"]').setChecked(on);
        await page.keyboard.press('Escape');
        await expect(page.locator('.modal-box')).toHaveCount(0);
    };
    const toggle = page.locator('[data-testid="transcription-assist-toggle"]');
    const calibration = page.locator('[data-testid="video-calibration"]');

    await open(page, CALIBRATION, false);
    await roll31(page);
    await expect(page.locator('[data-testid="transcription-mode"]')).toContainText(/\d/);
    await expect(toggle).toHaveCount(0);
    await expect(calibration).toHaveCount(0);
    expect(loaded).toEqual([]);

    await set(true);
    await expect(toggle).toBeVisible();
    await expect(calibration).toHaveCount(1);
    await expect(page.locator('[data-testid="assist-status"]')).toHaveAttribute('data-written', 'true', { timeout: 90000 });
    expect(loaded.some((u) => /checkers\.v0/.test(u))).toBe(true);

    await set(false);
    await expect(toggle).toHaveCount(0);
    await expect(calibration).toHaveCount(0);
    // Chromium leaves a terminated Worker the time to end the picture it was computing.
    await expect.poll(() => page.workers().length, { timeout: 30000 }).toBe(0);
});
