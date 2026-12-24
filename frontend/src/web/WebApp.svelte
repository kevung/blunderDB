<script>
    // Le front web, périmètre verrouillé par l'ADR-0039 : consulter, chercher, réviser, et afficher
    // un tournoi en lecture seule (ADR-0097). Le plateau est dessiné par le même dessinateur que le
    // rapport HTML et l'export d'image.
    import { cubeVerdictText } from '../utils/cubeDecision.js';
    import { call } from './api.js';
    import { renderPositionSVG } from '../services/diagramService.js';
    import TournamentView from './TournamentView.svelte';

    // `?tournoi=<id>` : l'affichage d'un seul tournoi, sans rien d'autre — l'adresse que le QR
    // code de la Direction donne aux joueurs, et la seule que le bureau sert sur le réseau du club.
    // Un `tournoi` qui n'est pas un numéro n'ouvre pas l'application complète : l'adresse voulait
    // un affichage, la page dit qu'elle n'en a pas.
    /** @typedef {import('../stores/positionStore.js').PositionData} PositionData */
    // This page is written in French and carries no locale: the four verdicts are all it needs.
    /** @type {Record<string, string>} */
    const VERDICTS = { no_double: 'Pas de double', double_take: 'Double, prend', double_pass: 'Double, passe', too_good: 'Trop bon pour doubler' };
    /** @param {string} key */
    const verdict = (key) => VERDICTS[key.replace('cube.verdicts.', '')] ?? key;

    /** @typedef {{ doublingCubeAnalysis?: { bestCubeAction?: string } | null, checkerAnalysis?: { moves?: { move: string, equity?: number, equityError?: number }[] } }} Analysis */
    /** @typedef {{ card: { id: number }, position: PositionData, analysis?: Analysis }} Card */

    const kioskAsked = new URLSearchParams(window.location.search).has('tournoi');
    const kioskTournament = Number(new URLSearchParams(window.location.search).get('tournoi')) || 0;

    let query = $state('');
    let positions = $state(/** @type {PositionData[]} */ ([]));
    let analyses = $state(/** @type {Record<number, Analysis>} */ ({}));
    let index = $state(0);
    let error = $state('');
    let busy = $state(false);
    let mode = $state('browse');

    // L'affichage d'un tournoi choisi dans la liste des Directions.
    let directions = $state(/** @type {any[]} */ ([]));
    let tournamentId = $state(0);

    // La révision : la carte courante, et si la réponse est dévoilée.
    let decks = $state(/** @type {{ id: number, name?: string, sourceType?: string }[]} */ ([]));
    let deckId = $state(0);
    let card = $state(/** @type {Card | null} */ (null));
    let revealed = $state(false);

    let current = $derived(positions[index] || null);
    let currentAnalysis = $derived(current ? analyses[current.id] || null : null);
    let boardSVG = $derived(current ? renderPositionSVG(current, { width: 460, height: 340 }) : '');
    let cardSVG = $derived(card ? renderPositionSVG(card.position, { width: 460, height: 340 }) : '');

    async function run(/** @type {() => Promise<void>} */ action) {
        busy = true;
        error = '';
        try {
            await action();
        } catch (e) {
            error = String(/** @type {{ message?: string }} */ (e).message || e);
        } finally {
            busy = false;
        }
    }

    async function search() {
        await run(async () => {
            // La MÊME grammaire que la ligne de commande : le front web n'a
            // pas de langage de recherche à lui, ce qui est la raison pour
            // laquelle il ne peut pas en avoir un qui dérive.
            const rows = (await call('search.query', { query: query.trim(), limit: 200 })) || [];
            positions = rows.map((/** @type {{ position?: PositionData }} */ row) => row.position || row).filter(Boolean);
            analyses = {};
            for (const row of rows) {
                if (row?.analysis && row?.position?.id) analyses[row.position.id] = row.analysis;
            }
            index = 0;
            if (positions.length === 0) error = 'Aucune position ne correspond.';
        });
    }

    async function loadDecks() {
        await run(async () => {
            // Pas de paquets de fiches de score (ADR-0042) : leur carte n'est pas une position,
            // et le front web ne dessine qu'un damier (ADR-0039).
            decks = ((await call('anki.listDecks')) || []).filter((/** @type {{ sourceType?: string }} */ deck) => deck.sourceType !== 'scores');
            if (decks.length > 0 && !deckId) deckId = decks[0].id;
        });
    }

    async function nextCard() {
        await run(async () => {
            revealed = false;
            card = await call('anki.nextCard', { deckId });
        });
    }

    async function grade(/** @type {number} */ rating) {
        await run(async () => {
            if (!card) return;
            await call('anki.reviewCard', { cardId: card.card.id, rating });
            // L'autre moitié d'une décision de videau vient tout de suite
            // quand elle est due — la même règle que sur le bureau,
            // parce que c'est la même route.
            const linked = await call('anki.linkedCard', { deckId, cardId: card.card.id }).catch(() => null);
            revealed = false;
            card = linked || (await call('anki.nextCard', { deckId }));
        });
    }

    async function loadDirections() {
        await run(async () => {
            directions = (await call('directions.list')) || [];
            if (directions.length > 0 && !tournamentId) tournamentId = directions[0].tournamentId;
            if (directions.length === 0) error = 'Aucun tournoi dirigé dans cette bibliothèque.';
        });
    }

    function moveRows(/** @type {Analysis | undefined} */ analysis) {
        return analysis?.checkerAnalysis?.moves || [];
    }

    function fmt(/** @type {unknown} */ value, digits = 3) {
        return typeof value === 'number' ? value.toFixed(digits) : '—';
    }
