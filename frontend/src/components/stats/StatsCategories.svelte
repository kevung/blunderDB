<script>
    // The measurable categories of the filter, as a labelled list: each row is defined by chips read
    // on the board (structure, pip gap) and, for a family, the theme of its errors with its measured
    // precision. A row the rule names too often wrongly, or with too few errors, is hidden until asked.
    import { t } from '../../i18n/index.js';
    import CountLink from '../panels/CountLink.svelte';
    import CategoryPrecisionBadge from './CategoryPrecisionBadge.svelte';
    import { groupChips, themeLabel, fmt, signed } from './categoryLabels.js';
    import {
        categoriesStore,
        categoriesLoadingStore,
        categoriesErrorStore,
        categoriesPlanStore,
        categoriesAimedStore,
        openCategoryPositions,
        setCategoriesPlan,
        toggleAimed
    } from './stores/categoriesStore.js';

    const AXES = ['fam', 'st', 'phase', 'pip', 'theme'];

    let axis = $state('fam');
    let showHidden = $state(false);

    let res = $derived($categoriesStore);
    let rows = $derived((res?.Groups ?? []).filter((/** @type {any} */ g) => g.Axis === axis));
    let visible = $derived(rows.filter((/** @type {any} */ g) => g.Hidden.length === 0));
    let hiddenCount = $derived(rows.length - visible.length);
    let shown = $derived(showHidden ? rows : visible);
    let top = $derived(Math.max(...shown.map((/** @type {any} */ g) => g.Contribution + g.CI), 0.0001));
    let minPct = $derived(Math.round(100 * (res?.MinPrecision ?? 0.85)));
    let themes = $derived((res?.Groups ?? []).filter((/** @type {any} */ g) => g.Axis === 'theme'));

    /** @param {any} g */
    function reasons(g) {
        return g.Hidden.map((/** @type {string} */ r) => (r === 'precision' ? $t('stats.catHiddenPrecision', { p: minPct }) : $t('stats.catHiddenErrors', { n: res?.MinErrors ?? 5 })));
    }

    /** @param {string} gameType */
    function pickPlan(gameType) {
        setCategoriesPlan(gameType);
    }

    /** @param {number} x */
    function pctOf(x) {
        return `${((100 * x) / top).toFixed(1)}%`;
    }
</script>

