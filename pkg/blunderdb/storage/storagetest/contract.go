// Package storagetest provides a backend-agnostic contract test suite for
// implementations of storage.Storage. Each backend runs the same suite
// against a fresh instance:
//
//	func TestContract_SQLite(t *testing.T) {
//	    storagetest.RunContractTests(t, func() storage.Storage {
//	        s, _ := sqlite.Open(context.Background(), ":memory:", nil)
//	        return s
//	    })
//	}
//
// It lives in non-_test.go files so the backend packages' tests can import it.
//
// This file holds the case table and shared fixtures; each family's cases live
// in its contract_<family>.go. A new case is registered here and written in
// its family's file.
package storagetest

import (
	"context"
	"testing"
	"time"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// RunContractTests exercises a storage.Storage implementation. factory must
// return a fresh, empty, migrated Storage on every call.
func RunContractTests(t *testing.T, factory func() storage.Storage) {
	t.Helper()
	RunContractTestsOnly(t, factory, nil)
}

// RunContractTestsOnly runs the cases keep accepts (all of them when keep is
// nil) and skips the rest by name. It serves a backend that implements part
// of the contract by design — storage/remote answers the methods /v1 has no
// route for with a typed refusal — and must still be held to every case its
// families can pass.
func RunContractTestsOnly(t *testing.T, factory func() storage.Storage, keep func(name string) bool) {
	t.Helper()

	cases := []contractCase{
		{"Position/Save+Load", testPositionSaveLoad},
		{"Position/DedupByZobrist", testPositionDedup},
		{"Position/SaveCreatedReportsTheInsert", testPositionSaveCreated},
		{"Position/SaveManyEqualsSaveCreated", testPositionSaveManyEqualsSaveCreated},
		{"Position/RaiseFlagReportsTheRaise", testPositionRaiseFlag},
		{"Position/SaveCreatedConcurrentOneWinner", testPositionSaveCreatedConcurrent},
		{"Position/HoldForDeleteThenDelete", testPositionHoldForDelete},
		{"Position/UpdatePreservesId", testPositionUpdatePreservesID},
		{"Position/UpdateRefusesDuplicate", testPositionUpdateRefusesDuplicate},
		{"Position/ProvenanceIsSticky", testPositionProvenanceSticky},
		{"Position/ListIDsAndLoadByIDs", testPositionListIDsAndLoadByIDs},
		{"Position/CountAndIndexOf", testPositionCountAndIndexOf},
		{"Position/RepairCrawfordSentinel", testRepairCrawfordSentinel},
		{"Position/RepairCrawfordMergeCarriesDependents", testRepairCrawfordMergeCarriesDependents},
		{"Position/RepairCrawfordSentinelFromPastedXGID", testRepairCrawfordSentinelFromPastedXGID},
		{"Position/RepairCrawfordSentinelOnePointMatch", testRepairCrawfordSentinelOnePointMatch},
		{"Analysis/RepairXGCubeSides", testRepairXGCubeSides},
		{"Analysis/RepairXGCheckerSides", testRepairXGCheckerSides},
		{"Analysis/SaveAndCompress", testAnalysisSaveAndCompress},
		{"Analysis/SaveIsAnUpsert", testAnalysisSaveIsAnUpsert},
		{"Analysis/SaveManyEqualsSave", testAnalysisSaveManyEqualsSave},
		{"Analysis/WithEngineSkipsOtherEngines", testAnalysisWithEngineSkipsOtherEngines},
		{"Analysis/WithoutAnalysisIDsInMatch", testWithoutAnalysisIDsInMatch},
		{"Stats/AnalysisEngines", testStatsAnalysisEngines},
		{"Stats/MatchTextValues", testStatsMatchTextValues},
		{"Analysis/MergeSkipsAnIdenticalResult", testAnalysisMergeSkipsAnIdenticalResult},
		{"Analysis/KeepsCheckerSources", testAnalysisKeepsCheckerSources},
		{"Analysis/CheckerSourcesScoreWithinReference", testCheckerSourcesScoreWithinReference},
		{"Analysis/CheckerSourcesRaiseFloorOnMerge", testCheckerSourcesRaiseFloorOnMerge},
		{"Analysis/CheckerSourcesRaiseFloorOnSaveMany", testCheckerSourcesRaiseFloorOnSaveMany},
		{"Analysis/MergeTakesPlayedFromTheCaller", testAnalysisMergeTakesPlayedFromTheCaller},
		{"Analysis/RolloutIsASecondAnalysis", testRolloutIsASecondAnalysis},
		{"Analysis/RolloutAloneFeedsTheSearch", testRolloutAloneFeedsTheSearch},
		{"Analysis/FormerRolloutIsKeptAndNotPlayedOn", testFormerRolloutIsKeptAndNotPlayedOn},
		{"Analysis/GammonNetVerdictKeepsTheRow", testGammonNetVerdictKeepsTheRow},
		{"Analysis/VerdictBesideAnotherSource", testVerdictBesideAnotherSource},
		{"Analysis/ErrorOfAPlayIsTheFirstWrites", testErrorOfAPlayIsTheFirstWrites},
		{"Analysis/VerdictOnMixedEngines", testVerdictOnMixedEngines},
		{"Analysis/RetiredEngine", testRetiredEngine},
		{"Analysis/RepairCrawfordMergeKeepsRollouts", testRepairCrawfordMergeKeepsRollouts},
		{"Analysis/ConcurrentRolloutsAllKept", testConcurrentRolloutsAllKept},
		{"Analysis/ImportMergeAndRolloutsAllKept", testImportMergeAndRolloutsAllKept},
		{"Analysis/DBImportAndRolloutsAllKept", testDBImportAndRolloutsAllKept},
		{"Import/DBCapped", testDBImportCapped},
		{"Import/DBCappedLosesQueryTarget", testDBImportCappedLosesQueryTarget},
		{"Import/DBCancelLeavesNothing", testDBImportCancelLeavesNothing},
		{"Import/DBAnalyzeWritesNothing", testDBAnalyzeWritesNothing},
		{"Analysis/JSONImportAndRolloutsAllKept", testJSONImportAndRolloutsAllKept},
		{"Analysis/RepairCrawfordAndRolloutsAllKept", testRepairCrawfordAndRolloutsAllKept},
		{"Match/CreateGameMoveCascade", testMatchCreateGameMove},
		{"Match/DeleteCascade", testMatchDeleteCascade},
		{"Match/DeleteCascadeAnalyses", testMatchDeleteCascadeAnalyses},
		{"Match/DeleteCascadeRetention", testMatchDeleteCascadeRetention},
		{"Match/DeleteGamesKeepsTheMatch", testMatchDeleteGamesKeepsTheMatch},
		{"Match/ReplaceHeader", testMatchReplaceHeader},
		{"Match/ListSortByPR", testMatchListSortByPR},
		{"Match/ReplaceHeaderUnknownID", testMatchReplaceHeaderUnknownID},
		{"Match/FindByHash", testMatchFindByHash},
		{"Match/DiceSequences", testMatchDiceSequences},
		{"Match/MatchesByPosition", testMatchesByPosition},
		{"Match/SourceMetadata", testMatchSourceMetadata},
		{"Match/ListPlayerAliases", testMatchListPlayerAliases},
		{"Match/SwapKeepsPositions", testMatchSwapKeepsPositions},
		{"Match/MainPlayerBulkSwapLosesNothing", testMainPlayerBulkSwapLosesNothing},
		{"Match/MainPlayerFirstAtImport", testMainPlayerFirstAtImport},
		{"Match/MainPlayerMergeReopensPlan", testMainPlayerMergeReopensPlan},
		{"Match/MainPlayerConcurrentDesignations", testMainPlayerConcurrentDesignations},
		{"Match/RepairFromSource", testMatchRepairFromSource},
		{"Match/RepairKeepsDeeperAnalysis", testMatchRepairKeepsDeeperAnalysis},
		{"Match/RepairSeatsUnclear", testMatchRepairSeatsUnclear},
		{"Match/RepairKeepsCommentsOfAHeldPosition", testMatchRepairKeepsCommentsOfAHeldPosition},
		{"Match/ReanchorAnsweredDoubles", testMatchReanchorAnsweredDoubles},
		{"Match/ListFilterSortPaginate", testMatchListFilterSortPaginate},
		{"Match/ZeroDateSortsByImportDate", testMatchZeroDateSortsByImportDate},
		{"Tournament/AddRemoveMatch", testTournamentAddRemoveMatch},
		{"Tournament/CRUD", testTournamentCRUD},
		{"Tournament/MatchMembership", testTournamentMatchMembership},
		{"Tournament/SetMatchByName", testTournamentSetMatchByName},
		{"Match/Update", testMatchUpdate},
		{"Match/MovesByMatch", testMatchMovesByMatch},
		{"Tournament/EffectiveDate", testTournamentEffectiveDate},
		{"Tournament/Origin", testTournamentOrigin},
		{"Tournament/FinishedTranscriptionIsFiled", testTournamentFinishedTranscriptionIsFiled},
		{"Collection/MoveBetweenCollections", testCollectionMoveBetween},
		{"Collection/CopyPosition", testCollectionCopyPosition},
		{"Collection/CopyWhole", testCollectionCopyWhole},
		{"Collection/CopyWholeRefused", testCollectionCopyRefused},
		{"Collection/CopyWholeAtomic", testCollectionCopyAtomic},
		{"Collection/UnknownIDIsNotFound", testCollectionUnknownID},
		{"Collection/ReorderPositions", testCollectionReorderPositions},
		{"Collection/ReorderLoadedPrefix", testCollectionReorderLoadedPrefix},
		{"Collection/RenameAndDelete", testCollectionRenameAndDelete},
		{"Collection/PositionIndexMap", testCollectionPositionIndexMap},
		{"Collection/Members", testCollectionMembers},
		{"Collection/Coverage", testCollectionCoverage},
		{"Collection/IDWindows", testCollectionIDWindows},
		{"List/PagingIsAWindow", testListPaging},
		{"Analysis/WithoutAnalysisIsTheGapRule", testWithoutAnalysis},
		{"Analysis/WithoutAnalysisCountsEmptyRows", testWithoutAnalysisEmptyRow},
		{"Analysis/CountPositionsWithAnalysisRow", testCountPositionsWithAnalysisRow},
		{"Comment/CRUD", testCommentCRUD},
		{"Drawing/Position", testPositionDrawings},
		{"SourceView/Position", testPositionSourceViews},
		{"MoveVerification/Match", testMoveVerifications},
		{"ListFields/Page", testPositionListFields},
		{"Match/Result", testMatchResult},
		{"Match/ResultRaisesFloorOnSave", testMatchResultRaisesFloorOnSave},
		{"Match/ResultRaisesFloorOnReplaceHeader", testMatchResultRaisesFloorOnReplaceHeader},
		{"Match/ResultRaisesFloorOnReinstate", testMatchResultRaisesFloorOnReinstate},
		{"Match/ResultFloorAfterSources", testMatchResultFloorAfterSources},
		{"Match/ResultFloorBeforeSources", testMatchResultFloorBeforeSources},
		{"Derivation/Position", testPositionDerivations},
		{"Derivation/RingRace", testPositionDerivationsRingRace},
		{"Comment/Get", testCommentGet},
		{"Comment/Upsert", testCommentUpsert},
		{"Comment/SearchAcrossPositions", testCommentSearchAcrossPositions},
		{"Comment/PositionDeleteCascades", testCommentPositionDeleteCascades},
		{"Anki/ReviewUpdatesScheduling", testAnkiReviewUpdatesScheduling},
		{"Anki/ReviewLogAgreesWithCard", testAnkiReviewLogAgreesWithCard},
		{"Anki/UndoReviewRestoresState", testAnkiUndoReviewRestoresState},
		{"Anki/ResetForgetsUndo", testAnkiResetForgetsUndo},
		{"Anki/DeckCardsListsTheDeck", testAnkiDeckCardsListsTheDeck},
		{"Anki/RandomCardIgnoresSchedule", testAnkiRandomCardIgnoresSchedule},
		{"Anki/DeckIDWindows", testAnkiDeckIDWindows},
		{"Anki/DefaultsResolve", testAnkiDefaultsResolve},
		{"Anki/NewPerDay", testAnkiNewPerDay},
		{"Anki/FilteredWindowsMatchCounters", testAnkiFilteredWindowsMatchCounters},
		{"Anki/DrawOrderInterleavesTies", testAnkiDrawOrderInterleavesTies},
		{"Anki/DeckCRUD", testAnkiDeckCRUD},
		{"Anki/SyncFromCollection", testAnkiSyncFromCollection},
		{"Anki/SyncMissingDeck", testAnkiSyncMissingDeck},
		{"Anki/ReviewMissingCard", testAnkiReviewMissingCard},
		{"Anki/Retention", testAnkiRetention},
		{"Anki/NewDeckMaximumInterval", testAnkiNewDeckMaximumInterval},
		{"Anki/SuspendBuryRemove", testAnkiSuspendBuryRemove},
		{"Anki/Forecast", testAnkiForecast},
		{"Anki/ReviewLog", testAnkiReviewLog},
		{"Filter/SaveAndList", testFilterSaveAndList},
		{"Filter/Pins", testFilterPins},
		{"History/SaveLoadClear", testCommandHistory},
		{"SearchHistory/SaveListDelete", testSearchHistory},
		{"Scope/HistoryAndFilterIsolation", testScopeIsolation},
		{"Metadata/Counts", testMetadataCounts},
		{"Metadata/EstimatedCounts", testMetadataEstimatedCounts},
		{"Metadata/StoredBytes", testMetadataStoredBytes},
		{"Metadata/ReaderFloorStampedAndReserved", testMetadataReaderFloor},
		{"Training/SaveAndRead", testTrainingSaveAndRead},
		{"Training/NumberStatsCountByType", testTrainingNumberStatsCountByType},
		{"Training/DeviationStaysOutOfTheMean", testTrainingDeviationStaysOutOfTheMeanWhenAbsent},
		{"Training/MissedPositions", testTrainingMissedPositions},
		{"Training/DecisionErrors", testTrainingDecisionErrors},
		{"Comment/AuthorFromContext", testCommentAuthorFromContext},
		{"Session/SaveLoadEmpty", testSessionSaveLoad},
		{"Session/MultiScopeIsolation", testSessionMultiScope},
		{"Match/CreateMovesEqualsCreateMove", testCreateMovesEqualsCreateMove},
		{"Match/CreateGamesEqualsCreateGame", testCreateGamesEqualsCreateGame},
		{"Match/MoveLuckRoundTrip", testMoveLuckRoundTrip},
		{"Match/MovePositionsOrderAndPlayers", testMovePositionsOrderAndPlayers},
		{"Match/MoveDecisionTimeRoundTrip", testMoveDecisionTimeRoundTrip},
		{"Match/VideoRoundTrip", testMatchVideoRoundTrip},
		{"Match/VideoWhole", testMatchVideoWhole},
		{"Match/VideoJournal", testMatchVideoJournal},
		{"Stats/AggregateCounts", testStatsAggregateCounts},
		{"Stats/CubeDirections", testStatsCubeDirections},
		{"Stats/DegenerateCubeLabelNotCounted", testStatsDegenerateCubeLabelNotCounted},
		{"Stats/Breakdowns", testStatsBreakdowns},
		{"Stats/BreakdownPositions", testStatsBreakdownPositions},
		{"Stats/RecurringErrors", testStatsRecurringErrors},
		{"Stats/StudyPlan", testStatsStudyPlan},
		{"Stats/Categories", testStatsCategories},
		{"Stats/CategoriesState", testStatsCategoriesState},
		{"Stats/SuggestReferences", testStatsSuggestReferences},
		{"Stats/StudyEffect", testStatsStudyEffect},
		{"Stats/DirectionalBiases", testStatsDirectionalBiases},
		{"Stats/CountSelectionsUnderFilters", testStatsCountSelectionsUnderFilters},
		{"Stats/DirectionalBiasesPerMatch", testStatsDirectionalBiasesPerMatch},
		{"Stats/DirectionalBiasesScores", testStatsDirectionalBiasesScores},
		{"Stats/PlayerContrast", testStatsPlayerContrast},
		{"Stats/PlayerContrastUnpricedCube", testStatsPlayerContrastUnpricedCube},
		{"Stats/TrainingAndStudy", testTrainingStatsAndStudy},
		{"Analyses/RepairDenormalisedColumns", testRepairDenormalisedColumns},
		{"Analyses/PlayedActionsComeFromTheMatch", testAnalysisTakesPlayedActionsFromTheMatch},
		{"Comments/TagVocabulary", testTagVocabulary},
		{"Stats/MatchDetail", testStatsMatchDetail},
		{"Stats/BadgesFollowWrites", testStatsBadgesFollowWrites},
		{"Stats/MatchStatsOracle", testMatchStatsOracle},
		{"Stats/HeadToHeadWindowsRanking", testHeadToHeadWindowsRanking},
		{"Stats/CountDrilldowns", testStatsCountDrilldowns},
		{"Stats/MatchMoveGrades", testStatsMatchMoveGrades},
		{"Matches/MovesBestPlay", testMatchMovesBestPlay},
		{"Stats/MatchDecisionLosses", testStatsMatchDecisionLosses},
		{"Stats/MatchDecisionLossesCube", testStatsMatchDecisionLossesCube},
		{"Stats/MatchWinTrace", testStatsMatchWinTrace},
		{"Stats/MatchWinTraceCube", testStatsMatchWinTraceCube},
		{"Stats/TournamentReview", testStatsTournamentReview},
		{"Stats/TournamentReferenceIsMainPlayer", testStatsTournamentReferenceIsMainPlayer},
		{"Stats/PlayedDecisionPerMatch", testStatsPlayedDecisionPerMatch},
		{"Stats/ProgressionDates", testStatsProgressionDates},
		{"Stats/PlayedDecisionFollowsPositionEdit", testStatsPlayedDecisionFollowsPositionEdit},
		{"Stats/MatchTimeSummary", testStatsMatchTimeSummary},
		{"Stats/TimeErrors", testStatsTimeErrors},
		{"Stats/TimeErrorsScoredByAnalysis", testStatsTimeErrorsScoredByAnalysis},
		{"Stats/SnowieDenominatorCountsBothPlayers", testStatsSnowieDenominator},
		{"Stats/PlayerTable", testStatsPlayerTable},
		{"Stats/PositionIDsByMatch", testStatsPositionIDsByMatch},
		{"Stats/PositionIDsByTournament", testStatsPositionIDsByTournament},
		{"Errors/DanglingReferenceIsNotFound", testDanglingReferenceIsNotFound},
		{"Errors/MergePlayersRejectsEmptyAsInvalid", testMergePlayersRejectsEmptyAsInvalid},
		{"Analysis/LoadManyDecodesBatch", testAnalysisLoadMany},
		{"Comment/ByPositionsGroupsOldestFirst", testCommentByPositions},
		{"Match/MovesByPositions", testMovesByPositions},
		{"Match/MatchIDsReachedBy", testMatchIDsReachedBy},
		{"Match/MoveAnalysisRoundTrip", testMoveAnalysisRoundTrip},
		{"Match/HashesReadBack", testMatchHashesReadBack},
		{"Aliases/StayFlat", testAliasesStayFlat},
		{"Aliases/ReadAsOnePerson", testAliasesReadAsOnePerson},
		{"Trash/PutListDiscard", testTrashPutListDiscard},
		{"Trash/PurgeByAge", testTrashPurgeByAge},
		{"ImportBatch/Lifecycle", testImportBatchLifecycle},
		{"ImportBatch/Journal", testImportBatchJournal},
		{"ImportBatch/ReportIsMeasuredNotStored", testImportBatchReportIsMeasured},
		{"ImportBatch/ReportIsAboutOneImport", testImportBatchReportIgnoresOtherBatches},
		{"ImportBatch/StudyQueue", testImportStudyQueue},
		{"ImportBatch/StudyBacklog", testStudyBacklog},
		{"Positions/SimilarCountsPlays", testSimilarCountsPlays},
		{"Positions/SimilarCeilingNeverWidens", testSimilarCeilingNeverWidens},
		{"Positions/SimilarSpansTheTargetsMatches", testSimilarSpansTheTargetsMatches},
		{"Positions/SimilarRefusesAnUnservedOrder", testSimilarRefusesAnUnservedOrder},
		{"Positions/SimilarRanksAgainstADrawnBoard", testSimilarRanksAgainstADrawnBoard},
		{"Positions/SimilarOnlyRanks", testSimilarOnlyRanks},
		{"Anki/CubePairsAreChained", testAnkiCubePairsAreChained},
		{"Anki/ScoreDeckHoldsScores", testAnkiScoreDeckHoldsScores},
		{"Collection/FilterQueryRoundTrips", testCollectionFilterQuery},
		{"Collection/EvaluateUnderCeiling", testCollectionEvaluateUnderCeiling},
		{"Collection/LivingProvenance", testCollectionLivingProvenance},
		{"Collection/UnreadableQueryRefused", testCollectionUnreadableQueryRefused},
		{"Anki/DeckFedByLivingCollection", testAnkiDeckFedByLivingCollection},
		{"LibrarySettings/DefaultsWhenNeverSet", testLibrarySettingsDefaults},
		{"LibrarySettings/RoundTrip", testLibrarySettingsRoundTrip},
		{"LibrarySettings/RejectsInvertedNesting", testLibrarySettingsRejectsInverted},
		{"LibrarySettings/MaintenanceLogRoundTrip", testMaintenanceLogRoundTrip},
		{"Pile/Lifecycle", testPileLifecycle},
		{"Pile/BringsDraft", testPileBringsDraft},
		{"LibrarySettings/BlunderCountPromisesTheSearch", testBlunderCountPromisesTheSearch},
		{"Rencontre/Lifecycle", testRencontreLifecycle},
		{"Rencontre/TrashRestores", testRencontreTrashRestores},
		{"Trash/MatchRestores", testTrashMatchRestores},
		{"Trash/PositionKeepsMarks", testTrashPositionKeepsMarks},
		{"Trash/KeepsUUIDs", testTrashKeepsUUIDs},
		{"Trash/FormerAnalysis", testTrashFormerAnalysis},
		{"Trash/FormerAnalysisKeepsItsErrors", testFormerAnalysisKeepsItsErrors},
		{"Ingest/JSONFormerAnalysis", testJSONFormerAnalysis},
		{"ChangeJournal", testChangeJournal},
		{"ChangeJournal/TrashMatch", testChangeJournalTrashMatch},
		{"ChangeJournal/Reanalysis", testChangeJournalReanalysis},
		{"ChangeJournal/PurgeEndsTrash", testChangeJournalPurgeEndsTrash},
		{"Trash/MatchDirectionSlot", testTrashMatchDirectionSlot},
		{"Trash/MatchSlotGone", testTrashMatchSlotGone},
		{"Trash/MatchPositionBackElsewhere", testTrashMatchPositionBackElsewhere},
		{"Position/Reinstate", testPositionReinstate},
		{"Lesson/Lifecycle", testLessonLifecycle},
		{"Lesson/Progress", testLessonProgress},
		{"MatchEquityTable/Lifecycle", testMETLifecycle},
		{"MatchEquityTable/DifferentLeftOut", testMETDifferentLeftOut},
		{"MatchEquityTable/MixedMatchLeavesThePlayersTable", testMETMixedMatchLeavesThePlayersTable},
		{"MatchStats/SharedPositionsCountOnce", testMatchStatsSharedPositions},
		{"MatchStats/ImportLeavesNoMatchToFill", testMatchStatsImportLeavesNoMatchToFill},
		{"Matches/LastVisitedFollowsTheVisit", testMatchLastVisitedFollowsTheVisit},
		{"Matches/LastVisitedFallbackIsTheListHead", testMatchLastVisitedFallbackIsTheListHead},
		{"Matches/LibraryMoves", testMatchLibraryMoves},
		{"Stats/OpponentFilter", testStatsOpponentFilter},
		{"Positions/SetIndividuallyImported", testPositionSetIndividuallyImported},
		{"Stats/RollingOrderAcrossGames", testStatsRollingOrderAcrossGames},
		{"MatchStats/PositionUpdateInvalidates", testMatchStatsPositionUpdateInvalidates},
		{"MatchStats/BestCubeActionInvalidates", testMatchStatsBestCubeActionInvalidates},
		{"MatchStats/METClearedInvalidates", testMatchStatsMETClearedInvalidates},
		{"MatchEquityTable/DroppedOnReplacement", testMETDroppedOnReplacement},
	}
	cases = append(cases, lateContractCases()...)
	cases = append(cases, searchContractCases()...)

	for _, tc := range cases {
		runContractCase(t, tc.name, tc.fn, factory, keep)
	}
}

func runContractCase(t *testing.T, name string, fn func(*testing.T, storage.Storage), factory func() storage.Storage, keep func(string) bool) {
	t.Run(name, func(t *testing.T) {
		if fn == nil {
			t.Skip("contract case pending storage implementation (P2 PRs 3-6)")
		}
		if keep != nil && !keep(name) {
			t.Skip("outside this backend's coverage")
		}
		s := factory()
		defer s.Close()
		fn(t, s)
	})
}

// checkerPos returns a fresh starting position flagged as a checker decision.
func checkerPos() domain.Position {
	p := domain.InitializePosition()
	p.DecisionType = domain.CheckerAction
	return p
}

// cubePos returns a cube-decision position with a board distinct from
// checkerPos so it hashes (and therefore stores) as its own row.
func cubePos() domain.Position {
	p := domain.InitializePosition()
	p.DecisionType = domain.CubeAction
	p.Board.Points[1] = domain.Point{Checkers: 1, Color: domain.White}
	p.Board.Points[3] = domain.Point{Checkers: 1, Color: domain.White}
	return p
}

// provenancePos returns a position unique to n up to 63 (the score is part of a
// position's identity, but the hash clamps it there: every n above 63 is the
// same row).
func provenancePos(n int) domain.Position {
	p := domain.InitializePosition()
	p.DecisionType = domain.CheckerAction
	p.Score = [2]int{n, 0}
	return p
}

// statsDecisionPos returns a position unique to slot via its dice rather than
// its score: the stats fixtures need a realistic score so the MWC-loss
// computation hits no edge case.
func statsDecisionPos(t *testing.T, slot int) domain.Position {
	t.Helper()
	if slot < 0 || slot >= len(statsDicePairs) {
		t.Fatalf("statsDecisionPos: slot %d out of range (only %d fixture decisions supported)", slot, len(statsDicePairs))
	}
	p := domain.InitializePosition()
	p.DecisionType = domain.CheckerAction
	p.Score = [2]int{4, 4}
	d := statsDicePairs[slot]
	p.Dice = [2]int{d[0], d[1]}
	return p
}

// statsFixtureMatch saves a match with one non-forced, counted checker
// decision per player. slotBase and slotBase+1 pick each decision's dice (see
// statsDecisionPos), so callers passing disjoint slot ranges can build
// several fixtures in the same storage instance without their positions
// colliding. Each decision carries an analysis with two candidate moves and a
// known equity error on the one actually played, which is what
// statsCountedExpr/MatchDetail need to treat it as real data instead of an
// empty aggregate. It returns the match id and the two decisions' position
// ids (index 0 = player 1, index 1 = player 2).
func statsFixtureMatch(t *testing.T, s storage.Storage, slotBase int, p1, p2 string) (matchID int64, posIDs [2]int64) {
	t.Helper()
	return statsFixtureMatchInBatch(t, s, slotBase, p1, p2, 0)
}

// statsFixtureMatchInBatch is statsFixtureMatch with the match stamped as
// having come in with a given import batch. Zero means no batch, which
// is what a match written outside an import carries.
func statsFixtureMatchInBatch(t *testing.T, s storage.Storage, slotBase int, p1, p2 string, batchID int64) (matchID int64, posIDs [2]int64) {
	t.Helper()
	return statsFixtureMatchOn(t, s, slotBase, p1, p2, batchID, time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC))
}

