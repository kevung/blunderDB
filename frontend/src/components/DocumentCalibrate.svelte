<script>
    // Le repli assisté, étape temporaire de l'assistant d'import : sur une page entière, la
    // personne désigne ce qu'elle veut (plateau, un pion de chaque camp, le jan du joueur du bas,
    // une pile et son compte, la place des pips), puis relit le document sous ce profil.
    import { t } from '../i18n';
    import { documentImportStore } from '../stores/documentImportStore.js';
    import { startCalibration, cancelCalibration, setCalibrationGesture, setCalibrationMarks, calibrationOf, applyCalibration } from '../services/documentImportService.js';

    let { busy = false } = $props();

    const c = $derived($documentImportStore.calibration);
    const m = $derived(c?.marks ?? {});
    const ready = $derived(!!c && !!calibrationOf(c));
    /** @type {import('../stores/documentImportStore.js').CalibrationGesture[]} */
    const GESTURES = ['field', 'bottom', 'top', 'home', 'stack', 'pips'];
    const LABELS = {
        field: 'documentImport.calibrate.field',
        bottom: 'documentImport.calibrate.bottom',
        top: 'documentImport.calibrate.top',
        home: 'documentImport.calibrate.home',
        stack: 'documentImport.calibrate.stack',
        pips: 'documentImport.calibrate.pips'
    };

    /** @type {HTMLDivElement|undefined} */
    let surface = $state();
    /** @type {{x: number, y: number}|null} */
    let dragFrom = $state(null);
    /** @type {{x: number, y: number}|null} */
    let dragTo = $state(null);

    /** @param {MouseEvent} e */
    function at(e) {
        const r = /** @type {HTMLDivElement} */ (surface).getBoundingClientRect();
        const clamp = (/** @type {number} */ v) => Math.min(1, Math.max(0.0001, v));
        return { x: clamp((e.clientX - r.left) / r.width), y: clamp((e.clientY - r.top) / r.height) };
    }

    /** @param {import('../stores/documentImportStore.js').CalibrationGesture} g */
    function done(g) {
        const next = GESTURES[GESTURES.indexOf(g) + 1];
        if (next) setCalibrationGesture(next);
    }

    /** @param {MouseEvent} e */
    function down(e) {
        if (!c || e.button !== 0) return;
        const p = at(e);
        switch (c.gesture) {
            case 'field':
                dragFrom = p;
                dragTo = p;
                break;
            case 'bottom':
            case 'top':
            case 'pips':
                setCalibrationMarks({ [c.gesture]: p });
                done(c.gesture);
                break;
            case 'home': {
                const mid = m.field ? m.field.x + m.field.w / 2 : 0.5;
                setCalibrationMarks({ home: p.x < mid ? 'left' : 'right' });
                done('home');
                break;
            }
            case 'stack':
                if (!m.stackBase || m.stackTop) setCalibrationMarks({ stackBase: p, stackTop: undefined, stackCount: undefined });
                else setCalibrationMarks({ stackTop: p });
                break;
        }
    }
    /** @param {MouseEvent} e */
    function move(e) {
        if (dragFrom) dragTo = at(e);
    }
    function up() {
        if (dragFrom && dragTo) {
            const x = Math.min(dragFrom.x, dragTo.x);
            const y = Math.min(dragFrom.y, dragTo.y);
            const w = Math.abs(dragTo.x - dragFrom.x);
            const h = Math.abs(dragTo.y - dragFrom.y);
            if (w > 0.02 && h > 0.02) {
                setCalibrationMarks({ field: { x, y, w, h } });
                done('field');
            }
        }
        dragFrom = null;
        dragTo = null;
    }

    const drag = $derived.by(() => {
        const from = dragFrom;
        const to = dragTo;
        return from && to ? { x: Math.min(from.x, to.x), y: Math.min(from.y, to.y), w: Math.abs(to.x - from.x), h: Math.abs(to.y - from.y) } : null;
    });
    const homeMark = $derived.by(() => {
        if (!m.home) return null;
        const f = m.field ?? { x: 0, y: 0, w: 1, h: 1 };
        return { x: m.home === 'left' ? f.x : f.x + f.w / 2, y: f.y + f.h / 2, w: f.w / 2, h: f.h / 2 };
    });
</script>

