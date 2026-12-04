/**
 * documentImport.replay.test.js — la règle d'une correction, planche montée : la barre dit la règle,
 * ce qu'elle change et pourquoi elle ne change rien ; F montre la première entrée changée, marquée
 * « rejouée » ; Ctrl+Z rend la proposition ; « ? » ouvre l'aide de la planche par-dessus l'assistant.
 */
import { describe, test, expect, beforeEach, afterEach, vi } from 'vitest';
import { render, cleanup, fireEvent, waitFor } from '@testing-library/svelte';
import { writable, get } from 'svelte/store';

/** @type {{replayed: boolean}} */
const state = { replayed: false };
const sheet = () => [
    {
        rank: 1,
        page: 30,
        reference: 'p. 30, 1',
        position: 'p1',
        state: 'to-verify',
        verified: false,
        sampled: false,
        rejected: false,
        fields: ['cube'],
        reasons: { cube: 'a cube is drawn on the bottom side: its value is not read' }
    },
    {
        rank: 2,
        page: 31,
        reference: 'p. 31, 2',
        position: '',
        state: 'uncertain',
        verified: false,
        sampled: false,
        rejected: false,
        fields: ['cube'],
        ...(state.replayed ? { replayed: [{ from: 1, values: [{ field: 'cube', value: '1:1' }] }] } : {})
    },
    { rank: 3, page: 32, reference: 'p. 32, 3', position: 'p3', state: 'to-verify', verified: false, sampled: false, rejected: false, fields: ['dice'] }
];
const rule = { field: 'cube', reason: 'a cube is drawn on the bottom side: its value is not read', shape: 's', value: '1:1' };
const change = { rank: 2, from: '', to: '', fields: ['cube'], source: 1, values: [{ field: 'cube', value: '1:1' }] };

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    SummarizeDocumentReleve: vi.fn(async () => ({ title: 'Livre', entries: 3, sure: 0, toVerify: 2, uncertain: 1, complete: 0 })),
    ReviewDocumentReleve: vi.fn(async () => ({ items: [], refused: [], fallbackRanks: [] })),
    DocumentSheet: vi.fn(async () => sheet()),
    LoadDocumentReleve: vi.fn(async () => '{"releve":1}'),
    SaveDocumentReleve: vi.fn(async () => '/tmp/livre.pdf.releve.json'),
    AnalyzeDocument: vi.fn(async () => '{"releve":1}'),
    VerifyDocumentEntry: vi.fn(async () => '{"releve":2}'),
    SetDocumentVerdicts: vi.fn(async () => '{"releve":2}'),
    ProposeDocumentReplay: vi.fn(),
    ApplyDocumentReplay: vi.fn(async (/** @type {string} */ _p, /** @type {string} */ _r, /** @type {any[]} */ changes) => {
        state.replayed = !changes[0].undo;
        return '{"releve":3}';
    }),
    DocumentDiagramImage: vi.fn(async () => 'data:image/png;base64,AAAA'),
    ParsePositionText: vi.fn(async () => ({ position: null })),
    GetAllCollections: vi.fn(async () => []),
    CancelImport: vi.fn(async () => {}),
    GetDatabaseVersion: vi.fn(async () => '1')
}));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({ EventsOn: vi.fn(() => () => {}) }));
vi.mock('../../wailsjs/go/gui/App.js', () => ({ OpenDocumentDialog: vi.fn(async () => '/tmp/livre.pdf'), ReadFileContent: vi.fn(), IsBlunderDBArchive: vi.fn(async () => false) }));
vi.mock('../i18n/help/index.js', () => ({
    help: writable({ ready: true, failed: false, manual: '', shortcuts: '<h3>Verification sheet (document import)</h3><p>v</p>', commands: '', about: '' }),
    loadHelpFor: vi.fn(async () => {})
}));

import * as db from '../../wailsjs/go/database/Database.js';
import { startDocumentImport, correctEntry } from '../services/documentImportService.js';
import { documentImportStore, initialDocumentImport } from '../stores/documentImportStore.js';
import DocumentImportModal from '../components/DocumentImportModal.svelte';