// statsFixtureMatchOn is statsFixtureMatchInBatch played at a given instant.
func statsFixtureMatchOn(t *testing.T, s storage.Storage, slotBase int, p1, p2 string, batchID int64, at time.Time) (matchID int64, posIDs [2]int64) {
	t.Helper()
	return statsFixtureMatchBy(t, s, slotBase, p1, p2, batchID, at, "")
}

// statsFixtureMatchBy is statsFixtureMatchOn with its analyses signed by an
// engine, so a provenance filter can select them.
func statsFixtureMatchBy(t *testing.T, s storage.Storage, slotBase int, p1, p2 string, batchID int64, at time.Time, engine string) (matchID int64, posIDs [2]int64) {
	t.Helper()
	ctx := context.Background()

	m := domain.Match{Player1Name: p1, Player2Name: p2, MatchLength: 7,
		MatchDate:     at,
		ImportBatchID: batchID}
	matchID, err := s.Matches().Save(ctx, "", &m)
	if err != nil {
		t.Fatalf("Save match: %v", err)
	}
	g := domain.Game{MatchID: matchID, GameNumber: 1, Winner: 1, PointsWon: 1}
	gameID, err := s.Matches().CreateGame(ctx, "", &g)
	if err != nil {
		t.Fatalf("CreateGame: %v", err)
	}

	mkDecision := func(slot int, player int32) int64 {
		pos := statsDecisionPos(t, slot)
		posID, err := s.Positions().Save(ctx, "", &pos)
		if err != nil {
			t.Fatalf("Save position (slot %d): %v", slot, err)
		}
		mv := domain.Move{GameID: gameID, MoveNumber: int32(slot), MoveType: "checker",
			PositionID: posID, Player: player, CheckerMove: "13/11 24/23"}
		if _, err := s.Matches().CreateMove(ctx, "", &mv); err != nil {
			t.Fatalf("CreateMove (slot %d): %v", slot, err)
		}
		equityError := 0.05
		a := domain.PositionAnalysis{
			PlayedMoves: []string{"13/11 24/23"},
			CheckerAnalysis: &domain.CheckerAnalysis{Moves: []domain.CheckerMove{
				{Move: "8/6 6/4", Equity: 0.50, AnalysisEngine: engine},
				{Move: "13/11 24/23", Equity: 0.45, EquityError: &equityError, AnalysisEngine: engine},
			}},
		}
		if err := s.Analyses().Save(ctx, "", posID, &a); err != nil {
			t.Fatalf("Save analysis (slot %d): %v", slot, err)
		}
		return posID
	}

	posIDs[0] = mkDecision(slotBase, 1)
	posIDs[1] = mkDecision(slotBase+1, -1)
	return matchID, posIDs
}

