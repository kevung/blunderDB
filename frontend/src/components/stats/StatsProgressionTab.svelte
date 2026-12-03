<script>
    import { loadPositionsFromTournament, loadPositionsFromMatch, openTournamentInPanel, openMatchInPanel } from '../../services/positionLoader.js';
    import { t, translate } from '../../i18n/index.js';
    import { formatIsoDay, formatUtcDay, formatNumber, parseIsoDayUtc } from '../../utils/format.js';
    import { mwc7Percent } from '../../utils/mwc7.js';
    import LineChart from './charts/LineChart.svelte';
    import ScatterChart from './charts/ScatterChart.svelte';
    import ContextMenu from '../ContextMenu.svelte';
    import { GRADE_BANDS, bandForPR, makeGradeBandPlugin } from './gradeBands.js';
    import { loadGoal, saveGoal, clearGoal, suggestTarget, trend, bandKeyForPR } from '../../services/goalService.js';
    import { chartPalette } from './charts/palette.js';

    /** @type {{ result: import('../../stores/statsStore.js').StatsResult|null, metric: string }} */
    let { result = null, metric = 'pr' } = $props();

    // ── Context menu ──────────────────────────────────────────────────────────
    /** @type {{ x: number, y: number, items: Array<{ label: string, onClick: () => void }> } | null} */
    let contextMenu = $state(null);

    function showMenu(/** @type {{ clientX?: number, clientY?: number } | null | undefined} */ nativeEvent, /** @type {Array<{ label: string, onClick: () => void }>} */ items) {
        const x = nativeEvent?.clientX ?? 0;
        const y = nativeEvent?.clientY ?? 0;
        contextMenu = { x, y, items };
    }

    // ── Grade-band plugin (shared instance for both charts) ───────────────────
    const gradeBandPlugin = makeGradeBandPlugin(GRADE_BANDS);

    // ── Derived data ──────────────────────────────────────────────────────────
    let tournaments = $derived(result?.PerTournament ?? []);
    // An undated match has no place on a time axis: left out rather than drawn at 1970.
    let matches = $derived((result?.PerMatch ?? []).filter((/** @type {any} */ m) => parseIsoDayUtc(m.Date) != null));

    // Objectif de progression : une cible, une échéance, une tendance — rien de plus.
    let goal = $state(/** @type {{target: number, weeks: number, setAt: string} | null} */ (null));
    let editingGoal = $state(false);
    let goalTarget = $state(5);
    let goalWeeks = $state(12);

    $effect(() => {
        void loadGoal().then((g) => {
            goal = g;
            if (g) {
                goalTarget = g.target;
                goalWeeks = g.weeks;
            }
        });
    });

    /** La série chronologique sur laquelle la tendance se calcule. */
    let goalSeries = $derived(matches.map((m) => m.PR).filter((v) => Number.isFinite(v) && v > 0));
    let currentPR = $derived(goalSeries.length > 0 ? goalSeries[goalSeries.length - 1] : (result?.PRGlobal ?? 0));

    // Rythme de jeu inconnu : projection sur la moitié de la série, affichée
    // comme une tendance, pas une prédiction.
    let goalTrend = $derived(trend(goalSeries, Math.max(1, Math.round(goalSeries.length / 2))));

    let goalLineY = $derived(goal ? goal.target : null);
    let goalReached = $derived(goal && currentPR > 0 && currentPR <= goal.target);

    /** Le message du dernier enregistrement refusé, vide sinon. */
    let goalError = $state('');

    async function applyGoal() {
        try {
            goal = await saveGoal(Number(goalTarget), Number(goalWeeks));
            goalError = '';
            editingGoal = false;
        } catch (err) {
            goalError = `${translate('stats.goalError')} : ${/** @type {{ message?: string } | null | undefined} */ (err)?.message ?? err}`;
        }
    }

    async function removeGoal() {
        try {
            await clearGoal();
            goal = null;
            goalError = '';
            editingGoal = false;
        } catch (err) {
            goalError = `${translate('stats.goalError')} : ${/** @type {{ message?: string } | null | undefined} */ (err)?.message ?? err}`;
        }
    }

    function proposeTarget() {
        const suggested = suggestTarget(currentPR);
        if (suggested != null) goalTarget = suggested;
    }

    // ── Tournament line chart ─────────────────────────────────────────────────
    let tourLabels = $derived(tournaments.map((tour) => truncateLabel(tour.Name)));

    let tourDatasets = $derived([
        {
            label: metricLabel(),
            data: tournaments.map((tour) => metricValue(tour)),
            borderColor: $chartPalette.primary,
            backgroundColor: $chartPalette.primaryAlpha,
            tension: 0.3,
            pointRadius: 5,
            pointHoverRadius: 7,
            fill: false
        }
    ]);

    const tourChartOptions = {
        plugins: { legend: { display: false } },
        scales: {
            y: { beginAtZero: true, title: { display: false } }
        }
    };

    function handleTourClick(/** @type {number} */ dataIndex, /** @type {number} */ _dsIdx, /** @type {{ clientX?: number, clientY?: number } | null | undefined} */ nativeEvent) {
        const tour = tournaments[dataIndex];
        if (!tour) return;
        showMenu(nativeEvent, [
            { label: translate('stats.openTournament'), onClick: () => openTournamentInPanel(tour.ID) },
            { label: translate('stats.openPositions'), onClick: () => loadPositionsFromTournament(tour.ID) }
        ]);
    }

    // ── Match scatter chart ───────────────────────────────────────────────────
    let matchDatasets = $derived([
        {
            label: metric === 'mwc7' ? metricLabel() : metric === 'pr' ? 'PR per match' : 'MWC loss per match',
            data: matches.map((m) => ({
                x: /** @type {number} */ (parseIsoDayUtc(m.Date)),
                y: metricValue(m)
            })),
            backgroundColor: $chartPalette.primaryAlpha,
            borderColor: $chartPalette.primary,
            pointRadius: matches.map((m) => clampRadius(m.NumDecisions)),
            pointHoverRadius: matches.map((m) => clampRadius(m.NumDecisions) + 2)
        },
        // La cible, tracée sur toute la période : l'objectif est en PR, la
        // ligne n'a de sens que dans cette métrique.
        ...(goalLineY != null && metric === 'pr' && matches.length > 0
            ? [
                  {
                      label: translate('stats.goalTitle'),
                      data: [
                          { x: /** @type {number} */ (parseIsoDayUtc(matches[0].Date)), y: goalLineY },
                          { x: /** @type {number} */ (parseIsoDayUtc(matches[matches.length - 1].Date)), y: goalLineY }
                      ],
                      showLine: true,
                      borderColor: $chartPalette.primary,
                      borderDash: [6, 4],
                      borderWidth: 1.5,
                      pointRadius: 0,
                      pointHoverRadius: 0,
                      pointHitRadius: 0
                  }
              ]
            : [])
    ]);

    const scatterChartOptions = {
        plugins: { legend: { display: false } },
        scales: {
            x: {
                type: 'linear',
                ticks: {
                    callback: (/** @type {number} */ v) => fmtTimestamp(v)
                }
            },
            y: { beginAtZero: true }
        }
    };

    function handleMatchClick(/** @type {number} */ dataIndex, /** @type {number} */ _dsIdx, /** @type {{ clientX?: number, clientY?: number } | null | undefined} */ nativeEvent) {
        const m = _dsIdx === 0 ? matches[dataIndex] : undefined;
        if (!m) return;
        showMenu(nativeEvent, [
            { label: translate('stats.openMatch'), onClick: () => openMatchInPanel(m.ID) },
            { label: translate('stats.openPositions'), onClick: () => loadPositionsFromMatch(m.ID) }
        ]);
    }

    // ── Helpers ───────────────────────────────────────────────────────────────
    function truncateLabel(/** @type {string} */ name, max = 22) {
        if (!name) return '';
        return name.length > max ? name.slice(0, max - 1) + '…' : name;
    }

    function clampRadius(/** @type {number} */ n) {
        return Math.max(4, Math.min(12, 4 + (n / 500) * 8));
    }

    function fmtTimestamp(/** @type {number} */ ms) {
        if (!ms) return '';
        return formatUtcDay(ms);
    }

    function fmtDate(/** @type {string} */ dateStr) {
        return formatIsoDay(dateStr);
    }

    /**
     * The plotted value of a tournament or match row; null (point skipped) for an unavailable 7-point figure.
     * @param {any} row
     */
    function metricValue(row) {
        if (metric === 'pr') return row.PR;
        if (metric === 'mwc7') return mwc7Percent(row.MWC7);
        return row.MWC;
    }

    function fmtVal(/** @type {number | null | undefined} */ v) {
        if (v == null || isNaN(v)) return '—';
        if (metric === 'mwc7') return formatNumber(v, { minimumFractionDigits: 1, maximumFractionDigits: 1 }) + ' %';
        return metric === 'pr' ? v.toFixed(2) : (v * 100).toFixed(2) + '%';
    }

    function metricLabel() {
        if (metric === 'mwc7') return translate('mwc7.name');
        return metric === 'pr' ? 'PR' : 'MWC loss';
    }

    function yAxisLabel() {
        return metricLabel();
    }
