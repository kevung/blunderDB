/**
 * document-sheet-edit.spec.js — corriger une entrée de la planche de vérification sans quitter
 * l'assistant d'import de document.
 */

import { test, expect } from '@playwright/test';
import { installWailsMock, getWailsCalls } from './helpers/wailsMock.js';
import { openLibraryMock, positionA } from './helpers/fixtures.js';

const summary = {
    title: 'Livre',
    entries: 1,
    sure: 0,
    toVerify: 1,
    uncertain: 0,
    complete: 1,
    defaults: { description: 'score 0-0', context: 'ctx', confirmed: true, direction: { description: 'to the right', confirmed: true } }
};
const review = { items: [], refused: [], fallbackRanks: [] };
const sheet = [{ rank: 1, page: 2, reference: 'p. 2, Problem 1', position: 'p1', state: 'to-verify', verified: false, fields: ['checkers'] }];

async function openSheet(page) {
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
                PositionToXGID: 'XGID=edited',
                VerifyDocumentEntry: '{"r":3}'
            }
        })
    );
    await page.goto('/');
    await expect(page.getByTestId('status-bar')).toContainText('3 / 3');
    await page.keyboard.press('Space');
    await page.locator('.command-input').fill('import_document');
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('document-sheet-reference')).toHaveText('p. 2, Problem 1');
}

test('Échap annule la correction, où que soit le focus, sans fermer l’assistant', async ({ page }) => {
    await openSheet(page);
    await page.getByTestId('document-sheet-edit').click();
    await expect(page.getByTestId('document-sheet-xgid')).toBeFocused();
    await page.getByTestId('position-editor-surface').click({ position: { x: 5, y: 5 } });
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('document-sheet-editor')).toHaveCount(0);
    await expect(page.getByTestId('document-sheet-board')).toBeVisible();
    // Hors correction, Échap ferme l'assistant comme toute modale.
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('document-sheet')).toHaveCount(0);
});

test('un clic sur le plateau corrige la position, Entrée l’écrit', async ({ page }) => {
    await openSheet(page);
    await page.keyboard.press('e');
    await expect(page.getByTestId('position-editor-count-0')).toContainText('15');
    const surface = page.getByTestId('position-editor-surface');
    const box = await surface.boundingBox();
    // Le point 1 du camp du bas (deux pions), sous l'orientation 'right' : en bas à droite du
    // damier ; un clic sur son premier pion n'en laisse qu'un. Coordonnées du dessin 360 × 263.
    const before = await page.getByTestId('document-sheet-xgid').inputValue();
    await page.mouse.click(box.x + (box.width * 305) / 360, box.y + (box.height * 235) / 263);
    await expect(page.getByTestId('document-sheet-xgid')).not.toHaveValue(before);
    await expect(page.getByTestId('position-editor-count-0')).toContainText('14');
    await expect(page.getByTestId('position-editor-count-0')).toContainText('1 OFF');
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('document-sheet-editor')).toHaveCount(0);
    await expect(page.getByTestId('document-sheet')).toBeVisible();
    const calls = await getWailsCalls(page, 'VerifyDocumentEntry');
    expect(calls).toHaveLength(1);
    expect(calls[0].args.slice(2, 4)).toEqual([1, true]);
    expect(calls[0].args[4]).toMatch(/^XGID=/);
    expect(calls[0].args[4]).not.toBe(before);
});
