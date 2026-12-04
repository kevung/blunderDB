<script>
    // The goal: the rolling PR against a target at a deadline, the trend's projection, and the gap
    // the ticked categories (« Viser ») would close if their excess were recovered.
    import { onMount } from 'svelte';
    import { t } from '../../i18n/index.js';
    import { loadGoal, saveGoal, suggestTarget } from '../../services/goalService.js';
    import { categoriesStore, categoriesAimedStore } from './stores/categoriesStore.js';
    import { fmt, signed } from './categoryLabels.js';

    let res = $derived($categoriesStore);
    let matches = $derived(res?.Matches ?? []);
    let rolling = $derived(matches.length ? matches[matches.length - 1].RollingPR : null);

    /** @type {number|null} */
    let target = $state(null);
    let weeks = $state(12);
    let saveError = $state('');

    onMount(async () => {
        try {
            const g = await loadGoal();
            if (g) {
                target = g.target;
                weeks = g.weeks;
            }
        } catch {
            // No goal yet: a target is suggested from the current level below.
        }
    });

    let shownTarget = $derived(target ?? (rolling != null ? suggestTarget(rolling) : null));
    let slope = $derived(res?.Trend?.Matches >= 2 ? res.Trend.SlopePerWeek : null);
    let projection = $derived(rolling != null && slope != null ? rolling + slope * weeks : null);
    let gap = $derived(rolling != null && shownTarget != null ? Math.max(0, rolling - shownTarget) : 0);
    let aimed = $derived(
        (res?.Groups ?? []).filter((/** @type {any} */ g) => $categoriesAimedStore.has(g.Key) && g.Excess > 0).reduce((/** @type {number} */ s, /** @type {any} */ g) => s + g.Excess, 0)
    );
    let fill = $derived(gap > 0 ? Math.min(1, aimed / gap) : aimed > 0 ? 1 : 0);

    // The sparkline: rolling PR per match, the target as a horizontal line.
    const W = 300;
    const H = 60;
    let ys = $derived(matches.map((/** @type {any} */ m) => m.RollingPR));
    let lo = $derived(Math.min(...ys, shownTarget ?? Infinity));
    let hi = $derived(Math.max(...ys, shownTarget ?? -Infinity));
    /** @param {number} y */
    function sy(y) {
        return hi > lo ? H - 4 - ((y - lo) / (hi - lo)) * (H - 8) : H / 2;
    }
    let path = $derived(ys.map((/** @type {number} */ y, /** @type {number} */ i) => `${i === 0 ? 'M' : 'L'}${((i / Math.max(1, ys.length - 1)) * W).toFixed(1)},${sy(y).toFixed(1)}`).join(''));

    async function save() {
        saveError = '';
        if (shownTarget == null || !(weeks > 0)) return;
        try {
            await saveGoal(shownTarget, weeks);
            target = shownTarget;
        } catch (err) {
            saveError = /** @type {any} */ (err)?.message ?? String(err);
        }
    }
</script>

{#if matches.length > 0}
    <section class="goal" data-testid="cat-goal">
        <h3 class="section-title">{$t('stats.catGoal')}</h3>
        <div class="inputs">
            <label
                >{$t('stats.catTarget')}
                <input type="number" step="0.1" min="0" value={shownTarget ?? ''} oninput={(e) => (target = Number(/** @type {HTMLInputElement} */ (e.currentTarget).value))} /></label
            >
            <label>{$t('stats.catWeeks')} <input type="number" min="1" bind:value={weeks} /></label>
            <button type="button" class="save" onclick={save}>{$t('stats.catSave')}</button>
            {#if saveError}<span class="error">{saveError}</span>{/if}
        </div>
        <div class="figs">
            <span class="fig"><b class="num" data-testid="cat-rolling">{fmt(rolling)}</b><span class="muted">{$t('stats.catRolling', { n: 10 })}</span></span>
            <span class="fig"><b class="num">{fmt(shownTarget)}</b><span class="muted">{$t('stats.catTarget')}</span></span>
            <span class="fig"><b class="num">{$t('stats.catPerWeek', { x: signed(slope, 3) })}</b><span class="muted">{$t('stats.catSlope', { n: res?.Trend?.Matches ?? 0 })}</span></span>
            <span class="fig"><b class="num">{fmt(projection)}</b><span class="muted">{$t('stats.catProjection')}</span></span>
            <svg width={W} height={H} viewBox="0 0 {W} {H}" aria-hidden="true">
                {#if shownTarget != null}<line class="target" x1="0" x2={W} y1={sy(shownTarget)} y2={sy(shownTarget)} />{/if}
                <path class="line" d={path} />
            </svg>
        </div>
        <div class="gauge">
            <span class="muted">{$t('stats.catGap')}</span>
            <b class="num">{fmt(gap)}</b>
            <span class="track"><span class="filled" style:width="{(100 * fill).toFixed(1)}%"></span></span>
            <span class="num" data-testid="cat-aimed">{$t('stats.catAimed', { x: fmt(aimed, 3) })}</span>
        </div>
    </section>
{/if}

<style>
    .goal {
        display: flex;
        flex-direction: column;
        gap: 6px;
    }
    .inputs,
    .figs,
    .gauge {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 12px;
    }
    .inputs input {
        width: 5em;
    }
    .fig {
        display: inline-flex;
        flex-direction: column;
    }
    .num {
        font-variant-numeric: tabular-nums;
    }
    .muted {
        color: var(--color-text-muted);
        font-size: var(--font-size-small);
    }
    .error {
        color: var(--color-error);
    }
    .line {
        fill: none;
        stroke: var(--color-primary);
        stroke-width: 1.5;
    }
    .target {
        stroke: var(--color-success);
        stroke-dasharray: 4 3;
    }
    .track {
        position: relative;
        display: inline-block;
        width: 220px;
        height: 10px;
        border: 1px solid var(--color-border);
        border-radius: 5px;
        background: var(--color-surface-alt);
        overflow: hidden;
    }
    .filled {
        position: absolute;
        left: 0;
        top: 0;
        bottom: 0;
        background: var(--color-success);
    }
    .save {
        cursor: pointer;
    }
</style>
