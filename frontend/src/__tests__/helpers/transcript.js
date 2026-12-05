/**
 * An annotated transcript written by hand, in the exact shape the Wails binding returns: the view
 * derives nothing, so every test states what the engine's Replay would have said.
 */

/** A position with no checker, the cube centred at `cubeValue`, `dice` rolled, at 7-away all. */
export function blankPosition(/** @type {number[]} */ dice = [0, 0], cubeValue = 0) {
    return {
        board: { points: Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 })), bearoff: [0, 0] },
        cube: { owner: -1, value: cubeValue },
        dice,
        score: [7, 7],
        player_on_roll: 0,
        decision_type: 0
    };
}

/** One game, unfinished, spanning `count` actions. */
export const openGame = (count = 1, over = {}) => ({ number: 1, initial_score: [0, 0], winner: -1, points_won: 0, crawford: false, finished: false, first: 0, last: count - 1, ...over });

/**
 * A row is `{ action, notation?, before?, game?, flaws?, has_position? }`: the Action as the document
 * carries it, and what the Replay says of it. An opening or a resignation has no position.
 *
 * @param {any[]} rows
 * @param {any[]} [games]
 * @param {{ header?: object, cursor?: number, entry?: any }} [options]
 */
export function transcriptOf(rows, games = [openGame(rows.length)], { header = { match_length: 7, player1: 'Kévin', player2: 'Alice' }, cursor = 0, entry } = {}) {
    return {
        document: { header, actions: rows.map((r) => r.action), cursor },
        actions: rows.map((r, index) => ({
            index,
            side: r.action.side,
            kind: r.action.kind,
            before: r.before ?? blankPosition(r.action.dice ?? [0, 0]),
            has_position: r.has_position ?? (r.action.kind !== 'opening' && r.action.kind !== 'resign'),
            notation: r.notation ?? '',
            game_index: r.game ?? 0,
            game_number: (r.game ?? 0) + 1,
            score: [0, 0],
            move_number: index,
            inconsistencies: r.flaws ?? []
        })),
        games,
        next: { expects: 'checker', side: 0, position: blankPosition(), crawford: false },
        score: [0, 0],
        cursor,
        ...(entry !== undefined ? { entry } : {})
    };
}
