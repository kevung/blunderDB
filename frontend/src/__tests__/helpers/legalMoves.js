/**
 * Un oracle des coups légaux, indépendant de `services/quizPlay.js` : il ne partage avec lui que
 * la forme des positions. Il suit `domain.LegalMoves` — le plus de dés possible, le plus grand dé
 * quand un seul se joue, un coup par plateau final — et rend en plus TOUS les chemins légaux.
 */

const OFF = -1;

/** @typedef {{ from: number, to: number, die: number }} OracleStep */
/** @typedef {{ key: string, paths: OracleStep[][] }} OraclePlay un plateau final, et les suites de pas qui y mènent */

/** Les 21 jets. */
export const ROLLS = [1, 2, 3, 4, 5, 6].flatMap((a) => [1, 2, 3, 4, 5, 6].filter((b) => b <= a).map((b) => [a, b]));

/**
 * Un générateur pseudo-aléatoire à graine (mulberry32).
 * @param {number} seed
 */
export function seeded(seed) {
    let a = seed;
    return () => {
        a = (a + 0x6d2b79f5) | 0;
        let t = Math.imul(a ^ (a >>> 15), 1 | a);
        t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
        return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
}

/**
 * La clé de `domain.boardKey`.
 * @param {any} board
 */
export function oracleKey(board) {
    const letter = (/** @type {number} */ n) => String.fromCharCode(97 + n);
    return board.points.map((/** @type {any} */ p) => `${letter(p.checkers)}${p.checkers ? p.color + 1 : 0}`).join('') + letter(board.bearoff[0]) + letter(board.bearoff[1]);
}

/**
 * Les plateaux après un pas de `die`, chacun avec son pas. Tout est lu dans le repère du joueur :
 * `rel` 25 = sa barre, 1 = son as.
 * @param {any} board
 * @param {number} mover
 * @param {number} die
 */
function oneDie(board, mover, die) {
    const abs = (/** @type {number} */ rel) => (mover === 0 ? rel : 25 - rel);
    const mine = (/** @type {number} */ rel) => (board.points[abs(rel)].color === mover ? board.points[abs(rel)].checkers : 0);
    const rels = Array.from({ length: 25 }, (_, i) => 25 - i);
    const highest = rels.find((r) => mine(r) > 0) ?? 0;
    const out = [];
    for (const rel of highest === 25 ? [25] : rels) {
        if (!mine(rel)) continue;
        const to = rel - die;
        const next = { points: board.points.map((/** @type {any} */ p) => ({ ...p })), bearoff: [...board.bearoff] };
        if (to <= 0) {
            if (highest > 6 || (to < 0 && rel !== highest)) continue;
            next.bearoff[mover] += 1;
        } else {
            const p = next.points[abs(to)];
            if (p.checkers > 0 && p.color !== mover) {
                if (p.checkers > 1) continue;
                const bar = next.points[mover === 0 ? 0 : 25];
                bar.checkers += 1;
                bar.color = 1 - mover;
                p.checkers = 0;
            }
            p.checkers += 1;
            p.color = mover;
        }
        const src = next.points[abs(rel)];
        src.checkers -= 1;
        if (!src.checkers) src.color = -1;
        out.push({ board: next, step: { from: abs(rel), to: to <= 0 ? OFF : abs(to), die } });
    }
    return out;
}

/**
 * Les coups légaux de `position`, un par plateau final, avec tous leurs chemins.
 * @param {any} position
 * @returns {OraclePlay[]}
 */
export function oraclePlays(position) {
    const [a, b] = position.dice;
    const mover = position.player_on_roll;
    /** @type {{ key: string, path: OracleStep[] }[]} */
    const ends = [];
    const explore = (/** @type {any} */ board, /** @type {number[]} */ left, /** @type {OracleStep[]} */ path) => {
        let moved = false;
        for (const die of new Set(left)) {
            const i = left.indexOf(die);
            const rest = [...left.slice(0, i), ...left.slice(i + 1)];
            for (const { board: next, step } of oneDie(board, mover, die)) {
                moved = true;
                explore(next, rest, [...path, step]);
            }
        }
        if (!moved) ends.push({ key: oracleKey(board), path });
    };
    explore(position.board, a === b ? [a, a, a, a] : [a, b], []);
    const most = Math.max(...ends.map((e) => e.path.length));
    if (most === 0) return [];
    const larger = Math.max(a, b);
    const onlyLarger = most === 1 && a !== b && ends.some((e) => e.path.length === 1 && e.path[0].die === larger);
    /** @type {Map<string, OracleStep[][]>} */
    const plays = new Map();
    for (const { key, path } of ends) {
        if (path.length !== most || (onlyLarger && path[0].die !== larger)) continue;
        plays.set(key, [...(plays.get(key) ?? []), path]);
    }
    return [...plays].map(([key, paths]) => ({ key, paths }));
}

/**
 * Une position au hasard du camp `mover` : peu de piles, pour que les chemins se rejoignent
 * souvent. `kind` : `contact` (blots adverses sur le chemin), `bar` ou `bearoff`.
 * @param {() => number} random
 * @param {'contact'|'bar'|'bearoff'} kind
 * @param {number} mover
 */
export function randomPosition(random, kind, mover) {
    const int = (/** @type {number} */ n) => Math.floor(random() * n);
    const points = Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 }));
    const abs = (/** @type {number} */ rel) => (mover === 0 ? rel : 25 - rel);
    const reach = kind === 'bearoff' ? (random() < 0.3 ? 9 : 6) : 24;
    for (let n = 2 + int(3); n > 0; n--) {
        const p = points[abs(1 + int(reach))];
        p.checkers += 1 + int(2);
        p.color = mover;
    }
    if (kind === 'bar') points[abs(25)] = { checkers: 1 + int(2), color: mover };
    for (let n = kind === 'bearoff' ? int(3) : 2 + int(6); n > 0; n--) {
        const p = points[abs(1 + int(24))];
        if (p.checkers === 0) Object.assign(p, { checkers: 1 + int(2), color: 1 - mover });
    }
    return { board: { points, bearoff: [0, 0] }, player_on_roll: mover, dice: [0, 0] };
}
