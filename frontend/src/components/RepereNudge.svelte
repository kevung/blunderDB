<script>
    // The Repère of the decision under the Cursor, moved by a step either way or set to the
    // video's instant: the same gestures as `,`, `.` and `v`.
    import { t } from '../i18n';
    import { fmtClockTenths } from '../utils/decisionTime.js';
    import { REPERE_STEP_MS } from '../services/transcriptionTheatre.js';

    /** @type {{ at: number | null, onShift: (deltaMs: number) => void, onStamp: () => void, dark?: boolean }} */
    let { at, onShift, onStamp, dark = false } = $props();

    /** @param {MouseEvent} event */
    const keepFocus = (event) => event.preventDefault();
</script>

<div class="repere" class:dark role="group" data-testid="repere-nudge" aria-label={$t('transcription.repere.label')}>
    <button
        type="button"
        data-testid="repere-earlier"
        disabled={at === null}
        onmousedown={keepFocus}
        onclick={() => onShift(-REPERE_STEP_MS)}
        title={$t('transcription.repere.earlier')}
        aria-label={$t('transcription.repere.earlier')}
    >
        ◀
    </button>
    <span class="at" data-testid="repere-at">{at === null ? '–' : fmtClockTenths(at)}</span>
    <button
        type="button"
        data-testid="repere-later"
        disabled={at === null}
        onmousedown={keepFocus}
        onclick={() => onShift(REPERE_STEP_MS)}
        title={$t('transcription.repere.later')}
        aria-label={$t('transcription.repere.later')}
    >
        ▶
    </button>
    <button type="button" data-testid="repere-stamp" onmousedown={keepFocus} onclick={onStamp} title={$t('transcription.repere.stamp')} aria-label={$t('transcription.repere.stamp')}>⌖</button>
</div>

<style>
    .repere {
        display: flex;
        align-items: center;
        gap: var(--space-1);
    }
    button {
        padding: 0 var(--space-1);
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
        background: var(--color-surface);
        color: var(--color-text);
        cursor: pointer;
    }
    button:disabled {
        color: var(--color-text-muted);
        cursor: default;
    }
    .at {
        min-width: 4.5em;
        text-align: center;
        font-variant-numeric: tabular-nums;
    }
    .dark button {
        border-color: rgb(255 255 255 / 0.35);
        background: rgb(0 0 0 / 0.75);
        color: white;
    }
    .dark .at {
        color: white;
    }
</style>
