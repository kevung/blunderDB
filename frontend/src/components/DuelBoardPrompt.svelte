<!--
  DuelBoardPrompt — les confirmations d'un Duel posées sur le plateau (ADR-0072 : le Duel se joue
  au plateau) : Doubler / Annuler après un clic sur le videau, Prendre / Passer quand le Bot
  double, Valider quand le coup est complet. Des boutons posés sur le damier, sans boîte ni
  question écrite : la question est l'infobulle. Rien n'est décidé ici : les gestes partent par
  duelService, et l'Arbitre répond.
-->
<script>
    import { t } from '../i18n';
    import { duelStore, duelBoardStore, duelAnimatingStore, duelPendingStore } from '../stores/duelStore.js';
    import { quizPlayStore } from '../stores/quizPlayStore.js';
    import { humanSide } from '../services/duel.js';
    import { boardPrompt } from '../services/duelBoard.js';
    import { completedPlay } from '../services/quizPlay.js';
    import { decide, confirmDouble, cancelDouble, validateMove, duelBoardContextMenu } from '../services/duelService.js';

    /**
     * `anchor`: the centre of the board's right half, in pixels from the centre of the board's
     * container (Board.svelte measures it from the drawing's own geometry, so it follows the
     * resizing and the orientation).
     * `dice`: the frame of the two dice, same origin, same source.
     * @type {{ anchor?: { dx: number, dy: number }, dice?: { dx: number, dy: number, w: number, h: number } }}
     */
    let { anchor = { dx: 0, dy: 0 }, dice = { dx: 0, dy: 0, w: 0, h: 0 } } = $props();

    let ctx = $derived({
        awaiting: $duelStore?.state && !$duelStore.state.ended ? ($duelStore.state.awaiting ?? null) : null,
        human: humanSide($duelStore?.state),
        animating: $duelAnimatingStore,
        play: $quizPlayStore,
        prompt: $duelBoardStore.prompt
    });
    let prompt = $derived($duelPendingStore ? null : boardPrompt(ctx));
    let complete = $derived(!prompt && !$duelPendingStore && ctx.awaiting?.kind === 'move' && ctx.awaiting.side === ctx.human && !ctx.animating && !!ctx.play && !!completedPlay(ctx.play));
</script>

{#if complete}
    <button
        type="button"
        class="dice-halo"
        style="left: calc(50% + {dice.dx}px); top: calc(50% + {dice.dy}px); width: {dice.w}px; height: {dice.h}px;"
        title={$t('duel.board.validateHint')}
        aria-label={$t('duel.board.validateHint')}
        data-testid="duel-dice-halo"
        onclick={validateMove}
        oncontextmenu={(event) => {
            event.preventDefault();
            duelBoardContextMenu({ kind: 'none' });
        }}
    ></button>
{/if}

{#if prompt}
    {@const question = $t(prompt === 'double' ? 'duel.board.doubleQuestion' : 'duel.awaitAnswer')}
    <div class="duel-board-prompt" style="left: calc(50% + {anchor.dx}px); top: calc(50% + {anchor.dy}px);" role="group" aria-label={question} title={question} data-testid="duel-board-prompt">
        {#if prompt === 'double'}
            <button type="button" class="primary" data-testid="duel-confirm-double" onclick={confirmDouble}>{$t('duel.double')}</button>
            <button type="button" data-testid="duel-cancel-double" onclick={cancelDouble}>{$t('duel.board.cancel')}</button>
        {:else if prompt === 'answer'}
            <button type="button" class="primary" data-testid="duel-take" onclick={() => decide('take')}>{$t('duel.take')}</button>
            <button type="button" data-testid="duel-pass" onclick={() => decide('pass')}>{$t('duel.pass')}</button>
        {/if}
    </div>
{/if}

<style>
    /* A cube decision: two buttons side by side in the middle of the right half, where the dice
       are usually thrown; no box around them, nothing dimmed. */
    .duel-board-prompt {
        position: absolute;
        transform: translate(-50%, -50%);
        display: flex;
        gap: 0.5em;
        z-index: 5;
    }

    /* The finished move: a thin, still outline around both dice on the board's mark ink, with
       the halo ink outside it so it reads over a light board and a dark one; a click validates. */
    .dice-halo {
        position: absolute;
        transform: translate(-50%, -50%);
        box-sizing: border-box;
        padding: 0;
        border: 1px solid var(--board-mark);
        outline: 1px solid var(--board-mark-halo);
        border-radius: 8px;
        background: transparent;
        opacity: 0.6;
        cursor: pointer;
        z-index: 4;
        transition: opacity 0.15s;
    }

    .dice-halo:hover,
    .dice-halo:focus-visible {
        opacity: 1;
    }

    button:not(.dice-halo) {
        cursor: pointer;
        min-width: 5em;
        padding: 0.3em 0.9em;
        border: 1px solid var(--color-border);
        border-radius: 4px;
        background: var(--color-surface);
        color: var(--color-text);
        font-size: var(--font-size-base);
        opacity: 0.92;
    }

    button:not(.dice-halo):hover {
        opacity: 1;
        border-color: var(--color-primary);
    }

    button.primary {
        border-color: var(--color-primary);
        color: var(--color-primary);
        font-weight: 600;
    }
</style>
