/**
 * documentImport.add.test.js — un diagramme manqué : le « + » d'une page de la planche ouvre la
 * page entière, la zone tracée coin à coin part à Go (AddDocumentDiagram) et l'entrée ajoutée
 * devient l'entrée montrée ; Échap quitte l'étape sans fermer l'assistant.
 */
import { describe, test, expect, beforeEach, afterEach, vi } from 'vitest';
import { render, cleanup, fireEvent, waitFor } from '@testing-library/svelte';
import { get } from 'svelte/store';

const zone = { x: 0.1, y: 0.5, w: 0.4, h: 0.3 };
const sheet = (/** @type {string} */ releve) => [
    ...(releve.includes('unread')
        ? [
              {
                  rank: 1,
                  page: 1,
                  reference: 'p. 1',
                  position: '',
                  state: 'uncertain',
                  verified: false,
                  sampled: false,
                  rejected: false,
                  fields: ['checkers'],
                  rect: { x: 0.1, y: 0.5, w: 0.4, h: 0.3 }
              }
          ]
        : []),
    {
        rank: releve.includes('unread') ? 2 : 1,
        page: 2,
        reference: 'p. 2, Problem 1',
        position: 'p1',
        state: 'to-verify',
        verified: false,
        sampled: false,
        rejected: false,
        fields: ['cube'],
        rect: { x: 0.1, y: 0.1, w: 0.5, h: 0.3 }
    },
    ...(releve.includes('added')
        ? [
              {
                  rank: 2,
                  page: 2,
                  reference: 'p. 2',
                  position: 'p9',
                  state: 'to-verify',
                  verified: false,
                  sampled: false,
                  rejected: false,
                  fields: ['checkers'],
                  rect: { x: 0.12, y: 0.52, w: 0.35, h: 0.25 }
              }
          ]
        : []),
    {
        rank: releve.includes('added') || releve.includes('unread') ? 3 : 2,
        page: 3,
        reference: 'p. 3, Problem 4',
        position: 'p2',
        state: 'to-verify',
        verified: false,
        sampled: false,
        rejected: false,
        fields: ['dice'],
        rect: { x: 0.1, y: 0.5, w: 0.5, h: 0.3 }
    }
];

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    AnalyzeDocument: vi.fn(async () => '{"releve":1}'),
    AnalyzeDocumentCalibrated: vi.fn(),
    SummarizeDocumentReleve: vi.fn(async () => ({ title: 'Livre', entries: 2, sure: 0, toVerify: 2, uncertain: 0, complete: 0 })),
    ReviewDocumentReleve: vi.fn(async () => ({ items: [], refused: [], fallbackRanks: [] })),
    ConfirmDocumentReleve: vi.fn(),
    ImportDocumentReleve: vi.fn(),
    GetAllCollections: vi.fn(async () => []),
    CancelImport: vi.fn(async () => {}),
    DocumentSheet: vi.fn(async (/** @type {string} */ r) => sheet(r)),
    LoadDocumentReleve: vi.fn(async () => ''),
    SaveDocumentReleve: vi.fn(async () => '/tmp/livre.pdf.releve.json'),
    VerifyDocumentEntry: vi.fn(),
    SetDocumentVerdicts: vi.fn(),
    AddDocumentDiagram: vi.fn(async () => '{"added":1}'),
    DocumentDiagramImage: vi.fn(async () => 'data:image/png;base64,AAAA'),
    ParsePositionText: vi.fn(async () => ({ position: null }))
}));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({ EventsOn: vi.fn(() => () => {}) }));
vi.mock('../../wailsjs/go/gui/App.js', () => ({ OpenDocumentDialog: vi.fn(async () => '/tmp/livre.pdf'), ReadFileContent: vi.fn(), IsBlunderDBArchive: vi.fn(async () => false) }));

import * as db from '../../wailsjs/go/database/Database.js';
import { startDocumentImport } from '../services/documentImportService.js';
import { documentImportStore, initialDocumentImport } from '../stores/documentImportStore.js';
import { activeModal, MODAL } from '../stores/uiStore.js';
import DocumentImportModal from '../components/DocumentImportModal.svelte';