{#if c}
    <section class="cal" data-testid="document-calibrate">
        <div class="cal-bar" role="toolbar">
            {#each GESTURES as g (g)}
                <button
                    type="button"
                    class:current={c.gesture === g}
                    class:set={g === 'stack' ? !!m.stackTop : !!m[g === 'field' ? 'field' : g]}
                    data-testid={`document-calibrate-${g}`}
                    aria-pressed={c.gesture === g}
                    onclick={() => setCalibrationGesture(g)}
                >
                    {$t(LABELS[g])}
                </button>
            {/each}
            {#if c.gesture === 'stack' && m.stackTop}
                <input
                    type="number"
                    min="2"
                    max="15"
                    class="cal-count"
                    data-testid="document-calibrate-count"
                    aria-label={$t('documentImport.calibrate.count')}
                    value={m.stackCount ?? ''}
                    oninput={(e) => setCalibrationMarks({ stackCount: Number(e.currentTarget.value) || undefined })}
                />
            {/if}
            <span class="cal-page">
                <button type="button" aria-label={$t('documentImport.calibrate.previous')} disabled={c.page <= 1} onclick={() => startCalibration(c.page - 1)}>‹</button>
                <span data-testid="document-calibrate-page">{$t('documentImport.calibrate.page', { page: c.page })}</span>
                <button type="button" aria-label={$t('documentImport.calibrate.next')} onclick={() => startCalibration(c.page + 1)}>›</button>
            </span>
        </div>
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="cal-stage">
            <div class="cal-page-image" bind:this={surface} onmousedown={down} onmousemove={move} onmouseup={up} onmouseleave={up}>
                <img src={c.image} alt={$t('documentImport.calibrate.page', { page: c.page })} draggable="false" />
                <svg viewBox="0 0 1 1" preserveAspectRatio="none" aria-hidden="true">
                    {#if m.field}<rect class="mk-field" x={m.field.x} y={m.field.y} width={m.field.w} height={m.field.h} />{/if}
                    {#if drag}<rect class="mk-field" x={drag.x} y={drag.y} width={drag.w} height={drag.h} />{/if}
                    {#if homeMark}<rect class="mk-home" x={homeMark.x} y={homeMark.y} width={homeMark.w} height={homeMark.h} />{/if}
                    {#if m.bottom}<circle class="mk-bottom" cx={m.bottom.x} cy={m.bottom.y} r="0.008" />{/if}
                    {#if m.top}<circle class="mk-top" cx={m.top.x} cy={m.top.y} r="0.008" />{/if}
                    {#if m.stackBase && m.stackTop}<line class="mk-stack" x1={m.stackBase.x} y1={m.stackBase.y} x2={m.stackTop.x} y2={m.stackTop.y} />{/if}
                    {#if m.stackBase}<circle class="mk-stack" cx={m.stackBase.x} cy={m.stackBase.y} r="0.005" />{/if}
                    {#if m.pips}<circle class="mk-pips" cx={m.pips.x} cy={m.pips.y} r="0.008" />{/if}
                </svg>
            </div>
        </div>
        <div class="cal-actions">
            <button type="button" data-testid="document-calibrate-cancel" onclick={cancelCalibration}>{$t('common.cancel')}</button>
            <button type="button" class="primary" data-testid="document-calibrate-apply" disabled={!ready || busy} onclick={applyCalibration}>{$t('documentImport.calibrate.apply')}</button>
        </div>
    </section>
{/if}

<style>
    .cal {
        flex: 1;
        min-height: 0;
        display: flex;
        flex-direction: column;
    }
    /* The page is sized by this box (container units), so it fits the height left. */
    .cal-stage {
        flex: 1;
        min-height: 0;
        container-type: size;
        display: flex;
        justify-content: center;
        align-items: flex-start;
    }
    .cal-bar {
        display: flex;
        flex-wrap: wrap;
        gap: var(--space-1);
        align-items: center;
        margin-bottom: var(--space-2);
    }
    .cal-bar button.current {
        outline: 2px solid var(--color-text);
    }
    .cal-bar button.set::after {
        content: ' ✓';
    }
    .cal-count {
        width: 4em;
    }
    .cal-page {
        margin-left: auto;
        display: flex;
        gap: var(--space-1);
        align-items: center;
    }
    .cal-page-image {
        position: relative;
        display: inline-block;
        max-width: 100cqw;
        cursor: crosshair;
        user-select: none;
    }
    .cal-page-image img {
        display: block;
        max-width: 100%;
        max-height: 100cqh;
    }
    .cal-page-image svg {
        position: absolute;
        inset: 0;
        width: 100%;
        height: 100%;
        pointer-events: none;
    }
    .mk-field {
        fill: none;
        stroke: var(--color-primary);
        stroke-width: 2px;
        vector-effect: non-scaling-stroke;
    }
    .mk-home {
        fill: var(--color-primary);
        fill-opacity: 0.15;
    }
    .mk-bottom,
    .mk-top,
    .mk-pips,
    .mk-stack {
        fill: none;
        stroke-width: 2px;
        vector-effect: non-scaling-stroke;
    }
    .mk-bottom {
        stroke: var(--color-danger);
    }
    .mk-top {
        stroke: var(--color-text-muted);
    }
    .mk-stack {
        stroke: var(--color-primary);
    }
    .mk-pips {
        stroke: var(--color-text);
    }
    .cal-actions {
        display: flex;
        justify-content: flex-end;
        gap: var(--space-2);
        margin-top: var(--space-2);
    }
</style>
