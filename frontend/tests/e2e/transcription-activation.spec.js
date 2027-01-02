/**
 * L'assistant allumé en cours de transcription (ADR-0126) : la vidéo du brouillon est lue (ici, par
 * des passes que la spec commande), les Propositions du reste du match arrivent avec leur progression ;
 * éteindre pendant un calcul arrête tout ; la saisie d'un videau reste libre pendant un recalage.
 */

import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { recalculations, stateOf } from '../../src/__tests__/helpers/assistExchange.js';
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
const TICKS = [1000, 2000, 3000, 4000, 5000, 6000, 7000, 8000, 9000, 10000];

/**
 * The passes are the page's own Worker business, tested apart: here they are a promise the spec settles,
 * so the panel is seen while it waits, after it, and stopped in the middle.
 */
async function stubPasses(/** @type {import('@playwright/test').Page} */ page) {
    await page.route('**/services/assistTrace.js*', (route) =>
        route.fulfill({
            contentType: 'text/javascript',
            body: `
export class CalibrationColorError extends Error {}
export class IntervalOutsideVideoError extends Error {}
export function computeTrace({ signal, onprogress }) {
    const w = window;
    w.__passes = { aborted: false, runs: (w.__passes?.runs ?? 0) + 1, progress: onprogress };
    signal.addEventListener('abort', () => (w.__passes.aborted = true));
    return new Promise((resolve) => (w.__passes.finish = () => resolve({ trace: { version: 1 }, timings: {} })));
}`
        })
    );
}

/** @param {import('@playwright/test').Page} page @param {any} [decoded] @param {any} [assist] @param {() => Promise<void>} [engine] put over the frozen one */
async function open(page, decoded = undefined, assist = {}, engine = async () => {}) {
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
    await stubPasses(page);
    await installWailsMock(page, openLibraryMock({ config: { GetPanelPosition: 'bottom' } }));
    await installTranscriptionEngine(page, { video: '/videos/board.mp4', ticks: TICKS, decoded, assist });
    await engine();
    await page.addInitScript(() => localStorage.setItem('blunderdb.transcription.assistantAvailable', 'on'));
    await page.addInitScript((c) => localStorage.setItem('blunderdb.transcription.videoCalibrations.42', JSON.stringify({ items: [c], active: c.name })), CALIBRATION);
    await page.goto('/');
    await page.locator('[data-testid="tab-transcription"]').click();
    await page.locator('#transcriptionPanel tbody tr').first().click();
    await expect(page.locator('[data-testid="video-pane"]')).toHaveAttribute('data-status', 'ready');
}

const turnOn = (/** @type {import('@playwright/test').Page} */ page) => page.locator('[data-testid="transcription-assist-toggle"]').click();
const progress = (/** @type {import('@playwright/test').Page} */ page) => page.locator('[data-testid="assist-progress"]');
const asked = (/** @type {import('@playwright/test').Page} */ page) =>
    page.evaluate(() => window.__wailsCalls.filter((c) => c.method === 'StartTranscriptionAssist').map((c) => JSON.parse(c.args[1]).at));

test('allumé en cours de transcription : la progression, puis les Propositions du reste du match', async ({ page }) => {
    // The last two actions were proposed before: the user's last is the eighth.
    await open(page, { on: [{ state: 'check' }, { state: 'sure' }], off: [] }, { 8: { state: 'sure' }, 9: { state: 'sure' } });
    await turnOn(page);
    await expect(progress(page)).toHaveAttribute('data-state', 'prepare');
    await page.evaluate(() => /** @type {any} */ (window).__passes.progress({ stage: 'dice', done: 40, total: 100 }));
    // The bar is the whole work's, weighted by step: 40 % of the dice read is 29 % of it.
    await expect(progress(page)).toContainText('2/4 · 29 %');
    await page.evaluate(() => /** @type {any} */ (window).__passes.progress({ stage: 'rests', done: 1, total: 2 }));
    await expect(progress(page)).toHaveAttribute('data-state', 'rests');
    expect(await asked(page)).toEqual([]);

    await page.evaluate(() => /** @type {any} */ (window).__passes.finish());
    // The last action of the document is the user's: the rest is proposed from the rank that follows it.
    await expect.poll(() => asked(page)).toEqual([8]);
    await expect(progress(page)).toHaveAttribute('data-state', 'done');
    await expect(page.locator('#transcriptionPanel .cell[data-index="8"]')).toHaveAttribute('data-assist', 'check');
    // The sure one that follows a play nobody has checked is not shown as settled.
    await expect(page.locator('#transcriptionPanel .cell[data-index="9"]')).toHaveAttribute('data-follows', 'true');
});

