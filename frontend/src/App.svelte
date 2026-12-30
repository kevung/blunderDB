<script>
    import { logger } from './utils/logger.js';
    import { onMount, onDestroy, untrack } from 'svelte';
    import { get } from 'svelte/store';
    import { fade } from 'svelte/transition';

    import { WindowGetSize } from '../wailsjs/runtime/runtime.js';
    import { isOnBoard } from './services/boardArea.js';
    import { SaveWindowDimensions, GetLastDatabasePath, SaveLastDatabasePath, GetLanguage } from '../wailsjs/go/main/Config.js';
    import { PathExists, StartupFilePath, CheckForUpdate } from '../wailsjs/go/gui/App.js';
    import { initStatsFilter } from './stores/statsStore.js';
    import { GetCheckForUpdates, GetTrainingSeedSources } from '../wailsjs/go/main/Config.js';
    import { metaStore } from './stores/metaStore.js';
    import { isNewerVersion } from './utils/semver.js';
    import { markStartup } from './utils/startupMarks.js';
    import { preloadDeferredComponents, panels } from './components/lazyComponents.js';
    import { initLanguage, t, tMsg } from './i18n';
    import { initBoardColors } from './stores/boardColorsStore';
    import { initUIScale, uiScaleStore } from './stores/uiScaleStore';
    import { initPanelPosition, effectivePositionStore, PANEL_SIDE, initPanelSize, panelWidthStore, savePanelWidth, DEFAULT_PANEL_HEIGHT, DEFAULT_PANEL_WIDTH } from './stores/panelLayoutStore';

    import { databasePathStore } from './stores/databaseStore.js';
    import { positionStore, positionsStore, emptyPosition } from './stores/positionStore.js';
    import { analysisStore, emptyAnalysis } from './stores/analysisStore.js';
    import { currentPositionIndexStore, statusBarModeStore, positionReloadTriggerStore, activeTabStore, isAnyModalOpen } from './stores/uiStore.js';
    import { transcriptionWheelStore } from './stores/transcriptionStore.js';

    import { newDatabase, openDatabase, openDatabaseByPath, exitApp, setStatusBarMessage } from './services/databaseService.js';
    import {
        showPosition,
        boardFollowsLibraryIndex,
        loadAllPositions,
        reloadAllPositions,
        loadPositionsByFilters,
        previousPosition,
        nextPosition,
        saveCurrentPosition,
        updatePosition,
        deletePosition,
        toggleAnalysisPanel,
        toggleCommentPanel,
        toggleMetadataPanel,
        toggleMatchPanel,
        toggleCollectionPanelAction,
        toggleEvalMode,
        toggleMatchMode,
        toggleStatsPanel,
        toggleTranscriptionPanel,
        toggleTournamentPanel,
        enterEditMode,
        exitEditMode,
        enterEvalMode,
        exitEvalMode,
        enterTranscribeMode,
        exitTranscribeMode,
        updateEPC,
        handleOpenCollection,
        addSearchToFilterLibrary
    } from './services/positionService.js';
    import { importPosition, handleFileDrop, importIdentifier } from './services/importService.js';
    import { mergeFromFile, exportToFile } from './services/exchangeFileService.js';
    import { saveSessionState } from './services/sessionService.js';
    import { handleKeyDown, toggleHelpModal, focusSearchTab } from './services/keyboardService.js';
    import { registerKeys } from './services/keyDispatch.js';
    import { handleZoomKey } from './services/zoomKeys.js';
    import { initPageStep } from './services/pageStepSetting.js';
    import { initImageExport } from './services/imageExportSetting.js';
    import { initPasteOrientation } from './services/pasteOrientationSetting.js';
    import { initBoardDirection } from './services/boardDirectionSetting.js';
    import { followSourceOrientation } from './services/sourceOrientation.js';
    import { initArkIDDisplay } from './services/arkidSettings.js';
    import { initDuelBoardSettings } from './services/duelBoardSettings.js';
    import { sayEngineConverted } from './services/engineNotice.js';
    import { initRolloutChoice } from './services/rolloutService.js';
    import { resizable, clampPanelSize } from './utils/resizeHandle.js';
    import { initTabHeights, panelHeightValue, rememberPanelHeight } from './utils/tabHeights.js';
    import { fileDrop } from './utils/fileDrop.js';
    import { handlePasteEvent } from './services/captureService.js';
    import { loadWorstBlunders } from './services/positionLoader.js';

    import Toolbar from './components/Toolbar.svelte';
    import CommandPalette from './components/CommandPalette.svelte';
    import Board from './components/Board.svelte';
    import VideoStage from './components/VideoStage.svelte';
    import DirectionFullscreenToggle from './components/direction/DirectionFullscreenToggle.svelte';
    import TranscriptionTheatre from './components/TranscriptionTheatre.svelte';
    import { directionFullscreenStore } from './services/directionFullscreen.js';
    import { directionPageShownStore, directionViewLoadedStore } from './stores/directionStore';
    import MatchInfoBar from './components/MatchInfoBar.svelte';
    import BoardSituationBanner from './components/BoardSituationBanner.svelte';
    import ViewTabs from './components/ViewTabs.svelte';
    import TabbedPanel from './components/TabbedPanel.svelte';
    import StatusBar from './components/StatusBar.svelte';
    import ModalHost from './components/ModalHost.svelte';
    import { jobsPanelOpenStore } from './stores/jobsStore.js';
    import { initCommandProcessor, processCommand } from './commandProcessor.js';
    import { searchStructureModeStore } from './stores/searchExcludePositionStore.js';
    import StudyQueueBar from './components/StudyQueueBar.svelte';
    import LessonBar from './components/LessonBar.svelte';
    import { startTrainingSession } from './services/trainingTabService.js';
    import { TRAINING_EXERCISES, exerciseForCommand } from './services/trainingTab.js';
    import { showTab, showTrainingPanel, showDuelPanel } from './services/tabToggles.js';
    import { duelHoldsBoardStore, duelFoldedStore, tabOpensDuringDuel } from './stores/duelStore.js';
    import SplitArea from './components/SplitArea.svelte';
    import { splitStore } from './stores/splitStore.js';
    import { splitPanelBeside, restoreSplit, markSplitRestored } from './services/splitService.js';
    import { activeGroupId, activateGroup, openInNewGroup } from './stores/libraryGroupStore.js';
    import { initFolderWatch } from './services/watchService.js';
    import { initMCPHost } from './services/mcpHostService.js';
    import { initSync } from './services/syncService.js';
    import { initOutsideWrites, stopOutsideWrites } from './services/outsideWritesService.js';
    import { initTheme } from './stores/themeStore.js';

    /** @type {HTMLElement} */
    let mainArea;
    // The Direction view (and everything under direction/) is a separate chunk,
    // fetched the first time the Tournoi tab shows it; the board stays up meanwhile.
    let DirectionViewComponent = $state(/** @type {import('svelte').Component<Record<string, never>> | null} */ (null));
    $effect(() => {
        if ($directionPageShownStore && !DirectionViewComponent) {
            import('./components/direction/DirectionView.svelte')
                .then((m) => {
                    DirectionViewComponent = m.default;
                    directionViewLoadedStore.set(true);
                })
                .catch((error) => {
                    // Back to the board: the page must not keep claiming keys it does not show.
                    logger.error('could not load the Direction view:', error);
                    setStatusBarMessage(tMsg('status.directionLoadFailed'));
                    activeTabStore.set('matches');
                });
        }
    });
    let panelHeight = $state(DEFAULT_PANEL_HEIGHT);
    let windowHeight = $state(typeof window === 'undefined' ? 800 : window.innerHeight);
    let windowWidth = $state(typeof window === 'undefined' ? 1280 : window.innerWidth);
    // The Direction page replaces the board: in a short window (a 150 % zoom is 512 px high) a
    // dock at its stored height leaves it a few dozen pixels and hides its buttons behind the
    // tab bar. Only then does the dock yield; the stored height is left alone.
    const DIRECTION_MIN_HEIGHT = 360;
    const DIRECTION_DOCK_SHARE = 0.3;
    // Panel sizes are CSS pixels of the zoomed UI, the window's in window pixels. A size stored
    // under a smaller scale or in a larger window yields as a drag would, so the board keeps room.
    let uiHeight = $derived((windowHeight * 100) / $uiScaleStore);
    let uiWidth = $derived((windowWidth * 100) / $uiScaleStore);
    let appliedPanelHeight = $derived(
        clampPanelSize(
            false,
            $directionPageShownStore && uiHeight - panelHeight < DIRECTION_MIN_HEIGHT
                ? Math.min(panelHeight, Math.max(uiHeight - DIRECTION_MIN_HEIGHT, Math.round(uiHeight * DIRECTION_DOCK_SHARE)))
                : panelHeight,
            uiHeight
        )
    );
    let panelWidth = $state(DEFAULT_PANEL_WIDTH);
    let appliedPanelWidth = $derived(clampPanelSize(true, panelWidth, uiWidth));
    // Split, the panel stays beside the two boards only in a wide window; else it goes under them.
    let isSidePanel = $derived($splitStore.on ? splitPanelBeside(uiWidth) : $effectivePositionStore === PANEL_SIDE);
    let showDropOverlay = $state(false);
    const deferred = panels.components;
    $effect(() => {
        if ($jobsPanelOpenStore) panels.load('jobs');
    });
    // Écarté pour la session : le panneau Eval fonctionne sans base.
    let positionCount = 0;
    /** @type {ReturnType<typeof setTimeout> | null} */
    let saveSessionTimeout = null;
    let tabInitialized = false;
    let previousTab = '';

    // ── Reactive effects (Svelte 5) ────────────────────────────────

    // Eval sync (the EPC measure): re-runs when position OR mode changes (both are tracked deps)
    $effect(() => {
        if ($statusBarModeStore === 'EVAL' && $positionStore) updateEPC($positionStore);
    });

    // Re-fit the board when the effective panel position flips. The rAF lets the flex layout
    // reflow first; a 'resize' that doesn't change the window size is a no-op for
    // windowAspectStore (safe_not_equal), so this can't loop.
    $effect(() => {
        isSidePanel; // tracked deps
        $jobsPanelOpenStore;
        requestAnimationFrame(() => window.dispatchEvent(new Event('resize')));
    });

    // Reload positions when the trigger increments (the only tracked dep).
    $effect(() => {
        $positionReloadTriggerStore; // tracked — fires each time MatchPanel triggers a reload
        untrack(() => {
            if ($databasePathStore) loadAllPositions();
        });
    });

    // The source orientation of the position on screen, read as the board moves.
    const stopSourceOrientation = followSourceOrientation();
    // Plain .subscribe() is intentional: `positionCount` is never read in the template. App.svelte
    // lives for the app's lifetime; the unsubscribe is still released in onDestroy.
    const unsubscribePositions = positionsStore.subscribe((value) => {
        positionCount = value?.length || 0;
        if (positionCount === 0) {
            positionStore.set(emptyPosition());
            analysisStore.set(emptyAnalysis());
        }
    });

    // Navigate to the current position when the library index changes (`cancelled` guards stale
    // async callbacks). In MATCH mode the board follows the match navigation and the index is
    // stale: without the guard, selecting an analysed move would snap the board to a library
    // position. The mode is read with get() so it is not a dependency; exiting match mode sets
    // NORMAL before the index redraw, so the guard never blocks the return to the library.
    $effect(() => {
        const value = $currentPositionIndexStore;
        let cancelled = false;
        if (!boardFollowsLibraryIndex()) return;
        if (positionCount > 0 && value >= 0 && value < positionCount) {
            // Loads the window around `value` on a miss; a stale callback is dropped.
            positionsStore
                .getPosition(value)
                .then((position) => {
                    if (cancelled || !position) return;
                    return showPosition(position).then(() => {
                        if (cancelled) return;
                        if (saveSessionTimeout) clearTimeout(saveSessionTimeout);
                        saveSessionTimeout = setTimeout(() => saveSessionState(), 500);
                    });
                })
                .catch((e) => logger.error('Error loading position:', e));
        }
        return () => {
            cancelled = true;
        };
    });

    // Tab handler: only $activeTabStore is tracked, the rest is read in untrack(). The first run
    // must not return early (session restore may already be on 'eval' or 'search'); `isFirstRun`
    // skips only the exit paths, which need prevTab.
    $effect(() => {
        const tab = $activeTabStore;
        const isFirstRun = !tabInitialized;
        if (!tabInitialized) {
            tabInitialized = true;
        }
        untrack(() => {
            logger.perf('App:activeTabHandler', () => {
                const prevTab = previousTab;
                // A Duel holds the board: no other tab opens over it but the reference tables (ADR-0072 rule 9).
                if ($duelHoldsBoardStore && !tabOpensDuringDuel(tab)) {
                    activeTabStore.set('duel');
                    return;
                }
                previousTab = tab;
                if (!isFirstRun) {
                    if (tab === 'search' && $statusBarModeStore !== 'EDIT') enterEditMode();
                    else if (prevTab === 'search' && tab !== 'search' && $statusBarModeStore === 'EDIT') exitEditMode();
                }
                // The Duel launcher edits the board as Eval does (DuelPanel enters and leaves EVAL):
                // the scratch board passes between the two tabs, and leaves with the last of them.
                if (tab === 'eval' && $statusBarModeStore !== 'EVAL') logger.perf('App:evalSync', () => enterEvalMode());
                else if (!isFirstRun && (prevTab === 'eval' || prevTab === 'duel') && tab !== 'eval' && tab !== 'duel' && $statusBarModeStore === 'EVAL') exitEvalMode();
                // Transcription is a scratch mode too: the board belongs to the draft's Cursor (ADR-0045).
                if (tab === 'transcription' && $statusBarModeStore !== 'TRANSCRIBE') enterTranscribeMode();
                else if (!isFirstRun && prevTab === 'transcription' && tab !== 'transcription' && $statusBarModeStore === 'TRANSCRIBE') exitTranscribeMode();
            });
        });
    });

    // ── UI event handlers ──────────────────────────────────────────

    // Resize-handle drag (utils/resizeHandle.js).
    function setPanelSize(/** @type {number} */ size, /** @type {boolean} */ side) {
        if (side) panelWidth = size;
        else panelHeight = size;
    }
    function savePanelSize(/** @type {number} */ size, /** @type {boolean} */ side) {
        if (side) savePanelWidth(size);
        else rememberPanelHeight(size);
    }

    // A trackpad fires many wheel events per gesture, each a Wails round trip; 60 ms between
    // navigations keeps one gesture to a handful of steps.
    let lastWheelNavTime = 0;
    function handleWheel(/** @type {WheelEvent} */ event) {
        if ($isAnyModalOpen || $statusBarModeStore === 'EDIT' || $statusBarModeStore === 'EVAL' || $duelHoldsBoardStore) return;
        // La page Direction remplace le plateau dans la même zone : la molette y défile.
        if (!isOnBoard(/** @type {Element | null} */ (event.target))) return;
        // En TRANSCRIBE, la molette au-dessus du plateau parcourt les candidats (ADR-0048
        // décision 11) au lieu de changer de position, contre laquelle le panneau se battrait.
        if ($statusBarModeStore === 'TRANSCRIBE') {
            const delta = event.deltaY > 0 ? 1 : event.deltaY < 0 ? -1 : 0;
            if (delta === 0) return;
            event.preventDefault();
            transcriptionWheelStore.set({ delta, at: performance.now() });
            return;
        }
        if (positionCount > 0) {
            event.preventDefault();
            const now = performance.now();
            if (now - lastWheelNavTime < 60) return;
            lastWheelNavTime = now;
            if (event.deltaY < 0) previousPosition();
            else if (event.deltaY > 0) nextPosition();
        }
    }

    async function handleResize() {
        try {
            const size = await WindowGetSize();
            if (size) await SaveWindowDimensions(size.w, size.h);
        } catch (err) {
            logger.error('Error getting window dimensions:', err);
        }
    }

    // ── Lifecycle ──────────────────────────────────────────────────

    // Opt-in update notice: fired once, never awaited (a slow network must not delay startup),
    // shown only in the status bar. CheckForUpdate is a no-op on package-managed installs.
    async function maybeCheckForUpdate() {
        try {
            if (!(await GetCheckForUpdates())) return;
            const result = await CheckForUpdate();
            if (result.packageManaged || !result.latestVersion) return;
            const current = get(metaStore).applicationVersion;
            if (isNewerVersion(result.latestVersion, current)) {
                setStatusBarMessage(tMsg('status.updateAvailable', { version: result.latestVersion }));
            }
        } catch (error) {
            logger.error('Error checking for an update:', error);
        }
    }

    // `train` ouvre l'onglet Entraînement ; `train <exercice>` l'ouvre ET démarre (alias dans
    // `exerciseForCommand`). La commande lit la MÊME source mémorisée que le lanceur (ADR-0041
    // règle 2) : le manuel promet la mémoire sans réserve.
    async function startTrainingCommand(/** @type {string | undefined} */ drill) {
        const wanted = String(drill || '').trim();
        if (!wanted) {
            // Ouvrir, jamais refermer (`cmd_mode.rst` dit « Ouvre »).
            showTrainingPanel();
            return;
        }
        const exercise = exerciseForCommand(wanted);
        if (!exercise) {
            setStatusBarMessage(tMsg('training.usage', { drills: TRAINING_EXERCISES.map((e) => e.id).join(', ') }));
            return;
        }
        if (!showTab('training')) return;
        let seedSource = '';
        try {
            seedSource = (await GetTrainingSeedSources())?.[exercise] || '';
        } catch (error) {
            logger.error('could not read the remembered training source:', error);
        }
        await startTrainingSession({ exercise, seedSource });
    }

    /** @type {(() => void) | null} */
    let unregisterGlobalKeys = null;
    /** @type {(() => void) | null} */
    let unregisterZoomKeys = null;

    /** The window is usable once it has painted; then the panels and modals kept off the first screen are fetched. */
    /**
     * The other side of the last session's split, opened in a group of its own; the library
     * that was active comes back on screen and stays the one reopened next time.
     * @param {string} path
     */
    async function openSplitOther(path) {
        if (!(await PathExists(path))) return null;
        const home = get(activeGroupId);
        const homePath = get(databasePathStore);
        await openDatabaseByPath(path, { inNewGroup: openInNewGroup });
        const opened = get(activeGroupId);
        if (opened === home) return null;
        await activateGroup(home);
        await SaveLastDatabasePath(homePath);
        return opened;
    }

    function startupDone() {
        // The frame callback runs before the paint it asks for, the macrotask after it.
        requestAnimationFrame(() =>
            setTimeout(() => {
                markStartup('ready');
                preloadDeferredComponents({ first: get(activeTabStore) });
            }, 0)
        );
    }

    onMount(async () => {
        maybeCheckForUpdate();

        initCommandProcessor({
            onToggleHelp: toggleHelpModal,
            onNewDatabase: newDatabase,
            onOpenDatabase: openDatabase,
            onImportDatabase: mergeFromFile,
            onImportPaperArchive: () => import('./services/paperArchiveService.js').then((m) => m.importPaperArchive()),
            onImportDocument: () => import('./services/documentImportService.js').then((m) => m.startDocumentImport()),
            onExportDatabase: () => exportToFile(),
            importPosition,
            onImportIdentifier: importIdentifier,
            onTraining: startTrainingCommand,
            // Ouvrir, jamais refermer, comme `train`.
            onDuel: showDuelPanel,
            onSavePosition: saveCurrentPosition,
            onUpdatePosition: updatePosition,
            onDeletePosition: deletePosition,
            onToggleAnalysis: toggleAnalysisPanel,
            onToggleComment: toggleCommentPanel,
            exitApp,
            onLoadPositionsByFilters: loadPositionsByFilters,
            onLoadAllPositions: reloadAllPositions,
            toggleMetadataPanel,
            focusSearchTab,
            toggleMatchPanel,
            toggleCollectionPanel: toggleCollectionPanelAction,
            toggleEvalMode,
            toggleTranscriptionPanel,
            toggleTournamentPanel,
            toggleMatchMode,
            onToggleStats: () => toggleStatsPanel(),
            onLoadBlunders: loadWorstBlunders,
            onCopyArkID: () => import('./services/clipboardService.js').then((m) => m.copyArkID())
        });
        unregisterZoomKeys = registerKeys('zoom', handleZoomKey);
        unregisterGlobalKeys = registerKeys('global', handleKeyDown);
        mainArea.addEventListener('wheel', handleWheel);
        window.addEventListener('resize', handleResize);
        window.addEventListener('paste', handlePasteEvent);

        // The persisted UI language before anything renders; English if the read fails.
        try {
            await initLanguage(await GetLanguage());
        } catch (_e) {
            await initLanguage('en');
        }
        markStartup('language');

        // Le thème d'abord : la palette enregistrée se lit contre ce qu'il donne à la barre et au
        // contour. Sans attendre la suite du démarrage.
        initTheme().finally(() => initBoardColors());

        initUIScale();

        initPanelPosition();
        initPageStep();
        initImageExport();
        initPasteOrientation();
        initBoardDirection();
        initArkIDDisplay();
        initDuelBoardSettings();
        initRolloutChoice();
        // Before any link into Stats: openStatsFor waits on the same promise.
        initStatsFilter();

        // One-shot seed of the local $state: the resize-handle drag owns it afterwards.
        Promise.all([initPanelSize(), initTabHeights()]).then(() => {
            panelHeight = panelHeightValue();
            panelWidth = get(panelWidthStore);
        });

        // The watched folder, fire and forget: a vanished folder must not delay startup.
        initFolderWatch();
        // The localhost MCP server, if the user enabled it; fire and forget as well.
        initMCPHost();
        // What the CLI or a serve daemon writes to an open library reaches the panels.
        initOutsideWrites();

        // A database handed on the command line (file association, Exec=blunderDB %f) takes
        // priority over the remembered one.
        try {
            const startupPath = await StartupFilePath();
            if (startupPath && (await PathExists(startupPath))) {
                await openDatabaseByPath(startupPath);
                markSplitRestored();
                startupDone();
                sayEngineConverted();
                return;
            }
        } catch (error) {
            logger.error('Error opening the database passed on the command line:', error);
        }

        // Reopen the last database as a host capability (ADR-0004): only a definitively gone path
        // is forgotten, a temporarily unavailable one is kept. Probing first also stops SQLite
        // from silently creating an empty database at a stale path (modernc creates on first use).
        try {
            const lastDbPath = await GetLastDatabasePath();
            if (lastDbPath) {
                if (await PathExists(lastDbPath)) {
                    // Keep the path whatever happens: a transient lock/IO error must not erase it.
                    await openDatabaseByPath(lastDbPath);
                } else {
                    // Definitively gone: forget it (and never recreate an empty database there).
                    logger.log('Last database no longer exists, forgetting path:', lastDbPath);
                    await SaveLastDatabasePath('');
                }
            }
        } catch (error) {
            // Any failure, the probe included, is transient: keep the path.
            logger.error('Error auto-reopening last database (keeping remembered path):', error);
        }
        try {
            await restoreSplit(get(databasePathStore), openSplitOther);
        } catch (error) {
            logger.error('Error putting back the split screen:', error);
        }
        // After the reopening above: until then the handle holds an empty in-memory library.
        initSync();
        startupDone();
        // Once the library is open: a question on screen while another one comes is dropped.
        sayEngineConverted();
    });

    onDestroy(() => {
        unregisterGlobalKeys?.();
        unregisterZoomKeys?.();
        mainArea.removeEventListener('wheel', handleWheel);
        window.removeEventListener('resize', handleResize);
        window.removeEventListener('paste', handlePasteEvent);
        unsubscribePositions();
        stopSourceOrientation();
        stopOutsideWrites();
    });
