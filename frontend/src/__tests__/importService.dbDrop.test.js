import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach } from 'vitest';

// Dropping a database on an open one asks in the user's language, and the answer
// is read back from the labels that were offered.

const ShowQuestionDialog = vi.fn();
const openDatabaseByPath = vi.fn();
const loadAllPositions = vi.fn();
const ImportXGMatch = vi.fn();
const ImportXGPPosition = vi.fn();

vi.mock('../../wailsjs/go/gui/App.js', () => ({
    OpenImportDatabaseDialog: vi.fn(),
    OpenPositionFilesDialog: vi.fn(),
    OpenPositionFolderDialog: vi.fn(),
    CollectImportableFiles: vi.fn(),
    ReadFileContent: vi.fn(),
    ShowAlert: vi.fn(),
    ShowQuestionDialog,
    IsDirectory: vi.fn(),
    QueueGammonNetBatch: vi.fn()
}));
vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetGammonNetAutoAnalyze: vi.fn(async () => false),
    GetGammonNetAnalysisPly: vi.fn(),
    GetGammonNetPruneK: vi.fn(),
    SaveLanguage: vi.fn()
}));
vi.mock('../../wailsjs/go/database/Database.js', () => ({
    SaveIndividualPosition: vi.fn(),
    SaveAnalysis: vi.fn(),
    LoadComment: vi.fn(),
    SaveComment: vi.fn(),
    AnalyzeImportDatabase: vi.fn(),
    CommitImportDatabase: vi.fn(),
    CancelImport: vi.fn(),
    ImportXGMatch,
    ImportGnuBGMatch: vi.fn(),
    ImportGnuBGMatchFromText: vi.fn(),
    ImportBGFMatch: vi.fn(),
    ImportBGFPosition: vi.fn(),
    ImportBGFPositionFromText: vi.fn(),
    ImportXGPPosition,
    ParsePositionText: vi.fn(),
    BeginImportBatch: vi.fn(async () => 1),
    FinishImportBatch: vi.fn(),
    ImportReport: vi.fn(async () => null),
    RefreshSearchStatistics: vi.fn(),
    CountPositionsWithoutAnalysis: vi.fn(async () => 0)
}));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({ ClipboardGetText: vi.fn() }));
vi.mock('../services/databaseService.js', () => ({ setStatusBarMessage: vi.fn(), openDatabaseByPath }));
vi.mock('../services/positionService.js', () => ({ loadAllPositions }));

const { handleDbFileDrop } = await import('../services/importService.js');
const { databasePathStore } = await import('../stores/databaseStore.js');
const { setLanguage } = await import('../i18n');
const { confirmModalStore, resolveConfirm } = await import('../services/confirmService.js');
const { get } = await import('svelte/store');

beforeEach(() => {
    vi.clearAllMocks();
    databasePathStore.set('/tmp/a.db');
});

describe('handleDbFileDrop', () => {
    test('the themed dialog is in the active language and Open opens the dropped file', async () => {
        await setLanguage('fr');
        const done = handleDbFileDrop('/x/autre.db');
        const message = await vi.waitFor(() => {
            const m = get(confirmModalStore);
            expect(m).not.toBeNull();
            return m;
        });
        const modal = /** @type {any} */ (must(message));
        expect(modal.message).toContain('autre.db');
        expect(modal.choices.map((/** @type {{label: string}} */ c) => c.label)).toEqual(['Ouvrir', 'Fusionner']);
        expect(modal.cancelLabel).toBe('Annuler');
        resolveConfirm('open');
        await done;
        expect(openDatabaseByPath).toHaveBeenCalledWith('/x/autre.db');
        await setLanguage('en');
    });

    test('dismissing does nothing', async () => {
        const done = handleDbFileDrop('/x/autre.db');
        await vi.waitFor(() => expect(get(confirmModalStore)).not.toBeNull());
        resolveConfirm(false);
        await done;
        expect(openDatabaseByPath).not.toHaveBeenCalled();
    });
});

describe('classifyDroppedFiles', () => {
    test('images are screen captures, apart from the importable files', async () => {
        const { classifyDroppedFiles } = await import('../services/importService.js');
        const { IsDirectory } = await import('../../wailsjs/go/gui/App.js');
        vi.mocked(IsDirectory).mockResolvedValue(false);
        const out = await classifyDroppedFiles(['/a/shot.PNG', '/a/b.jpeg', '/a/m.xg', '/a/x.zip']);
        expect(out.captures).toEqual(['/a/shot.PNG', '/a/b.jpeg']);
        expect(out.importFiles).toEqual(['/a/m.xg']);
        expect(out.unsupported).toEqual(['/a/x.zip']);
    });
});

describe('an import source newer than the binary', () => {
    test('the refusal is worded in the active language with the required schema, not shown raw', async () => {
        const { importDatabase } = await import('../services/importService.js');
        const { setStatusBarMessage } = await import('../services/databaseService.js');
        const { OpenImportDatabaseDialog, ShowAlert } = await import('../../wailsjs/go/gui/App.js');
        const { AnalyzeImportDatabase } = await import('../../wailsjs/go/database/Database.js');
        const refusal = (await import('../../../testdata/reader_floor_refusal.json')).default;
        vi.mocked(OpenImportDatabaseDialog).mockResolvedValue('/x/new.db');
        vi.mocked(AnalyzeImportDatabase).mockRejectedValueOnce(new Error(refusal.message.replace('{schema}', '2.50.0')));
        await importDatabase();
        expect(vi.mocked(setStatusBarMessage).mock.calls[0]?.[0]).toMatchObject({ i18nKey: 'status.importSourceTooNew', i18nParams: { version: refusal.floor } });
        expect(vi.mocked(ShowAlert).mock.calls[0]?.[0]).not.toMatch(/update blunderDB to open it/);
    });

    test('a dropped source is refused the same way', async () => {
        const { importDatabaseByPath } = await import('../services/importService.js');
        const { setStatusBarMessage } = await import('../services/databaseService.js');
        const { AnalyzeImportDatabase } = await import('../../wailsjs/go/database/Database.js');
        const refusal = (await import('../../../testdata/reader_floor_refusal.json')).default;
        vi.mocked(AnalyzeImportDatabase).mockRejectedValueOnce(new Error(refusal.message.replace('{schema}', '2.50.0')));
        await importDatabaseByPath('/x/new.db');
        expect(vi.mocked(setStatusBarMessage).mock.calls[0]?.[0]).toMatchObject({ i18nKey: 'status.importSourceTooNew', i18nParams: { version: refusal.floor } });
    });

    test('a source that became too new at commit is refused the same way', async () => {
        const { importDatabaseByPath, handleImportCommit } = await import('../services/importService.js');
        const { setStatusBarMessage } = await import('../services/databaseService.js');
        const { AnalyzeImportDatabase, CommitImportDatabase } = await import('../../wailsjs/go/database/Database.js');
        const refusal = (await import('../../../testdata/reader_floor_refusal.json')).default;
        vi.mocked(AnalyzeImportDatabase).mockResolvedValueOnce({ toAdd: 1, toMerge: 0, toSkip: 0, total: 1 });
        await importDatabaseByPath('/x/ok.db');
        vi.mocked(CommitImportDatabase).mockRejectedValueOnce(new Error(refusal.message.replace('{schema}', '2.50.0')));
        await handleImportCommit();
        expect(vi.mocked(setStatusBarMessage).mock.calls.at(-1)?.[0]).toMatchObject({ i18nKey: 'status.importSourceTooNew', i18nParams: { version: refusal.floor } });
    });
});
