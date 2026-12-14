import { vi } from 'vitest';

/**
 * The six modules importService reaches, as spies: every importService test mocks them alike.
 * A file passes the spies it drives or gives a behaviour of its own; the others are inert.
 *
 * @param {Record<string, any>} own
 */
export function importServiceMocks(own = {}) {
    /** @param {string} name @param {(...args: any[]) => any} [impl] */
    const fn = (name, impl) => own[name] ?? vi.fn(impl);
    return {
        app: {
            OpenImportDatabaseDialog: fn('OpenImportDatabaseDialog'),
            OpenPositionFilesDialog: fn('OpenPositionFilesDialog'),
            OpenPositionFolderDialog: fn('OpenPositionFolderDialog'),
            CollectImportableFiles: fn('CollectImportableFiles'),
            ReadFileContent: fn('ReadFileContent'),
            ShowAlert: fn('ShowAlert'),
            ShowQuestionDialog: fn('ShowQuestionDialog'),
            IsDirectory: fn('IsDirectory'),
            ImportFiles: fn('ImportFiles'),
            QueueGammonNetBatch: fn('QueueGammonNetBatch'),
            QueueGammonNetBatchIn: fn('QueueGammonNetBatchIn'),
            CancelLibraryImport: fn('CancelLibraryImport'),
            StartPaperArchiveImport: fn('StartPaperArchiveImport'),
            OpenPaperArchiveDialog: fn('OpenPaperArchiveDialog'),
            SaveBoardImageDialog: fn('SaveBoardImageDialog'),
            OpenLocalPage: fn('OpenLocalPage'),
            SaveBoardSVG: fn('SaveBoardSVG'),
            IsBlunderDBArchive: fn('IsBlunderDBArchive')
        },
        config: {
            GetGammonNetAutoAnalyze: fn('GetGammonNetAutoAnalyze', async () => false),
            GetGammonNetAnalysisPly: fn('GetGammonNetAnalysisPly'),
            GetGammonNetPruneK: fn('GetGammonNetPruneK'),
            SaveLanguage: fn('SaveLanguage'),
            GetPasteOrientation: fn('GetPasteOrientation', async () => 'source'),
            SavePasteOrientation: fn('SavePasteOrientation', async () => {})
        },
        database: {
            SaveIndividualPosition: fn('SaveIndividualPosition'),
            SourceMoverSide: fn('SourceMoverSide', async () => ''),
            SetSourceMoverSide: fn('SetSourceMoverSide', async () => {}),
            SaveAnalysis: fn('SaveAnalysis'),
            LoadComment: fn('LoadComment'),
            SaveComment: fn('SaveComment'),
            AnalyzeImportDatabase: fn('AnalyzeImportDatabase'),
            AnalyzeMergeFile: fn('AnalyzeMergeFile'),
            CommitImportDatabase: fn('CommitImportDatabase'),
            MergeFileWithout: fn('MergeFileWithout'),
            IsProtectedCopyPath: fn('IsProtectedCopyPath', async () => false),
            CancelImport: fn('CancelImport'),
            ImportXGMatch: fn('ImportXGMatch'),
            ImportGnuBGMatch: fn('ImportGnuBGMatch'),
            ImportGnuBGMatchFromText: fn('ImportGnuBGMatchFromText'),
            ImportBGFMatch: fn('ImportBGFMatch'),
            ImportBGFPosition: fn('ImportBGFPosition'),
            ImportBGFPositionFromText: fn('ImportBGFPositionFromText'),
            ImportXGPPosition: fn('ImportXGPPosition'),
            ParsePositionText: fn('ParsePositionText'),
            BeginImportBatch: fn('BeginImportBatch', async () => 1),
            FinishImportBatch: fn('FinishImportBatch'),
            ImportReport: fn('ImportReport', async () => null),
            ImportJournal: fn('ImportJournal'),
            RefreshSearchStatistics: fn('RefreshSearchStatistics'),
            CountPositionsWithoutAnalysis: fn('CountPositionsWithoutAnalysis', async () => 0),
            ImportOGXMMatch: fn('ImportOGXMMatch'),
            ResumeImportBatch: fn('ResumeImportBatch'),
            PendingImportFiles: fn('PendingImportFiles'),
            ImportPaperArchive: fn('ImportPaperArchive'),
            ExportPaperArchive: fn('ExportPaperArchive')
        },
        runtime: {
            ClipboardGetText: fn('ClipboardGetText'),
            EventsOn: fn('EventsOn', () => () => {})
        },
        databaseService: {
            setStatusBarMessage: fn('setStatusBarMessage'),
            openDatabaseByPath: fn('openDatabaseByPath'),
            askProtectedCopyPassword: fn('askProtectedCopyPassword'),
            isProtectedCopyPasswordError: fn('isProtectedCopyPasswordError', (error) => String(error).includes('wrong passphrase'))
        },
        positionService: {
            loadAllPositions: fn('loadAllPositions')
        }
    };
}