</script>

<!-- L'objectif se règle et se lit au-dessus des courbes : c'est la question
     qu'on se pose en les regardant. -->
<section class="goal">
    {#if goal && !editingGoal}
        <p class="goal-line">
            <b>{$t('stats.goalTitle')}</b>
            {$t('stats.goalStated', { target: goal.target.toFixed(1), weeks: goal.weeks, band: $t(`stats.grade.${bandKeyForPR(goal.target)}`) })}
            <button class="goal-btn" onclick={() => (editingGoal = true)}>{$t('common.edit')}</button>
            <button class="goal-btn" onclick={removeGoal}>{$t('common.delete')}</button>
        </p>
        {#if currentPR > 0}
            <p class="goal-note">
                {#if goalReached}
                    {$t('stats.goalReached', { pr: currentPR.toFixed(2) })}
                {:else if goalTrend}
                    {$t('stats.goalTrend', { pr: currentPR.toFixed(2), projected: goalTrend.projected.toFixed(2), target: goal.target.toFixed(1) })}
                {:else}
                    {$t('stats.goalNoTrend', { pr: currentPR.toFixed(2) })}
                {/if}
            </p>
        {/if}
    {:else if editingGoal}
        {#if goalError}<p class="goal-note goal-error" role="alert">{goalError}</p>{/if}
        <p class="goal-line">
            <label for="goal-target">{$t('stats.goalTarget')}</label>
            <input id="goal-target" type="number" step="0.1" min="0" max="30" bind:value={goalTarget} class="goal-input" />
            <label for="goal-weeks">{$t('stats.goalWeeks')}</label>
            <input id="goal-weeks" type="number" step="1" min="1" max="104" bind:value={goalWeeks} class="goal-input" />
            <button class="goal-btn" onclick={proposeTarget}>{$t('stats.goalPropose')}</button>
            <button class="goal-btn" onclick={applyGoal}>{$t('common.apply')}</button>
            <button class="goal-btn" onclick={() => (editingGoal = false)}>{$t('common.cancel')}</button>
        </p>
    {:else}
        <p class="goal-line">
            <button class="goal-btn" onclick={() => (editingGoal = true)}>{$t('stats.goalSet')}</button>
        </p>
    {/if}
</section>

{#if !result || (tournaments.length === 0 && matches.length === 0)}
    <!-- ── Empty state ──────────────────────────────────────────────────────── -->
    <p class="empty-state">{$t('stats.noProgressionData')}</p>
{:else}
    <!-- ── Tournament line chart ────────────────────────────────────────────── -->
    {#if tournaments.length > 0}
        <section class="chart-section">
            <h3 class="section-title">{$t('stats.prPerTournament', { metric: yAxisLabel() })}</h3>

            {#if tournaments.length === 1}
                <!-- Single-tournament: show a card instead of a 1-point curve -->
                {@const tourn = tournaments[0]}
                <div class="single-card">
                    <span class="single-value">{fmtVal(metricValue(tourn))}</span>
                    <span class="single-label">{tourn.Name || $t('stats.tournament')}</span>
                    <span class="single-meta">{fmtDate(tourn.Date)} · {tourn.NumDecisions} {$t('stats.decisions')}</span>
                    {#if metric === 'pr'}
                        <span class="single-grade">{$t(`stats.grade.${bandForPR(tourn.PR).key}`)}</span>
                    {/if}
                    <div class="single-actions">
                        <button onclick={() => openTournamentInPanel(tourn.ID)}>{$t('stats.openTournament')}</button>
                        <button onclick={() => loadPositionsFromTournament(tourn.ID)}>{$t('stats.openPositions')}</button>
                    </div>
                </div>
            {:else}
                <div class="chart-wrap">
                    <LineChart labels={tourLabels} datasets={tourDatasets} options={tourChartOptions} plugins={[gradeBandPlugin]} onPointClick={handleTourClick} />
                </div>
            {/if}
        </section>
    {/if}

    <!-- ── Match scatter chart ───────────────────────────────────────────────── -->
    {#if matches.length > 0}
        <section class="chart-section">
            <h3 class="section-title">{$t('stats.prPerMatch', { metric: yAxisLabel() })}</h3>
            <div class="chart-wrap">
                <ScatterChart datasets={matchDatasets} options={scatterChartOptions} plugins={[gradeBandPlugin]} onPointClick={handleMatchClick} />
            </div>
            <p class="chart-hint">{$t('stats.pointSizeHint')}</p>
        </section>
    {/if}

    <!-- ── Grade legend ──────────────────────────────────────────────────────── -->
    <section class="grade-legend">
        {#each GRADE_BANDS as band (band.key)}
            <span class="grade-pill" style="background: color-mix(in srgb, var({band.token}) 25%, var(--color-surface))">
                {$t(`stats.grade.${band.key}`)}
                {#if band.max === Infinity}≥{band.min}{:else}{band.min}–{band.max}{/if}
            </span>
        {/each}
    </section>
{/if}

<!-- ── Context menu ──────────────────────────────────────────────────────────── -->
{#if contextMenu}
    <ContextMenu x={contextMenu.x} y={contextMenu.y} items={contextMenu.items} onClose={() => (contextMenu = null)} />
{/if}

<style>
    .goal {
        margin-bottom: 0.6em;
    }

    .goal-line {
        display: flex;
        align-items: baseline;
        flex-wrap: wrap;
        gap: 0.4em;
        margin: 0;
    }

    .goal-note {
        margin: 0.2em 0 0 0;
        color: var(--color-text-muted);
        font-size: var(--font-size-small);
    }

    .goal-error {
        color: var(--color-danger);
    }

    .goal-btn {
        cursor: pointer;
    }

    .goal-input {
        width: 5em;
    }

    /* ── Empty state ── */
    .empty-state {
        color: var(--color-text-muted);
        font-size: var(--font-size-base);
        text-align: center;
        padding: 32px 16px;
    }

    /* ── Chart sections ── */
    .chart-section {
        padding: 8px 12px 4px;
    }

    .section-title {
        margin: 0 0 6px;
        font-size: var(--font-size-small);
        font-weight: 600;
        color: var(--color-text-muted);
        text-transform: uppercase;
        letter-spacing: 0.04em;
    }

    .chart-wrap {
        height: 260px;
        position: relative;
    }

    .chart-hint {
        margin: 3px 0 0;
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        text-align: right;
    }

    /* ── Single tournament card ── */
    .single-card {
        display: flex;
        flex-direction: column;
        gap: 4px;
        padding: 12px 16px;
        background: var(--color-surface-alt);
        border: 1px solid var(--color-border);
        border-radius: 4px;
    }

    .single-value {
        font-size: var(--font-size-stat-figure);
        font-weight: 700;
        font-variant-numeric: tabular-nums;
        color: var(--color-primary);
    }

    .single-label {
        font-size: var(--font-size-base);
        color: var(--color-text);
    }

    .single-meta {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }

    .single-grade {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        font-style: italic;
    }

    .single-actions {
        display: flex;
        gap: 6px;
        margin-top: 4px;
    }

    .single-actions button {
        font-size: var(--font-size-small);
        padding: 3px 8px;
        border: 1px solid var(--color-border);
        border-radius: 3px;
        background: none;
        cursor: pointer;
        color: var(--color-text);
    }

    .single-actions button:hover {
        background: color-mix(in srgb, var(--color-primary) 10%, var(--color-surface));
    }

    /* ── Grade legend ── */
    .grade-legend {
        display: flex;
        flex-wrap: wrap;
        gap: 4px;
        padding: 6px 12px 10px;
    }

    .grade-pill {
        font-size: var(--font-size-small);
        padding: 2px 7px;
        border-radius: 10px;
        color: var(--color-text);
        white-space: nowrap;
    }
</style>
