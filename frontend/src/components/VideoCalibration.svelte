<script>
    // Calibration of the board in the picture: the eight corners of the two tables, walking round
    // the board in the bottom player's numbering, then a checker of player 1; a loupe to place them,
    // ghost checkers drawn from the resulting homographies to judge the fit, calibrations named and kept
    // per draft. A corner the camera cut is clicked beyond the picture's edge, which is drawn back
    // meanwhile. A diagram shows the corner expected; the clicks are numbered and joined on the picture,
    // and a refused set of corners stays to be taken back. In the theatre the mini board shows all that in
    // the diagram's stead. The checker's colour is read at once, to be judged with the ghosts. It lays
    // itself over the <video> element it is given; it reads no pixel except to magnify the picture
    // under the pointer. `viewLost` is the vision core's verdict.
    import { onMount, untrack } from 'svelte';
    import { t } from '../i18n';
    import { TABLE_CORNERS, bandAt, invertHomography } from '../vision/geometry/index.js';
    import CalibrationSchema from './CalibrationSchema.svelte';
    import { SCHEMA, clickedHomeOnRight, placeSchema, schemaScale } from '../services/calibrationSchema.js';
    import { closeOnEscape } from '../services/escapeService.js';
    import { readCheckerColor } from '../services/checkerColor.js';
    import { calibrationGuideStore, theatreStore } from '../services/transcriptionTheatre.js';
    import { logger } from '../utils/logger.js';
    import { boardOrientationStore } from '../stores/boardOrientationStore.js';
    import {
        loadCalibrations,
        saveCalibrations,
        freeName,
        pictureRect,
        pointerOnPicture,
        loupeSource,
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
     *   player?: string,
     *   viewLost?: boolean,
     *   onseek?: (ms: number) => void,
     *   oncapture?: (on: boolean) => void,
     *   oncalibration?: (c: (import('../services/videoCalibration.js').Calibration & { imageToModel: number[] }) | null) => void
     * }}
     */
    let { calibrationKey, video, rotation = 0, player = '', viewLost = false, onseek = undefined, oncapture = undefined, oncalibration = undefined } = $props();

    const FAILURES = { corners: 'video.calibFailed', checker: 'video.calibNoChecker', moved: 'video.calibMoved' };
    const LOUPE = 120;
    /** The loupe's field, in layout pixels of the picture as shown: five times magnified. */
    const LOUPE_FIELD = 24;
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
    /** That instant as the video gives it, to come back to the same frame. */
    let captureAt = 0;
    /** @type {[number, number][] | null} the corners of the overlay being traced, null when not tracing */
    let tracing = $state(null);
    const capturing = $derived(capture !== null || tracing !== null);
    // The player clears the picture of its own controls meanwhile, however the capture ends.
    $effect(() => {
        if (!capturing) return;
        untrack(() => oncapture?.(true));
        return () => oncapture?.(false);
    });
    /** Where the video stands, in ms: its frame is chosen here until the first corner. */
    let clock = $state({ at: 0, end: 0 });
    const choosing = $derived.by(() => capture?.length === 0);
    let failed = $state(/** @type {'' | 'corners' | 'checker' | 'moved'} */ (''));
    /** The picture of the instant asked for is not on screen yet: no click is taken on the one before. */
    let waiting = $state(false);
    let overlayTooSmall = $state(false);
    let ghosts = $state(false);
    /** Ghosts shown to judge a calibration just made: they leave when the video plays. */
    let judging = $state(false);
    /**
     * Which way the diagram is drawn until the corners tell: as the boards on screen, which the user
     * turns to match the video, unless turned here. Turning the boards again takes over.
     */
    let homeRight = $derived($boardOrientationStore === 'right');
    /** @type {{ x: number, y: number } | null} */
    let schemaAt = $state(null);
    /** @type {HTMLDivElement | null} */
    let box = $state(null);
    /** @type {HTMLDivElement | null} */
    let root = $state(null);
    /** @type {HTMLDivElement | null} */
    let toolbar = $state(null);
    /** @type {HTMLCanvasElement | null} */
    let canvas = $state(null);
    let size = $state({ w: 0, h: 0 });
    /** @type {{ x: number, y: number, fx: number, fy: number, k: number } | null} */
    let pointer = $state(null);
    /** Device pixels per layout pixel of the loupe, so that it is drawn as sharp as the screen allows. */
    const density = $derived.by(() => {
        const p = /** @type {{ k: number } | null} */ (pointer);
        return Math.max(1, Math.round((p?.k ?? 1) * (globalThis.devicePixelRatio || 1) * 4) / 4);
    });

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
        ghosts = false;
        judging = false;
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
        const ro = new ResizeObserver(() => {
            const { w, h } = size;
            measure();
            // The mouse has not moved, but what it pointed at has.
            if (size.w !== w || size.h !== h) pointer = null;
        });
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
        homeRight = $boardOrientationStore === 'right';
        failed = '';
        overlayTooSmall = false;
        pointer = null;
        schemaAt = null;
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

    /** @param {number} ms */
    function seekTo(ms) {
        if (onseek) onseek(ms);
        else if (video) video.currentTime = ms / 1000;
    }
    /** @param {number} ms */
    function choose(ms) {
        clock.at = Math.min(clock.end, Math.max(0, ms));
        seekTo(clock.at);
    }
    $effect(() => {
        if (!choosing || !video?.addEventListener) return;
        const media = video;
        // While a seek is on its way the slider keeps the instant asked for.
        const look = () => {
            if (!media.seeking) clock = { at: media.currentTime * 1000, end: Number.isFinite(media.duration) ? media.duration * 1000 : 0 };
        };
        look();
        const events = ['timeupdate', 'seeked', 'durationchange'];
        for (const e of events) media.addEventListener(e, look);
        return () => events.forEach((e) => media.removeEventListener(e, look));
    });

    function undo() {
        capture = capture?.slice(0, -1) ?? null;
        failed = '';
    }

    $effect(() => {
        if (!judging || !video?.addEventListener) return;
        const media = video;
        const leave = () => {
            ghosts = false;
            judging = false;
        };
        media.addEventListener('play', leave);
        return () => media.removeEventListener('play', leave);
    });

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
        return pointerOnPicture(e.clientX, e.clientY, box.getBoundingClientRect(), box.offsetWidth, box.offsetHeight, rotation, video?.videoWidth ?? 0, video?.videoHeight ?? 0, scale, margin);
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
        // The instant asked for is not yet that of the picture on screen; refused corners are taken back first.
        if (video?.seeking || refused) return;
        failed = '';
        overlayTooSmall = false;
        const at = /** @type {[number, number]} */ ([p.fx, p.fy]);
        const now = Math.round((video?.currentTime ?? 0) * 1000);
        if (capture.length === 0) {
            captureMs = now;
            captureAt = video?.currentTime ?? 0;
            video?.pause();
        } else if (Math.abs(now - captureMs) >= SAME_FRAME_MS) {
            // The corners placed belong to their frame: it is that frame which comes back.
            failed = 'moved';
            video?.pause();
            seekTo(captureAt * 1000);
            return;
        }
        if (capture.length < TABLE_CORNERS.length) {
            capture = [...capture, at];
            if (capture.length === TABLE_CORNERS.length && !calibrateTables(capture)) failed = 'corners';
            return;
        }
        const board = calibrateTables(capture);
        // A corner may be guessed beyond the picture; a checker is read in it.
        const visible = Math.min(...at) >= 0 && Math.max(...at) <= 1;
        if (!board || !visible || bandAt(capture, at) === null) {
            failed = 'checker';
            return;
        }
        const name = freeName(set.items, $t('video.calibDefaultName'));
        const player1 = { at, ms: captureMs };
        capture = null;
        pointer = null;
        commit({ items: [...set.items, { name, ...board, player1 }], active: name });
        ghosts = true;
        judging = true;
    }

    // Read whenever the ghosts are up: both are what a calibration is judged on.
    /** What the colour was read from: a renamed calibration keeps it. */
    const asked = $derived(ghosts && !capture && active?.corners && active.player1 ? JSON.stringify([active.corners, active.player1]) : null);
    let color = $state(/** @type {{ of: string, seen: 'light' | 'dark' | 'failed' | null } | null} */ (null));
    $effect(() => {
        const of = asked;
        const src = video?.currentSrc;
        if (!of || !src || untrack(() => color?.of === of && color.seen !== 'failed')) return;
        const [corners, player1] = JSON.parse(of);
        const control = new AbortController();
        readCheckerColor({ src, corners, player1, signal: control.signal }).then(
            (seen) => {
                if (!control.signal.aborted) color = { of, seen };
            },
            (error) => {
                if (control.signal.aborted) return;
                logger.error('reading the colour of the calibration checker:', error);
                color = { of, seen: 'failed' };
            }
        );
        return () => control.abort();
    });
    const judged = $derived(asked !== null && color?.of === asked ? color : null);

    // The loupe shows the picture as the screen shows it, so it is turned with the video.
    function drawLoupe() {
        const ctx = canvas?.getContext?.('2d');
        const p = /** @type {{ fx: number, fy: number } | null} */ (pointer);
        const src = p && video ? loupeSource(p.fx, p.fy, pic, video.videoWidth, video.videoHeight, LOUPE_FIELD) : null;
        if (!ctx || !canvas || !video || !src) return;
        const n = canvas.width;
        ctx.save();
        ctx.clearRect(0, 0, n, n);
        ctx.translate(n / 2, n / 2);
        ctx.rotate((rotation * Math.PI) / 180);
        try {
            ctx.drawImage(video, src.sx, src.sy, src.sw, src.sh, -n / 2, -n / 2, n, n);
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
    const LOUPE_BOX = LOUPE + 4;

    /** The eight corners placed cannot be a board. */
    const refused = $derived(failed === 'corners');
    // The pane, as the screen shows it: the box is turned with the video.
    const pane = $derived(sideways ? { w: size.h, h: size.w } : size);
    const known = $derived(capture ? clickedHomeOnRight(capture, pic, rotation) : null);
    const schemaSize = $derived.by(() => {
        const k = schemaScale(pane.w, pane.h);
        return { k, w: SCHEMA.w * k + 2, h: SCHEMA.h * k + 2 };
    });
    const loupeRect = $derived.by(() => (pointer ? { x: loupeLeft ? 8 : pane.w - 8 - LOUPE_BOX, y: 36, w: LOUPE_BOX, h: LOUPE_BOX } : null));
    const homeShown = $derived(known ?? homeRight);

    // In the theatre the clicks are shown on its mini board, laid out in a layer of its own: it is told
    // where things are in the window.
    const guiding = $derived(capture !== null && $theatreStore);
    $effect(() => {
        if (guiding) return () => calibrationGuideStore.set(null);
    });
    $effect(() => {
        if (!guiding || !capture || !root) return;
        const guide = { done: capture.length, homeRight: homeShown, refused };
        void pane; // measured again whenever the pane changes size
        const r = root.getBoundingClientRect();
        const k = r.width / (root.offsetWidth || r.width) || 1;
        const b = toolbar?.getBoundingClientRect();
        calibrationGuideStore.set({
            ...guide,
            pane: { x: r.left, y: r.top, w: r.width, h: r.height },
            pointer: pointer && { x: r.left + pointer.x * k, y: r.top + pointer.y * k },
            loupe: loupeRect && { x: r.left + loupeRect.x * k, y: r.top + loupeRect.y * k, w: loupeRect.w * k, h: loupeRect.h * k },
            bar: b ? { x: b.left, y: b.top, w: b.width, h: b.height } : null
        });
    });

    $effect(() => {
        if (!capture) return;
        const at = pointer;
        const loupe = loupeRect;
        const bar = { top: 36, bottom: 36 };
        const place = placeSchema(
            pane,
            schemaSize,
            at ? [at] : [],
            loupe,
            bar,
            untrack(() => schemaAt)
        );
        schemaAt = place;
    });

    // A pane too low to clear it: the picture shows through under the pointer.
    const under = $derived.by(() => {
        const [p, at] = [pointer, schemaAt];
        return !!p && !!at && p.x > at.x && p.x < at.x + schemaSize.w && p.y > at.y && p.y < at.y + schemaSize.h;
    });
    /** The clicks on the picture, each number on the inner side of its corner as the screen shows it: the outer one may be off the pane. */
    const marks = $derived.by(() => {
        const a = (-rotation * Math.PI) / 180;
        const at = (capture ?? []).map((c) => [c[0] * pic.w, c[1] * pic.h]);
        return at.map(([x, y], i) => {
            // On both sides of the bar the numbers step aside, each over its own table.
            const beside = i % 4 === 1 ? at[i - 1] : i % 4 === 2 ? at[i - 1] : null;
            const along = beside ? Math.sign(Math.cos(a) * (x - beside[0]) - Math.sin(-a) * (y - beside[1])) : 0;
            const [dx, dy] = [along * (i % 4 === 1 ? -7 : 7), i < 4 ? -15 : 15];
            return { n: TABLE_CORNERS[i], x, y, tx: x + dx * Math.cos(a) - dy * Math.sin(a), ty: y + dx * Math.sin(a) + dy * Math.cos(a) };
        });
    });
    /** Drawn in the order of the clicks, closed once round. */
    const walk = $derived((marks.length === TABLE_CORNERS.length ? [...marks, marks[0]] : marks).map((m) => `${m.x.toFixed(1)},${m.y.toFixed(1)}`).join(' '));
</script>

<div class="calib" bind:this={root} data-testid="video-calibration" data-state={capturing ? 'capturing' : active ? 'ready' : 'none'}>
    <div class="calib-box" class:turned={rotation !== 0} class:sideways style:--turn="{rotation}deg" bind:this={box}>
        <div class="calib-picture" style:left="{pic.x}px" style:top="{pic.y}px" style:width="{pic.w}px" style:height="{pic.h}px">
            {#if pic.w > 0}
                <svg viewBox="0 0 {pic.w} {pic.h}" width={pic.w} height={pic.h} aria-hidden="true">
                    {#if ghosts && !capture}
                        {#each ghostShapes as g (g.id)}
                            <polygon class="ghost {g.side}" data-testid="calibration-ghost" data-side={g.side} points={g.d} />
                        {/each}
                    {/if}
                    {#if marks.length > 1}
                        <polyline class="walk" class:refused data-testid="calibration-walk" points={walk} />
                    {/if}
                    {#each marks as m (m.n)}
                        <circle class="dot" data-testid="calibration-click" cx={m.x} cy={m.y} r="4" />
                        <text class="mark" data-testid="calibration-number" x={m.tx} y={m.ty} transform="rotate({-rotation} {m.tx} {m.ty})">{m.n}</text>
                    {/each}
                    {#if capturing && pointer}
                        <rect
                            class="loupe-field"
                            data-testid="calibration-loupe-field"
                            x={pointer.fx * pic.w - LOUPE_FIELD / 2}
                            y={pointer.fy * pic.h - LOUPE_FIELD / 2}
                            width={LOUPE_FIELD}
                            height={LOUPE_FIELD}
                        />
                    {/if}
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
            <div class="calib-capture" class:waiting={waiting && !!capture} class:refused data-testid="calibration-capture" onpointermove={onMove} onpointerdown={onClick}></div>
        {/if}
    </div>

    {#if capturing && pointer}
        <div class="loupe" class:right={!loupeLeft} data-testid="calibration-loupe">
            <canvas bind:this={canvas} width={LOUPE * density} height={LOUPE * density}></canvas>
            <span class="cross" aria-hidden="true"></span>
        </div>
    {/if}

    {#if capture && schemaAt && !guiding}
        <div class="schema-place" class:under style:left="{schemaAt.x}px" style:top="{schemaAt.y}px">
            <CalibrationSchema done={capture.length} homeRight={homeShown} {refused} scale={schemaSize.k} />
        </div>
    {/if}

    <!-- The bar keeps to the side of the board where no corner is awaited: the near ones come first. -->
    <div class="calib-bar {capturing ? 'capture' : `r${rotation}`}" class:low={(capture?.length ?? 0) >= 4} bind:this={toolbar} role="toolbar" aria-label={$t('video.calibration')}>
        {#if failed}<span class="calib-lost" data-testid="calibration-failed" role="status">{$t(FAILURES[failed])}</span>{/if}
        {#if overlayTooSmall}<span class="calib-lost" data-testid="overlay-too-small" role="status">{$t('video.calibOverlayTooSmall')}</span>{/if}
        {#if tracing}
            <span class="calib-step" data-testid="calibration-overlay-step">▭ {tracing.length + 1}/2</span>
            <button class="calib-btn" data-testid="calibration-cancel" onmousedown={(e) => e.preventDefault()} onclick={cancelCapture}>✕</button>
        {:else if capture}
            <span class="calib-step" data-testid="calibration-step">
                {#if refused}
                    {$t('video.calibTakeBack')}
                {:else}
                    {waiting ? '⏳ ' : ''}{capture.length + 1}/{TABLE_CORNERS.length + 1} · {capture.length < TABLE_CORNERS.length
                        ? $t('video.calibCorner', { point: TABLE_CORNERS[capture.length] })
                        : player
                          ? $t('video.calibCheckerOf', { player })
                          : $t('video.calibChecker')}
                {/if}
            </span>
            {#if choosing && clock.end > 0}
                <button class="calib-btn" data-testid="calibration-back" onmousedown={(e) => e.preventDefault()} onclick={() => choose(clock.at - 1000)}>−1 s</button>
                <input
                    class="calib-frame"
                    type="range"
                    min="0"
                    max={clock.end}
                    step="any"
                    value={clock.at}
                    data-testid="calibration-frame"
                    title={$t('video.calibFrame')}
                    aria-label={$t('video.calibFrame')}
                    oninput={(e) => choose(Number(e.currentTarget.value))}
                />
                <button class="calib-btn" data-testid="calibration-forward" onmousedown={(e) => e.preventDefault()} onclick={() => choose(clock.at + 1000)}>+1 s</button>
            {/if}
            {#if known === null}
                <button
                    class="calib-btn"
                    data-testid="calibration-flip"
                    title={$t('video.calibFlip')}
                    aria-label={$t('video.calibFlip')}
                    onmousedown={(e) => e.preventDefault()}
                    onclick={() => (homeRight = !homeRight)}
                >
                    ⇄
                </button>
            {/if}
            <button
                class="calib-btn"
                class:alert={refused}
                data-testid="calibration-undo"
                title={$t('video.calibUndo')}
                aria-label={$t('video.calibUndo')}
                disabled={capture.length === 0}
                onmousedown={(e) => e.preventDefault()}
                onclick={undo}
            >
                ↶
            </button>
            <button class="calib-btn" data-testid="calibration-cancel" onmousedown={(e) => e.preventDefault()} onclick={cancelCapture}>✕</button>
        {:else}
            {#if viewLost && active}
                <span class="calib-lost" data-testid="calibration-lost" role="status">{$t('video.viewLost')}</span>
            {/if}
            {#if judged?.seen === 'failed'}
                <span class="calib-lost" data-testid="calibration-color" data-color="failed" role="status">{$t('video.calibColorFailed')}</span>
            {:else if judged?.seen}
                {@const label = $t(judged.seen === 'light' ? 'video.calibLight' : 'video.calibDark')}
                <span class="calib-step color" data-testid="calibration-color" data-color={judged.seen} role="status" title={label}>
                    <span class="disc {judged.seen}" role="img" aria-label={label}></span>{player || $t('transcription.player1')}
                </span>
            {:else if judged}
                <span class="calib-lost" data-testid="calibration-color" data-color="none" role="status">{$t('transcription.assist.move.problem.color')}</span>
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
                        onclick={() => {
                            ghosts = !ghosts;
                            judging = false;
                        }}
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
    .walk {
        fill: none;
        stroke: rgb(255 214 10 / 0.9);
        stroke-width: 1.5;
        paint-order: stroke;
    }
    .walk.refused {
        stroke: rgb(255 80 40);
        stroke-width: 2.5;
    }
    .mark {
        font-size: var(--font-size-base);
        font-weight: 700;
        text-anchor: middle;
        dominant-baseline: central;
        fill: rgb(255 214 10);
        stroke: black;
        stroke-width: 3;
        paint-order: stroke;
    }
    .schema-place {
        position: absolute;
    }
    .schema-place.under {
        opacity: 0.25;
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
    .calib-capture.refused {
        cursor: not-allowed;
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
        display: block;
        width: 100%;
        height: 100%;
    }
    /* What the loupe shows, round the pointer: the two are the same square. */
    .loupe-field {
        fill: none;
        stroke: rgb(255 214 10);
        stroke-width: 1;
        vector-effect: non-scaling-stroke;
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
    /* Only its buttons take the pointer: a corner under the rest of the bar is still clicked. */
    .calib-bar.capture {
        flex-wrap: wrap;
        justify-content: flex-end;
        max-width: calc(100% - 12px);
        pointer-events: none;
    }
    .calib-bar.capture > :is(button, input) {
        pointer-events: auto;
    }
    .calib-bar.low {
        top: auto;
        bottom: 6px;
    }
    .calib-frame {
        width: 140px;
        margin: 0;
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
    .color {
        display: flex;
        align-items: center;
        gap: 5px;
    }
    .disc {
        width: 0.9em;
        height: 0.9em;
        border: 1px solid white;
        border-radius: 50%;
        background: black;
    }
    .disc.light {
        background: white;
    }
    .calib-lost {
        background: rgb(200 60 0 / 0.9);
    }
</style>
