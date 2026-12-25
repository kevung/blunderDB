<script>
    // The score map: the position's best decision at every score of a match of N points. Only the
    // view on screen computes (the map shares the panel's search slot); hovering a cell shows its
    // play on the board, clicking one opens its detail and, from there, evaluates at that score.
    import { onMount, onDestroy, untrack } from 'svelte';
    import { EventsOn } from '../../wailsjs/runtime/runtime.js';
    import { StartScoreMap, CancelScoreMap } from '../../wailsjs/go/gui/App.js';
    import { GetDisplaySettings, GetMapMatchLength } from '../../wailsjs/go/main/Config.js';
    import { positionStore } from '../stores/positionStore';
    import { selectedMoveStore } from '../stores/analysisStore';
    import { evalViewStore, mapMatchLengthStore, EVAL_VIEW } from '../stores/mapStore.js';
    import { sendPositionToEval } from '../services/modeMachine.js';
    import { gridCells, playGroups, cellKey, cellMargin, tint, positionCell, positionAtScore, VERDICTS, VERDICT_LABELS } from '../utils/scoreMap.js';
    import { signed } from '../utils/rollMap.js';
    import { plyOf } from '../utils/depthLabel.js';
    import { logger } from '../utils/logger.js';
    import { nextMapTag } from '../utils/mapTag.js';
    import BuiltInTableBadge from './BuiltInTableBadge.svelte';
    import ScoreCellDetail from './ScoreCellDetail.svelte';
    import { t } from '../i18n';

    // The refusals the engine names by code (CubeMatrixCell.ReasonCode), written out so the
    // translation catalogue can be audited against them.
    /** @type {Record<string, string>} */
    const REFUSAL_LABELS = {
        crawford_cube: 'maps.scores.reason.crawford_cube',
        centred_cube: 'maps.scores.reason.centred_cube',
        dead_double: 'maps.scores.reason.dead_double'
    };

    let { active = true } = $props();

    const MAX_PLY = 2;
    const LENGTHS = [3, 5, 7, 9, 11, 13, 15];

    let configured = $state(9);
    // The configured length is read before the first map, which would otherwise start at another one.
    let lengthKnown = $state(false);
    let matchLength = $derived($mapMatchLengthStore ?? configured);
    let cells = $state(/** @type {Array<any>} */ ([]));
    let decision = $state(/** @type {string} */ (''));
    let builtInMet = $state(false);
    let error = $state('');
    let targetPly = $state(MAX_PLY);
    let focus = $state(/** @type {string | null} */ (null));
    let detail = $state(/** @type {any} */ (null));
    let tag = nextMapTag();

    let request = $derived(JSON.stringify([$positionStore, matchLength]));

    $effect(() => {
        const key = request;
        const on = active;
        if (!on || !key || !lengthKnown) return;
        untrack(start);
        return () => {
            tag = nextMapTag();
            CancelScoreMap().catch(() => {});
            selectedMoveStore.set(null);
        };
    });

    async function start() {
        const mine = (tag = nextMapTag());
        cells = Array(matchLength * matchLength).fill(null);
        decision = '';
        builtInMet = false;
        error = '';
        focus = null;
        detail = null;
        let ply = MAX_PLY;
        /** @type {any} */
        let chosen = {};
        try {
            chosen = await GetDisplaySettings();
            const asked = plyOf(chosen.level);
            if (asked >= 0) ply = asked;
        } catch (e) {
            logger.error('score map settings:', e);
        }
        if (mine !== tag) return;
        targetPly = ply;
        settings = chosen;
        await launch(mine);
    }

    // The engine and the level of the panel, which the map is drawn with.
    let settings = /** @type {any} */ ({});

    /** @param {number} mine */
    async function launch(mine) {
        try {
            await StartScoreMap(/** @type {any} */ ($positionStore), matchLength, settings, mine);
        } catch (e) {
            if (mine === tag) error = String(e);
        }
    }

    // A cell's own evaluation takes the search slot and stops the grid's refinement: pick it up
    // again where it was, the cells already refined being answered from the engine's cache.
    function resume() {
        if (!active || error || cells.length === 0) return;
        const complete = cells.length === matchLength * matchLength && cells.every((c) => c && c.ply >= targetPly);
        if (!complete) launch((tag = nextMapTag()));
    }

    /** @type {Array<() => void>} */
    let off = [];
    onMount(() => {
        GetMapMatchLength()
            .then((n) => (configured = n))
            .catch(() => {})
            .finally(() => (lengthKnown = true));
        off = [
            EventsOn('gammonnet-scoremap:cell', (e) => {
                if (e?.tag !== tag) return;
                cells[e.index] = e.cell;
                builtInMet = !!e.builtInMet;
            }),
            EventsOn('gammonnet-scoremap:done', (e) => {
                if (e?.tag !== tag) return;
                decision = e.map?.decision ?? '';
                cells = e.map?.cells ?? cells;
                builtInMet = !!e.map?.builtInMet;
            }),
            EventsOn('gammonnet-scoremap:cancelled', () => {}),
            EventsOn('gammonnet-scoremap:error', (e) => {
                if (e?.tag !== tag) return;
                error = String(e?.message ?? e);
            })
        ];
    });
    onDestroy(() => {
        tag = nextMapTag();
        off.forEach((f) => f && f());
        CancelScoreMap().catch(() => {});
        selectedMoveStore.set(null);
    });

    // A position with dice is a checker decision; the done event confirms what the cells say.
    let kind = $derived(decision || (($positionStore?.dice?.[0] ?? 0) > 0 && ($positionStore?.dice?.[1] ?? 0) > 0 ? 'checker' : 'cube'));
    let present = $derived(cells.filter(Boolean));
    let groups = $derived(playGroups(present, kind));
    let byKey = $derived(new Map(groups.map((g) => [g.key, g])));
    let grid = $derived(gridCells(cells, matchLength));
    let here = $derived(positionCell($positionStore, matchLength));
    let refined = $derived(present.filter((c) => c.ply >= targetPly).length);

    /** @param {number} away */
    const axisLabel = (away) => String(away);

    /** @param {any} cell */
    function groupOf(cell) {
        return byKey.get(cellKey(cell, kind));
    }

    /** The cell's own label: the play's letter, or the verdict's short form.
     * @param {any} cell */
    function glyph(cell) {
        if (cell.refused) return '—';
        return kind === 'cube' ? $t(VERDICT_LABELS[cell.verdict].short) : (groupOf(cell)?.letter ?? '');
    }

    /** Why the engine declined the cell, worded from its code; '' for a refusal without one.
     * @param {any} cell */
    const refusal = (cell) => {
        const key = REFUSAL_LABELS[cell?.reasonCode ?? ''];
        return key ? $t(key, { value: cell.reasonCube, away: cell.reasonAway, held: cell.reasonCube / 2 }) : '';
    };

    /** @param {any} cell */
    function slotStyle(cell) {
        const group = groupOf(cell);
        if (!group) return '';
        const colour = group.slot >= 0 ? `var(--map-play-${group.slot + 1})` : 'var(--map-play-other)';
        const share = { strong: 60, soft: 30, close: 12 }[tint(cellMargin(cell, kind))];
        return `background: color-mix(in srgb, ${colour} ${share}%, var(--color-surface))`;
    }

    /** @param {any} cell */
    const dimmed = (cell) => focus !== null && cellKey(cell, kind) !== focus;
    /** @param {any} cell */
    const isHere = (cell) => !!here && cell.awayOnRoll === here.mine && cell.awayOpponent === here.theirs && !!cell.crawford === here.crawford;
    // The 1-away lines are the Crawford game in a checker map, post-Crawford in a cube map.
    /** @param {number} away */
    const crawfordMark = (away) => (away === 1 ? (kind === 'checker' ? ' C' : ' PC') : '');
    /** @param {number} away */
    const crawfordTitle = (away) => (away === 1 ? $t(kind === 'checker' ? 'maps.scores.crawford' : 'maps.scores.postCrawford') : undefined);
    /** @param {any} cell */
    const close = (cell) => tint(cellMargin(cell, kind)) === 'close';

    /** @param {any} cell */
    function hover(cell) {
        selectedMoveStore.set(kind === 'checker' && cell?.move ? cell.move : null);
    }

    /** @param {string} key */
    function toggleFocus(key) {
        focus = focus === key ? null : key;
    }

    /** @param {any} cell */
    function evaluateAt(cell) {
        const next = positionAtScore($positionStore, cell);
        evalViewStore.set(EVAL_VIEW.DECISION);
        sendPositionToEval(next);
    }

    /** @param {Event & { currentTarget: HTMLSelectElement }} e */
    function setLength(e) {
        mapMatchLengthStore.set(Number(e.currentTarget.value));
    }
