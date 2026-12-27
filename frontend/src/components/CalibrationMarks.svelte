<script>
    // What a calibration draws on a board seen from the bottom player's side: the corners done, joined,
    // and the one expected; then, the corners gone, checkers put forward on every point that holds some.
    // Two hosts, one drawing: the dedicated diagram and the theatre's mini board. Each gives the box of
    // its field, thirteen columns wide, and where its checkers to put forward are; a host drawn larger
    // scales the whole.
    import { TABLE_CORNERS, FIELD_WIDTH, pointZone } from '../vision/geometry/index.js';

    /**
     * @type {{
     *   box: { x: number, y: number, w: number, h: number },
     *   homeRight: boolean,
     *   done: number,
     *   refused?: boolean,
     *   checkers: { x: number, y: number }[],
     *   radius: number
     * }}
     */
    let { box, homeRight, done, refused = false, checkers, radius } = $props();

    const LABEL = 13;

    const unit = $derived(box.w / FIELD_WIDTH);
    const corners = $derived(
        TABLE_CORNERS.map((n, i) => {
            const { rect } = pointZone(n);
            const near = n <= 12;
            // Walking round, the first corner of a table has it ahead, the second behind.
            const u = near === (i % 2 === 1) ? rect.x1 : rect.x0;
            const bar = u > 0 && u < FIELD_WIDTH;
            const aside = !bar ? 0 : u < FIELD_WIDTH / 2 === homeRight ? 4 : -4;
            const x = box.x + unit * (homeRight ? FIELD_WIDTH - u : u);
            const y = near ? box.y + box.h : box.y;
            return { n, x, y, lx: x + aside, ly: y + (near ? LABEL : -LABEL) };
        })
    );
    const next = $derived(corners[done]);
    const picking = $derived(!next && !refused);
</script>

{#if !next}<rect class="veil" x={box.x} y={box.y} width={box.w} height={box.h} />{/if}
{#if picking}
    <g data-testid="calibration-schema-checker">
        {#each checkers as c, i (i)}<circle class="pick" cx={c.x} cy={c.y} r={radius} />{/each}
    </g>
{:else}
    {#if done > 1}
        <polyline
            class="path"
            class:refused
            points={corners
                .slice(0, done)
                .map((c) => `${c.x},${c.y}`)
                .join(' ')}
        />
    {/if}
    {#each corners as c, i (c.n)}
        {#if i < done}<circle class="clicked" data-testid="calibration-schema-done" cx={c.x} cy={c.y} r="3" />{/if}
        {#if i !== done}<text class="number" class:clicked-number={i < done} x={c.lx} y={c.ly}>{c.n}</text>{/if}
    {/each}
    {#if next}
        <circle class="ring" cx={next.x} cy={next.y} r="6" />
        <circle class="spot" cx={next.x} cy={next.y} r="1.6" />
        <circle class="badge" cx={next.lx} cy={next.ly} r="8.5" />
        <text class="badge-number" x={next.lx} y={next.ly}>{next.n}</text>
    {/if}
{/if}

<style>
    .veil {
        fill: var(--color-surface);
        opacity: 0.6;
    }
    .pick {
        fill: var(--color-primary);
        stroke: var(--color-surface);
        stroke-width: 1.5;
    }
    .path {
        fill: none;
        stroke: var(--color-success);
        stroke-width: 2;
    }
    .path.refused {
        stroke: var(--color-danger);
    }
    .clicked {
        fill: var(--color-success);
        stroke: var(--color-surface);
    }
    .ring {
        fill: none;
        stroke: var(--color-primary);
        stroke-width: 2.5;
    }
    .spot,
    .badge {
        fill: var(--color-primary);
    }
    .number,
    .badge-number {
        font-size: var(--font-size-small);
        text-anchor: middle;
        dominant-baseline: central;
        fill: var(--color-text-muted);
    }
    .clicked-number {
        fill: var(--color-success);
    }
    .badge-number {
        fill: var(--color-on-primary);
        font-weight: 700;
    }
</style>
