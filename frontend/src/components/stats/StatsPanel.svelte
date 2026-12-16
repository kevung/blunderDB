<script>
    import { refreshCategories } from './stores/categoriesStore.js';
    import { logger } from '../../utils/logger.js';
    import {
        statsFilterStore,
        statsResultStore,
        statsLoadingStore,
        statsMetricStore,
        statsInvalidationKeyStore,
        refreshStats,
        playerTableStore,
        playerTableLoadingStore,
        refreshPlayerTable,
        recurringErrorsStore,
        recurringErrorsLoadingStore,
        recurringErrorsErrorStore,
        refreshRecurringErrors,
        refreshStudyPlan,
        refreshStudyLoop,
        trainingStatsStore,
        trainingStatsLoadingStore,
        trainingStatsErrorStore,
        trainingWindowStore,
        refreshTrainingStats,
        statsTabStore
    } from '../../stores/statsStore.js';
    import { activeTabStore, configInitialTabStore, openModal, MODAL } from '../../stores/uiStore.js';
    import { maintenanceEndedStore, maintenanceStore, STATS_MATCHES } from '../../stores/maintenanceStore.js';
    import { MaintenanceStatus } from '../../../wailsjs/go/database/Database.js';
    import CountLink from '../panels/CountLink.svelte';
    import { databaseLoadedStore } from '../../stores/databaseStore.js';
    import { t } from '../../i18n/index.js';
    import { exportHTMLReport } from '../../services/reportService.js';
    import StatsFilterBar from './StatsFilterBar.svelte';
    import StatsDashboardTab from './StatsDashboardTab.svelte';
    import StatsProgressionTab from './StatsProgressionTab.svelte';
    import StatsErrorsTab from './StatsErrorsTab.svelte';
    import StatsBreakdownsTab from './StatsBreakdownsTab.svelte';
    import StatsPlayersTab from './StatsPlayersTab.svelte';
    import StatsTrainingTab from './StatsTrainingTab.svelte';
    import StatsCorpusTab from './StatsCorpusTab.svelte';
    import EmptyState from '../panels/EmptyState.svelte';

    /** No match imported yet: the filter bar reports it, the match-based tabs show it. */
    let dbEmpty = $state(false);

    $effect(() => {
        const filter = $statsFilterStore;
        const key = $statsInvalidationKeyStore;
        if (!$databaseLoadedStore) return;
        logger.perf('StatsPanel:refreshStats', () => refreshStats(filter, key));
    });

    // Matches without match_stats are computed on the first read, slowly on a large library:
    // their count leads to the Maintenance line that fills them all at once.
    let matchesWithoutStats = $state(0);
    // Only the latest request answers: an older one arriving last would show a stale count.
    let statusSeq = 0;
    $effect(() => {
        $statsInvalidationKeyStore;
        $maintenanceEndedStore;
        if (!$databaseLoadedStore) {
            statusSeq++;
            matchesWithoutStats = 0;
            return;
        }
        const seq = ++statusSeq;
        MaintenanceStatus()
            .then((lines) => {
                if (seq !== statusSeq) return;
                const line = (lines ?? []).find((l) => l.kind === 'stats.matches');
                matchesWithoutStats = line?.count ?? 0;
            })
            .catch(() => {
                if (seq === statusSeq) matchesWithoutStats = 0;
            });
    });

    function openMaintenance() {
        configInitialTabStore.set('maintenance');
        openModal(MODAL.CONFIG);
    }

    // The players table is fetched only while its tab is open: it is a
    // whole-database aggregate, and computing it behind the other three tabs
    // would make every filter change pay for a table nobody is looking at.
    // While the match statistics fill, the table waits for them: read now, it would compute the
    // rest of the library itself, in one hold, beside the fill.
    let statsFilling = $derived($maintenanceStore?.kind === STATS_MATCHES ? $maintenanceStore : null);
    $effect(() => {
        const filter = $statsFilterStore;
        const key = $statsInvalidationKeyStore;
        if (!$databaseLoadedStore || $statsTabStore !== 'players' || statsFilling) return;
        logger.perf('StatsPanel:refreshPlayerTable', () => refreshPlayerTable(filter, key));
    });

    // The recurring errors replay each error's analysis: fetched only while
    // the Errors tab, the one that shows them, is open.
    $effect(() => {
        const filter = $statsFilterStore;
        const key = $statsInvalidationKeyStore;
        if (!$databaseLoadedStore || $statsTabStore !== 'errors') return;
        logger.perf('StatsPanel:refreshRecurringErrors', () => refreshRecurringErrors(filter, key));
    });

    // The study plan replays each error's analysis too: fetched only while the
    // dashboard, the one that shows it, is open.
    $effect(() => {
        const filter = $statsFilterStore;
        const key = $statsInvalidationKeyStore;
        if (!$databaseLoadedStore || $statsTabStore !== 'dashboard') return;
        logger.perf('StatsPanel:refreshStudyPlan', () => refreshStudyPlan(filter, key));
    });

    // The measurable categories read every counted decision's board: fetched only while the
    // dashboard (the list) or the breakdowns (the matrix) are open.
    $effect(() => {
        const filter = $statsFilterStore;
        const key = $statsInvalidationKeyStore;
        if (!$databaseLoadedStore || ($statsTabStore !== 'dashboard' && $statsTabStore !== 'breakdowns')) return;
        logger.perf('StatsPanel:refreshCategories', () => refreshCategories(filter, key));
    });

    // Before/after the study and the signed biases replay analyses as well (ADR-0079).
    $effect(() => {
        const filter = $statsFilterStore;
        const key = $statsInvalidationKeyStore;
        if (!$databaseLoadedStore || $statsTabStore !== 'dashboard') return;
        logger.perf('StatsPanel:refreshStudyLoop', () => refreshStudyLoop(filter, key));
    });

    // The training series read three journals: fetched only while their tab is open.
    $effect(() => {
        const filter = $statsFilterStore;
        const key = $statsInvalidationKeyStore;
        const windowKind = $trainingWindowStore;
        if (!$databaseLoadedStore || $statsTabStore !== 'training') return;
        logger.perf('StatsPanel:refreshTrainingStats', () => refreshTrainingStats(filter, key, windowKind));
    });

    /** Follow a player from the table into their own dashboard. */
    function showPlayerDashboard() {
        $statsTabStore = 'dashboard';
    }

    function handleClose() {
        activeTabStore.set('analysis');
    }
