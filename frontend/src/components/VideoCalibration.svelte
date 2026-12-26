<script>
    // Calibration of the board in the picture: the eight corners of the two tables, walking round
    // the board in the bottom player's numbering, then a checker of player 1; a loupe to place them,
    // ghost checkers drawn from the resulting homographies to judge the fit, calibrations named and kept
    // per draft. A corner the camera cut is clicked beyond the picture's edge, which is drawn back
    // meanwhile. It lays itself over the <video> element it is given; it reads no pixel except
    // to magnify the picture under the pointer. `viewLost` is the vision core's verdict.
    import { onMount, untrack } from 'svelte';
    import { t } from '../i18n';
    import { TABLE_CORNERS, bandAt, invertHomography } from '../vision/geometry/index.js';
    import { closeOnEscape } from '../services/escapeService.js';
    import {
        loadCalibrations,
        saveCalibrations,
        freeName,
        pictureRect,
        pointerToPicture,
        scaleHomography,
        ghostCheckers,
        halfHomographies,
        calibrateTables,
        CORNER_MARGIN,
        overlayInFrame
    } from '../services/videoCalibration.js';

    /**
     * @type {{
     *   calibrationKey: string | number | null,
     *   video: HTMLVideoElement | null,
     *   rotation?: number,
     *   viewLost?: boolean,
     *   oncalibration?: (c: (import('../services/videoCalibration.js').Calibration & { imageToModel: number[] }) | null) => void
     * }}
     */
    let { calibrationKey, video, rotation = 0, viewLost = false, oncalibration = undefined } = $props();

    const LOUPE = 120;
    const LOUPE_SPAN = 32;
    /**
     * A paused video may report its instant a hair differently. Shorter than a frame up to 100 a
     * second; at 120 the next frame, 8 ms away, passes for the same one and shows the same board.
     */
    const SAME_FRAME_MS = 10;

    let set = $state(untrack(() => loadCalibrations(calibrationKey)));
    /** @type {[number, number][] | null} null when not capturing */
    let capture = $state(null);
    /** The instant of the frame the first corner was clicked on: every other click must be on it too. */
    let captureMs = 0;
    /** @type {[number, number][] | null} the corners of the overlay being traced, null when not tracing */
    let tracing = $state(null);
    const capturing = $derived(capture !== null || tracing !== null);
    let failed = $state(/** @type {'' | 'corners' | 'moved'} */ (''));
    /** The picture of the instant asked for is not on screen yet: no click is taken on the one before. */
    let waiting = $state(false);
    let overlayTooSmall = $state(false);
    let ghosts = $state(false);
    /** @type {HTMLDivElement | null} */
    let box = $state(null);
    /** @type {HTMLCanvasElement | null} */
    let canvas = $state(null);
    let size = $state({ w: 0, h: 0 });
    /** @type {{ x: number, y: number, fx: number, fy: number } | null} */
    let pointer = $state(null);

    const active = $derived(set.items.find((c) => c.name === set.active) ?? null);
    const margin = $derived(capture ? CORNER_MARGIN : 0);
    const scale = $derived(1 / (1 + 2 * margin));
    const pic = $derived(pictureRect(size.w, size.h, video?.videoWidth ?? 0, video?.videoHeight ?? 0, scale));
    // The pane's own transform of a turned video, scaled last so that it keeps its centre.
    $effect(() => {
        if (!video || scale === 1) return;
        const style = video.style;
        style.transform = `${rotation ? `translate(-50%, -50%) rotate(${rotation}deg) ` : ''}scale(${scale})`;
        return () => {
            style.transform = '';
        };
    });
    const toPixels = $derived.by(() => {
        if (!active || !(pic.w > 0)) return null;
        const { home, outer } = halfHomographies(active);
        return { home: scaleHomography(home, pic.w, pic.h), outer: scaleHomography(outer, pic.w, pic.h) };
    });
    // A draft opened later reads its own calibrations; the first read is the initial state.
    let lastKey = untrack(() => calibrationKey);
    $effect(() => {
        const key = calibrationKey;
        if (key === lastKey) return;
        lastKey = key;
        set = loadCalibrations(key);
        capture = null;
        tracing = null;
    });

    // The caller learns the calibration in force, in fractions of the picture's width and height.
    $effect(() => {
        const a = active;
        const inverse = a ? invertHomography(a.modelToImage) : null;
        untrack(() => oncalibration?.(a && inverse ? { ...$state.snapshot(a), imageToModel: inverse } : null));
    });

    function measure() {
        if (box) size = { w: box.offsetWidth, h: box.offsetHeight };
    }
    onMount(() => {
        measure();
        if (typeof ResizeObserver === 'undefined' || !box) return;
        const ro = new ResizeObserver(measure);
        ro.observe(box);
        return () => ro.disconnect();
    });

    /** @param {Partial<typeof set>} patch */
    function commit(patch) {
        set = { ...set, ...patch };
        saveCalibrations(calibrationKey, set);
    }

    export function startCapture() {
        measure();
        // Every corner and the checker are clicked on one frame, whose instant is kept.
        video?.pause();
        capture = [];
        failed = '';
        overlayTooSmall = false;
        pointer = null;
    }
    function startTracing() {
        measure();
        tracing = [];
        capture = null;
        failed = '';
        overlayTooSmall = false;
        pointer = null;
    }
    function cancelCapture() {
        capture = null;
        tracing = null;
        failed = '';
        overlayTooSmall = false;
        pointer = null;
    }

    $effect(() => {
        if (!capturing || !video?.addEventListener) return;
        const media = video;
        const look = () => (waiting = media.seeking);
        look();
        media.addEventListener('seeking', look);
        media.addEventListener('seeked', look);
        return () => {
            waiting = false;
            media.removeEventListener('seeking', look);
            media.removeEventListener('seeked', look);
        };
    });

    /** @param {PointerEvent} e */
    function locate(e) {
        if (!box) return null;
        measure();
        const r = box.getBoundingClientRect();
        const dx = e.clientX - (r.left + r.width / 2);
        const dy = e.clientY - (r.top + r.height / 2);
        const p = pointerToPicture(dx, dy, rotation, pictureRect(box.offsetWidth, box.offsetHeight, video?.videoWidth ?? 0, video?.videoHeight ?? 0, scale), box.offsetWidth, box.offsetHeight, margin);
        return p ? { x: e.clientX - r.left, y: e.clientY - r.top, fx: p[0], fy: p[1] } : null;
    }

    /** @param {PointerEvent} e */
    function onMove(e) {
        pointer = locate(e);
        drawLoupe();
    }

    /** @param {PointerEvent} e */
    function onClick(e) {
        if (e.button !== 0) return;
        const p = locate(e);
        if (!p) return;
        if (tracing) {
            if (tracing.length === 0) {
                tracing = [[p.fx, p.fy]];
                return;
            }
            const [a] = tracing;
            const x = Math.min(a[0], p.fx);
            const y = Math.min(a[1], p.fy);
            const rect = { x, y, w: Math.max(a[0], p.fx) - x, h: Math.max(a[1], p.fy) - y };
            tracing = null;
            pointer = null;
            if (!active) return;
            // The core's reduced frame is 320×180: a zone under its hash grid there is refused.
            if (!overlayInFrame(rect, 320, 180)) {
                overlayTooSmall = true;
                return;
            }
            const target = active;
            commit({ items: set.items.map((c) => (c === target ? { ...c, overlay: rect } : c)) });
            return;
        }
        if (!capture) return;
        // The instant asked for is not yet that of the picture on screen.
        if (capture.length === 0 && video?.seeking) return;
        failed = '';
        overlayTooSmall = false;
        const at = /** @type {[number, number]} */ ([p.fx, p.fy]);
        const now = Math.round((video?.currentTime ?? 0) * 1000);
        if (capture.length === 0) captureMs = now;
        else if (Math.abs(now - captureMs) >= SAME_FRAME_MS) {
            failed = 'moved';
            capture = [];
            return;
        }
        if (capture.length < TABLE_CORNERS.length) {
            const corners = [...capture, at];
            failed = corners.length === TABLE_CORNERS.length && !calibrateTables(corners) ? 'corners' : '';
            capture = failed ? [] : corners;
            return;
        }
        const board = calibrateTables(capture);
        // A corner may be guessed beyond the picture; a checker is read in it.
        const visible = Math.min(...at) >= 0 && Math.max(...at) <= 1;
        if (!board || !visible || bandAt(capture, at) === null) {
            failed = 'corners';
            return;
        }
        const name = freeName(set.items, $t('video.calibDefaultName'));
        const player1 = { at, ms: captureMs };
        capture = null;
        pointer = null;
        commit({ items: [...set.items, { name, ...board, player1 }], active: name });
    }

    // The loupe shows the picture as the screen shows it, so it is turned with the video.
    function drawLoupe() {
        const ctx = canvas?.getContext?.('2d');
        const p = /** @type {{ fx: number, fy: number } | null} */ (pointer);
        if (!ctx || !video || !p || !video.videoWidth) return;
        const half = LOUPE_SPAN / 2;
        ctx.save();
        ctx.clearRect(0, 0, LOUPE, LOUPE);
        ctx.translate(LOUPE / 2, LOUPE / 2);
        ctx.rotate((rotation * Math.PI) / 180);
        try {
            const k = LOUPE / LOUPE_SPAN;
            ctx.drawImage(video, p.fx * video.videoWidth - half, p.fy * video.videoHeight - half, LOUPE_SPAN, LOUPE_SPAN, -LOUPE / 2, -LOUPE / 2, LOUPE_SPAN * k, LOUPE_SPAN * k);
        } catch (_e) {
            /* the frame is not drawable yet: the loupe stays empty */
        }
        ctx.restore();
    }
    // Drawn as soon as the canvas exists and the pointer moves, and again as the video plays.
    $effect(() => {
        if (!capturing || !pointer || !canvas) return;
        drawLoupe();
        const id = setInterval(drawLoupe, 100);
        return () => clearInterval(id);
    });

    /** @param {string} name */
    function select(name) {
        commit({ active: name });
    }
    function clearOverlay() {
        const target = active;
        if (!target) return;
        const rest = { ...target };
        delete rest.overlay;
        commit({ items: set.items.map((c) => (c === target ? rest : c)) });
    }
    function remove() {
        if (!active) return;
        const items = set.items.filter((c) => c !== active);
        commit({ items, active: items[0]?.name ?? null });
    }
    /** @param {string} value */
    function rename(value) {
        const name = value.trim();
        if (!active || !name || name === active.name || set.items.some((c) => c.name === name)) return;
        const old = active;
        commit({ items: set.items.map((c) => (c === old ? { ...c, name } : c)), active: name });
    }

    $effect(() => {
        if (capturing) return closeOnEscape(cancelCapture);
    });

    // The opening position's checkers, carried to the picture's pixels.
    const ghostShapes = $derived(toPixels ? ghostCheckers(toPixels).map((g) => ({ id: g.id, side: g.side, d: g.points.map((q) => `${q[0].toFixed(1)},${q[1].toFixed(1)}`).join(' ') })) : []);

    // The box turns as the video does, so what happens in it is in the unturned picture's frame.
    const sideways = $derived(rotation === 90 || rotation === 270);
    const loupeLeft = $derived.by(() => {
        const p = /** @type {{ x: number, y: number } | null} */ (pointer);
        return !p || p.x > 160 || p.y > 160;
    });
