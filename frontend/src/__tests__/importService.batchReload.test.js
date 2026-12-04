import { librariesWrittenStore } from '../stores/groupActivityStore.js';
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

// A batch import (folder, multi-select, drag-drop of several files) must
// reload the position table ONCE, after its last file. Each reload pulls every
// row through the Wails IPC, and the old code paid it per position: the .txt
// path went through savePositionAndAnalysis, which reloaded on every new row,
// and the batch then reloaded again at the end — N+1 full reloads for N files.
// These tests count the reloads for a batch and pin them to one.

const SaveIndividualPosition = vi.fn();
const ImportXGPPosition = vi.fn();
const ImportXGMatch = vi.fn();
const ReadFileContent = vi.fn();
const ParsePositionText = vi.fn();
const CollectImportableFiles = vi.fn();
const OpenPositionFolderDialog = vi.fn();
const loadAllPositions = vi.fn();

// The backend pipeline, played by the one-file mocks: same outcomes, one call.
const ImportFiles = vi.fn(async (paths) => {
    const summary = { succeeded: 0, skipped: 0, failed: 0, errors: /** @type {{ file: string, message: string }[]} */ ([]), hadMatches: false, lastPositionID: 0, cancelled: false };
    for (const path of paths) {
        try {
            if (path.endsWith('.xgp')) {
                summary.lastPositionID = await ImportXGPPosition(path);
            } else {
                await ImportXGMatch(path);
                summary.hadMatches = true;
            }
            summary.succeeded++;
        } catch (error) {
            summary.failed++;
            summary.errors.push({ file: path, message: error instanceof Error ? error.message : String(error) });
        }
    }
    return summary;
});

vi.mock('../../wailsjs/go/gui/App.js', () => ({
    ImportFiles,
    OpenImportDatabaseDialog: vi.fn(),
    OpenPositionFilesDialog: vi.fn(),
    OpenPositionFolderDialog,
    CollectImportableFiles,
    ReadFileContent,
    ShowAlert: vi.fn(),
    ShowQuestionDialog: vi.fn(),
    IsDirectory: vi.fn(),
    QueueGammonNetBatch: vi.fn()
}));
vi.mock('../../wailsjs/go/database/Database.js', () => ({
    SaveIndividualPosition,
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
    ParsePositionText,
    RefreshSearchStatistics: vi.fn(),
    CountPositionsWithoutAnalysis: vi.fn()
}));
vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetGammonNetAutoAnalyze: vi.fn(async () => false),
    GetGammonNetAnalysisPly: vi.fn(),
    GetGammonNetPruneK: vi.fn()
}));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({ ClipboardGetText: vi.fn(), EventsOn: vi.fn(() => () => {}) }));
vi.mock('../services/databaseService.js', () => ({ setStatusBarMessage: vi.fn() }));
vi.mock('../services/positionService.js', () => ({ loadAllPositions }));

const { importMultipleFiles, importFolder } = await import('../services/importService.js');
const { positionsStore, matchContextStore } = await import('../stores/positionStore.js');
const { databasePathStore } = await import('../stores/databaseStore.js');
const { activeTabStore, currentPositionIndexStore, statusBarModeStore } = await import('../stores/uiStore.js');
const { fileImportResultsStore, fileImportModeStore } = await import('../stores/importModalStore.js');

// The rows the fake backend holds; the fake loadAllPositions hands them to the
// store exactly like positionService.js does (and lands on the matches tab).
/** @type {Array<{ id: number, xgid: string }>} */
/** @type {{ id: number, xgid?: string }[]} */
let rows = [];
let nextID = 1;

function txtFile(/** @type {string} */ name) {
    return `/import/${name}.txt`;
}

beforeEach(() => {
    vi.clearAllMocks();
    rows = [];
    nextID = 1;
    databasePathStore.set('/tmp/test.db');
    positionsStore.set([]);
    activeTabStore.set('matches');
    currentPositionIndexStore.set(-1);
    statusBarModeStore.set('NORMAL');

    ReadFileContent.mockImplementation(async (path) => ({ content: `XGID=${path}` }));
    ParsePositionText.mockImplementation(async (content) => ({
        position: { board: { points: [], bearoff: [0, 0] }, xgid: content },
        analysis: {},
        comment: ''
    }));
    SaveIndividualPosition.mockImplementation(async (positionData) => {
        const id = nextID++;
        rows.push({ id, xgid: positionData.xgid });
        return { id, existed: false };
    });
    ImportXGPPosition.mockImplementation(async () => {
        const id = nextID++;
        rows.push({ id });
        return id;
    });
    loadAllPositions.mockImplementation(async () => {
        positionsStore.set([...rows]);
        currentPositionIndexStore.set(rows.length - 1);
        activeTabStore.set('matches');
        statusBarModeStore.set('NORMAL');
        matchContextStore.set({ isMatchMode: false, matchID: null, movePositions: [], currentIndex: 0, player1Name: '', player2Name: '' });
    });
});

