/**
 * transcriptionAssist.js — ce que le panneau lit des Propositions d'un brouillon (ADR-0126).
 *
 * Une Proposition est une Action du document qui porte `assist` ; tout vient du document annoté,
 * rien n'est mémorisé ici. Les gestes (`assist_propose`, `assist_withdraw`, `assist_accept`) sont
 * des gestes ordinaires : la pile d'annulation du moteur les défait comme les autres.
 */

import { formatPercent } from '../utils/format.js';

/** @typedef {'sure' | 'check' | 'uncertain'} AssistState */

/**
 * Une forme par état, la couleur ne fait que la doubler (comme la ligne de temps).
 *
 * @type {Readonly<Record<string, string>>}
 */
export const ASSIST_MARK = Object.freeze({ sure: '○', check: '◇', uncertain: '△' });

/** La forme pleine d'une douteuse du palier le plus haut : le doute ne tient pas à la seule couleur. */
const STRONG_MARK = Object.freeze({ check: '◆', uncertain: '▲' });

/**
 * La marque d'une Proposition : sa forme, pleine au palier de doute le plus haut.
 *
 * @param {{state?: string, wrong?: number} | null | undefined} assist
 */
export function assistMark(assist) {
    if (!assist?.state) return '';
    const strong = doubtLevel(assist) === 3 ? STRONG_MARK[/** @type {'check' | 'uncertain'} */ (assist.state)] : undefined;
    return strong ?? ASSIST_MARK[assist.state] ?? '';
}

/**
 * La chance d'erreur d'une Proposition graduée, en pour cent dans la langue de l'interface ; « <1 % »
 * plutôt que 0 ; vide sans palier.
 *
 * @param {{state?: string, wrong?: number} | null | undefined} assist
 */
export function chanceText(assist) {
    if (!doubtLevel(assist)) return '';
    const wrong = assist?.wrong ?? 0;
    const whole = { maximumFractionDigits: 0 };
    return wrong < 0.005 ? '<' + formatPercent(0.01, whole) : formatPercent(wrong, whole);
}

/**
 * Les bornes des paliers de doute, sur la chance d'erreur (`assist.wrong`) : sur les huit matchs
 * vérifiés, un coup signalé sous 0,2 est faux une fois sur cinq, entre 0,2 et 0,5 deux fois sur cinq,
 * au-delà sept fois sur dix.
 */
export const DOUBT_STEPS = Object.freeze([0.2, 0.5]);

/**
 * Le palier de doute d'une Proposition douteuse, de 1 à 3 ; `null` pour une sûre, ou pour une douteuse
 * sans chance d'erreur (une fin de partie écrite sans l'avoir vue) : elle garde sa seule forme.
 *
 * @param {{state?: string, wrong?: number} | null | undefined} assist
 * @returns {1 | 2 | 3 | null}
 */
export function doubtLevel(assist) {
    const wrong = assist?.wrong ?? 0;
    if (!assist || !isDoubtful(assist.state) || !(wrong > 0)) return null;
    if (wrong < DOUBT_STEPS[0]) return 1;
    return wrong < DOUBT_STEPS[1] ? 2 : 3;
}

/**
 * L'Action vient-elle tout entière de l'assistant, jet compris ? Sinon l'utilisateur a saisi le jet :
 * seul le coup est proposé, et le jet lui survit.
 *
 * @param {any} action
 */
export function isWhollyProposed(action) {
    return !!action?.assist && !action.assist.play_only;
}

/**
 * Ce qu'une Action dit du match, sans ce que l'assistant en dit ni comment elle a été acceptée : une
 * Proposition confirmée est la même.
 *
 * @param {any} action
 */
export const bareAction = (action) => JSON.stringify({ ...action, assist: undefined, accepted: undefined });

/** @param {any} state */
export function isDoubtful(state) {
    return state === 'check' || state === 'uncertain';
}

/**
 * Les Propositions du document, dans l'ordre : l'indice de l'Action, son état et sa raison.
 *
 * @param {any} annotated
 * @returns {{index: number, state: AssistState, reason: string}[]}
 */