</script>

{#if kioskAsked}
    <TournamentView tournamentId={kioskTournament} />
{:else}
    <header>
        <h1>blunderDB</h1>
        <nav>
            <button type="button" class:active={mode === 'browse'} onclick={() => (mode = 'browse')}>Consulter</button>
            <button
                type="button"
                class:active={mode === 'review'}
                onclick={() => {
                    mode = 'review';
                    if (decks.length === 0) loadDecks();
                }}
            >
                Réviser
            </button>
            <button
                type="button"
                class:active={mode === 'tournament'}
                onclick={() => {
                    mode = 'tournament';
                    if (directions.length === 0) loadDirections();
                }}
            >
                Tournoi
            </button>
        </nav>
    </header>

    {#if error}
        <p class="error">{error}</p>
    {/if}

    {#if mode === 'browse'}
        <form
            class="search"
            onsubmit={(e) => {
                e.preventDefault();
                search();
            }}
        >
            <input type="text" bind:value={query} placeholder="E&gt;100 gt:holding" aria-label="Recherche" />
            <button type="submit" disabled={busy}>Chercher</button>
        </form>

        {#if current}
            <!-- Le SVG vient de NOTRE dessinateur, jamais d'une saisie : two.js
             l'assemble à partir de nombres et de couleurs, et une position ne
             porte aucun texte libre qui serait rendu ici. C'est la raison —
             pas l'habitude — pour laquelle la règle est levée sur cette ligne
             et seulement sur elle. -->
            <!-- eslint-disable-next-line svelte/no-at-html-tags -->
            <div class="board">{@html boardSVG}</div>
            <p class="nav">
                <button type="button" disabled={index === 0} onclick={() => (index -= 1)}>◀</button>
                <span>{index + 1} / {positions.length}</span>
                <button type="button" disabled={index >= positions.length - 1} onclick={() => (index += 1)}>▶</button>
            </p>
            {#if currentAnalysis}
                <table class="moves">
                    <thead>
                        <tr><th>Coup</th><th>Équité</th><th>Erreur</th></tr>
                    </thead>
                    <tbody>
                        {#each moveRows(currentAnalysis) as move (move.move)}
                            <tr>
                                <td>{move.move}</td>
                                <td class="num">{fmt(move.equity)}</td>
                                <td class="num">{fmt(move.equityError)}</td>
                            </tr>
                        {/each}
                    </tbody>
                </table>
                {#if currentAnalysis.doublingCubeAnalysis}
                    <p class="verdict">{cubeVerdictText(currentAnalysis.doublingCubeAnalysis.bestCubeAction, verdict)}</p>
                {/if}
            {:else}
                <p class="note">Cette position n'a pas d'analyse enregistrée.</p>
            {/if}
        {/if}
    {:else if mode === 'tournament'}
        <div class="review">
            <label>
                Tournoi
                <select bind:value={tournamentId}>
                    {#each directions as d (d.tournamentId)}
                        <option value={d.tournamentId}>Tournoi #{d.tournamentId}</option>
                    {/each}
                </select>
            </label>
        </div>
        {#if tournamentId}
            {#key tournamentId}
                <TournamentView {tournamentId} />
            {/key}
        {/if}
    {:else}
        <div class="review">
            <label>
                Paquet
                <select bind:value={deckId} onchange={() => (card = null)}>
                    {#each decks as deck (deck.id)}
                        <option value={deck.id}>{deck.name}</option>
                    {/each}
                </select>
            </label>
            <button type="button" disabled={!deckId || busy} onclick={nextCard}>Commencer</button>
        </div>

        {#if card}
            <!-- Même raison qu'au-dessus : le SVG est produit ici, pas reçu. -->
            <!-- eslint-disable-next-line svelte/no-at-html-tags -->
            <div class="board">{@html cardSVG}</div>
            {#if revealed}
                <table class="moves">
                    <thead>
                        <tr><th>Coup</th><th>Équité</th><th>Erreur</th></tr>
                    </thead>
                    <tbody>
                        {#each moveRows(card.analysis) as move (move.move)}
                            <tr>
                                <td>{move.move}</td>
                                <td class="num">{fmt(move.equity)}</td>
                                <td class="num">{fmt(move.equityError)}</td>
                            </tr>
                        {/each}
                    </tbody>
                </table>
                <p class="grades">
                    <button type="button" onclick={() => grade(1)}>À revoir</button>
                    <button type="button" onclick={() => grade(2)}>Difficile</button>
                    <button type="button" onclick={() => grade(3)}>Bien</button>
                    <button type="button" onclick={() => grade(4)}>Facile</button>
                </p>
            {:else}
                <p class="grades"><button type="button" onclick={() => (revealed = true)}>Voir la réponse</button></p>
            {/if}
        {/if}
    {/if}
{/if}

<style>
    :global(body) {
        margin: 0;
        padding: 0.6rem;
        font-family: var(--font-family-ui);
        font-size: var(--font-size-base);
        color: var(--color-text);
        background: var(--color-surface);
    }

    header {
        display: flex;
        align-items: baseline;
        gap: 1rem;
        flex-wrap: wrap;
    }

    h1 {
        margin: 0;
        font-size: var(--font-size-title);
    }

    nav button,
    .search button,
    .grades button,
    .nav button,
    .review button {
        cursor: pointer;
    }

    nav button.active {
        font-weight: 700;
    }

    .search,
    .review {
        display: flex;
        gap: 0.4rem;
        align-items: center;
        margin: 0.6rem 0;
        flex-wrap: wrap;
    }

    .search input {
        flex: 1;
        min-width: 12rem;
    }

    .board {
        max-width: 100%;
        overflow-x: auto;
    }

    .moves {
        border-collapse: collapse;
        width: 100%;
        max-width: 40rem;
    }

    .moves th,
    .moves td {
        padding: 2px 6px;
        text-align: left;
        border-bottom: 1px solid var(--color-border);
    }

    .num {
        text-align: right;
        font-variant-numeric: tabular-nums;
    }

    .nav,
    .grades {
        display: flex;
        gap: 0.4rem;
        align-items: center;
    }

    .error {
        color: var(--color-danger);
    }

    .note,
    .verdict {
        color: var(--color-text-muted);
    }
</style>
