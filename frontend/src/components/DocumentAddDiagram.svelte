<script>
    // Un diagramme que la lecture a manqué : sur la page entière, la personne en trace la zone coin
    // à coin, puis Go la relit avec le même lecteur et l'entrée prend sa place dans le Relevé.
    import { t } from '../i18n';
    import { documentImportStore } from '../stores/documentImportStore.js';
    import { startAdding, cancelAdding, setAddingZone, applyAdding } from '../services/documentImportService.js';

    let { busy = false } = $props();

    const a = $derived($documentImportStore.adding);

    /** @type {HTMLDivElement|undefined} */
    let surface = $state();
    /** @type {{x: number, y: number}|null} */
    let dragFrom = $state(null);
    /** @type {{x: number, y: number}|null} */
    let dragTo = $state(null);
    let reading = $state(false);

    /** @param {MouseEvent} e */
    function at(e) {
        const r = /** @type {HTMLDivElement} */ (surface).getBoundingClientRect();
        const clamp = (/** @type {number} */ v) => Math.min(1, Math.max(0, v));
        return { x: clamp((e.clientX - r.left) / r.width), y: clamp((e.clientY - r.top) / r.height) };
    }

    /** @param {MouseEvent} e */
    function down(e) {
        if (!a || e.button !== 0) return;
        dragFrom = at(e);
        dragTo = dragFrom;
    }
    /** @param {MouseEvent} e */
    function move(e) {
        if (dragFrom) dragTo = at(e);
    }
    function up() {
        const z = drag;
        dragFrom = null;
        dragTo = null;
        if (z && z.w > 0.02 && z.h > 0.02) setAddingZone(z);
    }

    const drag = $derived.by(() => {
        const from = dragFrom;
        const to = dragTo;
        return from && to ? { x: Math.min(from.x, to.x), y: Math.min(from.y, to.y), w: Math.abs(to.x - from.x), h: Math.abs(to.y - from.y) } : null;
    });
    const zone = $derived(drag ?? a?.zone ?? null);

    async function apply() {
        reading = true;
        try {
            await applyAdding();
        } finally {
            reading = false;
        }
    }
</script>

{#if a}
    <section class="add" data-testid="document-add">
        <div class="add-bar" role="toolbar">
            <span>{$t('documentImport.add.hint')}</span>
            <span class="add-page">
                <button type="button" aria-label={$t('documentImport.calibrate.previous')} disabled={a.page <= 1} onclick={() => startAdding(a.page - 1)}>‹</button>
                <span data-testid="document-add-page">{$t('documentImport.calibrate.page', { page: a.page })}</span>
                <button type="button" aria-label={$t('documentImport.calibrate.next')} onclick={() => startAdding(a.page + 1)}>›</button>
            </span>
        </div>
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="add-stage">
            <div class="add-page-image" data-testid="document-add-surface" bind:this={surface} onmousedown={down} onmousemove={move} onmouseup={up} onmouseleave={up}>
                <img src={a.image} alt={$t('documentImport.calibrate.page', { page: a.page })} draggable="false" />
                <svg viewBox="0 0 1 1" preserveAspectRatio="none" aria-hidden="true">
                    {#if zone}<rect class="mk-zone" x={zone.x} y={zone.y} width={zone.w} height={zone.h} />{/if}
                </svg>
            </div>
        </div>
        <div class="add-actions">
            <button type="button" data-testid="document-add-cancel" onclick={cancelAdding}>{$t('common.cancel')}</button>
            <button type="button" class="primary" data-testid="document-add-apply" disabled={!a.zone || busy || reading} onclick={apply}>{$t('documentImport.add.apply')}</button>
        </div>
    </section>
{/if}

<style>
    .add {
        flex: 1;
        min-height: 0;
        display: flex;
        flex-direction: column;
    }
    /* The page is sized by this box (container units), so it fits the height left. */
    .add-stage {
        flex: 1;
        min-height: 0;
        container-type: size;
        display: flex;
        justify-content: center;
        align-items: flex-start;
    }
    .add-bar {
        display: flex;
        flex-wrap: wrap;
        gap: var(--space-1);
        align-items: center;
        margin-bottom: var(--space-2);
    }
    .add-page {
        margin-left: auto;
        display: flex;
        gap: var(--space-1);
        align-items: center;
    }
    .add-page-image {
        position: relative;
        display: inline-block;
        max-width: 100cqw;
        cursor: crosshair;
        user-select: none;
    }
    .add-page-image img {
        display: block;
        max-width: 100%;
        max-height: 100cqh;
    }
    .add-page-image svg {
        position: absolute;
        inset: 0;
        width: 100%;
        height: 100%;
        pointer-events: none;
    }
    .mk-zone {
        fill: var(--color-primary);
        fill-opacity: 0.1;
        stroke: var(--color-primary);
        stroke-width: 2px;
        vector-effect: non-scaling-stroke;
    }
    .add-actions {
        display: flex;
        justify-content: flex-end;
        gap: var(--space-2);
        margin-top: var(--space-2);
    }
</style>
