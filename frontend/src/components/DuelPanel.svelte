<!--
  DuelPanel — l'onglet Duel (ADR-0072, ADR-0073), sur le patron de l'Entraînement : sans Duel
  ouvert, le formulaire et les Duels en suspens ; avec un Duel, les horloges d'une Cadence, la
  feuille de match (la vue de la Transcription). La bande porte les joueurs, le match et le score,
  l'invite, puis la Pile, l'abandon (un seul menu), la pause et l'arrêt : le plateau n'a pas de menu
  pendant un Duel. En série, la bande compte les parties et le bilan ; entre deux parties, un encart
  donne le résultat et la suivante. L'empreinte du germe se lit avec l'origine du Match. Le moteur
  se tait : aucune évaluation n'est montrée tant que le Duel court (règle 9).
-->
<script>
    import { onMount, onDestroy, untrack } from 'svelte';
    import { get } from 'svelte/store';
    import { t } from '../i18n';
    import { duelStore, duelListStore, duelAnimatingStore, duelHoldsBoardStore, duelSeriesStore } from '../stores/duelStore.js';
    import { databasePathStore, libraryChangedStore } from '../stores/databaseStore.js';
    import { statusBarModeStore, activeTabStore } from '../stores/uiStore.js';
    import { positionStore } from '../stores/positionStore.js';
    import {
        BOT_LEVELS,
        MAX_MATCH_LENGTH,
        START,
        CRAWFORD,
        POST_CRAWFORD,
        humanSide,
        normalizeForm,
        levelLabelParts,
        cadenceChoices,
        chooseCadence,
        editCadence,
        CUSTOM_CADENCE,
        saveCadence,
        deleteCadence,
        awayChoices,
        formFromBoard,
        boardFromForm,
        boardHasDice,
        boardCubeDecision,
        scoreline
    } from '../services/duel.js';
    import {
        loadDuelForm,
        saveDuelForm,
        duelOffer,
        refreshDuels,
        startDuel,
        resumeDuel,
        suspendDuel,
        confirmForfeitDuel,
        confirmCancelDuel,
        resignDuel,
        nextSeriesGame,
        reviewSeriesGame,
        confirmStopSeries,
        closeSeries,
        holdSeriesCountdown,
        resumeSeriesGame
    } from '../services/duelService.js';
    import { REPEAT_CHOICES, CUSTOM_REPEAT, MAX_REPEAT, canRepeat, repeatOf, seriesTally, formatLoss } from '../services/duelSeries.js';
    import { onPileStore, togglePile } from '../services/pileService.js';
    import ContextMenu from './ContextMenu.svelte';
    import { enterEvalOnDisplayed, exitEvalMode } from '../services/modeMachine.js';
    import TranscriptView from './TranscriptView.svelte';
    import DuelClocks from './DuelClocks.svelte';
    import PanelHeader from './panels/PanelHeader.svelte';

    let form = $state(normalizeForm(null));
    let loaded = $state(false);
    let cadences = $state(/** @type {any[]} */ ([]));
    let cadenceName = $state('');

    let open = $derived($duelStore);
    let duel = $derived(open?.state ?? null);
    let human = $derived(humanSide(duel));
    let awaiting = $derived(duel?.awaiting ?? null);
    let mine = $derived(!!awaiting && awaiting.side === human && !$duelAnimatingStore);
    let series = $derived($duelSeriesStore);
    let players = $derived(duel ? [duel.header?.player1 || $t('duel.player1'), duel.header?.player2 || $t('duel.player2')] : null);
    /** @type {import('../../wailsjs/go/models').duel.LevelInfo[]} */
    let levels = $state([]);
    // The strip's prompt is short; what to click is the tooltip's.
    let botTurn = $derived($duelAnimatingStore || (!!awaiting && !mine));
    let hint = $derived.by(() => {
        if (botTurn) return $t('duel.botPlaying');
        if (awaiting?.kind === 'cube') return $t('duel.prompt.cube');
        if (awaiting?.kind === 'answer') return $t('duel.prompt.answer');
        if (awaiting?.kind === 'move') {
            const dice = awaiting.position?.dice ?? [];
            return dice[0] > 0 ? $t('duel.prompt.move', { dice: `${dice[0]}-${dice[1]}` }) : $t('duel.hint.move');
        }
        return '';
    });
    let hintHelp = $derived.by(() => {
        if (botTurn) return '';
        if (awaiting?.kind === 'cube') return $t('duel.hint.cube');
        if (awaiting?.kind === 'answer') return $t('duel.hint.answer');
        if (awaiting?.kind === 'move') return $t('duel.hint.move');
        return '';
    });
    let hintTitle = $derived([hint, hintHelp, duel?.fingerprint ? $t('duel.fingerprintTitle', { fingerprint: duel.fingerprint }) : ''].filter(Boolean).join('\n') || undefined);
    let score = $derived(duel ? scoreline(duel) : null);
    let matchLine = $derived(
        score
            ? [
                  score.length > 0 ? $t('duel.summaryMatch', { n: score.length }) : $t('duel.moneySession'),
                  `${score.score[0]}-${score.score[1]}`,
                  series ? $t('duel.series.game', { n: series.games.length + 1, total: series.total || '∞' }) : ''
              ]
                  .filter(Boolean)
                  .join(' · ')
            : ''
    );

    // ── A series ──
    let tally = $derived(series ? seriesTally(series) : null);
    /** "Kevin 2 – Bot 1", from the series' players. */
    let seriesScore = $derived(series && tally ? `${series.names[series.human]} ${tally.won[0]} – ${series.names[1 - series.human]} ${tally.won[1]}` : '');
    let lastGame = $derived(series?.games.at(-1) ?? null);
    let customRepeat = $state(false);
    let repeatValue = $derived(customRepeat || !REPEAT_CHOICES.includes(form.repeat) ? CUSTOM_REPEAT : String(form.repeat));

    /** @param {number} n */
    function repeatLabel(n) {
        return n === 0 ? $t('duel.series.loop') : $t('duel.series.times', { n });
    }

    /** @param {Event} e */
    function repeatChosen(e) {
        const v = /** @type {HTMLSelectElement} */ (e.currentTarget).value;
        customRepeat = v === CUSTOM_REPEAT;
        if (!customRepeat) form.repeat = Number(v);
        else if (REPEAT_CHOICES.includes(form.repeat)) form.repeat = 2;
    }

    /** @type {Record<string, string>} */
    const RESULT_LABELS = { single: 'duel.series.single', gammon: 'duel.series.gammon', backgammon: 'duel.series.backgammon', forfeit: 'duel.series.forfeit' };

    /** @param {string} result */
    function kindLabel(result) {
        return $t(RESULT_LABELS[result] ?? 'duel.series.single');
    }

    /** @param {any} g a series game */
    function winnerName(g) {
        return g.winner < 0 ? '—' : series.names[g.winner];
    }

    /** @param {any} g */
    function resultTitle(g) {
        const key = g.winner < 0 ? 'duel.series.noResult' : g.winner === series.human ? 'duel.series.won' : 'duel.series.lost';
        return $t(key, { n: g.number, kind: kindLabel(g.result), points: g.points });
    }

    // ── Abandonner ▾ ──
    /** @type {{ x: number, y: number } | null} */
    let resignMenu = $state(null);
    /** @type {HTMLButtonElement | null} */
    let resignButton = $state(null);
    // The points as the Arbiter scores them, the Jacoby rule included; no Decision posed, the
    // levels themselves, the menu being disabled.
    let resignItems = $derived([
        ...[1, 2, 3].map((level) => ({
            label: $t(level === 1 ? 'duel.menu.resignSingle' : level === 2 ? 'duel.menu.resignGammon' : 'duel.menu.resignBackgammon', { n: awaiting?.resignPoints?.[level - 1] ?? level }),
            disabled: !mine,
            onClick: () => resignDuel(/** @type {1|2|3} */ (level))
        })),
        { label: $t('duel.menu.forfeitMatch'), separatorBefore: true, onClick: () => confirmForfeitDuel() }
    ]);

    function openResignMenu() {
        const r = resignButton?.getBoundingClientRect();
        resignMenu = r ? { x: r.left, y: r.bottom } : { x: 0, y: 0 };
    }
    let lengthChoices = Array.from({ length: MAX_MATCH_LENGTH }, (_, i) => i + 1);

    // The board, while the launcher starts from it: Eval's scratch board.
    let board = $derived(!duel && form.start === START.BOARD && $statusBarModeStore === 'EVAL' ? $positionStore : null);
    let showDice = $derived(!!board && boardHasDice(board));
    let showCube = $derived(!!board && boardCubeDecision(board, form));
    let choices = $derived(cadenceChoices(form, cadences));
    let chosen = $derived(choices.find((c) => c.name === form.cadence) ?? null);
    let awayOptions = $derived(awayChoices(form.matchLength));
    /** @type {Record<string, string>} */
    const PRESET_LABELS = { standard: 'duel.cadencePreset.standard', speed: 'duel.cadencePreset.speed' };
    let summary = $derived(
        [
            form.money ? $t('duel.moneySession') : $t('duel.summaryMatch', { n: form.matchLength }),
            $t(form.side === 0 ? 'duel.player1' : 'duel.player2'),
            $t('duel.summaryBot', { level: form.level }),
            form.cadence === CUSTOM_CADENCE && !form.money
                ? $t('duel.cadenceCustom')
                : chosen && !form.money
                  ? chosen.preset
                      ? $t(PRESET_LABELS[chosen.name] ?? chosen.name)
                      : chosen.name
                  : $t('duel.noCadence'),
            repeatOf(form) === 1 ? '' : repeatOf(form) === 0 ? '×∞' : `×${repeatOf(form)}`
        ]
            .filter(Boolean)
            .join(' · ')
    );

    // Another library brought forward: its Duels, not the previous one's.
    const libraryAtMount = untrack(() => $libraryChangedStore);
    $effect(() => {
        if ($libraryChangedStore !== libraryAtMount) refreshDuels();
    });

    // The next game of a series never starts behind the player's back: leaving the tab, or the
    // panel going, holds the countdown; « Partie suivante » waits on the return.
    onDestroy(() => holdSeriesCountdown());
    $effect(() => {
        if ($activeTabStore !== 'duel') untrack(() => holdSeriesCountdown());
    });

    onMount(async () => {
        refreshDuels();
        form = normalizeForm(await loadDuelForm());
        loaded = true;
        const offer = await duelOffer();
        cadences = offer?.cadences ?? [];
        levels = offer?.levels ?? [];
    });

    // Starting from the board, the board is edited as in Eval; starting from the opening, it is not.
    $effect(() => {
        if (!loaded || duel || $duelHoldsBoardStore) return;
        const mode = $statusBarModeStore;
        const fromBoard = form.start === START.BOARD;
        untrack(() => {
            if (fromBoard && mode !== 'EVAL' && mode !== 'DUEL') enterEvalOnDisplayed();
            else if (!fromBoard && mode === 'EVAL') exitEvalMode();
        });
    });

    // The board's score, edited on the board, fills the fields.
    $effect(() => {
        if (!board) return;
        const next = formFromBoard(
            untrack(() => form),
            board
        );
        untrack(() => {
            if (next !== form) form = next;
        });
    });

    /** The fields' score, edited here, goes onto the board. */
    function scoreEdited() {
        if (!board) return;
        const next = boardFromForm(get(positionStore), form);
        if (next !== get(positionStore)) positionStore.set(next);
    }

    /** @param {number} previous the length before the change */
    function lengthEdited(previous) {
        const L = form.matchLength;
        // The start of the match follows the length; a score keeps within it.
        if (form.away[0] === previous && form.away[1] === previous) form.away = [L, L];
        else form.away = form.away.map((/** @type {number} */ a) => Math.min(a, L));
        if (L === 1) form.away = [CRAWFORD, CRAWFORD];
        scoreEdited();
    }

    /** @param {number} a */
    function awayLabel(a) {
        if (a === CRAWFORD && form.matchLength > 1) return $t('duel.awayCrawford');
        if (a === POST_CRAWFORD) return $t('duel.awayPostCrawford');
        return String(a);
    }

    /** @param {any} c */
    function cadenceLabel(c) {
        const name = c.preset ? $t(PRESET_LABELS[c.name] ?? c.name) : c.name;
        return $t('duel.cadenceLabel', { name, minutes: c.minutesPerPoint, delay: c.delay });
    }

    function storeCadence() {
        form = saveCadence(form, cadenceName);
        cadenceName = '';
        saveDuelForm(form);
    }

    function dropCadence() {
        if (!chosen || chosen.preset) return;
        form = deleteCadence(form, chosen.name);
        saveDuelForm(form);
    }

    function play() {
        startDuel(form, cadences);
    }
