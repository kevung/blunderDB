<script>
    // La planche de vérification : à gauche, les vignettes de tous les diagrammes, par page,
    // chacune avec la pastille de son état ; à droite, le diagramme courant à côté du plateau
    // redessiné dans le même sens, ou la grille qui en compare plusieurs d'un coup. Chaque
    // verdict, seul ou en lot, est écrit dans le Relevé par Go (SetDocumentVerdicts).
    import { untrack } from 'svelte';
    import { t } from '../i18n';
    import { documentImportStore, sheetCategory, shownEntries, toTreat, sampleSize, SHEET_GROUPS, groupOfFilters } from '../stores/documentImportStore.js';
    import {
        verifyEntry,
        setVerdicts,
        undoSheet,
        correctEntry,
        replayFamily,
        setSheetFilters,
        toggleSheetCause,
        moveSheet,
        moveSheetEdge,
        moveToTreat,
        jumpToPage,
        showSheetEntry,
        setSheetSelection,
        setSheetAdvance,
        setContext,
        drawSample,
        diagramImage,
        startAdding,
        clearEditRank
    } from '../services/documentImportService.js';

    // Position de départ (plateau XGID) et contexte money sans dés, bas au trait, videau centré.
    const STARTING_BOARD = '-b----E-C---eE---c-e----B-';
    const DEFAULT_CONTEXT = '0:0:1:00:0:0:0:0:10';
    import { modifierSelect } from '../utils/multiSelect.js';
    import { trackSize } from '../utils/trackWidth.js';
    import { isBareLetter, isLetter } from '../utils/keys.js';
    import { closeOnEscape } from '../services/escapeService.js';
    import PositionEditor from './PositionEditor.svelte';
    import DocumentSheetCell from './DocumentSheetCell.svelte';
    import DocumentContextFields from './DocumentContextFields.svelte';
    import { parseContext, patchXgid, checkerTotals, scoreField, awayOf } from '../utils/xgidContext.js';
    import { initialKeyState, feedKey, cycleCube, fixOf, causeQueue, nextInQueue, captionProposal } from '../utils/documentSheetKeys.js';

    /** @typedef {import('../stores/documentImportStore.js').SheetEntry} SheetEntry */
    /** @typedef {import('../stores/documentImportStore.js').Verdict} Verdict */
    /** @typedef {import('../stores/documentImportStore.js').EntryVerdict} EntryVerdict */

    /** @type {{ fieldLabel: (f: string) => string, busy?: boolean, toolbarEnd?: import('svelte').Snippet }} */
    let { fieldLabel, busy = false, toolbarEnd } = $props();

    const s = $derived($documentImportStore);
    // Chaque filtre compte les entrées de ses compteurs (SHEET_GROUPS).
    const GROUPS = /** @type {(keyof typeof SHEET_GROUPS)[]} */ (['to-verify', 'verified', 'unseen', 'rejected']);
    const counts = $derived.by(() => {
        /** @type {Record<string, number>} */
        const c = Object.fromEntries(GROUPS.map((g) => [g, 0]));
        for (const e of s.sheet) {
            const k = sheetCategory(e);
            const g = GROUPS.find((x) => SHEET_GROUPS[x].includes(k));
            if (g) c[g]++;
        }
        return c;
    });
    const activeGroup = $derived(groupOfFilters(s.filters));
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

    let image = $state('');
    // La vue : une entrée à la fois (la grille en est une variante), ou un champ sur toutes ses
    // entrées douteuses.
    /** @type {'one'|'field'} */
    let view = $state('one');
    // The editor's box, measured in its own CSS pixels: container units (cqw/cqh) are scaled a second
    // time by the interface `zoom` in WebKitGTK, which drew the board taller than its box.
    let editorBox = $state({ w: 0, h: 0 });
    // Under this height the page list draws one line per page, with smaller thumbnails.
    const COMPACT_LIST = 600;
    let listCompact = $state(false);
    /** @type {number|null} */
    let anchor = null;

    // La grille : des paires original + redessiné, Espace marque un écart, Entrée valide le
    // reste. Tirée d'une famille, c'est un échantillon : sans écart, la famille entière passe.
    let grid = $state(/** @type {{ranks: number[], marked: number[], focus: number, sample: number[]|null}|null} */ (null));
    const WIDE = '(min-width: 1600px)';
    let wide = $state(typeof window !== 'undefined' && !!window.matchMedia?.(WIDE).matches);
    const cols = $derived(wide ? 4 : 3);
    // As many rows as the grid's height holds without scrolling, measured in its own CSS pixels
    // (viewport and container units are scaled twice by the interface zoom in WebKitGTK). Before
    // any measure, four rows.
    let rows = $state(4);
    const gridSize = $derived(cols * rows);
    const gridEntries = $derived.by(() => {
        if (!grid) return [];
        const by = new Map(s.sheet.map((e) => [e.rank, e]));
        return /** @type {SheetEntry[]} */ (grid.ranks.map((r) => by.get(r)).filter(Boolean));
    });

    // A resized grid keeps its first pair and takes as many after it as now fit. A sample is
    // drawn once and keeps its pairs: the grid scrolls for it.
    $effect(() => {
        const n = gridSize;
        untrack(() => {
            if (!grid || grid.sample) return;
            const from = shown.findIndex((e) => e.rank === grid?.ranks[0]);
            if (from < 0) return;
            const ranks = shown.slice(from, from + n).map((e) => e.rank);
            if (ranks.length === grid.ranks.length && ranks.every((r, i) => r === grid?.ranks[i])) return;
            grid.ranks = ranks;
            grid.marked = grid.marked.filter((r) => ranks.includes(r));
            grid.focus = Math.min(grid.focus, ranks.length - 1);
        });
    });

    /**
     * Reports how many rows of pairs the grid's height holds. Every pair has the same height (its
     * two halves keep the board's ratio), so the first one measures them all.
     * @param {HTMLElement} node
     */
    function fitRows(node) {
        if (typeof ResizeObserver === 'undefined') return;
        const measure = () => {
            const first = /** @type {HTMLElement|null} */ (node.firstElementChild);
            if (!first || first.offsetHeight === 0 || node.clientHeight === 0) return;
            const gap = parseFloat(getComputedStyle(node).rowGap) || 0;
            rows = Math.max(1, Math.floor((node.clientHeight + gap) / (first.offsetHeight + gap)));
        };
        const observer = new ResizeObserver(measure);
        observer.observe(node);
        const watchFirst = () => {
            if (node.firstElementChild) observer.observe(node.firstElementChild);
        };
        watchFirst();
        const children = new MutationObserver(() => (watchFirst(), measure()));
        children.observe(node, { childList: true });
        return {
            destroy: () => (observer.disconnect(), children.disconnect())
        };
    }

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
        if (grid) return closeOnEscape(closeGrid);
    });
    $effect(() => {
        if (s.selection.length > 0 && !grid) return closeOnEscape(() => setSheetSelection([]));
    });

    let box = $state(/** @type {HTMLElement|undefined} */ (undefined));

    /** @param {string} xgid */
    const withPrefix = (xgid) => (/^XGID=/i.test(xgid) ? xgid : `XGID=${xgid}`);
    /** @param {string} xgid */
    const bare = (xgid) => xgid.replace(/^XGID=/i, '');

    // La position lue, éditable en place : le brouillon part de la lecture (ou, sans position, de
    // la position de départ sous le contexte par défaut) et se réécrit à chaque geste ou champ.
    const base = $derived(entry ? withPrefix(entry.position || `${STARTING_BOARD}:${defaultsContext}`) : '');
    let draft = $derived(base);
    const dirty = $derived(!!entry && (!entry.position || bare(draft) !== bare(base)));
    const draftContext = $derived(parseContext(draft));
    const draftPatch = $derived(
        draftContext
            ? {
                  dice: draftContext.dice,
                  cube: `${draftContext.cube}:${draftContext.owner}`,
                  turn: String(draftContext.turn),
                  score: `${draftContext.bottom}:${draftContext.top}:${draftContext.crawford}:${draftContext.length}`
              }
            : {}
    );
    const totals = $derived(checkerTotals(draft));

    // Une entrée ajoutée sans position s'ouvre déjà éditable : la demande est simplement consommée.
    $effect(() => {
        if (s.editRank && s.editRank === s.rank) clearEditRank();
    });

    /** @param {string} xgid */
    function boardEdited(xgid) {
        draft = withPrefix(xgid);
    }

    /** @param {{dice?: string, cube?: string, turn?: string, score?: string}} p */
    function fieldsEdited(p) {
        draft = patchXgid(draft, p);
    }

    // Valider enregistre la lecture telle qu'elle est montrée : corrigée, elle passe par la
    // correction (et sa règle de rejeu) ; sinon, c'est un verdict. Le contexte changé par une
    // correction devient ce que « . » refait sur l'entrée suivante.
    async function validate() {
        if (!entry) return false;
        if (!dirty) return verifyEntry(entry.rank, !entry.verified);
        const before = entry.position ? patchOf(entry) : {};
        const fix = fixOf(before, draftPatch);
        const ok = await correctEntry(entry.rank, draft);
        if (ok && fix) lastFix = fix;
        return ok;
    }

    // La saisie à la chaîne (documentSheetKeys.js) : l'indicateur montre son mode ; la dernière
    // touche utile valide par les mêmes appels que la souris, puis passe à la suivante de la file.
    let keys = $state(initialKeyState());
    const MODE_LABEL = { dice: 'documentImport.sheet.keys.mode.dice', score: 'documentImport.sheet.keys.mode.score', page: 'documentImport.sheet.keys.mode.page' };
    /** @type {{cube?: string, turn?: string, score?: string}|null} */
    let lastFix = $state(null);
    // La file des entrées à traiter, par cause de doute : le même geste se répète.
    const QUEUE_ORDER = ['dice', 'cube', 'turn', 'score', 'checkers', 'pips', 'orientation', 'diagram', 'context'];
    const queue = $derived(causeQueue(shown.filter(toTreat), doubtsOf, QUEUE_ORDER));
    const queueAt = $derived(entry ? queue.entries.findIndex((e) => e.rank === entry.rank) : -1);
    const caption = $derived(entry && toTreat(entry) ? captionProposal(entry) : null);
    // Une autre entrée repart en mode dés, sans chiffre tapé.
    const shownRank = $derived(entry?.rank ?? 0);
    $effect(() => {
        void shownRank;
        keys = initialKeyState();
    });
    $effect(() => {
        if (keys.mode !== 'dice' || keys.typed) return closeOnEscape(() => (keys = initialKeyState()));
    });

    /** @param {{cube?: string, turn?: string, score?: string}} fix */
    function fixLabel(fix) {
        /** @type {string[]} */
        const out = [];
        if (fix.cube) out.push(ruleLabel({ field: 'cube', value: fix.cube }));
        if (fix.turn) out.push(`${fieldLabel('turn')} ${$t(`documentImport.sheet.owner.${fix.turn === '-1' ? 'top' : 'bottom'}`)}`);
        if (fix.score) {
            const a = awayOf(/** @type {any} */ (parseContext(`0:0:1:00:${fix.score}:10`)));
            out.push(a ? $t('documentImport.ctx.score', a) : $t('documentImport.ctx.money'));
        }
        return out.join(', ');
    }

    /** Valide l'entrée montrée et passe à la suivante de la file ; une entrée déjà vérifiée et inchangée reste vérifiée. */
    async function validateAndAdvance() {
        if (!entry) return;
        const next = nextInQueue(queue.entries, entry.rank);
        const ok = entry.verified && !dirty ? true : await validate();
        if (ok && s.advance && next) showSheetEntry(next.rank);
    }

    // P : le score de l'entrée montrée posé sur les entrées non jugées qui la suivent, jusqu'à la
    // fin de sa page ou jusqu'à la page tapée ; elles restent à vérifier.
    /** @param {number} page */
    function keepScore(page) {
        if (!entry || !draftPatch.score) return;
        const last = Math.max(entry.page, page || entry.page);
        const ranks = s.sheet.filter((e) => e.rank > entry.rank && e.page <= last && e.position && !e.verified && !e.sampled && !e.rejected).map((e) => e.rank);
        if (ranks.length > 0) setContext({ ranks, patch: { score: draftPatch.score }, verified: false });
    }

    /**
     * Une touche de la saisie à la chaîne ; faux quand elle n'en est pas.
     * @param {KeyboardEvent} event
     */
    function typingKey(event) {
        // Entrée sur un bouton qui a le focus reste à ce bouton.
        if (event.key === 'Enter' && event.target instanceof HTMLButtonElement) return false;
        const r = feedKey(keys, event);
        if (!r) return false;
        keys = r.state;
        const a = r.action;
        if (a.type === 'dice') {
            draft = patchXgid(draft, { dice: a.dice });
            validateAndAdvance();
        } else if (a.type === 'turn') draft = patchXgid(draft, { turn: draftPatch.turn === '-1' ? '1' : '-1' });
        else if (a.type === 'cube') draft = patchXgid(draft, { cube: cycleCube(draftPatch.cube ?? '0:0', a.step) });
        else if (a.type === 'score') draft = patchXgid(draft, { score: scoreField(a.away) });
        else if (a.type === 'page') keepScore(a.page);
        else if (a.type === 'redo') {
            if (!lastFix) return true;
            draft = patchXgid(draft, lastFix);
            validateAndAdvance();
        } else if (a.type === 'accept') validateAndAdvance();
        return true;
    }

    function toggle() {
        validate();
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
    async function judgeSelection(verdict) {
        const ranks = massRanks;
        const ok = await setVerdicts(
            ranks.map((rank) => ({ rank, verdict })),
            { mass: true }
        );
        if (ok && grid) grid.marked = grid.marked.filter((r) => !ranks.includes(r));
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
    // Several entries selected: the mass bar stands in for the one-entry editing rows, and the
    // boards keep the height.
    const manySelected = $derived(!grid && s.selection.length > 1);
    const allSelected = $derived(shown.length > 1 && s.selection.length === shown.length && shown.every((e) => selected.has(e.rank)));
    function toggleAll() {
        if (allSelected) setSheetSelection([]);
        else selectAll();
        box?.focus();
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
        if (busy || event.target instanceof HTMLInputElement || event.target instanceof HTMLTextAreaElement || event.target instanceof HTMLSelectElement) return;
        const mod = (event.ctrlKey || event.metaKey) && !event.altKey;
        const many = s.selection.length > 1;
        let done = true;
        if (mod && isLetter(event, 'z')) undoSheet();
        else if (mod && isLetter(event, 'a') && !grid) selectAll();
        else if (grid) done = gridKey(event);
        else if (view === 'one' && entry && !many && typingKey(event)) done = true;
        else if (isBareLetter(event, 'v') || event.key === ' ') many ? judgeSelection('verified') : toggle();
        else if (isBareLetter(event, 'r')) many ? judgeSelection('rejected') : toggleReject();
        else if (isBareLetter(event, 'u')) many ? judgeSelection('') : withdraw();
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

    /** @param {KeyboardEvent & {currentTarget: HTMLInputElement}} event */
    function pageKey(event) {
        if (event.key !== 'Enter') return;
        event.preventDefault();
        const n = Number(event.currentTarget.value);
        if (Number.isInteger(n) && n > 0) jumpToPage(n);
        event.currentTarget.value = '';
        box?.focus();
    }
    // La barre de masse : des champs « inchangés » posés sur la sélection, qui est validée.
    /** @type {{dice?: string, cube?: string, turn?: string, score?: string}} */
    let massPatch = $state({});
    const massEmpty = $derived(!massPatch.dice && !massPatch.cube && !massPatch.turn && !massPatch.score);
    // Dans la liste, la barre agit sur la sélection ; dans la grille, sur les vignettes marquées.
    const massRanks = $derived(grid ? [...grid.marked] : [...s.selection]);
    async function applySelection() {
        if (massEmpty) judgeSelection('verified');
        else {
            const ranks = massRanks;
            if (await setContext({ ranks, patch: $state.snapshot(massPatch), verified: true, mass: true })) {
                massPatch = {};
                if (grid) grid.marked = grid.marked.filter((r) => !ranks.includes(r));
            }
        }
    }

    // La vue Par champ : les entrées douteuses sur un champ, figées à l'ouverture pour que la ligne
    // validée à la saisie reste montrée, cochée.
    const BAND_FIELDS = ['dice', 'cube', 'turn', 'score'];
    let bandField = $state('dice');
    /** @type {number[]} */
    let bandRanks = $state([]);
    const bandCounts = $derived(Object.fromEntries(BAND_FIELDS.map((f) => [f, s.sheet.filter((e) => toTreat(e) && doubtsOf(e).includes(f)).length])));
    const bandRows = $derived.by(() => {
        const by = new Map(s.sheet.map((e) => [e.rank, e]));
        return /** @type {SheetEntry[]} */ (bandRanks.map((r) => by.get(r)).filter(Boolean));
    });
    /** @param {string} f */
    function openBand(f) {
        view = 'field';
        grid = null;
        bandField = f;
        bandRanks = s.sheet.filter((e) => toTreat(e) && e.position && doubtsOf(e).includes(f)).map((e) => e.rank);
        if (rangeFrom === 0) {
            rangeFrom = s.sheet[0]?.page ?? 1;
            rangeTo = lastPage;
        }
    }
    /** @param {SheetEntry} e */
    function patchOf(e) {
        const c = parseContext(e.position);
        if (!c) return {};
        return { dice: c.dice, cube: `${c.cube}:${c.owner}`, turn: String(c.turn), score: `${c.bottom}:${c.top}:${c.crawford}:${c.length}` };
    }
    /**
     * Une saisie complète dans la bande valide l'entrée avec son champ corrigé.
     * @param {SheetEntry} e
     * @param {{dice?: string, cube?: string, turn?: string, score?: string}} p
     */
    function bandEdited(e, p) {
        const f = /** @type {'dice'|'cube'|'turn'|'score'} */ (bandField);
        if (!p[f]) return;
        setContext({ ranks: [e.rank], patch: { [f]: p[f] }, verified: true });
    }
    /** @type {Record<string, string>} */
    let crops = $state({});
    $effect(() => {
        for (const e of bandRows) {
            if (crops[e.rank] !== undefined) continue;
            crops[e.rank] = '';
            diagramImage(e).then((url) => (crops[e.rank] = url));
        }
    });

    // Le contexte d'une plage de pages : corrige la lecture des entrées non jugées, qui restent à vérifier.
    let rangeFrom = $state(0);
    let rangeTo = $state(0);
    /** @type {{dice?: string, cube?: string, turn?: string, score?: string}} */
    let rangePatch = $state({});
    const rangeCount = $derived(s.sheet.filter((e) => e.page >= rangeFrom && e.page <= rangeTo && e.position && !e.verified && !e.sampled && !e.rejected).length);
    async function applyRange() {
        if (await setContext({ pages: [rangeFrom, rangeTo], patch: $state.snapshot(rangePatch), verified: false })) rangePatch = {};
    }

    /** « Modifier » le contexte par défaut : la plage couvre tout le document. */
    export function openRange() {
        rangeFrom = s.sheet[0]?.page ?? 1;
        rangeTo = lastPage;
        openBand(BAND_FIELDS.find((f) => bandCounts[f] > 0) ?? 'dice');
    }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<section class="sheet" data-testid="document-sheet" tabindex="-1" role="group" bind:this={box} onclick={keepFocus}>
    <div class="sheet-toolbar">
        <div class="sheet-filters" role="group">
            {#if s.summary?.partial}
                <span class="sheet-partial" data-testid="document-sheet-partial" title={$t('documentImport.partialTitle')}>
                    ⏸ {$t('documentImport.partial', { pages: s.summary.partial.pages, of: s.summary.partial.of })}
                </span>
            {/if}
            {#each GROUPS as g (g)}
                <button
                    type="button"
                    class="sheet-filter"
                    class:active={activeGroup === g}
                    aria-pressed={activeGroup === g}
                    data-testid="document-sheet-filter-{g}"
                    disabled={counts[g] === 0 && activeGroup !== g}
                    onclick={() => setSheetFilters([...SHEET_GROUPS[g]])}
                >
                    {$t(`documentImport.group.${g}`)}
                    {counts[g]}
                </button>
            {/each}
            <button
                type="button"
                class="sheet-filter"
                class:active={s.filters.length === 0}
                aria-pressed={s.filters.length === 0}
                data-testid="document-sheet-filter-all"
                onclick={() => setSheetFilters([])}
            >
                {$t('documentImport.group.all')}
                {s.sheet.length}
            </button>
            {#if causes.length > 0}
                <span class="sheet-sep" aria-hidden="true"></span>
                <span class="sheet-muted">{$t('documentImport.doubtOn')}</span>
                {#each causes as [c, n] (c)}
                    <button
                        type="button"
                        class="sheet-cause"
                        class:active={s.causes.includes(c)}
                        aria-pressed={s.causes.includes(c)}
                        disabled={n === 0 && !s.causes.includes(c)}
                        data-testid="document-sheet-cause-{c}"
                        onclick={() => toggleSheetCause(c)}
                    >
                        {fieldLabel(c)}
                        {n}
                    </button>
                {/each}
            {/if}
            {@render toolbarEnd?.()}
        </div>
        <div class="sheet-nav">
            <button type="button" class="sheet-filter" aria-pressed={allSelected} data-testid="document-sheet-select-all" disabled={!!grid || view !== 'one' || shown.length < 2} onclick={toggleAll}>
                {$t('documentImport.sheet.selectAll')} <kbd>Ctrl+A</kbd>
            </button>
            <span class="sheet-views" role="group" aria-label={$t('documentImport.view.label')}>
                <button type="button" aria-pressed={view === 'one' && !grid} data-testid="document-sheet-view-one" onclick={() => ((view = 'one'), closeGrid())}>
                    {$t('documentImport.view.one')}
                </button>
                <button type="button" aria-pressed={!!grid} data-testid="document-sheet-grid-open" disabled={shown.length === 0} onclick={() => ((view = 'one'), openGrid())}>
                    {$t('documentImport.view.grid')} <kbd>G</kbd>
                </button>
                <button type="button" aria-pressed={view === 'field'} data-testid="document-sheet-view-field" onclick={() => openBand(bandField)}>{$t('documentImport.view.field')}</button>
            </span>
            {#if view === 'one'}
                <button type="button" data-testid="document-sheet-prev" disabled={index <= 0} onclick={() => moveSheet(-1)} title="K" aria-label="‹">‹</button>
                {#if entry}
                    <strong data-testid="document-sheet-reference">{entry.reference}</strong>
                    <span class="sheet-index" data-testid="document-sheet-index">p. {entry.page} · {index + 1} / {shown.length}</span>
                {/if}
                <button type="button" data-testid="document-sheet-next" disabled={index >= shown.length - 1} onclick={() => moveSheet(1)} title="J" aria-label="›">›</button>
                <span class="sheet-grow"></span>
                <label class="sheet-jump">
                    {$t('documentImport.sheet.goToPage')}
                    <input type="number" min="1" max={lastPage} data-testid="document-sheet-page" onkeydown={pageKey} />
                </label>
                <button
                    type="button"
                    data-testid="document-sheet-sample-open"
                    title={$t('documentImport.sheet.sample', { k: sampleSize(family.length), n: family.length })}
                    disabled={busy || family.length === 0}
                    onclick={openSample}
                >
                    {$t('documentImport.sheet.sampleShort')} <kbd>S</kbd>
                </button>
            {/if}
        </div>
    </div>
    <div class="sheet-body">
        <div
            class="sheet-list"
            class:hidden={!!grid || view === 'field'}
            class:compact={listCompact}
            data-testid="document-sheet-list"
            use:trackSize={(_, h) => {
                if (h > 0) listCompact = h < COMPACT_LIST;
            }}
        >
            {#each pages as g (g.page)}
                <div class="sheet-page">
                    <span class="sheet-page-no" class:sheet-page-empty={g.entries.length === 0} data-testid="document-sheet-page-{g.page}">
                        p. {g.page}{#if g.to > g.page}–{g.to}{/if}{#if g.entries.length === 0 || g.entries.some((e) => e.rect)}<button
                                type="button"
                                class="sheet-page-add"
                                data-testid="document-sheet-add-{g.page}"
                                title={$t('documentImport.add.start')}
                                aria-label={$t('documentImport.add.start')}
                                onclick={() => startAdding(g.page)}
                            >
                                +
                            </button>{/if}
                    </span>
                    <div class="sheet-cells">
                        {#each g.entries as e (e.rank)}
                            <DocumentSheetCell entry={e} current={e.rank === s.rank} selected={selected.has(e.rank)} stateLabel={filterLabel(sheetCategory(e))} onclick={(ev) => clickCell(e, ev)} />
                        {/each}
                    </div>
                </div>
            {/each}
        </div>
        <div class="sheet-main">
            {#if view === 'one' && (massRanks.length > (grid ? 0 : 1) || s.undo || s.replay)}
                <div class="sheet-bar sheet-mass" data-testid="document-sheet-mass">
                    {#if massRanks.length > (grid ? 0 : 1)}
                        <strong data-testid="document-sheet-selection">{$t('documentImport.sheet.selected', { n: massRanks.length })}</strong>
                        <DocumentContextFields patch={massPatch} unchanged testid="document-sheet-mass-fields" disabled={busy} onchange={(p) => (massPatch = p)} />
                        <button type="button" class="primary" data-testid="document-sheet-mass-verify" disabled={busy} onclick={applySelection}>
                            {massEmpty ? $t('documentImport.sheet.verify') : $t('documentImport.sheet.applyValidate')} <kbd>V</kbd>
                        </button>
                        <button type="button" data-testid="document-sheet-mass-unverify" disabled={busy} onclick={() => judgeSelection('')}>{$t('documentImport.sheet.withdraw')} <kbd>U</kbd></button>
                        <button type="button" data-testid="document-sheet-mass-reject" disabled={busy} onclick={() => judgeSelection('rejected')}>
                            {$t('documentImport.sheet.reject')} <kbd>R</kbd>
                        </button>
                    {/if}
                    {#if s.replay}
                        {@render replayBar()}
                    {/if}
                    {#if s.undo}
                        <button type="button" data-testid="document-sheet-undo" disabled={busy} onclick={() => undoSheet()}>
                            {$t('documentImport.sheet.undo', { n: s.undo.count ?? (s.undo.changes?.length || s.undo.verdicts.length) })} <kbd>Ctrl+Z</kbd>
                        </button>
                    {/if}
                </div>
            {/if}
            {#if view === 'field'}
                <div class="sheet-band" data-testid="document-sheet-band">
                    <div class="sheet-band-main">
                        <div class="sheet-bar" role="group" aria-label={$t('documentImport.field.context')}>
                            {#each BAND_FIELDS as f (f)}
                                <button
                                    type="button"
                                    class="sheet-filter"
                                    class:active={bandField === f}
                                    aria-pressed={bandField === f}
                                    data-testid="document-sheet-band-{f}"
                                    onclick={() => openBand(f)}
                                >
                                    {fieldLabel(f)}
                                    {bandCounts[f]}
                                </button>
                            {/each}
                        </div>
                        <div class="sheet-band-rows" data-testid="document-sheet-band-rows">
                            {#each bandRows as e (e.rank)}
                                <div class="sheet-band-row" class:done={e.verified} data-testid="document-sheet-band-row-{e.rank}">
                                    <button type="button" class="sheet-link" onclick={() => ((view = 'one'), showSheetEntry(e.rank))}>{e.reference}</button>
                                    <span class="sheet-muted">p. {e.page}</span>
                                    <span class="sheet-crop" title={$t('documentImport.band.crop')}>
                                        {#if crops[e.rank]}<img src={crops[e.rank]} alt={e.reference} />{/if}
                                    </span>
                                    <span class="sheet-band-fields">
                                        <DocumentContextFields
                                            patch={patchOf(e)}
                                            only={bandField}
                                            doubts={e.verified ? [] : [bandField]}
                                            testid="document-sheet-band-fields-{e.rank}"
                                            disabled={busy}
                                            onchange={(p) => bandEdited(e, p)}
                                        />
                                    </span>
                                    <span class="sheet-ok" aria-hidden="true">{e.verified ? '✓' : ''}</span>
                                </div>
                            {:else}
                                <p class="sheet-muted">{$t('documentImport.band.none')}</p>
                            {/each}
                        </div>
                        <p class="sheet-line sheet-muted" data-testid="document-sheet-band-done">
                            {$t('documentImport.band.done', { field: fieldLabel(bandField), n: bandRows.filter((e) => e.verified).length, total: bandRows.length })}
                        </p>
                    </div>
                    <aside class="sheet-aside" data-testid="document-sheet-range">
                        <strong>{$t('documentImport.range.title')}</strong>
                        <span class="sheet-range-pages">
                            <label>{$t('documentImport.range.pages')} <input type="number" min="1" max={lastPage} data-testid="document-sheet-range-from" bind:value={rangeFrom} /></label>
                            {$t('documentImport.range.to')}
                            <input type="number" min="1" max={lastPage} aria-label={$t('documentImport.range.last')} data-testid="document-sheet-range-to" bind:value={rangeTo} />
                        </span>
                        <span class="sheet-range-fields">
                            <DocumentContextFields patch={rangePatch} unchanged testid="document-sheet-range-fields" disabled={busy} onchange={(p) => (rangePatch = p)} />
                        </span>
                        <button
                            type="button"
                            class="primary"
                            data-testid="document-sheet-range-apply"
                            disabled={busy || rangeCount === 0 || (!rangePatch.dice && !rangePatch.cube && !rangePatch.turn && !rangePatch.score)}
                            onclick={applyRange}
                        >
                            {$t('documentImport.range.apply', { n: rangeCount })}
                        </button>
                        {#if s.replay}
                            <hr />
                            <strong>{$t('documentImport.range.replay')}</strong>
                            {@render replayBar()}
                        {/if}
                    </aside>
                </div>
            {:else if grid}
                <div class="sheet-bar">
                    {#if grid.sample}
                        <strong data-testid="document-sheet-sample">{$t('documentImport.sheet.sampleOf', { k: grid.ranks.length, n: grid.sample.length })}</strong>
                    {/if}
                    <span data-testid="document-sheet-marked">{$t('documentImport.sheet.marked', { n: grid.marked.length })} <kbd>Space</kbd></span>
                    <button type="button" class="primary" data-testid="document-sheet-grid-validate" disabled={busy} onclick={validateGrid}>
                        {$t('documentImport.sheet.validateRest')} <kbd>↵</kbd>
                    </button>
                    <button type="button" data-testid="document-sheet-grid-close" onclick={closeGrid}>{$t('common.close')} <kbd>Esc</kbd></button>
                </div>
                <div class="sheet-grid" class:sample={!!grid.sample} style="grid-template-columns: repeat({cols}, minmax(0, 1fr))" data-testid="document-sheet-grid" use:fitRows>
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
                {#if !manySelected}
                    <div class="sheet-typing" class:pending={keys.mode !== 'dice' || keys.typed} data-testid="document-sheet-typing" aria-live="polite">
                        <span class="sheet-typing-mode" data-testid="document-sheet-typing-mode">{$t(MODE_LABEL[keys.mode])}{keys.typed ? ` · ${keys.typed}_` : ''}</span>
                        {#if keys.mode === 'score'}
                            <span><kbd>1</kbd>…<kbd>9</kbd> <kbd>1</kbd>…<kbd>9</kbd> {$t('documentImport.sheet.keys.score')}</span>
                        {:else if keys.mode === 'page'}
                            <span><kbd>↵</kbd> {$t('documentImport.sheet.keys.page', { page: keys.typed || entry.page })}</span>
                        {:else}
                            <span><kbd>1</kbd>…<kbd>6</kbd> {$t('documentImport.sheet.keys.dice')}</span>
                            <span>
                                <kbd>↵</kbd>
                                {caption?.dice ? $t('documentImport.sheet.keys.acceptCaption', { dice: `${caption.dice[0]}-${caption.dice[1]}` }) : $t('documentImport.sheet.keys.accept')}
                            </span>
                            {#if lastFix}
                                <span data-testid="document-sheet-typing-redo"><kbd>.</kbd> {$t('documentImport.sheet.keys.redo', { fix: fixLabel(lastFix) })}</span>
                            {/if}
                            <span class="sheet-muted"><kbd>T</kbd> <kbd>C</kbd> <kbd>M</kbd> <kbd>P</kbd></span>
                        {/if}
                        <span class="sheet-grow"></span>
                        {#if queue.entries.length > 0}
                            <span class="sheet-muted" data-testid="document-sheet-queue">
                                {$t('documentImport.sheet.keys.queue')}
                                {queue.groups.map(([c, n]) => `${fieldLabel(c)} ${n}`).join(' → ')}{queueAt >= 0 ? ` · ${queueAt + 1} / ${queue.entries.length}` : ''}
                            </span>
                        {/if}
                    </div>
                {/if}
                <div class="sheet-boards">
                    <figure class="sheet-origin">
                        <figcaption>{$t('documentImport.sheet.inBook')}</figcaption>
                        {#if image}
                            <img src={image} alt={entry.reference} data-testid="document-sheet-image" />
                        {:else}
                            <div class="sheet-noimage" data-testid="document-sheet-noimage">—</div>
                        {/if}
                    </figure>
                    <figure class="sheet-read" class:doubt={doubtsOf(entry).length > 0 && toTreat(entry)} class:dirty class:rejected={entry.rejected} data-testid="document-sheet-board">
                        <figcaption>{$t('documentImport.sheet.readHint')}</figcaption>
                        <div
                            class="sheet-editor"
                            data-testid="document-sheet-editor"
                            style={editorBox.w > 0 ? `--box-w: ${editorBox.w}px; --box-h: ${editorBox.h}px` : undefined}
                            use:trackSize={(w, h) => (editorBox = { w, h })}
                        >
                            {#key entry.rank}
                                <PositionEditor xgid={draft} {orientation} counting label={$t('documentImport.sheet.editor')} onchange={boardEdited} />
                            {/key}
                        </div>
                    </figure>
                </div>
                {#if !manySelected}
                    <div class="sheet-bar sheet-fields" data-testid="document-sheet-state">
                        <span class="sheet-state"><span class="dot {sheetCategory(entry)}" aria-hidden="true"></span>{filterLabel(sheetCategory(entry))}</span>
                        {#if replayedFrom(entry)}
                            {@const from = replayedFrom(entry)}
                            <button type="button" class="sheet-replayed" data-testid="document-sheet-replayed" title={replayedValues(entry)} onclick={() => showSheetEntry(from)}>
                                ↻ {$t('documentImport.sheet.replayed', { page: pageOf.get(from) ?? '?' })}
                            </button>
                        {/if}
                        <DocumentContextFields
                            patch={draftPatch}
                            doubts={toTreat(entry) ? doubtsOf(entry) : []}
                            reasons={entry.reasons ?? {}}
                            testid="document-sheet-fields"
                            disabled={busy}
                            onchange={fieldsEdited}
                        />
                        {#if totals}
                            <span class="sheet-totals" class:ok={totals[0] === 15 && totals[1] === 15} data-testid="document-sheet-totals">
                                {$t('documentImport.sheet.checkers', { a: totals[0], b: totals[1] })}{totals[0] === 15 && totals[1] === 15 ? ' ✓' : ''}
                            </span>
                        {/if}
                        {#each doubtsOf(entry).filter((f) => !['dice', 'cube', 'turn', 'score'].includes(f)) as f (f)}
                            <mark class="sheet-field" title={entry.reasons?.[f] ?? ''} data-testid="document-sheet-field-{f}">{fieldLabel(f)}</mark>
                        {/each}
                    </div>
                    <div class="sheet-bar">
                        <button type="button" class="primary" data-testid="document-sheet-verify" disabled={busy} onclick={validate}>
                            {entry.verified && !dirty ? $t('documentImport.sheet.unverify') : $t('documentImport.sheet.validate')} <kbd>V</kbd>
                        </button>
                        <button type="button" data-testid="document-sheet-reject" disabled={busy} onclick={toggleReject}>
                            {entry.rejected ? $t('documentImport.sheet.unreject') : $t('documentImport.sheet.reject')} <kbd>R</kbd>
                        </button>
                        <button type="button" data-testid="document-sheet-to-treat" disabled={!shown.some(toTreat)} onclick={() => moveToTreat()}>
                            {$t('documentImport.sheet.nextToVerify')} <kbd>N</kbd>
                        </button>
                        <span class="sheet-grow"></span>
                        <label title={$t('documentImport.sheet.advanceAfter')}>
                            <input type="checkbox" data-testid="document-sheet-advance" checked={s.advance} onchange={(e) => setSheetAdvance(e.currentTarget.checked)} />
                            {$t('documentImport.sheet.advanceShort')}
                        </label>
                    </div>
                {/if}
            {/if}
        </div>
    </div>
</section>

{#snippet replayBar()}
    {#if s.replay}
        <button type="button" data-testid="document-sheet-replay" disabled={busy || s.replay.changes.length === 0} onclick={() => replayFamily()}>
            {$t('documentImport.sheet.replay', { rule: replayRules, n: s.replay.changes.length, family: s.replay.family })} <kbd>F</kbd>
        </button>
        {#if s.replay.unread > 0}<span data-testid="document-sheet-replay-unread">{$t('documentImport.sheet.replayUnread', { n: s.replay.unread })}</span>{/if}
        {#if s.replay.judged > 0}<span data-testid="document-sheet-replay-judged">{$t('documentImport.sheet.replayJudged', { n: s.replay.judged })}</span>{/if}
        <button type="button" class="sheet-link" data-testid="document-sheet-replay-source" onclick={() => s.replay && showSheetEntry(s.replay.rank)}>
            {$t('documentImport.sheet.replayFrom', { page: pageOf.get(s.replay.rank) ?? '?' })}
        </button>
        {#each replayPages as p (p.page)}
            <button type="button" class="sheet-link" data-testid="document-sheet-replay-page-{p.page}" onclick={() => showSheetEntry(p.rank)}>p. {p.page}</button>
        {/each}
    {/if}
{/snippet}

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
    /* Filters and navigation share one line when the width allows; otherwise the navigation
       moves whole to the next line rather than being clipped. */
    .sheet-toolbar {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-1) var(--space-3, 12px);
    }
    .sheet-filters {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-1);
    }
    .sheet-toolbar .sheet-nav {
        flex: 1 1 auto;
        flex-wrap: wrap;
        row-gap: var(--space-1);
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
        flex: 0 0 150px;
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
    .sheet-list.compact .sheet-page {
        display: flex;
        align-items: flex-start;
        gap: var(--space-1);
    }
    .sheet-list.compact .sheet-page-no {
        flex: 0 0 auto;
        min-width: 3em;
    }
    .sheet-list.compact .sheet-cells {
        flex: 1;
        margin-bottom: 2px;
    }
    .sheet-list.compact :global(.cell:not(.board)) {
        width: 40px;
        min-height: 0;
        contain-intrinsic-size: 40px 30px;
    }
    .sheet-list.compact :global(.cell img) {
        max-height: 30px;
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
    /* L'indicateur de saisie : une ligne, qui dit ce que font les touches à l'instant. */
    .sheet-typing {
        display: flex;
        align-items: center;
        gap: var(--space-2);
        white-space: nowrap;
        overflow: hidden;
        font-size: var(--font-size-small);
    }
    .sheet-typing-mode {
        padding: 0 var(--space-1);
        border-radius: 4px;
        font-weight: 600;
        background: var(--color-surface-alt);
    }
    .sheet-typing.pending .sheet-typing-mode {
        background: var(--color-warning);
        color: var(--color-surface);
    }
    .sheet-bar {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-2);
    }
    .sheet-jump input {
        width: 4em;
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
        /* Each row takes its pair's height: WebKitGTK otherwise shares the grid's height among
           the rows and crops the drawings. The grid shows only the rows that fit (fitRows); a
           sample, drawn whole, scrolls. */
        grid-auto-rows: max-content;
    }
    /* The book and the reading stay side by side, two equal columns that shrink to the height
       left; each drawing keeps its ratio inside its column (measured box). */
    .sheet-boards {
        display: grid;
        grid-template-columns: repeat(2, minmax(0, 1fr));
        gap: var(--space-3, 12px);
        flex: 1;
        min-height: 0;
    }
    .sheet-boards figure {
        margin: 0;
        min-width: 0;
        min-height: 0;
        display: flex;
        flex-direction: column;
        gap: 2px;
    }
    figcaption {
        font-size: var(--font-size-small);
        font-weight: 600;
        color: var(--color-text-muted);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
    }
    .sheet-origin img {
        flex: 1;
        min-height: 0;
        width: 100%;
        object-fit: contain;
        object-position: center top;
        display: block;
    }
    .sheet-editor {
        flex: 1;
        min-height: 0;
        overflow: hidden;
    }
    .sheet-editor :global(.surface) {
        outline: 2px solid transparent;
        outline-offset: -2px;
        border-radius: 4px;
        width: fit-content;
    }
    .sheet-read.doubt .sheet-editor :global(.surface) {
        outline-color: var(--color-warning, var(--color-danger));
    }
    .sheet-read.dirty .sheet-editor :global(.surface) {
        outline-color: var(--color-primary);
    }
    .sheet-fields :global(select) {
        max-width: 9em;
    }
    .sheet-read.rejected {
        opacity: 0.35;
    }
    /* The editor's counts sit under its drawing. */
    .sheet-editor :global(svg) {
        width: min(var(--box-w, 100%), (var(--box-h, 100vh) - 1.8em) * 360 / 263);
        height: auto;
        aspect-ratio: 360 / 263;
        display: block;
    }
    .sheet-fields {
        row-gap: var(--space-1);
    }
    .sheet-state {
        font-weight: 600;
    }
    .sheet-totals {
        color: var(--color-text-muted);
    }
    .sheet-totals.ok {
        color: var(--color-success, var(--color-primary));
    }
    .sheet-grow {
        flex: 1;
    }
    .sheet-muted {
        color: var(--color-text-muted);
    }
    .sheet-sep {
        width: 1px;
        height: 1.4em;
        background: var(--color-border);
        margin: 0 var(--space-1);
    }
    .sheet-cause {
        border-style: dashed;
    }
    .sheet-views {
        display: inline-flex;
    }
    .sheet-views button[aria-pressed='true'] {
        font-weight: 600;
        border-color: var(--color-text);
    }
    .sheet-mass {
        gap: var(--space-1) var(--space-2);
        padding: var(--space-1) var(--space-2);
        border-radius: 6px;
        background: var(--color-surface-alt);
    }
    .sheet-band {
        flex: 1;
        min-height: 0;
        display: grid;
        grid-template-columns: minmax(0, 1fr) 15rem;
        gap: var(--space-3, 12px);
    }
    .sheet-band-main {
        min-height: 0;
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
    }
    .sheet-band-rows {
        flex: 1;
        min-height: 0;
        overflow-y: auto;
    }
    .sheet-band-row {
        display: grid;
        grid-template-columns: minmax(6em, 10em) 4em 6em 1fr 1.5em;
        align-items: center;
        gap: var(--space-2);
        padding: 2px 0;
        border-bottom: 1px solid var(--color-border);
    }
    .sheet-band-row.done {
        opacity: 0.6;
    }
    .sheet-crop img {
        height: 3em;
        width: 100%;
        object-fit: contain;
        display: block;
    }
    .sheet-band-fields {
        display: flex;
        flex-wrap: wrap;
        gap: var(--space-1);
    }
    .sheet-aside {
        min-height: 0;
        overflow-y: auto;
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
        padding: var(--space-2);
        border-left: 1px solid var(--color-border);
    }
    .sheet-range-pages input {
        width: 4.5em;
    }
    .sheet-range-fields {
        display: flex;
        flex-direction: column;
        align-items: flex-start;
        gap: var(--space-1);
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