type contractCase struct {
	name string
	fn   func(t *testing.T, s storage.Storage)
}

func lateContractCases() []contractCase {
	return []contractCase{
		{"MatchEquityTable/TravelsWithImport", testMETTravelsWithImport},
		{"MatchEquityTable/TravelsWithExport", testMETTravelsWithExport},
		{"Export/PlanMatchesReport", testExportPlanMatchesReport},
		{"Export/CarriesDirection", testExportCarriesDirection},
		{"Export/CarriesRencontre", testExportCarriesRencontre},
		{"Import/ReadsDirectionBack", testImportReadsDirectionBack},
		{"Import/MergesFiltersFromAFile", testMergeFiltersFromAFile},
		{"Comment/SignatureRoundTrip", testCommentSignatureRoundTrip},
		{"Comment/SignatureJSON", testCommentSignatureJSON},
		{"Comment/SignatureCarried", testCommentSignatureCarried},
		{"Import/SameNamedDirections", testImportSameNamedDirections},
		{"MatchEquityTable/TravelsWithNDJSON", testMETTravelsWithNDJSON},
		{"MatchEquityTable/KeptByTrash", testMETKeptByTrash},
		{"ActionLabel/ReadBackVerbatim", testActionLabelsReadBackVerbatim},
		{"ActionLabel/SelectsByBestCubeAction", testActionLabelSelectsByBestCubeAction},
		{"Repair/LabelsTooGood", testRepairLabelsTooGood},
		{"Analysis/ReencodeSkipsBinary", testReencodeSkipsBinary},
		{"Rencontre/TableSettings", testTableSettingsRencontre},
		{"Rencontre/TournamentTableSettings", testTableSettingsTournament},
		{"Rencontre/EventRooms", testEventRooms},
		{"Direction/Record", testDirectionRecord},
		{"Direction/LogIsAppendOnly", testDirectionLogIsAppendOnly},
		{"Direction/Delete", testDirectionDelete},
		{"Direction/DeleteFreesSlots", testDirectionDeleteFreesSlots},
		{"Direction/Slots", testDirectionSlots},
		{"Direction/Pairs", testDirectionPairs},
		{"Direction/SlotScore", testDirectionSlotScore},
		{"Direction/DeleteDropsPairs", testDirectionDeleteDropsPairs},
		{"Direction/TxRollback", testDirectionTxRollback},
		{"Direction/BindsToThePackageStore", testDirectionBindsToThePackageStore},

		{"Transcription/CRUD", testTranscriptionCRUD},
		{"KeptDates/TournamentDraftAlias", testKeptDates},
		{"Transcription/ListNewestFirst", testTranscriptionListNewestFirst},
		{"Transcription/MatchLinkSurvivesTheMatch", testTranscriptionMatchLink},
		{"Transcription/DeleteInTxRollsBack", testTranscriptionDeleteInTx},
		{"Transcription/Revision", testTranscriptionRevision},
		{"Transcription/Annotations", testTranscriptionAnnotations},
		{"Duel/Draft", testDuelDraft},
		{"Duel/BegunWithGammonNet", testDuelBegunWithGammonNet},
		{"Duel/MatchOrigin", testMatchOrigin},
		{"Tx/RollbackUndoes", testTxRollbackUndoes},
		{"Tx/CommitPersists", testTxCommitPersists},
	}
}

