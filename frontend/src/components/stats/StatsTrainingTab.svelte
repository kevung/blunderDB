<script>
    // L'entraînement dans le temps : le PR du quiz Décision, le PR des matchs
    // réels et la rétention Anki, sur les mêmes fenêtres calendaires. Le PR du
    // quiz est sur l'échelle du PR réel ; la rétention est sur sa propre échelle
    // (axe de droite, en %). Une fenêtre sans échantillon n'a pas de point : un
    // zéro dessiné se lirait comme un résultat parfait.
    import { t } from '../../i18n/index.js';
    import LineChart from './charts/LineChart.svelte';
    import { chartPalette } from './charts/palette.js';
    import PanelTable from '../panels/PanelTable.svelte';
    import { get } from 'svelte/store';
    import { statsFilterStore } from '../../stores/statsStore.js';
    import { loadPositionsFromStatsSelection } from '../../services/positionLoader.js';
    import { narrowToPeriod } from '../../utils/statsWindow.js';
    import CountLink from '../panels/CountLink.svelte';

    /** @type {{ data: { Window: string, Sessions: Array<object>, Periods: Array<object>, Themes?: Array<object> }|null, loading?: boolean, error?: string|null, period?: string }} */
    let { data = null, loading = false, error = null, period = $bindable('week') } = $props();

    let periods = $derived(/** @type {any[]} */ (data?.Periods ?? []));
    let sessions = $derived(data?.Sessions ?? []);
    let themes = $derived(data?.Themes ?? []);

    /** @param {string} theme */
    function themeLabel(theme) {
        const key = `stats.gameType_${theme}`;
        const label = $t(key);
        return label === key ? theme : label;
    }

    /** A period's match decisions: the current filter, narrowed to the period's days. */
    function openMatchDecisions(/** @type {string} */ start) {
        const f = narrowToPeriod(get(statsFilterStore), start, data?.Window ?? period);
        loadPositionsFromStatsSelection(f, { Kind: 'all', OnlyWithError: false });
    }

    const orNull = (/** @type {number} */ count, /** @type {number} */ value) => (count > 0 ? value : null);

    let labels = $derived(periods.map((p) => p.Start));
    let datasets = $derived([
        {
            label: $t('stats.trainingMatchPR'),
            data: periods.map((p) => orNull(p.MatchDecisions, p.MatchPR)),
            borderColor: $chartPalette.primary,
            backgroundColor: $chartPalette.primary,
            tension: 0.3,
            spanGaps: true,
            yAxisID: 'y'
        },
        {
            label: $t('stats.trainingQuizPR'),
            data: periods.map((p) => orNull(p.QuizDecisions, p.QuizPR)),
            borderColor: $chartPalette.series2,
            backgroundColor: $chartPalette.series2,
            borderDash: [6, 4],
            tension: 0.3,
            spanGaps: true,
            yAxisID: 'y'
        },
        {
            label: $t('stats.trainingRetention'),
            data: periods.map((p) => orNull(p.AnkiReviews, Math.round(p.AnkiRetention * 1000) / 10)),
            borderColor: $chartPalette.series3,
            backgroundColor: $chartPalette.series3,
            borderDash: [2, 3],
            tension: 0.3,
            spanGaps: true,
            yAxisID: 'y1'
        }
    ]);

    const options = {
        scales: {
            y: { beginAtZero: true, position: 'left' },
            y1: { min: 0, max: 100, position: 'right', grid: { drawOnChartArea: false } }
        }
    };

    const fmt = (/** @type {number} */ count, /** @type {number} */ value, digits = 2) => (count > 0 ? value.toFixed(digits) : '–');

    /** @param {any} th */
    const lastPeriod = (th) => th.Periods[th.Periods.length - 1];

    const periodColumns = $derived([
        { key: 'period', label: $t('stats.trainingPeriod'), sortable: true, filter: /** @type {const} */ ('text'), value: (/** @type {any} */ p) => p.Start },
        { key: 'quiz', label: $t('stats.trainingQuizPR'), sortable: true, align: 'right', filter: /** @type {const} */ ('number'), value: (/** @type {any} */ p) => orNull(p.QuizDecisions, p.QuizPR) },
        {
            key: 'match',
            label: $t('stats.trainingMatchPR'),
            sortable: true,
            align: 'right',
            filter: /** @type {const} */ ('number'),
            value: (/** @type {any} */ p) => orNull(p.MatchDecisions, p.MatchPR)
        },
        {
            key: 'retention',
            label: $t('stats.trainingRetention'),
            sortable: true,
            defaultDir: 'desc',
            align: 'right',
            filter: /** @type {const} */ ('number'),
            value: (/** @type {any} */ p) => orNull(p.AnkiReviews, p.AnkiRetention * 100)
        }
    ]);

    const themeColumns = $derived([
        { key: 'theme', label: $t('stats.trainingTheme'), sortable: true, filter: /** @type {const} */ ('text'), value: (/** @type {any} */ th) => themeLabel(th.Theme) },
        { key: 'quiz', label: $t('stats.trainingQuizPR'), sortable: true, align: 'right', filter: /** @type {const} */ ('number'), value: (/** @type {any} */ th) => th.PR },
        { key: 'last', label: $t('stats.trainingPeriod'), sortable: true, align: 'right', filter: /** @type {const} */ ('number'), value: (/** @type {any} */ th) => lastPeriod(th)?.PR ?? null }
    ]);
