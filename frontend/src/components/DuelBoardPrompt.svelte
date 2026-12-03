<!--
  DuelBoardPrompt — les confirmations d'un Duel posées sur le plateau (ADR-0072 : le Duel se joue
  au plateau) : Doubler / Annuler après un clic sur le videau, Prendre / Passer quand le Bot
  double, Valider quand le coup est complet. Rien n'est décidé ici : les gestes partent par
  duelService, et l'Arbitre répond.
-->
<script>
    import { t } from '../i18n';
    import { duelStore, duelBoardStore, duelAnimatingStore } from '../stores/duelStore.js';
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
    let prompt = $derived(boardPrompt(ctx));
    let complete = $derived(!prompt && ctx.awaiting?.kind === 'move' && ctx.awaiting.side === ctx.human && !ctx.animating && !!ctx.play && !!completedPlay(ctx.play));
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
    <div class="duel-board-prompt centred" style="left: calc(50% + {anchor.dx}px); top: calc(50% + {anchor.dy}px);" role="group" aria-label={$t('duel.gestures')} data-testid="duel-board-prompt">
        {#if prompt === 'double'}
            <span class="question">{$t('duel.board.doubleQuestion')}</span>
            <button type="button" class="primary" data-testid="duel-confirm-double" onclick={confirmDouble}>{$t('duel.double')}</button>
            <button type="button" data-testid="duel-cancel-double" onclick={cancelDouble}>{$t('duel.board.cancel')}</button>
        {:else if prompt === 'answer'}
            <span class="question">{$t('duel.awaitAnswer')}</span>
            <button type="button" class="primary" data-testid="duel-take" onclick={() => decide('take')}>{$t('duel.take')}</button>
            <button type="button" data-testid="duel-pass" onclick={() => decide('pass')}>{$t('duel.pass')}</button>
        {/if}
    </div>
{/if}

<style>
    .duel-board-prompt {
        position: absolute;
        display: flex;
        align-items: center;
        gap: 0.5em;
        padding: 0.35em 0.7em;
        border: 1px solid var(--color-border);
        border-radius: 4px;
        background: var(--color-surface);
        color: var(--color-text);
        box-shadow: 0 2px 6px rgba(0, 0, 0, 0.25);
    }

    /* The finished move: a rounded outline around both dice, breathing; a click validates. It is a
       board mark, on the board's halo ink, so it reads over a light board and a dark one alike. */
    .dice-halo {
        position: absolute;
        transform: translate(-50%, -50%);
        box-sizing: border-box;
        padding: 0;
        border: 3px solid var(--board-mark);
        outline: 1.5px solid var(--board-mark-halo);
        border-radius: 12px;
        background: transparent;
        cursor: pointer;
        z-index: 4;
        animation: dice-halo-breath 1.8s ease-in-out infinite;
    }

    @keyframes dice-halo-breath {
        0%,
        100% {
            box-shadow: 0 0 4px 0 var(--board-mark);
            opacity: 0.65;
        }
        50% {
            box-shadow: 0 0 14px 3px var(--board-mark);
            opacity: 1;
        }
    }

    @media (prefers-reduced-motion: reduce) {
        .dice-halo {
            animation: none;
            box-shadow: 0 0 8px 1px var(--board-mark);
        }
    }

    /* A cube decision sits in the middle of the right half, where the dice are usually thrown. */
    .duel-board-prompt.centred {
        transform: translate(-50%, -50%);
        flex-wrap: wrap;
        justify-content: center;
        max-width: 90%;
        gap: 0.6em 0.8em;
        padding: 0.8em 1.2em;
        border: 2px solid var(--color-primary);
        border-radius: 8px;
        box-shadow: var(--shadow-elevated);
        z-index: 5;
    }

    .centred .question {
        flex-basis: 100%;
        text-align: center;
        font-size: var(--font-size-title);
    }

    .centred button {
        min-width: 6em;
        padding: 0.45em 1.4em;
        font-size: var(--font-size-base);
    }

    .question {
        font-weight: 600;
    }

    button {
        cursor: pointer;
        padding: 0.15em 0.8em;
        border: 1px solid var(--color-border);
        border-radius: 3px;
        background: var(--color-surface);
        color: var(--color-text);
    }

    button.primary {
        border-color: var(--color-primary);
        color: var(--color-primary);
        font-weight: 600;
    }
</style>
