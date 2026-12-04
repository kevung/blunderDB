// Le contexte d'un XGID (ce qui suit le plateau) lu champ par champ, pour le dire en mots et
// pour le corriger dans un brouillon. L'écriture d'une correction passe par Go
// (SetDocumentVerdicts, SetDocumentContext), qui en refait la validation.

/**
 * @typedef {{cube: number, owner: number, turn: number, dice: string, bottom: number, top: number, crawford: number, length: number, max: string}} XgidContext
 * cube : la puissance de deux du videau ; owner : 1 le joueur du bas, -1 celui du haut, 0 centré ;
 * turn : 1 le joueur du bas au trait, -1 celui du haut ; dice : « 00 » sans dés ; length : 0 en money.
 */

/**
 * @param {string} ctx le contexte seul (« 0:0:1:00:0:0:0:0:10 ») ou un XGID entier
 * @returns {XgidContext|null}
 */
export function parseContext(ctx) {
    const s = (ctx ?? '').trim().replace(/^XGID=/i, '');
    let f = s.split(':');
    if (f.length === 10) f = f.slice(1);
    if (f.length !== 9) return null;
    const n = (/** @type {string} */ v) => Number.parseInt(v, 10) || 0;
    return { cube: n(f[0]), owner: n(f[1]), turn: n(f[2]) || 1, dice: /^[0-6]{2}$/.test(f[3]) ? f[3] : '00', bottom: n(f[4]), top: n(f[5]), crawford: n(f[6]), length: n(f[7]), max: f[8] };
}

/**
 * Les points qui restent à chaque joueur pour gagner le match, null en money.
 * @param {XgidContext} c
 * @returns {{bottom: number, top: number}|null}
 */
export function awayOf(c) {
    return c.length > 0 ? { bottom: c.length - c.bottom, top: c.length - c.top } : null;
}

/**
 * Le champ Score d'un patch (document.ContextPatch) pour un score dit en points restants :
 * un match à la plus grande des deux distances, Crawford quand un seul joueur est à 1 point.
 * @param {{bottom: number, top: number}|null} away null en money
 */
export function scoreField(away) {
    if (!away) return '0:0:0:0';
    const length = Math.max(away.bottom, away.top);
    const crawford = (away.bottom === 1) !== (away.top === 1) ? 1 : 0;
    return `${length - away.bottom}:${length - away.top}:${crawford}:${length}`;
}

/**
 * Pose sur un XGID les champs d'un patch (document.ContextPatch : dice, cube, turn, score, dans
 * l'écriture de l'XGID) ; un champ absent garde la lecture. Rend l'XGID tel quel s'il n'en a pas.
 * @param {string} xgid
 * @param {{dice?: string, cube?: string, turn?: string, score?: string}} patch
 */
export function patchXgid(xgid, patch) {
    const prefixed = /^XGID=/i.test(xgid);
    const f = xgid.replace(/^XGID=/i, '').split(':');
    if (f.length !== 10) return xgid;
    /** @type {[number, string|undefined][]} */
    const at = [
        [1, patch.cube],
        [3, patch.turn],
        [4, patch.dice],
        [5, patch.score]
    ];
    for (const [i, v] of at) if (v) v.split(':').forEach((x, k) => (f[i + k] = x));
    return (prefixed ? 'XGID=' : '') + f.join(':');
}

/**
 * Les pions de chaque camp sur le plateau d'un XGID et sortis : [bas, haut].
 * @param {string} xgid
 * @returns {[number, number]|null}
 */
export function checkerTotals(xgid) {
    const board = (xgid ?? '').replace(/^XGID=/i, '').split(':')[0];
    if (!board || board.length !== 26) return null;
    /** @type {[number, number]} */
    const out = [0, 0];
    for (const ch of board) {
        if (ch >= 'A' && ch <= 'P') out[0] += ch.charCodeAt(0) - 64;
        else if (ch >= 'a' && ch <= 'p') out[1] += ch.charCodeAt(0) - 96;
    }
    return out;
}
