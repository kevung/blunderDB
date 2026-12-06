import { describe, test, expect, vi, beforeEach } from 'vitest';
import { importServiceMocks } from './helpers/importServiceMocks.js';

// What the database import reports about matches and about what it set apart reaches the stores
// the modal reads.

const ShowQuestionDialog = vi.fn();
const openDatabaseByPath = vi.fn();
const loadAllPositions = vi.fn();
const ImportXGMatch = vi.fn();
const ImportXGPPosition = vi.fn();
const AnalyzeMergeFile = vi.fn();
const MergeFileWithout = vi.fn();

const mocks = importServiceMocks({ ShowQuestionDialog, AnalyzeMergeFile, MergeFileWithout, ImportXGMatch, ImportXGPPosition, openDatabaseByPath, loadAllPositions });
vi.mock('../../wailsjs/go/gui/App.js', () => mocks.app);
vi.mock('../../wailsjs/go/main/Config.js', () => mocks.config);
vi.mock('../../wailsjs/go/database/Database.js', () => mocks.database);
vi.mock('../../wailsjs/runtime/runtime.js', () => mocks.runtime);
vi.mock('../services/databaseService.js', () => mocks.databaseService);
vi.mock('../services/positionService.js', () => mocks.positionService);
const { importDatabaseByPath, handleImportCommit } = await import('../services/importService.js');
const { databasePathStore } = await import('../stores/databaseStore.js');
const { importAnalysisStore, importResultStore, importWithoutStore } = await import('../stores/importModalStore.js');
const { get } = await import('svelte/store');

beforeEach(() => {
    vi.clearAllMocks();
    databasePathStore.set('/tmp/a.db');
});

describe('the database import', () => {
    test('carries the matches of the analysis and of the commit to the stores', async () => {
        AnalyzeMergeFile.mockResolvedValue({ toAdd: 1, toMerge: 0, toSkip: 0, total: 1, matches: 3, matchesKnown: 2 });
        MergeFileWithout.mockResolvedValue({
            added: 1,
            merged: 0,
            skipped: 0,
            total: 1,
            matches: 3,
            matchesKnown: 2,
            livingCollectionsFrozen: ['A'],
            livingCollectionsOnManual: ['B'],
            unreadable: ['aliases']
        });
        await importDatabaseByPath('/x/src.db');
        expect(get(importAnalysisStore)).toMatchObject({ matches: 3, matchesKnown: 2 });
        await handleImportCommit();
        expect(get(importResultStore)).toMatchObject({
            matches: 3,
            matchesKnown: 2,
            livingCollectionsFrozen: ['A'],
            livingCollectionsOnManual: ['B'],
            unreadable: ['aliases']
        });
    });

    test('a result without those keys gives zeros and empty lists, never undefined', async () => {
        AnalyzeMergeFile.mockResolvedValue({ toAdd: 1, toMerge: 0, toSkip: 0, total: 1 });
        MergeFileWithout.mockResolvedValue({ added: 1, merged: 0, skipped: 0, total: 1, unreadable: null });
        await importDatabaseByPath('/x/src.db');
        await handleImportCommit();
        expect(get(importAnalysisStore)).toMatchObject({ matches: 0, matchesKnown: 0 });
        expect(get(importResultStore)).toMatchObject({ matchesKnown: 0, livingCollectionsFrozen: [], unreadable: [] });
    });

    test('each merge starts with every family taken', async () => {
        AnalyzeMergeFile.mockResolvedValue({ toAdd: 1, toMerge: 0, toSkip: 0, total: 1 });
        MergeFileWithout.mockResolvedValue({ added: 1, merged: 0, skipped: 0, total: 1, filtersLeftInFile: 2 });
        importWithoutStore.set(['filters']);
        await importDatabaseByPath('/x/src.db');
        expect(get(importWithoutStore)).toBeNull();
        await handleImportCommit();
        expect(MergeFileWithout).toHaveBeenCalledWith('/x/src.db', '', []);
        expect(get(importResultStore)).toMatchObject({ filtersLeftInFile: 2 });
    });

    test('a protected copy asks its password, which the preview and the merge both get', async () => {
        mocks.database.IsProtectedCopyPath.mockResolvedValue(true);
        AnalyzeMergeFile.mockResolvedValue({ toAdd: 1, toMerge: 0, toSkip: 0, total: 1 });
        MergeFileWithout.mockResolvedValue({ added: 1, merged: 0, skipped: 0, total: 1 });
        await importDatabaseByPath('/x/cours.dbx');
        const ask = mocks.databaseService.askProtectedCopyPassword;
        expect(ask).toHaveBeenCalledWith('/x/cours.dbx', expect.any(Function));
        expect(AnalyzeMergeFile).not.toHaveBeenCalled();
        await ask.mock.calls[0][1]('secret');
        expect(AnalyzeMergeFile).toHaveBeenCalledWith('/x/cours.dbx', 'secret');
        await handleImportCommit();
        expect(MergeFileWithout).toHaveBeenCalledWith('/x/cours.dbx', 'secret', []);
        mocks.database.IsProtectedCopyPath.mockResolvedValue(false);
    });

    test('a wrong password is thrown back to the prompt, not reported as a failed merge', async () => {
        AnalyzeMergeFile.mockRejectedValue(new Error('wrong passphrase'));
        await expect(importDatabaseByPath('/x/cours.dbx', 'nope')).rejects.toThrow('wrong passphrase');
    });
});
