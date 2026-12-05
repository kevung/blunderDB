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

test('la barre de masse corrige les dés de la sélection et la valide ; Ctrl+A puis V juge ; Par champ pose un contexte sur une plage', async ({ page }) => {
    // Three writes, two grids and a range: longer than the suite's default budget.
    test.setTimeout(30000);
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
                SetDocumentVerdicts: '{"r":2}',
                SetDocumentContext: '{"r":5}'
            }
        })
    );
    await page.goto('/');
    await expect(page.getByTestId('status-bar')).toContainText('3 / 3');
    await page.keyboard.press('Space');
    await page.locator('.command-input').fill('import_document');
    await page.keyboard.press('Enter');

    await expect(page.getByTestId('document-sheet-index')).toHaveText('p. 1 · 1 / 30');
    await expect(page.getByTestId('document-sheet-cell-30')).toHaveCount(1);
    // Une cause de doute filtre : les dés seuls.
    await page.getByTestId('document-sheet-cause-dice').click();
    await expect(page.getByTestId('document-sheet-index')).toHaveText('p. 1 · 1 / 15');
    await page.getByTestId('document-sheet').focus();
    await page.keyboard.press('Control+a');
    await expect(page.getByTestId('document-sheet-selection')).toContainText('15');
    // The mass bar stands in for the one-entry rows; the boards stay in view.
    await expect(page.getByTestId('document-sheet-state')).toHaveCount(0);
    await expect(page.getByTestId('document-sheet-typing')).toHaveCount(0);
    await expect(page.getByTestId('position-editor-surface')).toBeInViewport();
    // La barre de masse : des dés posés sur les quinze, validées en une écriture.
    await page.getByTestId('document-sheet-mass-fields-die1').selectOption('6');
    await page.getByTestId('document-sheet-mass-fields-die2').selectOption('3');
    await expect(page.getByTestId('document-sheet-mass-verify')).toContainText('Apply');
    await page.getByTestId('document-sheet-mass-verify').click();
    await expect.poll(async () => (await getWailsCalls(page, 'SetDocumentContext')).length).toBe(1);
    const [ctx] = await getWailsCalls(page, 'SetDocumentContext');
    expect(ctx.args[2]).toHaveLength(15);
    expect(ctx.args[5]).toEqual({ dice: '63' });
    expect(ctx.args[6]).toBe(true);
    await expect(page.getByTestId('document-sheet-selection')).toHaveCount(0);

    // The toolbar button selects what the filters show, like Ctrl+A.
    await page.getByTestId('document-sheet-select-all').click();
    await expect(page.getByTestId('document-sheet-select-all')).toHaveAttribute('aria-pressed', 'true');
    await page.keyboard.press('v');
    await expect.poll(async () => (await getWailsCalls(page, 'SetDocumentVerdicts')).length).toBe(1);
    const [call] = await getWailsCalls(page, 'SetDocumentVerdicts');
    expect(call.args[2]).toHaveLength(15);
    expect(call.args[2][0]).toEqual({ rank: 2, verdict: 'verified' });
    await expect(page.getByTestId('document-sheet-undo')).toBeVisible();

    await page.getByTestId('document-sheet-cause-dice').click();
    await page.keyboard.press('g');
    // The grid shows the rows its height holds, whole, without scrolling.
    const grid = page.getByTestId('document-sheet-grid');
    await expect(grid.locator('button svg').first()).toBeVisible();
    await expect.poll(() => grid.evaluate((g) => g.scrollHeight <= g.clientHeight + 1)).toBe(true);
    const ranks = async () => await grid.locator('button').evaluateAll((cells) => cells.map((c) => Number(c.dataset.testid?.split('-').pop())));
    const first = await ranks();
    expect(first.length % 3).toBe(0);
    expect(first.length).toBeLessThan(15);
    // Enter validates the pairs shown; the next grid starts after the last of them.
    await page.keyboard.press('Enter');
    await expect.poll(async () => (await getWailsCalls(page, 'SetDocumentVerdicts')).length).toBe(2);
    expect((await getWailsCalls(page, 'SetDocumentVerdicts'))[1].args[2]).toEqual(first.map((rank) => ({ rank, verdict: 'verified' })));
    await expect.poll(async () => (await ranks())[0]).toBeGreaterThan(first[first.length - 1]);
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('document-sheet-grid')).toHaveCount(0);
    await expect(page.getByTestId('document-sheet')).toBeVisible();

    // Par champ : une ligne par entrée douteuse sur les dés, et le contexte d'une plage de pages.
    await page.getByTestId('document-sheet-view-field').click();
    await expect(page.getByTestId('document-sheet-band')).toBeVisible();
    await expect(page.getByTestId('document-sheet-band-rows').locator('.sheet-band-row')).toHaveCount(15);
    await page.getByTestId('document-sheet-range-fields-score').selectOption('money');
    await page.getByTestId('document-sheet-range-apply').click();
    await expect.poll(async () => (await getWailsCalls(page, 'SetDocumentContext')).length).toBe(2);
    const range = (await getWailsCalls(page, 'SetDocumentContext'))[1].args;
    expect(range[2]).toEqual([]);
    expect(range[3]).toBe(1);
    expect(range[5]).toEqual({ score: '0:0:0:0' });
    expect(range[6]).toBe(false);
});
