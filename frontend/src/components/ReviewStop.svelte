<script>
    // The review by exception at a glance (services/transcriptionReview.js): where the Cursor
    // stands among the stops, what the decision under it says, and the way on. The same in the
    // panel's strip and over the theatre's video, so the keys read the same in both.
    import { t } from '../i18n';

    /**
     * @type {{
     *   rank: number,
     *   total: number,
     *   pending: number,
     *   marks?: string,
     *   why?: string,
     *   move?: string,
     *   rest?: number,
     *   blocked?: boolean,
     *   onNext: () => void,
     *   onPrev: () => void,
     *   onAcceptRest?: (() => void) | null,
     *   dark?: boolean
     * }}
     */
    let { rank, total, pending, marks = '', why = '', move = '', rest = 0, blocked = false, onNext, onPrev, onAcceptRest = null, dark = false } = $props();

    /** @param {MouseEvent} event */
    const keepFocus = (event) => event.preventDefault();
</script>

<span class="review" class:dark role="group" aria-label={$t('transcription.review.group')} data-testid="review-stop">
    {#if marks || move}
        <span class="review-move" title={why} data-testid="review-move">{marks} {move}</span>
    {/if}
    <button type="button" class="review-btn" onmousedown={keepFocus} onclick={onPrev} title={$t('transcription.review.prev')} aria-label={$t('transcription.review.prev')} data-testid="review-prev">
        ◀
    </button>
    <button type="button" class="review-btn review-count" onmousedown={keepFocus} onclick={onNext} title={$t('transcription.review.next', { n: pending })} data-testid="review-progress">
        {rank > 0 ? rank : '–'} / {total}
    </button>
    <button
        type="button"
        class="review-btn"
        onmousedown={keepFocus}
        onclick={onNext}
        title={$t('transcription.review.next', { n: pending })}
        aria-label={$t('transcription.review.next', { n: pending })}
        data-testid="review-next"
    >
        ▶
    </button>
    {#if !blocked && rest > 0 && onAcceptRest}
        <button type="button" class="review-btn" onmousedown={keepFocus} onclick={onAcceptRest} title={$t('transcription.review.acceptRestTooltip')} data-testid="review-accept-rest">
            {$t('transcription.review.acceptRest', { n: rest })}
        </button>
    {/if}
</span>

<style>
    .review {
        display: inline-flex;
        align-items: center;
        gap: var(--space-1);
        font-variant-numeric: tabular-nums;
    }
    .review-move {
        font-weight: 600;
    }
    .review-btn {
        padding: 0 6px;
        border: 1px solid var(--color-border);
        border-radius: 4px;
        background: transparent;
        color: inherit;
        cursor: pointer;
    }
    .review-count {
        font-weight: 600;
    }
    .dark {
        color: white;
    }
    .dark .review-btn {
        border-color: rgb(255 255 255 / 0.35);
        background: rgb(0 0 0 / 0.75);
    }
    .dark .review-btn:hover,
    .dark .review-btn:focus-visible {
        border-color: white;
    }
</style>
