/**
 * assistDecoding.js — le décodage de la vidéo d'un brouillon (ADR-0126) : il le lance en Go depuis
 * une ancre, pose chaque lot par un geste `assist_propose`, et reprend après chaque jet de
 * l'utilisateur où le décodeur s'arrête. Un seul à la fois ; arrêté, plus rien de lui n'est posé.
 */

import { EventsOn } from '../../wailsjs/runtime/runtime.js';
import { StartTranscriptionAssist, CancelTranscriptionAssist } from '../../wailsjs/go/gui/App.js';
import { isWhollyProposed } from './transcriptionAssist.js';
import { logger } from '../utils/logger.js';

/**
 * Ce qu'il y a à décoder : la trace de la vidéo du brouillon `id`, depuis le rang `at`. Qui corrige
 * ou insère avant les Propositions pose une nouvelle demande, au rang qui suit.
 *
 * @typedef {object} DecodingRequest
 * @property {number} id
 * @property {any} trace
 * @property {number} at
 * @property {number | null} [afterMs] l'instant de ce qui précède l'ancre, posé au premier décodage
 * @property {boolean} [decoded] le `noPrior` du dernier décodage mené à son terme
 */

const ROLLS = new Set(['checker', 'dance', 'unrecorded']);

/** @param {any} action @returns {number | null} */
function repereOf(action) {
    return (ROLLS.has(action?.kind) ? action.roll_tick_ms : null) ?? action?.tick_ms ?? null;
}

/**
 * Le rang de l'ancre dans le document d'aujourd'hui. Un rang ne survit pas à un retrait ni à une
 * annulation plus haut : c'est l'instant de l'action qui la précède qui la retient.
 *
 * @param {DecodingRequest} request
 * @param {any[]} actions
 */
export function anchorSlot(request, actions) {
    if (request.afterMs === undefined) {
        const before = actions.slice(0, request.at).map(repereOf);
        request.afterMs = before.findLast((ms) => ms !== null) ?? null;
        return Math.min(request.at, actions.length);
    }
    const ms = request.afterMs;
    if (ms === null) return Math.min(request.at, actions.length);
    let slot =
        actions.findLastIndex((a) => {
            const at = repereOf(a);
            return at !== null && (at < ms || (at === ms && !isWhollyProposed(a)));
        }) + 1;
    while (slot < actions.length && !isWhollyProposed(actions[slot]) && repereOf(actions[slot]) === null) slot++;
    return slot;
}

/**
 * Ce qu'il reste à décoder de chaque brouillon, en intervalles de la vidéo : poser le premier lot
 * retire toutes les Propositions qui suivent, et deux jets confirmés deviennent voisins sans que rien
 * ait été vu entre eux. Hors de la demande : celle qui remplace un décodage interrompu en hérite.
 *
 * @type {Map<number, [number, number][]>}
 */
const left = new Map();

/** @param {number} id @param {number} a @param {number} b */
function leave(id, a, b) {
    left.set(id, [...(left.get(id) ?? []), [Math.min(a, b), Math.max(a, b)]]);
}

/** @param {number} id @param {number} from @param {number} to */
function covered(id, from, to) {
    const rest = (left.get(id) ?? []).flatMap(
        ([a, b]) =>
            /** @type {[number, number][]} */ ([
                [a, Math.min(b, from)],
                [Math.max(a, to), b]
            ])
    );
    left.set(
        id,
        rest.filter(([a, b]) => a < b)
    );
}

/** @param {number} id @param {number} a @param {number} b */
function isLeft(id, a, b) {
    const [from, to] = [Math.min(a, b), Math.max(a, b)];
    return (left.get(id) ?? []).some(([x, y]) => x < to && from < y);
}

/** Les Propositions qu'un lot posé au rang `at` retire. @param {number} id @param {any[]} actions @param {number} at */
function leaveProposed(id, actions, at) {
    let from = -Infinity;
    let proposed = false;
    actions.forEach((a, i) => {
        if (i >= at && isWhollyProposed(a)) {
            proposed = true;
            return;
        }
        const ms = repereOf(a);
        if (ms === null) return;
        if (proposed) leave(id, from, ms);
        from = ms;
        proposed = false;
    });
    if (proposed) leave(id, from, Infinity);
}

/** @param {any} action */
const isUserRoll = (action) => !isWhollyProposed(action) && ROLLS.has(action.kind);

/**
 * Où reprendre après le jet de l'utilisateur au rang `until` : au rang qui suit. Deux de ses jets
 * voisins ne se redemandent que s'il reste à décoder entre eux ; après un jet sans instant, Go refuse.
 *
 * @param {number} id
 * @param {any[]} actions
 * @param {number} until
 */
function resumeSlot(id, actions, until) {
    let slot = until + 1;
    for (; slot < actions.length && isUserRoll(actions[slot]); slot++) {
        const from = repereOf(actions[slot - 1]);
        const to = repereOf(actions.slice(slot).find((a) => isUserRoll(a) && repereOf(a) !== null)) ?? Infinity;
        if (from !== null && isLeft(id, from, to)) break;
    }
    return slot;
}

/**
 * Combien de temps le brouillon doit rester tel quel avant de repartir de l'ancre : qui relit pendant
 * le décodage ne le relance pas à chaque geste.
 */
