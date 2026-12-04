<script>
    // La planche de vérification : à gauche, les vignettes de tous les diagrammes, par page,
    // chacune avec la pastille de son état ; à droite, le diagramme courant à côté du plateau
    // redessiné dans le même sens, ou la grille qui en compare plusieurs d'un coup. Chaque
    // verdict, seul ou en lot, est écrit dans le Relevé par Go (SetDocumentVerdicts).
    import { t } from '../i18n';
    import { documentImportStore, sheetCategory, shownEntries, toTreat, sampleSize, SHEET_FILTERS } from '../stores/documentImportStore.js';
    import {
        verifyEntry,
        setVerdicts,
        undoSheet,
        correctEntry,
        replayFamily,
        toggleSheetFilter,
        setSheetFilters,
        toggleSheetCause,
        moveSheet,
        moveSheetEdge,
        moveToTreat,
        jumpToPage,
        showSheetEntry,
        setSheetSelection,
        setSheetAdvance,
        drawSample,
        diagramImage,
        positionOfXGID,
        startAdding,
        clearEditRank
    } from '../services/documentImportService.js';

    // Position de départ (plateau XGID) et contexte money sans dés, bas au trait, videau centré.
    const STARTING_BOARD = '-b----E-C---eE---c-e----B-';
    const DEFAULT_CONTEXT = '0:0:1:00:0:0:0:0:10';
    import { renderPositionSVG } from '../services/diagramService.js';
    import { modifierSelect } from '../utils/multiSelect.js';
    import { isBareLetter, isLetter } from '../utils/keys.js';
    import { closeOnEscape } from '../services/escapeService.js';
    import PositionEditor from './PositionEditor.svelte';
    import DocumentSheetCell from './DocumentSheetCell.svelte';

    /** @typedef {import('../stores/documentImportStore.js').SheetEntry} SheetEntry */
    /** @typedef {import('../stores/documentImportStore.js').Verdict} Verdict */
    /** @typedef {import('../stores/documentImportStore.js').EntryVerdict} EntryVerdict */

    /** @type {{ fieldLabel: (f: string) => string, busy?: boolean }} */
    let { fieldLabel, busy = false } = $props();

    const s = $derived($documentImportStore);
    const counts = $derived.by(() => {
        /** @type {Record<string, number>} */
        const c = Object.fromEntries(SHEET_FILTERS.map((f) => [f, 0]));
        for (const e of s.sheet) c[sheetCategory(e)]++;
        return c;
    });
    // Les causes de doute de ce qui reste à traiter, chacune avec son compte.
    // L'ordre est fixe et une puce reste à sa place quand son compte tombe à 0 : un clic fait de
    // mémoire vise toujours la même.
    const CAUSE_ORDER = ['checkers', 'cube', 'dice', 'turn', 'score', 'pips', 'orientation', 'diagram', 'context'];
    // Le sens de jeu confirmé n'est plus un doute de chaque entrée.
    const directionConfirmed = $derived(!!s.summary?.defaults?.direction?.confirmed);
    /** @param {SheetEntry} e */
    const doubtsOf = (e) => (directionConfirmed ? e.fields.filter((f) => f !== 'orientation') : e.fields);
    const causes = $derived.by(() => {
        /** @type {Record<string, number>} */
        const c = {};
        for (const e of s.sheet) for (const f of doubtsOf(e)) c[f] = (c[f] ?? 0) + (toTreat(e) ? 1 : 0);
        const known = CAUSE_ORDER.filter((f) => f in c);
        const others = Object.keys(c).filter((f) => !CAUSE_ORDER.includes(f));
        return [...known, ...others].map((f) => /** @type {[string, number]} */ ([f, c[f]]));
    });
    const shown = $derived(shownEntries(s.sheet, s.filters, s.causes));
    const index = $derived(shown.findIndex((e) => e.rank === s.rank));
    const entry = $derived(index >= 0 ? shown[index] : null);
    const selected = $derived(new Set(s.selection));
    // Les pages où la lecture n'a rien trouvé restent dans la liste, une ligne par suite de pages
    // vides : c'est là qu'un diagramme manqué s'ajoute.
    const pages = $derived.by(() => {
        /** @type {{page: number, to: number, entries: SheetEntry[]}[]} */
        const out = [];
        for (const e of shown) {
            const last = out[out.length - 1];
            if (last && last.page === e.page) last.entries.push(e);
            else out.push({ page: e.page, to: e.page, entries: [e] });
        }
        if (!s.sheet.some((e) => e.rect)) return out;
        const read = new Set(s.sheet.map((e) => e.page));
        /** @type {{page: number, to: number, entries: SheetEntry[]}[]} */
        const empty = [];
        for (let p = 1; p <= lastPage; p++) {
            if (read.has(p)) continue;
            const last = empty[empty.length - 1];
            if (last && last.to === p - 1) last.to = p;
            else empty.push({ page: p, to: p, entries: [] });
        }
        return [...out, ...empty].sort((a, b) => a.page - b.page);
    });
    // La dernière page du document : celle où la lecture s'est arrêtée si elle est partielle,
    // sinon la dernière du relevé ; les pages vides qui suivent la dernière entrée y comptent.
    const lastPage = $derived.by(() => {
        const read = s.sheet.length > 0 ? s.sheet[s.sheet.length - 1].page : 1;
        try {
            return Math.max(read, JSON.parse(s.releve || '{}').document?.pages ?? 0, s.summary?.partial?.of ?? 0);
        } catch {
            return read;
        }
    });
    // Le plateau redessiné suit le sens de jeu du document : ses plateaux de sortie du côté du
    // jan du joueur du bas.
    // Une entrée sans position (zone non lue) part de la position de départ sous le contexte par
    // défaut du document : moins de pions à déplacer qu'un plateau vide.
    const defaultsContext = $derived.by(() => {
        try {
            return JSON.parse(s.releve || '{}').document?.defaults?.context || DEFAULT_CONTEXT;
        } catch {
            return DEFAULT_CONTEXT;
        }
    });

    const orientation = $derived.by(() => {
        try {
            const doc = JSON.parse(s.releve || '{}').document ?? {};
            const home = doc.defaults?.direction?.home || doc.profile?.home;
            return home === 'left' ? 'left' : 'right';
        } catch {
            return 'right';
        }
    });

    let editing = $state(false);
    let draft = $state('');
    let image = $state('');
    let svg = $state('');
    let input = $state(/** @type {HTMLInputElement|undefined} */ (undefined));
    /** @type {number|null} */
    let anchor = null;

    // La grille : des paires original + redessiné, Espace marque un écart, Entrée valide le
    // reste. Tirée d'une famille, c'est un échantillon : sans écart, la famille entière passe.
    /** @type {{ranks: number[], marked: number[], focus: number, sample: number[]|null}|null} */
    let grid = $state(null);
    const WIDE = '(min-width: 1600px)';
    let wide = $state(typeof window !== 'undefined' && !!window.matchMedia?.(WIDE).matches);
    const gridSize = $derived(wide ? 16 : 12);
    const cols = $derived(wide ? 4 : 3);
    const gridEntries = $derived.by(() => {
        if (!grid) return [];
        const by = new Map(s.sheet.map((e) => [e.rank, e]));
        return /** @type {SheetEntry[]} */ (grid.ranks.map((r) => by.get(r)).filter(Boolean));
    });

    $effect(() => {
        const mq = window.matchMedia?.(WIDE);
        if (!mq) return;
        const on = () => (wide = mq.matches);
        mq.addEventListener?.('change', on);
        return () => mq.removeEventListener?.('change', on);
    });

    // La règle de la dernière correction, dite par sa valeur : « videau 2 (bas) », « figure = 6 ».
    /** @param {{field: string, value: string}} rule */
    function ruleLabel(rule) {
        if (rule.field === 'point') return $t('documentImport.sheet.ruleFigure', { n: rule.value });
        const [v, o] = rule.value.split(':');
        const owner = o === '1' ? 'bottom' : o === '-1' ? 'top' : 'centre';
        return $t('documentImport.sheet.ruleCube', { value: 2 ** Number(v || 0), owner: $t(`documentImport.sheet.owner.${owner}`) });
    }
    const replayRules = $derived(s.replay ? s.replay.rules.map(ruleLabel).join(', ') : '');
    // Les pages touchées par la règle, chacune menant à sa première entrée changée.
    const replayPages = $derived.by(() => {
        if (!s.replay) return [];
        const by = new Map(s.sheet.map((e) => [e.rank, e.page]));
        /** @type {{page: number, rank: number}[]} */
        const out = [];
        for (const c of s.replay.changes) {
            const page = by.get(c.rank);
            if (page !== undefined && !out.some((p) => p.page === page)) out.push({ page, rank: c.rank });
        }
        return out;
    });
    const pageOf = $derived(new Map(s.sheet.map((e) => [e.rank, e.page])));
    /** @param {SheetEntry} e */
    const replayedFrom = (e) => (e.replayed?.length ? e.replayed[e.replayed.length - 1].from : 0);
    // Les valeurs posées par les rejeux : sur une entrée sans position, c'est leur seule lecture.
    /** @param {SheetEntry} e */
    const replayedValues = (e) =>
        (e.replayed ?? [])
            .flatMap((m) => m.values)
            .map((v) => (v.field === 'point' ? `${v.point} : ${ruleLabel(v)}` : ruleLabel(v)))
            .join(', ');

    /** @param {string} f */
    function filterLabel(f) {
        return $t(`documentImport.sheet.filter.${f}`);
    }

    // La vignette de l'entrée montrée, servie avant celles de la liste ; une réponse arrivée
    // après un changement d'entrée est ignorée.
    $effect(() => {
        const e = entry;
        image = '';
        if (!e) return;
        let live = true;
        diagramImage(e, true).then((url) => {
            if (live) image = url;
        });
        return () => {
            live = false;
        };
    });

    // Échap annule la correction, quitte la grille ou vide la sélection, et rien d'autre : sans
    // ces entrées, il atteindrait Modal.svelte et fermerait l'assistant.
    $effect(() => {
        if (editing) return closeOnEscape(stopEdit);
    });
    $effect(() => {
        if (grid) return closeOnEscape(closeGrid);
    });
    $effect(() => {
        if (s.selection.length > 0 && !editing && !grid) return closeOnEscape(() => setSheetSelection([]));
    });

    // Le champ ou le plateau qui avait le focus disparaît avec la correction : la planche le
    // reprend, pour que ses touches et l'Échap de la modale lui parviennent encore.
    let box = $state(/** @type {HTMLElement|undefined} */ (undefined));
    function stopEdit() {
        editing = false;
        queueMicrotask(() => box?.focus());
    }

    /** @param {string} xgid */
    const withPrefix = (xgid) => (/^XGID=/i.test(xgid) ? xgid : `XGID=${xgid}`);

    // Pendant la frappe dans le champ, le plateau le suit sans le réécrire : il ne renvoie son XGID
    // que pour un geste au plateau.
    /** @param {string} xgid */
    function boardEdited(xgid) {
        if (input && document.activeElement === input) return;
        draft = withPrefix(xgid);
    }

    $effect(() => {
        if (editing) return;
        const xgid = entry?.position ?? '';
        const side = orientation;
        let live = true;
        positionOfXGID(xgid).then((pos) => {
            if (!live) return;
            svg = pos ? renderPositionSVG(pos, { width: 360, height: 263, orientation: side }) : '';
        });
        return () => {
            live = false;
        };
    });

    // Changer d'entrée abandonne une correction non écrite ; une erreur rendue par Go, non.
    let shownRank = 0;
    $effect(() => {
        const r = s.rank;
        if (r !== shownRank) {
            shownRank = r;
            editing = false;
        }
        if (s.editRank && s.editRank === r && entry?.rank === r) {
            clearEditRank();
            startEdit();
        }
    });

    function startEdit() {
        if (!entry) return;
        draft = withPrefix(entry.position || `${STARTING_BOARD}:${defaultsContext}`);
        editing = true;
        queueMicrotask(() => input?.focus());
    }

    async function writeCorrection() {
        if (!entry) return;
        if (await correctEntry(entry.rank, draft)) stopEdit();
    }

    function toggle() {
        if (entry) verifyEntry(entry.rank, !entry.verified);
    }

    function toggleReject() {
        if (!entry) return;
        setVerdicts([{ rank: entry.rank, verdict: entry.rejected ? '' : 'rejected' }], { advanceFrom: entry.rejected ? 0 : entry.rank });
    }

    function withdraw() {
        if (entry) setVerdicts([{ rank: entry.rank, verdict: '' }]);
    }

    /**
     * Le verdict donné à la sélection, en une écriture.
     * @param {Verdict} verdict
     */
    function judgeSelection(verdict) {
        setVerdicts(
            s.selection.map((rank) => ({ rank, verdict })),
            { mass: true }
        );
    }

    /**
     * @param {SheetEntry} e
     * @param {MouseEvent} event
     */
    function clickCell(e, event) {
        const picked = modifierSelect(shown, (x) => x.rank, selected, anchor, e, event, s.rank || null);
        if (picked) {
            anchor = picked.anchor;
            setSheetSelection(shown.filter((x) => picked.keys.has(x.rank)).map((x) => x.rank));
        } else {
            anchor = e.rank;
            setSheetSelection([]);
        }
        showSheetEntry(e.rank);
        box?.focus();
    }

    function selectAll() {
        setSheetSelection(shown.map((e) => e.rank));
    }

    /** G : la grille à partir de l'entrée montrée, sur les entrées sous les filtres. */
    function openGrid() {
        const from = Math.max(0, index);
        grid = { ranks: shown.slice(from, from + gridSize).map((e) => e.rank), marked: [], focus: 0, sample: null };
    }

    // La famille d'un échantillon : ce qui reste à traiter dans la sélection, ou sous les filtres.
    const family = $derived(s.selection.length > 1 ? shown.filter((e) => selected.has(e.rank) && toTreat(e)) : shown.filter(toTreat));

    /** S : un échantillon tiré au hasard dans la famille, montré en grille. */
    function openSample() {
        if (family.length === 0) return;
        const drawn = drawSample(family, sampleSize(family.length));
        grid = { ranks: drawn.map((e) => e.rank), marked: [], focus: 0, sample: family.map((e) => e.rank) };
    }

    function closeGrid() {
        grid = null;
        queueMicrotask(() => box?.focus());
    }

    function toggleMark() {
        if (!grid) return;
        const r = grid.ranks[grid.focus];
        if (r === undefined) return;
        grid.marked = grid.marked.includes(r) ? grid.marked.filter((x) => x !== r) : [...grid.marked, r];
    }

    /**
     * Entrée : le reste de la grille est vérifié. Dans un échantillon sans écart, le reste de la
     * famille passe en « validé par échantillon » ; un écart laisse la famille à vérifier, ses
     * écarts sélectionnés.
     */
    async function validateGrid() {
        if (!grid) return;
        const g = $state.snapshot(grid);
        /** @type {EntryVerdict[]} */
        const verdicts = gridEntries.filter((e) => !g.marked.includes(e.rank) && (toTreat(e) || e.sampled)).map((e) => ({ rank: e.rank, verdict: 'verified' }));
        if (g.sample && g.marked.length === 0) {
            const drawn = new Set(g.ranks);
            for (const r of g.sample) if (!drawn.has(r)) verdicts.push({ rank: r, verdict: 'sampled' });
        }
        if (!(await setVerdicts(verdicts, { mass: true }))) return;
        if (g.sample || g.marked.length > 0) {
            closeGrid();
            if (g.marked.length > 0) {
                setSheetSelection(g.marked);
                showSheetEntry(g.marked[0]);
            }
            return;
        }
        // La grille suivante reprend après la dernière paire montrée.
        const last = g.ranks[g.ranks.length - 1];
        const after = shown.filter((e) => e.rank > last);
        if (after.length === 0) closeGrid();
        else grid = { ranks: after.slice(0, gridSize).map((e) => e.rank), marked: [], focus: 0, sample: null };
    }

    /** @param {number} delta */
    function moveGrid(delta) {
        if (grid) grid.focus = Math.min(grid.ranks.length - 1, Math.max(0, grid.focus + delta));
    }

    /**
     * @param {KeyboardEvent} event
     * @returns {boolean} la touche est prise par la grille
     */
    function gridKey(event) {
        if (event.key === ' ') toggleMark();
        else if (event.key === 'Enter') validateGrid();
        else if (isBareLetter(event, 'g')) closeGrid();
        else if (event.key === 'ArrowRight' || isBareLetter(event, 'j')) moveGrid(1);
        else if (event.key === 'ArrowLeft' || isBareLetter(event, 'k')) moveGrid(-1);
        else if (event.key === 'ArrowDown') moveGrid(cols);
        else if (event.key === 'ArrowUp') moveGrid(-cols);
        else return false;
        return true;
    }

    // Un bouton ou une case cliqués dans la planche lui rendent le focus, sauf si le geste en a
    // donné un à un champ (Éditer).
    /** @param {MouseEvent} e */
    function keepFocus(e) {
        if (!(e.target instanceof Element) || !e.target.closest('button, input[type="checkbox"]')) return;
        queueMicrotask(() => {
            const a = document.activeElement;
            if (!(a instanceof HTMLInputElement && a.type !== 'checkbox')) box?.focus();
        });
    }

    /** Rend le focus à la planche : un bouton cliqué, ou disparu, ne doit pas emporter ses touches. */
    export function focus() {
        box?.focus();
    }

    /** @param {KeyboardEvent} event */
    export function handleKey(event) {
        if (busy || event.target instanceof HTMLInputElement || event.target instanceof HTMLTextAreaElement) return;
        const mod = (event.ctrlKey || event.metaKey) && !event.altKey;
        const many = s.selection.length > 1;
        let done = true;
        if (mod && isLetter(event, 'z')) undoSheet();
        else if (mod && isLetter(event, 'a') && !grid && !editing) selectAll();
        else if (grid) done = gridKey(event);
        else if (editing && event.key === 'Enter') writeCorrection();
        else if (editing && isBareLetter(event, 'e')) input?.focus();
        else if (isBareLetter(event, 'v') || event.key === ' ') many ? judgeSelection('verified') : toggle();
        else if (isBareLetter(event, 'r')) many ? judgeSelection('rejected') : toggleReject();
        else if (isBareLetter(event, 'u')) many ? judgeSelection('') : withdraw();
        else if (isBareLetter(event, 'e')) startEdit();
        else if (isBareLetter(event, 'n')) moveToTreat();
        else if (isBareLetter(event, 'f') && s.replay?.changes.length) replayFamily();
        else if (isBareLetter(event, 'g')) openGrid();
        else if (isBareLetter(event, 's')) openSample();
        else if (isBareLetter(event, 'j') || event.key === 'ArrowDown' || event.key === 'ArrowRight') moveSheet(1);
        else if (isBareLetter(event, 'k') || event.key === 'ArrowUp' || event.key === 'ArrowLeft') moveSheet(-1);
        else if (event.key === 'Home') moveSheetEdge('first');
        else if (event.key === 'End') moveSheetEdge('last');
        else done = false;
        if (done) {
            event.preventDefault();
            event.stopPropagation();
        }
    }

    /** @param {KeyboardEvent} event */
    function inputKey(event) {
        if (event.key === 'Enter') {
            event.preventDefault();
            writeCorrection();
        }
    }

    /** @param {KeyboardEvent & {currentTarget: HTMLInputElement}} event */
    function pageKey(event) {
        if (event.key !== 'Enter') return;
        event.preventDefault();
        const n = Number(event.currentTarget.value);
        if (Number.isInteger(n) && n > 0) jumpToPage(n);
        event.currentTarget.value = '';
        box?.focus();
    }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<section class="sheet" data-testid="document-sheet" tabindex="-1" role="group" bind:this={box} onclick={keepFocus}>
    <div class="sheet-filters" role="group">
        {#if s.summary?.partial}
            <span class="sheet-partial" data-testid="document-sheet-partial" title={$t('documentImport.partialTitle')}
                >⏸ {$t('documentImport.partial', { pages: s.summary.partial.pages, of: s.summary.partial.of })}</span
            >
        {/if}
        <button
            type="button"
            class="sheet-filter"
            class:active={s.filters.length === 0}
            aria-pressed={s.filters.length === 0}
            data-testid="document-sheet-filter-all"
            onclick={() => setSheetFilters([])}>{$t('documentImport.sheet.all')} {s.sheet.length}</button
        >
        {#each SHEET_FILTERS as f (f)}
            {#if counts[f] > 0 || f === 'to-verify' || f === 'verified'}
                <button
                    type="button"
                    class="sheet-filter"
                    class:active={s.filters.includes(f)}
                    aria-pressed={s.filters.includes(f)}
                    data-testid="document-sheet-filter-{f}"
                    disabled={counts[f] === 0}
                    onclick={() => toggleSheetFilter(f)}><span class="dot {f}" aria-hidden="true"></span>{filterLabel(f)} {counts[f]}</button
                >
            {/if}
        {/each}
    </div>
    {#if causes.length > 0}
        <div class="sheet-filters" role="group">
            {#each causes as [c, n] (c)}
                <button
                    type="button"
                    class="sheet-cause"
                    class:active={s.causes.includes(c)}
                    aria-pressed={s.causes.includes(c)}
                    disabled={n === 0 && !s.causes.includes(c)}
                    data-testid="document-sheet-cause-{c}"
                    onclick={() => toggleSheetCause(c)}>{fieldLabel(c)} {n}</button
                >
            {/each}
        </div>
    {/if}
    <div class="sheet-body">
        <div class="sheet-list" class:hidden={!!grid} data-testid="document-sheet-list">
            {#each pages as g (g.page)}
                <div class="sheet-page">
                    <span class="sheet-page-no" class:sheet-page-empty={g.entries.length === 0} data-testid="document-sheet-page-{g.page}"
                        >p. {g.page}{#if g.to > g.page}–{g.to}{/if}{#if g.entries.length === 0 || g.entries.some((e) => e.rect)}<button
                                type="button"
                                class="sheet-page-add"
                                data-testid="document-sheet-add-{g.page}"
                                title={$t('documentImport.add.start')}
                                aria-label={$t('documentImport.add.start')}
                                onclick={() => startAdding(g.page)}>+</button
                            >{/if}</span
                    >
                    <div class="sheet-cells">
                        {#each g.entries as e (e.rank)}
                            <DocumentSheetCell entry={e} current={e.rank === s.rank} selected={selected.has(e.rank)} stateLabel={filterLabel(sheetCategory(e))} onclick={(ev) => clickCell(e, ev)} />
                        {/each}
                    </div>
                </div>
            {/each}
        </div>
        <div class="sheet-main">
            <div class="sheet-nav">
                <button type="button" data-testid="document-sheet-prev" disabled={index <= 0} onclick={() => moveSheet(-1)} title="K">‹</button>
                {#if entry}
                    <strong data-testid="document-sheet-reference">{entry.reference}</strong>
                    <span class="sheet-index" data-testid="document-sheet-index">{index + 1} / {shown.length} · p. {entry.page}</span>
                {/if}
                <button type="button" data-testid="document-sheet-next" disabled={index >= shown.length - 1} onclick={() => moveSheet(1)} title="J">›</button>
                <button type="button" data-testid="document-sheet-to-treat" disabled={!shown.some(toTreat)} onclick={() => moveToTreat()}>{$t('documentImport.sheet.next')} <kbd>N</kbd></button>
                <label class="sheet-jump">
                    p.
                    <input type="number" min="1" max={lastPage} data-testid="document-sheet-page" onkeydown={pageKey} />
                </label>
                <label>
                    <input type="checkbox" data-testid="document-sheet-advance" checked={s.advance} onchange={(e) => setSheetAdvance(e.currentTarget.checked)} />
                    {$t('documentImport.sheet.advance')}
                </label>
            </div>
            {#if s.selection.length > 1 || s.undo || s.replay}
                <div class="sheet-bar" data-testid="document-sheet-mass">
                    {#if s.selection.length > 1}
                        <span data-testid="document-sheet-selection">{$t('documentImport.sheet.selected', { n: s.selection.length })}</span>
                        <button type="button" data-testid="document-sheet-mass-verify" disabled={busy} onclick={() => judgeSelection('verified')}
                            >{$t('documentImport.sheet.verify')} <kbd>V</kbd></button
                        >
                        <button type="button" data-testid="document-sheet-mass-unverify" disabled={busy} onclick={() => judgeSelection('')}>{$t('documentImport.sheet.withdraw')} <kbd>U</kbd></button>
                        <button type="button" data-testid="document-sheet-mass-reject" disabled={busy} onclick={() => judgeSelection('rejected')}
                            >{$t('documentImport.sheet.reject')} <kbd>R</kbd></button
                        >
                    {/if}
                    {#if s.replay}
                        <button type="button" data-testid="document-sheet-replay" disabled={busy || s.replay.changes.length === 0} onclick={() => replayFamily()}
                            >{$t('documentImport.sheet.replay', { rule: replayRules, n: s.replay.changes.length, family: s.replay.family })} <kbd>F</kbd></button
                        >
                        {#if s.replay.unread > 0}<span data-testid="document-sheet-replay-unread">{$t('documentImport.sheet.replayUnread', { n: s.replay.unread })}</span>{/if}
                        {#if s.replay.judged > 0}<span data-testid="document-sheet-replay-judged">{$t('documentImport.sheet.replayJudged', { n: s.replay.judged })}</span>{/if}
                        <button type="button" class="sheet-link" data-testid="document-sheet-replay-source" onclick={() => s.replay && showSheetEntry(s.replay.rank)}
                            >{$t('documentImport.sheet.replayFrom', { page: pageOf.get(s.replay.rank) ?? '?' })}</button
                        >
                        {#each replayPages as p (p.page)}
                            <button type="button" class="sheet-link" data-testid="document-sheet-replay-page-{p.page}" onclick={() => showSheetEntry(p.rank)}>p. {p.page}</button>
                        {/each}
                    {/if}
                    {#if s.undo}
                        <button type="button" data-testid="document-sheet-undo" disabled={busy} onclick={() => undoSheet()}
                            >{$t('documentImport.sheet.undo', { n: s.undo.changes?.length || s.undo.verdicts.length })} <kbd>Ctrl+Z</kbd></button
                        >
                    {/if}
                </div>
            {/if}
            {#if grid}
                <div class="sheet-bar">
                    {#if grid.sample}
                        <strong data-testid="document-sheet-sample">{$t('documentImport.sheet.sampleOf', { k: grid.ranks.length, n: grid.sample.length })}</strong>
                    {/if}
                    <span data-testid="document-sheet-marked">{$t('documentImport.sheet.marked', { n: grid.marked.length })} <kbd>Space</kbd></span>
                    <button type="button" class="primary" data-testid="document-sheet-grid-validate" disabled={busy} onclick={validateGrid}
                        >{$t('documentImport.sheet.validateRest')} <kbd>↵</kbd></button
                    >
                    <button type="button" data-testid="document-sheet-grid-close" onclick={closeGrid}>{$t('common.close')} <kbd>Esc</kbd></button>
                </div>
                <div class="sheet-grid" style="grid-template-columns: repeat({cols}, 1fr)" data-testid="document-sheet-grid">
                    {#each gridEntries as e, i (e.rank)}
                        <DocumentSheetCell
                            entry={e}
                            board
                            {orientation}
                            current={i === grid.focus}
                            marked={grid.marked.includes(e.rank)}
                            stateLabel={filterLabel(sheetCategory(e))}
                            onclick={() => {
                                if (!grid) return;
                                grid.focus = i;
                                toggleMark();
                            }}
                        />
                    {/each}
                </div>
            {:else if entry}
                <div class="sheet-boards">
                    <figure class="sheet-origin">
                        {#if image}
                            <img src={image} alt={entry.reference} data-testid="document-sheet-image" />
                        {:else}
                            <div class="sheet-noimage" data-testid="document-sheet-noimage">—</div>
                        {/if}
                    </figure>
                    {#if editing}
                        <figure class="sheet-read editing" data-testid="document-sheet-editor">
                            <PositionEditor xgid={draft} {orientation} label={$t('documentImport.sheet.editor')} onchange={boardEdited} />
                        </figure>
                    {:else}
                        <figure class="sheet-read" class:doubt={doubtsOf(entry).length > 0 && toTreat(entry)} class:rejected={entry.rejected} data-testid="document-sheet-board">
                            <!-- eslint-disable-next-line svelte/no-at-html-tags -- SVG rendu par diagramService depuis une position, sans texte venu du document -->
                            {#if svg}{@html svg}{:else}<div class="sheet-noimage">?</div>{/if}
                        </figure>
                    {/if}
                </div>
                <p class="sheet-line" data-testid="document-sheet-state">
                    <span class="dot {sheetCategory(entry)}" aria-hidden="true"></span>{filterLabel(sheetCategory(entry))}
                    {#if replayedFrom(entry)}
                        {@const from = replayedFrom(entry)}
                        <button type="button" class="sheet-replayed" data-testid="document-sheet-replayed" title={replayedValues(entry)} onclick={() => showSheetEntry(from)}
                            >↻ {$t('documentImport.sheet.replayed', { page: pageOf.get(from) ?? '?' })}</button
                        >
                    {/if}
                </p>
                {#if doubtsOf(entry).length > 0}
                    <p class="sheet-line" data-testid="document-sheet-fields">
                        {#each doubtsOf(entry) as f, i (f)}<mark class="sheet-field" title={entry.reasons?.[f] ?? ''} data-testid="document-sheet-field-{f}">{fieldLabel(f)}</mark>{i <
                            doubtsOf(entry).length - 1
                                ? ', '
                                : ''}{/each}
                    </p>
                {/if}
                {#if editing}
                    <input class="sheet-xgid" type="text" data-testid="document-sheet-xgid" bind:this={input} bind:value={draft} onkeydown={inputKey} spellcheck="false" />
                {/if}
                <div class="sheet-bar">
                    <button type="button" class="primary" data-testid="document-sheet-verify" disabled={busy || !entry.position} onclick={toggle}>
                        {entry.verified ? $t('documentImport.sheet.unverify') : $t('documentImport.sheet.verify')} <kbd>V</kbd>
                    </button>
                    {#if editing}
                        <button type="button" data-testid="document-sheet-write" disabled={busy} onclick={writeCorrection}>{$t('documentImport.sheet.write')} <kbd>↵</kbd></button>
                        <button type="button" data-testid="document-sheet-cancel-edit" onclick={stopEdit}>{$t('common.cancel')} <kbd>Esc</kbd></button>
                    {:else}
                        <button type="button" data-testid="document-sheet-edit" disabled={busy} onclick={startEdit}>{$t('documentImport.sheet.edit')} <kbd>E</kbd></button>
                        <button type="button" data-testid="document-sheet-reject" disabled={busy} onclick={toggleReject}
                            >{entry.rejected ? $t('documentImport.sheet.unreject') : $t('documentImport.sheet.reject')} <kbd>R</kbd></button
                        >
                    {/if}
                </div>
            {/if}
            {#if !grid}
                <div class="sheet-bar">
                    <button type="button" data-testid="document-sheet-grid-open" disabled={shown.length === 0} onclick={openGrid}>{$t('documentImport.sheet.grid')} <kbd>G</kbd></button>
                    <button type="button" data-testid="document-sheet-sample-open" disabled={busy || family.length === 0} onclick={openSample}
                        >{$t('documentImport.sheet.sample', { k: sampleSize(family.length), n: family.length })} <kbd>S</kbd></button
                    >
                </div>
            {/if}
        </div>
    </div>
</section>

<style>
    .sheet {
        outline: none;
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
        flex: 1;
        min-height: 0;
    }
    .sheet-partial {
        align-self: center;
        color: var(--color-danger);
        font-weight: 600;
        white-space: nowrap;
    }
    .sheet-filters {
        display: flex;
        flex-wrap: wrap;
        gap: var(--space-1);
    }
    .sheet-link {
        border: none;
        background: none;
        padding: 0 var(--space-1);
        text-decoration: underline;
        cursor: pointer;
    }
    .sheet-replayed {
        margin-left: var(--space-2);
        padding: 0 var(--space-1);
        font-size: var(--font-size-small);
    }
    .sheet-field[title]:not([title='']) {
        cursor: help;
    }
    .sheet-filter.active,
    .sheet-cause.active {
        font-weight: 600;
        border-color: var(--color-text);
    }
    .sheet-body {
        display: flex;
        gap: var(--space-2);
        align-items: stretch;
        flex: 1;
        min-height: 0;
    }
    .sheet-list {
        flex: 0 0 220px;
        overflow-y: auto;
        border-right: 1px solid var(--color-border);
        padding-right: var(--space-1);
    }
    .sheet-page-add {
        margin-left: var(--space-1);
        padding: 0 var(--space-1);
        line-height: 1;
    }
    .sheet-list.hidden {
        display: none;
    }
    .sheet-page-no {
        color: var(--color-text-muted);
        font-size: var(--font-size-small);
    }
    .sheet-page-empty {
        font-style: italic;
    }
    .sheet-cells {
        display: flex;
        flex-wrap: wrap;
        gap: 2px;
        margin-bottom: var(--space-1);
    }
    .sheet-main {
        flex: 1 1 auto;
        min-width: 0;
        min-height: 0;
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
    }
    .sheet-nav,
    .sheet-bar {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-2);
    }
    .sheet-jump input {
        width: 5em;
    }
    .sheet-index {
        color: var(--color-text-muted);
    }
    .sheet-grid {
        display: grid;
        gap: var(--space-1);
        flex: 1;
        min-height: 0;
        overflow-y: auto;
        align-content: start;
    }
    /* The two boards stay side by side and shrink to the height left. */
    .sheet-boards {
        display: flex;
        flex-wrap: nowrap;
        gap: var(--space-2);
        align-items: stretch;
        flex: 1;
        min-height: 0;
    }
    .sheet-boards figure {
        margin: 0;
        flex: 1 1 0;
        min-width: 0;
        min-height: 0;
        max-width: 560px;
    }
    .sheet-origin {
        display: flex;
    }
    .sheet-origin img {
        width: 100%;
        height: 100%;
        object-fit: contain;
        object-position: left top;
        display: block;
        min-height: 0;
    }
    .sheet-read {
        border: 2px solid transparent;
    }
    .sheet-read.editing {
        border-color: var(--color-text);
    }
    .sheet-read.doubt {
        border-color: var(--color-danger);
    }
    .sheet-read.rejected {
        opacity: 0.35;
    }
    /* The board is sized by its figure (container units): the drawing keeps its ratio and
       takes the width or the height left, whichever is smaller. */
    .sheet-read {
        box-sizing: border-box;
        container-type: size;
        overflow: hidden;
    }
    .sheet-read :global(svg) {
        width: min(100cqw, 100cqh * 360 / 263);
        height: auto;
        aspect-ratio: 360 / 263;
        display: block;
    }
    /* The editor's counts sit under its drawing. */
    .sheet-read.editing :global(svg) {
        width: min(100cqw, (100cqh - 3em) * 360 / 263);
    }
    .sheet-noimage {
        display: flex;
        align-items: center;
        justify-content: center;
        aspect-ratio: 360 / 263;
        border: 1px dashed var(--color-border);
        color: var(--color-text-muted);
    }
    .sheet-line {
        margin: 0;
    }
    .sheet-field {
        background: none;
        color: var(--color-danger, inherit);
        font-weight: 600;
    }
    .sheet-xgid {
        font-family: var(--font-mono, monospace);
        width: 100%;
    }
    .dot {
        display: inline-block;
        box-sizing: border-box;
        width: 10px;
        height: 10px;
        border-radius: 50%;
        margin-right: 4px;
        background: var(--color-text-muted);
    }
    .dot.sure {
        background: var(--color-primary);
    }
    .dot.verified {
        background: var(--color-primary);
        box-shadow: 0 0 0 2px var(--color-primary);
    }
    .dot.complete {
        background: var(--color-surface-alt);
        border: 2px solid var(--color-primary);
    }
    .dot.to-verify {
        background: var(--color-text-muted);
    }
    .dot.uncertain {
        background: var(--color-danger);
    }
    .dot.sampled {
        background: transparent;
        border: 2px dashed var(--color-primary);
    }
    .dot.rejected {
        background: var(--color-text);
    }
    kbd {
        opacity: 0.7;
    }
</style>
