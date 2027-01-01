/**
 * transcriptionCube.js — la valeur du videau tapée sur une fin de partie (geste Go
 * `cube_value`). Un double accepté ne se voit pas dans une vidéo : l'utilisateur dit la valeur,
 * le moteur écrit les doubles et prises qui l'atteignent.
 */

/**
 * La fin de partie que nomme l'Action `at` — sa passe ou son abandon, ou le double auquel la
 * passe répond — avec la valeur du videau qu'elle porte (sur une passe, avant l'offre) ; `proposed`
 * quand la fin vient de l'assistant ou que la partie porte des doubles écrits pour une valeur
 * tapée. `null` ailleurs.
 *
 * @param {any} annotated
 * @param {number} at
 * @returns {{ end: number, value: number, proposed: boolean } | null}
 */
export function gameEndAt(annotated, at) {
    const actions = annotated?.document?.actions ?? [];
    const here = actions[at];
    if (!here) return null;
    let end = at;
    if (here.kind === 'double' && actions[at + 1]?.kind === 'pass') end = at + 1;
    else if (here.kind !== 'pass' && here.kind !== 'resign') return null;
    const game = annotated?.games?.[annotated?.actions?.[end]?.game_index ?? -1];
    if (!game?.finished || game.last !== end) return null;
    const level = actions[end].kind === 'resign' ? Math.max(actions[end].level ?? 1, 1) : 1;
    const ending = actions[end].kind === 'pass' ? [end - 1, end] : [end];
    const proposed = ending.some((i) => actions[i]?.assist?.reason === 'gameEnd') || actions.slice(game.first, end).some((/** @type {any} */ a) => a.assist?.reason === 'cubeValue');
    return { end, value: Math.max(1, Math.round(game.points_won / level)), proposed };
}

/**
 * La valeur que demande une commande `CUBE_VALUE` : tapée, ou la valeur actuelle doublée ou
 * divisée par deux ; `null` quand il n'y a rien sous 1.
 *
 * @param {{ value?: number, step?: number }} command
 * @param {number} current
 * @returns {number | null}
 */
export function nextCubeValue(command, current) {
    if (command.value) return command.value;
    if (command.step === 1) return current * 2;
    return current > 1 ? current / 2 : null;
}
