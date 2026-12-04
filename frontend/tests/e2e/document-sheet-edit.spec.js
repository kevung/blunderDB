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

async function openSheet(page, more = {}) {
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
                VerifyDocumentEntry: '{"r":3}',
                ...more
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

// Le point 1 du camp du bas (deux pions), sous l'orientation 'right' : en bas à droite du
// damier. Coordonnées du dessin 360 × 263.
async function onPointOne(page) {
    const box = await page.getByTestId('position-editor-surface').boundingBox();
    return { x: box.x + (box.width * 305) / 360, y: box.y + (box.height * 235) / 263 };
}

test('la position lue s’édite sur place : clic droit −1, clic +1, molette ; Valider écrit', async ({ page }) => {
    await openSheet(page);
    await expect(page.getByTestId('document-sheet-edit')).toHaveCount(0);
    await expect(page.getByTestId('position-editor-count-0')).toContainText('15');
    const at = await onPointOne(page);
    await page.mouse.click(at.x, at.y, { button: 'right' });
    await expect(page.getByTestId('position-editor-count-0')).toContainText('14');
    await expect(page.getByTestId('position-editor-count-0')).toContainText('1 OFF');
    await expect(page.getByTestId('document-sheet-board')).toHaveClass(/dirty/);
    await page.mouse.click(at.x, at.y);
    await expect(page.getByTestId('position-editor-count-0')).toContainText('15');
    await page.mouse.move(at.x, at.y);
    await page.mouse.wheel(0, 100);
    await expect(page.getByTestId('position-editor-count-0')).toContainText('14');
    await page.getByTestId('document-sheet-verify').click();
    await expect.poll(async () => (await getWailsCalls(page, 'VerifyDocumentEntry')).length).toBe(1);
    const [call] = await getWailsCalls(page, 'VerifyDocumentEntry');
    expect(call.args.slice(2, 4)).toEqual([1, true]);
    expect(call.args[4]).toMatch(/^XGID=/);
    expect(call.args[4]).not.toBe('XGID=p1');
    // Hors sélection, Échap ferme l'assistant comme toute modale.
    await page.getByTestId('document-sheet').focus();
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('document-sheet')).toHaveCount(0);
});

test('une correction devenue règle se rejoue sur sa famille en un geste, que Ctrl+Z défait', async ({ page }) => {
    const changes = [
        { rank: 4, from: 'a', to: 'A', fields: ['point 6'] },
        { rank: 9, from: 'b', to: 'B', fields: ['point 6'] }
    ];
    await openSheet(page, { ProposeDocumentReplay: { rank: 1, rules: [{ field: 'point' }], family: 3, changes }, ApplyDocumentReplay: '{"r":4}' });
    const at = await onPointOne(page);
    await page.mouse.click(at.x, at.y, { button: 'right' });
    await page.getByTestId('document-sheet-verify').click();
    await expect(page.getByTestId('document-sheet-replay')).toContainText('2');
    await expect(page.getByTestId('document-sheet-replay')).toContainText('3');
    const [proposed] = await getWailsCalls(page, 'ProposeDocumentReplay');
    const [written] = await getWailsCalls(page, 'VerifyDocumentEntry');
    expect(proposed.args[1]).toBe(1);
    expect(proposed.args[2]).toBe(written.args[4]);
    await page.getByTestId('document-sheet').focus();
    await page.keyboard.press('f');
    await expect.poll(async () => (await getWailsCalls(page, 'ApplyDocumentReplay')).length).toBe(1);
    expect((await getWailsCalls(page, 'ApplyDocumentReplay'))[0].args[2]).toEqual(changes);
    await expect(page.getByTestId('document-sheet-replay')).toHaveCount(0);
    await page.keyboard.press('Control+z');
    await expect.poll(async () => (await getWailsCalls(page, 'ApplyDocumentReplay')).length).toBe(2);
    const undo = (await getWailsCalls(page, 'ApplyDocumentReplay'))[1].args[2];
    expect(undo.map((c) => [c.rank, c.from, c.to])).toEqual([
        [4, 'A', 'a'],
        [9, 'B', 'b']
    ]);
});

test('une correction sans cause identifiée ne propose rien', async ({ page }) => {
    await openSheet(page, { ProposeDocumentReplay: { rank: 1, rules: [], family: 0, changes: [] } });
    const at = await onPointOne(page);
    await page.mouse.click(at.x, at.y, { button: 'right' });
    await page.getByTestId('document-sheet-verify').click();
    await expect.poll(async () => (await getWailsCalls(page, 'VerifyDocumentEntry')).length).toBe(1);
    await expect(page.getByTestId('document-sheet-replay')).toHaveCount(0);
});
