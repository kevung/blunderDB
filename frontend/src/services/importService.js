import { tMsg, translate } from '../i18n';
import { chooseAction } from './confirmService.js';
import { get } from 'svelte/store';
import { duelHoldsBoardStore } from '../stores/duelStore.js';
import {
    OpenImportDatabaseDialog,
    OpenPositionFilesDialog,
    OpenPositionFolderDialog,
    CollectImportableFiles,
    ReadFileContent,
    ShowAlert,
    IsDirectory,
    LooksLikePositionID,
    ImportFiles
} from '../../wailsjs/go/gui/App.js';
import {
    SaveIndividualPosition,
    SaveAnalysis,
    LoadComment,
    SaveComment,
    AnalyzeMergeFile,
    CommitImportDatabase,
    MergeFileWithout,
    IsProtectedCopyPath,
    CancelImport,
    ImportXGMatch,
    ImportGnuBGMatch,
    ImportGnuBGMatchFromText,
    ImportBGFMatch,
    ImportOGXMMatch,
    ImportBGFPosition,
    ImportBGFPositionFromText,
    ImportXGPPosition,
    ParsePositionText,
    RefreshSearchStatistics,
    CountPositionsWithoutAnalysis,
    BeginImportBatch,
    FinishImportBatch,
    ResumeImportBatch,
    PendingImportFiles,
    ImportJournal,
    ImportReport
} from '../../wailsjs/go/database/Database.js';
import { GetGammonNetAutoAnalyze, GetGammonNetAnalysisPly, GetGammonNetPruneK } from '../../wailsjs/go/main/Config.js';
import { QueueGammonNetBatch, QueueGammonNetBatchIn, CancelLibraryImport } from '../../wailsjs/go/gui/App.js';
import { ClipboardGetText, EventsOn } from '../../wailsjs/runtime/runtime.js';

import { latestJournalEntries } from './importJournal.js';
import { openMatchInPanel, openPositionIDs } from './positionLoader.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { positionStore, positionsStore, pastePositionTextStore, matchContextStore, clipboardPositionStore } from '../stores/positionStore.js';
import { sourceMoverSideStore } from '../stores/boardOrientationStore.js';
import { pasteOrientationStore } from './pasteOrientationSetting.js';
import { analysisStore } from '../stores/analysisStore.js';
import { currentPositionIndexStore, statusBarModeStore, commentTextStore, openPanel, PANEL, activeTabStore } from '../stores/uiStore.js';
import {
    showImportProgressModalStore,
    importModalModeStore,
    importAnalysisStore,
    importResultStore,
    importWithoutStore,
    showFileImportModalStore,
    fileImportModeStore,
    fileImportTotalFilesStore,
    fileImportCurrentIndexStore,
    fileImportCurrentFileStore,
    fileImportResultsStore,
    fileImportReportStore,
    fileImportJournalStore,
    fileImportInterruptedStore,
    fileImportProgressStore,
    fileImportMinimizedStore,
    fileImportGroupStore,
    fileImportBusyStore
} from '../stores/importModalStore.js';
import { activeGroupId, groupOnScreen, noteGroupJob, importForegroundStore, libraryWritten, libraryMark, libraryStillOnScreen, writingOnLibrary } from '../stores/groupActivityStore.js';
import { setStatusBarMessage, askProtectedCopyPassword, isProtectedCopyPasswordError } from './databaseService.js';
import { tooNewMessage } from './readerFloor.js';
import { logger } from '../utils/logger.js';

/** @typedef {import('../i18n').StatusMessage} StatusMessage */
/** @typedef {import('../../wailsjs/go/models').domain.Position} Position */
/** @typedef {import('../stores/positionList.js').Position} PositionLike */
/** @typedef {import('../../wailsjs/go/models').domain.PositionAnalysis} PositionAnalysis */
/** @typedef {import('../../wailsjs/go/models').domain.ImportReport} ImportReport */
/**
 * The analysis a text parse yields: the wire shape of PositionAnalysis, with
 * checkerAnalysis first as a plain move list and the comment alongside.
 * @typedef {{ xgid: string, analysisType: string, analysisEngineVersion: string, checkerAnalysis: any, doublingCubeAnalysis: Partial<import('../../wailsjs/go/models').domain.DoublingCubeAnalysis>, comment?: string, positionId?: number, creationDate?: string, lastModifiedDate?: string }} ParsedAnalysis
 */

// Pending import path (module-level)
/** @type {string | null} */
let pendingImportPath = null;
/** The password of the protected copy pendingImportPath names, '' for an ordinary file. */
let pendingImportPassword = '';
/** The library the pending import was analysed against: it merges into that one only. */
let pendingImportMark = libraryMark();
let fileImportCancelled = false;

// Reload the whole position table — the expensive step of an import (every
// row crosses the IPC), so each import path runs it once, after its last write.
async function reloadPositions() {
    const { loadAllPositions } = await import('./positionService.js');
    await loadAllPositions();
}

// Leave match mode the way loadAllPositions() does. Import paths that already
// reloaded have left it on their own; only a path that never reached a reload
// (dialog cancelled, import failed) still has to.
async function leaveMatchModeIfStillIn() {
    if (!get(matchContextStore).isMatchMode && get(statusBarModeStore) !== 'MATCH') return;
    matchContextStore.set({
        isMatchMode: false,
        matchID: null,
        movePositions: [],
        currentIndex: 0,
        player1Name: '',
        player2Name: ''
    });
    await reloadPositions();
}

// gammonNet auto-analyze after import (ADR-0013): any import completion hands
// the unanalysed backlog to gui.App's batch when the setting is on. No
// per-import-type case: the batch is a no-op when the count is zero. An import
// that finished in a library group off screen analyses that group's library.
/** @param {number} [group] the group the import wrote into; the one on screen by default */
export async function maybeAutoAnalyzeAfterImport(group = get(activeGroupId)) {
    // Nothing was imported without a database, and the backlog count would query none.
    if (!get(databasePathStore)) return;
    try {
        const auto = await GetGammonNetAutoAnalyze();
        if (!auto) return;
        if (!groupOnScreen(group)) {
            // The count would read the library on screen; the batch counts its own.
            const [ply, pruneK] = await Promise.all([GetGammonNetAnalysisPly(), GetGammonNetPruneK()]);
            await QueueGammonNetBatchIn(group, ply, pruneK, 0);
            return;
        }
        const remaining = await CountPositionsWithoutAnalysis();
        if (!remaining) return;
        const [ply, pruneK] = await Promise.all([GetGammonNetAnalysisPly(), GetGammonNetPruneK()]);
        await QueueGammonNetBatch(ply, pruneK, 0);
    } catch (error) {
        logger.error('gammonNet auto-analyze check failed:', error);
    }
}

/**
 * The merge of a file into the active base (ADR-0125): the file is picked — a protected copy
 * too, unlocked by its password — then previewed, its families chosen, and merged by transfer.
 */
export async function importDatabase() {
    logger.log('importDatabase');

    if (!get(databasePathStore)) {
        setStatusBarMessage(tMsg('status.noDbOpenedFirst'));
        return;
    }
    try {
        const importFilePath = await OpenImportDatabaseDialog();
        if (!importFilePath) {
            logger.log('No import database selected');
            return;
        }
        await importDatabaseByPath(importFilePath);
    } catch (error) {
        logger.error('Error choosing the file to merge:', error);
        setStatusBarMessage(tMsg('status.errorAnalyzingImport', { error }));
    }
}

export async function handleImportCommit() {
    try {
        await handleImportCommitCore();
    } finally {
        await maybeAutoAnalyzeAfterImport();
    }
}

