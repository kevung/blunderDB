/**
 * assistDecoding.js — le décodage de la vidéo d'un brouillon (ADR-0126) : il le lance en Go depuis
 * une ancre, pose chaque lot par un geste `assist_propose`, et reprend après chaque jet de
 * l'utilisateur où le décodeur s'arrête. Un seul à la fois ; arrêté, plus rien de lui n'est posé.
 */

import { EventsOn } from '../../wailsjs/runtime/runtime.js';
import { StartTranscriptionAssist, CancelTranscriptionAssist } from '../../wailsjs/go/gui/App.js';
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
            return at !== null && (at < ms || (at === ms && !a.assist));
        }) + 1;
    while (slot < actions.length && !actions[slot].assist && repereOf(actions[slot]) === null) slot++;
    return slot;
}

/**
 * Où reprendre après le jet de l'utilisateur au rang `until` : entre deux de ses jets, il n'y a
 * rien à proposer.
 *
 * @param {any[]} actions
 * @param {number} until
 */
function resumeSlot(actions, until) {
    let slot = until + 1;
    while (slot < actions.length && !actions[slot].assist && ROLLS.has(actions[slot].kind)) slot++;
    return slot;
}

let lastTag = 0;
// Wails answers each call on a goroutine of its own: sent together, the cancellation of a decoding
// could reach the next one.
/** @type {Promise<unknown>} */
let calls = Promise.resolve();

/**
 * @param {DecodingRequest} request
 * @param {object} options
 * @param {boolean} options.noPrior
 * @param {() => any[]} options.actions les actions du document courant
 * @param {(gesture: any) => Promise<unknown>} options.record
 * @param {() => void} [options.onerror]
 * @returns {() => void} l'arrêt
 */
export function decodeDraft(request, { noPrior, actions, record, onerror }) {
    let tag = 0;
    let over = false;
    /** @type {(() => void)[]} */
    let offs = [];
    const end = () => {
        over = true;
        offs.forEach((off) => off());
    };
    const mine = (/** @type {any} */ event) => !over && event.tag === tag;
    const fail = (/** @type {unknown} */ err) => {
        logger.error('Decoding the video failed:', err);
        if (over) return;
        end();
        onerror?.();
    };
    /** @param {number} at */
    const start = (at) => {
        tag = ++lastTag;
        const body = JSON.stringify({ at, noPrior, trace: request.trace });
        calls = calls.then(() => (over ? undefined : StartTranscriptionAssist(request.id, body, tag))).catch(fail);
    };
    const take = async (/** @type {any} */ batch) => {
        if (!mine(batch)) return;
        await record({ Kind: 'assist_propose', At: batch.at, Actions: batch.actions });
        if (over || !batch.done) return;
        if (batch.until != null) {
            start(resumeSlot(actions(), batch.until));
            return;
        }
        request.decoded = noPrior;
        end();
    };
    offs = [
        EventsOn('transcription-assist:batch', take),
        EventsOn('transcription-assist:cancelled', (/** @type {any} */ e) => mine(e) && end()),
        EventsOn('transcription-assist:error', (/** @type {any} */ e) => mine(e) && fail(e.message))
    ];
    request.decoded = undefined;
    start(anchorSlot(request, actions()));
    return () => {
        if (over) return;
        end();
        calls = calls.then(() => CancelTranscriptionAssist()).catch((err) => logger.error('Stopping the decoding failed:', err));
    };
}
