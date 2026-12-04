<script>
    import { drillDownFilter } from '../../stores/statsStore.js';
    import { StatsMatchIDs } from '../../../wailsjs/go/database/Database.js';
    import CountLink from '../panels/CountLink.svelte';
    import { formatIsoDay } from '../../utils/format.js';
    import { loadPositionsFromStatsSelection, openMatchInPanel, openMatchListInPanel, openStatsTournaments } from '../../services/positionLoader.js';
    import { t } from '../../i18n/index.js';
    import { fmtMwc7, fmtMwc7Interval, mwc7Tooltip } from '../../utils/mwc7.js';
    import { fmtPRInterval } from '../../utils/interval.js';
    import StatsStudyPlan from './StatsStudyPlan.svelte';
    import StatsCategories from './StatsCategories.svelte';
    import StatsCategoryGoal from './StatsCategoryGoal.svelte';
    import StatsStudyEffect from './StatsStudyEffect.svelte';
    import StatsBiases from './StatsBiases.svelte';
    import EmptyState from '../panels/EmptyState.svelte';

    /** @type {{ result: import('../../stores/statsStore.js').StatsResult|null, metric: string }} */
    let { result = null, metric = 'pr' } = $props();

    const ROLLING_NS = [5, 10, 50, 100, 250, 500, 1000];

    /** Format a PR value (millipoint → display). Returns '—' for unavailable. */
    function fmtPR(/** @type {number | null | undefined} */ val) {
        if (val == null || isNaN(val)) return '—';
        return val.toFixed(2);
    }

    /** Format a MWC cumulative loss. Returns '—' for unavailable. */
    function fmtMWC(/** @type {number | null | undefined} */ val) {
        if (val == null || isNaN(val)) return '—';
        return (val * 100).toFixed(2) + '%';
    }

    /** The unit under a card's value. */
    function cardUnit() {
        if (metric === 'mwc7') return $t('mwc7.short');
        return metric === 'pr' ? '' : $t('stats.mwcLoss');
    }

    /** The 95 % interval of the headline card (ADR-0078), '' without one. */
    function cardInterval() {
        if (!result) return '';
        if (metric === 'mwc7') return fmtMwc7Interval(result.MWC7);
        if (metric === 'pr') return fmtPRInterval(result.PRInterval);
        return '';
    }

    /** Return the display value for a main card based on current metric. */
    function cardValue(/** @type {string} */ kind) {
        if (!result) return '—';
        if (metric === 'pr') {
            if (kind === 'all') return fmtPR(result.PRGlobal);
            if (kind === 'checker') return fmtPR(result.PRChecker);
            if (kind === 'cube') return fmtPR(result.PRCube);
        } else if (metric === 'mwc7') {
            // L7 split over the same units, so checker and cube add up to it.
            if (kind === 'all') return fmtMwc7(result.MWC7);
            if (kind === 'checker') return fmtMwc7(result.MWC7Checker);
            if (kind === 'cube') return fmtMwc7(result.MWC7Cube);
        } else {
            if (kind === 'all') return fmtMWC(result.MWCGlobal);
            if (kind === 'checker') return fmtMWC(result.MWCChecker);
            if (kind === 'cube') return fmtMWC(result.MWCCube);
        }
        return '—';
    }

    /** Return the rolling value for N decisions. */
    function rollingValue(/** @type {number} */ n) {
        if (!result) return null;
        const map = metric === 'pr' ? result.PRRolling : result.MWCRolling;
        if (!map) return null;
        const v = map[n];
        return v != null && !isNaN(v) ? v : null;
    }

    /** How many decisions are actually available for rolling N. */
    function rollingDecisions(/** @type {number} */ n) {
        if (!result || !result.Totals) return 0;
        return Math.min(n, result.Totals.NumDecisions);
    }

    /** Format rolling value for display. */
    function fmtRolling(/** @type {number} */ n) {
        const v = rollingValue(n);
        if (v == null) return '—';
        return metric === 'pr' ? v.toFixed(2) : (v * 100).toFixed(2) + '%';
    }

    /** Format an error from a blunder entry. */
    function fmtBlunderError(/** @type {import("../../../wailsjs/go/models").database.BlunderEntry} */ entry) {
        if (metric === 'mwc' && entry.MWCLoss > 0) return (entry.MWCLoss * 100).toFixed(2) + '%';
        if (entry.ErrorMP == null) return '—';
        return (entry.ErrorMP / 1000).toFixed(3);
    }

    /** Calendar day in the interface language. */
    function shortDate(/** @type {string} */ dateStr) {
        return formatIsoDay(dateStr);
    }

    /** Number of decisions for tooltip. */
    function numDecisions() {
        return result?.Totals?.NumDecisions ?? 0;
    }

    async function openCard(/** @type {string} */ kind) {
        const filter = drillDownFilter();
        await loadPositionsFromStatsSelection(filter, { Kind: kind, OnlyWithError: false });
    }

    async function openRollingN(/** @type {number} */ n) {
        const filter = drillDownFilter();
        await loadPositionsFromStatsSelection(filter, { Kind: 'last_n', LastN: n });
    }

    async function openBlunder(/** @type {number} */ positionID) {
        const filter = drillDownFilter();
        await loadPositionsFromStatsSelection(filter, { Kind: 'position', PositionID: positionID });
    }

    /**
     * The match list counts every match with a decision of the filter's players; the totals agree
     * with it unless a decision type or a provenance narrows them, and then the count stays text.
     */
    const matchesOpenable = $derived.by(() => {
        void result;
        const f = drillDownFilter();
        return f.decisionType === -1 && !f.analysisEngine && !f.minAnalysisDepth;
    });

    async function openMatches() {
        await openMatchListInPanel((await StatsMatchIDs(/** @type {any} */ (drillDownFilter()))) ?? []);
    }

    function openMatch(/** @type {number} */ matchID) {
        openMatchInPanel(matchID);
    }
