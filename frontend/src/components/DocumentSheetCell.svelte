<script>
    // Une entrée de la planche en petit : la vignette du diagramme d'origine, et, dans la
    // grille, le plateau redessiné à côté. Rien n'est demandé à Go avant que la cellule
    // n'approche de l'écran : un livre compte des centaines de diagrammes.
    import { t } from '../i18n';
    import { diagramImage, positionOfXGID } from '../services/documentImportService.js';
    import { renderPositionSVG } from '../services/diagramService.js';
    import { sheetCategory } from '../stores/documentImportStore.js';

    /** @type {{ entry: import('../stores/documentImportStore.js').SheetEntry, board?: boolean, orientation?: 'left'|'right', current?: boolean, selected?: boolean, marked?: boolean, stateLabel: string, onclick: (event: MouseEvent) => void }} */
    let { entry, board = false, orientation = 'right', current = false, selected = false, marked = false, stateLabel, onclick } = $props();

    let root = $state(/** @type {HTMLButtonElement|undefined} */ (undefined));
    let near = $state(false);
    let image = $state('');
    let svg = $state('');
    // The original answered: a diagram drawn with a board font has none to crop, and the
    // redrawn board stands in its place rather than an empty frame.
    let asked = $state(false);
    const category = $derived(sheetCategory(entry));

    $effect(() => {
        const el = root;
        if (!el) return;
        if (typeof IntersectionObserver === 'undefined') {
            near = true;
            return;
        }
        const io = new IntersectionObserver(
            (seen) => {
                if (seen.some((s) => s.isIntersecting)) {
                    near = true;
                    io.disconnect();
                }
            },
            { rootMargin: '200px' }
        );
        io.observe(el);
        return () => io.disconnect();
    });

    $effect(() => {
        const e = entry;
        if (!near) return;
        let live = true;
        asked = false;
        diagramImage(e).then((url) => {
            if (!live) return;
            image = url;
            asked = true;
        });
        return () => {
            live = false;
        };
    });

    $effect(() => {
        const xgid = entry.position;
        const side = orientation;
        const stand = asked && !image;
        if (!(board || stand) || !near) return;
        let live = true;
        positionOfXGID(xgid).then((pos) => {
            if (live) svg = pos ? renderPositionSVG(pos, { width: 240, height: 175, orientation: side }) : '';
        });
        return () => {
            live = false;
        };
    });

    $effect(() => {
        if (current) root?.scrollIntoView?.({ block: 'nearest' });
    });
</script>

<button
    type="button"
    class="cell {category}"
    class:board
    class:current
    class:selected
    class:marked
    bind:this={root}
    data-testid="document-sheet-cell-{entry.rank}"
    data-category={category}
    aria-pressed={selected}
    title="{entry.reference} · {stateLabel}"
    tabindex="-1"
    {onclick}
>
    <span class="dot" aria-hidden="true"></span>
    {#if entry.provisional}<span class="provisional" data-testid="document-sheet-cell-provisional-{entry.rank}" title={$t('documentImport.live.provisionalTitle')}>~</span>{/if}
    {#if entry.replayed?.length}<span class="replayed" data-testid="document-sheet-cell-replayed-{entry.rank}" aria-hidden="true">↻</span>{/if}
    {#if image}
        <img src={image} alt={entry.reference} loading="lazy" />
    {:else if asked && svg && !board}
        <span class="read stand" data-testid="document-sheet-redrawn">
            <!-- eslint-disable-next-line svelte/no-at-html-tags -- SVG rendu par diagramService depuis une position, sans texte venu du document -->
            {@html svg}
        </span>
    {:else}
        <span class="ref">{entry.reference}</span>
    {/if}
    {#if board}
        <span class="read">
            {#if svg}
                <!-- eslint-disable-next-line svelte/no-at-html-tags -- SVG rendu par diagramService depuis une position, sans texte venu du document -->
                {@html svg}
            {/if}
        </span>
    {/if}
</button>

<style>
    .cell {
        position: relative;
        display: flex;
        gap: var(--space-1);
        align-items: center;
        justify-content: center;
        padding: 2px;
        min-height: 48px;
        border: 2px solid transparent;
        background: var(--color-surface);
        font-size: var(--font-size-small);
        cursor: pointer;
        content-visibility: auto;
        contain-intrinsic-size: 96px 72px;
    }
    .cell:not(.board) {
        width: 96px;
    }
    /* In the grid both halves keep the board's ratio, so every pair has the same height and the
       grid can count the rows that fit. */
    .cell.board {
        width: 100%;
        content-visibility: visible;
    }
    .cell.board > img,
    .cell.board > .ref,
    .cell.board .read {
        aspect-ratio: 240 / 175;
    }
    .cell.board > img {
        object-fit: contain;
    }
    .cell.board > .ref {
        width: 50%;
        display: flex;
        align-items: center;
        justify-content: center;
    }
    .cell img {
        max-width: 100%;
        max-height: 72px;
        display: block;
    }
    .cell.board img,
    .cell.board .read {
        width: 50%;
        max-height: none;
    }
    .read :global(svg) {
        width: 100%;
        height: auto;
        display: block;
    }
    .ref {
        color: var(--color-text-muted);
        overflow: hidden;
        text-overflow: ellipsis;
    }
    .cell.selected {
        border-color: var(--color-primary);
        background: var(--color-row-hover);
    }
    .cell.current {
        border-color: var(--color-text);
    }
    .cell.marked {
        border-color: var(--color-danger);
        outline: 2px solid var(--color-danger);
    }
    .replayed {
        position: absolute;
        top: 0;
        right: 3px;
        font-size: var(--font-size-small);
        line-height: 1;
        color: var(--color-primary);
    }
    .dot {
        position: absolute;
        top: 3px;
        left: 3px;
        width: 10px;
        height: 10px;
        border-radius: 50%;
        border: 1px solid var(--color-surface);
        background: var(--color-text-muted);
    }
    .provisional {
        position: absolute;
        top: 0;
        right: 16px;
        color: var(--color-warning);
        font-weight: 700;
    }
    .sure .dot {
        background: var(--color-primary);
    }
    .complete .dot {
        background: var(--color-surface-alt);
        border: 2px solid var(--color-primary);
    }
    .to-verify .dot {
        background: var(--color-text-muted);
    }
    .uncertain .dot {
        background: var(--color-danger);
    }
    .verified .dot {
        background: var(--color-primary);
        box-shadow: 0 0 0 2px var(--color-primary);
    }
    .sampled .dot {
        background: transparent;
        border: 2px dashed var(--color-primary);
    }
    .rejected .dot {
        background: var(--color-text);
    }
    .rejected img {
        opacity: 0.35;
    }
</style>