func searchContractCases() []contractCase {
	return []contractCase{
		{"Search/FilterByIndividuallyImported", testSearchFilterByIndividuallyImported},
		{"Search/FilterByCommentPresence", testSearchFilterByCommentPresence},
		{"Search/FilterByFlagged", testSearchFilterByFlagged},
		{"Search/CountUpTo", testSearchCountUpTo},
		{"Search/FilterPastTheColumn", testSearchFilterPastTheColumn},
		{"Search/NoContactFilter", testSearchNoContactFilter},
		{"Search/WindowsCutTheFullResult", testSearchWindowsCutTheFullResult},
		{"Search/ErrorSortOfCubeDecisions", testSearchErrorSortOfCubeDecisions},
		{"Search/ExcludePositionIDs", testSearchExcludePositionIDs},
		{"Search/FilterByAway", testSearchFilterByAway},
		{"Search/AwayBeyondMatchLength", testSearchAwayBeyondMatchLength},
		{"Search/AwayAcrossGames", testSearchAwayAcrossGames},
		{"Positions/EditScoreOfPlayedPosition", testEditScoreOfPlayedPosition},
		{"Search/FilterByMargin", testSearchFilterByMargin},
		{"Search/FilterByDecisionType", testSearchFilterByDecisionType},
		{"Search/FilterByCubeResponse", testSearchFilterByCubeResponse},
		{"Search/FilterByAnalysisDecodesCompressedBlob", testSearchFilterByAnalysisDecodesCompressedBlob},
		{"Search/MoveErrorFilterMaxOverPlays", testSearchMoveErrorFilterMaxOverPlays},
		{"Search/MoveErrorFilterMaxOverPlays/Common", asCommonCondition(testSearchMoveErrorFilterMaxOverPlays)},
		{"Search/MultiPlayedFollowsWrites", testMultiPlayedFollowsWrites},
		{"Search/DecisionTimeFilter", testSearchDecisionTimeFilter},
		{"Search/BlotFilters", testSearchBlotFilters},
		{"Search/DecisionTimeWithMoveError", testSearchDecisionTimeWithMoveError},
		{"Search/Pagination", testSearchPagination},
		{"Search/WindowsAgree", testSearchWindowsAgree},
		{"Search/CursorWalksTheWholeResult", testSearchCursorWalksTheWholeResult},
		{"Search/CursorSurvivesInserts", testSearchCursorSurvivesInserts},
		{"Search/CursorRefusesWhatItDoesNotKnow", testSearchCursorRefusesWhatItDoesNotKnow},
		{"Search/CursorRefusesAForgedAnchor", testSearchCursorRefusesAForgedAnchor},
		{"Search/CursorKeyComesWithItsRow", testSearchCursorKeyComesWithItsRow},
		{"Search/MoveErrorProbeKeepsTheResult", testMoveErrorProbeKeepsTheResult},
		{"Search/EncounterCountsEveryOccurrence", testSearchEncounterCountsEveryOccurrence},
		{"Search/EncounterCountsEveryOccurrence/Heavy", asHeavyCondition(testSearchEncounterCountsEveryOccurrence)},
		{"Search/MatchLevelKeepsAndExcludes", testSearchMatchLevelKeepsAndExcludes},
		{"Search/MatchLevelKeepsAndExcludes/Heavy", asHeavyCondition(testSearchMatchLevelKeepsAndExcludes)},
		{"Search/SortPipAndDate", testSearchSortPipAndDate},
		{"Search/WholeSideBoard", testSearchWholeSideBoard},
		{"Search/TagFilterIsDelimited", testTagSearchIsDelimited},
		{"Search/CommentRestrictionLosesNothing", testCommentRestrictionLosesNothing},
	}
}

// saveDecisionPos stores the starting position with the given decision type
// and returns its id; the decision type is part of the Zobrist hash, so
// distinct types yield distinct rows.
func saveDecisionPos(t *testing.T, s storage.Storage, decision int) int64 {
	t.Helper()
	p := domain.InitializePosition()
	p.DecisionType = decision
	id, err := s.Positions().Save(context.Background(), "", &p)
	if err != nil {
		t.Fatalf("Save position: %v", err)
	}
	return id
}