</script>

{#if !result || result.Totals.NumDecisions === 0}
    <EmptyState text={$t('stats.noDecisionsEmpty')} actions={false} />
{:else}
    <!-- ── Main cards ────────────────────────────────────────────── -->
    <div class="cards-grid">
        {#each [{ kind: 'all', label: $t('stats.cardLabelAll') }, { kind: 'checker', label: $t('stats.cardLabelChecker') }, { kind: 'cube', label: $t('stats.cardLabelCube') }] as card (card.kind)}
            <button
                class="stat-card"
                onclick={() => openCard(card.kind)}
                aria-label={$t('stats.cardOpenAria', { n: numDecisions(), label: card.label })}
                title={$t('stats.nDecisions', { n: numDecisions() })}
            >
                <span class="card-value">{cardValue(card.kind)}</span>
                <span class="card-label">{card.label}</span>
                {#if cardUnit()}<span class="card-unit">{cardUnit()}</span>{/if}
                {#if card.kind === 'all' && cardInterval()}<span class="card-unit" title={$t('stats.intervalHint')}>{cardInterval()}</span>{/if}
            </button>
        {/each}
        <!-- 7-point MWC loss: a figure of its own whatever the metric toggle, drawn as the
             tiles beside it. It opens nothing, so it is not a button. -->
        <div class="stat-card static" data-testid="stats-mwc7" title={mwc7Tooltip(result.MWC7, $t)}>
            <span class="card-value">{fmtMwc7(result.MWC7)}</span>
            <span class="card-label">{$t('mwc7.name')}</span>
            {#if fmtMwc7Interval(result.MWC7)}<span class="card-unit">{fmtMwc7Interval(result.MWC7)}</span>{/if}
        </div>
    </div>

    <!-- ── Totals line ──────────────────────────────────────────── -->
    <p class="stats-totals">
        {#if result.Totals.NumTournaments > 0}<CountLink label={String(result.Totals.NumTournaments)} onclick={openStatsTournaments} />{:else}0{/if}
        {$t('stats.tournaments')} ·
        {#if matchesOpenable}<CountLink label={String(result.Totals.NumMatches)} onclick={openMatches} />{:else}{result.Totals.NumMatches}{/if}
        {$t('stats.matches')} ·
        <CountLink label={String(result.Totals.NumDecisions)} onclick={() => openCard('all')} />
        {$t('stats.decisions')}
    </p>

    <!-- ── Study plan: what to work on now (ADR-0077). First after the
         headline: it is the one block that ends in an action. ── -->
    <StatsStudyPlan />

    <StatsCategoryGoal />
    <StatsCategories />

    <!-- ── Top blunders ─────────────────────────────────────────── -->
    {#if result.TopBlunders && result.TopBlunders.length > 0}
        <section class="blunders-section">
            <h3 class="section-title">{$t('stats.topBlunders')}</h3>
            <ol class="blunders-list">
                {#each result.TopBlunders as entry, i (`${entry.MatchID}-${entry.PositionID}-${i}`)}
                    <li class="blunder-item">
                        <button
                            class="blunder-main"
                            onclick={() => openBlunder(entry.PositionID)}
                            title="{entry.DecisionType === 1 ? $t('stats.decisionTypeCube') : $t('stats.decisionTypeChecker')} — {$t('stats.clickToOpenPosition')}"
                        >
                            <span class="blunder-rank">#{i + 1}</span>
                            <span class="blunder-type">{entry.DecisionType === 1 ? $t('stats.decisionTypeCube') : $t('stats.decisionTypeChecker')}</span>
                            <span class="blunder-error">{fmtBlunderError(entry)}</span>
                            <span class="blunder-match">
                                {entry.PlayerNames || 'Match #' + entry.MatchID}
                                {#if entry.MatchDate}
                                    <span class="blunder-date">{shortDate(entry.MatchDate)}</span>
                                {/if}
                            </span>
                        </button>
                        <button class="blunder-open-match" onclick={() => openMatch(entry.MatchID)} title={$t('stats.openMatch')} aria-label="{$t('stats.openMatch')} #{entry.MatchID}">↗</button>
                    </li>
                {/each}
            </ol>
        </section>
    {/if}

    <!-- ── Rolling N ────────────────────────────────────────────── -->
    <section class="rolling-section">
        <h3 class="section-title">{$t('stats.rolling', { metric: metric === 'pr' ? 'PR' : $t('stats.mwcLoss') })}</h3>
        <div class="rolling-row">
            {#each ROLLING_NS as n (n)}
                {@const avail = rollingDecisions(n) >= n}
                <button class="rolling-cell" class:unavailable={!avail} onclick={() => avail && openRollingN(n)} disabled={!avail} title={$t('stats.nDecisions', { n: rollingDecisions(n) })}>
                    <span class="rolling-n">N={n}</span>
                    <span class="rolling-val">{avail ? fmtRolling(n) : '—'}</span>
                </button>
            {/each}
        </div>
    </section>

    <!-- ── Before/after the study, and which way the decisions err (ADR-0079):
         readings, so below the blocks that act. ── -->
    <StatsStudyEffect />
    <StatsBiases />
{/if}

<style>
    /* ── Cards ── */
    .cards-grid {
        display: grid;
        grid-template-columns: repeat(4, 1fr);
        gap: 12px;
        padding: 16px 16px 0;
    }

    @media (max-width: 600px) {
        .cards-grid {
            grid-template-columns: repeat(2, 1fr);
        }
    }

    .stat-card {
        background: var(--color-surface-alt);
        border: 1px solid var(--color-border);
        border-radius: 6px;
        padding: 14px 12px;
        display: flex;
        flex-direction: column;
        align-items: center;
        gap: 4px;
        cursor: pointer;
        text-align: center;
        transition: background 0.15s;
    }

    .stat-card.static {
        cursor: default;
    }

    .stat-card:not(.static):hover {
        background: color-mix(in srgb, var(--color-text) 6%, var(--color-surface-alt));
    }

    .card-value {
        font-size: var(--font-size-stat-figure);
        font-variant-numeric: tabular-nums;
        font-weight: 600;
        color: var(--color-text);
        line-height: 1.1;
    }

    .card-label {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        text-transform: uppercase;
        letter-spacing: 0.05em;
    }

    .card-unit {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }

    /* ── Totals line ── */
    .stats-totals {
        font-size: var(--font-size-base);
        color: var(--color-text-muted);
        padding: 8px 16px 0;
        margin: 0;
    }

    /* ── Rolling N ── */
    .rolling-section {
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

    .rolling-row {
        display: flex;
        flex-wrap: wrap;
        gap: 6px;
    }

    .rolling-cell {
        background: var(--color-surface-alt);
        border: 1px solid var(--color-border);
        border-radius: 4px;
        padding: 6px 10px;
        display: flex;
        flex-direction: column;
        align-items: center;
        gap: 2px;
        cursor: pointer;
        min-width: 56px;
    }

    .rolling-cell:not(.unavailable):hover {
        background: color-mix(in srgb, var(--color-text) 6%, var(--color-surface-alt));
    }

    .rolling-cell.unavailable {
        cursor: default;
        opacity: 0.45;
    }

    .rolling-n {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }

    .rolling-val {
        font-size: var(--font-size-base);
        font-variant-numeric: tabular-nums;
        font-weight: 600;
        color: var(--color-text);
    }

    /* ── Blunders ── */
    .blunders-section {
        padding: 12px 16px 16px;
    }

    .blunders-list {
        list-style: none;
        margin: 0;
        padding: 0;
    }

    .blunder-item {
        display: flex;
        align-items: center;
        gap: 4px;
        border-bottom: 1px solid var(--color-border);
    }

    .blunder-item:last-child {
        border-bottom: none;
    }

    .blunder-main {
        flex: 1;
        display: flex;
        align-items: center;
        gap: 8px;
        padding: 6px 4px;
        background: transparent;
        border: none;
        text-align: left;
        cursor: pointer;
        border-radius: 4px;
        font-size: var(--font-size-base);
        color: var(--color-text);
    }

    .blunder-main:hover {
        background: var(--color-surface-alt);
    }

    .blunder-rank {
        color: var(--color-text-muted);
        min-width: 24px;
        font-variant-numeric: tabular-nums;
    }

    .blunder-type {
        color: var(--color-text-muted);
        min-width: 48px;
        font-size: var(--font-size-small);
    }

    .blunder-error {
        font-variant-numeric: tabular-nums;
        font-weight: 600;
        min-width: 52px;
        color: var(--color-danger);
    }

    .blunder-match {
        flex: 1;
        color: var(--color-text);
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    .blunder-date {
        color: var(--color-text-muted);
        margin-left: 4px;
        font-size: var(--font-size-small);
    }

    .blunder-open-match {
        background: transparent;
        border: none;
        color: var(--color-text-muted);
        cursor: pointer;
        padding: 4px 6px;
        font-size: var(--font-size-base);
        border-radius: 3px;
        flex-shrink: 0;
    }

    .blunder-open-match:hover {
        color: var(--color-primary);
        background: color-mix(in srgb, var(--color-primary) 12%, var(--color-surface));
    }

    @media (max-width: 600px) {
        .blunder-match {
            display: none;
        }
    }
</style>