</script>

<section class="stats-panel" aria-label={$t('stats.title')}>
    <header class="stats-header">
        <h2 class="stats-title">{$t('stats.title')}</h2>
        <div class="metric-toggle" role="group" aria-label={$t('stats.metricLabel')}>
            <button class="metric-btn" class:active={$statsMetricStore === 'pr'} onclick={() => statsMetricStore.set('pr')} aria-pressed={$statsMetricStore === 'pr'}>{$t('stats.metricPR')}</button>
            <button class="metric-btn" class:active={$statsMetricStore === 'mwc'} onclick={() => statsMetricStore.set('mwc')} aria-pressed={$statsMetricStore === 'mwc'}>
                {$t('stats.metricMWC')}
            </button>
            <button class="metric-btn" class:active={$statsMetricStore === 'mwc7'} onclick={() => statsMetricStore.set('mwc7')} aria-pressed={$statsMetricStore === 'mwc7'} title={$t('mwc7.name')}>
                {$t('mwc7.short')}
            </button>
        </div>
        <span class="spacer"></span>
        {#if matchesWithoutStats > 0}
            <CountLink label={$t('maintenance.statsMissing', { n: matchesWithoutStats })} onclick={openMaintenance} title={$t('maintenance.title')} testid="stats-missing-match-stats" />
        {/if}
        <!-- Le rapport porte le filtre courant, donc il vit là où le
             filtre se règle. -->
        <button class="report-btn" onclick={() => exportHTMLReport()}>{$t('report.action')}</button>
        <button class="close-btn" onclick={handleClose} aria-label={$t('stats.closePanel')}>✕</button>
    </header>

    <StatsFilterBar playersTab={$statsTabStore === 'players'} bind:dbEmpty />

    <div class="tabs" role="tablist">
        <button class="tab-btn" class:active={$statsTabStore === 'dashboard'} role="tab" aria-selected={$statsTabStore === 'dashboard'} onclick={() => ($statsTabStore = 'dashboard')}>
            {$t('stats.tabDashboard')}
        </button>
        <button class="tab-btn" class:active={$statsTabStore === 'progression'} role="tab" aria-selected={$statsTabStore === 'progression'} onclick={() => ($statsTabStore = 'progression')}>
            {$t('stats.tabProgression')}
        </button>
        <button class="tab-btn" class:active={$statsTabStore === 'errors'} role="tab" aria-selected={$statsTabStore === 'errors'} onclick={() => ($statsTabStore = 'errors')}>
            {$t('stats.tabErrors')}
        </button>
        <button class="tab-btn" class:active={$statsTabStore === 'training'} role="tab" aria-selected={$statsTabStore === 'training'} onclick={() => ($statsTabStore = 'training')}>
            {$t('stats.tabTraining')}
        </button>
        <button class="tab-btn" class:active={$statsTabStore === 'breakdowns'} role="tab" aria-selected={$statsTabStore === 'breakdowns'} onclick={() => ($statsTabStore = 'breakdowns')}>
            {$t('stats.tabBreakdowns')}
        </button>
        <button class="tab-btn" class:active={$statsTabStore === 'players'} role="tab" aria-selected={$statsTabStore === 'players'} onclick={() => ($statsTabStore = 'players')}>
            {$t('stats.tabPlayers')}
        </button>
        <button class="tab-btn" class:active={$statsTabStore === 'corpus'} role="tab" aria-selected={$statsTabStore === 'corpus'} onclick={() => ($statsTabStore = 'corpus')}>
            {$t('stats.tabCorpus')}
        </button>
    </div>

    <div class="tab-content" role="tabpanel">
        <!-- Le corpus calcule à la demande : il ne dépend pas du calcul du tableau de bord. -->
        {#if $statsTabStore === 'corpus'}
            <StatsCorpusTab filter={$statsFilterStore} />
        {:else if dbEmpty && $statsTabStore !== 'training'}
            <!-- The training tab reads the quizzes, not the matches: it has something to show. -->
            <EmptyState text={$t('match.noMatchesImported')} />
        {:else if $statsLoadingStore}
            <p class="loading-msg">{$t('stats.loading')}</p>
        {:else if $statsTabStore === 'dashboard'}
            <StatsDashboardTab result={$statsResultStore} metric={$statsMetricStore} />
        {:else if $statsTabStore === 'progression'}
            <StatsProgressionTab result={$statsResultStore} metric={$statsMetricStore} />
        {:else if $statsTabStore === 'errors'}
            <StatsErrorsTab
                result={$statsResultStore}
                metric={$statsMetricStore}
                recurring={$recurringErrorsStore}
                recurringLoading={$recurringErrorsLoadingStore}
                recurringError={$recurringErrorsErrorStore}
            />
        {:else if $statsTabStore === 'training'}
            <StatsTrainingTab data={$trainingStatsStore} loading={$trainingStatsLoadingStore} error={$trainingStatsErrorStore} bind:period={$trainingWindowStore} />
        {:else if $statsTabStore === 'breakdowns'}
            <StatsBreakdownsTab result={$statsResultStore} />
        {:else if $statsTabStore === 'players'}
            {#if statsFilling}
                <p class="loading-msg" data-testid="players-wait-fill">
                    {$t('maintenance.line_stats_matches')}
                    {statsFilling.total > 0 ? `${statsFilling.done}/${statsFilling.total}` : '…'}
                </p>
            {:else if $playerTableLoadingStore}
                <p class="loading-msg">{$t('stats.loading')}</p>
            {:else}
                <StatsPlayersTab rows={$playerTableStore} onSelectPlayer={showPlayerDashboard} />
            {/if}
        {/if}
    </div>
</section>

<style>
    .stats-panel {
        display: flex;
        flex-direction: column;
        height: 100%;
        min-height: 0;
        background: var(--color-surface);
        font-size: var(--font-size-base);
    }

    /* The row under the pointer, in every table of the tabs (hand-written, unlike PanelTable's). */
    .stats-panel :global(tbody tr:not(.selected, .spacer, .editing-row):hover) {
        background-color: var(--color-row-hover);
    }

    /* ── Header ── */
    .stats-header {
        display: flex;
        align-items: center;
        gap: 8px;
        padding: 4px 8px;
        border-bottom: 1px solid var(--color-border);
        flex-shrink: 0;
        background: var(--color-surface-alt);
    }

    .stats-title {
        margin: 0;
        font-size: var(--font-size-base);
        font-weight: 600;
        color: var(--color-text);
    }

    /* The title stays at its width (ADR-0085, G2): the metric toggle follows it, the actions
       sit at the right end. */
    .spacer {
        flex: 1;
    }

    /* ── PR / MWC toggle ── */
    .metric-toggle {
        display: flex;
        border: 1px solid var(--color-border);
        border-radius: 3px;
        overflow: hidden;
    }

    .metric-btn {
        background: none;
        border: none;
        padding: 2px 8px;
        font-size: var(--font-size-small);
        cursor: pointer;
        color: var(--color-text-muted);
        transition: background 0.1s;
    }

    .metric-btn:hover {
        background: var(--color-surface-alt);
    }

    .metric-btn.active {
        background: var(--color-primary);
        color: var(--color-surface);
    }

    /* ── Close button ── */
    /* Themed explicitly: the browser's own button colours leave this one under AA in the dark theme. */
    .report-btn {
        cursor: pointer;
        background: var(--color-surface-alt);
        color: var(--color-text);
        border: 1px solid var(--color-border);
        border-radius: 4px;
        padding: 3px 10px;
    }
    .report-btn:hover {
        border-color: var(--color-primary);
    }

    .close-btn {
        background: none;
        border: none;
        cursor: pointer;
        font-size: var(--font-size-base);
        color: var(--color-text-muted);
        padding: 2px 4px;
        line-height: 1;
        border-radius: 2px;
    }

    .close-btn:hover {
        color: var(--color-text);
        background: var(--color-surface-alt);
    }

    /* ── Tab bar ── */
    .tabs {
        display: flex;
        border-bottom: 1px solid var(--color-border);
        flex-shrink: 0;
        background: var(--color-surface-alt);
    }

    .tab-btn {
        background: none;
        border: none;
        border-bottom: 2px solid transparent;
        padding: 5px 12px;
        font-size: var(--font-size-small);
        cursor: pointer;
        color: var(--color-text-muted);
        transition:
            border-color 0.1s,
            color 0.1s;
    }

    .tab-btn:hover {
        color: color-mix(in srgb, var(--color-primary) 80%, var(--color-text));
    }

    .tab-btn.active {
        border-bottom-color: var(--color-primary);
        color: color-mix(in srgb, var(--color-primary) 80%, var(--color-text));
        font-weight: 600;
    }

    /* ── Tab content ── */
    .tab-content {
        flex: 1;
        min-height: 0;
        overflow-y: auto;
        /* Let wide stats tables scroll rather than get clipped when the panel
           is a narrow side column. */
        overflow-x: auto;
    }

    .loading-msg {
        color: var(--color-text-muted);
        font-size: var(--font-size-base);
        text-align: center;
        padding: 24px;
    }
</style>