async function handleImportCommitCore() {
    if (!pendingImportPath) {
        logger.error('No pending import path');
        return;
    }

    if (!libraryStillOnScreen(pendingImportMark.epoch)) {
        // Its analysis counted the rows of another library: merging now would write into the one on screen.
        showImportProgressModalStore.set(false);
        pendingImportPath = null;
        setStatusBarMessage(tMsg('libraryGroups.writeDropped'));
        return;
    }
    logger.log('Committing import from:', pendingImportPath);
    importModalModeStore.set('committing');

    try {
        const result = await MergeFileWithout(pendingImportPath, pendingImportPassword, get(importWithoutStore) ?? []);
        logger.log('Import result:', result);

        importResultStore.set({
            added: result.added,
            merged: result.merged,
            skipped: result.skipped,
            total: result.total,
            matches: result.matches ?? 0,
            matchesKnown: result.matchesKnown ?? 0,
            directions: result.directions ?? 0,
            rencontres: result.rencontres ?? 0,
            livingCollectionsFrozen: result.livingCollectionsFrozen ?? [],
            livingCollectionsOnManual: result.livingCollectionsOnManual ?? [],
            unreadable: result.unreadable ?? [],
            analysesSkipped: result.analysesSkipped ?? 0,
            filtersLeftInFile: result.filtersLeftInFile ?? 0,
            tournaments: result.tournaments ?? 0,
            collections: result.collections ?? 0,
            lessons: result.lessons ?? 0,
            decks: result.decks ?? 0,
            filters: result.filters ?? 0,
            createdPositionIDs: result.createdPositionIDs ?? []
        });
        importModalModeStore.set('completed');

        setStatusBarMessage(tMsg('status.importCompleted', { added: result.added, merged: result.merged, skipped: result.skipped }));

        await reloadPositions();
    } catch (error) {
        // Cancel mid-commit also rejects, with ErrImportCancelled
        // ("import cancelled by user…"): a success, not an error alert.
        if (String(error).includes('import cancelled by user')) {
            logger.log('Import commit cancelled by user');
            showImportProgressModalStore.set(false);
            statusBarModeStore.set('NORMAL');
            return;
        }
        logger.error('Error committing import:', error);
        showImportProgressModalStore.set(false);
        const tooNew = tooNewMessage(error, 'status.importSourceTooNew');
        setStatusBarMessage(tooNew ?? tMsg('status.errorCommittingImport', { error }));
        await ShowAlert(tooNew ? translate(tooNew.i18nKey, tooNew.i18nParams) : `Error committing import: ${error}`);
        statusBarModeStore.set('NORMAL');
    } finally {
        pendingImportPath = null;
    }
}

export function handleImportCancel() {
    logger.log('Import cancelled by user');

    if (get(importModalModeStore) === 'committing') {
        logger.log('Aborting ongoing commit transaction');
        CancelImport().catch((err) => {
            logger.error('Error calling CancelImport:', err);
        });
    }

    showImportProgressModalStore.set(false);
    pendingImportPath = null;
    importModalModeStore.set('analyzing');
    setStatusBarMessage(tMsg('status.importCancelled'));
    statusBarModeStore.set('NORMAL');
}

/**
 * Opens positions of the active base behind a count of the merge, closing its dialog.
 * @param {number[]} ids
 */
export function openMergedPositions(ids) {
    handleImportClose();
    openPositionIDs(ids);
}

/**
 * Opens the panel that lists a family the merge counted, closing its dialog.
 * @param {string} tab
 */
export function openMergedTab(tab) {
    handleImportClose();
    activeTabStore.set(tab);
}

export function handleImportClose() {
    logger.log('Import completed and closed');
    showImportProgressModalStore.set(false);
    pendingImportPath = null;
    importModalModeStore.set('analyzing');
    statusBarModeStore.set('NORMAL');
}

/**
 * Previews the merge of a file; a protected copy asks for its password first and is decrypted
 * by the backend for the preview and the merge alike. A wrong password throws, to be asked again.
 * @param {string} importFilePath
 * @param {string} [password]
 */
export async function importDatabaseByPath(importFilePath, password = '') {
    if (!get(databasePathStore)) {
        setStatusBarMessage(tMsg('status.noDbOpenedFirst'));
        return;
    }
    if (!password && (await IsProtectedCopyPath(importFilePath).catch(() => false))) {
        askProtectedCopyPassword(importFilePath, (pw) => importDatabaseByPath(importFilePath, pw));
        return;
    }

    try {
        logger.log('Analyzing import from:', importFilePath);

        showImportProgressModalStore.set(true);
        importModalModeStore.set('analyzing');
        pendingImportPath = importFilePath;
        pendingImportPassword = password;
        pendingImportMark = libraryMark();
        // Every merge starts with all its families taken.
        importWithoutStore.set(null);

        try {
            const analysis = await AnalyzeMergeFile(importFilePath, password);
            logger.log('Import analysis:', analysis);

            importAnalysisStore.set({
                toAdd: analysis.toAdd,
                toMerge: analysis.toMerge,
                toSkip: analysis.toSkip,
                total: analysis.total,
                matches: analysis.matches ?? 0,
                matchesKnown: analysis.matchesKnown ?? 0,
                importPath: importFilePath,
                mergeIDs: analysis.mergeIDs ?? [],
                skipIDs: analysis.skipIDs ?? []
            });
            importModalModeStore.set('preview');
        } catch (analyzeError) {
            showImportProgressModalStore.set(false);
            throw analyzeError;
        }
    } catch (error) {
        if (password && isProtectedCopyPasswordError(error)) throw error;
        logger.error('Error analyzing import:', error);
        const tooNew = tooNewMessage(error, 'status.importSourceTooNew');
        setStatusBarMessage(tooNew ?? tMsg('status.errorAnalyzingImport', { error }));
        await ShowAlert(tooNew ? translate(tooNew.i18nKey, tooNew.i18nParams) : `Error analyzing import: ${error}`);
        statusBarModeStore.set('NORMAL');
    }
}

// Show a freshly imported position with its analysis tab open (match imports
// open the match list instead). Must run after every reload, since
// loadAllPositions() selects the matches tab.
/** @param {number} positionID */
export async function showImportedPosition(positionID) {
    if (positionID) {
        let index = await positionsStore.findIndex(positionID);
        if (index < 0) {
            // The position is not in the current view (search subset, match mode,
            // or a brand-new row): reload the full list so we can point at it.
            await reloadPositions();
            index = await positionsStore.findIndex(positionID);
        }
        if (index >= 0) {
            currentPositionIndexStore.set(-1);
            currentPositionIndexStore.set(index);
        }
    }
    activeTabStore.set('analysis');
}

// Returns the ID of the saved (or merged) position, or null on failure.
//
// `successMessage`: status text for a new position, or `({ id, existed }) =>
// text` wording both outcomes (else status.positionMerged).
//
// `reload` (default true) refreshes the table after a new row and points the
// index at a known position. False leaves list, index and comment as they
// are: a batch reloads once at the end, a scratch board is saved in place.
//
// `mergeIntoExisting` (default true) merges analysis and comment into a stored
// position. A scratch board passes false: its empty analysis would blank the
// stored players and engine. Provenance is recorded either way.
/**
 * @param {PositionLike} positionData
 * @param {Partial<ParsedAnalysis>} parsedAnalysis
 * @param {StatusMessage | string | ((outcome: { id: number, existed: boolean }) => StatusMessage | string)} successMessage
 * @param {{ reload?: boolean, mergeIntoExisting?: boolean }} [options]
 */
export async function savePositionAndAnalysis(positionData, parsedAnalysis, successMessage, { reload = true, mergeIntoExisting = true } = {}) {
    /** @param {number} id @param {boolean} existed @param {StatusMessage | string} fallback */
    const announce = (id, existed, fallback) => (typeof successMessage === 'function' ? successMessage({ id, existed }) : fallback);

    if (Array.isArray(parsedAnalysis.checkerAnalysis)) {
        parsedAnalysis.checkerAnalysis = { moves: parsedAnalysis.checkerAnalysis };
    }

    delete parsedAnalysis.creationDate;
    delete parsedAnalysis.lastModifiedDate;

    // One call checks existence AND writes: SaveIndividualPosition dedups on
    // the Zobrist hash and records individual provenance even for a known
    // position (ADR-0002).
    // The analysis and the comment name the saved row by id: they go to the library it was saved in.
    const mark = libraryMark();
    let saveResult;
    try {
        saveResult = await SaveIndividualPosition(/** @type {Position} */ (/** @type {unknown} */ (positionData)));
    } catch (error) {
        logger.error('Error saving position:', error);
        setStatusBarMessage(tMsg('status.errorSavingPosition'));
        return null;
    }
    const positionID = saveResult.id;

    if (saveResult.existed && !mergeIntoExisting) {
        logger.log('Position already exists with ID:', positionID);
        setStatusBarMessage(announce(positionID, true, tMsg('status.positionMerged')));
        return positionID;
    }

    if (saveResult.existed) {
        logger.log('Position already exists with ID:', positionID);
        try {
            parsedAnalysis.positionId = positionID;
            const mergedComment = await writingOnLibrary(mark, async () => {
                await SaveAnalysis(positionID, /** @type {PositionAnalysis} */ (/** @type {unknown} */ (parsedAnalysis)));

                let existingComment = await LoadComment(positionID);
                const newComment = parsedAnalysis.comment || '';
                const trimmedExisting = (existingComment || '').trim();
                const trimmedNew = newComment.trim();
                let merged = trimmedExisting;

                if (trimmedNew && !trimmedExisting.includes(trimmedNew)) {
                    if (trimmedExisting) {
                        merged = `${trimmedExisting}\n\n${trimmedNew}`;
                    } else {
                        merged = trimmedNew;
                    }
                }

                await SaveComment(positionID, merged);
                return merged;
            });
            if (mergedComment === undefined) return null;
            logger.log('Analysis and comment updated for position ID:', positionID);
            setStatusBarMessage(announce(positionID, true, tMsg('status.positionMerged')));

            if (reload) {
                const index = await positionsStore.findIndex(positionID);
                currentPositionIndexStore.set(-1);
                currentPositionIndexStore.set(index);
                commentTextStore.set(mergedComment);
            }
        } catch (error) {
            logger.error('Error updating analysis and comment:', error);
            setStatusBarMessage(tMsg('status.errorUpdatingAnalysisComment'));
            return null;
        }
        return positionID;
    }

    try {
        logger.log('Position saved with ID:', positionID);

        positionData.id = positionID;
        parsedAnalysis.positionId = positionID;
        const written = await writingOnLibrary(mark, async () => {
            await SaveAnalysis(positionID, /** @type {PositionAnalysis} */ (/** @type {unknown} */ (parsedAnalysis)));
            await SaveComment(positionID, parsedAnalysis.comment ?? '');
            return true;
        });
        if (!written) return null;
        logger.log('Analysis and comment saved for position ID:', positionID);

        if (reload) await reloadPositions();
        setStatusBarMessage(announce(positionID, false, /** @type {StatusMessage | string} */ (successMessage)));
        return positionID;
    } catch (error) {
        logger.error('Error saving position, analysis, and comment:', error);
        setStatusBarMessage(tMsg('status.errorSavingPosition'));
        return null;
    }
}

