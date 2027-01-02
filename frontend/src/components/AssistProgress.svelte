<script>
    // Où en est l'assistant sur la vidéo, en une ligne : étape, avancement global, temps restant et ce
    // qu'il a écrit ; ou ce qui l'arrête et ce que l'utilisateur peut y faire. Cliquer la ligne ouvre la
    // frise des étapes. Pause, Reprendre et Arrêter la suivent. Rien tant qu'il n'a rien en route.
    import { t } from '../i18n';
    import { STEPS, formatRemaining, formatMinutes } from '../services/assistAvancement.js';
    import { ASSIST_MARK } from '../services/transcriptionAssist.js';

    /**
     * @type {{
     *   progress: import('../stores/transcriptionStore.js').AssistProgress | null,
     *   view: import('../services/assistAvancement.js').AvancementView | null,
     *   counts?: { proposals: number, doubtful: number },
     *   compact?: boolean,
     *   oncalibrate?: () => void,
     *   onresume?: () => void,
     *   onpause?: () => void,
     *   onplay?: () => void,
     *   onstop?: () => void
     * }}
     */
    let { progress, view, counts = undefined, compact = false, oncalibrate = () => {}, onresume = () => {}, onpause = undefined, onplay = undefined, onstop = undefined } = $props();

    let open = $state(false);
    let remaining = $derived(
        progress?.stage === 'read' ? $t('transcription.assist.progress.awaiting') : view?.remainingMs != null ? formatRemaining(view.remainingMs) : $t('transcription.assist.progress.estimating')
    );
</script>

{#snippet commands()}
    {#if view && !view.done && !progress?.problem}
        {#if view.paused}
            {#if onplay}<button
                    type="button"
                    class="assist-cmd"
                    onclick={onplay}
                    title={$t('transcription.assist.progress.play')}
                    aria-label={$t('transcription.assist.progress.play')}
                    data-testid="assist-play"
                >
                    ▶
                </button>{/if}
        {:else if onpause}
            <button
                type="button"
                class="assist-cmd"
                onclick={onpause}
                title={$t('transcription.assist.progress.pause')}
                aria-label={$t('transcription.assist.progress.pause')}
                data-testid="assist-pause"
            >
                ⏸
            </button>
        {/if}
        {#if onstop}<button
                type="button"
                class="assist-cmd"
                onclick={onstop}
                title={$t('transcription.assist.progress.stop')}
                aria-label={$t('transcription.assist.progress.stop')}
                data-testid="assist-stop"
            >
                ⏹
            </button>{/if}
    {/if}
{/snippet}

{#snippet written()}
    {#if counts && counts.proposals > 0}
        <span class="assist-counts" title={$t('transcription.assist.progress.countsTooltip')} data-testid="assist-counts">
            {ASSIST_MARK.sure}
            {counts.proposals}
            {ASSIST_MARK.check}
            {counts.doubtful}
        </span>
    {/if}
{/snippet}

{#if progress?.problem === 'color'}
    <button type="button" class="assist-progress" onclick={oncalibrate} data-testid="assist-progress" data-state="color">{$t('transcription.assist.move.problem.color')}</button>
{:else if progress?.problem === 'noRepere'}
    <span class="assist-progress" title={$t('transcription.assist.progress.noRepereTooltip')} data-testid="assist-progress" data-state="noRepere">{$t('transcription.assist.progress.noRepere')}</span>
{:else if progress?.problem}
    {@const label = $t(
        progress.problem === 'video'
            ? 'transcription.assist.progress.videoFailed'
            : progress.problem === 'outside'
              ? 'transcription.assist.progress.outsideVideo'
              : progress.problem === 'mux'
                ? 'transcription.assist.progress.videoMux'
                : progress.problem === 'muxRepairing'
                  ? 'transcription.assist.progress.videoMuxRepairing'
                  : 'transcription.assist.decodingFailed'
    )}
    <span class="assist-progress" title={label} data-testid="assist-progress" data-state={progress.problem}>{label}</span>
    <!-- The repaired copy becomes the draft's video, and the reading starts again on it by itself. -->
    {#if progress.stage !== 'decoding' && progress.problem !== 'muxRepairing'}
        <button type="button" class="assist-progress" onclick={onresume} data-testid="assist-resume">{$t('transcription.assist.progress.resume')}</button>
    {/if}
{:else if progress && view}
    <span class="assist-bar">
        <button
            type="button"
            class="assist-progress"
            onclick={() => (open = !open)}
            aria-expanded={open}
            title={$t('transcription.assist.progress.stepsTooltip')}
            data-testid="assist-progress"
            data-state={progress.stage}
            data-paused={view.paused ? 'true' : undefined}
        >
            {#if view.done}
                {$t('transcription.assist.progress.done')}
            {:else if progress.stage === 'decoding' && progress.phase === 'unanswered'}
                {$t('transcription.assist.progress.unanswered')}
            {:else}
                <span class="assist-meter" style="--pct: {view.pct}%" aria-hidden="true"></span>
                {view.step + 1}/{STEPS.length} · {view.pct} %{#if view.paused}
                    · {$t('transcription.assist.progress.paused')}{:else}
                    · {remaining}{/if}
            {/if}
        </button>
        {#if !compact}{@render written()}{/if}
        {@render commands()}
        {#if open}
            <span class="assist-steps" role="list" data-testid="assist-steps">
                {#each view.steps as step (step.id)}
                    <span role="listitem" class="assist-step" data-state={step.state} title={$t('transcription.assist.progress.stepTooltip.' + step.id)}>
                        {step.state === 'done' ? '✓' : step.state === 'current' ? `${step.pct} %` : '·'}
                        {$t('transcription.assist.progress.step.' + step.id)}
                    </span>
                {/each}
                {#if view.durationMs > 0}
                    <span class="assist-step" title={$t('transcription.assist.progress.readTooltip')} data-testid="assist-read">{formatMinutes(view.readMs)} / {formatMinutes(view.durationMs)}</span>
                {/if}
            </span>
        {/if}
    </span>
{/if}

<style>
    .assist-bar {
        position: relative;
        display: inline-flex;
        align-items: center;
        gap: var(--space-1);
    }

    .assist-progress,
    .assist-cmd {
        align-self: center;
        max-width: 18em;
        overflow: hidden;
        white-space: nowrap;
        text-overflow: ellipsis;
        padding: 0 var(--space-1);
        border: none;
        background: none;
        font-family: inherit;
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }

    button.assist-progress,
    .assist-cmd {
        cursor: pointer;
    }

    button.assist-progress[data-state='color'],
    button[data-testid='assist-resume'] {
        text-decoration: underline;
    }

    .assist-meter {
        display: inline-block;
        width: 3em;
        height: 0.4em;
        margin-right: var(--space-1);
        vertical-align: middle;
        border-radius: 2px;
        background: linear-gradient(to right, var(--color-primary) var(--pct), var(--color-border) var(--pct));
    }

    .assist-counts {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        white-space: nowrap;
    }

    .assist-steps {
        position: absolute;
        top: 100%;
        left: 0;
        z-index: 20;
        display: flex;
        gap: var(--space-2);
        padding: var(--space-1) var(--space-2);
        border: 1px solid var(--color-border);
        border-radius: 4px;
        background: var(--color-surface);
        font-size: var(--font-size-small);
        white-space: nowrap;
    }

    .assist-step[data-state='todo'] {
        color: var(--color-text-muted);
    }

    .assist-step[data-state='current'] {
        font-weight: 600;
    }
</style>
