/**
 * assistDecoding.js — le décodage de la vidéo d'un brouillon (ADR-0126) : il le lance en Go depuis
 * une ancre, pose chaque lot par un geste `assist_propose`, et reprend après chaque jet de
 * l'utilisateur où le décodeur s'arrête. Un seul à la fois ; arrêté, plus rien de lui n'est posé.
 */

import { EventsOn } from '../../wailsjs/runtime/runtime.js';
import { StartTranscriptionAssist, CancelTranscriptionAssist } from '../../wailsjs/go/gui/App.js';
import { bareAction, isWhollyProposed } from './transcriptionAssist.js';
import { get } from 'svelte/store';
import { databasePathStore } from '../stores/databaseStore.js';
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
 * @property {string} [key] la vidéo et la calibration dont la trace est la lecture
 * @property {boolean} [stopped] retirer une Proposition ou annuler un lot l'arrête : rien ne repart d'elle tant qu'une nouvelle demande ne la remplace pas
 * @property {boolean} [failed] son décodage a échoué : il ne repart plus de lui-même
 * @property {boolean} [open] la trace est provisoire, la vidéo se lit encore : Go laisse ouverte la partie où elle s'arrête
 * @property {boolean} [takesOver] elle remplace le décodage d'une trace provisoire de la même lecture : ce qu'il a proposé reste montré jusqu'au lot qui le remplace
 */

/** Ce que Go dit d'un jet que personne n'a placé dans la vidéo (`transcription.ErrNoRepere`). */
export const NO_REPERE = 'has no place in the video';

const ROLLS = new Set(['checker', 'dance', 'unrecorded']);

/**
 * L'instant qui place une action, comme `repereOf` de Go : les dés d'un jet, sinon l'action ; un videau
 * sans instant tient à celui du jet devant lequel il a été écrit.
 *
 * @param {any} action @returns {number | null}
 */
export function repereOf(action) {
    return (ROLLS.has(action?.kind) ? (action.roll_tick_ms ?? action.tick_ms) : (action?.tick_ms ?? action?.roll_tick_ms)) ?? null;
}

/** @param {any[]} actions @param {number} slot passé la réponse au double qui le précède, si elle y est */
function pastAnswer(actions, slot) {
    return actions[slot - 1]?.kind === 'double' && ['take', 'pass'].includes(actions[slot]?.kind) ? slot + 1 : slot;
}

/**
 * Un double sans réponse précède ce rang : qui joue ensuite n'est pas connu, et Go refuse d'en partir. La
 * réponse, ou le double retiré, donne une nouvelle demande.
 *
 * @param {any[]} actions @param {number} slot
 */
export const awaitsAnswer = (actions, slot) => actions[slot - 1]?.kind === 'double';

/**
 * Le rang de l'ancre dans le document d'aujourd'hui. Un rang ne survit pas à un retrait ni à une
 * annulation plus haut : c'est l'instant de l'action qui la précède qui la retient.
 *
 * @param {DecodingRequest} request
 * @param {any[]} actions
 */
export function anchorSlot(request, actions) {
    if (request.afterMs === undefined) {
        const slot = pastAnswer(actions, Math.min(request.at, actions.length));
        const before = actions.slice(0, slot).map(repereOf);
        request.afterMs = before.findLast((ms) => ms !== null) ?? null;
        return slot;
    }
    const ms = request.afterMs;
    if (ms === null) return pastAnswer(actions, Math.min(request.at, actions.length));
    // The action itself first: a Proposition after it may carry an earlier instant, the one the decoder
    // gave to the very roll the user has just inserted.
    let before = actions.findLastIndex((a) => repereOf(a) === ms && !isWhollyProposed(a));
    if (before < 0) before = actions.findIndex((a) => repereOf(a) === ms);
    if (before < 0) before = actions.findLastIndex((a) => (repereOf(a) ?? ms) < ms);
    let slot = before + 1;
    while (slot < actions.length && !isWhollyProposed(actions[slot]) && repereOf(actions[slot]) === null) slot++;
    return pastAnswer(actions, slot);
}

/**
 * Ce qu'il reste à décoder de chaque brouillon, en intervalles de la vidéo : un lot retire les
 * Propositions qu'il dépasse, le dernier toutes celles d'avant le jet où il s'arrête, et deux jets
 * confirmés deviennent voisins sans que rien ait été vu entre eux. Hors de la demande : celle qui remplace un décodage interrompu en hérite.
 *
 * @type {Map<string, [number, number][]>}
 */
const left = new Map();

/** @param {string} id @param {number} a @param {number} b */
function leave(id, a, b) {
    left.set(id, [...(left.get(id) ?? []), [Math.min(a, b), Math.max(a, b)]]);
}

/** @param {string} id @param {number} from @param {number} to */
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

/** @param {string} id @param {number} a @param {number} b */
function isLeft(id, a, b) {
    const [from, to] = [Math.min(a, b), Math.max(a, b)];
    return (left.get(id) ?? []).some(([x, y]) => x < to && from < y);
}

/**
 * Les Propositions qu'un lot posé au rang `at` retire, celles d'avant le rang `to` quand Go le borne.
 *
 * @param {string} id @param {any[]} actions @param {number} at @param {number | undefined} to
 */