export async function importPosition() {
    const wasMatchMode = get(statusBarModeStore) === 'MATCH';
    if (!get(databasePathStore)) {
        setStatusBarMessage(tMsg('status.noDatabaseOpened'));
        return;
    }
    /** @type {any} */
    let outcome = null;
    try {
        const chosen = await OpenPositionFilesDialog();
        if (!chosen || chosen.length === 0) return;
        const archive = await import('./paperArchiveService.js');
        const split = await archive.splitHTMLDocuments(chosen.filter((f) => !archive.isDocumentPath(f)));
        const pdfs = [...chosen.filter((f) => archive.isDocumentPath(f)), ...split.documents];
        const files = split.files;
        if (pdfs.length > 0) {
            await archive.importPDFs(pdfs);
        }
        if (files.length === 0) return;

        if (files.length === 1) {
            outcome = await importSingleFile(files[0]);
        } else {
            outcome = await importMultipleFiles(files);
        }
    } catch (error) {
        logger.error('Error importing position:', error);
    } finally {
        // A capture leaves the user on the EDIT board it was read onto.
        if (!(outcome && outcome.type === 'capture')) {
            if (wasMatchMode) await leaveMatchModeIfStillIn();
            statusBarModeStore.set('NORMAL');
        }
        // Re-apply the analysis view: leaving match mode reloads every position,
        // which resets the tab back to matches.
        if (outcome && outcome.type === 'position') {
            await showImportedPosition(outcome.id);
        }
    }
}

export async function importFolder() {
    const wasMatchMode = get(statusBarModeStore) === 'MATCH';
    if (!get(databasePathStore)) {
        setStatusBarMessage(tMsg('status.noDatabaseOpened'));
        return;
    }
    let outcome = null;
    try {
        const dirPath = await OpenPositionFolderDialog();
        if (!dirPath) return;

        const files = await CollectImportableFiles(dirPath);
        if (!files || files.length === 0) {
            setStatusBarMessage(tMsg('status.noImportableFolder'));
            return;
        }

        outcome = await importMultipleFiles(files);
    } catch (error) {
        logger.error('Error importing folder:', error);
    } finally {
        if (wasMatchMode) await leaveMatchModeIfStillIn();
        statusBarModeStore.set('NORMAL');
        if (outcome && outcome.type === 'position') {
            await showImportedPosition(outcome.id);
        }
    }
}

// Returns { type: 'position' | 'match', id } on success, null on failure.
/** @param {string} filePath */
export async function importSingleFile(filePath) {
    if (/\.(png|jpe?g|gif)$/i.test(filePath)) {
        const { importCaptureFile } = await import('./captureService.js');
        await importCaptureFile(filePath);
        return { type: 'capture' };
    }
    if (refuseConcurrentImport()) return null;
    fileImportBusyStore.set(true);
    try {
        return await importSingleFileGuarded(filePath);
    } finally {
        fileImportBusyStore.set(false);
    }
}

/** @param {string} filePath */
async function importSingleFileGuarded(filePath) {
    // A single dropped file gets the end-of-import report only when it
    // produced a MATCH; a lone position just lands on the board.
    const batchID = await beginImportBatch(filePath, extensionOf(filePath));
    let outcome = null;
    try {
        outcome = await importSingleFileCore(filePath);
        return outcome;
    } finally {
        await finishImportBatch(batchID);
        if (outcome && outcome.type === 'match' && get(fileImportReportStore)) {
            fileImportTotalFilesStore.set(1);
            fileImportCurrentIndexStore.set(1);
            fileImportCurrentFileStore.set(filePath);
            fileImportResultsStore.set({ succeeded: 1, failed: 0, skipped: 0, errors: [] });
            fileImportModeStore.set('completed');
            showFileImportModalStore.set(true);
        }
        await maybeAutoAnalyzeAfterImport();
    }
}

// extensionOf is the import format a batch records for a single file: its
// extension without the dot, "" when it has none.
/** @param {string} filePath */
function extensionOf(filePath) {
    const base = String(filePath).split('/').pop()?.split('\\').pop() ?? '';
    const dot = base.lastIndexOf('.');
    return dot > 0 ? base.slice(dot + 1).toLowerCase() : '';
}

/** @param {string} filePath */
async function importSingleFileCore(filePath) {
    const lowerPath = filePath.toLowerCase();
    const isXGFile = lowerPath.endsWith('.xg');
    const isXGPFile = lowerPath.endsWith('.xgp');
    const isBGFFile = lowerPath.endsWith('.bgf');
    const isOGXMFile = lowerPath.endsWith('.ogxm');
    const isSGFFile = lowerPath.endsWith('.sgf');
    const isMATFile = lowerPath.endsWith('.mat');
    const isTXTFile = lowerPath.endsWith('.txt');

    if (isXGPFile) {
        logger.log('Importing XGP position file:', filePath);
        try {
            const posID = await ImportXGPPosition(filePath);
            setStatusBarMessage(tMsg('status.xgpPosImported', { posID }));
            await reloadPositions();
            await showImportedPosition(posID);
            return { type: 'position', id: posID };
        } catch (error) {
            logger.error('Error importing XGP position:', error);
            setStatusBarMessage(tMsg('status.errorImportingXgpPos', { error }));
            await ShowAlert('Error importing XGP position: ' + error);
        }
    } else if (isXGFile) {
        logger.log('Importing XG match file:', filePath);
        try {
            const matchID = await ImportXGMatch(filePath);
            setStatusBarMessage(tMsg('status.xgMatchImported', { matchID }));
            libraryWritten(null);
            await reloadPositions();
            openPanel(PANEL.MATCH);
            activeTabStore.set('matches');
            return { type: 'match', id: matchID };
        } catch (error) {
            logger.error('Error importing XG match:', error);
            const errorStr = String(error);
            if (errorStr.includes('duplicate match') || errorStr.includes('already been imported')) {
                setStatusBarMessage(tMsg('status.matchAlreadyImported'));
            } else {
                setStatusBarMessage(tMsg('status.errorImportingXgMatch', { error }));
                await ShowAlert('Error importing XG match: ' + error);
            }
        }
    } else if (isOGXMFile) {
        logger.log('Importing OGXM match file:', filePath);
        try {
            const matchID = await ImportOGXMMatch(filePath);
            setStatusBarMessage(tMsg('status.ogxmMatchImported', { matchID }));
            libraryWritten(null);
            await reloadPositions();
            openPanel(PANEL.MATCH);
            activeTabStore.set('matches');
            return { type: 'match', id: matchID };
        } catch (error) {
            logger.error('Error importing OGXM match:', error);
            const errorStr = String(error);
            if (errorStr.includes('duplicate match') || errorStr.includes('already been imported')) {
                setStatusBarMessage(tMsg('status.matchAlreadyImported'));
            } else {
                setStatusBarMessage(tMsg('status.errorImportingOgxmMatch', { error }));
                await ShowAlert('Error importing HedgeHog match: ' + error);
            }
        }
    } else if (isBGFFile) {
        logger.log('Importing BGF match file:', filePath);
        try {
            const matchID = await ImportBGFMatch(filePath);
            setStatusBarMessage(tMsg('status.bgblitzMatchImported', { matchID }));
            libraryWritten(null);
            await reloadPositions();
            openPanel(PANEL.MATCH);
            activeTabStore.set('matches');
            return { type: 'match', id: matchID };
        } catch (error) {
            logger.error('Error importing BGF match:', error);
            const errorStr = String(error);
            if (errorStr.includes('duplicate match') || errorStr.includes('already been imported')) {
                setStatusBarMessage(tMsg('status.matchAlreadyImported'));
            } else {
                setStatusBarMessage(tMsg('status.errorImportingBgblitzMatch', { error }));
                await ShowAlert('Error importing BGBlitz match: ' + error);
            }
        }
    } else if (isSGFFile || isMATFile) {
        const formatName = isSGFFile ? 'GnuBG SGF' : 'Jellyfish MAT';
        logger.log(`Importing ${formatName} match file:`, filePath);
        try {
            const matchID = await ImportGnuBGMatch(filePath);
            setStatusBarMessage(tMsg('status.matchImported', { formatName, matchID }));
            libraryWritten(null);
            await reloadPositions();
            openPanel(PANEL.MATCH);
            activeTabStore.set('matches');
            return { type: 'match', id: matchID };
        } catch (error) {
            logger.error(`Error importing ${formatName} match:`, error);
            const errorStr = String(error);
            if (errorStr.includes('duplicate match') || errorStr.includes('already been imported')) {
                setStatusBarMessage(tMsg('status.matchAlreadyImported'));
            } else {
                setStatusBarMessage(tMsg('status.errorImportingFormatMatch', { formatName, error }));
                await ShowAlert(`Error importing ${formatName} match: ` + error);
            }
        }
    } else if (isTXTFile) {
        return await importTxtFile(filePath);
    }
    return null;
}