export function proposalsOf(annotated) {
    const out = [];
    const actions = annotated?.document?.actions ?? [];
    for (let i = 0; i < actions.length; i++) {
        const assist = actions[i]?.assist;
        if (assist) out.push({ index: i, state: assist.state, reason: assist.reason ?? '' });
    }
    return out;
}

/** La raison d'un coup que l'a priori du moteur a changé (`transcript.AssistReasonPrior`). */
export const REASON_PRIOR = 'prior';

/**
 * Les douteuses, ou celles d'une seule raison.
 *
 * @param {any} annotated
 * @param {string | null} [reason]
 */
function doubtfulOf(annotated, reason = null) {
    return proposalsOf(annotated).filter((p) => isDoubtful(p.state) && (reason === null || p.reason === reason));
}

/** @param {any} annotated */
export function assistCounts(annotated) {
    return { proposals: proposalsOf(annotated).length, doubtful: doubtfulOf(annotated).length, prior: doubtfulOf(annotated, REASON_PRIOR).length };
}

/**
 * La raison d'une Proposition, en mots : les clés du moteur sont traduites, un texte libre passe tel
 * quel. Un coup changé par l'a priori dit les deux coups, le choisi et le vu.
 *
 * @param {{state?: string, reason?: string, seen?: string}} assist
 * @param {string} chosen la notation du coup de l'Action
 * @param {(key: string, params?: Record<string, unknown>) => string} t
 */
export function reasonText(assist, chosen, t) {
    switch (assist.reason) {
        case REASON_PRIOR:
            return assist.seen ? t('transcription.assist.reason.priorPlays', { chosen, seen: assist.seen }) : t('transcription.assist.reason.prior');
        case 'gameEnd':
            return t('transcription.assist.reason.gameEnd');
        case 'cubeValue':
            return t('transcription.assist.reason.cubeValue');
    }
    // An uncertain play with no reason is a roll the decoder never saw played.
    if (!assist.reason && assist.state === 'uncertain') return t('transcription.assist.reason.unseen');
    return assist.reason ?? '';
}

/**
 * La douteuse qui suit (`direction` 1) ou précède (-1) l'indice `from`, en bouclant ; `from` lui-même
 * n'est jamais rendu tant qu'une autre existe. `null` sans douteuse. `reason` n'en garde qu'une sorte.
 *
 * @param {any} annotated
 * @param {number} from
 * @param {1 | -1} direction
 * @param {string | null} [reason]
 * @returns {number | null}
 */
export function doubtfulFrom(annotated, from, direction, reason = null) {
    const doubtful = doubtfulOf(annotated, reason).map((p) => p.index);
    if (!doubtful.length) return null;
    if (direction === 1) return doubtful.find((i) => i > from) ?? doubtful[0];
    return [...doubtful].reverse().find((i) => i < from) ?? doubtful[doubtful.length - 1];
}

/** @param {any} annotated @param {number} index */
export function proposalAt(annotated, index) {
    return proposalsOf(annotated).find((p) => p.index === index) ?? null;
}

/**
 * Le geste qui retire toutes les Propositions du document.
 *
 * @param {any} annotated
 */
export function withdrawAllGesture(annotated) {
    const n = annotated?.document?.actions?.length ?? 0;
    return { Kind: 'assist_withdraw', At: 0, To: n };
}

/**
 * L'indice de la première Proposition qui n'est pas sûre : « sûr » suppose juste tout ce qui précède, et
 * rien après elle ne se tient avant qu'elle soit vérifiée.
 *
 * @param {any} annotated
 * @returns {number | null}
 */
export function firstUnsure(annotated) {
    return proposalsOf(annotated).find((p) => p.state !== 'sure')?.index ?? null;
}

/**
 * Ce que « accepter jusqu'ici » fait du curseur `cursor`, sur le document où le geste s'applique. Il
 * s'arrête avant la première Proposition qui n'est pas sûre, où le curseur va ; avant la suite en
 * attente de son nouveau lot ; et avant tout ce que l'utilisateur n'avait pas sous les yeux au clic.
 *
 * @param {any} annotated
 * @param {number} cursor
 * @param {any[]} [seen] les Actions au moment du clic
 * @param {number | null} [staleFrom]
 * @returns {{ gesture: object | null, goTo: number | null }}
 */
