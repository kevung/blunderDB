/**
 * document-sheet-frame.spec.js — la planche de vérification tient dans la fenêtre : la modale
 * occupe sa hauteur, la liste des pages défile seule et les deux plateaux restent côte à côte.
 */

import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock, positionA } from './helpers/fixtures.js';

const summary = {
    title: 'Livre',
    entries: 60,
    sure: 0,
    toVerify: 60,
    uncertain: 0,
    complete: 60,
    defaults: { description: 'score 0-0', context: 'ctx', confirmed: false, direction: { description: 'to the right', confirmed: true } }
};
const review = { items: [], refused: [], fallbackRanks: [] };
const sheet = Array.from({ length: 60 }, (_, i) => ({
    rank: i + 1,
    page: i + 1,
    reference: `p. ${i + 1}, Problem 1`,
    position: 'p1',
    state: 'to-verify',
    verified: false,
    rect: { x: 0.1, y: 0.1, w: 0.5, h: 0.3 },
    fields: ['checkers']
}));
// PNG 4 × 3 : une image plus large que haute, comme un plateau scanné.
const image = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAQAAAADCAYAAAC09K7GAAAAFklEQVQI12P4//8/AzYwirKcYTgqEQAAWygH/QiZC0QAAAAASUVORK5CYII=';

for (const size of [
    { width: 1024, height: 800 },
    { width: 900, height: 600 }
]) {
    test(`la planche tient sans défilement de la fenêtre à ${size.width}×${size.height}`, async ({ page }) => {
        await page.setViewportSize(size);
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
                    DocumentDiagramImage: image,
                    ParsePositionText: { position: positionA },
                    PositionToXGID: 'XGID=edited'
                }
            })
        );
        await page.goto('/');
        await expect(page.getByTestId('status-bar')).toContainText('3 / 3');
        await page.keyboard.press('Space');
        await page.locator('.command-input').fill('import_document');
        await page.keyboard.press('Enter');
        await expect(page.getByTestId('document-sheet-board')).toBeVisible();
        await expect(page.getByTestId('document-sheet-image')).toBeVisible();

        const frame = await page.evaluate(() => {
            const overlay = document.querySelector('.modal-overlay');
            const box = document.querySelector('.modal-box');
            const list = document.querySelector('[data-testid="document-sheet-list"]');
            return {
                overlay: [overlay.scrollHeight, overlay.clientHeight],
                box: [box.scrollHeight, box.clientHeight],
                list: [list.scrollHeight, list.clientHeight],
                doc: [document.documentElement.scrollHeight, document.documentElement.clientHeight]
            };
        });
        expect(frame.overlay[0]).toBeLessThanOrEqual(frame.overlay[1]);
        expect(frame.box[0]).toBeLessThanOrEqual(frame.box[1]);
        expect(frame.doc[0]).toBeLessThanOrEqual(frame.doc[1]);
        // La liste des pages défile seule.
        expect(frame.list[0]).toBeGreaterThan(frame.list[1]);

        const origin = await page.getByTestId('document-sheet-image').boundingBox();
        const read = await page.getByTestId('document-sheet-board').boundingBox();
        expect(origin.x + origin.width).toBeLessThanOrEqual(read.x + 1);
        expect(Math.abs(origin.y - read.y)).toBeLessThan(60);
        // La position lue reste utilisable : un plateau d'au moins 200 px de large.
        const board = await page.getByTestId('position-editor-surface').boundingBox();
        expect(board.width).toBeGreaterThanOrEqual(200);
        // Les boutons du pied restent dans la fenêtre.
        const run = await page.getByTestId('document-import-next').boundingBox();
        expect(run.y + run.height).toBeLessThanOrEqual(size.height);
    });
}
