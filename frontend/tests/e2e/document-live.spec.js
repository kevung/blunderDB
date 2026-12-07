/**
 * document-live.spec.js — vérifier pendant la lecture : les entrées des pages lues se jugent
 * avant la fin, les provisoires sont marquées, et le report des verdicts se lit à la fin.
 */

import { test, expect } from '@playwright/test';
import { installWailsMock, getWailsCalls } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';

const live = JSON.stringify({ document: { partial: { pages: 1, of: 3, live: true, provisional: ['figures'] }, defaults: null }, entries: [] });
const summary = { title: 'Livre', entries: 1, sure: 0, toVerify: 1, uncertain: 0, complete: 0, defaults: null };
const sheet = [{ rank: 1, page: 1, reference: 'Problem 1', position: '', state: 'to-verify', verified: false, fields: ['dice'], provisional: true }];
const carried = { entries: 1, lost: [7], defaults: false, direction: false, defaultsChanged: true, directionChanged: false };

test('une entrée lue se valide pendant la lecture ; le report se lit à la fin', async ({ page }) => {
    await installWailsMock(
        page,
        openLibraryMock({
            app: { OpenDocumentDialog: '/tmp/livre.pdf' },
            database: {
                SummarizeDocumentReleve: summary,
                ReviewDocumentReleve: { items: [], refused: [], fallbackRanks: [] },
                DocumentSheet: sheet,
                LoadDocumentReleve: '',
                SaveDocumentReleve: '/tmp/livre.pdf.releve.json',
                DocumentDiagramImage: '',
                SetDocumentVerdicts: live,
                CarryDocumentVerdicts: { releve: '{"r":1}', carried }
            }
        })
    );
    await page.goto('/');
    await expect(page.getByTestId('status-bar')).toContainText('3 / 3');
    // La lecture ne finit que sur demande de la spec.
    await page.evaluate(() => {
        window.go.database.Database.AnalyzeDocument = () => new Promise((resolve) => (window.__finishRead = resolve));
    });
    await page.keyboard.press('Space');
    await page.locator('.command-input').fill('import_document');
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('document-import-reading')).toBeVisible();
    // La page s'abonne aux Relevés après avoir affiché « lecture » : attendre l'abonnement.
    await expect.poll(() => page.evaluate(() => typeof window.__wailsEvents['document-analyze:live'])).toBe('function');
    await page.evaluate((r) => window.__wailsEvents['document-analyze:live'](r), live);
    await expect(page.getByTestId('document-live')).toBeVisible();
    await expect(page.getByTestId('document-live-provisional-1')).toBeVisible();
    // Go rend désormais l'entrée vérifiée : le Relevé en cours est décidé.
    await page.evaluate((e) => {
        window.go.database.Database.DocumentSheet = () => Promise.resolve([{ ...e, verified: true }]);
    }, sheet[0]);
    await page.keyboard.press('v');
    await expect.poll(async () => (await getWailsCalls(page, 'SetDocumentVerdicts')).length).toBe(1);
    const [call] = await getWailsCalls(page, 'SetDocumentVerdicts');
    expect(call.args[1]).toBe(live);
    expect(call.args[2]).toEqual([{ rank: 1, verdict: 'verified' }]);
    await page.evaluate(() => window.__finishRead('{"final":1}'));
    await expect(page.getByTestId('document-import-carried')).toBeVisible();
    await expect(page.getByTestId('document-import-carried-lost')).toContainText('7');
    await expect(page.getByTestId('document-import-carried-changed')).toBeVisible();
    await expect(page.getByTestId('document-sheet-cell-provisional-1')).toBeVisible();
    await page.getByTestId('document-import-carried-close').click();
    await expect(page.getByTestId('document-import-carried')).toHaveCount(0);
});