export function acceptUpToPlan(annotated, cursor, seen = annotated?.document?.actions ?? [], staleFrom = null) {
    const actions = annotated?.document?.actions ?? [];
    const end = Math.min(cursor + 1, actions.length, seen.length, staleFrom ?? Infinity);
    let goTo = null;
    let last = -1;
    for (let i = 0; i < end; i++) {
        if (bareAction(actions[i]) !== bareAction(seen[i])) break;
        const { assist } = actions[i];
        if (!assist) continue;
        if (assist.state !== 'sure') {
            goTo = i;
            break;
        }
        // Sure now, and not when it was shown.
        if (seen[i].assist?.state !== 'sure') break;
        last = i;
    }
    return { gesture: last < 0 ? null : acceptUpToGesture(last), goTo };
}

/**
 * Le geste qui accepte en bloc les Propositions jusqu'à l'Action `index` comprise.
 *
 * @param {number} index
 */
export function acceptUpToGesture(index) {
    return { Kind: 'assist_accept', To: index + 1 };
}

/**
 * Le rang de l'Action dont le jet est retapé tel quel, une fois `gesture` posé : `entry` est la saisie
 * qu'il laisse. Un retrait qui commence à ce rang ou avant lui change les rangs, et il peut avoir retiré
 * l'Action même : la saisie qu'il charge alors est celle d'une autre ligne, que rien ne retient.
 *
 * @param {number | null} retyped
 * @param {any} gesture
 * @param {any} entry
 * @param {boolean} conflict
 * @returns {number | null}
 */
export function retypedAfter(retyped, gesture, entry, conflict) {
    if (gesture.Kind === 'enter_die') return entry?.replacing && !conflict ? entry.at : null;
    if (retyped === null || !KEEPS_ROLL.has(gesture.Kind)) return null;
    if (gesture.Kind === 'assist_withdraw' && gesture.At <= retyped) return null;
    return retyped;
}

/** What leaves a roll under way as it is. */
const KEEPS_ROLL = new Set(['select_candidate', 'enter_play', 'set_header', 'set_score', 'set_post_crawford', 'set_video', 'set_timecode', 'assist_propose', 'assist_withdraw', 'assist_accept']);

/** @param {number} index */
export function withdrawOneGesture(index) {
    return { Kind: 'assist_withdraw', At: index, To: index + 1 };
}

const FICTIVE = [
    { dice: [3, 1], state: 'sure', reason: 'Pions lus nettement' },
    { dice: [6, 2], state: 'check', reason: 'Deux lectures proches' },
    { dice: [5, 4], state: 'uncertain', reason: 'Plateau caché par la main' },
    { dice: [4, 2], state: 'sure', reason: 'Pions lus nettement' },
    { dice: [6, 1], state: 'check', reason: 'Un pion hors cadre' }
];

/**
 * Le geste d'essai de l'interrupteur : cinq Propositions fictives, jets sans coup lu, après la
 * dernière Action, à tour de rôle à partir du camp attendu. Tant que la lecture de la vidéo ne
 * propose rien, c'est lui qui permet d'éprouver le panneau.
 *
 * @param {any} annotated
 */
export function fictiveProposeGesture(annotated) {
    const at = annotated?.document?.actions?.length ?? 0;
    const first = annotated?.next?.side === 1 ? 1 : 0;
    return {
        Kind: 'assist_propose',
        At: at,
        Actions: FICTIVE.map((f, i) => ({
            side: (first + i) % 2,
            kind: 'unrecorded',
            dice: f.dice,
            assist: { state: f.state, reason: f.reason }
        }))
    };
}

/**
 * Le rang qui suit la dernière Action de l'utilisateur : d'où l'assistant propose tout le reste. Une
 * Action dont il n'a proposé que le coup est celle de l'utilisateur.
 *
 * @param {any[]} actions
 */
export function afterUserActions(actions) {
    return actions.findLastIndex((a) => !isWhollyProposed(a)) + 1;
}