/** @param {any} rp */
async function mounted(rp) {
    /** @type {any} */ (db.ProposeDocumentReplay).mockResolvedValue(rp);
    const r = render(DocumentImportModal, { visible: true });
    await startDocumentImport('/tmp/livre.pdf');
    await waitFor(() => expect(r.getByTestId('document-sheet-reference').textContent).toBe('p. 30, 1'));
    await correctEntry(1, 'XGID=-b----E-C---eE---c-e----B-:1:1:1:00:0:0:0:5:10');
    return r;
}

describe('the replay bar', () => {
    beforeEach(() => {
        state.replayed = false;
        documentImportStore.set(initialDocumentImport());
    });
    afterEach(() => cleanup());

    test('a rule with no one to change is shown, greyed, with why', async () => {
        const { getByTestId } = await mounted({ rank: 1, rules: [rule], family: 1, judged: 1, unread: 0, changes: [] });
        const bar = /** @type {HTMLButtonElement} */ (await waitFor(() => getByTestId('document-sheet-replay')));
        expect(bar.disabled).toBe(true);
        expect(bar.textContent).toContain('cube 2 (bottom): 0 of 1');
        expect(getByTestId('document-sheet-replay-judged').textContent).toContain('1');
    });

    test('the bar names the rule and the pages; F shows the first changed entry, marked replayed; Ctrl+Z gives the proposal back', async () => {
        const { getByTestId, queryByTestId } = await mounted({ rank: 1, rules: [rule], family: 1, judged: 0, unread: 1, changes: [change] });
        await waitFor(() => expect(getByTestId('document-sheet-replay').textContent).toContain('cube 2 (bottom): 1 of 1'));
        expect(getByTestId('document-sheet-replay-unread').textContent).toContain('1');
        expect(getByTestId('document-sheet-replay-source').textContent).toContain('30');
        await fireEvent.click(getByTestId('document-sheet-replay-page-31'));
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 31, 2'));
        await fireEvent.click(getByTestId('document-sheet-replay-source'));
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 30, 1'));

        await fireEvent.keyDown(getByTestId('document-sheet'), { key: 'f' });
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 31, 2'));
        expect(getByTestId('document-sheet-replayed').textContent).toContain('30');
        expect(getByTestId('document-sheet-replayed').getAttribute('title')).toBe('cube 2 (bottom)');
        expect(getByTestId('document-sheet-cell-replayed-2')).toBeTruthy();
        expect(queryByTestId('document-sheet-replay')).toBeNull();
        expect(/** @type {any} */ (db.ApplyDocumentReplay).mock.calls.at(-1)[2][0]).toMatchObject({ rank: 2, source: 1 });

        await fireEvent.keyDown(getByTestId('document-sheet'), { key: 'z', ctrlKey: true });
        await waitFor(() => expect(getByTestId('document-sheet-replay').textContent).toContain('1 of 1'));
        expect(/** @type {any} */ (db.ApplyDocumentReplay).mock.calls.at(-1)[2][0]).toMatchObject({ rank: 2, undo: true });
        expect(queryByTestId('document-sheet-replayed')).toBeNull();
    });

    test('the doubt names its reason; ? opens the sheet help above the assistant', async () => {
        const { getByTestId, findByText } = await mounted(null);
        await fireEvent.click(getByTestId('document-sheet-cell-1'));
        await waitFor(() => expect(getByTestId('document-sheet-fields-label-cube').getAttribute('title')).toContain('value is not read'));
        await fireEvent.keyDown(getByTestId('document-sheet'), { key: '?' });
        expect(await findByText('Verification sheet (document import)')).toBeTruthy();
        expect(getByTestId('document-sheet')).toBeTruthy();
        expect(get(documentImportStore).phase).toBe('review');
    });

    test('a key pressed right after a click on a thumbnail is not lost', async () => {
        const { getByTestId } = await mounted(null);
        await fireEvent.click(getByTestId('document-sheet-cell-1'));
        const target = document.activeElement ?? getByTestId('document-sheet');
        await fireEvent.keyDown(target, { key: 'j' });
        await waitFor(() => expect(getByTestId('document-sheet-reference').textContent).toBe('p. 31, 2'));
    });
});
