/**
 * assistRecalc.js — ce qu'un geste fait au décodage de la vidéo (ADR-0126). Le décodeur est une
 * chaîne : une correction ou une insertion avant des Propositions les périme, et la suite se décode à
 * nouveau depuis elle ; en retirer une ou annuler un lot arrête tout jusqu'à une nouvelle demande ; en
 * confirmer une ne change ni les rangs ni les plateaux et ne relance rien.
 *
 * La cause vient du geste envoyé, et d'une annulation par ce que le moteur dit avoir défait : deux
 * documents ne la disent pas. Un lot plus court que l'ancienne suite et une Proposition retirée
 * laissent le même document. Les documents ne donnent que le rang.
 */

import { anchorSlot } from './assistDecoding.js';
import { bareAction, isWhollyProposed } from './transcriptionAssist.js';

/**
 * - `none` : rien pour le décodage ; `lot` compte les lots posés (1) ou défaits (-1) quand c'en est un
 * - `stop` : l'utilisateur ne veut pas de ce qui est proposé
 * - `edit` : ce qui suit le rang `at` ne vaut plus. `restart` : le décodage en route ne le verra pas
 *   de lui-même ; `moved` : par une annulation ou un rétablissement ; `timing` : un Repère seul
 *
 * @typedef {{ kind: 'none', lot?: number }
 *   | { kind: 'stop', lot?: number }
 *   | { kind: 'edit', at: number, restart?: boolean, moved?: 'undo' | 'redo', timing?: boolean }} Change
 */

/** Le premier rang où les deux suites diffèrent, -1 si aucune. @param {any[]} before @param {any[]} after */
function firstChange(before, after) {
    const n = Math.max(before.length, after.length);
    for (let i = 0; i < n; i++) if (!before[i] || !after[i] || bareAction(before[i]) !== bareAction(after[i])) return i;
    return -1;
}

/**
 * Le rang, dans `after`, du premier fait de l'utilisateur que `before` n'a pas : un lot écrit d'abord
 * la correction choisie et pas encore validée sur une Proposition qu'il remplace.
 *
 * @param {any[]} before @param {any[]} after
 */
function newFact(before, after) {
    const known = before.filter((a) => !isWhollyProposed(a)).map(bareAction);
    let k = 0;
    return after.findIndex((a) => !isWhollyProposed(a) && bareAction(a) !== known[k++]);
}

/**
 * Ce que le geste `kind`, qui a mené du document `before` au document `after`, est pour le décodage.
 *
 * @param {string} kind
 * @param {string | undefined} moved ce que le moteur dit qu'une annulation ou un rétablissement a passé
 * @param {any[]} before
 * @param {any[]} after
 * @param {number[]} [slots] les rangs que `delete_many` a retirés
 * @returns {Change}
 */
export function changeOf(kind, moved, before, after, slots) {
    if (kind === 'undo' && moved === 'assist_propose') return { kind: 'stop', lot: -1 };
    const at = firstChange(before, after);
    // The same plays proposed again: only what is said of them may have changed, and that is a step to undo.
    if (at < 0 && kind === 'assist_propose') return JSON.stringify(before) === JSON.stringify(after) ? { kind: 'none' } : { kind: 'none', lot: 1 };
    // A Proposition confirmed, a header, a move of the Cursor.
    if (at < 0) return { kind: 'none' };
    switch (kind) {
        case 'undo':
            // The Propositions come back; what stopped with them does not start again.
            if (moved === 'assist_withdraw') return { kind: 'none' };
            if (moved === 'swap_players') return { kind: 'stop' };
            return { kind: 'edit', at: isWhollyProposed(after[at]) || !after[at] ? at : at + 1, moved: 'undo' };
        case 'redo': {
            const again = changeOf(moved ?? '', undefined, before, after);
            return again.kind === 'edit' ? { ...again, moved: 'redo' } : again;
        }
        case 'assist_propose': {
            const typed = newFact(before, after);
            return typed < 0 ? { kind: 'none', lot: 1 } : { kind: 'edit', at: typed + 1, restart: true };
        }
        case 'assist_withdraw':
            return { kind: 'stop' };
        case 'swap_players':
            // The calibration says which checkers are player 1's: read on, the video would be read the wrong way.
            return { kind: 'stop' };
        case 'delete':
            return isWhollyProposed(before[at]) ? { kind: 'stop' } : { kind: 'edit', at };
        case 'delete_many':
            // One Proposition among them is enough: decoded again, it would come back. A correction
            // under way, written first, is a fact of the user like any other. A redo does not say what
            // it removed, and needs not: the decoding its first time stopped still is.
            if (slots?.some((i) => isWhollyProposed(before[i]))) return { kind: 'stop' };
            return { kind: 'edit', at: slots && at < Math.min(...slots) ? at + 1 : at };
        case 'set_timecode':
            // The Repère the user put on a Proposition holds: the rest is decoded after it.
            return { kind: 'edit', at: at + 1, timing: true };
        default:
            return { kind: 'edit', at: isWhollyProposed(after[at]) || !after[at] ? at : at + 1 };
    }
}

/**
 * La demande en place et ce que vaut la suite : `stale`, les Propositions après l'ancre sont d'avant une
 * correction et attendent leur premier lot ; `lots`, combien en sont posés depuis, à défaire.
 *
 * @typedef {{ request: import('./assistDecoding.js').DecodingRequest, stale: boolean, lots: number }} Decoding
 */

/**
 * Ce que le changement laisse du décodage. Une demande qui n'a pas fini garde la plus ancienne des deux
 * ancres : son premier lot a déjà retiré ce qui suit la sienne.
 *
 * @param {Decoding} decoding
 * @param {Change} change
 * @param {any[]} actions le document d'aujourd'hui
 * @returns {Decoding}
 */
export function follow(decoding, change, actions) {
    const { request, stale, lots } = decoding;
    if (change.kind !== 'edit') {
        const left = Math.max(0, lots + (change.lot ?? 0));
        // The last batch undone gives back what it had replaced.
        const back = change.lot === -1 && lots === 1;
        return { request: change.kind === 'stop' && !request.stopped ? { ...request, stopped: true } : request, stale: change.lot === 1 ? false : stale || back, lots: left };
    }
    // Undoing on past the batch gives back the document the Propositions were made on, and redoing takes
    // it away again: neither is a request.
    if (request.stopped && change.moved) return { request, stale: change.moved === 'redo', lots: 0 };
    const held = request.decoded === undefined ? anchorSlot(request, actions) : null;
    if (change.timing && held === null && !actions.slice(change.at - 1).some(isWhollyProposed)) return decoding;
    // Past the anchor of a decoding under way, its next batch finds the draft changed and it starts over.
    if (held !== null && !request.stopped && !request.failed && !change.restart && change.at > held) return { request, stale: true, lots: 0 };
    return { request: requestFrom(request, held === null ? change.at : Math.min(held, change.at), actions), stale: true, lots: 0 };
}

/**
 * Une nouvelle demande sur la même lecture de la vidéo, depuis le rang `at` du document `actions`.
 *
 * @param {import('./assistDecoding.js').DecodingRequest} request
 * @param {number} at
 * @param {any[]} actions
 * @returns {import('./assistDecoding.js').DecodingRequest}
 */
export function requestFrom({ id, key, trace }, at, actions) {
    const next = { id, key, trace, at };
    // The anchor is held by its instant from now on: the next gesture may move the slots.
    anchorSlot(next, actions);
    return next;
}