test('éteint pendant un calcul : les passes sont arrêtées et rien n’est proposé', async ({ page }) => {
    await open(page, { on: [{ state: 'check' }], off: [] });
    await turnOn(page);
    await expect(progress(page)).toBeVisible();
    await turnOn(page);
    await expect.poll(() => page.evaluate(() => /** @type {any} */ (window).__passes.aborted)).toBe(true);
    await expect(progress(page)).toHaveCount(0);
    await page.evaluate(() => /** @type {any} */ (window).__passes.finish());
    await page.waitForTimeout(300);
    expect(await asked(page)).toEqual([]);
});

test('la saisie d’un videau reste libre pendant que l’assistant calcule', async ({ page }) => {
    // No answer from the decoder: it stays on its first lot, as a recalculation does.
    await open(page);
    await turnOn(page);
    await page.evaluate(() => /** @type {any} */ (window).__passes.finish());
    await expect.poll(() => asked(page)).toEqual([10]);
    await expect(progress(page)).toHaveAttribute('data-state', 'decoding');
    await resetGestures(page);
    await page.locator('#transcriptionPanel').focus();
    await page.keyboard.press('d');
    await expect.poll(async () => (await sentGestures(page)).map((g) => g.Kind)).toEqual(['double']);
    await page.keyboard.press('t');
    await expect.poll(async () => (await sentGestures(page)).map((g) => g.Kind)).toEqual(['double', 'take']);
});

test('un double inséré parmi les Propositions attend sa réponse, puis la suite est décodée après elle', async ({ page }) => {
    // What the engine and the decoder of Go answered (assist_gestures_test.go), not the frozen document.
    const story = recalculations.insertedTake;
    const states = (/** @type {any} */ step) => (step.after ?? [step]).map((/** @type {any} */ s) => ({ ...stateOf(s, '/videos/board.mp4'), id: 42 }));
    const engine = () =>
        page.addInitScript(
            ({ first, script, decodings }) => {
                const db = window.go.database.Database;
                const app = window.go.gui.App;
                let now = first;
                db.OpenTranscription = () => Promise.resolve(now);
                db.TranscriptionCandidates = () => Promise.resolve({ unranked: true, candidates: [{ index: 0, notation: '8/5 6/5', steps: [] }] });
                const freeze = db.ApplyTranscriptionGesture;
                db.ApplyTranscriptionGesture = (/** @type {any} */ id, /** @type {any} */ gesture) => {
                    freeze(id, gesture);
                    // What the video or the list moves is not of the story.
                    if (script.length && gesture.Kind === script[0].kind) now = /** @type {any} */ (script.shift()).state;
                    return Promise.resolve(now);
                };
                app.StartTranscriptionAssist = (/** @type {any} */ _id, /** @type {string} */ body, /** @type {number} */ tag) => {
                    const { batches, error } = decodings[JSON.parse(body).at] ?? { batches: [], error: 'the double before this slot has no answer' };
                    setTimeout(() => {
                        for (const b of batches) window.__wailsEvents['transcription-assist:batch']({ tag, ...b });
                        if (error) window.__wailsEvents['transcription-assist:error']({ tag, message: error });
                    });
                    return Promise.resolve();
                };
            },
            {
                first: states(story[0])[0],
                script: story.slice(1).flatMap((step) => states(step).map((/** @type {any} */ state) => ({ kind: step.batches ? 'assist_propose' : step.gesture.Kind, state }))),
                decodings: Object.fromEntries(story.filter((step) => step.batches).map((step) => [step.at, { batches: step.batches, error: '' }]))
            }
        );
    await open(page, undefined, {}, engine);
    const cell = (/** @type {number} */ i) => page.locator(`#transcriptionPanel .cell[data-index="${i}"]`);
    await turnOn(page);
    await page.evaluate(() => /** @type {any} */ (window).__passes.finish());
    await expect(cell(7)).toHaveAttribute('data-assist', /./);
    await expect(progress(page)).toHaveAttribute('data-state', 'done');

    // The bottom dock is one row high, under the header of the list.
    await cell(4).dispatchEvent('click');
    await page.locator('#transcriptionPanel').focus();
    await page.keyboard.press('i');
    await page.keyboard.press('d');
    await expect(cell(8)).toHaveAttribute('data-stale', 'true');
    await expect(progress(page)).toHaveAttribute('data-state', 'decoding');
    expect(await asked(page)).toEqual([2]);
    await page.keyboard.press('t');
    await expect.poll(() => asked(page)).toEqual([2, 6]);
    await expect(progress(page)).toHaveAttribute('data-state', 'done');
    await expect(cell(9)).toHaveAttribute('data-assist', /./);
    await expect(page.locator('#transcriptionPanel .cell[data-stale]')).toHaveCount(0);
});