</script>

<div class="duel-panel" data-testid="duel-panel">
    {#if duel}
        <!-- Tout geste hors du coup est dans la bande : le plateau n'a pas de menu pendant un Duel. -->
        <PanelHeader title={players ? `${players[0]} – ${players[1]}` : $t('tabbedPanel.duel')}>
            <span class="match" data-testid="duel-match">{matchLine}</span>
            {#if series}<span class="match" data-testid="duel-series-score">{seriesScore}</span>{/if}
            <!-- Published before the first roll (ADR-0072 rule 8): the seed revealed with the Match must hash back to it; shown as a tooltip only. -->
            <!-- The strip may cut the hint short: its tooltip gives it whole, with the fingerprint. -->
            <span class="prompt" data-testid="duel-hint" title={hintTitle}>{hint}</span>
            {#snippet actions()}
                <span class="gestures">
                    <button type="button" onclick={() => togglePile()} title={$t($onPileStore ? 'duel.menu.pileOff' : 'duel.menu.pileOn')} data-testid="duel-pile">
                        <span aria-hidden="true">{$onPileStore ? '★' : '☆'}</span>
                        {$t('duel.pile')}
                    </button>
                    <button type="button" bind:this={resignButton} onclick={openResignMenu} aria-haspopup="menu" title={$t('duel.resignTitle')} data-testid="duel-resign">
                        {$t('duel.resignMenu')} ▾
                    </button>
                    <button type="button" onclick={suspendDuel} title={$t('duel.pause')} data-testid="duel-pause"><span aria-hidden="true">⏸</span> {$t('duel.pauseShort')}</button>
                    {#if series}
                        <button type="button" class="quiet" onclick={confirmStopSeries} title={$t('duel.series.stopTitle')} data-testid="duel-series-stop">{$t('duel.series.stop')}</button>
                    {:else}
                        <button type="button" class="quiet" onclick={confirmCancelDuel} title={$t('duel.cancelTitle')} data-testid="duel-cancel">{$t('duel.cancel')}</button>
                    {/if}
                </span>
            {/snippet}
        </PanelHeader>
        {#if resignMenu}
            <ContextMenu x={resignMenu.x} y={resignMenu.y} items={resignItems} onClose={() => (resignMenu = null)} returnFocus={resignButton} testid="duel-resign-menu" />
        {/if}

        <div class="body">
            {#if duel.clock}
                <div class="head">
                    <DuelClocks {duel} clocksOnly />
                </div>
            {/if}
            <TranscriptView annotated={open.sheet} {players} />
        </div>
    {:else if series}
        <PanelHeader title={`${series.names[0]} – ${series.names[1]}`}>
            <span class="match">{series.done ? $t('duel.series.over', { n: series.games.length }) : $t('duel.series.game', { n: series.games.length, total: series.total || '∞' })}</span>
            <span class="match" data-testid="duel-series-score">{seriesScore}</span>
            {#snippet actions()}
                <span class="gestures">
                    {#if series.done}
                        <button type="button" onclick={closeSeries} data-testid="duel-series-close">{$t('duel.series.close')}</button>
                    {:else}
                        <button type="button" class="quiet" onclick={confirmStopSeries} title={$t('duel.series.stopTitle')} data-testid="duel-series-stop">{$t('duel.series.stop')}</button>
                    {/if}
                </span>
            {/snippet}
        </PanelHeader>

        <div class="body series" data-testid="duel-series">
            {#if series.done}
                <!-- Le bilan de la série. -->
                <dl class="tally" data-testid="duel-series-tally">
                    <div>
                        <dt>{$t('duel.series.tallyWon')}</dt>
                        <dd>{tally?.won[0]} / {tally?.played}</dd>
                    </div>
                    <div>
                        <dt>{$t('duel.series.tallyPoints')}</dt>
                        <dd>{tally?.points[0]} – {tally?.points[1]}</dd>
                    </div>
                    <div>
                        <dt>{$t('duel.series.tallyGammons')}</dt>
                        <dd>{tally?.gammons[0]} – {tally?.gammons[1]}</dd>
                    </div>
                    <div title={$t('duel.series.meanErrorTitle')}>
                        <dt>{$t('duel.series.meanError')}</dt>
                        <dd>{tally?.meanError == null ? '—' : formatLoss(tally.meanError)}</dd>
                    </div>
                </dl>
            {:else if series.suspendedId}
                <div class="interlude" data-testid="duel-series-suspended">
                    <span>{$t('duel.series.game', { n: series.games.length + 1, total: series.total || '∞' })}</span>
                    <span class="spacer"></span>
                    <button type="button" class="launch" onclick={resumeSeriesGame} data-testid="duel-series-resume">{$t('duel.resume')} <span aria-hidden="true">▶</span></button>
                </div>
            {:else if lastGame}
                <div class="interlude" data-testid="duel-series-interlude">
                    <strong class:lost={lastGame.winner !== series.human}>{resultTitle(lastGame)}</strong>
                    <span class="spacer"></span>
                    <button type="button" class="launch" onclick={nextSeriesGame} title={$t('duel.series.nextTitle')} data-testid="duel-series-next">
                        {$t('duel.series.next')} <span aria-hidden="true">▶</span>{#if series.countdown > 0}<span class="countdown"> {series.countdown}</span>{/if}
                    </button>
                    <button type="button" onclick={reviewSeriesGame} aria-pressed={!!series.reviewing} data-testid="duel-series-review">{$t('duel.series.review')}</button>
                </div>
            {/if}
            {#if series.reviewing && lastGame?.sheet}
                <TranscriptView annotated={lastGame.sheet} players={series.names} />
            {/if}
            <section class="series-list">
                <h3>{$t('duel.series.list')}</h3>
                <table data-testid="duel-series-list">
                    <tbody>
                        {#each series.games as g (g.number)}
                            <tr>
                                <td class="num">{g.number}</td>
                                <td>{winnerName(g)}</td>
                                <td>{g.winner < 0 ? '—' : `${kindLabel(g.result)}, ${g.points}`}</td>
                                <td title={g.errors === null ? $t(g.unanalysed ? 'duel.series.unanalysedTitle' : g.matchId ? 'duel.series.pendingTitle' : 'duel.series.unrecordedTitle') : undefined}>
                                    {g.errors !== null ? $t('duel.series.errors', { n: g.errors + (g.blunders ?? 0) }) : g.unanalysed ? '—' : '…'}
                                </td>
                                <td class="worst">{g.worst ? `${g.worst.notation} (${formatLoss(g.worst.loss)})` : ''}</td>
                            </tr>
                        {/each}
                    </tbody>
                </table>
            </section>
        </div>
    {:else}
        <PanelHeader title={$t('tabbedPanel.duel')}>
            <span class="summary" data-testid="duel-summary" title={summary}>{summary}</span>
            {#snippet actions()}
                <button type="submit" form="duel-form" class="launch" data-testid="duel-play"><span aria-hidden="true">▶</span> <span>{$t('duel.play')}</span></button>
            {/snippet}
        </PanelHeader>

        <div class="body launcher">
            <!-- novalidate: a number out of its bounds is clamped by the form's normalisation; the
                 webview's own refusal may show no bubble and leave Jouer mute. -->
            <form
                id="duel-form"
                novalidate
                onsubmit={(e) => {
                    e.preventDefault();
                    play();
                }}
            >
                <div class="columns">
                    <fieldset class="col">
                        <legend>{$t('duel.groupGame')}</legend>
                        <div class="row">
                            <label class="field"><input type="radio" bind:group={form.money} value={false} onchange={scoreEdited} /> {$t('duel.match')}</label>
                            <select
                                value={form.matchLength}
                                onchange={(e) => {
                                    const previous = form.matchLength;
                                    form.matchLength = Number(/** @type {HTMLSelectElement} */ (e.currentTarget).value);
                                    lengthEdited(previous);
                                }}
                                disabled={form.money}
                                aria-label={$t('duel.matchLength')}
                                title={$t('duel.matchLength')}
                                data-testid="duel-length"
                            >
                                {#each lengthChoices as n (n)}<option value={n}>{$t('duel.lengthPoints', { n })}</option>{/each}
                            </select>
                        </div>
                        <div class="row">
                            <label class="field"><input type="radio" bind:group={form.money} value={true} onchange={scoreEdited} /> {$t('duel.moneySession')}</label>
                            <label class="field"><input type="checkbox" bind:checked={form.jacoby} disabled={!form.money} /> {$t('duel.jacoby')}</label>
                        </div>
                        <div class="row" title={$t('duel.score')}>
                            {#each [0, 1] as p (p)}
                                <label class="field">
                                    {$t(p === 0 ? 'duel.awayPlayer1' : 'duel.awayPlayer2')}
                                    <select bind:value={form.away[p]} onchange={scoreEdited} disabled={form.money} data-testid="duel-away-{p + 1}">
                                        {#each awayOptions as a (a)}<option value={a}>{awayLabel(a)}</option>{/each}
                                    </select>
                                </label>
                            {/each}
                        </div>
                        <label class="field"><input type="checkbox" bind:checked={form.singleGame} data-testid="duel-single-game" /> {$t('duel.singleGame')}</label>
                        <div class="row" title={canRepeat(form) ? $t('duel.series.repeatTitle') : $t('duel.series.repeatMoneyTitle')}>
                            <label class="field">
                                {$t('duel.series.repeat')}
                                <select value={repeatValue} onchange={repeatChosen} disabled={!canRepeat(form)} data-testid="duel-repeat">
                                    {#each REPEAT_CHOICES as n (n)}<option value={String(n)}>{repeatLabel(n)}</option>{/each}
                                    <option value={CUSTOM_REPEAT}>{$t('duel.series.custom')}</option>
                                </select>
                            </label>
                            {#if repeatValue === CUSTOM_REPEAT && canRepeat(form)}
                                <input type="number" min="2" max={MAX_REPEAT} step="1" bind:value={form.repeat} aria-label={$t('duel.series.repeat')} data-testid="duel-repeat-count" />
                            {/if}
                        </div>
                    </fieldset>

                    <fieldset class="col">
                        <legend>{$t('duel.start')}</legend>
                        <label class="field"><input type="radio" bind:group={form.start} value={START.OPENING} data-testid="duel-start-opening" /> {$t('duel.startOpening')}</label>
                        <label class="field"><input type="radio" bind:group={form.start} value={START.BOARD} data-testid="duel-start-board" /> {$t('duel.startBoard')}</label>
                        <!-- Chosen from the board only: disabled, not hidden, until the board calls for them. -->
                        <div class="indent">
                            <select bind:value={form.reroll} disabled={!showDice} aria-label={$t('duel.dice')} title={$t('duel.dice')} data-testid="duel-dice">
                                <option value={false}>{$t('duel.diceBoard')}</option>
                                <option value={true}>{$t('duel.diceReroll')}</option>
                            </select>
                            <select bind:value={form.afterCube} disabled={!showCube} aria-label={$t('duel.cubeTiming')} title={$t('duel.cubeTiming')} data-testid="duel-cube">
                                <option value={false}>{$t('duel.cubeBefore')}</option>
                                <option value={true}>{$t('duel.cubeAfter')}</option>
                            </select>
                        </div>
                    </fieldset>

                    <fieldset class="col">
                        <legend>{$t('duel.groupPlayers')}</legend>
                        <div class="row" title={$t('duel.side')}>
                            <label class="field"><input type="radio" bind:group={form.side} value={0} /> {$t('duel.player1')}</label>
                            <label class="field"><input type="radio" bind:group={form.side} value={1} /> {$t('duel.player2')}</label>
                        </div>
                        <input id="duel-player" type="text" bind:value={form.player} aria-label={$t('duel.playerName')} title={$t('duel.playerName')} placeholder={$t('duel.playerName')} />
                        <select id="duel-level" bind:value={form.level} aria-label={$t('duel.level')} title={`${$t('duel.level')} — ${$t('duel.levelTitle')}`}>
                            {#each BOT_LEVELS as level (level)}
                                {@const label = levelLabelParts(level, levels)}
                                <option value={level}>{label.key ? $t(label.key, label.params) : level}</option>
                            {/each}
                        </select>
                    </fieldset>

                    <fieldset class="col">
                        <legend>{$t('duel.groupTime')}</legend>
                        <select
                            value={form.cadence}
                            onchange={(e) => (form = chooseCadence(form, /** @type {HTMLSelectElement} */ (e.currentTarget).value, cadences))}
                            disabled={form.money}
                            aria-label={$t('duel.cadence')}
                            title={$t('duel.cadence')}
                            data-testid="duel-cadence"
                        >
                            <option value="">{$t('duel.noCadence')}</option>
                            {#each choices as c (c.name)}<option value={c.name}>{cadenceLabel(c)}</option>{/each}
                            <option value={CUSTOM_CADENCE} title={$t('duel.cadenceCustomTitle')}>{$t('duel.cadenceCustom')}</option>
                        </select>
                        {#if form.cadence && !form.money}
                            <label class="field">
                                {$t('duel.minutesPerPoint')}
                                <input type="number" min="0.1" max="60" step="0.1" bind:value={form.minutesPerPoint} oninput={() => (form = editCadence(form, cadences))} data-testid="duel-minutes" />
                            </label>
                            <label class="field">
                                {$t('duel.delaySeconds')}
                                <input type="number" min="0" max="600" step="1" bind:value={form.delay} oninput={() => (form = editCadence(form, cadences))} data-testid="duel-delay" />
                            </label>
                            <select bind:value={form.timeOut} aria-label={$t('duel.timeOut')} title={$t('duel.timeOut')}>
                                <option value="continue">{$t('duel.timeContinue')}</option>
                                <option value="lose_match">{$t('duel.timeLose')}</option>
                            </select>
                            <div class="row">
                                <input type="text" class="name" bind:value={cadenceName} placeholder={$t('duel.cadenceName')} aria-label={$t('duel.cadenceName')} data-testid="duel-cadence-name" />
                                <button type="button" onclick={storeCadence} disabled={!cadenceName.trim()} data-testid="duel-cadence-save">{$t('duel.cadenceSave')}</button>
                                {#if chosen && !chosen.preset}
                                    <button type="button" class="danger" onclick={dropCadence} data-testid="duel-cadence-delete">{$t('duel.cadenceDelete')}</button>
                                {/if}
                            </div>
                        {/if}
                    </fieldset>
                </div>

                <div class="foot">
                    {#if $databasePathStore}
                        <label class="field"><input type="checkbox" bind:checked={form.record} data-testid="duel-record" /> {$t('duel.record')}</label>
                    {:else}
                        <!-- Sans base, le match se joue sans s'enregistrer : la case le dit plutôt que d'échouer. -->
                        <label class="field" title={$t('duel.noDatabase')}><input type="checkbox" checked={false} disabled data-testid="duel-record" /> {$t('duel.record')}</label>
                    {/if}
                    <label class="field"><input type="checkbox" bind:checked={form.pipcount} data-testid="duel-pipcount" /> {$t('duel.pipcount')}</label>
                </div>
            </form>

            <!-- Nothing suspended, no section: an empty list says nothing the form does not. -->
            {#if $duelListStore.length > 0}
                <section class="suspended" data-testid="duel-suspended">
                    <h3>{$t('duel.suspended')}</h3>
                    <ul>
                        {#each $duelListStore as item (item.id)}
                            <li>
                                <span>{item.label}</span>
                                <span class="hint">{item.updatedAt}</span>
                                <span class="spacer"></span>
                                <button type="button" onclick={() => resumeDuel(item.id, form)}>{$t('duel.resume')}</button>
                            </li>
                        {/each}
                    </ul>
                </section>
            {/if}
        </div>
    {/if}
</div>

<style>
    .duel-panel {
        /* Interface chrome is not text to copy; fields below opt back in. */
        user-select: none;
        -webkit-user-select: none;
        display: flex;
        flex-direction: column;
        height: 100%;
        box-sizing: border-box;
        text-align: start;
    }

    .body {
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
        padding: 0 var(--space-2) var(--space-2);
        flex: 1 1 auto;
        min-height: 0;
        overflow-y: auto;
    }

    /* The dock is short: the suspended Duels sit beside the form, not under its fold. */
    .body.launcher {
        flex-direction: row;
        align-items: stretch;
        column-gap: var(--space-3);
        overflow-y: auto;
    }

    form {
        flex: 1 1 auto;
        min-width: 0;
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
        padding-top: var(--space-2);
    }

    /* Four equal columns; narrow, they wrap rather than squeeze. */
    .columns {
        display: grid;
        grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
        gap: var(--space-2) var(--space-3);
    }

    .col {
        display: flex;
        flex-direction: column;
        align-items: flex-start;
        gap: var(--space-1);
        min-width: 0;
        margin: 0;
        padding: 0;
        border: 0;
    }

    .col legend {
        padding: 0;
        margin-bottom: var(--space-1);
        font-weight: 600;
        color: var(--color-text-muted);
    }

    .row {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-1) var(--space-2);
    }

    .indent {
        display: flex;
        flex-direction: column;
        align-items: flex-start;
        gap: var(--space-1);
        padding-inline-start: var(--space-3);
    }

    .foot {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: var(--space-3);
        padding-top: var(--space-1);
        border-top: 1px solid var(--color-border);
    }

    .suspended {
        flex: 0 0 18em;
        padding: var(--space-2) 0 0 var(--space-3);
        border-inline-start: 1px solid var(--color-border);
    }

    .head {
        padding-top: var(--space-2);
    }

    .gestures,
    .suspended li {
        display: flex;
        align-items: center;
        gap: var(--space-1);
    }

    .field {
        display: inline-flex;
        align-items: center;
        gap: var(--space-1);
    }

    .hint,
    .summary,
    .match,
    .prompt {
        color: var(--color-text-muted);
    }

    .summary,
    .match,
    .prompt {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        min-width: 0;
    }

    input[type='number'] {
        width: 4.5em;
    }

    input.name {
        width: 8em;
    }

    button {
        cursor: pointer;
        padding: 2px var(--space-2);
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
        background: var(--color-surface);
        color: var(--color-text);
    }

    /* The button that starts a game: filled, at the end of the strip (ADR-0085, G3). */
    button.launch {
        font-size: var(--font-size-base);
        font-weight: 600;
        padding: 2px var(--space-3, 12px);
        background: var(--color-primary);
        border-color: var(--color-primary);
        color: var(--color-on-primary);
    }

    button.danger {
        color: var(--color-danger);
    }

    /* Stopping is out of the way, at the end of the strip: no border, muted. */
    button.quiet {
        margin-inline-start: var(--space-3);
        border-color: transparent;
        background: transparent;
        color: var(--color-text-muted);
    }

    button.quiet:hover {
        color: var(--color-danger);
    }

    .interlude {
        display: flex;
        align-items: center;
        gap: var(--space-2);
        padding: var(--space-2);
        margin-top: var(--space-2);
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
        background: var(--color-surface-alt);
    }

    .interlude .lost {
        color: var(--color-danger);
    }

    .countdown {
        font-variant-numeric: tabular-nums;
    }

    .tally {
        display: flex;
        flex-wrap: wrap;
        gap: var(--space-2) var(--space-4);
        margin: var(--space-2) 0 0;
    }

    .tally dt {
        color: var(--color-text-muted);
        font-size: var(--font-size-small);
    }

    .tally dd {
        margin: 0;
        font-weight: 600;
        font-variant-numeric: tabular-nums;
    }

    .series-list table {
        border-collapse: collapse;
        margin-top: var(--space-1);
    }

    .series-list td {
        padding: 1px var(--space-2);
        border-bottom: 1px solid var(--color-border);
        white-space: nowrap;
    }

    .series-list td.num {
        color: var(--color-text-muted);
        text-align: end;
        font-variant-numeric: tabular-nums;
    }

    .series-list td.worst {
        color: var(--color-text-muted);
    }

    button:disabled {
        cursor: default;
        opacity: 0.5;
    }

    .spacer {
        flex: 1;
    }

    h3 {
        margin: 0;
        font-size: var(--font-size-small);
        font-weight: 600;
        color: var(--color-text-muted);
    }

    .suspended ul {
        list-style: none;
        margin: var(--space-1) 0 0;
        padding: 0;
        max-width: 40em;
    }

    .duel-panel input {
        user-select: text;
        -webkit-user-select: text;
    }
</style>