/** @param {string} filePath */
async function importTxtFile(filePath) {
    const response = await ReadFileContent(filePath);
    if (response.error) {
        logger.error('Error reading file:', response.error);
        setStatusBarMessage(tMsg('status.errorReadingFile', { error: response.error }));
        return null;
    }
    const content = response.content;

    const isJellyfishTXT = content && /^\s*\d+\s+point\s+match\s*$/m.test(content);
    const isBGBlitzTXT = content && content.includes('Position-ID:');

    if (isJellyfishTXT) {
        logger.log('Importing Jellyfish TXT match file:', filePath);
        try {
            const matchID = await ImportGnuBGMatch(filePath);
            setStatusBarMessage(tMsg('status.jellyfishMatchImported', { matchID }));
            libraryWritten(null);
            await reloadPositions();
            openPanel(PANEL.MATCH);
            activeTabStore.set('matches');
            return { type: 'match', id: matchID };
        } catch (error) {
            logger.error('Error importing Jellyfish TXT match:', error);
            const errorStr = String(error);
            if (errorStr.includes('duplicate match') || errorStr.includes('already been imported')) {
                setStatusBarMessage(tMsg('status.matchAlreadyImported'));
            } else {
                setStatusBarMessage(tMsg('status.errorImportingJellyfish', { error }));
                await ShowAlert('Error importing Jellyfish TXT match: ' + error);
            }
        }
    } else if (isBGBlitzTXT) {
        logger.log('Importing BGBlitz TXT position:', filePath);
        try {
            const posID = await ImportBGFPosition(filePath);
            setStatusBarMessage(tMsg('status.bgblitzPosImported', { posID }));
            await reloadPositions();
            await showImportedPosition(posID);
            return { type: 'position', id: posID };
        } catch (error) {
            logger.error('Error importing BGBlitz position:', error);
            const errorStr = String(error);
            if (errorStr.includes('duplicate') || errorStr.includes('already exists')) {
                setStatusBarMessage(tMsg('status.positionAlreadyExists'));
            } else {
                setStatusBarMessage(tMsg('status.errorImportingBgblitzPos', { error }));
                await ShowAlert('Error importing BGBlitz position: ' + error);
            }
        }
    } else {
        logger.log('File content:', content);
        const { positionData, parsedAnalysis } = await parsePositionText(content);
        positionStore.set({ ...positionData, id: 0, board: { ...positionData.board, bearoff: [15, 15] } });
        analysisStore.set({
            positionId: null,
            xgid: parsedAnalysis.xgid,
            player1: '',
            player2: '',
            analysisType: parsedAnalysis.analysisType,
            analysisEngineVersion: parsedAnalysis.analysisEngineVersion,
            checkerAnalysis: { moves: parsedAnalysis.checkerAnalysis },
            doublingCubeAnalysis: {
                analysisDepth: parsedAnalysis.doublingCubeAnalysis.analysisDepth || '',
                playerWinChances: parsedAnalysis.doublingCubeAnalysis.playerWinChances || 0,
                playerGammonChances: parsedAnalysis.doublingCubeAnalysis.playerGammonChances || 0,
                playerBackgammonChances: parsedAnalysis.doublingCubeAnalysis.playerBackgammonChances || 0,
                opponentWinChances: parsedAnalysis.doublingCubeAnalysis.opponentWinChances || 0,
                opponentGammonChances: parsedAnalysis.doublingCubeAnalysis.opponentGammonChances || 0,
                opponentBackgammonChances: parsedAnalysis.doublingCubeAnalysis.opponentBackgammonChances || 0,
                cubelessNoDoubleEquity: parsedAnalysis.doublingCubeAnalysis.cubelessNoDoubleEquity || 0,
                cubelessDoubleEquity: parsedAnalysis.doublingCubeAnalysis.cubelessDoubleEquity || 0,
                cubefulNoDoubleEquity: parsedAnalysis.doublingCubeAnalysis.cubefulNoDoubleEquity || 0,
                cubefulNoDoubleError: parsedAnalysis.doublingCubeAnalysis.cubefulNoDoubleError || 0,
                cubefulDoubleTakeEquity: parsedAnalysis.doublingCubeAnalysis.cubefulDoubleTakeEquity || 0,
                cubefulDoubleTakeError: parsedAnalysis.doublingCubeAnalysis.cubefulDoubleTakeError || 0,
                cubefulDoublePassEquity: parsedAnalysis.doublingCubeAnalysis.cubefulDoublePassEquity || 0,
                cubefulDoublePassError: parsedAnalysis.doublingCubeAnalysis.cubefulDoublePassError || 0,
                bestCubeAction: parsedAnalysis.doublingCubeAnalysis.bestCubeAction || '',
                wrongPassPercentage: parsedAnalysis.doublingCubeAnalysis.wrongPassPercentage || 0,
                wrongTakePercentage: parsedAnalysis.doublingCubeAnalysis.wrongTakePercentage || 0
            },
            allCubeAnalyses: [],
            playedMove: '',
            playedCubeAction: '',
            playedMoves: [],
            playedCubeActions: [],
            creationDate: '',
            lastModifiedDate: ''
        });
        const posID = await savePositionAndAnalysis(positionData, parsedAnalysis, tMsg('status.importedPositionSaved'));
        if (posID) {
            await showImportedPosition(posID);
            return { type: 'position', id: posID };
        }
    }
    return null;
}

/** @param {string} filePath @param {{ quiet?: boolean }} [options] */
async function importSingleFileBatch(filePath, { quiet = false } = {}) {
    const lowerPath = filePath.toLowerCase();
    const isXGFile = lowerPath.endsWith('.xg');
    const isXGPFile = lowerPath.endsWith('.xgp');
    const isBGFFile = lowerPath.endsWith('.bgf');
    const isOGXMFile = lowerPath.endsWith('.ogxm');
    const isSGFFile = lowerPath.endsWith('.sgf');
    const isMATFile = lowerPath.endsWith('.mat');
    const isTXTFile = lowerPath.endsWith('.txt');

    if (isXGPFile) {
        const posID = await ImportXGPPosition(filePath);
        return { type: 'position', id: posID };
    } else if (isXGFile) {
        const matchID = await ImportXGMatch(filePath);
        return { type: 'match', id: matchID };
    } else if (isBGFFile) {
        const matchID = await ImportBGFMatch(filePath);
        return { type: 'match', id: matchID };
    } else if (isOGXMFile) {
        const matchID = await ImportOGXMMatch(filePath);
        return { type: 'match', id: matchID };
    } else if (isSGFFile || isMATFile) {
        const matchID = await ImportGnuBGMatch(filePath);
        return { type: 'match', id: matchID };
    } else if (isTXTFile) {
        return await importTxtFileBatch(filePath, { quiet });
    }
    throw new Error('Unsupported file type');
}

