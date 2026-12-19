<script>
    // Ce que l'assistant lit du jet saisi, à côté de son interrupteur : ce qui lui manque, le coup vu
    // et son état, ou pourquoi il n'en propose pas. Cliquer le coup le choisit.
    import { t } from '../i18n';
    import { ASSIST_MARK } from '../services/transcriptionAssist.js';

    /**
     * @type {{
     *   video: boolean,
     *   calibrated: boolean,
     *   reading: import('../services/moveAssistant.js').MoveReading | null,
     *   ranked: { gen: number, move: any }[],
     *   oncalibrate: () => void,
     *   onpick: (row: number) => void
     * }}
     */
    let { video, calibrated, reading, ranked, oncalibrate, onpick } = $props();

    let verdict = $derived(reading?.verdict ?? null);
    let row = $derived(verdict ? ranked.findIndex((r) => r.gen === verdict.index) : -1);
    let why = $derived(verdict?.reason ? $t('transcription.assist.move.why.' + verdict.reason) : '');
</script>

{#if !video}
    <span class="assist-status" data-testid="assist-status" data-state="video">{$t('transcription.assist.move.needVideo')}</span>
{:else if !calibrated}
    <button type="button" class="assist-status" onclick={oncalibrate} title={$t('transcription.assist.move.calibrateTooltip')} data-testid="assist-status" data-state="calibrate"
        >{$t('transcription.assist.move.calibrate')}</button
    >
{:else if reading?.problem === 'color' || reading?.problem === 'orientation'}
    <button type="button" class="assist-status" onclick={oncalibrate} title={$t('transcription.assist.move.calibrateTooltip')} data-testid="assist-status" data-state={reading.problem}
        >{$t('transcription.assist.move.problem.' + reading.problem)}</button
    >
{:else if reading?.problem}
    <span class="assist-status" data-testid="assist-status" data-state={reading.problem}>{$t('transcription.assist.move.problem.' + reading.problem)}</span>
{:else if verdict && row >= 0}
    <button
        type="button"
        class="assist-status"
        onclick={() => onpick(row)}
        title={[why, $t('transcription.assist.move.pickTooltip')].filter(Boolean).join(' · ')}
        data-testid="assist-status"
        data-state={verdict.state}>{ASSIST_MARK[verdict.state]} {ranked[row].move.move}</button
    >
{:else if reading?.reading}
    <span class="assist-status" data-testid="assist-status" data-state="reading">{$t('transcription.assist.move.reading')}</span>
{:else if verdict}
    <span class="assist-status" title={why} data-testid="assist-status" data-state="check">{ASSIST_MARK.check} {$t('transcription.assist.move.toCheck')}</span>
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