function leaveProposed(id, actions, at, to) {
    const end = to ?? actions.length;
    let from = -Infinity;
    let proposed = false;
    actions.forEach((a, i) => {
        if (i >= at && i < end && isWhollyProposed(a)) {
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
 * @param {string} id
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
 * Le document n'a changé, avant le rang `before`, que par des Propositions confirmées : leur contenu
 * est le même, et tout ce qui est au rang `before` et après est resté tel quel.
 *
 * @param {any[]} was @param {any[]} now @param {number} before
 */
export function onlyMarksBefore(was, now, before) {
    if (was.length !== now.length) return false;
    return was.every((a, i) => (i < before ? bareAction(a) === bareAction(now[i]) && (!now[i].assist || !!a.assist) : JSON.stringify(a) === JSON.stringify(now[i])));
}

/**
 * Chaque lot est posé sur la révision que le précédent a laissée. Le brouillon changé entre-temps, ou
 * le geste non enregistré, les rangs des lots ne valent plus rien : le décodage repart de l'ancre.
 *
 * @param {DecodingRequest} request
 * @param {object} options
 * @param {boolean} options.noPrior
 * @param {() => Promise<Draft>} options.draft le brouillon, les gestes déjà tapés une fois servis
 * @param {(gesture: any, revision: number, wanted: () => boolean) => Promise<Draft | null>} options.record
 *   pose un geste sur cette révision, tant que `wanted`, et rend le brouillon qu'il laisse ; `null` si le
 *   brouillon n'y est plus
 * @param {(reason: unknown) => void} [options.onerror]
 * @param {(phase: 'waiting' | 'unanswered' | 'landing' | 'done') => void} [options.onphase] `waiting` : ce qui est au document après l'ancre ne vaut
 *   plus et attend le premier lot ; `unanswered` : de même, tant que le double qui précède l'ancre est sans réponse ; `landing` : les lots arrivent ; `done` : arrêté ou fini
 * @param {(ms: number) => void} [options.onreach] l'instant de la vidéo jusqu'où le dernier lot a écrit
 * @returns {() => void} l'arrêt
 */
export function decodeDraft(request, { noPrior, draft, record, onerror, onphase = () => {}, onreach = () => {} }) {
    const { id } = request;
    // What is left to decode is kept by base too: the same number in another one is another draft.
    const key = `${get(databasePathStore)}\u0000${id}`;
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
        if (!over) onphase('done');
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
        request.failed = true;
        end();
        onerror?.(err);
    };
    /** @param {(actions: any[]) => number} slotOf @param {number} [revision] celle dont `slotOf` connaît les rangs */
    const start = async (slotOf, revision) => {
        const t = (tag = ++lastTag);
        const now = await draft();
        if (!current(t)) return;
        if (revision !== undefined && now.revision !== revision && !onlyMarksBefore(doc.actions, now.actions, now.actions.length)) {
            again();
            return;
        }
        doc = now;
        const at = slotOf(doc.actions);
        if (awaitsAnswer(doc.actions, at)) {
            onphase('unanswered');
            return;
        }
        from =
            doc.actions
                .slice(0, at)
                .map(repereOf)
                .findLast((ms) => ms !== null) ?? -Infinity;
        leave(key, from, repereOf(doc.actions.slice(at).find((a) => isUserRoll(a) && repereOf(a) !== null)) ?? Infinity);
        const body = JSON.stringify({ at, noPrior, trace: request.trace, ...(request.open ? { open: true } : {}) });
        calls = calls.then(() => (current(t) ? StartTranscriptionAssist(id, body, t) : undefined)).catch((err) => current(t) && fail(err));
    };
    const fromAnchor = () => {
        onphase('waiting');
        return start((actions) => anchorSlot(request, actions)).catch(fail);
    };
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
        // Only what the batch has gone past is replaced: the rest stays until a batch reaches it.
        const gesture = { Kind: 'assist_propose', At: batch.at, ...(batch.to != null ? { To: batch.to, HasTo: true } : {}), Actions: batch.actions };
        const wanted = () => current(batch.tag);
        let next = await record(gesture, doc.revision, wanted);
        while (!next && wanted()) {
            // A Proposition confirmed before this lot changes neither ranks nor boards: nothing starts over.
            const now = await draft();
            if (!wanted() || !onlyMarksBefore(doc.actions, now.actions, batch.at)) break;
            next = await record(gesture, now.revision, wanted);
        }
        if (next) leaveProposed(key, doc.actions, batch.at, batch.to);
        if (!current(batch.tag)) return;
        if (next) {
            onphase('landing');
            // As far as Go took the old Propositions away: the latest instant of the batch.
            const instants = batch.actions.map(repereOf).filter((/** @type {number | null} */ ms) => ms !== null);
            if (instants.length) onreach(Math.max(...instants));
        }
        if (!next) {
            again();
            return;
        }
        doc = next;
        if (!batch.done) return;
        const { until } = batch;
        if (until == null) {
            // A provisional trace stops where the reading is: what comes after is still to decode.
            if (!request.open) {
                covered(key, from, Infinity);
                request.decoded = noPrior;
            }
            end();
            return;
        }
        const reached = repereOf(doc.actions[until]);
        if (reached !== null) covered(key, from, reached);
        await start((actions) => resumeSlot(key, actions, until), doc.revision);
    };
    // Go refuses a slot the user's gestures have just taken away: the draft has moved, nothing failed.
    const refused = async (/** @type {any} */ event) => {
        if (!current(event.tag)) return;
        const now = await draft();
        if (!current(event.tag)) return;
        if (now.revision !== doc.revision) again();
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
    request.failed = undefined;
    fromAnchor();
    return () => {
        if (over) return;
        end();
        cancel();
    };
}