/** @param {string} filePath @param {{ quiet?: boolean }} [options] */
async function importTxtFileBatch(filePath, { quiet = false } = {}) {
    const response = await ReadFileContent(filePath);
    if (response.error) throw new Error(response.error);
    const content = response.content;

    const isJellyfishTXT = content && /^\s*\d+\s+point\s+match\s*$/m.test(content);
    const isBGBlitzTXT = content && content.includes('Position-ID:');

    if (isJellyfishTXT) {
        // Through the pipeline, whose summary says "skipped" for a duplicate:
        // no error text is read to find out.
        const summary = await ImportFiles([filePath], false);
        if (summary.skipped > 0) throw Object.assign(new Error('duplicate match'), { duplicate: true });
        if (summary.failed > 0) throw new Error(summary.errors?.[0]?.message ?? 'import failed');
        return { type: 'match', id: 0 };
    } else if (isBGBlitzTXT) {
        const posID = await ImportBGFPosition(filePath);
        return { type: 'position', id: posID };
    } else {
        const { positionData, parsedAnalysis } = await parsePositionText(content);
        // A quiet import never puts a position on the board: the user may be studying another one.
        if (!quiet) positionStore.set({ ...positionData, id: 0, board: { ...positionData.board, bearoff: [15, 15] } });
        const posID = await savePositionAndAnalysis(positionData, parsedAnalysis, '', { reload: false });
        return { type: 'position', id: posID };
    }
}

// Returns { type: 'position', id } when only positions were imported (so the
// caller can show the last one), null when the batch contained any match.
/** @param {string[]} files */
export async function importMultipleFiles(files) {
    if (refuseConcurrentImport()) return null;
    const group = get(activeGroupId);
    try {
        return await importMultipleFilesCore(files);
    } finally {
        await maybeAutoAnalyzeAfterImport(group);
    }
}

/**
 * One file import at a time, whatever its group: its progress, report and cancel live in the
 * import stores. A second one is refused with a message rather than mixed into the first.
 */
function refuseConcurrentImport() {
    if (!get(fileImportBusyStore)) return false;
    setStatusBarMessage(tMsg('status.importBusy'));
    return true;
}

/**
 * Importe les fichiers vus par un dossier surveillé : le même import, sans
 * modale qui prendrait l'écran de l'utilisateur ; la barre de statut notifie.
 * Une base .db y arrive d'un export incrémental d'une autre machine : elle est
 * fusionnée sans aperçu, la fusion étant idempotente.
 *
 * @param {string[]} files
 * @returns {Promise<{succeeded: number, skipped: number, failed: number, tooNew?: any} | null>}
 */
export async function importWatchedFiles(files) {
    if (refuseConcurrentImport()) return null;
    const isLibrary = (/** @type {string} */ f) => f.toLowerCase().endsWith('.db');
    const others = files.filter((f) => !isLibrary(f));
    const group = get(activeGroupId);
    // The lock is held across the merge and the file import: nothing else may start between them.
    fileImportBusyStore.set(true);
    let merged;
    try {
        merged = await mergeWatchedLibraries(files.filter(isLibrary));
        if (others.length === 0) return merged;
        await runFileImport(others, { quiet: true });
    } finally {
        fileImportBusyStore.set(false);
    }
    await maybeAutoAnalyzeAfterImport(group);
    const r = get(fileImportResultsStore);
    return { succeeded: r.succeeded + merged.succeeded, skipped: r.skipped + merged.skipped, failed: r.failed + merged.failed, ...(merged.tooNew && { tooNew: merged.tooNew }) };
}

/**
 * Fusionne les bases d'un dossier surveillé, une à une. Une base qui
 * n'apporte rien compte comme ignorée, comme un match déjà connu.
 *
 * @param {string[]} libraries
 */
async function mergeWatchedLibraries(libraries) {
    /** @type {{succeeded: number, skipped: number, failed: number, tooNew?: any}} */
    const counts = { succeeded: 0, skipped: 0, failed: 0 };
    for (const path of libraries) {
        try {
            const result = await CommitImportDatabase(path);
            if ((result?.added ?? 0) + (result?.matches ?? 0) > 0) counts.succeeded++;
            else counts.skipped++;
        } catch (error) {
            logger.error('could not merge the watched database:', path, error);
            counts.failed++;
            // A floor refusal is named, not left among the plain failures: the cure is to update.
            const tooNew = tooNewMessage(error, 'status.importSourceTooNew');
            if (tooNew) counts.tooNew = tooNew;
        }
    }
    if (counts.succeeded > 0) await reloadPositions();
    return counts;
}

// beginImportBatch opens the batch the end-of-import report will be about,
// returning 0 when one cannot be opened. Never fatal: the report is a
// convenience, and losing it must not cost the user the import.
/** @param {string} source @param {string} format */
async function beginImportBatch(source, format) {
    try {
        return await BeginImportBatch(source, format);
    } catch (error) {
        logger.error('could not open an import batch:', error);
        return 0;
    }
}

// finishImportBatch closes the batch and publishes its report, or clears the
// report when there is none to publish. Failures are swallowed for the same
// reason as above.
/** @param {number} batchID */
async function finishImportBatch(batchID) {
    if (!batchID) {
        fileImportReportStore.set(null);
        fileImportJournalStore.set([]);
        return;
    }
    try {
        await FinishImportBatch(batchID, /** @type {ImportReport} */ ({}));
        fileImportReportStore.set(await ImportReport(batchID));
        fileImportJournalStore.set(latestJournalEntries(await ImportJournal(batchID)));
    } catch (error) {
        logger.error('could not read the import report:', error);
        fileImportReportStore.set(null);
        fileImportJournalStore.set([]);
    }
}

// Extensions the backend pipeline reads without help from the frontend.
const PIPELINE_EXTENSIONS = ['.xg', '.xgp', '.bgf', '.ogxm', '.sgf', '.mat', '.html', '.htm'];

// appendErrors adds to the list in place: copying it at every failure is
// quadratic over a folder of thousands of broken files.
/** @param {any[]} list @param {any[]} more */
function appendErrors(list, more) {
    for (const e of more) list.push(e);
    return list;
}

// importThroughPipeline sends the files in one call; the backend reports each
// decided file by event, in file order, which drives the progress. It runs in
// the background, on the library of the group it started in, and closes the
// import batch there: the user may bring another group on screen meanwhile.
/** @param {string[]} paths @param {number} done the files imported before */
async function importThroughPipeline(paths, done) {
    const offProgress = EventsOn('import-files:progress', (p) => {
        noteGroupJob(p.group, 'running', 'import');
        fileImportProgressStore.set(p);
        fileImportCurrentIndexStore.set(done + p.filesDone);
        fileImportCurrentFileStore.set(p.currentFile);
    });
    try {
        const summary = await ImportFiles(paths, true);
        fileImportResultsStore.update((r) => ({
            ...r,
            succeeded: r.succeeded + summary.succeeded,
            skipped: r.skipped + summary.skipped,
            failed: r.failed + summary.failed,
            errors: appendErrors(r.errors, summary.errors ?? [])
        }));
        if (summary.cancelled) fileImportCancelled = true;
        return summary;
    } catch (error) {
        logger.error('batch import failed:', error);
        fileImportResultsStore.update((r) => ({
            ...r,
            failed: r.failed + paths.length,
            errors: r.errors.concat([{ file: `${paths.length} files`, message: String(error).replace(/^Error:\s*/, '') }])
        }));
        return { hadMatches: false, lastPositionID: 0, report: null, journal: null, batchClosed: false };
    } finally {
        if (typeof offProgress === 'function') offProgress();
    }
}

// The files of an unfinished batch are chosen again, as `--dir` does on the
// command line; the batch's journal decides which of them are read. Both
// pickers return null when the user cancels or nothing importable is found.
export async function pickFilesToResumeFromFolder() {
    try {
        const dirPath = await OpenPositionFolderDialog();
        if (!dirPath) return null;
        const files = await CollectImportableFiles(dirPath);
        if (!files || files.length === 0) {
            setStatusBarMessage(tMsg('status.noImportableFolder'));
            return null;
        }
        return files;
    } catch (error) {
        logger.error('could not choose the folder to resume from:', error);
        return null;
    }
}

export async function pickFilesToResume() {
    try {
        const files = await OpenPositionFilesDialog();
        return files && files.length > 0 ? files : null;
    } catch (error) {
        logger.error('could not choose the files to resume from:', error);
        return null;
    }
}

