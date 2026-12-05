import { describe, test, expect, vi, beforeEach } from 'vitest';
import { importServiceMocks } from './helpers/importServiceMocks.js';

// A .db that appears in the watched folder is another machine's incremental
// export: it is merged without a preview, and a file that adds nothing counts
// as skipped.

const CommitImportDatabase = vi.fn();
const AnalyzeImportDatabase = vi.fn();
const loadAllPositions = vi.fn();

const mocks = importServiceMocks({ AnalyzeImportDatabase, CommitImportDatabase, loadAllPositions });
vi.mock('../../wailsjs/go/gui/App.js', () => mocks.app);
vi.mock('../../wailsjs/go/main/Config.js', () => mocks.config);
vi.mock('../../wailsjs/go/database/Database.js', () => mocks.database);
vi.mock('../../wailsjs/runtime/runtime.js', () => mocks.runtime);
vi.mock('../services/databaseService.js', () => mocks.databaseService);
vi.mock('../services/positionService.js', () => mocks.positionService);
const { importWatchedFiles } = await import('../services/importService.js');

beforeEach(() => {
    vi.clearAllMocks();
});

describe('importWatchedFiles with databases', () => {
    test('merges each .db without a preview and counts what added nothing as skipped', async () => {
        CommitImportDatabase.mockResolvedValueOnce({ added: 12, matches: 1 }).mockResolvedValueOnce({ added: 0, matches: 0 });
        const r = await importWatchedFiles(['/sync/a1.db', '/sync/a2.DB']);
        expect(CommitImportDatabase.mock.calls.map((c) => c[0])).toEqual(['/sync/a1.db', '/sync/a2.DB']);
        expect(AnalyzeImportDatabase).not.toHaveBeenCalled();
        expect(r).toEqual({ succeeded: 1, skipped: 1, failed: 0 });
    });

    test('a database that cannot be merged is a failure, not a stop', async () => {
        CommitImportDatabase.mockRejectedValueOnce(new Error('not a database')).mockResolvedValueOnce({ added: 3 });
        const r = await importWatchedFiles(['/sync/bad.db', '/sync/good.db']);
        expect(r).toEqual({ succeeded: 1, skipped: 0, failed: 1 });
    });

    test('a database refused by the reader floor is named with the schema it needs', async () => {
        CommitImportDatabase.mockRejectedValueOnce(
            new Error('this database requires a newer blunderDB: it needs a blunderDB that reads schema 9.9.0 or later, this one reads 1.0.0; update blunderDB to open it')
        ).mockResolvedValueOnce({ added: 3 });
        const r = await importWatchedFiles(['/sync/new.db', '/sync/good.db']);
        expect(r).toMatchObject({ succeeded: 1, failed: 1, tooNew: { i18nKey: 'status.importSourceTooNew', i18nParams: { version: '9.9.0' } } });
    });
});
