/**
 * document-sheet-mass.spec.js — la planche d'un long document : les vignettes par page, la
 * sélection de tout ce que montrent les filtres jugée en une écriture, la grille de paires.
 */

import { test, expect } from '@playwright/test';
import { installWailsMock, getWailsCalls } from './helpers/wailsMock.js';
import { openLibraryMock, positionA } from './helpers/fixtures.js';

const N = 30;
const sheet = Array.from({ length: N }, (_, i) => ({
    rank: i + 1,
    page: 1 + Math.floor(i / 4),
    reference: `p. ${1 + Math.floor(i / 4)}, Problem ${i + 1}`,
    position: `p${i + 1}`,
    state: 'to-verify',
    verified: false,
    fields: i % 2 ? ['dice'] : ['cube'],
    rect: { x: 0.1, y: 0.1, w: 0.5, h: 0.3 }
}));
const summary = { title: 'Livre', entries: N, sure: 0, toVerify: N, uncertain: 0, complete: 0, defaults: null };
const review = { items: [], refused: sheet.map((e) => e.rank), fallbackRanks: [] };

test('Ctrl+A puis V juge la liste filtrée en une écriture ; la grille montre douze paires', async ({ page }) => {
    await installWailsMock(
        page,
        openLibraryMock({
            app: { OpenDocumentDialog: '/tmp/livre.pdf' },
            database: {
                AnalyzeDocument: '{"r":1}',
                SummarizeDocumentReleve: summary,
                ReviewDocumentReleve: review,
                DocumentSheet: sheet,
                LoadDocumentReleve: '',
                SaveDocumentReleve: '/tmp/livre.pdf.releve.json',
                DocumentDiagramImage: '',
                ParsePositionText: { position: positionA },
                SetDocumentVerdicts: '{"r":2}'
            }
        })
    );
    await page.goto('/');
    await expect(page.getByTestId('status-bar')).toContainText('3 / 3');
    await page.keyboard.press('Space');
    await page.locator('.command-input').fill('import_document');
    await page.keyboard.press('Enter');

    await expect(page.getByTestId('document-sheet-index')).toHaveText('1 / 30 · p. 1');
    await expect(page.getByTestId('document-sheet-cell-30')).toHaveCount(1);
    // Une cause de doute filtre : les dés seuls.
    await page.getByTestId('document-sheet-cause-dice').click();
    await expect(page.getByTestId('document-sheet-index')).toHaveText('1 / 15 · p. 1');
    await page.getByTestId('document-sheet').focus();
    await page.keyboard.press('Control+a');
    await expect(page.getByTestId('document-sheet-selection')).toContainText('15');
    await page.keyboard.press('v');
    await expect.poll(async () => (await getWailsCalls(page, 'SetDocumentVerdicts')).length).toBe(1);
    const [call] = await getWailsCalls(page, 'SetDocumentVerdicts');
    expect(call.args[2]).toHaveLength(15);
    expect(call.args[2][0]).toEqual({ rank: 2, verdict: 'verified' });
    await expect(page.getByTestId('document-sheet-undo')).toBeVisible();

    await page.getByTestId('document-sheet-cause-dice').click();
    await page.keyboard.press('g');
    await expect(page.getByTestId('document-sheet-grid').locator('button')).toHaveCount(12);
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('document-sheet-grid')).toHaveCount(0);
    await expect(page.getByTestId('document-sheet')).toBeVisible();
});
