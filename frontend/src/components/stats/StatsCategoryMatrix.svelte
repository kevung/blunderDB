<script>
    // Structure × pip gap: every counted decision in one cell, coloured by how the player fares
    // there against the library at his level. A cell with too few errors is hidden until asked.
    import { t } from '../../i18n/index.js';
    import CountLink from '../panels/CountLink.svelte';
    import { STRUCTURES, PIP_BANDS, structureChips, fmt, signed } from './categoryLabels.js';
    import { categoriesStore, categoriesLoadingStore, openCategoryPositions } from './stores/categoriesStore.js';

    const METRICS = ['excess', 'contrib', 'pr'];
    let metric = $state('excess');
    let showHidden = $state(false);

    let res = $derived($categoriesStore);
    /** @type {Map<string, any>} */
    let cells = $derived(new Map((res?.Groups ?? []).filter((/** @type {any} */ g) => g.Axis === 'cell').map((/** @type {any} */ g) => [g.Key, g])));
    let hiddenCount = $derived([...cells.values()].filter((g) => g.Hidden.length > 0).length);

    /** @param {any} g */
    function value(g) {
        if (metric === 'excess') return g.Excess;
        if (metric === 'contrib') return g.Contribution;
        return g.PR;
    }
    let scale = $derived(Math.max(...[...cells.values()].map((g) => Math.abs(value(g) ?? 0)), 0.0001));

    /** @param {any} g */
    function tint(g) {
        const v = value(g);
        if (v == null || g.Hidden.length > 0) return 'transparent';
        const a = Math.round(60 * Math.min(1, Math.abs(v) / scale) * 10) / 10;
        const token = metric === 'excess' && v < 0 ? '--color-better' : '--color-worse';
        return `color-mix(in srgb, var(${token}) ${a}%, transparent)`;
    }

    /** @param {any} g */
    function show(g) {
        const v = value(g);
        return metric === 'excess' ? signed(v) : fmt(v);
    }
</script>

{#if res && !$categoriesLoadingStore}
    <section class="matrix" data-testid="cat-matrix">
        <h3>
            {$t('stats.catMatrixTitle')}
            <span class="seg" role="group">
                {#each METRICS as m (m)}
                    <button type="button" class:on={metric === m} onclick={() => (metric = m)}>{$t(`stats.catMetric_${m}`)}</button>
                {/each}
            </span>
        </h3>
        <table>
            <thead>
                <tr>
                    <th></th>
                    {#each PIP_BANDS as b (b)}<th>{$t(`stats.catPip_${b}`)}</th>{/each}
                </tr>
            </thead>
            <tbody>
                {#each STRUCTURES as st (st)}
                    <tr>
                        <th class="rowh"
                            >{structureChips($t, st)
                                .map((c) => c.text)
                                .join(' · ')}</th
                        >
                        {#each PIP_BANDS as b (b)}
                            {@const g = cells.get(`cell:${st}|${b}`)}
                            <td style:background={g ? tint(g) : 'transparent'} class:dim={g && g.Hidden.length > 0}>
                                {#if g && (showHidden || g.Hidden.length === 0)}
                                    <span class="num">{show(g)}</span>
                                    <CountLink label={g.Errors} testid="cat-cell-errors" onclick={() => openCategoryPositions(g.Key, true)} />/<CountLink
                                        label={g.Decisions}
                                        testid="cat-cell-decisions"
                                        onclick={() => openCategoryPositions(g.Key, false)}
                                    />
                                {/if}
                            </td>
                        {/each}
                    </tr>
                {/each}
            </tbody>
        </table>
        {#if hiddenCount > 0}
            <button type="button" class="more" onclick={() => (showHidden = !showHidden)}>
                {showHidden ? $t('stats.catHide') : $t('stats.catHiddenCount', { n: hiddenCount })}
            </button>
        {/if}
    </section>
{/if}

<style>
    .matrix table {
        border-collapse: collapse;
    }
    .matrix th,
    .matrix td {
        border: 1px solid var(--color-border);
        padding: 2px 6px;
        text-align: center;
        font-size: var(--font-size-small);
        white-space: nowrap;
    }
    .rowh {
        text-align: left !important;
    }
    .num {
        display: block;
        font-variant-numeric: tabular-nums;
        font-weight: 600;
    }
    td.dim {
        opacity: 0.55;
    }
    .seg {
        display: inline-flex;
        margin-left: 8px;
        border: 1px solid var(--color-border);
        border-radius: 4px;
        overflow: hidden;
        font-weight: 400;
    }
    .seg button {
        background: var(--color-surface);
        color: var(--color-text);
        border: none;
        padding: 1px 6px;
        cursor: pointer;
    }
    .seg button.on {
        background: var(--color-primary);
        color: var(--color-on-primary);
    }
    .more {
        background: none;
        border: none;
        color: var(--color-text-muted);
        text-decoration: underline dotted;
        cursor: pointer;
        padding: 0;
    }
</style>
