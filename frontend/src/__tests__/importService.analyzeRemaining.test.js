/**
 * « Analyser maintenant » du bilan d'import ouvre la fenêtre de lancement sur les matchs de ce lot,
 * nommée d'après le fichier : rien ne part avant qu'on ait choisi, et la tâche porte un nom.
 */
import { test, expect, vi } from 'vitest';
import { get } from 'svelte/store';
import { importServiceMocks } from './helpers/importServiceMocks.js';

const GetAllMatches = vi.fn();
const StartEngineBatch = vi.fn();
const mocks = importServiceMocks({ GetAllMatches, StartEngineBatch });
vi.mock('../../wailsjs/go/gui/App.js', () => ({ ...mocks.app, AnalysisScopeIDs: vi.fn(), AnalysisNatures: vi.fn(), CancelAnalysisScope: vi.fn(), StartAnalysis: vi.fn() }));
vi.mock('../../wailsjs/go/main/Config.js', () => ({ ...mocks.config, GetAnalysisRates: vi.fn(), SaveAnalysisEngine: vi.fn(), SaveAnalysisRates: vi.fn() }));
vi.mock('../../wailsjs/go/database/Database.js', () => mocks.database);
vi.mock('../../wailsjs/runtime/runtime.js', () => mocks.runtime);
vi.mock('../services/databaseService.js', () => mocks.databaseService);
vi.mock('../services/positionService.js', () => mocks.positionService);
const { analyzeRemainingAfterImport } = await import('../services/importService.js');
const { analysisOfferStore } = await import('../services/analysisLauncher.js');
const { databasePathStore } = await import('../stores/databaseStore.js');
const { fileImportReportStore, showFileImportModalStore } = await import('../stores/importModalStore.js');

test('le bilan propose les matchs de son lot', async () => {
    databasePathStore.set('/tmp/a.db');
    showFileImportModalStore.set(true);
    fileImportReportStore.set(/** @type {any} */ ({ id: 7, source: '/import/Ann-Bob.mat', report: {} }));
    GetAllMatches.mockResolvedValue([{ id: 3, import_batch_id: 6 }, { id: 4, import_batch_id: 7 }, { id: 5 }]);
    await analyzeRemainingAfterImport();
    expect(get(analysisOfferStore)).toEqual({ reach: { matches: [4] }, label: 'Ann-Bob.mat' });
    expect(get(showFileImportModalStore)).toBe(false);
    expect(StartEngineBatch).not.toHaveBeenCalled();
});
