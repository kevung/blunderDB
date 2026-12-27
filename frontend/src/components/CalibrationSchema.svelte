<script>
    // The diagram that shows which corner of the board to click next: the opening position seen from
    // the bottom player's side, its rim, and the marks (CalibrationMarks.svelte). The checkers are all
    // alike: whose are which is what the video tells.
    import { OPENING } from '../services/videoCalibration.js';
    import { SCHEMA } from '../services/calibrationSchema.js';
    import { TABLE_CORNERS, FIELD_WIDTH, checkerCenter, pointZone } from '../vision/geometry/index.js';
    import CalibrationMarks from './CalibrationMarks.svelte';

    /** @type {{ done: number, homeRight: boolean, scale?: number, refused?: boolean }} */
    let { done, homeRight, scale = 1, refused = false } = $props();

    const UNIT = 12;
    const RIM = 5;
    const FIELD = { x: 9, y: 22, w: FIELD_WIDTH * UNIT, h: 116 };
    const POINT = 48;
    /** Checkers overlap, so that the points stay short. */
    const STACK = 0.75;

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
                return { id: `${n}:${k}`, top: k === count - 1, cx: x(zone.base[0]), cy: y(zone.base[1]) - zone.dir[1] * deep * UNIT };
            });
        })
    );
    /** The top checker of each point. */
    const tops = $derived(checkers.filter((c) => c.top).map((c) => ({ x: c.cx, y: c.cy })));
    const R = UNIT / 2 - 0.4;
</script>

<svg
    class="schema"
    viewBox="0 0 {SCHEMA.w} {SCHEMA.h}"
    width={SCHEMA.w * scale}
    height={SCHEMA.h * scale}
    aria-hidden="true"
    data-testid="calibration-schema"
    data-next={TABLE_CORNERS[done] ?? ''}
    data-home={homeRight ? 'right' : 'left'}
>
    <rect class="rim" x={FIELD.x - RIM} y={FIELD.y - RIM} width={FIELD.w + 2 * RIM} height={FIELD.h + 2 * RIM} rx="3" />
    <rect class="table" x={FIELD.x} y={FIELD.y} width={(FIELD_WIDTH - 1) * UNIT * 0.5} height={FIELD.h} />
    <rect class="table" x={FIELD.x + ((FIELD_WIDTH + 1) * UNIT) / 2} y={FIELD.y} width={(FIELD_WIDTH - 1) * UNIT * 0.5} height={FIELD.h} />
    {#each points as p (p.n)}<polygon class="point" class:odd={p.n % 2 === 1} points={p.d} />{/each}
    <g class="checkers">
        {#each checkers as c (c.id)}<circle cx={c.cx} cy={c.cy} r={R} />{/each}
    </g>
    <CalibrationMarks box={FIELD} {homeRight} {done} {refused} checkers={tops} radius={R} />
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
</style>
