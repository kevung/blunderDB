/**
 * documentImport.test.js — l'assistant d'import de document, composant monté :
 * l'affichage de ce que Go rend (liste des refus, offre du repli, champs à
 * vérifier), la confirmation unique et l'import. Les règles de refus se testent
 * en Go (document.Refused).
 */
import { describe, test, expect, beforeEach, afterEach, vi } from 'vitest';
import { render, cleanup, fireEvent, waitFor } from '@testing-library/svelte';
import { get } from 'svelte/store';

const summary = (/** @type {boolean} */ confirmed) => ({
    title: 'Livre',
    entries: 2,
    sure: 1,
    toVerify: 1,
    uncertain: 0,
    complete: 1,
    defaults: { description: 'score 0-0', context: 'ctx', confirmed, direction: { description: 'to the right', confirmed } }
});
const review = (over = {}) => ({
    items: [
        { rank: 2, reference: 'p. 3, Problem 4', state: 'to-verify', checkers: 'sure', context: 'to-verify', complete: false, held: true, fallback: false, fields: ['cube', 'dice'], note: 'prose' }
    ],
    refused: [2],
    fallbackRanks: [],
    ...over
});

// Rank 1 is sure; rank 2 and 3 to verify — verified once VerifyDocumentEntry said so.
const sheet = (/** @type {string} */ releve) => {
    /** @type {{verified?: number[], sampled?: number[], rejected?: number[], more?: boolean}} */
    let v = {};
    try {
        v = JSON.parse(releve);
    } catch {
        /* a relevé of the mock */
    }
    const verdicts = (/** @type {number} */ rank) => ({ verified: !!v.verified?.includes(rank), sampled: !!v.sampled?.includes(rank), rejected: !!v.rejected?.includes(rank) });
    return [
        { rank: 1, page: 2, reference: 'p. 2, Problem 1', position: 'p1', state: 'sure', ...verdicts(1), fields: [], rect: { x: 0.1, y: 0.1, w: 0.5, h: 0.3 } },
        { rank: 2, page: 3, reference: 'p. 3, Problem 4', position: 'p2', state: 'to-verify', ...verdicts(2), fields: ['cube', 'dice'], rect: { x: 0.1, y: 0.5, w: 0.5, h: 0.3 } },
        { rank: 3, page: 3, reference: 'p. 3, Problem 5', position: 'p3', state: 'to-verify', ...verdicts(3), fields: ['checkers'] },
        ...(v.more ? [{ rank: 4, page: 5, reference: 'p. 5, Problem 9', position: 'p4', state: 'uncertain', ...verdicts(4), fields: ['dice'] }] : [])
    ];
};

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    AnalyzeDocument: vi.fn(async () => '{"releve":1}'),
    SummarizeDocumentReleve: vi.fn(),
    ReviewDocumentReleve: vi.fn(),
    ConfirmDocumentReleve: vi.fn(async () => '{"releve":2}'),
    ImportDocumentReleve: vi.fn(async () => ({ collection: 'Livre', added: 2, repeated: 0, entries: 2, positions: 2, newPositions: 2, complete: 0, fallback: 1 })),
    GetAllCollections: vi.fn(async () => []),
    CancelImport: vi.fn(async () => {}),
    DocumentSheet: vi.fn(async (/** @type {string} */ r) => sheet(r)),
    LoadDocumentReleve: vi.fn(async () => ''),
    SaveDocumentReleve: vi.fn(async () => '/tmp/livre.pdf.releve.json'),
    VerifyDocumentEntry: vi.fn(async (/** @type {string} */ _p, /** @type {string} */ _r, /** @type {number} */ rank, /** @type {boolean} */ verified, /** @type {string} */ pos) =>
        JSON.stringify({ verified: verified ? [rank] : [], pos })
    ),
    SetDocumentVerdicts: vi.fn(async (/** @type {string} */ _p, /** @type {string} */ r, /** @type {{rank: number, verdict: string}[]} */ list) => {
        /** @type {Record<string, any>} */
        const v = { ...(r.startsWith('{"v"') ? JSON.parse(r).v : {}), more: true };
        for (const k of ['verified', 'sampled', 'rejected']) v[k] = (v[k] ?? []).filter((/** @type {number} */ x) => !list.some((l) => l.rank === x));
        for (const l of list) if (l.verdict) v[l.verdict].push(l.rank);
        return JSON.stringify({ v, ...v });
    }),
    DocumentDiagramImage: vi.fn(async () => 'data:image/png;base64,AAAA'),
    ParsePositionText: vi.fn(async () => ({ position: null }))
}));
const events = /** @type {Record<string, (p: any) => void>} */ ({});
vi.mock('../../wailsjs/runtime/runtime.js', () => ({
    EventsOn: vi.fn((/** @type {string} */ name, /** @type {(p: any) => void} */ fn) => {
        events[name] = fn;
        return () => {};
    })
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({ OpenDocumentDialog: vi.fn(async () => '/tmp/livre.pdf'), ReadFileContent: vi.fn(), IsBlunderDBArchive: vi.fn(async () => false) }));

import * as db from '../../wailsjs/go/database/Database.js';
import * as app from '../../wailsjs/go/gui/App.js';
import { startDocumentImport, setChoice, cancelDocumentImport } from '../services/documentImportService.js';
import { documentImportStore, initialDocumentImport } from '../stores/documentImportStore.js';
import { activeModal, MODAL } from '../stores/uiStore.js';
import { importForegroundStore } from '../stores/groupActivityStore.js';
import DocumentImportModal from '../components/DocumentImportModal.svelte';

describe('the assistant, mounted', () => {
    beforeEach(() => {
        documentImportStore.set(initialDocumentImport());
        /** @type {any} */ (db.SummarizeDocumentReleve).mockReset().mockResolvedValueOnce(summary(false)).mockResolvedValue(summary(true));
        // Go's answers: nothing offered before the defaults are confirmed; then the fallback takes rank 2.
        /** @type {any} */ (db.ReviewDocumentReleve)
            .mockReset()
            .mockResolvedValueOnce(review())
            .mockImplementation(async (/** @type {any} */ _r, /** @type {any} */ _complete, /** @type {any} */ fallback) =>
                review({ fallbackRanks: [2], refused: fallback ? [] : [2], items: [{ ...review().items[0], held: !fallback, fallback }] })
            );
    });
    afterEach(() => cleanup());

    test('what Go says is what is shown; confirmation is one gesture; the choices go back to Go', async () => {
        const { getByTestId, queryByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport();
        expect(get(activeModal)).toBe(MODAL.DOCUMENT_IMPORT);
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 4'));
        expect(getByTestId('document-sheet-fields').textContent).toContain('cube, dice');
        expect(db.SaveDocumentReleve).toHaveBeenCalledWith('/tmp/livre.pdf', '{"releve":1}');
        // The sure entry imports now; the one Go refuses waits, counted beside the button.
        expect(getByTestId('document-import-run').textContent).toContain('1');
        expect(getByTestId('document-import-refused').textContent).toContain('1');
        expect(/** @type {HTMLButtonElement} */ (getByTestId('document-import-fallback')).disabled).toBe(true);
        expect(get(importForegroundStore)).toBe(false);

        await fireEvent.click(getByTestId('document-import-confirm'));
        await waitFor(() => expect(queryByTestId('document-import-confirm')).toBeNull());
        expect(db.ConfirmDocumentReleve).toHaveBeenCalledWith('{"releve":1}');
        expect(db.ConfirmDocumentReleve).toHaveBeenCalledTimes(1);

        await waitFor(() => expect(/** @type {HTMLButtonElement} */ (getByTestId('document-import-fallback')).disabled).toBe(false));
        await fireEvent.click(getByTestId('document-import-fallback'));
        await waitFor(() => expect(getByTestId('document-import-run').textContent).toContain('2'));
        expect(db.ReviewDocumentReleve).toHaveBeenLastCalledWith('{"releve":2}', false, true);

        await fireEvent.click(getByTestId('document-import-complete'));
        await waitFor(() => expect(db.ReviewDocumentReleve).toHaveBeenLastCalledWith('{"releve":2}', true, true));

        await fireEvent.click(getByTestId('document-import-run'));
        await waitFor(() => expect(getByTestId('document-import-done')).toBeTruthy());
        expect(db.ImportDocumentReleve).toHaveBeenCalledWith('{"releve":2}', '', true, true, false, true);
        expect(get(importForegroundStore)).toBe(false);
    });

    test('no group switch while reading: the foreground flag is raised and Cancel is off', async () => {
        /** @type {(v: any) => void} */
        let release = () => {};
        /** @type {any} */ (db.AnalyzeDocument).mockImplementationOnce(() => new Promise((r) => (release = r)));
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        const started = startDocumentImport();
        await waitFor(() => expect(getByTestId('document-import-reading')).toBeTruthy());
        expect(get(importForegroundStore)).toBe(true);
        release('{"releve":1}');
        await started;
        await waitFor(() => expect(getByTestId('document-import-run')).toBeTruthy());
        expect(get(importForegroundStore)).toBe(false);
    });

    test('a review answered after a newer choice is ignored', async () => {
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport();
        await waitFor(() => expect(getByTestId('document-sheet')).toBeTruthy());
        /** @type {(v: any) => void} */
        let slow = () => {};
        /** @type {any} */ (db.ReviewDocumentReleve).mockReset();
        /** @type {any} */ (db.ReviewDocumentReleve).mockImplementationOnce(() => new Promise((r) => (slow = r))).mockResolvedValueOnce(review({ refused: [], items: [] }));
        const first = setChoice('acceptComplete', true);
        const second = setChoice('fallback', true);
        await second;
        expect(get(documentImportStore).review.refused).toEqual([]);
        slow(review({ refused: [2, 99] }));
        await first;
        expect(get(documentImportStore).review.refused).toEqual([]);
    });
});

describe('the verification sheet', () => {
    beforeEach(() => {
        documentImportStore.set(initialDocumentImport());
        /** @type {any} */ (db.SummarizeDocumentReleve).mockReset().mockResolvedValue(summary(true));
        /** @type {any} */ (db.ReviewDocumentReleve).mockReset().mockResolvedValue(review());
        /** @type {any} */ (db.VerifyDocumentEntry).mockClear();
        /** @type {any} */ (db.AnalyzeDocument).mockClear();
    });
    afterEach(() => cleanup());

    test('the thumbnail beside the board; V verifies and moves on; E corrects; the counters filter', async () => {
        const { getByTestId, findByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport('/tmp/livre.pdf');
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 4'));
        expect(/** @type {HTMLImageElement} */ (await findByTestId('document-sheet-image')).src).toContain('data:image/png');
        expect(db.DocumentDiagramImage).toHaveBeenCalledWith('/tmp/livre.pdf', 3, 0.1, 0.5, 0.5, 0.3);
        expect(getByTestId('document-sheet-filter-to-verify').textContent).toContain('2');

        const box = getByTestId('document-sheet');
        await fireEvent.keyDown(box, { key: 'v' });
        expect(db.VerifyDocumentEntry).toHaveBeenLastCalledWith('/tmp/livre.pdf', '{"releve":1}', 2, true, '');
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 5'));
        expect(getByTestId('document-sheet-filter-verified').textContent).toContain('1');
        // The entry has no rectangle: no thumbnail, the board alone.
        expect(getByTestId('document-sheet-noimage')).toBeTruthy();

        await fireEvent.keyDown(box, { key: 'e' });
        const input = /** @type {HTMLInputElement} */ (await findByTestId('document-sheet-xgid'));
        await fireEvent.input(input, { target: { value: 'XGID=corrige' } });
        await fireEvent.keyDown(input, { key: 'Enter' });
        expect(db.VerifyDocumentEntry).toHaveBeenLastCalledWith('/tmp/livre.pdf', expect.any(String), 3, true, 'XGID=corrige');

        // The counters add up: the sure entries join the list, Home goes to its first.
        await fireEvent.click(getByTestId('document-sheet-filter-sure'));
        await fireEvent.keyDown(box, { key: 'Home' });
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 2, Problem 1'));
        expect(getByTestId('document-sheet-index').textContent).toBe('1 / 2 · p. 2');
    });

    test('a relevé kept beside the document is taken up again, not read anew', async () => {
        /** @type {any} */ (db.LoadDocumentReleve).mockResolvedValueOnce('{"verified":[2]}');
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport('/tmp/livre.pdf');
        expect(db.AnalyzeDocument).not.toHaveBeenCalled();
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 5'));
    });
});

describe('mass verdicts', () => {
    beforeEach(() => {
        documentImportStore.set(initialDocumentImport());
        /** @type {any} */ (db.SummarizeDocumentReleve).mockReset().mockResolvedValue(summary(true));
        /** @type {any} */ (db.ReviewDocumentReleve).mockReset().mockResolvedValue(review());
        /** @type {any} */ (db.SetDocumentVerdicts).mockClear();
        /** @type {any} */ (db.LoadDocumentReleve).mockResolvedValueOnce('{"more":true}');
    });
    afterEach(() => cleanup());

    test('Ctrl+A then V judges the list in one write; Ctrl+Z puts the verdicts back; R rejects', async () => {
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport('/tmp/livre.pdf');
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 4'));
        expect(getByTestId('document-sheet-cell-4')).toBeTruthy();
        const box = getByTestId('document-sheet');
        await fireEvent.keyDown(box, { key: 'a', ctrlKey: true });
        expect(getByTestId('document-sheet-selection').textContent).toContain('3');
        await fireEvent.keyDown(box, { key: 'v' });
        expect(db.SetDocumentVerdicts).toHaveBeenCalledTimes(1);
        expect(/** @type {any} */ (db.SetDocumentVerdicts).mock.calls[0][2]).toEqual([
            { rank: 2, verdict: 'verified' },
            { rank: 3, verdict: 'verified' },
            { rank: 4, verdict: 'verified' }
        ]);
        await waitFor(() => expect(getByTestId('document-sheet-filter-verified').textContent).toContain('3'));
        await fireEvent.keyDown(box, { key: 'z', ctrlKey: true });
        expect(/** @type {any} */ (db.SetDocumentVerdicts).mock.calls[1][2]).toEqual([
            { rank: 2, verdict: '' },
            { rank: 3, verdict: '' },
            { rank: 4, verdict: '' }
        ]);
        await waitFor(() => expect(getByTestId('document-sheet-filter-to-verify').textContent).toContain('2'));
        // Escape empties the selection Ctrl+Z gave back, the assistant stays open.
        await fireEvent.keyDown(window, { key: 'Escape' });
        await waitFor(() => expect(() => getByTestId('document-sheet-selection')).toThrow());
        expect(getByTestId('document-sheet')).toBeTruthy();

        await fireEvent.click(getByTestId('document-sheet-cell-4'));
        await fireEvent.keyDown(box, { key: 'r' });
        expect(/** @type {any} */ (db.SetDocumentVerdicts).mock.lastCall[2]).toEqual([{ rank: 4, verdict: 'rejected' }]);
        await waitFor(() => expect(getByTestId('document-sheet-filter-rejected').textContent).toContain('1'));
    });

    test('a mismatch in a sample leaves it to verify, selected; the others seen are verified', async () => {
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport('/tmp/livre.pdf');
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 4'));
        const box = getByTestId('document-sheet');
        // Three to treat: the sample is the whole family, verified once seen.
        await fireEvent.keyDown(box, { key: 's' });
        expect(getByTestId('document-sheet-sample').textContent).toContain('3');
        await fireEvent.keyDown(box, { key: ' ' });
        expect(getByTestId('document-sheet-marked').textContent).toContain('1');
        await fireEvent.keyDown(box, { key: 'Enter' });
        expect(/** @type {any} */ (db.SetDocumentVerdicts).mock.lastCall[2]).toEqual([
            { rank: 3, verdict: 'verified' },
            { rank: 4, verdict: 'verified' }
        ]);
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 4'));
        expect(get(documentImportStore).selection).toEqual([2]);
    });

    test('the grid validates what is not marked and moves on; Escape leaves it, not the assistant', async () => {
        const { getByTestId, queryByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport('/tmp/livre.pdf');
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 4'));
        const box = getByTestId('document-sheet');
        await fireEvent.keyDown(box, { key: 'g' });
        expect(getByTestId('document-sheet-grid')).toBeTruthy();
        await fireEvent.keyDown(window, { key: 'Escape' });
        await waitFor(() => expect(queryByTestId('document-sheet-grid')).toBeNull());
        expect(getByTestId('document-sheet')).toBeTruthy();
        await fireEvent.keyDown(box, { key: 'g' });
        await fireEvent.keyDown(box, { key: 'ArrowRight' });
        await fireEvent.keyDown(box, { key: ' ' });
        await fireEvent.keyDown(box, { key: 'Enter' });
        expect(/** @type {any} */ (db.SetDocumentVerdicts).mock.lastCall[2]).toEqual([
            { rank: 2, verdict: 'verified' },
            { rank: 4, verdict: 'verified' }
        ]);
    });
});

describe('the sheet helpers', () => {
    test('a family of more than 200 is sampled 20 at a time, a small one whole', async () => {
        const { sampleSize } = await import('../stores/documentImportStore.js');
        const { drawSample } = await import('../services/documentImportService.js');
        expect([sampleSize(4), sampleSize(150), sampleSize(201)]).toEqual([4, 10, 20]);
        const family = Array.from({ length: 50 }, (_, i) => /** @type {any} */ ({ rank: i + 1 }));
        const drawn = drawSample(family, 10, () => 0.5);
        expect(drawn).toHaveLength(10);
        expect(drawn.map((e) => e.rank)).toEqual([...drawn.map((e) => e.rank)].sort((a, b) => a - b));
    });
});

describe('reading progress and cancellation', () => {
    beforeEach(() => {
        documentImportStore.set(initialDocumentImport());
        /** @type {any} */ (db.SummarizeDocumentReleve).mockReset().mockResolvedValue(summary(true));
        /** @type {any} */ (db.ReviewDocumentReleve).mockReset().mockResolvedValue(review());
        /** @type {any} */ (app.OpenDocumentDialog).mockClear();
        /** @type {any} */ (db.CancelImport).mockClear();
    });
    afterEach(() => cleanup());

    test('a given path skips the file dialog', async () => {
        await startDocumentImport('/tmp/donne.pdf');
        expect(app.OpenDocumentDialog).not.toHaveBeenCalled();
        expect(db.AnalyzeDocument).toHaveBeenLastCalledWith('/tmp/donne.pdf', '', '');
    });

    test('the progress event is shown, and Cancel stops the reading', async () => {
        /** @type {(e: any) => void} */ let fail = () => {};
        /** @type {any} */ (db.AnalyzeDocument).mockImplementationOnce(() => new Promise((_, reject) => (fail = reject)));
        const { findByTestId, getByTestId } = render(DocumentImportModal, { visible: true });
        const started = startDocumentImport('/tmp/livre.pdf');
        await waitFor(() => expect(get(documentImportStore).phase).toBe('reading'));
        events['document-analyze:progress']({ page: 37, pages: 212, diagrams: 54 });
        expect((await findByTestId('document-import-progress')).textContent).toContain('37 / 212');
        await fireEvent.click(getByTestId('document-import-cancel'));
        expect(db.CancelImport).toHaveBeenCalled();
        fail(new Error('context canceled'));
        await started;
        expect(get(documentImportStore).phase).toBe('idle');
        expect(get(activeModal)).not.toBe(MODAL.DOCUMENT_IMPORT);
        cancelDocumentImport();
    });

    test('a written document counts its pictures, not pages', async () => {
        /** @type {(e: any) => void} */ let fail = () => {};
        /** @type {any} */ (db.AnalyzeDocument).mockImplementationOnce(() => new Promise((_, reject) => (fail = reject)));
        const { findByTestId, getByTestId } = render(DocumentImportModal, { visible: true });
        const started = startDocumentImport('/tmp/notes.docx');
        await waitFor(() => expect(get(documentImportStore).phase).toBe('reading'));
        events['document-analyze:progress']({ page: 3, pages: 9, diagrams: 2 });
        const text = (await findByTestId('document-import-progress')).textContent ?? '';
        expect(text).toContain('3 / 9');
        expect(text).not.toMatch(/^\s*page/);
        await fireEvent.click(getByTestId('document-import-cancel'));
        fail(new Error('context canceled'));
        await started;
        cancelDocumentImport();
    });
});