describe('importMultipleFiles — one reload per batch', () => {
    test('N position files reload the table exactly once', async () => {
        const files = ['a', 'b', 'c', 'd', 'e'].map(txtFile);

        const outcome = await importMultipleFiles(files);

        expect(SaveIndividualPosition).toHaveBeenCalledTimes(5);
        expect(loadAllPositions).toHaveBeenCalledTimes(1);
        // Visible outcome unchanged: last position shown, analysis tab, counters.
        expect(outcome).toEqual({ type: 'position', id: 5 });
        expect(positionsStore.idAt(get(currentPositionIndexStore))).toBe(5);
        expect(get(activeTabStore)).toBe('analysis');
        expect(get(fileImportResultsStore)).toEqual({ succeeded: 5, failed: 0, skipped: 0, errors: [] });
        expect(get(fileImportModeStore)).toBe('completed');
    });

    test('a batch mixing .txt and .xgp positions still reloads once', async () => {
        const files = [txtFile('a'), '/import/b.xgp', txtFile('c')];

        const outcome = await importMultipleFiles(files);

        expect(loadAllPositions).toHaveBeenCalledTimes(1);
        expect(outcome).toEqual({ type: 'position', id: 3 });
    });

    test('a partially failed batch reloads once and reports the failure', async () => {
        ImportXGPPosition.mockRejectedValueOnce(new Error('corrupt file'));
        const files = [txtFile('a'), '/import/broken.xgp', txtFile('c')];

        const outcome = await importMultipleFiles(files);

        expect(loadAllPositions).toHaveBeenCalledTimes(1);
        const results = get(fileImportResultsStore);
        expect(results.succeeded).toBe(2);
        expect(results.failed).toBe(1);
        expect(results.errors).toEqual([{ file: '/import/broken.xgp', message: 'corrupt file' }]);
        expect(outcome).toEqual({ type: 'position', id: 2 });
    });

    test('a batch with a match reloads once and leaves the match list open', async () => {
        ImportXGMatch.mockResolvedValue(9);
        const files = [txtFile('a'), '/import/game.xg'];

        const outcome = await importMultipleFiles(files);

        expect(loadAllPositions).toHaveBeenCalledTimes(1);
        expect(outcome).toBeNull();
        expect(get(activeTabStore)).toBe('matches');
    });
});

describe('an import that ends on screen', () => {
    test('says the library was written: what the screen shows of the other libraries reads them again', async () => {
        const written = get(librariesWrittenStore);
        await importMultipleFiles([txtFile('a')]);
        expect(get(librariesWrittenStore)).toBe(written + 1);
    });
});

describe('importFolder — the reload is not repeated on leaving match mode', () => {
    test('a folder import started from match mode reloads once', async () => {
        OpenPositionFolderDialog.mockResolvedValue('/import');
        CollectImportableFiles.mockResolvedValue(['a', 'b', 'c'].map(txtFile));
        statusBarModeStore.set('MATCH');
        matchContextStore.set({ isMatchMode: true, matchID: 4, movePositions: [], currentIndex: 2, player1Name: 'A', player2Name: 'B' });

        await importFolder();

        expect(loadAllPositions).toHaveBeenCalledTimes(1);
        expect(get(matchContextStore).isMatchMode).toBe(false);
        expect(get(statusBarModeStore)).toBe('NORMAL');
        expect(get(activeTabStore)).toBe('analysis');
    });

    test('a cancelled folder dialog from match mode still leaves match mode', async () => {
        OpenPositionFolderDialog.mockResolvedValue('');
        statusBarModeStore.set('MATCH');
        matchContextStore.set({ isMatchMode: true, matchID: 4, movePositions: [], currentIndex: 2, player1Name: 'A', player2Name: 'B' });

        await importFolder();

        expect(loadAllPositions).toHaveBeenCalledTimes(1);
        expect(get(matchContextStore).isMatchMode).toBe(false);
        expect(get(statusBarModeStore)).toBe('NORMAL');
    });
});

describe('importMultipleFiles — a Jellyfish .txt duplicate', () => {
    test('is counted skipped from the pipeline summary, whatever its message says', async () => {
        ReadFileContent.mockImplementation(async () => ({ content: '7 point match\n' }));
        ImportFiles.mockImplementationOnce(async () => ({
            succeeded: 0,
            skipped: 1,
            failed: 0,
            errors: [],
            hadMatches: false,
            lastPositionID: 0,
            cancelled: false
        }));

        await importMultipleFiles(['/import/dup.txt']);

        expect(get(fileImportResultsStore)).toEqual({ succeeded: 0, failed: 0, skipped: 1, errors: [] });
    });

    test('a failure whose message mentions "duplicate" stays a failure', async () => {
        ReadFileContent.mockImplementation(async () => ({ content: '7 point match\n' }));
        ImportFiles.mockImplementationOnce(async () => ({
            succeeded: 0,
            skipped: 0,
            failed: 1,
            errors: [{ file: '/import/x.txt', message: 'duplicate column in header' }],
            hadMatches: false,
            lastPositionID: 0,
            cancelled: false
        }));

        await importMultipleFiles(['/import/x.txt']);

        const r = get(fileImportResultsStore);
        expect(r.skipped).toBe(0);
        expect(r.failed).toBe(1);
    });
});
