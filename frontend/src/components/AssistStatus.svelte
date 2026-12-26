<script>
    // Ce que l'assistant lit du jet saisi, à côté de son interrupteur : ce qui lui manque, le coup vu
    // et son état, ou pourquoi il n'en propose pas. Cliquer le coup le choisit. Celui que le
    // moteur tient, et que le jet suivant écrira, est la ligne choisie de la liste.
    import { t } from '../i18n';
    import { READ_STATE, rowOf } from '../services/assistPick.js';
    import { ASSIST_MARK } from '../services/transcriptionAssist.js';

    /**
     * @type {{
     *   video: boolean,
     *   calibrated: boolean,
     *   reading: import('../services/moveAssistant.js').MoveReading | null,
     *   written: string,
     *   ranked: { move: any, steps?: { from: number, to: number }[] }[],
     *   oncalibrate: () => void,
     *   onpick: (row: number) => void
     * }}
     */
    let { video, calibrated, reading, written, ranked, oncalibrate, onpick } = $props();

    let verdict = $derived(reading?.verdict ?? null);
    let row = $derived(written ? ranked.findIndex((r) => r.move.move === written) : rowOf(verdict, ranked));
    let why = $derived(!written && verdict?.reason ? $t('transcription.assist.move.why.' + verdict.reason) : '');
</script>

{#snippet play()}
    <button
        type="button"
        class="assist-status"
        onclick={() => onpick(row)}
        title={[why, $t('transcription.assist.move.pickTooltip')].filter(Boolean).join(' · ')}
        data-testid="assist-status"
        data-state={READ_STATE}
        data-written={written ? 'true' : undefined}
    >
        {ASSIST_MARK[READ_STATE]}
        {ranked[row].move.move}
    </button>
{/snippet}

{#if written && row >= 0}
    {@render play()}
{:else if !video}
    <span class="assist-status" data-testid="assist-status" data-state="video">{$t('transcription.assist.move.needVideo')}</span>
{:else if !calibrated}
    <button type="button" class="assist-status" onclick={oncalibrate} title={$t('transcription.assist.move.calibrateTooltip')} data-testid="assist-status" data-state="calibrate">
        {$t('transcription.assist.move.calibrate')}
    </button>
{:else if reading?.problem === 'color' || reading?.problem === 'orientation'}
    <button type="button" class="assist-status" onclick={oncalibrate} title={$t('transcription.assist.move.calibrateTooltip')} data-testid="assist-status" data-state={reading.problem}>
        {$t('transcription.assist.move.problem.' + reading.problem)}
    </button>
{:else if reading?.problem}
    <span class="assist-status" data-testid="assist-status" data-state={reading.problem}>{$t('transcription.assist.move.problem.' + reading.problem)}</span>
{:else if verdict && row >= 0}
    {@render play()}
{:else if reading?.reading}
    <span class="assist-status" data-testid="assist-status" data-state="reading">{$t('transcription.assist.move.reading')}</span>
{:else if verdict}
    <span class="assist-status" title={why} data-testid="assist-status" data-state={READ_STATE}>{ASSIST_MARK[READ_STATE]} {$t('transcription.assist.move.toCheck')}</span>
{/if}

<style>
    .assist-status {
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

    button.assist-status {
        cursor: pointer;
        color: var(--color-primary);
    }
</style>
