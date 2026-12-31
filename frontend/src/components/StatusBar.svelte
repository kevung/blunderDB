<script>
    import { busyMessage, failureText } from '../utils/busyMessage.js';
    import { onDestroy, onMount, tick } from 'svelte';
    import { statusBarTextStore, currentPositionIndexStore, commandTextStore, showCommandInputStore, dbMutationCounterStore, activeTabStore } from '../stores/uiStore';
    import { libraryCountsStore, refreshLibraryCounts, formatCount } from '../stores/libraryCountsStore.js';
    import { listBlunderCountStore, refreshListBlunderCount } from '../stores/listBlunderCountStore.js';
    import { processCommand } from '../commandProcessor.js';
    import { databasePathStore, databaseLoadedStore, libraryChangedStore } from '../stores/databaseStore';
    import { duelHoldsBoardStore, duelStore } from '../stores/duelStore.js';
    import DuelClocks from './DuelClocks.svelte';
    import { loadAllPositions, refreshShownAnalysis } from '../services/positionService.js';
    import { watchImportNoticeStore } from '../stores/watchStore.js';
    import { transcriptionResumeStore, refreshTranscriptionResume, resumeTranscriptionAnalysis, dismissTranscriptionResume } from '../services/transcriptionSave.js';
    import { documentResumeStore, refreshDocumentResume, resumeDocument, forgetDocument } from '../services/documentResume.js';
    import { documentImportStore } from '../stores/documentImportStore.js';
    import { transcriptionPromptStore, transcriptionNoticeStore, transcriptionAssistProgressStore } from '../stores/transcriptionStore.js';
    import { assistAvancementStore, formatRemaining } from '../services/assistAvancement.js';
    import { showFileImportModalStore, fileImportModeStore } from '../stores/importModalStore.js';
    import { activeGroupId, noteGroupJob, libraryWritten, libraryRereadStore } from '../stores/groupActivityStore.js';
    import { positionsStore, matchContextStore, positionStore as boardPositionStore } from '../stores/positionStore';
    import { commandHistoryStore } from '../stores/commandHistoryStore';
    import {
        jobsProgress,
        runningJobs,
        waitingJobs,
        endedJobs,
        isAnalysis,
        yieldedJobs,
        pausedJobs,
        isNotPaused,
        startJobsFeed,
        unseenAnalysesStore,
        jobsPanelOpenStore
    } from '../stores/jobsStore.js';
    import { keepRate } from '../services/analysisLauncher.js';
    import { interruptedStore, readInterrupted } from '../services/interruptedAnalyses.js';
    import { gammonNetBatchStore } from '../stores/gammonNetBatchStore';
    import { maintenanceStore, maintenanceEndedStore, startMatchStatsFill, dropMatchStatsFill } from '../stores/maintenanceStore.js';
    import { LoadCommandHistory, SaveCommand } from '../../wailsjs/go/database/Database.js';
    import { EventsOn } from '../../wailsjs/runtime/runtime.js';
    import { t, tMsg, resolveStatusMessage } from '../i18n';
    import { getCommandSuggestions } from '../commandVocabulary.js';
    import { libraryDrag } from '../utils/libraryDrag.js';
    import ActiveLibraryMark from './ActiveLibraryMark.svelte';
    import { transferHistoryStore } from '../stores/transferBasketStore.js';
    import { undoPaneCopy } from '../services/transferService.js';

    /** @type {{ onCommand?: (cmd: string) => void }} */
    let { onCommand = () => {} } = $props();

    let inputEl = $state();
    // The chip hidden at this many copies; a new copy shows it again.
    let dismissedCopies = $state(0);
    $effect(() => {
        if ($transferHistoryStore.length < dismissedCopies) dismissedCopies = $transferHistoryStore.length;
    });
    let showInput = $derived($showCommandInputStore);
    let commandHistory = $derived($commandHistoryStore);
    let historyIndex = -1;

    // MATCH-mode counters, computed once per movePositions change, not per render.
    let checkerMoves = $derived($matchContextStore.movePositions.filter((p) => p.move_type === 'checker'));
    let checkerCountUpTo = $derived.by(() => {
        const moves = $matchContextStore.movePositions;
        const counts = new Array(moves.length);
        let running = 0;
        for (let i = 0; i < moves.length; i++) {
            if (moves[i].move_type === 'checker') running++;
            counts[i] = running;
        }
        return counts;
    });
    let lastGameNumber = $derived.by(() => {
        let max = 1;
        for (const p of $matchContextStore.movePositions) if (p.game_number > max) max = p.game_number;
        return max;
    });

    // Command autocompletion: Tab/Shift-Tab cycle, Escape dismisses (a second one
    // closes the line); ArrowUp/Down stay for history.
    let suggestionsDismissed = $state(false);
    let selectedSuggestion = $state(0);
    let suggestions = $derived(suggestionsDismissed ? [] : getCommandSuggestions($commandTextStore));

    $effect(() => {
        $commandTextStore; // track dependency so edits reset the dropdown
        suggestionsDismissed = false;
        selectedSuggestion = 0;
    });

    function applySuggestion(/** @type {number} */ index) {
        const cmd = suggestions[index];
        if (!cmd) return;
        commandTextStore.set(cmd.name);
        requestAnimationFrame(() => {
            inputEl?.setSelectionRange(cmd.name.length, cmd.name.length);
            inputEl?.focus();
        });
    }

    /** @param {number} step */
    function cycleSuggestion(step) {
        if (suggestions.length === 0) return;
        applySuggestion(selectedSuggestion);
        selectedSuggestion = (selectedSuggestion + step + suggestions.length) % suggestions.length;
    }

    // A string or a tMsg() descriptor, resolved through $t so it re-translates live.
    let statusMessage = $derived(resolveStatusMessage($statusBarTextStore, $t));

    // Compteur de bibliothèque : rafraîchi à l'ouverture et après chaque mutation, jamais en boucle.
    $effect(() => {
        void $databasePathStore;
        void $dbMutationCounterStore;
        refreshLibraryCounts();
    });

    // Reprise de l'analyse d'une transcription (ADR-0045 §8), demandée à
    // l'ouverture seulement, pour qu'une proposition écartée ne revienne pas aussitôt.
    $effect(() => {
        const path = $databasePathStore;
        if (!path) {
            // Aucune base ouverte : il n'y a personne à qui poser la question,
            // et la proposition d'une base précédente n'a plus d'objet.
            dismissTranscriptionResume();
            return;
        }
        refreshTranscriptionResume();
    });

    // Une vérification de document laissée en cours ne dépend d'aucune base : son relevé est à
    // côté du document. Recomptée au démarrage, puis à chaque fermeture de la planche.
    onMount(() => {
        refreshDocumentResume();
    });

    /**
     * Chaque nombre ouvre ce qu'il compte ; « Blunders » lance la recherche `E>` au seuil
     * de la bibliothèque (`ss` dans la liste à l'écran pour son propre chiffre) par le même chemin que la ligne de commande (historique compris).
     * @param {'positions'|'blunders'|'blunders-list'|'matches'} what
     */
    async function showLibrary(what) {
        if (what === 'matches') {
            activeTabStore.set('matches');
            return;
        }
        if (what === 'blunders-list') {
            processCommand(`ss E>${$libraryCountsStore?.blunderThresholdMP ?? 100}`);
            return;
        }
        if (what === 'blunders') {
            processCommand(`s E>${$libraryCountsStore?.blunderThresholdMP ?? 100}`);
            return;
        }
        await loadAllPositions();
    }

    // Les blunders de la liste à l'écran suivent la liste, le mode et le seuil.
    $effect(() => {
        void $positionsStore.length;
        void $matchContextStore.movePositions;
        void $matchContextStore.isMatchMode;
        void $libraryCountsStore;
        void $dbMutationCounterStore;
        refreshListBlunderCount();
    });

    $effect(() => {
        if ($showCommandInputStore) {
            // Focus as soon as the input exists: keys typed right after Space must land in it,
            // not on the board while the history loads. Taken before the history renders and
            // without scrolling, the focus forces no layout of that list.
            tick().then(() => inputEl?.focus({ preventScroll: true }));
            loadHistory();
        }
    });

    async function loadHistory() {
        const history = await LoadCommandHistory();
        commandHistoryStore.set((history || []).reverse());
        historyIndex = -1;
    }

    // The analysis batch, whichever engine runs it (ADR-0013): a bounded, visible job, shown and cancelled
    // here since the status bar is always mounted.
    /** The engine of a batch, with its rollout when it rolled out. @param {any} e */
    const whoRan = (e) => [e?.engine, e?.rollout && $t('rollout.menuStart', { preset: $t(`rollout.${e.rollout}`) })].filter(Boolean).join(' ');

    const unsubGammonNetBatch = [
        EventsOn('gammonnet-batch:progress', (p) => {
            noteGroupJob(p?.group, 'running', 'batch');
            gammonNetBatchStore.set(p);
        }),
        // Refused is deliberate (dance, score beyond the MET), never a warning;
        // failed positions are retried on the next run.
        EventsOn('gammonnet-batch:done', (summary) => {
            gammonNetBatchStore.set(null);
            // The table that valued match scores comes first: it empties the statistics of their matches.
            const key = summary?.builtInMet ? 'eval.batchDoneBuiltInMet' : 'eval.batchDone';
            // A restart that found nothing says so, not a count of zero.
            const message = summary?.caughtUp ? tMsg('calculs.nothingLeft') : tMsg(key, { evaluated: 0, refused: 0, failed: 0, ...summary, engine: whoRan(summary) });
            if (noteGroupJob(summary?.group, 'done', 'batch', message)) statusBarTextStore.set(message);
            // The analyses written move the errors, the PR and the statistics of the library.
            if (summary?.evaluated) libraryWritten(summary.group);
        }),
        EventsOn('gammonnet-batch:cancelled', (e) => {
            gammonNetBatchStore.set(null);
            // What it wrote before it was stopped stays.
            libraryWritten(e?.group);
        }),
        // An automatic batch queued behind the job writing the library says so until it starts.
        EventsOn('gammonnet-batch:waiting', (w) => gammonNetBatchStore.set({ done: 0, total: 0, ...w })),
        EventsOn('gammonnet-batch:error', (e) => {
            gammonNetBatchStore.set(null);
            libraryWritten(e?.group);
            const error = e?.message ?? '';
            const message = tMsg('eval.batchFailed', { engine: whoRan(e), error: failureText(error) });
            if (noteGroupJob(e?.group, 'done', 'batch', message)) statusBarTextStore.set(message);
        }),
        EventsOn('analysis:rate', keepRate),
        // A gesture stood but its display page could not be rewritten (a folder gone, a disk full).
        EventsOn('direction:page-warning', () => statusBarTextStore.set(tMsg('direction.display.error'))),
        // On a large library the blunders are recounted in the background once a write has
        // forgotten their count: the counter reads it again when it is back.
        EventsOn('library:blunder-count-ready', () => refreshLibraryCounts())
    ];
    // The position on screen is one of those a job may have analysed.
    let rereads = $libraryRereadStore;
    $effect(() => {
        if ($libraryRereadStore === rereads) return;
        rereads = $libraryRereadStore;
        refreshShownAnalysis();
    });
    onDestroy(startJobsFeed());
    // What a closing cut short is offered with the library it worked on.
    $effect(() => {
        void $activeGroupId;
        readInterrupted($databasePathStore);
    });
    const toggleJobs = () => jobsPanelOpenStore.update((open) => !open);
    onDestroy(() => unsubGammonNetBatch.forEach((off) => off && off()));

    // A maintenance pass (ADR-0088): its progress and its cancel live here, as the batch's.
    /** @param {string} kind */
    const maintenanceOp = (kind) => $t(`maintenance.line_${String(kind ?? '').replace('.', '_')}`);
    /** @param {() => void} report */
    function endMaintenance(report) {
        maintenanceStore.set(null);
        maintenanceEndedStore.update((n) => n + 1);
        report();
    }
    const unsubMaintenance = [
        EventsOn('maintenance:progress', (p) => maintenanceStore.set(p)),
        EventsOn('maintenance:done', (run) => endMaintenance(() => statusBarTextStore.set(tMsg('maintenance.done', { op: maintenanceOp(run?.kind), n: run?.changed ?? 0 })))),
        EventsOn('maintenance:cancelled', (e) => endMaintenance(() => statusBarTextStore.set(tMsg('maintenance.cancelled', { op: maintenanceOp(e?.kind) })))),
        EventsOn('maintenance:error', (e) =>
            endMaintenance(() => {
                const message = e?.message ?? '';
                statusBarTextStore.set(tMsg('maintenance.failed', { op: maintenanceOp(e?.kind), error: busyMessage(message) ?? message }));
            })
        )
    ];
    onDestroy(() => unsubMaintenance.forEach((off) => off && off()));
    // Each library brought forward fills its missing match statistics in the background.
    const unsubStatsFill = libraryChangedStore.subscribe(() => {
        if ($databaseLoadedStore) startMatchStatsFill();
    });
    onDestroy(unsubStatsFill);
    // Closing the library stops its fill without a word: its line goes with it.
    const unsubStatsFillClose = databaseLoadedStore.subscribe((loaded) => {
        if (!loaded) dropMatchStatsFill();
    });
    onDestroy(unsubStatsFillClose);

    export function focusInput() {
        showCommandInputStore.set(true);
    }

    function hideInput() {
        showCommandInputStore.set(false);
        commandTextStore.set('');
        historyIndex = -1;
    }

    function handleKeyDown(/** @type {KeyboardEvent} */ event) {
        if (event.code === 'Tab') {
            // Tab / Shift-Tab cycle through autocompletion matches.
            event.stopPropagation();
            event.preventDefault();
            cycleSuggestion(event.shiftKey ? -1 : 1);
            return;
        }
        if (event.code === 'Escape' && suggestions.length > 0) {
            // Dismiss the dropdown first; a second Escape closes the command line.
            event.stopPropagation();
            event.preventDefault();
            suggestionsDismissed = true;
            return;
        }
        if (event.code === 'ArrowUp') {
            event.stopPropagation();
            event.preventDefault();
            if (historyIndex < commandHistory.length - 1) {
                historyIndex++;
                commandTextStore.set(commandHistory[historyIndex]);
                requestAnimationFrame(() => {
                    inputEl?.setSelectionRange(inputEl.value.length, inputEl.value.length);
                });
            }
        } else if (event.code === 'ArrowDown') {
            event.stopPropagation();
            event.preventDefault();
            if (historyIndex > 0) {
                historyIndex--;
                commandTextStore.set(commandHistory[historyIndex]);
                requestAnimationFrame(() => {
                    inputEl?.setSelectionRange(inputEl.value.length, inputEl.value.length);
                });
            } else {
                historyIndex = -1;
                commandTextStore.set('');
            }
        } else if (event.code === 'Escape') {
            event.stopPropagation();
            event.preventDefault();
            hideInput();
        } else if (event.code === 'Enter') {
            event.stopPropagation();
            event.preventDefault();
            const command = ($commandTextStore || '').trim();
            if (command) {
                commandHistoryStore.update((history) => {
                    history = history || [];
                    history.unshift(command);
                    return history;
                });
                historyIndex = -1;
                SaveCommand(command);
                onCommand(command);
            }
            hideInput();
        }
    }
