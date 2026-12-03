<script>
    import { get } from 'svelte/store';
    import { statsFilterStore } from '../../stores/statsStore.js';
    import { loadPositionsFromStatsSelection } from '../../services/positionLoader.js';
    import { t, translate } from '../../i18n/index.js';
    import BarChart from './charts/BarChart.svelte';
    import Histogram from './charts/Histogram.svelte';
    import EmptyState from '../panels/EmptyState.svelte';
    import { chartPalette } from './charts/palette.js';
    import StatsRecurringErrors from './StatsRecurringErrors.svelte';
    import StatsTimeErrors from './StatsTimeErrors.svelte';

    /** @type {{ result: import('../../stores/statsStore.js').StatsResult|null, metric: string, recurring?: any, recurringLoading?: boolean, recurringError?: any }} */
    let { result = null, metric = 'pr', recurring = null, recurringLoading = false, recurringError = null } = $props();

    // ── Derived: summary ──────────────────────────────────────────────────────
    let numDecisions = $derived(result?.Totals?.NumDecisions ?? 0);

    // ── 1. Cube action breakdown ──────────────────────────────────────────────
    let cubeBreakdown = $derived(result?.CubeActionBreakdown ?? []);
    let hasCubeData = $derived(cubeBreakdown.length > 0);

    let cubeLabels = $derived(cubeBreakdown.map((c) => c.Action));

    let cubeDatasets = $derived([
        {
            label: metric === 'pr' ? 'PR' : 'MWC loss',
            data: cubeBreakdown.map((c) => (metric === 'pr' ? c.PR : c.MWC)),
            backgroundColor: $chartPalette.primary,
            borderColor: $chartPalette.primary,
            borderWidth: 1
        }
    ]);

    const cubeChartOptions = {
        plugins: {
            legend: { display: false },
            tooltip: {
                callbacks: {
                    afterBody: (/** @type {any[]} */ items) => {
                        const idx = items[0]?.dataIndex;
                        if (idx == null) return [];
                        const c = cubeBreakdown[idx];
                        if (!c) return [];
                        const rate = blunderRate(c);
                        return [translate('stats.tooltipDecisions', { n: c.NumDecisions }), translate('stats.tooltipBlunders', { n: c.BlunderCount, rate })];
                    }
                }
            }
        },
        scales: { y: { beginAtZero: true } }
    };

    function handleCubeBarClick(/** @type {number} */ dataIndex) {
        const c = cubeBreakdown[dataIndex];
        if (!c) return;
        const filter = get(statsFilterStore);
        loadPositionsFromStatsSelection(filter, {
            Kind: 'cube_action',
            CubeAction: c.Action,
            OnlyWithError: true
        });
    }

    // 1b. Cube error directions: offering and answering are separate rows,
    // since an average would call "late double + wide take" balanced.
    let directions = $derived(result?.CubeDirections ?? null);
    let directionTotal = $derived(
        !directions ? 0 : directions.Offer.Right + directions.Offer.Missed + directions.Offer.Premature + directions.Answer.Right + directions.Answer.WrongPass + directions.Answer.WrongTake
    );

    let directionRows = $derived(
        !directions
            ? []
            : [
                  {
                      axis: $t('stats.cubeAxisOffer'),
                      cells: [
                          { cell: 'offer_right', label: $t('stats.cubeRight'), n: directions.Offer.Right, mp: 0 },
                          {
                              cell: 'offer_missed',
                              label: $t('stats.cubeOfferMissed'),
                              n: directions.Offer.Missed,
                              mp: directions.Offer.MissedMP
                          },
                          {
                              cell: 'offer_premature',
                              label: $t('stats.cubeOfferPremature'),
                              n: directions.Offer.Premature,
                              mp: directions.Offer.PrematureMP
                          }
                      ]
                  },
                  {
                      axis: $t('stats.cubeAxisAnswer'),
                      cells: [
                          { cell: 'answer_right', label: $t('stats.cubeRight'), n: directions.Answer.Right, mp: 0 },
                          {
                              cell: 'answer_wrong_pass',
                              label: $t('stats.cubeAnswerWrongPass'),
                              n: directions.Answer.WrongPass,
                              mp: directions.Answer.WrongPassMP
                          },
                          {
                              cell: 'answer_wrong_take',
                              label: $t('stats.cubeAnswerWrongTake'),
                              n: directions.Answer.WrongTake,
                              mp: directions.Answer.WrongTakeMP
                          }
                      ]
                  }
              ]
    );

    function handleDirectionClick(/** @type {any} */ cell, /** @type {number} */ n) {
        if (n === 0) return; // nothing behind an empty cell
        const filter = get(statsFilterStore);
        loadPositionsFromStatsSelection(filter, { Kind: 'cube_direction', CubeCell: cell });
    }

    // ── 2. Checker vs Cube comparison ─────────────────────────────────────────
    let compDatasets = $derived([
        {
            label: compLabel(),
            data: compData(),
            backgroundColor: $chartPalette.primary,
            borderColor: $chartPalette.primary,
            borderWidth: 1
        }
    ]);

    const compChartOptions = {
        plugins: { legend: { display: false } },
        scales: { y: { beginAtZero: true } }
    };

    function handleCompBarClick(/** @type {number} */ dataIndex) {
        const kind = dataIndex === 0 ? 'checker' : 'cube';
        const filter = get(statsFilterStore);
        loadPositionsFromStatsSelection(filter, { Kind: kind, OnlyWithError: true });
    }

    // ── 3. Error magnitude histogram ──────────────────────────────────────────
    let histogram = $derived(result?.ErrorHistogram ?? []);
    let hasHistData = $derived(histogram.some((b) => b.Count > 0));

    let histLabels = $derived(histogram.map(bucketLabel));
    let histDatasets = $derived([
        {
            label: 'Positions',
            data: histogram.map((b) => b.Count),
            backgroundColor: $chartPalette.primary,
            borderColor: $chartPalette.primary,
            borderWidth: 1
        }
    ]);

    const histChartOptions = {
        plugins: { legend: { display: false } },
        scales: { y: { beginAtZero: true } }
    };

    function handleHistBarClick(/** @type {number} */ dataIndex) {
        const b = histogram[dataIndex];
        if (!b) return;
        const filter = get(statsFilterStore);
        loadPositionsFromStatsSelection(filter, {
            Kind: 'error_bucket',
            BucketMinMP: b.MinMP,
            BucketMaxMP: b.MaxMP
        });
    }

    // ── Helpers ───────────────────────────────────────────────────────────────

    /** Build a human-readable bucket label in EMG units. */
    /** @param {{ MinMP: number, MaxMP: number }} bucket */
    function bucketLabel(bucket) {
        const lo = (bucket.MinMP / 1000).toFixed(3);
        if (bucket.MaxMP < 0) return `\u2265${lo}`;
        const hi = (bucket.MaxMP / 1000).toFixed(3);
        return `${lo}\u2013${hi}`;
    }

    /** Blunder rate as a percentage string. */
    /** @param {{ NumDecisions: number, BlunderCount: number }|null|undefined} c */
    function blunderRate(c) {
        if (!c || c.NumDecisions === 0) return '0.0';
        return ((c.BlunderCount / c.NumDecisions) * 100).toFixed(1);
    }

    /** The checker-vs-cube label: under the 7-point choice, L7 split over the same units. */
    function compLabel() {
        return metric === 'mwc7' ? $t('mwc7.short') : yAxisLabel();
    }

    /** The checker-vs-cube figures for the current metric. */
    function compData() {
        if (metric === 'pr') return [result?.PRChecker ?? 0, result?.PRCube ?? 0];
        if (metric === 'mwc7') return [result?.MWC7Checker?.available ? result.MWC7Checker.loss : 0, result?.MWC7Cube?.available ? result.MWC7Cube.loss : 0];
        return [result?.MWCChecker ?? 0, result?.MWCCube ?? 0];
    }

    /** Y-axis label based on metric. */
    function yAxisLabel() {
        return metric === 'pr' ? 'PR' : 'MWC loss';
    }
