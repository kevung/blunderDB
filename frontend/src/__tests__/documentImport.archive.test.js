import { describe, test, expect, vi, beforeEach } from 'vitest';

// The document import is the one entry for any printed or written file: a
// sheet or an archive blunderDB produced imports by its codes, through the
// paper archive import, and its diagrams are never read.

const AnalyzeDocument = vi.fn(async (/** @type {any[]} */ ..._a) => '{"releve":1}');
const ImportPaperArchive = vi.fn(async (/** @type {any[]} */ ..._a) => ({ imported: [1], duplicates: 0, positions: 0, knownPositions: 0, missing: [], failed: [] }));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({ EventsOn: vi.fn(() => () => {}) }));
vi.mock('../../wailsjs/go/database/Database.js', () => ({
    AnalyzeDocument: (/** @type {any[]} */ ...a) => AnalyzeDocument(...a),
    CancelImport: vi.fn(async () => {}),
    ImportPaperArchive: (/** @type {any[]} */ ...a) => ImportPaperArchive(...a),
    ExportPaperArchive: vi.fn(),
    SummarizeDocumentReleve: vi.fn(),
    ReviewDocumentReleve: vi.fn(),
    ConfirmDocumentReleve: vi.fn(),
    ImportDocumentReleve: vi.fn(),
    LoadDocumentReleve: vi.fn(async () => ''),
    SaveDocumentReleve: vi.fn(async () => ''),
    DocumentSheet: vi.fn(async () => []),
    GetAllCollections: vi.fn(async () => [])
}));
const OpenDocumentDialog = vi.fn();
/** @type {{ gate: Promise<boolean> }} */
const sniff = { gate: Promise.resolve(false) };
/** @type {{ result: any }} */
const archiveTask = { result: null };
vi.mock('../services/longOpService.js', () => ({
    runLongOp: async (/** @type {string} */ _prefix, /** @type {() => Promise<number>} */ start) => {
        await start();
        return { status: 'done', result: archiveTask.result };
    }
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({
    // The import runs as a task; here it is the Database call it wraps.
    StartPaperArchiveImport: async (/** @type {any[]} */ ...a) => {
        archiveTask.result = await ImportPaperArchive(...a);
        return 1;
    },
    OpenDocumentDialog: (/** @type {any[]} */ ...a) => OpenDocumentDialog(...a),
    IsBlunderDBArchive: async (/** @type {string} */ p) => (p.includes('lent') ? sniff.gate : p.includes('feuille')),
    ReadFileContent: vi.fn(),
    OpenPaperArchiveDialog: vi.fn(),
    SaveBoardImageDialog: vi.fn(),
    SaveBoardSVG: vi.fn(),
    OpenLocalPage: vi.fn()
}));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({ EventsOn: vi.fn(() => () => {}) }));
vi.mock('../services/databaseService.js', () => ({ setStatusBarMessage: vi.fn() }));
vi.mock('../stores/matchListStore.js', () => ({ matchListStore: { reload: vi.fn() } }));

const { startDocumentImport, cancelDocumentImport } = await import('../services/documentImportService.js');
const { documentImportStore } = await import('../stores/documentImportStore.js');
const { get } = await import('svelte/store');

beforeEach(() => vi.clearAllMocks());

describe("l'assistant d'import de document", () => {
    test('une feuille blunderDB choisie dans sa boîte part en archive papier', async () => {
        OpenDocumentDialog.mockResolvedValueOnce('/d/feuille.html');
        await startDocumentImport();
        expect(ImportPaperArchive).toHaveBeenCalledWith(['/d/feuille.html']);
        expect(AnalyzeDocument).not.toHaveBeenCalled();
    });

    test('un PDF blunderDB passé en argument aussi, sans boîte', async () => {
        await startDocumentImport('/d/feuille.pdf');
        expect(OpenDocumentDialog).not.toHaveBeenCalled();
        expect(ImportPaperArchive).toHaveBeenCalledWith(['/d/feuille.pdf']);
    });

    test('un livre de positions est lu par l’assistant', async () => {
        await startDocumentImport('/d/livre.pdf');
        expect(ImportPaperArchive).not.toHaveBeenCalled();
        expect(AnalyzeDocument).toHaveBeenCalled();
    });

    test('la fenêtre est ouverte pendant le tri, et Annuler y arrête tout', async () => {
        /** @type {(v: boolean) => void} */
        let release = () => {};
        sniff.gate = new Promise((r) => (release = r));
        const run = startDocumentImport('/d/lent.pdf');
        await Promise.resolve();
        expect(get(documentImportStore).phase).toBe('reading');
        cancelDocumentImport();
        release(false);
        await run;
        expect(AnalyzeDocument).not.toHaveBeenCalled();
        expect(get(documentImportStore).phase).toBe('idle');
    });

    test('Annuler pendant le tri d’une archive blunderDB n’importe rien', async () => {
        /** @type {(v: boolean) => void} */
        let release = () => {};
        sniff.gate = new Promise((r) => (release = r));
        const run = startDocumentImport('/d/lent.pdf');
        await Promise.resolve();
        cancelDocumentImport();
        release(true);
        await run;
        expect(ImportPaperArchive).not.toHaveBeenCalled();
        expect(get(documentImportStore).phase).toBe('idle');
    });

    test('Annuler pendant le chargement d’un relevé gardé ferme l’assistant, et le drapeau retombe', async () => {
        const db = await import('../../wailsjs/go/database/Database.js');
        /** @type {() => void} */
        let release = () => {};
        vi.mocked(db.LoadDocumentReleve).mockResolvedValueOnce('{"kept":1}');
        vi.mocked(db.SummarizeDocumentReleve).mockImplementationOnce(() => new Promise((r) => (release = () => r(/** @type {any} */ ({})))));
        const run = startDocumentImport('/d/livre.pdf');
        await vi.waitFor(() => expect(db.SummarizeDocumentReleve).toHaveBeenCalled());
        cancelDocumentImport();
        release();
        await run;
        expect(get(documentImportStore).phase).toBe('idle');
        // Le drapeau est retombé : la lecture suivante n'est pas annulée d'avance.
        await startDocumentImport('/d/livre.pdf');
        expect(AnalyzeDocument).toHaveBeenCalled();
    });
});