</script>

<div class="calib" data-testid="video-calibration" data-state={capturing ? 'capturing' : active ? 'ready' : 'none'}>
    <div class="calib-box" class:turned={rotation !== 0} class:sideways style:--turn="{rotation}deg" bind:this={box}>
        <div class="calib-picture" style:left="{pic.x}px" style:top="{pic.y}px" style:width="{pic.w}px" style:height="{pic.h}px">
            {#if pic.w > 0}
                <svg viewBox="0 0 {pic.w} {pic.h}" width={pic.w} height={pic.h} aria-hidden="true">
                    {#if ghosts && !capture}
                        {#each ghostShapes as g (g.id)}
                            <polygon class="ghost {g.side}" data-testid="calibration-ghost" data-side={g.side} points={g.d} />
                        {/each}
                    {/if}
                    {#each capture ?? [] as c, i (i)}
                        <circle class="dot" data-testid="calibration-click" cx={c[0] * pic.w} cy={c[1] * pic.h} r="4" />
                    {/each}
                    {#each tracing ?? [] as c, i (i)}
                        <circle class="dot" data-testid="calibration-overlay-click" cx={c[0] * pic.w} cy={c[1] * pic.h} r="4" />
                    {/each}
                    {#if import.meta.env.DEV && active?.overlay && !capturing}
                        <rect
                            class="overlay-zone"
                            data-testid="calibration-overlay-zone"
                            x={active.overlay.x * pic.w}
                            y={active.overlay.y * pic.h}
                            width={active.overlay.w * pic.w}
                            height={active.overlay.h * pic.h}
                        />
                    {/if}
                </svg>
            {/if}
        </div>
        {#if capturing}
            <!-- svelte-ignore a11y_no_static_element_interactions -->
            <div class="calib-capture" class:waiting={waiting && capture?.length === 0} data-testid="calibration-capture" onpointermove={onMove} onpointerdown={onClick}></div>
        {/if}
    </div>

    {#if capturing && pointer}
        <div class="loupe" class:right={!loupeLeft} data-testid="calibration-loupe">
            <canvas bind:this={canvas} width={LOUPE} height={LOUPE}></canvas>
            <span class="cross" aria-hidden="true"></span>
        </div>
    {/if}

    <div class="calib-bar r{rotation}" role="toolbar" aria-label={$t('video.calibration')}>
        {#if failed}<span class="calib-lost" data-testid="calibration-failed" role="status">{$t(failed === 'moved' ? 'video.calibMoved' : 'video.calibFailed')}</span>{/if}
        {#if overlayTooSmall}<span class="calib-lost" data-testid="overlay-too-small" role="status">{$t('video.calibOverlayTooSmall')}</span>{/if}
        {#if tracing}
            <span class="calib-step" data-testid="calibration-overlay-step">▭ {tracing.length + 1}/2</span>
            <button class="calib-btn" data-testid="calibration-cancel" onmousedown={(e) => e.preventDefault()} onclick={cancelCapture}>✕</button>
        {:else if capture}
            <span class="calib-step" data-testid="calibration-step">
                {waiting && capture.length === 0 ? '⏳ ' : ''}{capture.length + 1}/{TABLE_CORNERS.length + 1} · {capture.length < TABLE_CORNERS.length
                    ? $t('video.calibCorner', { point: TABLE_CORNERS[capture.length] })
                    : $t('video.calibChecker')}
            </span>
            <button class="calib-btn" data-testid="calibration-undo" disabled={capture.length === 0} onmousedown={(e) => e.preventDefault()} onclick={() => (capture = capture?.slice(0, -1) ?? null)}>
                ↶
            </button>
            <button class="calib-btn" data-testid="calibration-cancel" onmousedown={(e) => e.preventDefault()} onclick={cancelCapture}>✕</button>
        {:else}
            {#if viewLost && active}
                <span class="calib-lost" data-testid="calibration-lost" role="status">{$t('video.viewLost')}</span>
            {/if}
            {#if set.items.length > 0}
                <select class="calib-select" data-testid="calibration-select" aria-label={$t('video.calibration')} value={set.active} onchange={(e) => select(e.currentTarget.value)}>
                    {#each set.items as c (c.name)}<option value={c.name}>{c.name}</option>{/each}
                </select>
                {#if active}
                    <input class="calib-name" data-testid="calibration-name" aria-label={$t('video.calibName')} value={active.name} onchange={(e) => rename(e.currentTarget.value)} />
                    <button
                        class="calib-btn"
                        data-testid="calibration-ghosts"
                        aria-pressed={ghosts}
                        title={$t('video.calibGhosts')}
                        onmousedown={(e) => e.preventDefault()}
                        onclick={() => (ghosts = !ghosts)}
                    >
                        ◌
                    </button>
                    {#if import.meta.env.DEV}
                        <button
                            class="calib-btn"
                            data-testid="calibration-overlay"
                            aria-pressed={!!active.overlay}
                            title={$t('video.calibOverlay')}
                            aria-label={$t('video.calibOverlay')}
                            onmousedown={(e) => e.preventDefault()}
                            onclick={startTracing}
                        >
                            ▭
                        </button>
                        {#if active.overlay}
                            <button class="calib-btn" data-testid="calibration-overlay-clear" title={$t('video.calibOverlayClear')} onmousedown={(e) => e.preventDefault()} onclick={clearOverlay}>
                                ▭✕
                            </button>
                        {/if}
                    {/if}
                    <button class="calib-btn" data-testid="calibration-delete" title={$t('video.calibDelete')} onmousedown={(e) => e.preventDefault()} onclick={remove}>🗑</button>
                {/if}
            {/if}
            <button
                class="calib-btn"
                data-testid="calibration-start"
                class:alert={viewLost && !!active}
                title={$t('video.calibrate')}
                aria-label={$t('video.calibrate')}
                onmousedown={(e) => e.preventDefault()}
                onclick={startCapture}
            >
                ⌖
            </button>
        {/if}
    </div>
</div>

<style>
    .calib {
        position: absolute;
        inset: 0;
        pointer-events: none;
    }
    .calib-box {
        position: absolute;
        inset: 0;
    }
    .calib-box.turned {
        inset: auto;
        top: 50%;
        left: 50%;
        width: 100%;
        height: 100%;
        transform: translate(-50%, -50%) rotate(var(--turn));
    }
    /* The picture's own box, sized as VideoPane sizes the media it covers. */
    .calib-box.sideways {
        width: var(--pane-height);
        height: var(--pane-width);
    }
    .calib-picture {
        position: absolute;
    }
    .calib-picture svg {
        overflow: visible;
    }
    .ghost {
        fill: rgb(255 255 255 / 0.12);
        stroke: rgb(255 214 10 / 0.9);
        stroke-width: 1.25;
    }
    .ghost.far {
        fill: rgb(0 0 0 / 0.35);
        stroke: rgb(255 140 0 / 0.9);
    }
    .overlay-zone {
        fill: none;
        stroke: rgb(80 200 255 / 0.9);
        stroke-width: 1.5;
        stroke-dasharray: 4 3;
    }
    .dot {
        fill: rgb(255 214 10 / 0.9);
        stroke: black;
    }
    .calib-capture {
        position: absolute;
        inset: 0;
        pointer-events: auto;
        cursor: crosshair;
        touch-action: none;
    }
    .calib-capture.waiting {
        cursor: progress;
    }
    .loupe {
        position: absolute;
        top: 36px;
        left: 8px;
        width: 120px;
        height: 120px;
        border: 2px solid white;
        border-radius: 50%;
        overflow: hidden;
        background: black;
    }
    .loupe.right {
        left: auto;
        right: 8px;
    }
    .loupe canvas {
        width: 100%;
        height: 100%;
    }
    .cross::before,
    .cross::after {
        content: '';
        position: absolute;
        background: rgb(255 214 10);
    }
    .cross::before {
        left: 50%;
        top: 0;
        bottom: 0;
        width: 1px;
    }
    .cross::after {
        top: 50%;
        left: 0;
        right: 0;
        height: 1px;
    }
    .calib-bar {
        position: absolute;
        top: 6px;
        right: 6px;
        display: flex;
        gap: 4px;
        align-items: center;
        pointer-events: auto;
    }
    .calib-bar.r180 {
        top: auto;
        bottom: 6px;
    }
    .calib-bar.r270 {
        right: auto;
        left: 60px;
    }
    .calib-btn,
    .calib-select,
    .calib-name {
        font-size: var(--font-size-small);
        padding: 1px 6px;
        border-radius: 3px;
        border: 0;
        background: rgb(0 0 0 / 0.6);
        color: white;
    }
    /* Without this WebKitGTK draws the control on its own light ground, under white text. */
    .calib-select {
        appearance: none;
    }
    .calib-name {
        width: 7em;
    }
    .calib-btn[aria-pressed='false'] {
        opacity: 0.5;
    }
    .calib-btn.alert {
        background: rgb(200 60 0 / 0.9);
    }
    .calib-step,
    .calib-lost {
        font-size: var(--font-size-small);
        padding: 1px 6px;
        border-radius: 3px;
        background: rgb(0 0 0 / 0.6);
        color: white;
    }
    .calib-lost {
        background: rgb(200 60 0 / 0.9);
    }
</style>