</script>

<div class="status-bar" data-testid="status-bar">
    {#if showInput}
        <div class="command-input-row">
            {#if suggestions.length > 0}
                <ul class="command-suggestions" role="listbox">
                    {#each suggestions as cmd, i (cmd.name)}
                        <li
                            role="option"
                            aria-selected={i === selectedSuggestion}
                            class:selected={i === selectedSuggestion}
                            onmousedown={(e) => {
                                e.preventDefault();
                                applySuggestion(i);
                            }}
                        >
                            <span class="cmd-name">{cmd.name}</span>
                            {#if cmd.aliases.length > 0}
                                <span class="cmd-aliases">{cmd.aliases.join(', ')}</span>
                            {/if}
                        </li>
                    {/each}
                </ul>
            {/if}
            <span class="prompt-char">&gt;</span>
            <input type="text" bind:this={inputEl} bind:value={$commandTextStore} class="command-input" placeholder={$t('statusBar.typeCommand')} onkeydown={handleKeyDown} onblur={hideInput} />
        </div>
    {:else}
        <!-- Split, the library the bar speaks for comes first (ADR-0101 §8). -->
        <ActiveLibraryMark testid="status-library" />
        <!-- Live region on this span only: the rest of the bar is not status announcements. -->
        <span class="info-message" role="status" aria-live="polite" data-testid="status-bar-message" title={statusMessage}>{statusMessage}</span>
    {/if}
    <!-- Les copies de la session se reprennent d'ici, de la plus récente à la plus ancienne. -->
    {#if $transferHistoryStore.length > dismissedCopies}
        {@const last = $transferHistoryStore[$transferHistoryStore.length - 1]}
        <span class="watch-import-chip" data-testid="transfer-undo-chip">
            <button
                type="button"
                class="watch-import-action"
                data-testid="transfer-undo"
                title={$t('transfer.undoTitle', { name: last.name, n: $transferHistoryStore.length })}
                onclick={() => undoPaneCopy()}
            >
                {$t('transfer.undoCount', { n: $transferHistoryStore.length })}
            </button>
            <button type="button" class="watch-import-action" onclick={() => (dismissedCopies = $transferHistoryStore.length)}>{$t('common.close')}</button>
        </span>
    {/if}
    <!-- Imports du dossier surveillé : un bandeau, jamais une fenêtre. -->
    {#if $watchImportNoticeStore}
        <span class="watch-import-chip">
            {$t('status.watchImportNotice', {
                succeeded: $watchImportNoticeStore.succeeded,
                skipped: $watchImportNoticeStore.skipped,
                failed: $watchImportNoticeStore.failed
            })}
            {#if $watchImportNoticeStore.tooNew}
                {$t($watchImportNoticeStore.tooNew.i18nKey, $watchImportNoticeStore.tooNew.i18nParams)}
            {/if}
            <button
                type="button"
                class="watch-import-action"
                onclick={() => {
                    fileImportModeStore.set('completed');
                    showFileImportModalStore.set(true);
                    watchImportNoticeStore.set(null);
                }}
            >
                {$t('status.watchImportReport')}
            </button>
            <button type="button" class="watch-import-action" onclick={() => watchImportNoticeStore.set(null)}>{$t('common.close')}</button>
        </span>
    {/if}
    <!-- L'Action attendue (ADR-0048 décision 2), remplacée 1,5 s par la réponse
         d'un geste sans effet (décision 9). -->
    {#if $transcriptionNoticeStore}
        <span class="transcription-notice" data-testid="transcription-notice">{$t($transcriptionNoticeStore.key, $transcriptionNoticeStore.params)}</span>
    {:else if $transcriptionPromptStore}
        <span class="transcription-prompt" data-testid="transcription-prompt">{$t($transcriptionPromptStore.key, $transcriptionPromptStore.params)}</span>
    {/if}
    <!-- L'assistant lit la vidéo hors de l'onglet Transcription : le témoin y ramène. -->
    {#if $activeTabStore !== 'transcription' && $transcriptionAssistProgressStore && !$transcriptionAssistProgressStore.problem && $assistAvancementStore && !$assistAvancementStore.done}
        <button type="button" class="transcription-assist-chip" onclick={() => activeTabStore.set('transcription')} title={$t('transcription.assist.progress.backTooltip')} data-testid="status-assist">
            {$t('transcription.assist.toggle')} · {$assistAvancementStore.pct} %{#if $assistAvancementStore.paused}
                · {$t('transcription.assist.progress.paused')}{:else if $transcriptionAssistProgressStore.stage === 'read'}
                · {$t('transcription.assist.progress.awaiting')}{:else if $assistAvancementStore.remainingMs != null}
                · {formatRemaining($assistAvancementStore.remainingMs)}{/if}
        </button>
    {/if}
    <!-- Lot d'analyse interrompu (ADR-0045 §8), recompté à l'ouverture ; écarter n'écrit rien. -->
    {#if $transcriptionResumeStore}
        <span class="transcription-resume-chip">
            {$t('transcription.resumeAnalysis', { n: $transcriptionResumeStore.to_analyze })}
            <button type="button" class="transcription-resume-action" onclick={resumeTranscriptionAnalysis}>{$t('transcription.resumeAnalysisFinish')}</button>
            <button type="button" class="transcription-resume-action" onclick={dismissTranscriptionResume}>{$t('common.close')}</button>
        </span>
    {/if}
    <!-- Vérification de document inachevée : Reprendre rouvre la planche où elle était ; Fermer
         oublie la proposition, le relevé reste à côté du document. -->
    {#if $documentResumeStore && $documentImportStore.phase === 'idle'}
        <span class="transcription-resume-chip" data-testid="document-resume-chip" title={$documentResumeStore.path}>
            {$t('documentImport.resumeChip', { title: $documentResumeStore.title, n: $documentResumeStore.toTreat })}
            <button type="button" class="transcription-resume-action" onclick={resumeDocument}>{$t('documentImport.resumeAction')}</button>
            <button type="button" class="transcription-resume-action" onclick={forgetDocument}>{$t('common.close')}</button>
        </span>
    {/if}
    <!-- Score et horloges du Duel, visibles l'onglet replié (ADR-0073). -->
    {#if $duelHoldsBoardStore}
        <span class="duel-chip"><DuelClocks duel={$duelStore.state} compact /></span>
    {/if}
    <!-- Toutes les tâches de fond en une puce ; un clic ouvre le panneau Calculs. -->
    {#if $runningJobs.length + $waitingJobs.length > 0}
        <button type="button" class="jobs-chip" data-testid="jobs-chip" aria-expanded={$jobsPanelOpenStore} onclick={toggleJobs}>
            {$t('calculs.chip', { running: $runningJobs.filter(isNotPaused).length, waiting: $waitingJobs.filter(isNotPaused).length })}
            {#if $pausedJobs.length > 0}<span data-testid="jobs-chip-paused">· {$t('calculs.chipPaused', { n: $pausedJobs.length })}</span>{/if}
            {#if $yieldedJobs.length > 0}<span class="jobs-chip-yielded" data-testid="jobs-chip-yielded">· {$t('calculs.yielded')}</span>{/if}
            <progress class="jobs-chip-bar" value={$jobsProgress ?? undefined} max="1" aria-label={$t('calculs.progress')}></progress>
        </button>
    {:else if $unseenAnalysesStore.size > 0}
        <button type="button" class="jobs-chip" data-testid="jobs-chip-ended" onclick={toggleJobs}>{$t('calculs.chipEnded', { n: $unseenAnalysesStore.size })}</button>
    {:else if $interruptedStore.length > 0}
        <button type="button" class="jobs-chip" data-testid="jobs-chip-interrupted" onclick={toggleJobs}>{$t('calculs.chipInterrupted', { n: $interruptedStore.length })}</button>
    {:else if $endedJobs.some(isAnalysis)}
        <button type="button" class="jobs-chip" data-testid="jobs-chip-last" onclick={toggleJobs}>{$t('calculs.chipLast')}</button>
    {/if}
    {#if $matchContextStore.isMatchMode && $matchContextStore.movePositions.length > 0}
        <span class="position-info">{$t('statusBar.move')} {checkerCountUpTo[$matchContextStore.currentIndex] ?? 0}/{checkerMoves.length}</span>
        <span class="position-info">
            {$t('statusBar.game')}
            {$matchContextStore.movePositions[$matchContextStore.currentIndex]?.game_number || 1}/{lastGameNumber}
        </span>
    {:else}
        <!-- The position on the board, carried from its counter onto another library group; the id is there only once a position is, as the drag needs one. -->
        <span
            class="position-info"
            data-testid="position-counter"
            data-position-id={$boardPositionStore?.id || undefined}
            title={$t('transfer.dragPosition')}
            use:libraryDrag={() => ($boardPositionStore?.id ? { group: $activeGroupId, kind: 'position', id: $boardPositionStore.id, label: `#${$boardPositionStore.id}` } : null)}
        >
            {$positionsStore.length > 0 ? $currentPositionIndexStore + 1 : 0} / {$positionsStore.length}
        </span>
    {/if}
    <!-- Compteur de bibliothèque : chaque nombre ouvre ce qu'il compte. -->
    {#if $libraryCountsStore}
        <span class="library-counts">
            <button type="button" class="count-link" onclick={() => showLibrary('positions')} title={$t('statusBar.countPositionsTitle')}>
                {$t('statusBar.countPositions', { n: formatCount($libraryCountsStore.positions, $libraryCountsStore.approximate?.positions) })}
            </button>
            <span class="count-sep">·</span>
            {#if $listBlunderCountStore != null && $libraryCountsStore.blunders != null}
                <!-- La phrase traduite place les deux nombres où la langue les veut : on la découpe aux repères. -->
                <span data-testid="count-blunders">
                    {#each $t('statusBar.countBlundersOfList', { n: '\uE000n', total: '\uE000t' }).split(/(\uE000[nt])/) as part, i (i)}
                        {#if part === '\uE000n'}
                            <button
                                type="button"
                                class="count-link"
                                data-testid="count-blunders-list"
                                onclick={() => showLibrary('blunders-list')}
                                title={$t('statusBar.countBlundersListOnlyTitle', { n: $listBlunderCountStore, mp: $libraryCountsStore.blunderThresholdMP })}
                            >
                                {$listBlunderCountStore}
                            </button>
                        {:else if part === '\uE000t'}
                            <button
                                type="button"
                                class="count-link"
                                data-testid="count-blunders-total"
                                onclick={() => showLibrary('blunders')}
                                title={$t('statusBar.countBlundersTotalTitle', { total: $libraryCountsStore.blunders, mp: $libraryCountsStore.blunderThresholdMP })}
                            >
                                {formatCount($libraryCountsStore.blunders)}
                            </button>
                        {:else}{part}{/if}
                    {/each}
                </span>
            {:else}
                <button
                    type="button"
                    class="count-link"
                    data-testid="count-blunders-total"
                    onclick={() => showLibrary('blunders')}
                    title={$libraryCountsStore.blunders == null ? $t('statusBar.countBlundersUncounted') : $t('statusBar.countBlundersTitle', { mp: $libraryCountsStore.blunderThresholdMP })}
                >
                    {$t('statusBar.countBlunders', { n: formatCount($libraryCountsStore.blunders) })}
                </button>
            {/if}
            <span class="count-sep">·</span>
            <button type="button" class="count-link" onclick={() => showLibrary('matches')} title={$t('statusBar.countMatchesTitle')}>
                {$t('statusBar.countMatches', { n: formatCount($libraryCountsStore.matches, $libraryCountsStore.approximate?.matches) })}
            </button>
        </span>
    {/if}
</div>

<style>
    .watch-import-chip {
        display: inline-flex;
        align-items: center;
        gap: 0.4em;
        margin-left: 0.8em;
        white-space: nowrap;
    }

    .watch-import-action {
        cursor: pointer;
    }

    .transcription-prompt {
        color: var(--color-text);
    }

    /* Une réponse, pas une alerte : elle dit qu'un geste n'avait rien à faire,
       ce qui est une information ordinaire. */
    .transcription-assist-chip {
        border: none;
        background: none;
        padding: 0 var(--space-1);
        font: inherit;
        color: var(--color-primary);
        cursor: pointer;
        white-space: nowrap;
    }

    .transcription-notice {
        color: var(--color-text-muted);
        font-style: italic;
    }

    .transcription-resume-chip {
        display: inline-flex;
        align-items: center;
        gap: 0.4em;
        margin-left: 0.8em;
        white-space: nowrap;
    }

    .transcription-resume-action {
        cursor: pointer;
    }

    .library-counts {
        display: inline-flex;
        align-items: center;
        gap: 0.25em;
        margin-left: 0.8em;
        white-space: nowrap;
        color: var(--color-text-muted);
    }

    /* Pas de `font: inherit` : style.css le pose déjà (ADR-0008), la garde interdit de le répéter. */
    .count-link {
        background: none;
        border: none;
        padding: 0;
        color: inherit;
        cursor: pointer;
        text-decoration: underline dotted;
    }

    .count-link:hover {
        color: var(--color-primary);
    }

    .count-sep {
        opacity: 0.6;
    }

    .status-bar {
        display: flex;
        align-items: center;
        background: var(--color-surface-alt);
        border-top: 1px solid var(--color-border);
        padding: 2px 0;
        flex-shrink: 0;
        width: 100%;
        font-size: var(--font-size-base);
        font-family: var(--font-family-ui);
        gap: 0;
        user-select: none;
        height: 22px;
    }

    .info-message {
        flex: 1;
        padding: 0 10px;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        color: var(--color-text-muted);
        font-size: var(--font-size-base);
        line-height: 22px;
    }

    .jobs-chip {
        display: flex;
        align-items: center;
        gap: 6px;
        padding: 0 10px;
        flex-shrink: 0;
        background: none;
        border: none;
        border-left: 1px solid var(--color-border);
        font-variant-numeric: tabular-nums;
        color: var(--color-text-muted);
        font-size: var(--font-size-small);
        line-height: 22px;
        white-space: nowrap;
        cursor: pointer;
    }

    .jobs-chip:hover {
        color: var(--color-primary);
    }

    .jobs-chip-bar {
        width: 6em;
    }

    .jobs-chip-yielded {
        font-style: italic;
    }

    .position-info {
        padding: 0 10px;
        flex-shrink: 0;
        font-variant-numeric: tabular-nums;
        color: var(--color-text-muted);
        font-size: var(--font-size-base);
        border-left: 1px solid var(--color-border);
        line-height: 22px;
    }

    .command-input-row {
        position: relative;
        flex: 1;
        display: flex;
        align-items: center;
        padding: 0 6px;
        min-width: 0;
    }

    /* The status bar sits at the bottom, so the dropdown opens upwards. */
    .command-suggestions {
        position: absolute;
        bottom: 100%;
        left: 6px;
        margin: 0 0 2px 0;
        padding: 0;
        list-style: none;
        min-width: 220px;
        max-height: 220px;
        overflow-y: auto;
        background-color: var(--color-surface);
        border: 1px solid var(--color-border);
        border-radius: 2px;
        box-shadow: var(--shadow-elevated);
        z-index: 1100;
    }

    .command-suggestions li {
        display: flex;
        justify-content: space-between;
        align-items: baseline;
        gap: 12px;
        padding: 4px 10px;
        font-size: var(--font-size-base);
        cursor: pointer;
    }

    .command-suggestions li.selected {
        background-color: color-mix(in srgb, var(--color-primary) 12%, var(--color-surface));
    }

    .command-suggestions li:hover {
        background-color: var(--color-surface-alt);
    }

    .cmd-name {
        font-family: var(--font-family-mono);
        font-weight: 600;
        color: var(--color-text);
    }

    .cmd-aliases {
        font-family: var(--font-family-mono);
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }

    .prompt-char {
        color: var(--color-primary);
        font-weight: bold;
        margin-right: 4px;
        font-family: var(--font-family-mono);
        font-size: var(--font-size-base);
        line-height: 22px;
    }

    .command-input {
        flex: 1;
        background: transparent;
        border: none;
        outline: none;
        color: var(--color-text);
        font-family: var(--font-family-mono);
        font-size: var(--font-size-base);
        padding: 0;
        line-height: 22px;
        height: 22px;
    }

    .command-input::placeholder {
        color: var(--color-text-muted);
    }
</style>
