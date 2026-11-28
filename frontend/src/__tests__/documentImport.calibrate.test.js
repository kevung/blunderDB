/**
 * documentImport.calibrate.test.js — le repli assisté, étape temporaire de l'assistant :
 * proposé sur un rendement bas, Échap le quitte sans fermer la modale, la relecture passe
 * le profil à Go. Ancien en-tête :
 * l'affichage de ce que Go rend (liste des refus, offre du repli, champs à
 * vérifier), la confirmation unique et l'import. Les règles de refus se testent
 * en Go (document.Refused).
 */
import { describe, test, expect, beforeEach, afterEach, vi } from 'vitest';
import { render, cleanup, fireEvent, waitFor } from '@testing-library/svelte';
import { get } from 'svelte/store';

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
    AnalyzeDocumentCalibrated: vi.fn(async () => '{"releve":3}'),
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
import { startDocumentImport } from '../services/documentImportService.js';
import { documentImportStore, initialDocumentImport } from '../stores/documentImportStore.js';
import { activeModal, MODAL } from '../stores/uiStore.js';
import DocumentImportModal from '../components/DocumentImportModal.svelte';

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
