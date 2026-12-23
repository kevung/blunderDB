/**
 * What a stored record says was PLAYED, as predicates the move and cube tables highlight with.
 * `playedMoves`/`playedCubeActions` are every play seen in every match reaching the position (right
 * while browsing); `playedMove`/`playedCubeAction` is the one play of the match being walked, the
 * only one highlighted in MATCH mode. Shared with the Anki review (ADR-0025 rule 6).
 */
import { normalizeCubeAction } from './cubeAction.js';
import { engineMarksHits, foldBearoff, resolveBoard } from './moveNotation.js';

/**
 * Normalize a move string for comparison by sorting individual moves:
 * "5/2 5/4" and "5/4 5/2" are the same move written in a different order, "2/0" and "2/off" the same
 * bear-off.
 */
/**
 * @typedef {object} PlayedRecord
 * @property {string} [playedMove]
 * @property {string[]} [playedMoves]
 * @property {string} [playedCubeAction]
 * @property {string[]} [playedCubeActions]
 */

/** @param {string | null | undefined} move */
export function normalizeMoveString(move) {
    if (!move) return '';
    return move.split(' ').map(foldBearoff).sort().join(' ');
}

/**
 * One play has several spellings (« 24/20 20/14 », « 24/18 18/14 », « 24/14 »): with the position
 * the record belongs to, two moves are the same when they leave the same board; without it, or when
 * a text may leave several boards, when they are written the same up to the order. The dialect of
 * the recorded play is unknown: a blot it passes without a star may have been hit.
 *
 * @param {PlayedRecord | null | undefined} analysis stored record (analysisStore's shape)
 * @param {{ matchMode?: boolean, position?: any }} opts
 * @returns {(move: {move?: string, analysisEngine?: string}) => boolean}
 */
export function playedMovePredicate(analysis, { matchMode = false, position = null } = {}) {
    // `playedMove` alone: records written before the field was pluralised.
    const played = [analysis?.playedMove, ...(matchMode ? [] : (analysis?.playedMoves ?? []))].filter((m) => !!m);
    const texts = new Set(played.map(normalizeMoveString));
    const boards = new Set(played.map((m) => resolveBoard(position, /** @type {string} */ (m), false)).filter((key) => key !== null));
    return (move) => {
        if (!move?.move) return false;
        if (texts.has(normalizeMoveString(move.move))) return true;
        const key = boards.size > 0 ? resolveBoard(position, move.move, engineMarksHits(move.analysisEngine) === true) : null;
        return key !== null && boards.has(key);
    };
}

/**
 * @param {PlayedRecord | null | undefined} analysis stored record (analysisStore's shape)
 * @param {{ matchMode?: boolean }} opts
 * @returns {(action: string) => boolean}
 */
export function playedCubeActionPredicate(analysis, { matchMode = false } = {}) {
    return (action) => {
        const actionParts = normalizeCubeAction(action);

        if (matchMode) {
            if (!analysis?.playedCubeAction) return false;
            const playedParts = normalizeCubeAction(analysis.playedCubeAction);
            return actionParts.every((a) => playedParts.includes(a));
        }

        const allPlayedParts = new Set();
        for (const played of analysis?.playedCubeActions ?? []) {
            for (const part of normalizeCubeAction(played)) allPlayedParts.add(part);
        }
        if (allPlayedParts.size === 0 && analysis?.playedCubeAction) {
            for (const part of normalizeCubeAction(analysis.playedCubeAction)) allPlayedParts.add(part);
        }
        if (allPlayedParts.size === 0) return false;
        return actionParts.every((a) => allPlayedParts.has(a));
    };
}
