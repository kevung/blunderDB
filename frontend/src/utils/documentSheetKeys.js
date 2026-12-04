// La saisie à la chaîne de la planche de vérification : ce que fait chaque touche, sans rien
// écrire. La planche applique l'action rendue sur son brouillon et valide par les mêmes appels
// que la souris (correctEntry, verdicts), pour que la correction devienne une règle de rejeu.
//
// Trois modes, montrés par l'indicateur : « dés » (par défaut, deux chiffres valident),
// « score » (après M, deux chiffres : points restants en bas puis en haut ; 0 = money) et
// « page » (après P, les chiffres d'une page de fin, Entrée l'applique).

/**
 * @typedef {'dice'|'score'|'page'} KeyMode
 * @typedef {{mode: KeyMode, typed: string}} KeyState
 * @typedef {{type: 'dice', dice: string}
 *   | {type: 'score', away: {bottom: number, top: number}|null}
 *   | {type: 'page', page: number}
 *   | {type: 'turn'}
 *   | {type: 'cube', step: 1|-1}
 *   | {type: 'redo'}
 *   | {type: 'accept'}
 *   | {type: 'pending'}} KeyAction
 * `pending` : la touche est prise, la saisie attend la suite.
 */

/** @returns {KeyState} */
export function initialKeyState() {
    return { mode: 'dice', typed: '' };
}

/**
 * Le chiffre tapé, à la place de la touche (event.code) : sur AZERTY, la rangée des chiffres
 * donne « & é " » sans Maj. Le pavé numérique compte aussi.
 * @param {{code?: string, key?: string}} event
 * @returns {number|null}
 */
export function digitOf(event) {
    const m = /^(?:Digit|Numpad)([0-9])$/.exec(event.code ?? '');
    if (m) return Number(m[1]);
    if (!event.code && typeof event.key === 'string' && /^[0-9]$/.test(event.key)) return Number(event.key);
    return null;
}

/**
 * @param {{key?: string, code?: string}} event
 */
function isDot(event) {
    return event.key === '.' || event.code === 'NumpadDecimal';
}

/**
 * Une touche dans l'état de saisie : le nouvel état et l'action à faire, ou null quand la
 * touche n'est pas de la saisie (elle reste aux autres raccourcis de la planche). Les
 * modificateurs Ctrl, Alt et Méta ne sont jamais de la saisie ; Maj ne compte que pour C.
 * @param {KeyState} state
 * @param {{key?: string, code?: string, shiftKey?: boolean, ctrlKey?: boolean, altKey?: boolean, metaKey?: boolean}} event
 * @returns {{state: KeyState, action: KeyAction}|null}
 */
export function feedKey(state, event) {
    if (event.ctrlKey || event.altKey || event.metaKey) return null;
    const key = typeof event.key === 'string' && event.key.length === 1 ? event.key.toLowerCase() : event.key;
    const d = digitOf(event);

    if (state.mode === 'score') {
        if (d === null) return null;
        if (state.typed === '') {
            if (d === 0) return { state: initialKeyState(), action: { type: 'score', away: null } };
            return { state: { mode: 'score', typed: String(d) }, action: { type: 'pending' } };
        }
        if (d === 0) return { state, action: { type: 'pending' } };
        return { state: initialKeyState(), action: { type: 'score', away: { bottom: Number(state.typed), top: d } } };
    }

    if (state.mode === 'page') {
        if (d !== null && state.typed.length < 4) return { state: { mode: 'page', typed: state.typed + d }, action: { type: 'pending' } };
        if (key === 'Enter') return { state: initialKeyState(), action: { type: 'page', page: Number(state.typed) || 0 } };
        if (key === 'Backspace') return { state: { mode: 'page', typed: state.typed.slice(0, -1) }, action: { type: 'pending' } };
        return null;
    }

    // Mode dés.
    if (d !== null) {
        if (state.typed === '') {
            if (d === 0) return { state, action: { type: 'dice', dice: '00' } };
            if (d > 6) return null;
            return { state: { mode: 'dice', typed: String(d) }, action: { type: 'pending' } };
        }
        if (d < 1 || d > 6) return { state, action: { type: 'pending' } };
        return { state: initialKeyState(), action: { type: 'dice', dice: state.typed + d } };
    }
    if (key === 'Backspace' && state.typed) return { state: initialKeyState(), action: { type: 'pending' } };
    // Le point est sous Maj sur AZERTY : il passe avant le refus des lettres avec Maj.
    if (isDot(event)) return { state: initialKeyState(), action: { type: 'redo' } };
    if (event.shiftKey && key !== 'c') return null;
    if (key === 'Enter') return { state: initialKeyState(), action: { type: 'accept' } };
    if (key === 't') return { state, action: { type: 'turn' } };
    if (key === 'c') return { state, action: { type: 'cube', step: event.shiftKey ? -1 : 1 } };
    if (key === 'm') return { state: { mode: 'score', typed: '' }, action: { type: 'pending' } };
    if (key === 'p') return { state: { mode: 'page', typed: '' }, action: { type: 'pending' } };
    return null;
}

