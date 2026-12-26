/** assistPick.js — ce que le panneau fait des lectures de l'assistant : quel jet lire, quelle ligne montrer. */

/** Retard admis de la lecture sur la vidéo : une fenêtre de lecture, plus le temps de la lire. */
const LAG_MS = 4000;

/**
 * Le jet à lire, ou null : une Action en cours de saisie, dont on sait quand les dés sont tombés.
 *
 * @param {any} annotated
 * @param {any} position la Position d'avant le jet, dés et camp au trait posés
 * @param {number | null} rollMs
 * @param {string | number | null} draftId
 * @returns {import('./moveAssistant.js').Roll | null}
 */
export function rollToRead(annotated, position, rollMs, draftId) {
    const actions = annotated?.actions ?? [];
    const entry = annotated?.entry;
    if (rollMs === null || !position || entry?.replacing) return null;
    const at = entry?.at ?? actions.length;
    const next = actions.slice(at).find((/** @type {any} */ a) => a.roll_tick_ms != null)?.roll_tick_ms ?? null;
    return {
        key: JSON.stringify([draftId, at, position.player_on_roll, position.dice, position.board, rollMs]),
        position,
        rollMs,
        previousEndMs: actions[at - 1]?.tick_ms ?? null,
        // A roll typed out of order says nothing about where this one's play ends.
        nextRollMs: next !== null && next > rollMs ? next : null
    };
}

/**
 * L'état d'un coup lu que le jet suivant écrit. Une lecture nette n'en fait pas un coup sûr : le doute
 * n'est calibré sous l'a priori d'aucun moteur en service, et tout ce que l'assistant écrit se vérifie.
 */
export const READ_STATE = 'check';

/** @param {{ from: number, to: number }[] | null | undefined} steps */
const pathOf = (steps) => (steps ?? []).map((s) => `${s.from}/${s.to}`).join(' ');

/**
 * Le rang, dans la liste montrée, du coup lu : il se nomme par ses pas, un rang ne valant que dans la
 * liste où il a été pris. -1 sans coup, ou si la liste ne l'a pas.
 *
 * @param {import('./moveAssistant.js').Verdict | null | undefined} verdict
 * @param {{ steps?: { from: number, to: number }[] }[]} ranked
 */
export function rowOf(verdict, ranked) {
    const seen = pathOf(verdict?.steps);
    return seen ? ranked.findIndex((row) => pathOf(row.steps) === seen) : -1;
}

/**
 * La ligne que le jet suivant doit enregistrer, -1 pour celle du moteur : le coup lu nettement, si la vidéo
 * est lue jusqu'où elle est jouée ou si la réponse de l'adversaire est déjà vue.
 *
 * @param {import('./moveAssistant.js').MoveReading} reading
 * @param {{ steps?: { from: number, to: number }[] }[]} ranked
 * @param {number} nowMs
 */
export function pickToShow({ verdict, readToMs, problem }, ranked, nowMs) {
    if (problem || verdict?.state !== 'sure') return -1;
    if (!verdict.answered && readToMs < nowMs - LAG_MS) return -1;
    return rowOf(verdict, ranked);
}
