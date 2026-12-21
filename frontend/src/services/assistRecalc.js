/**
 * assistRecalc.js — ce qu'un changement du document fait au décodage de la vidéo (ADR-0126). Le
 * décodeur est une chaîne : une correction ou une insertion avant des Propositions les périme, et la
 * suite se décode à nouveau depuis elle ; en retirer une ou annuler un lot arrête tout jusqu'à une
 * nouvelle demande ; en confirmer une ne change ni les rangs ni les plateaux et ne relance rien.
 */

import { anchorSlot } from './assistDecoding.js';
import { isWhollyProposed } from './transcriptionAssist.js';

/** L'Action sans ce que l'assistant en dit : ce qui, d'elle, est au document. @param {any} action */
function contentOf(action) {
    if (!action) return '';
    return JSON.stringify({ ...action, assist: undefined });
}

/** Le même jet, du même camp : ce qui reconnaît une Action d'une autre. @param {any} a @param {any} b */
const sameRoll = (a, b) => a?.side === b?.side && JSON.stringify(a?.dice) === JSON.stringify(b?.dice);

/**
 * @typedef {{ kind: 'none' }
 *   | { kind: 'batch' }
 *   | { kind: 'marks' }
 *   | { kind: 'stop' }
 *   | { kind: 'edit', at: number }} Change
 */

/**
 * Ce que le passage du document `before` au document `after` est pour le décodage.
 *
 * @param {any[]} before
 * @param {any[]} after
 * @returns {Change}
 */
export function classifyChange(before, after) {
    const n = Math.max(before.length, after.length);
    let i = 0;
    while (i < n && contentOf(before[i]) === contentOf(after[i]) && isWhollyProposed(before[i]) === isWhollyProposed(after[i]) && !!before[i]?.assist === !!after[i]?.assist) i++;
    if (i === n) return before.length === after.length && before.every((a, k) => JSON.stringify(a) === JSON.stringify(after[k])) ? { kind: 'none' } : { kind: 'marks' };
    const p = before[i];
    const q = after[i];
    // Same content, only the mark moved: a Proposition confirmed, or its state changed.
    if (p && q && contentOf(p) === contentOf(q)) {
        const rest = after.slice(i + 1).every((a, k) => contentOf(a) === contentOf(before[i + 1 + k])) && before.length === after.length;
        return rest ? { kind: 'marks' } : { kind: 'edit', at: i + 1 };
    }
    // A lot landed: what the decoder wrote is not a correction.
    if (q && isWhollyProposed(q)) return { kind: 'batch' };
    if (p && isWhollyProposed(p) && !q) return { kind: 'stop' };
    if (p?.assist && q && sameRoll(p, q) && !q.notation && !q.assist && q.kind === p.kind) return { kind: 'stop' };
    return { kind: 'edit', at: q && !isWhollyProposed(q) ? i + 1 : i };
}

/**
 * La demande qui suit un changement : la même, arrêtée, ou une nouvelle depuis le rang du changement.
 * Une demande qui n'a pas fini garde la plus ancienne des deux ancres : son premier lot a déjà retiré
 * ce qui suit la sienne.
 *
 * @param {import('./assistDecoding.js').DecodingRequest & { stopped?: boolean }} request
 * @param {Change} change
 * @param {any[]} actions le document d'aujourd'hui
 * @returns {import('./assistDecoding.js').DecodingRequest & { stopped?: boolean }}
 */
export function requestAfter(request, change, actions) {
    switch (change.kind) {
        case 'stop':
            return request.stopped ? request : { ...request, stopped: true };
        case 'edit': {
            const held = request.decoded === undefined ? anchorSlot(request, actions) : null;
            // The anchor of a decoding under way stands when the change is past it: it restarts by itself.
            if (held !== null && !request.stopped && change.at >= held) return request;
            const at = held === null ? change.at : Math.min(held, change.at);
            return { id: request.id, trace: request.trace, at };
        }
        default:
            return request;
    }
}
