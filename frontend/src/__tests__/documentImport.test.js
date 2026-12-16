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
    AnalyzeDocumentCalibrated: vi.fn(async () => '{"releve":3}'),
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
    SetDocumentContext: vi.fn(async () => '{"ctx":1,"more":true}'),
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
import { startDocumentImport, setChoice, cancelDocumentImport, closeDocumentImport, runDocumentImport } from '../services/documentImportService.js';
import { documentResumeStore, resumeDocument, refreshDocumentResume, loadDocumentResume } from '../services/documentResume.js';
import { documentImportStore, initialDocumentImport } from '../stores/documentImportStore.js';
import { activeModal, MODAL, activeTabStore } from '../stores/uiStore.js';
import { activeCollectionStore } from '../stores/collectionStore.js';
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
        // The fields in doubt are outlined where they are edited.
        expect(getByTestId('document-sheet-fields-cube').closest('label')?.classList.contains('doubt')).toBe(true);
        expect(getByTestId('document-sheet-fields-die1').closest('label')?.classList.contains('doubt')).toBe(true);
        expect(getByTestId('document-sheet-fields-turn').closest('label')?.classList.contains('doubt')).toBe(false);
        expect(db.SaveDocumentReleve).toHaveBeenCalledWith('/tmp/livre.pdf', '{"releve":1}');
        // Import is a step of its own: the sure entry imports; the one Go refuses waits, counted.
        expect(queryByTestId('document-import-run')).toBeNull();
        await fireEvent.click(getByTestId('document-import-next'));
        expect(getByTestId('document-import-run').textContent).toContain('1');
        expect(getByTestId('document-import-refused').textContent).toContain('1');
        expect(/** @type {HTMLButtonElement} */ (getByTestId('document-import-fallback')).disabled).toBe(true);
        expect(get(importForegroundStore)).toBe(false);
        await fireEvent.click(getByTestId('document-import-back'));

        await fireEvent.click(getByTestId('document-import-confirm'));
        await waitFor(() => expect(queryByTestId('document-import-confirm')).toBeNull());
        expect(db.ConfirmDocumentReleve).toHaveBeenCalledWith('{"releve":1}');
        expect(db.ConfirmDocumentReleve).toHaveBeenCalledTimes(1);

        await fireEvent.click(getByTestId('document-import-next'));
        await waitFor(() => expect(/** @type {HTMLButtonElement} */ (getByTestId('document-import-fallback')).disabled).toBe(false));
        await fireEvent.click(getByTestId('document-import-fallback'));
        await waitFor(() => expect(getByTestId('document-import-run').textContent).toContain('2'));
        expect(db.ReviewDocumentReleve).toHaveBeenLastCalledWith('{"releve":2}', true, true);

        await fireEvent.click(getByTestId('document-import-complete'));
        await waitFor(() => expect(db.ReviewDocumentReleve).toHaveBeenLastCalledWith('{"releve":2}', false, true));

        // Each count of entries goes back to the verification, on its entries.
        expect(getByTestId('document-import-show-fallback').textContent).toBe('1');
        await fireEvent.click(getByTestId('document-import-show-fallback'));
        await waitFor(() => expect(get(documentImportStore).selection).toEqual([2]));
        expect(get(documentImportStore).rank).toBe(2);
        expect(get(documentImportStore).step).toBe('verify');
        await fireEvent.click(getByTestId('document-import-show-all'));
        await waitFor(() => expect(get(documentImportStore).selection).toEqual([]));
        expect(get(documentImportStore).filters).toEqual([]);

        await fireEvent.click(getByTestId('document-import-next'));
        await fireEvent.click(getByTestId('document-import-run'));
        await waitFor(() => expect(getByTestId('document-import-done')).toBeTruthy());
        expect(db.ImportDocumentReleve).toHaveBeenCalledWith('{"releve":2}', '', false, true, false, true);
        expect(get(importForegroundStore)).toBe(false);
    });

    test('no group switch while reading: the foreground flag is raised and Cancel is off', async () => {
        /** @type {(v: any) => void} */
        const none = () => {};
        let release = none;
        /** @type {any} */ (db.AnalyzeDocument).mockImplementationOnce(() => new Promise((r) => (release = r)));
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        const started = startDocumentImport();
        await waitFor(() => expect(getByTestId('document-import-reading')).toBeTruthy());
        expect(get(importForegroundStore)).toBe(true);
        await waitFor(() => expect(release).not.toBe(none));
        release('{"releve":1}');
        await started;
        await waitFor(() => expect(getByTestId('document-import-next')).toBeTruthy());
        expect(get(importForegroundStore)).toBe(false);
    });

    test('Cancel while reading keeps the pages read: both the assistant and the sheet count them', async () => {
        /** @type {(v: any) => void} */
        const none = () => {};
        let release = none;
        const partial = '{"document":{"partial":{"pages":5,"of":14}}}';
        /** @type {any} */ (db.AnalyzeDocument).mockImplementationOnce(() => new Promise((r) => (release = r)));
        /** @type {any} */ (db.SummarizeDocumentReleve).mockReset().mockResolvedValue({ ...summary(false), partial: { pages: 5, of: 14 } });
        /** @type {any} */ (db.SaveDocumentReleve).mockClear();
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        const started = startDocumentImport();
        await waitFor(() => expect(getByTestId('document-import-reading')).toBeTruthy());
        await waitFor(() => expect(release).not.toBe(none));
        cancelDocumentImport();
        expect(db.CancelImport).toHaveBeenCalled();
        // Go answers the cancellation with the entries of the pages read.
        release(partial);
        await started;
        await waitFor(() => expect(getByTestId('document-import-partial').textContent).toContain('1–5 / 14'));
        expect(getByTestId('document-sheet-partial').textContent).toContain('1–5 / 14');
        expect(getByTestId('document-import-next')).toBeTruthy();
        // Not kept beside the document: reopening it reads it whole.
        expect(db.SaveDocumentReleve).not.toHaveBeenCalled();
    });

    test('the window opens before the file is sniffed and names its stage', async () => {
        /** @type {(v: any) => void} */
        const none = () => {};
        let release = none;
        /** @type {any} */ (db.AnalyzeDocument).mockImplementationOnce(() => new Promise((r) => (release = r)));
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        const started = startDocumentImport();
        await waitFor(() => expect(getByTestId('document-import-reading').dataset.stage).toBe('opening'));
        expect(get(activeModal)).toBe(MODAL.DOCUMENT_IMPORT);
        // As soon as the document is open, its pages are counted while they are examined.
        events['document-analyze:progress']({ stage: 'examine', page: 0, pages: 14, diagrams: 0 });
        await waitFor(() => expect(getByTestId('document-import-reading').dataset.stage).toBe('examining'));
        events['document-analyze:progress']({ stage: 'examine', page: 14, pages: 14, diagrams: 0 });
        await waitFor(() => expect(getByTestId('document-import-progress').textContent).toContain('14 / 14'));
        expect(getByTestId('document-import-reading').dataset.stage).toBe('examining');
        events['document-analyze:progress']({ page: 3, pages: 14, diagrams: 2 });
        await waitFor(() => expect(getByTestId('document-import-reading').dataset.stage).toBe('reading'));
        events['document-analyze:progress']({ page: 14, pages: 14, diagrams: 20 });
        await waitFor(() => expect(getByTestId('document-import-reading').dataset.stage).toBe('finishing'));
        // The end of a scanned book's reading counts its own steps, on the diagrams found.
        events['document-analyze:progress']({ stage: 'finish', page: 25, pages: 100, diagrams: 20 });
        await waitFor(() => expect(getByTestId('document-import-progress').textContent).toContain('25 %'));
        expect(getByTestId('document-import-reading').dataset.stage).toBe('finishing');
        expect(getByTestId('document-import-progress').textContent).toContain('20');
        await waitFor(() => expect(release).not.toBe(none));
        release('{"releve":1}');
        await started;
    });

    test('the summary opens the collection, and Close has the focus', async () => {
        /** @type {any} */ (db.ImportDocumentReleve).mockResolvedValueOnce({
            collectionId: 7,
            collection: 'Livre',
            added: 2,
            repeated: 0,
            entries: 2,
            positions: 2,
            newPositions: 2,
            complete: 0,
            fallback: 0
        });
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport();
        await waitFor(() => expect(getByTestId('document-import-next')).toBeTruthy());
        await fireEvent.click(getByTestId('document-import-next'));
        await fireEvent.click(getByTestId('document-import-run'));
        await waitFor(() => expect(getByTestId('document-import-done')).toBeTruthy());
        expect(document.activeElement).toBe(getByTestId('document-import-close'));
        await fireEvent.click(getByTestId('document-import-open-collection'));
        expect(get(activeModal)).toBe(null);
        await waitFor(() => expect(get(activeCollectionStore)?.id).toBe(7));
        expect(get(activeTabStore)).toBe('collections');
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

    test('the thumbnail beside the board; V verifies and moves on; the filters group the counters', async () => {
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

        // Each filter shows its entries: the sure ones not seen, Home goes to their first.
        await fireEvent.click(getByTestId('document-sheet-filter-unseen'));
        await fireEvent.keyDown(box, { key: 'Home' });
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 2, Problem 1'));
        expect(getByTestId('document-sheet-index').textContent).toBe('p. 2 · 1 / 1');
    });

    test('the read position is edited in place: a field changed, Validate writes the correction', async () => {
        const start = '-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10';
        /** @type {any} */ (db.DocumentSheet).mockImplementationOnce(async (/** @type {string} */ r) => sheet(r).map((e) => ({ ...e, position: `XGID=${start}` })));
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport('/tmp/livre.pdf');
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 4'));
        expect(getByTestId('document-sheet-totals').textContent).toContain('15 + 15');
        expect(getByTestId('document-sheet-verify').textContent).toContain('Validate');
        await fireEvent.change(getByTestId('document-sheet-fields-turn'), { target: { value: '-1' } });
        await fireEvent.change(getByTestId('document-sheet-fields-die1'), { target: { value: '6' } });
        await fireEvent.change(getByTestId('document-sheet-fields-die2'), { target: { value: '3' } });
        await fireEvent.click(getByTestId('document-sheet-verify'));
        await waitFor(() => expect(db.VerifyDocumentEntry).toHaveBeenLastCalledWith('/tmp/livre.pdf', '{"releve":1}', 2, true, 'XGID=-b----E-C---eE---c-e----B-:0:0:-1:63:0:0:0:0:10'));
    });

    test('the cause chips keep their place and the counters follow the verdicts', async () => {
        const { getByTestId, container } = render(DocumentImportModal, { visible: true });
        await startDocumentImport('/tmp/livre.pdf');
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 4'));
        const order = () => [...container.querySelectorAll('.sheet-cause')].map((b) => b.getAttribute('data-testid'));
        expect(order()).toEqual(['document-sheet-cause-checkers', 'document-sheet-cause-cube', 'document-sheet-cause-dice']);
        expect(getByTestId('document-import-summary').textContent).toContain('2');
        await fireEvent.keyDown(getByTestId('document-sheet'), { key: 'v' });
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 5'));
        expect(order()).toEqual(['document-sheet-cause-checkers', 'document-sheet-cause-cube', 'document-sheet-cause-dice']);
        expect(/** @type {HTMLButtonElement} */ (getByTestId('document-sheet-cause-cube')).disabled).toBe(true);
        // Une seule façon de compter : l'en-tête ne recompte pas, les compteurs disent « Verified ».
        expect(getByTestId('document-import-summary').textContent).not.toContain('sure');
        expect(getByTestId('document-sheet-filter-verified').textContent.replace(/\s+/g, ' ')).toContain('Verified 1');
    });

    test('a click on a button hands the focus back to the sheet', async () => {
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport('/tmp/livre.pdf');
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 4'));
        const next = getByTestId('document-sheet-next');
        next.focus();
        await fireEvent.click(next);
        await waitFor(() => expect(document.activeElement).toBe(getByTestId('document-sheet')));
    });

    test('a relevé kept beside the document is taken up again, not read anew', async () => {
        /** @type {any} */ (db.LoadDocumentReleve).mockResolvedValueOnce('{"verified":[2]}');
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport('/tmp/livre.pdf');
        expect(db.AnalyzeDocument).not.toHaveBeenCalled();
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 5'));
    });

    test('a sheet closed part way is offered again, on the entry it was left at, until imported', async () => {
        localStorage.clear();
        /** @type {any} */ (db.LoadDocumentReleve).mockResolvedValue('{}');
        try {
            const { getByTestId } = render(DocumentImportModal, { visible: true });
            await startDocumentImport('/tmp/livre.pdf');
            await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 4'));
            documentImportStore.update((st) => ({ ...st, rank: 3 }));
            closeDocumentImport();
            await waitFor(() => expect(get(documentResumeStore)).toEqual({ path: '/tmp/livre.pdf', title: 'Livre', toTreat: 2 }));

            await resumeDocument();
            await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 5'));
            expect(get(documentResumeStore)).toBeNull();

            /** @type {any} */ (db.ImportDocumentReleve).mockResolvedValueOnce({ collection: 'Livre', added: 1, repeated: 0 });
            await runDocumentImport();
            closeDocumentImport();
            await Promise.resolve();
            expect(get(documentResumeStore)).toBeNull();
            expect(loadDocumentResume()).toBeNull();
        } finally {
            /** @type {any} */ (db.LoadDocumentReleve).mockReset().mockResolvedValue('');
        }
    });

    test('a document whose relevé is gone is no longer offered', async () => {
        localStorage.setItem('blunderdb.documentImport.resume', JSON.stringify({ path: '/tmp/parti.pdf', title: 'Parti', rank: 2 }));
        /** @type {any} */ (db.LoadDocumentReleve).mockResolvedValueOnce('');
        await refreshDocumentResume();
        expect(get(documentResumeStore)).toBeNull();
        expect(loadDocumentResume()).toBeNull();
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
        await waitFor(() => expect(getByTestId('document-sheet-filter-to-verify').textContent).toContain('3'));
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

    test('a context written to the selection is taken back by Ctrl+Z, the relevé of before put back', async () => {
        /** @type {any} */ (db.SetDocumentContext).mockClear();
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport('/tmp/livre.pdf');
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 4'));
        const box = getByTestId('document-sheet');
        await fireEvent.keyDown(box, { key: 'a', ctrlKey: true });
        await fireEvent.change(getByTestId('document-sheet-mass-fields-cube'), { target: { value: '1:1' } });
        await fireEvent.click(getByTestId('document-sheet-mass-verify'));
        await waitFor(() => expect(db.SetDocumentContext).toHaveBeenCalledTimes(1));
        expect(/** @type {any} */ (db.SetDocumentContext).mock.calls[0][2]).toEqual([2, 3, 4]);
        const before = get(documentImportStore).undo?.releve;
        expect(before).toBe('{"more":true}');
        /** @type {any} */ (db.SaveDocumentReleve).mockClear();
        await fireEvent.keyDown(box, { key: 'z', ctrlKey: true });
        await waitFor(() => expect(get(documentImportStore).undo).toBeNull());
        expect(db.SaveDocumentReleve).toHaveBeenCalledWith('/tmp/livre.pdf', before);
        expect(get(documentImportStore).releve).toBe(before);
        expect(db.SetDocumentVerdicts).not.toHaveBeenCalled();
    });

    test('a single write after a mass action drops its undo, so Ctrl+Z cannot erase it', async () => {
        /** @type {any} */ (db.SetDocumentContext).mockClear();
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport('/tmp/livre.pdf');
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 4'));
        const box = getByTestId('document-sheet');
        await fireEvent.keyDown(box, { key: 'a', ctrlKey: true });
        await fireEvent.change(getByTestId('document-sheet-mass-fields-cube'), { target: { value: '1:1' } });
        await fireEvent.click(getByTestId('document-sheet-mass-verify'));
        await waitFor(() => expect(get(documentImportStore).undo).not.toBeNull());
        await fireEvent.click(getByTestId('document-sheet-cell-4'));
        await fireEvent.keyDown(box, { key: 'r' });
        await waitFor(() => expect(db.SetDocumentVerdicts).toHaveBeenCalled());
        await waitFor(() => expect(get(documentImportStore).undo).toBeNull());
    });

    test('a single marked thumbnail in the grid is still a mass write, with its undo', async () => {
        /** @type {any} */ (db.SetDocumentContext).mockClear();
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport('/tmp/livre.pdf');
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 4'));
        const box = getByTestId('document-sheet');
        await fireEvent.keyDown(box, { key: 'g' });
        await fireEvent.keyDown(box, { key: ' ' });
        await fireEvent.change(getByTestId('document-sheet-mass-fields-cube'), { target: { value: '2:1' } });
        await fireEvent.click(getByTestId('document-sheet-mass-verify'));
        await waitFor(() => expect(db.SetDocumentContext).toHaveBeenCalledTimes(1));
        expect(/** @type {any} */ (db.SetDocumentContext).mock.calls[0][2]).toEqual([2]);
        await waitFor(() => expect(get(documentImportStore).undo?.releve).toBe('{"more":true}'));
    });

    test('in the grid the mass bar writes a context to the marked thumbnails', async () => {
        /** @type {any} */ (db.SetDocumentContext).mockClear();
        const { getByTestId, queryByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport('/tmp/livre.pdf');
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 3, Problem 4'));
        const box = getByTestId('document-sheet');
        await fireEvent.keyDown(box, { key: 'g' });
        expect(queryByTestId('document-sheet-mass')).toBeNull();
        await fireEvent.keyDown(box, { key: ' ' });
        await fireEvent.keyDown(box, { key: 'ArrowRight' });
        await fireEvent.keyDown(box, { key: ' ' });
        expect(getByTestId('document-sheet-selection').textContent).toContain('2');
        await fireEvent.change(getByTestId('document-sheet-mass-fields-cube'), { target: { value: '2:1' } });
        await fireEvent.click(getByTestId('document-sheet-mass-verify'));
        await waitFor(() => expect(db.SetDocumentContext).toHaveBeenCalledTimes(1));
        expect(/** @type {any} */ (db.SetDocumentContext).mock.calls[0][2]).toEqual([2, 3]);
        expect(/** @type {any} */ (db.SetDocumentContext).mock.calls[0][5]).toEqual({ cube: '2:1' });
        expect(getByTestId('document-sheet-grid')).toBeTruthy();
        await waitFor(() => expect(queryByTestId('document-sheet-selection')).toBeNull());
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
        const calls = /** @type {any} */ (db.AnalyzeDocument).mock.calls.length;
        const started = startDocumentImport('/tmp/livre.pdf');
        await waitFor(() => expect(db.AnalyzeDocument).toHaveBeenCalledTimes(calls + 1));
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
        const calls = /** @type {any} */ (db.AnalyzeDocument).mock.calls.length;
        const started = startDocumentImport('/tmp/notes.docx');
        await waitFor(() => expect(db.AnalyzeDocument).toHaveBeenCalledTimes(calls + 1));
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

const weak = { title: 'Livre', entries: 4, sure: 0, toVerify: 0, uncertain: 4, complete: 0 };

describe('the assisted fallback', () => {
    beforeEach(() => {
        documentImportStore.set(initialDocumentImport());
        /** @type {any} */ (db.SummarizeDocumentReleve).mockReset().mockResolvedValue(weak);
        /** @type {any} */ (db.ReviewDocumentReleve).mockReset().mockResolvedValue(review({ refused: [] }));
    });
    afterEach(() => cleanup());

    test('offered on a low yield; Escape leaves the step, not the assistant; reading again sends the gestures', async () => {
        const { getByTestId, queryByTestId, container } = render(DocumentImportModal, { visible: true });
        await startDocumentImport();
        await waitFor(() => expect(getByTestId('document-import-calibrate')).toBeTruthy());
        await fireEvent.click(getByTestId('document-import-calibrate'));
        await waitFor(() => expect(getByTestId('document-calibrate')).toBeTruthy());
        // The page of the entry shown (rank 2, the first to treat, page 3), whole.
        expect(db.DocumentDiagramImage).toHaveBeenLastCalledWith('/tmp/livre.pdf', 3, 0, 0, 1, 1);
        expect(/** @type {HTMLButtonElement} */ (getByTestId('document-calibrate-apply')).disabled).toBe(true);

        await fireEvent.keyDown(getByTestId('document-calibrate'), { key: 'Escape' });
        await waitFor(() => expect(queryByTestId('document-calibrate')).toBeNull());
        expect(get(activeModal)).toBe(MODAL.DOCUMENT_IMPORT);
        expect(getByTestId('document-import-summary')).toBeTruthy();

        await fireEvent.click(getByTestId('document-import-calibrate'));
        await waitFor(() => expect(getByTestId('document-calibrate')).toBeTruthy());
        const surface = /** @type {HTMLElement} */ (container.querySelector('.cal-page-image'));
        surface.getBoundingClientRect = () => /** @type {DOMRect} */ ({ left: 0, top: 0, width: 1000, height: 1000, right: 1000, bottom: 1000, x: 0, y: 0, toJSON() {} });
        // The field, dragged; then a checker of each player and the bottom player's home.
        await fireEvent.mouseDown(surface, { clientX: 100, clientY: 200, button: 0 });
        await fireEvent.mouseMove(surface, { clientX: 500, clientY: 400 });
        await fireEvent.mouseUp(surface);
        await fireEvent.mouseDown(surface, { clientX: 120, clientY: 380, button: 0 });
        await fireEvent.mouseDown(surface, { clientX: 140, clientY: 220, button: 0 });
        await fireEvent.mouseDown(surface, { clientX: 450, clientY: 350, button: 0 });
        await waitFor(() => expect(/** @type {HTMLButtonElement} */ (getByTestId('document-calibrate-apply')).disabled).toBe(false));
        await fireEvent.click(getByTestId('document-calibrate-apply'));
        await waitFor(() => expect(db.AnalyzeDocumentCalibrated).toHaveBeenCalled());
        const sent = JSON.parse(/** @type {any} */ (db.AnalyzeDocumentCalibrated).mock.calls[0][3]);
        expect(sent).toEqual({ page: 3, field: { x: 0.1, y: 0.2, w: 0.4, h: 0.2 }, bottom: { x: 0.12, y: 0.38 }, top: { x: 0.14, y: 0.22 }, home: 'right' });
        await waitFor(() => expect(db.SaveDocumentReleve).toHaveBeenLastCalledWith('/tmp/livre.pdf', '{"releve":3}'));
        expect(queryByTestId('document-calibrate')).toBeNull();
    });
});