/**
 * Le videau suivant (ou précédent) dans l'ordre centré, 2 bas, 2 haut, 4 bas, 4 haut… 64 haut,
 * puis retour au centre. Écriture du champ Videau d'un patch : « puissance:possesseur ».
 * @param {string} cube « 0:0 », « 1:1 », « 1:-1 »…
 * @param {1|-1} step
 */
export function cycleCube(cube, step) {
    /** @type {string[]} */
    const order = ['0:0'];
    for (let v = 1; v <= 6; v++) order.push(`${v}:1`, `${v}:-1`);
    const at = Math.max(0, order.indexOf(cube));
    return order[(at + step + order.length) % order.length];
}

/** Les champs de contexte qu'une correction au clavier change. */
const CONTEXT_FIELDS = /** @type {const} */ (['dice', 'cube', 'turn', 'score']);

/**
 * Ce qu'une correction a changé au contexte lu : le geste que « . » refait sur l'entrée
 * suivante. Les dés n'en sont pas : chaque diagramme a son jet. Null quand rien d'autre n'a
 * changé.
 * @param {{dice?: string, cube?: string, turn?: string, score?: string}} before
 * @param {{dice?: string, cube?: string, turn?: string, score?: string}} after
 * @returns {{cube?: string, turn?: string, score?: string}|null}
 */
export function fixOf(before, after) {
    /** @type {Record<string, string>} */
    const out = {};
    for (const f of CONTEXT_FIELDS) {
        if (f === 'dice') continue;
        if (after[f] && after[f] !== before[f]) out[f] = /** @type {string} */ (after[f]);
    }
    return Object.keys(out).length ? out : null;
}

/**
 * La file des entrées à traiter : groupées par leur première cause de doute dans l'ordre
 * donné (dés, puis videau, trait, pions…), dans l'ordre du document au sein d'un groupe. Elle
 * change l'ordre de traitement, jamais celui de la collection.
 * @template {{rank: number}} E
 * @param {E[]} entries les entrées à traiter, dans l'ordre du document
 * @param {(e: E) => string[]} doubts les causes de doute d'une entrée
 * @param {string[]} order
 * @returns {{entries: E[], groups: [string, number][]}}
 */
export function causeQueue(entries, doubts, order) {
    /** @param {E} e */
    const causeOf = (e) => {
        const ds = doubts(e);
        return order.find((f) => ds.includes(f)) ?? ds[0] ?? '';
    };
    /** @param {string} c */
    const weight = (c) => {
        const i = order.indexOf(c);
        return i < 0 ? order.length : i;
    };
    const tagged = entries.map((e, i) => ({ e, i, c: causeOf(e) }));
    tagged.sort((a, b) => weight(a.c) - weight(b.c) || a.i - b.i);
    /** @type {[string, number][]} */
    const groups = [];
    for (const t of tagged) {
        const last = groups[groups.length - 1];
        if (last && last[0] === t.c) last[1]++;
        else groups.push([t.c, 1]);
    }
    return { entries: tagged.map((t) => t.e), groups };
}

/**
 * L'entrée qui suit `rank` dans la file, en reprenant au début ; null quand il n'y en a pas
 * d'autre.
 * @template {{rank: number}} E
 * @param {E[]} queue
 * @param {number} rank
 * @returns {E|null}
 */
export function nextInQueue(queue, rank) {
    const others = queue.filter((e) => e.rank !== rank);
    if (others.length === 0) return null;
    const at = queue.findIndex((e) => e.rank === rank);
    if (at < 0) return others[0];
    return queue.slice(at + 1).find((e) => e.rank !== rank) ?? others[0];
}

/**
 * Ce que la légende imprimée à côté du diagramme a proposé, lu dans les raisons de doute de
 * l'entrée : un jet nommé (« dice 6-3 named beside the diagram ») et un trait nommé par la
 * couleur. La lecture les a déjà posés dans la position ; Entrée les accepte tels quels.
 * @param {{reasons?: Record<string, string>}} entry
 * @returns {{dice: string, turn: boolean}|null}
 */
export function captionProposal(entry) {
    const r = entry.reasons ?? {};
    const m = /dice (\d)-(\d) named beside the diagram/.exec(r.dice ?? '');
    const turn = /named beside the diagram by colour/.test(r.turn ?? '');
    if (!m && !turn) return null;
    return { dice: m ? m[1] + m[2] : '', turn };
}
