<script>
    // Ce que font Entrée et les chiffres à l'instant (ADR-0092), sur la barre du panneau et
    // sur celle du théâtre : la frappe change de sens selon la place du Cursor.
    import { t } from '../i18n';

    /** @type {{ state: {mode: string, n: number, move: string, rolled: boolean, phase?: string, proposal?: string, shown?: boolean, cube?: number} | null, dark?: boolean, onEnd?: (() => void) | null }} */
    let { state: badge = null, dark = false, onEnd = null } = $props();

    let label = $derived(!badge ? '' : badge.mode === 'edit' ? $t('transcription.mode.edit', { n: badge.n }) : $t('transcription.mode.entry'));
    let enter = $derived(badge?.move ? $t('transcription.modeEnter', { move: badge.move }) : '');
    // The Cursor is on a Proposition: Enter takes it as it stands.
    let proposal = $derived(badge?.proposal ? $t('transcription.assist.modeProposal', { state: $t('transcription.assist.state.' + badge.proposal) }) : '');
    // Le sens des chiffres suit la phase : sans dés à la réponse au videau, le second dé
    // d'un jet commencé, puis le mode.
    let digits = $derived(
        !badge
            ? ''
            : badge.cube
              ? $t('transcription.modeDigits.cube', { value: badge.cube })
              : badge.phase === 'answer'
                ? $t('transcription.modeDigits.answer')
                : badge.phase === 'die1'
                  ? $t('transcription.modeDigits.die1')
                  : badge.mode === 'edit' && !badge.shown
                    ? $t('transcription.modeDigits.edit', { n: badge.n })
                    : badge.rolled
                      ? $t('transcription.modeDigits.entry')
                      : $t('transcription.modeDigits.roll')
    );
</script>

{#snippet text()}
    {label}{#if proposal}<span class="mode-key"> · {proposal}</span>{/if}{#if enter}<span class="mode-key"> · {enter}</span>{/if}<span class="mode-key"> · {digits}</span>
{/snippet}

{#if badge}
    <!-- Rogné à l'étroit, jamais masqué : le mode d'abord, le texte entier au survol. -->
    {#if badge.mode === 'edit' && onEnd}
        <!-- Le clic ne prend pas le focus : les touches restent au panneau. -->
        <button
            type="button"
            class="mode-badge"
            class:dark
            class:shown={badge.shown}
            data-testid="transcription-mode"
            data-mode={badge.mode}
            title={[$t('transcription.modeToEnd'), label, proposal, enter, digits].filter(Boolean).join(' · ')}
            data-proposal={badge.proposal}
            onmousedown={(event) => event.preventDefault()}
            onclick={onEnd}
        >
            {@render text()}
        </button>
    {:else}
        <span
            class="mode-badge"
            class:dark
            class:shown={badge.shown}
            data-testid="transcription-mode"
            data-mode={badge.mode}
            title={[label, proposal, enter, digits].filter(Boolean).join(' · ')}
            data-proposal={badge.proposal}
        >
            {@render text()}
        </span>
    {/if}
{/if}

<style>
    /* Toujours visible : la frappe change de sens avec lui. */
    .mode-badge {
        display: inline-block;
        min-width: 0;
        max-width: 100%;
        overflow: hidden;
        white-space: nowrap;
        text-overflow: ellipsis;
        vertical-align: middle;
        padding: 0 var(--space-1);
        border: 1px solid var(--color-border);
        border-radius: var(--radius-sm, 6px);
        font-size: var(--font-size-small);
        color: var(--color-text);
        background: var(--color-surface-alt);
    }

    button.mode-badge {
        font-family: inherit;
        cursor: pointer;
    }

    /* Comme la cellule du Transcript : pleine pour un coup choisi, en contour pour un coup que
       la vidéo ne fait que montrer. */
    .mode-badge[data-mode='edit'] {
        border-color: var(--color-primary);
        background: var(--color-primary);
        color: var(--color-on-primary);
    }

    .mode-badge[data-mode='edit'].shown {
        background: transparent;
        color: var(--color-primary);
    }

    .mode-key {
        color: var(--color-text-muted);
    }

    .mode-badge[data-mode='edit']:not(.shown) .mode-key {
        color: inherit;
    }

    .mode-badge.dark,
    .mode-badge.dark[data-mode='edit'].shown {
        border-color: rgb(255 255 255 / 0.5);
        color: white;
        background: transparent;
    }

    .mode-badge.dark .mode-key {
        color: rgb(255 255 255 / 0.7);
    }

    .mode-badge.dark[data-mode='edit']:not(.shown) {
        border-color: white;
        background: white;
        color: black;
    }
</style>
