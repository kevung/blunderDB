<!--
  CubeActionRow — la rangée [D] [T] [P] [R] de la maquette (ux.md §2).

  Quatre gestes de videau à la souris, un clic chacun : doubler, prendre,
  passer, résigner. Ce sont les touches `d`, `t`, `p` et `r` du panneau et rien
  d'autre — le composant n'appelle aucune fonction du moteur et ne connaît ni
  brouillon ni document : il rend un `kind` au panneau, qui le fait passer par
  la même machine que les touches (services/transcriptionKeys.js).

  # Ce qui s'allume, et pourquoi

  Un bouton est éteint là où son geste ne répond à rien, et le clavier, lui, ne
  refuse jamais (ADR-0044). Les deux ne se contredisent pas : la touche est
  l'entrée de qui sait ce qu'il tape, la rangée est une cible offerte, et offrir
  une cible qui ne produirait qu'une Incohérence vaut moins que ne pas
  l'offrir — c'est déjà la règle du triangle des jets, qui disparaît devant une
  réponse au videau.

  La rangée dit donc de qui est le tour : « le camp au trait agit » — `[D]` et
  `[R]` — ou « le camp d'en face répond » — `[T]`, `[P]` et `[R]` : face à un
  double on peut aussi abandonner (la partie, au videau d'avant l'offre, ou le
  match). `[D]` ne s'allume jamais en même temps que `[T]` et `[P]`.

  # La résignation, en deux gestes

  `[R]` n'enregistre rien : il annonce la résignation et la rangée devient les
  trois niveaux, simple, gammon, backgammon, plus l'abandon qui double `Échap`.
  C'est exactement les deux frappes `r` puis `1`/`2`/`3` d'ux.md §4.2, et c'est
  la raison du choix contre les deux autres formes envisagées : trois boutons
  permanents auraient coûté trois cases de plus, à demeure, pour un geste qui
  sert une fois par match, quand `[D]` et `[T]` servent à chaque tour ; un menu
  surgissant aurait ajouté un placement et une règle de fermeture à un choix
  qui a déjà un endroit où se poser — la rangée elle-même, dont les quatre
  cases deviennent trois le temps de la réponse.
-->
<script>
    import { t } from '../i18n';
    import { COMMAND, FORFEIT_LEVEL } from '../services/transcriptionKeys.js';

    let {
        /** Le camp au trait peut annoncer (aucune réponse attendue). */
        canAct = false,
        /** Une offre attend sa réponse : prise ou passe. */
        canAnswer = false,
        /** La résignation s'offre : par défaut `canAct`, mais le camp qui répond à un double peut aussi abandonner. */
        canResign = null,
        /** La résignation est annoncée, son niveau attendu. */
        resigning = false,
        /** Le geste choisi : `(kind) => void`, avec les COMMAND du videau. */
        onGesture = null,
        /** `[R]` : la résignation annoncée, son niveau attendu. */
        onResign = null,
        /** Le niveau donné : `(level) => void`, 1, 2 ou 3 ; 4 abandonne le match (FORFEIT_LEVEL). */
        onLevel = null,
        /** La résignation abandonnée. */
        onCancelResign = null,
        /** Seuls les gestes qui répondent à quelque chose : le théâtre n'a pas la place d'un bouton éteint. */
        live = false,
        /** Sur le noir du théâtre. */
        dark = false
    } = $props();

    let resignOn = $derived(canResign ?? canAct);

    const GESTURES = [
        { id: 'double', label: 'transcription.double', tooltip: 'transcription.doubleTooltip', on: () => canAct, act: () => onGesture?.(COMMAND.DOUBLE) },
        { id: 'take', label: 'transcription.take', tooltip: 'transcription.takeTooltip', on: () => canAnswer, act: () => onGesture?.(COMMAND.TAKE) },
        { id: 'pass', label: 'transcription.pass', tooltip: 'transcription.passTooltip', on: () => canAnswer, act: () => onGesture?.(COMMAND.PASS) },
        { id: 'resign', label: 'transcription.resign', tooltip: 'transcription.resignTooltip', on: () => resignOn, act: () => onResign?.() }
    ];

    // A click leaves the focus where the keys are read: the panel, or the theatre over it.
    /** @param {MouseEvent} event */
    const keepFocus = (event) => event.preventDefault();

    const LEVELS = [
        { level: 1, key: 'transcription.resignSingle' },
        { level: 2, key: 'transcription.resignGammon' },
        { level: 3, key: 'transcription.resignBackgammon' },
        // The whole match, not a fourth game value: the engine records a forfeit.
        { level: FORFEIT_LEVEL, key: 'transcription.resignMatch', tooltip: 'transcription.resignMatchTooltip' }
    ];
</script>

<div class="cube-row" class:dark role="group" aria-label={$t('transcription.cubeRow')}>
    {#if resigning}
        {#each LEVELS as entry (entry.level)}
            <button class="cube-btn" type="button" onclick={() => onLevel?.(entry.level)} title={entry.tooltip ? $t(entry.tooltip) : $t('transcription.resignLevelTooltip', { n: entry.level })}>
                {$t(entry.key)}
            </button>
        {/each}
        <button class="cube-btn" type="button" onclick={() => onCancelResign?.()} title={$t('transcription.resignCancelTooltip')}>
            {$t('transcription.resignCancel')}
        </button>
    {:else}
        {#each GESTURES as g (g.id)}
            {#if !live || g.on()}
                <button class="cube-btn" type="button" data-testid="cube-{g.id}" disabled={!g.on()} onmousedown={keepFocus} onclick={g.act} title={$t(g.tooltip)}>
                    {$t(g.label)}
                </button>
            {/if}
        {/each}
    {/if}
</div>

<style>
    .cube-row {
        display: flex;
        flex-wrap: wrap;
        gap: var(--space-1);
    }

    .cube-btn {
        padding: var(--space-1) var(--space-2);
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
        background: var(--color-surface);
        color: var(--color-text);
        cursor: pointer;
    }

    .cube-btn:hover:not(:disabled) {
        background: var(--color-surface-alt);
    }

    .dark .cube-btn {
        border-color: rgb(255 255 255 / 0.35);
        background: rgb(0 0 0 / 0.75);
        color: white;
    }

    .dark .cube-btn:hover {
        border-color: white;
        background: black;
    }

    .cube-btn:disabled {
        color: var(--color-text-muted);
        cursor: default;
    }
</style>