</script>

<section class="chart-section training">
    <h3 class="section-title">{$t('stats.trainingTitle')}</h3>
    <p class="hint">{$t('stats.trainingHint')}</p>
    <div class="window" role="group" aria-label={$t('stats.trainingWindow')}>
        <button type="button" class="window-btn" class:active={period === 'week'} aria-pressed={period === 'week'} onclick={() => (period = 'week')}>{$t('stats.trainingWeek')}</button>
        <button type="button" class="window-btn" class:active={period === 'month'} aria-pressed={period === 'month'} onclick={() => (period = 'month')}>{$t('stats.trainingMonth')}</button>
    </div>
    {#if loading}
        <p class="empty-subsection">{$t('stats.loading')}</p>
    {:else if error}
        <p class="empty-subsection">{error}</p>
    {:else if periods.length === 0}
        <p class="empty-subsection">{$t('stats.trainingEmpty')}</p>
    {:else}
        <div class="chart-wrap">
            <LineChart {labels} {datasets} {options} />
        </div>
        <PanelTable viewId="stats.training.periods" rows={periods} rowKey={(p) => p.Start} columns={periodColumns}>
            {#snippet cells(/** @type {any} */ p)}
                <td>{p.Start}</td>
                <td class="align-right">{fmt(p.QuizDecisions, p.QuizPR)} <span class="count">({p.QuizDecisions})</span></td>
                <td class="align-right"
                    >{fmt(p.MatchDecisions, p.MatchPR)}
                    <span class="count"
                        >({#if p.MatchDecisions > 0}<CountLink label={String(p.MatchDecisions)} onclick={() => openMatchDecisions(p.Start)} />{:else}0{/if})</span
                    ></td
                >
                <td class="align-right">{p.AnkiReviews > 0 ? `${(p.AnkiRetention * 100).toFixed(1)} %` : '–'} <span class="count">({p.AnkiReviews})</span></td>
            {/snippet}
        </PanelTable>
        <p class="hint">{$t('stats.trainingSessions', { n: sessions.length })}</p>
        {#if themes.length > 0}
            <h3 class="section-title">{$t('stats.trainingThemes')}</h3>
            <p class="hint">{$t('stats.trainingThemesHint')}</p>
            <PanelTable viewId="stats.training.themes" class="themes" rows={themes} rowKey={(th) => th.Theme} columns={themeColumns}>
                {#snippet cells(/** @type {any} */ th)}
                    {@const last = lastPeriod(th)}
                    <td>{themeLabel(th.Theme)}</td>
                    <td class="align-right">{th.PR.toFixed(2)} <span class="count">({th.Decisions})</span></td>
                    <td class="align-right">{last ? `${last.PR.toFixed(2)} (${last.Decisions}) · ${last.Start}` : '–'}</td>
                {/snippet}
            </PanelTable>
        {/if}
    {/if}
</section>

<style>
    .chart-section {
        padding: 12px 16px 0;
    }

    .section-title {
        font-size: var(--font-size-small);
        font-weight: 600;
        color: var(--color-text-muted);
        text-transform: uppercase;
        letter-spacing: 0.05em;
        margin: 0 0 8px;
    }

    .hint {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        margin: 0 0 8px;
    }

    .window {
        display: flex;
        gap: 4px;
        margin-bottom: 8px;
    }

    .window-btn {
        font-size: var(--font-size-small);
        padding: 2px 10px;
        cursor: pointer;
    }

    .window-btn.active {
        font-weight: 600;
    }

    .chart-wrap {
        position: relative;
        height: 260px;
        margin-bottom: 12px;
    }

    .empty-subsection {
        color: var(--color-text-muted);
        font-size: var(--font-size-base);
        text-align: center;
        padding: 12px 16px;
        margin: 0;
        font-style: italic;
    }

    .count {
        color: var(--color-text-muted);
        font-size: var(--font-size-small);
    }
</style>
