<script>
    // Où en est l'assistant sur la vidéo : les deux passes en pourcentage, le calcul, ou ce qui l'arrête
    // et ce que l'utilisateur peut y faire. Rien tant qu'il n'a rien en route.
    import { t } from '../i18n';

    /** @type {{ progress: import('../stores/transcriptionStore.js').AssistProgress | null, oncalibrate: () => void, onresume: () => void }} */
    let { progress, oncalibrate, onresume } = $props();

    let pct = $derived(progress?.total ? Math.min(100, Math.floor(((progress.done ?? 0) * 100) / progress.total)) : 0);
</script>

{#if progress?.problem === 'color'}
    <button type="button" class="assist-progress" onclick={oncalibrate} data-testid="assist-progress" data-state="color">{$t('transcription.assist.move.problem.color')}</button>
{:else if progress?.problem === 'video'}
    <span class="assist-progress" title={$t('transcription.assist.progress.videoFailed')} data-testid="assist-progress" data-state="video">{$t('transcription.assist.progress.videoFailed')}</span>
    <button type="button" class="assist-progress" onclick={onresume} data-testid="assist-resume">{$t('transcription.assist.progress.resume')}</button>
{:else if progress?.problem === 'noRepere'}
    <span class="assist-progress" title={$t('transcription.assist.progress.noRepereTooltip')} data-testid="assist-progress" data-state="noRepere">{$t('transcription.assist.progress.noRepere')}</span>
{:else if progress?.problem}
    <span class="assist-progress" data-testid="assist-progress" data-state="failed">{$t('transcription.assist.decodingFailed')}</span>
{:else if progress}
    <span class="assist-progress" role="status" data-testid="assist-progress" data-state={progress.stage}>
        {#if progress.stage === 'dice'}
            {$t('transcription.assist.progress.dice', { pct })}
        {:else if progress.stage === 'rests'}
            {$t('transcription.assist.progress.rests', { pct })}
        {:else if progress.stage === 'events'}
            {$t('transcription.assist.progress.events')}
        {:else if progress.stage === 'decoding'}
            {#if progress.phase === 'landing'}
                {$t('transcription.assist.progress.landing')}
            {:else if progress.phase === 'unanswered'}
                {$t('transcription.assist.progress.unanswered')}
            {:else}
                {$t('transcription.assist.progress.decoding')}
            {/if}
        {:else}
            {$t('transcription.assist.progress.prepare')}
        {/if}
    </span>
{/if}

<style>
    .assist-progress {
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

    button.assist-progress {
        cursor: pointer;
        text-decoration: underline;
    }
</style>