</script>

<div class="score-map">
    <div class="head">
        <label>
            {$t('maps.scores.match', { n: '' }).trim()}
            <select value={matchLength} onchange={setLength}>
                {#each LENGTHS as n (n)}
                    <option value={n}>{n}</option>
                {/each}
            </select>
        </label>
        {#if builtInMet}<BuiltInTableBadge />{/if}
        <span class="progress" aria-live="polite">{$t('maps.scores.progress', { ply: targetPly, n: refined, total: matchLength * matchLength })}</span>
    </div>

    {#if error}
        <div class="error" role="alert">{$t('maps.scores.error')} : {error}</div>
    {:else}
        <div class="body">
            <table class="grid" aria-label={$t('maps.view.scores')}>
                <thead>
                    <tr>
                        <th class="corner">{$t('maps.scores.me')} ↓ · {$t('maps.scores.opponent')} →</th>
                        {#each grid[0] ?? [] as _, j (j)}
                            <th scope="col" title={crawfordTitle(j + 1)}>{axisLabel(j + 1)}{crawfordMark(j + 1)}</th>
                        {/each}
                    </tr>
                </thead>
                <tbody>
                    {#each grid as line, i (i)}
                        <tr>
                            <th scope="row" title={crawfordTitle(i + 1)}>{axisLabel(i + 1)}{crawfordMark(i + 1)}</th>
                            {#each line as cell, j (j)}
                                {#if cell}
                                    <td>
                                        <button
                                            type="button"
                                            class="cell"
                                            class:here={isHere(cell)}
                                            class:pending={cell.ply < targetPly}
                                            class:dim={dimmed(cell)}
                                            class:searched={cell.searched}
                                            style={slotStyle(cell)}
                                            onmouseenter={() => hover(cell)}
                                            onmouseleave={() => hover(null)}
                                            onfocus={() => hover(cell)}
                                            onblur={() => hover(null)}
                                            onclick={() => (detail = cell)}
                                            title={`${cell.awayOnRoll}-${cell.awayOpponent}${cell.crawford ? ' ' + $t('maps.scores.crawford') : ''}${refusal(cell) ? ' — ' + refusal(cell) : ''}${cell.searched ? ' — ' + $t('maps.scores.searched') : ''}`}
                                        >
                                            <span class="glyph">{close(cell) && !cell.refused ? '≈ ' : ''}{glyph(cell)}</span>
                                            {#if kind === 'checker' && !cell.refused}
                                                <span class="equity">{signed(cell.equity, 2)}</span>
                                            {/if}
                                        </button>
                                    </td>
                                {:else}
                                    <td><span class="cell blank"></span></td>
                                {/if}
                            {/each}
                        </tr>
                    {/each}
                </tbody>
            </table>

            <div class="side">
                <ul class="legend" aria-label={$t('maps.scores.legend')}>
                    {#each groups as group (group.key)}
                        <li>
                            <button type="button" class="key" aria-pressed={focus === group.key} onclick={() => toggleFocus(group.key)}>
                                <span
                                    class="chip"
                                    style={`background: color-mix(in srgb, ${group.slot >= 0 ? `var(--map-play-${group.slot + 1})` : 'var(--map-play-other)'} 60%, var(--color-surface))`}
                                >
                                    {kind === 'cube' ? $t(VERDICT_LABELS[group.key].short) : group.letter}
                                </span>
                                <span class="name">{kind === 'cube' ? $t(VERDICT_LABELS[group.key].long) : group.key}</span>
                                <span class="count">{group.count}</span>
                            </button>
                        </li>
                    {/each}
                </ul>

                {#if detail}
                    <div class="detail">
                        <div class="detail-head">
                            <b>{detail.awayOnRoll}-{detail.awayOpponent}{detail.crawford ? ` ${$t('maps.scores.crawford')}` : ''}</b>
                            <button
                                type="button"
                                onclick={() => {
                                    detail = null;
                                    resume();
                                }}
                                aria-label={$t('maps.scores.close')}
                                title={$t('maps.scores.close')}
                            >
                                ✕
                            </button>
                        </div>
                        {#if detail.searched}<div class="reason">{$t('maps.scores.searched')}</div>{/if}
                        {#if detail.refused}
                            <div>{$t('maps.scores.refused')}</div>
                            {#if refusal(detail)}<div class="reason">{refusal(detail)}</div>{/if}
                        {:else if kind === 'cube'}
                            {#if detail.verdict === 'dmp'}
                                <div class="best">{$t('maps.verdict.long.dmp')}</div>
                            {:else}
                                {#each VERDICTS.slice(0, 3) as v (v)}
                                    {@const value = v === 'no_double' ? detail.noDouble : v === 'double_take' ? detail.doubleTake : detail.doublePass}
                                    <div class:best={detail.verdict === v}>{$t(VERDICT_LABELS[v].long)} <span class="num">{value.toFixed(3)}</span></div>
                                {/each}
                                {#if detail.verdict === 'too_good'}<div class="best">{$t('maps.verdict.long.too_good')}</div>{/if}
                            {/if}
                        {:else}
                            <ScoreCellDetail cell={detail} position={$positionStore} onSettled={resume} />
                        {/if}
                        {#if !detail.refused && detail.verdict !== 'dmp'}
                            <button type="button" class="evaluate" onclick={() => evaluateAt(detail)}>{$t('maps.scores.evaluate')}</button>
                        {/if}
                    </div>
                {/if}
            </div>
        </div>
    {/if}
</div>

<style>
    .score-map {
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
        min-height: 0;
        overflow: auto;
        padding: var(--space-2);
        color: var(--color-text);
        font-size: var(--font-size-base);
    }
    .head {
        display: flex;
        gap: var(--space-3);
        align-items: center;
    }
    .head select {
    }
    .progress {
        margin-left: auto;
        color: var(--color-text-muted);
    }
    .body {
        display: flex;
        flex-wrap: wrap;
        gap: var(--space-3);
        align-items: flex-start;
    }
    .grid {
        border-collapse: separate;
        border-spacing: 2px;
        font-size: var(--font-size-small);
    }
    .grid th {
        font-weight: 600;
        color: var(--color-text-muted);
        padding: 0 4px;
    }
    .corner {
        text-align: left;
        font-weight: 400;
    }
    .cell {
        position: relative;
        font-size: var(--font-size-small);
        width: 44px;
        height: 38px;
        display: flex;
        flex-direction: column;
        align-items: center;
        justify-content: center;
        border: 2px solid transparent;
        border-radius: var(--radius);
        background: var(--color-surface-alt);
        color: var(--color-on-map);
        padding: 0;
        cursor: pointer;
    }
    .cell.blank {
        cursor: default;
    }
    .cell.pending {
        border-style: dashed;
        border-color: var(--color-text-muted);
    }
    .cell.here {
        border: 2px solid var(--color-text);
        outline: 2px solid var(--color-text);
        outline-offset: 1px;
    }
    /* A dot in the corner: the value of a search where an exact table exists. */
    .cell.searched::after {
        content: '';
        position: absolute;
        top: 2px;
        right: 2px;
        width: 4px;
        height: 4px;
        border-radius: 50%;
        background: currentColor;
        opacity: 0.6;
    }
    .cell.dim {
        opacity: 0.3;
    }
    .glyph {
        font-weight: 700;
    }
    /* Ink on a --map-* fill: a grey would fall under 4,5:1 at 60 %, so it is set apart from the bold glyph by weight alone. */
    .equity {
        font-family: var(--font-family-mono);
        color: var(--color-on-map);
    }
    /* The side column takes what the grid leaves; too narrow for both, it wraps under the grid
       (the wrapping follows the panel's width, not the window's) and scrolls rather than clip. */
    .side {
        display: flex;
        flex-direction: column;
        gap: var(--space-3);
        flex: 1 1 340px;
        min-width: 0;
    }
    .grid {
        flex: none;
    }
    .legend {
        list-style: none;
        margin: 0;
        padding: 0;
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
    }
    .key {
        display: flex;
        gap: var(--space-2);
        align-items: center;
        width: 100%;
        border: 0;
        border-radius: 0;
        background: none;
        color: var(--color-text);
        padding: 2px var(--space-1);
        cursor: pointer;
        text-align: left;
    }
    .key:hover {
        background: var(--color-surface-alt);
    }
    .key[aria-pressed='true'] {
        font-weight: 700;
    }
    .chip {
        min-width: 28px;
        text-align: center;
        font-weight: 700;
        color: var(--color-on-map);
        border-radius: var(--radius);
        padding: 0 2px;
    }
    .name {
        flex: 1;
    }
    .count {
        color: var(--color-text-muted);
    }
    .detail {
        min-width: 0;
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
        border-top: 1px solid var(--color-border);
        padding-top: var(--space-2);
    }
    .detail-head {
        display: flex;
        justify-content: space-between;
    }
    .detail-head button,
    .evaluate {
        border: 0;
        background: none;
        padding: 0;
        color: var(--color-text-muted);
        cursor: pointer;
        align-self: flex-start;
    }
    .detail-head button:hover,
    .evaluate:hover {
        color: var(--color-text);
        text-decoration: underline;
    }
    .best {
        font-weight: 700;
    }
    .num {
        font-family: var(--font-family-mono);
    }
    .error {
        color: var(--color-danger);
    }
    .reason {
        color: var(--color-text-muted);
    }
</style>
