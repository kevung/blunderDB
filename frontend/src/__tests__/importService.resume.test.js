import { describe, test, expect, vi } from 'vitest';
import { importServiceMocks } from './helpers/importServiceMocks.js';

// A resumed batch reopens its id and sends the backend only the files its
// journal has not decided.

const ResumeImportBatch = vi.fn(async () => {});
const PendingImportFiles = vi.fn(async (files) => files.slice(1));
const BeginImportBatch = vi.fn(async () => 99);
const ImportFiles = vi.fn(async (paths) => ({
    succeeded: paths.length,
    skipped: 0,
    failed: 0,
    errors: [],
    hadMatches: true,
    lastPositionID: 0
}));

const mocks = importServiceMocks({ ImportFiles, BeginImportBatch, ResumeImportBatch, PendingImportFiles });
vi.mock('../../wailsjs/go/gui/App.js', () => mocks.app);
vi.mock('../../wailsjs/go/main/Config.js', () => mocks.config);
vi.mock('../../wailsjs/go/database/Database.js', () => mocks.database);
vi.mock('../../wailsjs/runtime/runtime.js', () => mocks.runtime);
vi.mock('../services/databaseService.js', () => mocks.databaseService);
vi.mock('../services/positionService.js', () => mocks.positionService);
const { resumeImportBatch, resumeInterruptedImport } = await import('../services/importService.js');
const { fileImportInterruptedStore } = await import('../stores/importModalStore.js');

describe('resumeImportBatch', () => {
    test('reopens the batch and imports only what the journal has not decided', async () => {
        await resumeImportBatch(12, ['/a.xg', '/b.xg']);
        expect(ResumeImportBatch).toHaveBeenCalledWith(12);
        expect(BeginImportBatch).not.toHaveBeenCalled();
        expect(ImportFiles).toHaveBeenCalledWith(['/b.xg'], true);
    });

    test('the Resume button resumes the interrupted import with its whole file list', async () => {
        vi.clearAllMocks();
        fileImportInterruptedStore.set({ batchID: 5, files: ['/x.xg', '/y.xg'] });
        await resumeInterruptedImport();
        expect(ResumeImportBatch).toHaveBeenCalledWith(5);
        expect(PendingImportFiles).toHaveBeenCalledWith(['/x.xg', '/y.xg']);
    });
});