export const QUIET_MS = 1000;

let lastTag = 0;
// Wails answers each call on a goroutine of its own: sent together, the cancellation of a decoding
// could reach the next one.
/** @type {Promise<unknown>} */
let calls = Promise.resolve();

/** @typedef {{revision: number, actions: any[]}} Draft */

/**
 * Chaque lot est posé sur la révision que le précédent a laissée. Le brouillon changé entre-temps, ou
 * le geste non enregistré, les rangs des lots ne valent plus rien : le décodage repart de l'ancre.
 *
 * @param {DecodingRequest} request
 * @param {object} options
 * @param {boolean} options.noPrior
 * @param {() => Promise<Draft>} options.draft le brouillon, les gestes déjà tapés une fois servis
 * @param {(gesture: any, revision: number) => Promise<Draft | null>} options.record pose un geste sur
 *   cette révision, et rend le brouillon qu'il laisse ; `null` si le brouillon n'y est plus
 * @param {() => void} [options.onerror]
 * @returns {() => void} l'arrêt
 */
export function decodeDraft(request, { noPrior, draft, record, onerror }) {
    const { id } = request;
    let tag = 0;
    let over = false;
    /** @type {Draft} le brouillon sur lequel le prochain lot se pose */
    let doc = { revision: 0, actions: [] };
    /** L'instant d'où part le décodage en cours. */
    let from = -Infinity;
    /** @type {ReturnType<typeof setTimeout> | undefined} */
    let timer;
    /** @type {(() => void)[]} */
    let offs = [];
    const end = () => {
        over = true;
        clearTimeout(timer);
        offs.forEach((off) => off());
    };
    const cancel = () => {
        calls = calls.then(() => CancelTranscriptionAssist()).catch((err) => logger.error('Stopping the decoding failed:', err));
    };
    const current = (/** @type {number} */ t) => !over && t === tag;
    const fail = (/** @type {unknown} */ err) => {
        logger.error('Decoding the video failed:', err);
        if (over) return;
        end();
        onerror?.();
    };
    /** @param {(actions: any[]) => number} slotOf @param {number} [revision] celle dont `slotOf` connaît les rangs */
    const start = async (slotOf, revision) => {
        const t = (tag = ++lastTag);
        const now = await draft();
        if (!current(t)) return;
        if (revision !== undefined && now.revision !== revision) {
            again();
            return;
        }
        doc = now;
        const at = slotOf(doc.actions);
        from =
            doc.actions
                .slice(0, at)
                .map(repereOf)
                .findLast((ms) => ms !== null) ?? -Infinity;
        leave(id, from, repereOf(doc.actions.slice(at).find((a) => isUserRoll(a) && repereOf(a) !== null)) ?? Infinity);
        const body = JSON.stringify({ at, noPrior, trace: request.trace });
        calls = calls.then(() => (current(t) ? StartTranscriptionAssist(id, body, t) : undefined)).catch((err) => current(t) && fail(err));
    };
    const fromAnchor = () => start((actions) => anchorSlot(request, actions)).catch(fail);
    const again = () => {
        tag = ++lastTag;
        cancel();
        const wait = (/** @type {number | undefined} */ seen) => {
            timer = setTimeout(async () => {
                try {
                    const { revision } = await draft();
                    if (over) return;
                    if (revision === seen) fromAnchor();
                    else wait(revision);
                } catch (err) {
                    fail(err);
                }
            }, QUIET_MS);
        };
        draft().then(({ revision }) => over || wait(revision), fail);
    };
    const take = async (/** @type {any} */ batch) => {
        if (!current(batch.tag)) return;
        const next = await record({ Kind: 'assist_propose', At: batch.at, Actions: batch.actions }, doc.revision);
        if (next) leaveProposed(id, doc.actions, batch.at);
        if (!current(batch.tag)) return;
        if (!next) {
            again();
            return;
        }
        doc = next;
        if (!batch.done) return;
        const { until } = batch;
        if (until == null) {
            covered(id, from, Infinity);
            request.decoded = noPrior;
            end();
            return;
        }
        const reached = repereOf(doc.actions[until]);
        if (reached !== null) covered(id, from, reached);
        await start((actions) => resumeSlot(id, actions, until), doc.revision);
    };
    // Go refuses a slot the user's gestures have just taken away: the draft has moved, nothing failed.
    const refused = async (/** @type {any} */ event) => {
        if (!current(event.tag)) return;
        const { revision } = await draft();
        if (!current(event.tag)) return;
        if (revision !== doc.revision) again();
        else fail(event.message);
    };
    /** @type {Promise<unknown>} one event at a time: each batch goes on what the one before it left */
    let events = Promise.resolve();
    const inTurn = (/** @type {(event: any) => Promise<void>} */ serve) => (/** @type {any} */ event) => {
        events = events.then(() => serve(event)).catch(fail);
    };
    offs = [
        EventsOn('transcription-assist:batch', inTurn(take)),
        EventsOn(
            'transcription-assist:cancelled',
            inTurn(async (e) => void (current(e.tag) && end()))
        ),
        EventsOn('transcription-assist:error', inTurn(refused))
    ];
    request.decoded = undefined;
    fromAnchor();
    return () => {
        if (over) return;
        end();
        cancel();
    };
}