</script>

{#if !result || numDecisions === 0}
    <EmptyState text={$t('stats.noDecisionsEmpty')} actions={false} />
{:else}
    <StatsRecurringErrors data={recurring} loading={recurringLoading} error={recurringError} />
    <StatsTimeErrors />

    <!-- ── 1. Cube action breakdown ────────────────────────────────────────── -->
    <section class="chart-section">
        <h3 class="section-title">{$t('stats.breakdownCubeAction', { metric: yAxisLabel() })}</h3>
        {#if !hasCubeData}
            <p class="empty-subsection">{$t('stats.noCubeDecisions')}</p>
        {:else}
            <div class="chart-wrapper">
                <BarChart labels={cubeLabels} datasets={cubeDatasets} options={cubeChartOptions} onBarClick={handleCubeBarClick} />
            </div>
        {/if}
    </section>

    <!-- ── 1b. Cube error directions ──────────────────────────────────────── -->
    <section class="chart-section">
        <h3 class="section-title">{$t('stats.cubeDirections')}</h3>
        {#if directionTotal === 0}
            <p class="empty-subsection">{$t('stats.noCubeDecisions')}</p>
        {:else}
            <table class="direction-table">
                <tbody>
                    {#each directionRows as row (row.axis)}
                        <tr>
                            <th scope="row">{row.axis}</th>
                            {#each row.cells as c (c.cell)}
                                <td>
                                    <button
                                        type="button"
                                        class="direction-cell"
                                        class:is-empty={c.n === 0}
                                        disabled={c.n === 0}
                                        title={c.mp > 0 ? `${(c.mp / 1000).toFixed(3)}` : ''}
                                        onclick={() => handleDirectionClick(c.cell, c.n)}
                                    >
                                        <span class="direction-count">{c.n}</span>
                                        <span class="direction-label">{c.label}</span>
                                    </button>
                                </td>
                            {/each}
                        </tr>
                    {/each}
                </tbody>
            </table>
        {/if}
    </section>

    <!-- ── 2. Checker vs Cube ─────────────────────────────────────────────── -->
    <section class="chart-section">
        <h3 class="section-title">{$t('stats.checkerVsCube', { metric: compLabel() })}</h3>
        <div class="chart-wrapper chart-wrapper--small">
            <BarChart labels={['Checker', 'Cube']} datasets={compDatasets} options={compChartOptions} onBarClick={handleCompBarClick} />
        </div>
    </section>

    <!-- ── 3. Error magnitude histogram ──────────────────────────────────── -->
    <section class="chart-section">
        <h3 class="section-title">{$t('stats.errorMagnitudeHistogram')}</h3>
        {#if !hasHistData}
            <p class="empty-subsection">{$t('stats.noErrors')}</p>
        {:else}
            <div class="chart-wrapper">
                <Histogram labels={histLabels} datasets={histDatasets} options={histChartOptions} onBarClick={handleHistBarClick} />
            </div>
        {/if}
    </section>
{/if}

<style>
    /* ── Shared ── */
    .empty-subsection {
        color: var(--color-text-muted);
        font-size: var(--font-size-base);
        text-align: center;
        padding: 12px 16px;
        margin: 0;
        font-style: italic;
    }

    /* ── Section layout ── */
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

    /* ── Chart wrappers ── */
    .chart-wrapper {
        position: relative;
        height: 160px;
        width: 100%;
    }

    .chart-wrapper--small {
        height: 120px;
    }

    /* ── Cube error directions ── */
    .direction-table {
        width: 100%;
        border-collapse: collapse;
        table-layout: fixed;
    }

    .direction-table th {
        text-align: left;
        font-weight: 500;
        color: var(--color-text-muted);
        width: 22%;
        padding-right: 8px;
    }

    .direction-table td {
        padding: 2px;
    }

    .direction-cell {
        width: 100%;
        display: flex;
        flex-direction: column;
        align-items: center;
        gap: 2px;
        padding: 6px 4px;
        border: 1px solid var(--color-border);
        border-radius: 3px;
        background: transparent;
        color: var(--color-text);
        cursor: pointer;
    }

    .direction-cell:hover:not(:disabled) {
        background: var(--color-surface-alt);
    }

    .direction-cell.is-empty {
        cursor: default;
        opacity: 0.45;
    }

    .direction-count {
        font-weight: 600;
    }

    .direction-label {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        text-align: center;
        line-height: 1.2;
    }
</style>
