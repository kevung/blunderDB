/**
 * La trace d'observations : tout ce que les passes ont lu d'une vidéo, en nombres. C'est ce que Go reçoit
 * (`pkg/blunderdb/assist/trace.go`, qui la vérifie) et ce qu'on enregistre pour un banc. Les grands
 * tableaux sont des float32 ou int32 petit-boutistes, en base64.
 */

/**
 * @typedef {{ homeRight: boolean, player1Light: boolean }} TraceView ce que la calibration dit du plateau
 *
 * @typedef {object} Trace
 * @property {number} version
 * @property {number} durationMs
 * @property {{ radius: number, ms: string, peaks: string, logp: string, black: number[], endMs: number | null }} dice
 * @property {TraceView | null} view null avant la passe des repos, comme `rests` est vide
 * @property {{ previousEndMs: number | null, rollMs: number, ms: number, points: string, bar: string, seen: string }[]} rests
 */

/** Celle de `assist.TraceVersion`. */
export const TRACE_VERSION = 1;

/** `fromCharCode` prend ses octets en arguments, dont le nombre est borné. */
const CHUNK = 0x8000;

/** @param {Float32Array | Int32Array} values @returns {string} */
function base64(values) {
    const view = new DataView(new ArrayBuffer(values.length * 4));
    const set = values instanceof Float32Array ? view.setFloat32 : view.setInt32;
    values.forEach((/** @type {number} */ v, /** @type {number} */ i) => set.call(view, i * 4, v, true));
    const bytes = new Uint8Array(view.buffer);
    let text = '';
    for (let at = 0; at < bytes.length; at += CHUNK) text += String.fromCharCode(...bytes.subarray(at, at + CHUNK));
    return btoa(text);
}

/**
 * @param {object} options
 * @param {number} options.durationMs
 * @param {import('./dicePass.js').DiceCache} options.dice
 * @param {TraceView} [options.view] dû dès qu'il y a des repos
 * @param {import('./restPass.js').Rest[]} [options.rests]
 * @returns {Trace}
 */
export function buildTrace({ durationMs, dice, view, rests = [] }) {
    return {
        version: TRACE_VERSION,
        // The last picture comes strictly before the end, even by a fraction of a millisecond.
        durationMs: Math.ceil(durationMs),
        dice: { radius: dice.radius, ms: base64(dice.ms), peaks: base64(dice.peaks), logp: base64(dice.logp), black: dice.black, endMs: dice.endMs },
        view: view ? { homeRight: view.homeRight, player1Light: view.player1Light } : null,
        rests: rests.map(({ previousEndMs, rollMs, ms, points, bar, seen }) => ({ previousEndMs, rollMs, ms, points: base64(points), bar: base64(bar), seen: base64(seen) }))
    };
}
