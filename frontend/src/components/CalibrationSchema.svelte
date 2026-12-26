<script>
    // The diagram that shows which corner of the board to click next: the opening position seen from
    // the bottom player's side, its rim, the corners done and the one expected. Player 1's checker is
    // drawn half dark, half light: its colour is what the video tells.
    import { OPENING } from '../services/videoCalibration.js';
    import { SCHEMA } from '../services/calibrationSchema.js';
    import { TABLE_CORNERS, FIELD_WIDTH, FIELD_HEIGHT, checkerCenter, pointZone } from '../vision/geometry/index.js';

    /** @type {{ done: number, homeRight: boolean, scale?: number, refused?: boolean }} */
    let { done, homeRight, scale = 1, refused = false } = $props();

    const UNIT = 12;
    const RIM = 5;
    const FIELD = { x: 9, y: 22, w: FIELD_WIDTH * UNIT, h: 116 };
    const POINT = 48;
    /** Checkers overlap, so that the points stay short. */
    const STACK = 0.75;
    const EXAMPLE = '6:4';

    const x = (/** @type {number} */ u) => FIELD.x + UNIT * (homeRight ? FIELD_WIDTH - u : u);
    const y = (/** @type {number} */ v) => FIELD.y + (v === 0 ? FIELD.h : 0);

    const points = $derived(
        Array.from({ length: 24 }, (_, i) => {
            const { rect, base, dir } = pointZone(i + 1);
            return { n: i + 1, d: `${x(rect.x0)},${y(base[1])} ${x(rect.x1)},${y(base[1])} ${x(base[0])},${y(base[1]) - dir[1] * POINT}` };
        })
    );
    const checkers = $derived(
        Object.entries(OPENING).flatMap(([n, [, count]]) => {
            const zone = pointZone(Number(n));
            return Array.from({ length: count }, (_, k) => {
                const deep = Math.abs(checkerCenter(zone, 0)[1] - zone.base[1]) + k * STACK;
                return { id: `${n}:${k}`, cx: x(zone.base[0]), cy: y(zone.base[1]) - zone.dir[1] * deep * UNIT };
            });
        })
    );
    const corners = $derived(
        TABLE_CORNERS.map((n, i) => {
            const { rect } = pointZone(n);
            const near = n <= 12;
            // Walking round, the first corner of a table has it ahead, the second behind.
            const u = near === (i % 2 === 1) ? rect.x1 : rect.x0;
            const bar = u > 0 && u < FIELD_WIDTH;
            const aside = !bar ? 0 : u < FIELD_WIDTH / 2 === homeRight ? 4 : -4;
            return { n, x: x(u), y: y(near ? 0 : FIELD_HEIGHT), lx: x(u) + aside, ly: near ? SCHEMA.h - 9 : 9 };
        })
    );
    const next = $derived(corners[done]);
    const example = $derived(checkers.find((c) => c.id === EXAMPLE));
    const R = UNIT / 2 - 0.4;
</script>

<svg
    class="schema"
    viewBox="0 0 {SCHEMA.w} {SCHEMA.h}"
    width={SCHEMA.w * scale}
    height={SCHEMA.h * scale}
    aria-hidden="true"
    data-testid="calibration-schema"
    data-next={next?.n ?? ''}
    data-home={homeRight ? 'right' : 'left'}
>
    <rect class="rim" x={FIELD.x - RIM} y={FIELD.y - RIM} width={FIELD.w + 2 * RIM} height={FIELD.h + 2 * RIM} rx="3" />
    <rect class="table" x={FIELD.x} y={FIELD.y} width={(FIELD_WIDTH - 1) * UNIT * 0.5} height={FIELD.h} />
    <rect class="table" x={FIELD.x + ((FIELD_WIDTH + 1) * UNIT) / 2} y={FIELD.y} width={(FIELD_WIDTH - 1) * UNIT * 0.5} height={FIELD.h} />
    {#each points as p (p.n)}<polygon class="point" class:odd={p.n % 2 === 1} points={p.d} />{/each}
    <g class="checkers" class:faded={!next}>
        {#each checkers as c (c.id)}<circle cx={c.cx} cy={c.cy} r={R} />{/each}
    </g>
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
    {:else if example && !refused}
        <g data-testid="calibration-schema-checker" transform="translate({example.cx} {example.cy})">
            <circle class="half-light" r="7" />
            <path class="half-dark" d="M0,-7 A7,7 0 0 0 0,7 Z" />
            <circle class="ring" r="9" />
        </g>
    {/if}
</svg>

<style>
    .schema {
        display: block;
        border: 1px solid var(--color-control-border);
        border-radius: var(--radius);
        background: var(--color-surface);
        box-shadow: var(--shadow-elevated);
    }
    .rim {
        fill: var(--color-control-border);
    }
    .table {
        fill: var(--color-surface);
    }
    .point {
        fill: var(--color-border);
        opacity: 0.45;
    }
    .point.odd {
        opacity: 0.9;
    }
    .checkers circle {
        fill: var(--color-text-muted);
        stroke: var(--color-surface);
        stroke-width: 0.8;
    }
    .faded {
        opacity: 0.4;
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
    .half-light {
        fill: var(--color-surface);
        stroke: var(--color-text);
    }
    .half-dark {
        fill: var(--color-text);
    }
</style>
