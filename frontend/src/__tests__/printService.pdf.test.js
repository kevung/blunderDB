import { describe, test, expect, vi } from 'vitest';

// Une feuille s'enregistre toujours en PDF, dessiné par le moteur, puis
// s'ouvre dans la visionneuse ; aucune page HTML n'est proposée.

const SaveBoardImageDialog = vi.fn(async (/** @type {any[]} */ ..._a) => '/tmp/feuille.pdf');
const OpenLocalPage = vi.fn(async (/** @type {any[]} */ ..._a) => undefined);
vi.mock('../../wailsjs/go/gui/App.js', () => ({
    SaveBoardImageDialog: (/** @type {any[]} */ ...a) => SaveBoardImageDialog(...a),
    OpenLocalPage: (/** @type {any[]} */ ...a) => OpenLocalPage(...a)
}));
vi.mock('../services/databaseService.js', () => ({ setStatusBarMessage: vi.fn() }));
vi.mock('../services/longOpService.js', () => ({
    runLongOp: async (/** @type {string} */ _k, /** @type {() => Promise<number>} */ start) => {
        await start();
        return { status: 'done' };
    }
}));

const { printSheet, pdfName } = await import('../services/printService.js');

describe('impression en PDF', () => {
    test('le nom proposé passe en .pdf', () => {
        expect(pdfName('blunderdb-match-3.html')).toBe('blunderdb-match-3.pdf');
        expect(pdfName('a.HTM')).toBe('a.pdf');
    });

    test('la feuille est demandée en PDF, lancée sur ce chemin puis ouverte', async () => {
        const start = vi.fn(async (/** @type {string} */ _p) => 7);
        const path = await printSheet('feuille.html', { saved: 's', failed: 'f', cancelled: 'c' }, start);
        expect(path).toBe('/tmp/feuille.pdf');
        expect(SaveBoardImageDialog).toHaveBeenCalledWith('pdf', 'feuille.pdf');
        expect(start).toHaveBeenCalledWith('/tmp/feuille.pdf');
        expect(OpenLocalPage).toHaveBeenCalledWith('/tmp/feuille.pdf');
    });
});
