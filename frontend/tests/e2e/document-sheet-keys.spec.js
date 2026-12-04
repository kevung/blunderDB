/**
 * document-sheet-keys.spec.js — la saisie à la chaîne au clavier de la planche de vérification :
 * chaque validation au clavier passe par les mêmes appels que la souris.
 */

import { test, expect } from '@playwright/test';
import { installWailsMock, getWailsCalls } from './helpers/wailsMock.js';
import { openLibraryMock, positionA } from './helpers/fixtures.js';

const START = '-b----E-C---eE---c-e----B-';
const at = (/** @type {string} */ ctx) => `XGID=${START}:${ctx}`;
const summary = {
    title: 'Livre',
    entries: 3,
    sure: 0,
    toVerify: 3,
    uncertain: 0,
    complete: 0,
    defaults: { description: 'score 0-0', context: 'ctx', confirmed: true, direction: { description: 'to the right', confirmed: true } }
};
const review = { items: [], refused: [], fallbackRanks: [] };
// La file met les doutes de dés avant ceux de videau : 1, 3, puis 2.
const sheet = [
    {
        rank: 1,
        page: 2,
        reference: 'Problem 1',
        position: at('0:0:1:63:0:0:0:0:10'),
        state: 'to-verify',
        verified: false,
        fields: ['dice'],
        reasons: { dice: 'dice 6-3 named beside the diagram, none drawn: one source, not confirmed' }
    },
    { rank: 2, page: 2, reference: 'Problem 2', position: at('0:0:1:00:0:0:0:0:10'), state: 'to-verify', verified: false, fields: ['cube'] },
    { rank: 3, page: 2, reference: 'Problem 3', position: at('0:0:1:00:0:0:0:0:10'), state: 'to-verify', verified: false, fields: ['dice'] }
];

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
                VerifyDocumentEntry: '{"r":3}',
                ProposeDocumentReplay: { rank: 0, rules: [], family: 0, changes: [] },
                SetDocumentContext: '{"r":5}'
            }
        })
    );
    await page.goto('/');
    await expect(page.getByTestId('status-bar')).toContainText('3 / 3');
    await page.keyboard.press('Space');
    await page.locator('.command-input').fill('import_document');
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('document-sheet-reference')).toHaveText('Problem 1');
    await page.getByTestId('document-sheet').focus();
}

const verifyCalls = (page) => getWailsCalls(page, 'VerifyDocumentEntry');

test('Entrée garde la légende, deux chiffres valident les dés, la file passe par cause', async ({ page }) => {
    await openSheet(page);
    await expect(page.getByTestId('document-sheet-typing')).toContainText('6-3');
    await expect(page.getByTestId('document-sheet-queue')).toContainText('1 / 3');
    // La légende est déjà dans la lecture : Entrée est un verdict, sans correction.
    await page.keyboard.press('Enter');
    await expect.poll(async () => (await verifyCalls(page)).length).toBe(1);
    expect((await verifyCalls(page))[0].args.slice(2, 5)).toEqual([1, true, '']);
    // La suivante de la file est l'autre doute de dés, pas l'entrée 2.
    await expect(page.getByTestId('document-sheet-reference')).toHaveText('Problem 3');
    await page.keyboard.press('5');
    await expect(page.getByTestId('document-sheet-typing')).toHaveClass(/pending/);
    await page.keyboard.press('2');
    await expect.poll(async () => (await verifyCalls(page)).length).toBe(2);
    const [, call] = await verifyCalls(page);
    expect(call.args.slice(2, 4)).toEqual([3, true]);
    expect(call.args[4]).toBe(at('0:0:1:52:0:0:0:0:10'));
    expect((await getWailsCalls(page, 'ProposeDocumentReplay')).length).toBe(1);
    await expect(page.getByTestId('document-sheet-reference')).toHaveText('Problem 2');
});

test('C puis Entrée corrige le videau ; le point refait la même correction sur la suivante', async ({ page }) => {
    await openSheet(page);
    await page.keyboard.press('c');
    await page.keyboard.press('c');
    await page.keyboard.press('Enter');
    await expect.poll(async () => (await verifyCalls(page)).length).toBe(1);
    expect((await verifyCalls(page))[0].args[4]).toBe(at('1:-1:1:63:0:0:0:0:10'));
    await expect(page.getByTestId('document-sheet-typing-redo')).toBeVisible();
    await expect(page.getByTestId('document-sheet-reference')).toHaveText('Problem 3');
    await page.keyboard.press('.');
    await expect.poll(async () => (await verifyCalls(page)).length).toBe(2);
    expect((await verifyCalls(page))[1].args[4]).toBe(at('1:-1:1:00:0:0:0:0:10'));
});

test('T, M 3 5 puis P : le score est posé sur la suite de la page, à vérifier', async ({ page }) => {
    await openSheet(page);
    await page.keyboard.press('t');
    for (const k of ['m', '3', '5']) await page.keyboard.press(k);
    await page.keyboard.press('p');
    await expect(page.getByTestId('document-sheet-typing')).toHaveClass(/pending/);
    await page.keyboard.press('Enter');
    await expect.poll(async () => (await getWailsCalls(page, 'SetDocumentContext')).length).toBe(1);
    const [ctx] = await getWailsCalls(page, 'SetDocumentContext');
    expect(ctx.args[2]).toEqual([2, 3]);
    expect(ctx.args[5]).toEqual({ score: '2:0:0:5' });
    expect(ctx.args[6]).toBe(false);
    // Le trait et le score tapés restent au brouillon de l'entrée montrée, que Entrée écrit.
    await page.keyboard.press('Enter');
    await expect.poll(async () => (await verifyCalls(page)).length).toBe(1);
    expect((await verifyCalls(page))[0].args[4]).toBe(at('0:0:-1:63:2:0:0:5:10'));
});

test('dans un champ de saisie, les chiffres ne valident rien ; Échap sort du mode score sans fermer', async ({ page }) => {
    await openSheet(page);
    await page.getByTestId('document-sheet-page').focus();
    await page.keyboard.press('6');
    await page.keyboard.press('3');
    await page.getByTestId('document-sheet').focus();
    await page.keyboard.press('m');
    await expect(page.getByTestId('document-sheet-typing')).toHaveClass(/pending/);
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('document-sheet-typing')).not.toHaveClass(/pending/);
    await expect(page.getByTestId('document-sheet')).toBeVisible();
    expect((await verifyCalls(page)).length).toBe(0);
});