// resumeImportBatch continues a batch an earlier run left unfinished: the
// files its journal already decided (same path, size and modification time,
// or same content) are not read again.
/** @param {number} batchID @param {string[]} files */
export async function resumeImportBatch(batchID, files) {
    if (refuseConcurrentImport()) return null;
    return importMultipleFilesCore(files, { resumeBatchID: batchID });
}

/** @param {string[]} files @param {{ quiet?: boolean, resumeBatchID?: number }} [options] */
async function importMultipleFilesCore(files, options = {}) {
    fileImportBusyStore.set(true);
    try {
        return await runFileImport(files, options);
    } finally {
        fileImportBusyStore.set(false);
    }
}

/** @param {string[]} files @param {{ quiet?: boolean, resumeBatchID?: number }} [options] */
async function runFileImport(files, { quiet = false, resumeBatchID = 0 } = {}) {
    fileImportCancelled = false;
    fileImportTotalFilesStore.set(files.length);
    fileImportCurrentIndexStore.set(0);
    fileImportCurrentFileStore.set('');
    fileImportResultsStore.set({ succeeded: 0, failed: 0, skipped: 0, errors: [] });
    fileImportReportStore.set(null);
    fileImportProgressStore.set(null);
    fileImportMinimizedStore.set(false);
    fileImportModeStore.set('importing');
    if (!quiet) showFileImportModalStore.set(true);

    // One batch for the whole selection: what the user asked for in one
    // gesture is one import, whether it was a folder or five dropped files.
    const requestedFiles = files;
    let batchID = 0;
    if (resumeBatchID) {
        try {
            await ResumeImportBatch(resumeBatchID);
            batchID = resumeBatchID;
            files = await PendingImportFiles(files);
        } catch (error) {
            logger.error('could not resume the import batch:', error);
        }
    }
    if (!batchID) batchID = await beginImportBatch(files.length === 1 ? files[0] : `${files.length} files`, 'mixed');

    let hadMatches = false;
    /** @type {number | null} */
    let lastPositionID = null;
    // The import belongs to the group it started in; the user may leave it once the files go
    // through the background pipeline.
    const group = get(activeGroupId);
    fileImportGroupStore.set(group);
    let batchClosed = false;

    // Every file the backend can read alone goes through its parallel
    // pipeline in one call; a .txt may be a position text only the frontend
    // parses, so those stay one call each, first, on the library on screen:
    // the group cannot be left meanwhile.
    const pipelined = files.filter((f) => PIPELINE_EXTENSIONS.some((ext) => f.toLowerCase().endsWith(ext)));
    const oneByOne = files.filter((f) => !pipelined.includes(f));

    if (oneByOne.length > 0) importForegroundStore.set(true);
    try {
        for (let i = 0; i < oneByOne.length; i++) {
            if (fileImportCancelled) break;
            const filePath = oneByOne[i];
            fileImportCurrentIndexStore.set(i + 1);
            fileImportCurrentFileStore.set(filePath);

            try {
                const result = await importSingleFileBatch(filePath, { quiet });
                fileImportResultsStore.update((r) => ({ ...r, succeeded: r.succeeded + 1 }));
                if (result && result.type === 'match') hadMatches = true;
                if (result && result.type === 'position' && result.id) lastPositionID = result.id;
            } catch (error) {
                const errorStr = String(error);
                if (/** @type {{ duplicate?: boolean } | null} */ (error)?.duplicate === true) {
                    fileImportResultsStore.update((r) => ({ ...r, skipped: r.skipped + 1 }));
                } else {
                    fileImportResultsStore.update((r) => {
                        r.errors.push({ file: filePath, message: errorStr.replace(/^Error:\s*/, '') });
                        return { ...r, failed: r.failed + 1 };
                    });
                }
            }
        }
    } finally {
        importForegroundStore.set(false);
    }

    if (pipelined.length > 0 && !fileImportCancelled) {
        const summary = await importThroughPipeline(pipelined, oneByOne.length);
        hadMatches = hadMatches || summary.hadMatches;
        if (summary.lastPositionID) lastPositionID = summary.lastPositionID;
        if (summary.batchClosed) {
            batchClosed = true;
            fileImportReportStore.set(summary.report ?? null);
            fileImportJournalStore.set(summary.report ? latestJournalEntries(summary.journal ?? []) : []);
        }
    }

    const here = groupOnScreen(group);
    // The bound handle carries the group on screen: an import that did not close its batch did
    // so before any switch, since only the pipeline lets the group be left.
    if (!batchClosed && here) await finishImportBatch(batchID);
    // A stopped import keeps what Resume needs, and its summary stays on screen.
    const interrupted = fileImportCancelled && batchID !== 0 && !quiet && here;
    fileImportInterruptedStore.set(interrupted ? { batchID, files: requestedFiles } : null);
    fileImportModeStore.set('completed');
    if (interrupted) showFileImportModalStore.set(true);
    // A minimised import comes back with its report once finished, in its group.
    if (get(fileImportMinimizedStore) && here) {
        fileImportMinimizedStore.set(false);
        if (!quiet) showFileImportModalStore.set(true);
    }

    const results = get(fileImportResultsStore);
    const message = tMsg(quiet ? 'status.watchImportDone' : 'status.importDone', {
        succeeded: results.succeeded,
        skipped: results.skipped,
        failed: results.failed
    });
    if (!here) {
        // Finished in a group off screen: its header says so, and the group reads its library
        // again when it comes back. Nothing here touches the library on screen.
        noteGroupJob(group, 'done', 'import', message);
        libraryWritten(group);
        return null;
    }

    // Refresh planner statistics once, as the CLI batch importer does:
    // ensureSearchStats only backfills at open when no stats exist at all.
    // Best-effort, skipped when nothing was imported; the pipeline refreshed
    // them itself.
    if (results.succeeded > 0 && !batchClosed) {
        RefreshSearchStatistics();
    }

    // The one place that tells the panels, the counts and what is shown of the other libraries.
    if (hadMatches || results.succeeded > 0) libraryWritten(group);
    // A quiet import leaves mode, search, tab and current position alone:
    // reloading the list would reset all four.
    if (!quiet) await reloadPositions();

    setStatusBarMessage(message);

    // A batch of positions only (no match): land on the last one with its analysis.
    // Never on a watched import: moving the board out from under someone who
    // did not ask for anything is exactly what "non blocking" rules out.
    if (!quiet && !hadMatches && lastPositionID) {
        await showImportedPosition(lastPositionID);
        return { type: 'position', id: lastPositionID };
    }
    return null;
}

export function handleFileImportCancel() {
    fileImportCancelled = true;
    CancelImport().catch((err) => logger.error('Error calling CancelImport:', err));
    // The pipeline runs on a handle of its own, attached to its group's library.
    CancelLibraryImport(get(fileImportGroupStore)).catch((err) => logger.error('Error calling CancelLibraryImport:', err));
    fileImportMinimizedStore.set(false);
    showFileImportModalStore.set(false);
    fileImportModeStore.set('idle');
    setStatusBarMessage(tMsg('status.importCancelled'));
}

export function handleFileImportMinimize() {
    fileImportMinimizedStore.set(true);
    showFileImportModalStore.set(false);
}

export function handleFileImportClose() {
    showFileImportModalStore.set(false);
    fileImportModeStore.set('idle');
}

export async function pastePosition() {
    // A Duel holds the board: a paste would overwrite it.
    if (get(duelHoldsBoardStore)) return;
    try {
        await pastePositionCore();
    } finally {
        await maybeAutoAnalyzeAfterImport();
    }
}

