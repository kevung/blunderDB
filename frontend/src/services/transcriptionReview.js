/**
 * transcriptionReview.js — la revue par exception d'un brouillon.
 *
 * Le moteur dit où elle s'arrête (`annotated.review`, `transcript.ReviewItem`) : une décision à
 * vérifier porte ses raisons, une décision regardée seule reste dans la liste, faite. Ce module ne
 * fait que la lire : rien n'y est décidé de ce qui est à vérifier.
 */

/** @typedef {{ index: number, reasons?: string[], done?: boolean }} ReviewItem */

/**
 * Une forme par raison, comme les marques de l'assistant : la couleur ne fait que la doubler.
 *
 * @type {Readonly<Record<string, string>>}
 */
export const REVIEW_MARK = Object.freeze({ doubtful: '◇', hole: '⋯', score: '≠', silence: '⏸' });

/** @type {Readonly<Record<string, string>>} Ce que chaque raison dit, en clé de traduction. */
export const REVIEW_REASON_KEY = Object.freeze({
    doubtful: 'transcription.review.reason.doubtful',
    hole: 'transcription.review.reason.hole',
    score: 'transcription.review.reason.score',
    silence: 'transcription.review.reason.silence'
});

/** @param {any} annotated @returns {ReviewItem[]} */
export function reviewItems(annotated) {
    return annotated?.review ?? [];
}

/** @param {ReviewItem} item */
export const isPending = (item) => !item.done;

/**
 * Où en est la revue : le rang de la décision du curseur parmi les arrêts (0 hors d'eux), leur
 * nombre, et combien restent à vérifier.
 *
 * @param {any} annotated
 * @param {number} cursor
 */
export function reviewProgress(annotated, cursor) {
    const items = reviewItems(annotated);
    const at = items.findIndex((r) => r.index === cursor);
    return { rank: at + 1, total: items.length, pending: items.filter(isPending).length, items };
}

/** @param {any} annotated @param {number} index @returns {ReviewItem | null} */
export function reviewAt(annotated, index) {
    return reviewItems(annotated).find((r) => r.index === index) ?? null;
}

/**
 * La décision à vérifier qui suit (`direction` 1) ou précède (-1) l'indice `from`, en bouclant ;
 * `from` lui-même n'est jamais rendu tant qu'une autre existe. `null` quand rien n'est à vérifier.
 *
 * @param {any} annotated
 * @param {number} from
 * @param {1 | -1} direction
 * @returns {number | null}
 */
export function pendingFrom(annotated, from, direction) {
    const pending = reviewItems(annotated)
        .filter(isPending)
        .map((r) => r.index);
    if (!pending.length) return null;
    if (direction === 1) return pending.find((i) => i > from) ?? pending[0];
    return [...pending].reverse().find((i) => i < from) ?? pending[pending.length - 1];
}

/** Seen before the roll: the hand that throws the dice, not the dice already still. */
export const REVIEW_LEAD_MS = 1000;
/** Seen after the play: the last checker set down. */
export const REVIEW_TAIL_MS = 700;

/**
 * Le passage de vidéo d'un arrêt : juste avant le jet jusqu'au coup posé. `null` sans Repère ; sans
 * fin connue, `to` est `null` et la vidéo ne fait que se placer.
 *
 * @param {any} info l'Action de l'arrêt (`transcript.ActionInfo`)
 * @param {any} [next] l'Action d'après
 * @returns {{ from: number, to: number | null } | null}
 */
export function reviewStretch(info, next) {
    const start = info?.roll_tick_ms ?? info?.tick_ms;
    if (typeof start !== 'number') return null;
    const from = Math.max(0, start - REVIEW_LEAD_MS);
    const end = typeof info.tick_ms === 'number' && info.tick_ms > start ? info.tick_ms + REVIEW_TAIL_MS : (next?.roll_tick_ms ?? next?.tick_ms ?? null);
    return { from, to: typeof end === 'number' && end > from ? end : null };
}

/**
 * Le geste qui accepte en bloc ce qui reste, la revue finie : jusqu'à la suite en attente de son
 * nouveau lot, et rien de ce que l'utilisateur n'avait pas sous les yeux au clic. Le moteur le
 * refuse tant qu'une Proposition reste à vérifier avant lui.
 *
 * @param {any} annotated
 * @param {any[]} [seen] les Actions au moment du clic
 * @param {number | null} [staleFrom]
 * @param {((i: number) => boolean) | null} [staleOf] une Proposition de l'ancien décodage, que le lot en cours remplacera
 * @returns {object | null}
 */
export function acceptRestGesture(annotated, seen = annotated?.document?.actions ?? [], staleFrom = null, staleOf = null) {
    const actions = annotated?.document?.actions ?? [];
    const to = acceptRestEnd(actions, seen, staleFrom, staleOf);
    return actions.slice(0, to).some((/** @type {any} */ a) => a?.assist) ? { Kind: 'assist_accept', To: to, Reviewed: true } : null;
}

/**
 * Où s'arrête l'acceptation du reste : avant ce qui a changé depuis le clic, avant la suite en attente
 * de son nouveau lot, et avant la première Proposition de l'ancien décodage qu'aucun lot n'a encore
 * atteinte.
 *
 * @param {any[]} actions
 * @param {any[]} seen
 * @param {number | null} staleFrom
 * @param {((i: number) => boolean) | null} staleOf
 */
function acceptRestEnd(actions, seen, staleFrom, staleOf) {
    const end = Math.min(actions.length, seen.length, staleFrom ?? Infinity);
    let to = 0;
    while (to < end && JSON.stringify(actions[to]) === JSON.stringify(seen[to]) && !staleOf?.(to)) to++;
    return to;
}

/**
 * Combien « Accepter le reste » accepterait : les Propositions avant la borne.
 *
 * @param {any} annotated
 * @param {number | null} [staleFrom]
 * @param {((i: number) => boolean) | null} [staleOf]
 */
export function acceptRestCount(annotated, staleFrom = null, staleOf = null) {
    const actions = annotated?.document?.actions ?? [];
    return actions.slice(0, acceptRestEnd(actions, actions, staleFrom, staleOf)).filter((/** @type {any} */ a) => a?.assist).length;
}
