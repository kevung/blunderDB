<script>
    // The Repère of the decision under the Cursor, moved by a step either way or set to the
    // video's instant, or held while the video is searched: the same gestures as `,`, `.`, `v`
    // and `c`.
    import { t } from '../i18n';
    import { fmtClockTenths } from '../utils/decisionTime.js';
    import { REPERE_STEP_MS } from '../services/transcriptionTheatre.js';

    /** @type {{ at: number | null, held?: boolean, onShift: (deltaMs: number) => void, onStamp: () => void, onHold: () => void, dark?: boolean }} */
    let { at, held = false, onShift, onStamp, onHold, dark = false } = $props();

    /** @param {MouseEvent} event */
    const keepFocus = (event) => event.preventDefault();
</script>

<div class="repere" class:dark class:held role="group" data-testid="repere-nudge" aria-label={$t('transcription.repere.label')}>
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
    <button
        type="button"
        class="hold"
        data-testid="repere-hold"
        aria-pressed={held}
        onmousedown={keepFocus}
        onclick={onHold}
        title={$t(held ? 'transcription.repere.release' : 'transcription.repere.hold')}
        aria-label={$t('transcription.repere.hold')}
    >
        <svg viewBox="0 0 24 24" width="1em" height="1em" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M9 4h6l-1 7 4 3v2H6v-2l4-3zM12 16v5" />
        </svg>
    </button>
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
    .hold {
        display: flex;
        align-items: center;
        align-self: stretch;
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
    /* After the theatre's rules: a held decision shows on both grounds. */
    .held .at {
        font-weight: 700;
    }
    .repere .hold[aria-pressed='true'] {
        border-color: var(--color-primary);
        background: var(--color-primary);
        color: var(--color-on-primary);
    }
</style>