async function pastePositionCore() {
    logger.log('pastePosition');

    // In EDIT and EVAL the board is a scratch pad: Ctrl-V drops the position
    // onto it instead of importing into the database, so it needs none.
    const mode = get(statusBarModeStore);
    if (mode === 'EDIT' || mode === 'EVAL') {
        await pastePositionToBoard();
        return;
    }

    if (!get(databasePathStore)) {
        setStatusBarMessage(tMsg('status.noDatabaseOpened'));
        return;
    }

    let result;
    try {
        result = await ClipboardGetText();
    } catch (error) {
        logger.error('Error pasting from clipboard:', error);
        return;
    }

    // An image on the clipboard has no text: the window's paste event reads it as a capture.
    if (!result) {
        setStatusBarMessage(tMsg('status.noPositionToPasteHint'));
        return;
    }

    pastePositionTextStore.set(result);

    const isGnuBGMatch = result && /^\s*\d+\s+point\s+match\s*$/m.test(result) && /^\s*Game\s+\d+\s*$/m.test(result);
    const isBGBlitzTXT = result && result.includes('Position-ID:');

    if (isGnuBGMatch) {
        try {
            const matchID = await ImportGnuBGMatchFromText(result);
            setStatusBarMessage(tMsg('status.clipboardMatchImported', { matchID }));
            libraryWritten(null);
            await reloadPositions();
            openPanel(PANEL.MATCH);
            activeTabStore.set('matches');
        } catch (error) {
            logger.error('Error pasting GnuBG match:', error);
            const errorStr = String(error);
            if (errorStr.includes('duplicate match') || errorStr.includes('already been imported')) {
                setStatusBarMessage(tMsg('status.matchAlreadyImported'));
            } else {
                setStatusBarMessage(tMsg('status.errorImportingClipboardMatch', { error }));
            }
        }
    } else if (isBGBlitzTXT) {
        try {
            const posID = await ImportBGFPositionFromText(result);
            setStatusBarMessage(tMsg('status.bgblitzPosPasted', { posID }));
            await reloadPositions();
            await showImportedPosition(posID);
        } catch (error) {
            logger.error('Error pasting BGBlitz position:', error);
            setStatusBarMessage(tMsg('status.errorPastingBgblitzPos', { error }));
        }
    } else {
        // An OGID, an ArkID or a GNUbg ID needs no branch here: parser.ParsePosition
        // reads it like it reads an XGID, so a pasted identifier lands in the
        // database through exactly this call.
        const { positionData, parsedAnalysis } = await parsePositionText(result);
        const posID = await savePositionAndAnalysis(positionData, parsedAnalysis, tMsg('status.pastedPositionSaved'));
        if (posID) {
            await showImportedPosition(posID);
            adoptSourceOrientation(result, posID);
        }
    }
    statusBarModeStore.set('NORMAL');
}

async function pastePositionToBoard() {
    try {
        const clipboardText = await ClipboardGetText();
        // No text and nothing copied inside the app: an image may be on the clipboard, and the
        // window's paste event reads it, so this path stays out of its way.
        if (!clipboardText && !get(clipboardPositionStore)) return;
        if (clipboardText && clipboardText.includes('XGID=')) {
            try {
                const { positionData } = await parsePositionOnly(clipboardText);
                applyPositionToBoard(positionData);
                setStatusBarMessage(tMsg('status.positionPastedClipboard'));
                return;
            } catch (e) {
                logger.log('Clipboard text has XGID but parse failed, trying internal clipboard:', e);
            }
        }

        if (clipboardText && !clipboardText.includes('XGID=') && (await LooksLikePositionID(clipboardText))) {
            try {
                const { positionData } = await parsePositionOnly(clipboardText);
                applyPositionToBoard(positionData);
                setStatusBarMessage(tMsg('status.positionPastedClipboard'));
                return;
            } catch (e) {
                logger.log('Clipboard text looks like an OGID, ArkID or GNUbg ID but decoding failed:', e);
            }
        }

        const clipboardPosition = get(clipboardPositionStore);
        if (clipboardPosition) {
            applyPositionToBoard(clipboardPosition);
            setStatusBarMessage(tMsg('status.positionPasted'));
            return;
        }

        setStatusBarMessage(tMsg('status.noPositionToPasteHint'));
    } catch (error) {
        const clipboardPosition = get(clipboardPositionStore);
        if (clipboardPosition) {
            applyPositionToBoard(clipboardPosition);
            setStatusBarMessage(tMsg('status.positionPasted'));
            return;
        }
        logger.error('Error pasting position to board:', error);
        setStatusBarMessage(tMsg('status.noPositionToPaste'));
    }
}

// Parses text when only the board is wanted. If the backend refuses the
// analysis block (unknown XG language), the bare XGID line is parsed instead.
/** @param {string} text */
async function parsePositionOnly(text) {
    try {
        return await parsePositionText(text);
    } catch (e) {
        if (!String(e).includes('analysis block not recognised')) throw e;
        const xgidLine = text.split(/\r?\n/).find((line) => line.trim().startsWith('XGID='));
        if (!xgidLine) throw e;
        return parsePositionText(xgidLine.trim());
    }
}

/**
 * Draws a position pasted from XG the way XG drew it, for that position only
 * (sourceMoverSideStore). XG writes its XGID from the player at the bottom of its screen
 * (uppercase checkers) and field 3 says who is on roll: 1 the bottom player, -1 the top one. The
 * X and O of the text are names, on either side. Only XG's own text export carries a screen,
 * recognised by its signature line; a bare XGID, as blunderDB copies one, is written from the
 * stored position, normalised with its player on roll first, and leaves the preference. The
 * "mover_bottom" setting draws the pasted position's player on roll at the bottom instead.
 * Display only: the position is saved as parsed.
 *
 * @param {string} text the pasted or typed text
 * @param {number} positionId the saved position, the one the board is about to show
 */
export function adoptSourceOrientation(text, positionId) {
    if (!/eXtreme Gammon/.test(text)) return;
    const turn = xgidTurn(text);
    if (turn === null) return;
    const side = get(pasteOrientationStore) === 'mover_bottom' || turn !== -1 ? 'bottom' : 'top';
    sourceMoverSideStore.set({ positionId, path: get(databasePathStore), side, shown: false });
}

/**
 * Field 3 of the first XGID of a text: 1, -1 or 0; null without one.
 * @param {string} text
 * @returns {number | null}
 */
function xgidTurn(text) {
    const m = /XGID=[^:\s]*:[^:\s]*:[^:\s]*:(-?\d+)/.exec(text);
    return m ? Number(m[1]) : null;
}

/** @param {Position | import('../stores/positionStore.js').PositionData} posData */
export function applyPositionToBoard(posData) {
    positionStore.update((pos) => {
        pos.board.points = posData.board.points.map((p) => ({ checkers: p.checkers, color: p.color }));
        pos.board.bearoff = [...posData.board.bearoff];
        pos.cube = { owner: posData.cube.owner, value: posData.cube.value };
        pos.dice = [...posData.dice];
        pos.score = [...posData.score];
        pos.player_on_roll = posData.player_on_roll;
        pos.decision_type = posData.decision_type;
        if (posData.has_jacoby !== undefined) pos.has_jacoby = posData.has_jacoby;
        if (posData.max_cube !== undefined) pos.max_cube = posData.max_cube;
        if (posData.has_beaver !== undefined) pos.has_beaver = posData.has_beaver;
        return pos;
    });
}

// ── Drag & Drop ────────────────────────────────────────────────

/** @param {string[]} paths */
export async function classifyDroppedFiles(paths) {
    /** @type {string[]} */
    const dbFiles = [];
    /** @type {string[]} */
    const importFiles = [];
    /** @type {string[]} */
    const folders = [];
    /** @type {string[]} */
    const unsupported = [];
    /** @type {string[]} */
    const captures = [];
    // A PDF is a sheet blunderDB printed (a paper archive) or a document, as
    // a written document (DOCX, ODT, EPUB, a Word 97-2003 .doc refused there).
    /** @type {string[]} */
    const archives = [];
    for (const p of paths) {
        const isDir = await IsDirectory(p);
        if (isDir) {
            folders.push(p);
        } else {
            const ext = p.toLowerCase().split('.').pop() ?? '';
            if (ext === 'db') {
                dbFiles.push(p);
            } else if (['png', 'jpg', 'jpeg', 'gif'].includes(ext)) {
                captures.push(p);
            } else if (['pdf', 'docx', 'odt', 'epub', 'doc', 'xhtml'].includes(ext)) {
                archives.push(p);
            } else if (['txt', 'xg', 'xgp', 'sgf', 'mat', 'bgf', 'ogxm', 'html', 'htm'].includes(ext)) {
                importFiles.push(p);
            } else {
                unsupported.push(p);
            }
        }
    }
    return { dbFiles, importFiles, folders, unsupported, captures, archives };
}

/** @param {string} dbPath */
export async function handleDbFileDrop(dbPath) {
    const { openDatabaseByPath } = await import('./databaseService.js');
    if (!get(databasePathStore)) {
        await openDatabaseByPath(dbPath);
    } else {
        const filename = dbPath.split('/').pop()?.split('\\').pop() ?? '';
        try {
            const answer = await chooseAction(
                translate('status.droppedDbMessage', { filename }),
                [
                    { value: 'open', label: translate('status.droppedDbOpen') },
                    { value: 'merge', label: translate('status.droppedDbMerge'), primary: true }
                ],
                { cancelLabel: translate('status.droppedDbCancel') }
            );
            if (answer === 'open') {
                await openDatabaseByPath(dbPath);
            } else if (answer === 'merge') {
                await importDatabaseByPath(dbPath);
            }
        } catch (error) {
            logger.error('Error in DB drop dialog:', error);
            setStatusBarMessage(tMsg('status.errorHandlingDroppedDb'));
        }
    }
}