<section class="categories" data-testid="stats-categories">
    <header class="head">
        <h3 class="section-title">{$t('stats.catTitle')}</h3>
        <span class="seg" role="group" aria-label={$t('stats.catGroupBy')}>
            {#each AXES as a (a)}
                <button type="button" class:on={axis === a} data-testid="cat-axis-{a}" onclick={() => (axis = a)}>{$t(`stats.catAxis_${a}`)}</button>
            {/each}
        </span>
        {#if res?.ReferencePending}
            <progress class="ref-progress" data-testid="cat-ref-progress" max="1" value={res.ReferenceProgress} title={$t('stats.catReference')} aria-label={$t('stats.catReference')}></progress>
        {/if}
    </header>
    {#if res?.Plans?.length}
        <div class="plans" role="group" aria-label={$t('stats.catPlans')}>
            <span class="muted">{$t('stats.catPlans')}</span>
            <button type="button" class="chip" class:on={$categoriesPlanStore === ''} onclick={() => pickPlan('')}>{$t('stats.catPlanAll')}</button>
            {#each res.Plans as p (p.GameType)}
                <button type="button" class="chip" class:on={$categoriesPlanStore === p.GameType} data-testid="cat-plan-{p.GameType}" onclick={() => pickPlan(p.GameType)}
                    >{$t(`stats.gameType_${p.GameType}`)} <span class="muted">{p.Errors}</span>
                    <CategoryPrecisionBadge precision={p.Precision} min={res.MinPrecision} /></button
                >
            {/each}
        </div>
    {/if}
    {#if $categoriesLoadingStore}
        <p class="muted" data-testid="cat-loading">{$t('stats.catLoading')}</p>
    {:else if $categoriesErrorStore}
        <p class="error">{$categoriesErrorStore}</p>
    {:else if !res || res.NumDecisions === 0}
        <p class="muted">{$t('stats.catEmpty')}</p>
    {:else}
        <table class="fam">
            <thead>
                <tr>
                    <th>#</th>
                    <th>{$t('stats.catCriterion')}</th>
                    <th class="r">{$t('stats.catErrors')}</th>
                    <th class="r">{$t('stats.catDecisions')}</th>
                    <th class="r">{$t('stats.catPR')}</th>
                    <th>{$t('stats.catInPlay')}</th>
                    <th class="r" title={$t('stats.catExcessHint')}>{$t('stats.catExcess')}</th>
                    <th>{$t('stats.catAim')}</th>
                </tr>
            </thead>
            <tbody>
                {#each shown as g, i (g.Key)}
                    <tr class:dim={g.Hidden.length > 0} data-testid="cat-row">
                        <td class="muted num">{i + 1}</td>
                        <td>
                            <span class="labels">
                                {#each groupChips($t, g) as c, j (j)}
                                    <span class="chip axis-{c.axis}">{c.text}</span>
                                {/each}
                                <CategoryPrecisionBadge precision={g.Precision} min={res.MinPrecision} />
                                {#each reasons(g) as why, j (j)}
                                    <span class="why">{why}</span>
                                {/each}
                            </span>
                        </td>
                        <td class="r"><CountLink label={g.Errors} testid="cat-errors" onclick={() => openCategoryPositions(g.Key, true)} /></td>
                        <td class="r"><CountLink label={g.Decisions} testid="cat-decisions" onclick={() => openCategoryPositions(g.Key, false)} /></td>
                        <td class="r num">{fmt(g.PR)} <span class="muted">({$t('stats.catBase', { pr: fmt(g.BasePR) })})</span></td>
                        <td class="barcell">
                            <span class="cbar"
                                ><span class="f" style:width={pctOf(g.Contribution)}></span><span
                                    class="ci"
                                    style:left={pctOf(Math.max(0, g.Contribution - g.CI))}
                                    style:width={pctOf(Math.min(g.Contribution, g.CI) + g.CI)}
                                ></span></span
                            >
                            <span class="num">{fmt(g.Contribution)} ± {fmt(g.CI)}</span>
                        </td>
                        <td class="r num" class:pos={g.Excess > 0} class:neg={g.Excess < 0}>{signed(g.Excess)}</td>
                        <td>
                            <input
                                type="checkbox"
                                data-testid="cat-aim"
                                aria-label={$t('stats.catAim')}
                                checked={$categoriesAimedStore.has(g.Key)}
                                disabled={!(g.Excess > 0)}
                                onchange={() => toggleAimed(g.Key)}
                            />
                        </td>
                    </tr>
                {/each}
            </tbody>
        </table>
        {#if hiddenCount > 0}
            <button type="button" class="more" data-testid="cat-hidden-toggle" onclick={() => (showHidden = !showHidden)}>
                {showHidden ? $t('stats.catHide') : $t('stats.catHiddenCount', { n: hiddenCount })}
            </button>
        {/if}
        {#if themes.length > 0}
            <h4 class="section-title">{$t('stats.catPrecisionTitle')}</h4>
            <table class="fam" data-testid="cat-precision-table">
                <thead>
                    <tr><th>{$t('stats.catCriterion')}</th><th>{$t('stats.catPrecision')}</th><th class="r">{$t('stats.catErrors')}</th></tr>
                </thead>
                <tbody>
                    {#each themes as g (g.Key)}
                        <tr>
                            <td>{themeLabel($t, g.Kind, g.Theme)}</td>
                            <td><CategoryPrecisionBadge precision={g.Precision} min={res.MinPrecision} /></td>
                            <td class="r"><CountLink label={g.Errors} testid="cat-theme-errors" onclick={() => openCategoryPositions(g.Key, true)} /></td>
                        </tr>
                    {/each}
                </tbody>
            </table>
        {/if}
    {/if}
</section>

<style>
    .categories {
        display: flex;
        flex-direction: column;
        gap: 6px;
    }
    .head {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        flex-wrap: wrap;
    }
    .ref-progress {
        width: 120px;
        height: 6px;
    }
    .seg {
        display: inline-flex;
        border: 1px solid var(--color-border);
        border-radius: 4px;
        overflow: hidden;
    }
    .seg button {
        background: var(--color-surface);
        color: var(--color-text);
        border: none;
        border-right: 1px solid var(--color-border);
        padding: 2px 8px;
        cursor: pointer;
    }
    .seg button:last-child {
        border-right: none;
    }
    .seg button.on {
        background: var(--color-primary);
        color: var(--color-on-primary);
    }
    .plans {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 4px;
    }
    .chip {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        border: 1px solid var(--color-border);
        border-radius: 10px;
        padding: 0 7px;
        background: var(--color-surface-alt);
        color: var(--color-text);
        white-space: nowrap;
    }
    button.chip {
        cursor: pointer;
    }
    button.chip.on {
        border-color: var(--color-primary);
    }
    .chip.axis-theme {
        border-style: dashed;
    }
    .labels {
        display: inline-flex;
        flex-wrap: wrap;
        gap: 3px;
        align-items: center;
    }
    table.fam {
        border-collapse: collapse;
        width: 100%;
    }
    table.fam th,
    table.fam td {
        padding: 2px 6px;
        border-bottom: 1px solid var(--color-border);
        text-align: left;
    }
    .r {
        text-align: right !important;
    }
    .num {
        font-variant-numeric: tabular-nums;
    }
    .muted {
        color: var(--color-text-muted);
    }
    .error {
        color: var(--color-error);
    }
    tr.dim td {
        opacity: 0.55;
    }
    .why {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        font-style: italic;
    }
    .barcell {
        white-space: nowrap;
    }
    .cbar {
        position: relative;
        display: inline-block;
        width: 120px;
        height: 8px;
        background: var(--color-surface-alt);
        vertical-align: middle;
    }
    .cbar .f {
        position: absolute;
        left: 0;
        top: 0;
        bottom: 0;
        background: var(--color-primary);
    }
    .cbar .ci {
        position: absolute;
        top: 3px;
        height: 2px;
        background: var(--color-text);
    }
    .pos {
        color: var(--color-worse);
    }
    .neg {
        color: var(--color-better);
    }
    .more {
        align-self: flex-start;
        background: none;
        border: none;
        color: var(--color-text-muted);
        text-decoration: underline dotted;
        cursor: pointer;
        padding: 0;
    }
</style>