describe('a missed diagram', () => {
    beforeEach(() => documentImportStore.set(initialDocumentImport()));
    afterEach(() => cleanup());

    test('the zone drawn on its page is read by Go and the entry added is shown', async () => {
        const { getByTestId, queryByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport();
        await waitFor(() => expect(getByTestId('document-sheet-add-2')).toBeTruthy());

        // A sheet takes the window's width and grows with it: a fixed-height frame let the
        // sheet and its buttons spill out of the box.
        expect(document.querySelector('.modal-box.size-sheet')).toBeTruthy();
        await fireEvent.click(getByTestId('document-sheet-add-2'));
        await waitFor(() => expect(getByTestId('document-add')).toBeTruthy());
        expect(db.DocumentDiagramImage).toHaveBeenLastCalledWith('/tmp/livre.pdf', 2, 0, 0, 1, 1);
        // One Cancel only while adding: the assistant's own would close it all.
        expect(queryByTestId('document-import-cancel')).toBeNull();
        await fireEvent.keyDown(getByTestId('document-add'), { key: 'Escape' });
        await waitFor(() => expect(queryByTestId('document-add')).toBeNull());
        expect(get(activeModal)).toBe(MODAL.DOCUMENT_IMPORT);

        await fireEvent.click(getByTestId('document-sheet-add-2'));
        await waitFor(() => expect(getByTestId('document-add')).toBeTruthy());
        expect(/** @type {HTMLButtonElement} */ (getByTestId('document-add-apply')).disabled).toBe(true);
        const surface = getByTestId('document-add-surface');
        surface.getBoundingClientRect = () => /** @type {DOMRect} */ ({ left: 0, top: 0, width: 1000, height: 1000, right: 1000, bottom: 1000, x: 0, y: 0, toJSON() {} });
        await fireEvent.mouseDown(surface, { clientX: 500, clientY: 800, button: 0 });
        await fireEvent.mouseMove(surface, { clientX: 100, clientY: 500 });
        await fireEvent.mouseUp(surface);
        await waitFor(() => expect(/** @type {HTMLButtonElement} */ (getByTestId('document-add-apply')).disabled).toBe(false));
        await fireEvent.click(getByTestId('document-add-apply'));

        await waitFor(() => expect(queryByTestId('document-add')).toBeNull());
        const call = /** @type {any} */ (db.AddDocumentDiagram).mock.calls[0];
        expect(call.slice(0, 3)).toEqual(['/tmp/livre.pdf', '{"releve":1}', 2]);
        call.slice(3).forEach((/** @type {number} */ v, /** @type {number} */ i) => expect(v).toBeCloseTo(Object.values(zone)[i]));
        expect(get(documentImportStore).rank).toBe(2);
        expect(get(documentImportStore).sheet).toHaveLength(3);
    });

    test('a page where nothing was read keeps its +, and an unread zone opens the editor at the starting position', async () => {
        const { getByTestId } = render(DocumentImportModal, { visible: true });
        await startDocumentImport();
        await waitFor(() => expect(getByTestId('document-sheet-add-1')).toBeTruthy());
        /** @type {any} */ (db.AddDocumentDiagram).mockResolvedValueOnce('{"unread":1}');
        await fireEvent.click(getByTestId('document-sheet-add-1'));
        await waitFor(() => expect(getByTestId('document-add')).toBeTruthy());
        const surface = getByTestId('document-add-surface');
        surface.getBoundingClientRect = () => /** @type {DOMRect} */ ({ left: 0, top: 0, width: 1000, height: 1000, right: 1000, bottom: 1000, x: 0, y: 0, toJSON() {} });
        await fireEvent.mouseDown(surface, { clientX: 100, clientY: 500, button: 0 });
        await fireEvent.mouseMove(surface, { clientX: 500, clientY: 800 });
        await fireEvent.mouseUp(surface);
        await waitFor(() => expect(/** @type {HTMLButtonElement} */ (getByTestId('document-add-apply')).disabled).toBe(false));
        await fireEvent.click(getByTestId('document-add-apply'));
        await waitFor(() => expect(getByTestId('document-sheet-editor')).toBeTruthy());
        expect(get(documentImportStore).rank).toBe(1);
        expect(/** @type {HTMLInputElement} */ (getByTestId('document-sheet-xgid')).value).toMatch(/^XGID=-b----E-C---eE---c-e----B-:/);
    });
});