/** @param {number} x @param {number} y @param {string[]} paths */
export async function handleFileDrop(x, y, paths) {
    logger.log('Files dropped:', paths);

    if (!paths || paths.length === 0) return;

    const sorted = await classifyDroppedFiles(paths);
    const { dbFiles, folders, unsupported, captures } = sorted;
    // An HTML page blunderDB did not print is a document whose diagrams are read.
    const { splitHTMLDocuments } = await import('./paperArchiveService.js');
    const { files: importFiles, documents } = await splitHTMLDocuments(sorted.importFiles);
    const archives = [...sorted.archives, ...documents];

    // A screen capture needs no database: it only lands on the scratch board.
    if (captures.length > 0) {
        const { importCaptureFile } = await import('./captureService.js');
        // The images left unread are named in the reading's own status line, not over it.
        await importCaptureFile(captures[0], captures.length - 1);
        if (dbFiles.length === 0 && importFiles.length === 0 && folders.length === 0) return;
    }

    if (unsupported.length > 0) {
        const exts = [...new Set(unsupported.map((p) => '.' + p.split('.').pop()))].join(', ');
        logger.warn('Unsupported file extensions dropped:', exts);
    }

    if (dbFiles.length > 0) {
        await handleDbFileDrop(dbFiles[0]);
        if (importFiles.length === 0 && folders.length === 0 && archives.length === 0) return;
    }

    // A printed sheet goes to the paper archive import, another PDF to the
    // document import.
    if (archives.length > 0) {
        if (!get(databasePathStore)) {
            setStatusBarMessage(tMsg('status.noDbOpenedBeforeImport'));
            return;
        }
        const { importPDFs } = await import('./paperArchiveService.js');
        await importPDFs(archives);
        if (importFiles.length === 0 && folders.length === 0) return;
    }

    let allImportFiles = [...importFiles];
    for (const folder of folders) {
        try {
            const folderFiles = await CollectImportableFiles(folder);
            if (folderFiles && folderFiles.length > 0) {
                allImportFiles = allImportFiles.concat(folderFiles);
            }
        } catch (error) {
            logger.error('Error collecting files from folder:', folder, error);
        }
    }

    if (allImportFiles.length > 0) {
        if (!get(databasePathStore)) {
            setStatusBarMessage(tMsg('status.noDbOpenedBeforeImport'));
            await ShowAlert('No database opened. Please open or drop a database file first.');
            return;
        }

        if (allImportFiles.length === 1) {
            await importSingleFile(allImportFiles[0]);
        } else {
            await importMultipleFiles(allImportFiles);
        }
    }

    if (dbFiles.length === 0 && allImportFiles.length === 0 && archives.length === 0 && unsupported.length > 0) {
        const exts = [...new Set(unsupported.map((p) => '.' + p.split('.').pop()))].join(', ');
        setStatusBarMessage(tMsg('status.unsupportedFileType', { exts }));
    } else if (folders.length > 0 && allImportFiles.length === 0 && dbFiles.length === 0) {
        setStatusBarMessage(tMsg('status.noImportableDropped'));
    }
}
// ── Position text parser ────────────────────────────────────────
// Parsing is in Go (pkg/blunderdb/parser, ParsePositionText), shared by
// GUI, CLI and server (testdata/parse_corpus.json). This reshapes the result
// into the { positionData, parsedAnalysis } shape callers consume
// (checkerAnalysis as an array, doublingCubeAnalysis as an object).
/**
 * @param {string} content
 * @returns {Promise<{ positionData: Position, parsedAnalysis: ParsedAnalysis }>}
 */
export async function parsePositionText(content) {
    const result = await ParsePositionText(content);
    const a = /** @type {Partial<PositionAnalysis>} */ (result.analysis || {});
    const moves = a.checkerAnalysis && Array.isArray(a.checkerAnalysis.moves) ? a.checkerAnalysis.moves : [];
    return {
        positionData: result.position,
        parsedAnalysis: {
            xgid: a.xgid || '',
            analysisType: a.analysisType || '',
            analysisEngineVersion: a.analysisEngineVersion || '',
            checkerAnalysis: moves,
            doublingCubeAnalysis: a.doublingCubeAnalysis || {},
            comment: result.comment || ''
        }
    };
}

// openImportedPosition lands on one of the report's worst decisions and closes
// the modal — the whole point of listing them is being able to go and look.
// Resume continues the import the user stopped, from its journal.
export async function resumeInterruptedImport() {
    const interrupted = get(fileImportInterruptedStore);
    if (!interrupted) return;
    await resumeImportBatch(interrupted.batchID, interrupted.files);
}

// A journal line that gave a match opens it as a double-click on its row does (match mode).
/** @param {number} matchID */
export function openJournalMatch(matchID) {
    showFileImportModalStore.set(false);
    fileImportModeStore.set('idle');
    openMatchInPanel(matchID);
}

/** @param {number} positionID */
export async function openImportedPosition(positionID) {
    showFileImportModalStore.set(false);
    fileImportModeStore.set('idle');
    await showImportedPosition(positionID);
}

// The report's one action: analyse what came in without analysis. The batch
// covers the whole database's unanalysed set (QueueGammonNetBatch has no
// narrowing).
export async function analyzeRemainingAfterImport() {
    showFileImportModalStore.set(false);
    fileImportModeStore.set('idle');
    try {
        const [ply, pruneK] = await Promise.all([GetGammonNetAnalysisPly(), GetGammonNetPruneK()]);
        await QueueGammonNetBatch(ply, pruneK, 0);
    } catch (error) {
        logger.error('could not start the analysis after import:', error);
        setStatusBarMessage(tMsg('status.errorStartingAnalysis', { error }));
    }
}

/**
 * Importe une position depuis un identifiant tapé (`import XGID=…`), par le
 * même chemin que le presse-papier. parser.ParsePosition lit aussi un OGID, un ArkID et
 * un ID GNUbg ; seul l'aiguillage « est-ce un identifiant ? » vit ici, ni l'un
 * ni l'autre n'ayant de préfixe. Sans évaluation, la fiche d'analyse arrive vide ; le reste est
 * refusé en le disant.
 *
 * @param {string} text
 */
export async function importIdentifier(text) {
    // On a scratch board (EDIT, EVAL) the identifier lands on the board, as a
    // paste does: nothing is written, so no database is needed.
    const mode = get(statusBarModeStore);
    const scratch = mode === 'EDIT' || mode === 'EVAL';
    if (!scratch && !get(databasePathStore)) {
        setStatusBarMessage(tMsg('status.noDatabaseOpened'));
        return null;
    }
    const trimmed = (text || '').trim();
    if (!trimmed) {
        setStatusBarMessage(tMsg('status.importIdentifierEmpty'));
        return null;
    }
    if (!trimmed.includes('XGID=') && !(await LooksLikePositionID(trimmed))) {
        setStatusBarMessage(tMsg('status.importIdentifierUnknown'));
        return null;
    }
    if (scratch) {
        try {
            const { positionData } = await parsePositionOnly(trimmed);
            applyPositionToBoard(positionData);
            setStatusBarMessage(tMsg('status.importIdentifierOnBoard'));
        } catch (error) {
            logger.error('could not read the identifier onto the board:', error);
            setStatusBarMessage(tMsg('status.importIdentifierFailed', { error }));
        }
        return null;
    }
    try {
        const { positionData, parsedAnalysis } = await parsePositionText(trimmed);
        const posID = await savePositionAndAnalysis(positionData, parsedAnalysis, tMsg('status.importIdentifierSaved'));
        if (posID) {
            await showImportedPosition(posID);
            adoptSourceOrientation(trimmed, posID);
        }
        return posID;
    } catch (error) {
        logger.error('could not import the pasted identifier:', error);
        setStatusBarMessage(tMsg('status.importIdentifierFailed', { error }));
        return null;
    } finally {
        await maybeAutoAnalyzeAfterImport();
    }
}

/**
 * Enrichit un match depuis un fichier. Simple import : la déduplication par
 * empreinte canonique fusionne analyses et commentaires dans le match
 * existant ; le bouton rend ce geste trouvable, et le compte rendu dit
 * « enrichis » plutôt qu'« importés ».
 */
export async function enrichMatchFromFile() {
    if (!get(databasePathStore)) {
        setStatusBarMessage(tMsg('status.noDatabaseOpened'));
        return;
    }
    let files;
    try {
        files = await OpenPositionFilesDialog();
    } catch (error) {
        logger.error('could not choose a file to enrich from:', error);
        return;
    }
    if (!files || files.length === 0) return;
    await importMultipleFiles(files);
}
