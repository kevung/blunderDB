<script>
    // Un plateau éditable autonome : une position en XGID entre, l'XGID corrigé sort à chaque
    // geste. Les gestes sont ceux du mode EDIT du plateau principal (attachBoardInteractions) et
    // le dessin celui des diagrammes (boardScene), pour qu'une correction ici se fasse avec les
    // mêmes clics que partout ailleurs, sans toucher à la position du plateau principal.
    import Two from 'two.js';
    import { onMount } from 'svelte';
    import { writable, get } from 'svelte/store';
    import { t, translate } from '../i18n';
    import { boardMetrics } from '../utils/boardGeometry.js';
    import { layerOf, drawStaticScene, drawDynamicScene, drawFrame } from '../utils/boardScene.js';
    import { defaultBoardConfig, applyPalette } from '../utils/boardConfig.js';
    import { attachBoardInteractions } from '../utils/boardInteractions.js';
    import { boardColorsStore } from '../stores/boardColorsStore.js';
    import { generateXGID } from '../services/xgid.js';
    import { positionOfXGID } from '../services/documentImportService.js';

    /** @typedef {{ onBoard: [number, number], off: [number, number] }} CheckerCounts */
    /** @type {{ xgid: string, orientation?: 'left'|'right', width?: number, height?: number, label?: string, counting?: boolean, onchange?: (xgid: string, counts: CheckerCounts) => void }}
     */
    let { xgid, orientation = 'right', width = 360, height = 263, label = '', counting = false, onchange = undefined } = $props();

    const position = writable(/** @type {any} */ (null));
    let root = $state(/** @type {HTMLDivElement|undefined} */ (undefined));
    let host = $state(/** @type {HTMLDivElement|undefined} */ (undefined));
    let current = $state(/** @type {any} */ (null));
    // Le dernier XGID émis : le parent le renvoie en prop, il ne doit pas relire la position.
    let emitted = '';
    /** @type {Two|null} */
    let two = null;
    /** @type {{x: number, y: number, size: number}|null} */
    let cubeBox = null;
    /** @type {number[]} */
    let previousDice = [1, 1];

    const cfg = applyPalette(defaultBoardConfig(), get(boardColorsStore));
    $effect(() => {
        cfg.orientation = orientation;
        draw();
    });

    /** @param {any} pos */
    function countsOf(pos) {
        /** @type {[number, number]} */
        const onBoard = [0, 0];
        for (const p of pos?.board?.points ?? []) if (p.color === 0 || p.color === 1) onBoard[p.color] += p.checkers;
        /** @type {CheckerCounts} */
        const c = { onBoard, off: [pos?.board?.bearoff?.[0] ?? 0, pos?.board?.bearoff?.[1] ?? 0] };
        return c;
    }
    const counts = $derived(countsOf(current));

    // Le dernier champ de l'XGID (videau maximal) n'est pas porté par la position lue : il ressort tel
    // qu'il est entré, sinon un premier geste au plateau le réécrirait à 0.
    let maxCube = '';
    /** @param {any} pos */
    function xgidOf(pos) {
        const out = generateXGID(pos);
        if (!maxCube || pos.max_cube) return out;
        return out.replace(/:[^:]*$/, `:${maxCube}`);
    }

    $effect(() => {
        const given = (xgid ?? '').trim().replace(/^XGID=/i, '');
        if (given === emitted) return;
        const fields = given.split(':');
        if (fields.length === 10 && /^\d+$/.test(fields[9])) maxCube = fields[9];
        let live = true;
        positionOfXGID(given).then((pos) => {
            if (!live) return;
            // Un XGID en cours de saisie ne se lit pas encore : le plateau garde la dernière position.
            if (!pos && get(position)) {
                emitted = given;
                return;
            }
            // La position lue n'est pas une correction : seul un geste ou une saisie en émet une.
            emitted = pos ? xgidOf(pos) : given;
            position.set(pos);
        });
        return () => {
            live = false;
        };
    });

    function draw() {
        const pos = get(position);
        if (!two) return;
        two.clear();
        if (!pos) {
            two.update();
            return;
        }
        const geom = boardMetrics(width, height, cfg.widthFactor);
        drawStaticScene(layerOf(two, two.makeGroup()), geom, cfg, pos.player_on_roll === 1);
        cubeBox = drawDynamicScene(layerOf(two, two.makeGroup()), geom, cfg, pos, {
            text: (/** @type {string} */ key, /** @type {any} */ params) => translate(`board.scene.${key}`, params),
            offeredCube: false,
            showPipcount: true
        });
        drawFrame(layerOf(two, two.makeGroup()), geom, cfg);
        two.update();
    }

    onMount(() => {
        if (!host) return;
        two = new Two({ type: Two.Types.svg, width, height }).appendTo(host);
        const svg = /** @type {SVGSVGElement} */ (two.renderer.domElement);
        svg.setAttribute('viewBox', `0 0 ${width} ${height}`);
        svg.setAttribute('data-testid', 'position-editor-surface');
        // The theme's surround, as around the main board; only an exported image keeps cream.
        svg.style.background = 'var(--color-page)';
        const detach = attachBoardInteractions(/** @type {any} */ (svg), {
            getMode: () => 'EDIT',
            // A reading is corrected stack by stack: a click adds one checker (applyCheckerStep).
            counting: () => counting,
            getSize: () => ({ width, height }),
            cfg,
            getCubeBox: () => cubeBox,
            stores: {
                position,
                structureMode: writable('none'),
                // Comme la structure de recherche : un camp déjà à 15 pions accepte un pion de plus (le compte
                // passe en rouge), sans quoi il faudrait en retirer un avant de pouvoir en poser.
                activeTab: writable('search'),
                offeredCube: writable(false),
                // Ni Pile ni menu contextuel : ce plateau n'est pas celui de l'application.
                anyModalOpen: writable(true)
            },
            getPreviousDice: () => previousDice,
            setPreviousDice: (/** @type {number[]} */ d) => (previousDice = d.every((v) => v >= 1 && v <= 6) ? d : previousDice),
            openContextMenu: () => {}
        });
        const off = position.subscribe((pos) => {
            current = pos ? { ...pos } : null;
            draw();
            if (!pos) return;
            const next = xgidOf(pos);
            if (next === emitted) return;
            emitted = next;
            onchange?.(next, countsOf(pos));
        });
        return () => {
            off();
            detach();
            two?.clear();
            two = null;
        };
    });