</script>

<svelte:window bind:innerHeight={windowHeight} bind:innerWidth={windowWidth} />

<main
    class="main-container"
    class:td-fullscreen={$directionFullscreenStore}
    bind:this={mainArea}
    use:fileDrop={{ onDrop: handleFileDrop, onOverlayChange: (/** @type {boolean} */ visible) => (showDropOverlay = visible) }}
>
    {#if showDropOverlay}
        <div class="drop-overlay" transition:fade={{ duration: 150 }}>
            <div class="drop-overlay-content">
                <svg class="drop-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
                    <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
                    <polyline points="7 10 12 15 17 10" />
                    <line x1="12" y1="15" x2="12" y2="3" />
                </svg>
                <span>{$t('import.dropToImport')}</span>
                <span class="drop-hint">.db &middot; .xg &middot; .sgf &middot; .mat &middot; .bgf &middot; .ogxm &middot; .txt</span>
            </div>
        </div>
    {/if}

    <!-- Le plein écran de la Direction masque le chrome sans le démonter : `display: contents`
         laisse les barres enfants directs de la colonne, `none` les efface. -->
    <div class="chrome" aria-hidden={$directionFullscreenStore ? 'true' : undefined}>
        <Toolbar />

        <ViewTabs />

        <MatchInfoBar />
    </div>

    <!-- La file d'étude post-import : une bande, pas une fenêtre. Le
         reste de l'application doit rester utilisable pendant le parcours,
         puisque c'est là qu'on commente, qu'on range et qu'on fait une carte. -->
    <div class="chrome"><StudyQueueBar /></div>
    <div class="chrome"><LessonBar /></div>

    <!-- Hors de la zone du plateau : le canevas colle en haut de sa zone, un bandeau posé dessus
         cacherait les numéros de points. -->
    <div class="chrome"><BoardSituationBanner /></div>

    <div class="beside">
        <div class="body" class:side={isSidePanel}>
            <div class="scrollable-content" class:exclude-structure-editing={$activeTabStore === 'search' && $searchStructureModeStore === 'exclude'}>
                {#if $activeTabStore === 'search' && $searchStructureModeStore === 'exclude'}
                    <div class="exclude-structure-badge">EXCLUDE</div>
                {/if}
                <!-- La seule chose qui remplace le plateau dans la zone principale (ADR-0047) :
                 l'onglet Tournoi actif ET une Direction ouverte. Tout autre onglet ramène le
                 plateau sans rien fermer — la Direction reste ouverte et continue de vivre. -->
                <!-- Une vidéo de match peut se loger à gauche du plateau (stores/videoStageStore.js). -->
                <!-- L'écran partagé coupe cette zone seule en deux volets (ADR-0101 §8). -->
                <SplitArea>
                    <VideoStage>
                        {#if $directionPageShownStore && DirectionViewComponent}
                            <DirectionViewComponent />
                        {:else}
                            <Board />
                        {/if}
                    </VideoStage>
                </SplitArea>
            </div>

            <div
                class="resize-handle"
                class:side={isSidePanel}
                use:resizable={{ side: isSidePanel, size: isSidePanel ? appliedPanelWidth : appliedPanelHeight, onResize: setPanelSize, onCommit: savePanelSize }}
            ></div>

            <div class="panel-wrapper" class:side={isSidePanel} style={isSidePanel ? `width: ${appliedPanelWidth}px;` : $duelFoldedStore ? 'height: auto;' : `height: ${appliedPanelHeight}px;`}>
                <TabbedPanel
                    onLoadPositionsByFilters={loadPositionsByFilters}
                    onCloseAnalysis={toggleAnalysisPanel}
                    onCloseComment={toggleCommentPanel}
                    onOpenCollection={handleOpenCollection}
                    onAddToFilterLibrary={addSearchToFilterLibrary}
                />
            </div>
        </div>
        {#if $jobsPanelOpenStore && $deferred.jobs}
            {@const JobsPanel = $deferred.jobs}
            <JobsPanel onClose={() => jobsPanelOpenStore.set(false)} />
        {/if}
    </div>

    <ModalHost />

    <CommandPalette />

    <div class="chrome"><StatusBar onCommand={(/** @type {string} */ cmd) => processCommand(cmd)} /></div>

    <DirectionFullscreenToggle />

    <TranscriptionTheatre />
</main>

<style>
    .main-container {
        display: flex;
        flex-direction: column;
        /* Interface scaling: `zoom` enlarges the whole UI (icons, fonts, panels,
           modals and the SVG board, which stays crisp). WebKitGTK and Chromium
           multiply viewport units by the zoom of the element that uses them, so
           100vw/100vh would size this box to scale × the window. Pinning it to
           the viewport with insets fills the window at any scale; a viewport
           length used below it is written `calc(Nvh / var(--ui-scale, 1))`. */
        zoom: var(--ui-scale, 1);
        position: fixed;
        inset: 0;
        padding: 0;
        box-sizing: border-box;
        overflow: hidden;
    }

    /* Wraps the board, the resize handle and the panel. Column (panel at the
       bottom) by default; row (panel as a vertical column on the right) in
       side mode. flex:1 makes it consume the height between ViewTabs and the
       StatusBar. */
    /* The drawer of the tasks takes its own width beside the board: it covers nothing. */
    .beside {
        flex: 1;
        min-height: 0;
        display: flex;
    }
    .body {
        flex: 1;
        min-width: 0;
        min-height: 0;
        display: flex;
        flex-direction: column;
    }
    .body.side {
        flex-direction: row;
    }

    .chrome {
        display: contents;
    }
    .main-container.td-fullscreen .chrome,
    .main-container.td-fullscreen :global(.jobs-panel),
    .main-container.td-fullscreen .resize-handle,
    .main-container.td-fullscreen .panel-wrapper {
        display: none;
    }

    .scrollable-content {
        flex: 1;
        min-height: 0;
        min-width: 0;
        overflow: hidden;
        padding: 0;
        box-sizing: border-box;
        display: flex;
        justify-content: center;
        align-items: center;
        position: relative;
    }

    /* Visual cue while editing the "Except" (exclusion) checker structure. */
    .scrollable-content.exclude-structure-editing {
        outline: 3px solid var(--color-exclude);
        outline-offset: -3px;
    }
    .exclude-structure-badge {
        position: absolute;
        top: 6px;
        right: 10px;
        z-index: 5;
        background: color-mix(in srgb, var(--color-exclude) 16%, var(--color-surface));
        border: 1px solid var(--color-exclude);
        color: var(--color-exclude);
        font-size: var(--font-size-small);
        font-weight: 700;
        letter-spacing: 0.06em;
        padding: 2px 8px;
        border-radius: 3px;
        pointer-events: none;
    }

    .resize-handle {
        flex-shrink: 0;
        height: 2px;
        background: var(--color-border);
        cursor: ns-resize;
        position: relative;
        z-index: 10;
        transition: background 0.15s;
    }
    .resize-handle.side {
        height: auto;
        width: 2px;
        cursor: ew-resize;
    }

    .resize-handle:hover,
    .resize-handle:active {
        background: var(--color-control-border);
    }

    .panel-wrapper {
        flex-shrink: 0;
        overflow: hidden;
        display: flex;
        flex-direction: column;
    }
    /* In side mode the height style is dropped; width is set inline instead. */
    .panel-wrapper.side {
        height: auto;
    }

    .drop-overlay {
        position: fixed;
        top: 0;
        left: 0;
        right: 0;
        bottom: 0;
        z-index: 10000;
        background: color-mix(in srgb, var(--color-primary) 85%, transparent);
        display: flex;
        align-items: center;
        justify-content: center;
        pointer-events: none;
    }

    .drop-overlay-content {
        display: flex;
        flex-direction: column;
        align-items: center;
        gap: 12px;
        color: var(--color-on-primary);
        /* Reuses the dialog-title token rather than a bespoke overlay size — see
           docs/adr/0008. */
        font-size: var(--font-size-dialog-title);
        font-weight: 600;
        text-shadow: 0 1px 4px rgba(0, 0, 0, 0.3);
        border: 3px dashed color-mix(in srgb, var(--color-on-primary) 60%, transparent);
        border-radius: 16px;
        padding: 40px 60px;
    }

    .drop-icon {
        width: 48px;
        height: 48px;
        color: var(--color-on-primary);
        opacity: 0.9;
    }

    .drop-hint {
        font-size: var(--font-size-base);
        font-weight: 400;
        opacity: 0.7;
    }
</style>
