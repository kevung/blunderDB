<script>
    // The theatre of the transcription (services/transcriptionTheatre.js): a bar with the way
    // out, the floating board, and the video, which the dock stretches over the window where it
    // stands. The transcription panel keeps its player and its keys; the player is never moved.
    import { t } from '../i18n';
    import { theatreStore, theatreTargetStore, theatreRotateStore, theatreEndStore, theatreCubeStore, theatreRepereStore, theatreReviewStore, exitTheatre } from '../services/transcriptionTheatre.js';
    import CubeActionRow from './CubeActionRow.svelte';
    import RepereNudge from './RepereNudge.svelte';
    import ReviewStop from './ReviewStop.svelte';
    import TheatreMiniBoard from './TheatreMiniBoard.svelte';
    import { transcriptionModeStore } from '../stores/transcriptionStore.js';
    import TranscriptionModeBadge from './TranscriptionModeBadge.svelte';
    import AssistProgress from './AssistProgress.svelte';
    import { transcriptionAssistProgressStore } from '../stores/transcriptionStore.js';
    import { assistAvancementStore } from '../services/assistAvancement.js';

    /** @type {HTMLDivElement | null} */
    let host = $state(null);

    $effect(() => {
        theatreTargetStore.set(host);
        return () => theatreTargetStore.set(null);
    });

    /** @param {MouseEvent} event */
    const keepFocus = (event) => event.preventDefault();
</script>

{#if $theatreStore}
    <div class="theatre" data-testid="transcription-theatre" role="region" aria-label={$t('theatre.region')}>
        <div class="theatre-video" bind:this={host} hidden></div>
        <TheatreMiniBoard />
        {#if $theatreReviewStore}
            <!-- Over the video, where the eyes are: the play proposed and how far the review is. -->
            <div class="theatre-review" data-testid="theatre-review">
                <ReviewStop {...$theatreReviewStore} dark />
            </div>
        {/if}
        <div class="theatre-bar">
            <span class="theatre-mode"><TranscriptionModeBadge state={$transcriptionModeStore} dark onEnd={$theatreEndStore} /></span>
            {#if $transcriptionAssistProgressStore && !$transcriptionAssistProgressStore.problem}
                <span class="theatre-assist" data-testid="theatre-assist"><AssistProgress progress={$transcriptionAssistProgressStore} view={$assistAvancementStore} compact /></span>
            {/if}
            {#if $theatreRepereStore}
                <RepereNudge
                    at={$theatreRepereStore.at}
                    held={$theatreRepereStore.held}
                    onShift={$theatreRepereStore.onShift}
                    onStamp={$theatreRepereStore.onStamp}
                    onHold={$theatreRepereStore.onHold}
                    dark
                />
            {/if}
            {#if $theatreCubeStore && !$theatreCubeStore.resigning}
                <!-- Only the gestures that answer to something: the panel's row is covered. -->
                <CubeActionRow
                    canAct={$theatreCubeStore.canAct}
                    canAnswer={$theatreCubeStore.canAnswer}
                    canResign={$theatreCubeStore.canResign}
                    onGesture={$theatreCubeStore.onGesture}
                    onResign={$theatreCubeStore.onResign}
                    live
                    dark
                />
            {/if}
            <span class="theatre-hint">{$t('theatre.hint')}</span>
            {#if $theatreRotateStore}
                <button class="theatre-exit" data-testid="video-rotate" onmousedown={keepFocus} onclick={$theatreRotateStore} title={$t('video.rotate')} aria-label={$t('video.rotate')}>⟳</button>
            {/if}
            <button class="theatre-exit" data-testid="theatre-exit" onmousedown={keepFocus} onclick={exitTheatre} title={$t('theatre.exit')} aria-label={$t('theatre.exit')}>
                <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
                    <path d="M9 3v4a2 2 0 0 1-2 2H3M21 9h-4a2 2 0 0 1-2-2V3M3 15h4a2 2 0 0 1 2 2v4M15 21v-4a2 2 0 0 1 2-2h4" />
                </svg>
            </button>
        </div>
    </div>
{/if}

<style>
    /* Over the application, under its menus (1000) and dialogs. The video, stretched by its
       dock just below this layer (899), shows through. */
    .theatre {
        position: fixed;
        inset: 0;
        z-index: 900;
        pointer-events: none;
    }
    /* The indicator leads the bar; the hint and the buttons keep the right. */
    .theatre-mode {
        display: flex;
        min-width: 0;
        margin-right: auto;
    }
    .theatre-assist {
        pointer-events: auto;
    }

    .theatre-review {
        position: absolute;
        top: calc(var(--theatre-bar-height, 32px) + var(--space-2));
        left: 50%;
        transform: translateX(-50%);
        z-index: 3;
        padding: var(--space-1) var(--space-2);
        border-radius: 6px;
        background: rgb(0 0 0 / 0.75);
        pointer-events: auto;
    }

    .theatre-bar {
        position: absolute;
        inset: 0 0 auto 0;
        height: var(--theatre-bar-height, 32px);
        z-index: 3;
        display: flex;
        align-items: center;
        justify-content: flex-end;
        gap: var(--space-2);
        padding: 0 8px;
        background: black;
        pointer-events: auto;
    }
    .theatre-hint {
        color: rgb(255 255 255 / 0.75);
        font-size: var(--font-size-small);
    }
    .theatre-exit {
        display: flex;
        align-items: center;
        justify-content: center;
        width: 26px;
        height: 24px;
        padding: 0;
        border: 1px solid rgb(255 255 255 / 0.35);
        border-radius: 6px;
        background: rgb(0 0 0 / 0.75);
        color: white;
        cursor: pointer;
    }
    .theatre-exit:hover,
    .theatre-exit:focus-visible {
        border-color: white;
    }
</style>