</script>

<!-- Le plateau garde le focus après un clic : les touches de la modale (Entrée, Échap) lui
     parviennent encore, alors que le geste a quitté le champ texte. -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div class="position-editor" data-testid="position-editor" tabindex="-1" role="group" aria-label={label || undefined} bind:this={root} onmousedown={() => root?.focus()}>
    <div class="surface" bind:this={host}></div>
    {#if current}
        <div class="counts">
            {#each [0, 1] as side (side)}
                <span class="count" class:over={counts.onBoard[side] + counts.off[side] > 15} data-testid="position-editor-count-{side}">
                    <i class="swatch" style="background: {cfg.checker.colors[side]}"></i>{counts.onBoard[side]}
                    {#if counts.off[side] > 0}{$t('board.scene.off', { n: counts.off[side] })}{/if}
                </span>
            {/each}
        </div>
    {/if}
</div>

<style>
    .position-editor {
        outline: none;
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
    }
    .surface {
        cursor: pointer;
        user-select: none;
    }
    .surface :global(svg) {
        width: 100%;
        height: auto;
        display: block;
    }
    .counts {
        display: flex;
        gap: var(--space-3);
        font-variant-numeric: tabular-nums;
    }
    .count.over {
        color: var(--color-danger, inherit);
        font-weight: 600;
    }
    .swatch {
        display: inline-block;
        width: 0.8em;
        height: 0.8em;
        border-radius: 50%;
        border: 1px solid var(--color-border);
        margin-right: 0.3em;
        vertical-align: -0.05em;
    }
</style>
