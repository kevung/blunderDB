// duelFlight.js — le coup du Bot rejoué au plateau, pion par pion et saut par saut. Pur : le
// plan (qui part d'où, où il s'arrête, qui est frappé), l'horaire, et l'image à l'instant `t`.
// Le plateau convertit les places en pixels ; rien ici ne lit un store ni ne dessine.
//
// Indices du modèle (domain) : barre de White = 0, barre de Black = 25, points 1..24, sortie = -1.
// Un pas (`CheckerStep`) vaut un dé : un pion qui en joue deux s'arrête sur la flèche du milieu.

/** @typedef {{ checkers: number, color: number }} Point */
/** @typedef {{ points: Point[], bearoff: number[] }} Board */
/** @typedef {{ from: number, to: number }} Step */
/** A checker's place: a model point (or OFF) and its slot in the stack, 0 at the edge. */
/** @typedef {{ point: number, slot: number, color: number }} Spot */
/** @typedef {{ from: Spot, to: Spot, start: number, end: number }} Leg */
/** @typedef {{ color: number, from: Spot, to: Spot, start: number, end: number }} Hit */
/** @typedef {{ color: number, origin: number, legs: Leg[], hits: Hit[], start: number, end: number }} Flight */
/** @typedef {{ boards: Board[], flights: Flight[], total: number }} Timeline */
/** @typedef {{ color: number, from: Spot, to: Spot, progress: number, hit: boolean }} Mover */
/** @typedef {{ board: Board, movers: Mover[], done: boolean }} Frame */

export const OFF = -1;
const NONE = -1;
const WHITE_BAR = 0;
const BLACK_BAR = 25;

/** The setting's values, from none to the slowest. */
export const ANIMATION_SPEEDS = /** @type {const} */ (['off', 'fast', 'normal', 'slow']);

/** How long each speed stretches the base timing. */
const SCALE = { fast: 0.55, normal: 1, slow: 1.7 };

/**
 * Base timing in ms, at `normal`. The dice show alone first so the roll is read before anything
 * moves; a hit checker travels faster than the hitter so it never holds the next checker back.
 */
export const TIMING = Object.freeze({ dice: 300, hop: 280, stop: 90, gap: 120, hit: 170 });

/**
 * One of TIMING's durations at `speed`, in ms.
 * @param {keyof typeof TIMING} what
 * @param {string} speed
 */
export function scaled(what, speed) {
    return TIMING[what] * (SCALE[/** @type {keyof typeof SCALE} */ (speed)] ?? 1);
}

/**
 * Seconds per hop at `speed`, for the setting's tooltip.
 * @param {string} speed
 */
export function hopSeconds(speed) {
    const scale = SCALE[/** @type {keyof typeof SCALE} */ (speed)];
    return scale ? Math.round((TIMING.hop * scale) / 10) / 100 : 0;
}

/** @param {number} side */
const barOf = (side) => (side === 0 ? BLACK_BAR : WHITE_BAR);

/** @param {Board} board */
function cloneBoard(board) {
    return { points: board.points.map((p) => ({ checkers: p.checkers, color: p.color })), bearoff: [board.bearoff?.[0] ?? 0, board.bearoff?.[1] ?? 0] };
}

/**
 * @param {Board} board
 * @param {number} point
 */
function take(board, point) {
    const p = board.points[point];
    if (!p || p.checkers <= 0) return;
    p.checkers--;
    if (p.checkers === 0) p.color = NONE;
}

/**
 * @param {Board} board
 * @param {number} point
 * @param {number} color
 */
function put(board, point, color) {
    if (point === OFF) {
        board.bearoff[color]++;
        return;
    }
    const p = board.points[point];
    p.checkers++;
    p.color = color;
}

/**
 * The opponent blot a step lands on, read from the board rather than the step's flag: the board
 * is what is drawn.
 * @param {Board} board
 * @param {number} point
 * @param {number} side
 */
function isBlot(board, point, side) {
    if (point < 1 || point > 24) return false;
    const p = board.points[point];
    return p.checkers === 1 && p.color === 1 - side;
}

/**
 * @param {Board} board
 * @param {number} point
 * @param {number} color
 * @returns {Spot}
 */
function landing(board, point, color) {
    if (point === OFF) return { point, slot: board.bearoff[color], color };
    return { point, slot: board.points[point].checkers, color };
}

/**
 * The play cut into checkers: a step continues the previous checker when it leaves from where
 * that one stopped, so 13/7 7/6 is one checker pausing on 7 and 13/7 8/7 two checkers.
 * @param {Step[] | null | undefined} steps
 * @returns {Step[][]}
 */
export function checkerGroups(steps) {
    /** @type {Step[][]} */
    const groups = [];
    for (const step of steps ?? []) {
        const last = groups[groups.length - 1];
        if (last && last[last.length - 1].to === step.from && step.from !== OFF) last.push(step);
        else groups.push([step]);
    }
    return groups;
}

/**
 * The Bot's play as flights, each a checker moving through its hops in the play's order, and the
 * board before each flight (checkerGroups() decides which steps one checker plays).
 *
 * @param {Board} board the board before the play
 * @param {Step[]} steps the play, one die per step, absolute indices
 * @param {number} side the Bot's side (its checkers' colour)
 * @param {string} speed one of ANIMATION_SPEEDS but 'off'
 * @returns {Timeline}
 */
export function flightTimeline(board, steps, side, speed) {
    const scale = SCALE[/** @type {keyof typeof SCALE} */ (speed)] ?? 1;
    const hop = TIMING.hop * scale;
    const stop = TIMING.stop * scale;
    const gap = TIMING.gap * scale;
    const hitMs = TIMING.hit * scale;

    const groups = checkerGroups(steps);

    /** @type {Board[]} */
    const boards = [cloneBoard(board)];
    /** @type {Flight[]} */
    const flights = [];
    let t = groups.length ? TIMING.dice * scale : 0;
    for (const group of groups) {
        const before = boards[boards.length - 1];
        const after = cloneBoard(before);
        const origin = group[0].from;
        // The board the checker flies over: without itself, and without each blot once hit.
        const over = cloneBoard(before);
        /** @type {Flight} */
        const flight = { color: side, origin, legs: [], hits: [], start: t, end: t };
        let from = { point: origin, slot: Math.max(before.points[origin]?.checkers - 1, 0), color: side };
        take(over, origin);
        take(after, origin);
        group.forEach((step, i) => {
            if (i > 0) t += stop;
            const hit = isBlot(over, step.to, side);
            const opponent = 1 - side;
            if (hit) {
                take(over, step.to);
                take(after, step.to);
                const victimFrom = { point: step.to, slot: 0, color: opponent };
                const victimTo = landing(over, barOf(opponent), opponent);
                put(over, barOf(opponent), opponent);
                put(after, barOf(opponent), opponent);
                flight.hits.push({ color: opponent, from: victimFrom, to: victimTo, start: t + hop, end: t + hop + hitMs });
            }
            const to = landing(over, step.to, side);
            flight.legs.push({ from, to, start: t, end: t + hop });
            from = to;
            t += hop;
        });
        put(after, group[group.length - 1].to, side);
        flight.end = Math.max(t, ...flight.hits.map((h) => h.end));
        t = flight.end + gap;
        flights.push(flight);
        boards.push(after);
    }
    return { boards, flights, total: flights.length ? flights[flights.length - 1].end : 0 };
}

/**
 * Slow at both ends, never past the target: no bounce.
 * @param {number} p 0..1
 */
export function easeInOut(p) {
    const x = Math.min(Math.max(p, 0), 1);
    return x < 0.5 ? 4 * x * x * x : 1 - Math.pow(-2 * x + 2, 3) / 2;
}

/**
 * A point along a slightly arched hop from `a` to `b`: the arch bulges toward `towardY` (the
 * board's middle), so a checker passes over the stacks rather than through them.
 *
 * @param {{x: number, y: number}} a
 * @param {{x: number, y: number}} b
 * @param {number} progress 0..1, already eased or not
 * @param {number} lift the arch's height at mid-hop, in pixels
 * @param {number} towardY
 */
export function arcPoint(a, b, progress, lift, towardY) {
    const p = easeInOut(progress);
    const x = a.x + (b.x - a.x) * p;
    const y = a.y + (b.y - a.y) * p;
    const mid = (a.y + b.y) / 2;
    const sign = towardY === mid ? -1 : Math.sign(towardY - mid);
    const distance = Math.hypot(b.x - a.x, b.y - a.y);
    const height = Math.min(lift, distance / 4);
    return { x, y: y + sign * height * 4 * p * (1 - p) };
}

/**
 * What the board shows `t` ms after the Bot's roll: the board under the checkers in flight, and
 * those checkers with how far along their hop they are. `done` past the last landing.
 *
 * @param {Timeline} timeline
 * @param {number} t
 * @returns {Frame}
 */
export function frameAt(timeline, t) {
    const { boards, flights } = timeline;
    if (flights.length === 0 || t >= timeline.total) return { board: boards[boards.length - 1], movers: [], done: true };
    if (t < flights[0].start) return { board: boards[0], movers: [], done: false };
    for (let k = flights.length - 1; k >= 0; k--) {
        const flight = flights[k];
        if (t < flight.start) continue;
        if (t >= flight.end) return { board: boards[k + 1], movers: [], done: false };
        const board = cloneBoard(boards[k]);
        take(board, flight.origin);
        /** @type {Mover[]} */
        const movers = [];
        for (const hit of flight.hits) {
            if (t < hit.start) continue;
            take(board, hit.from.point);
            movers.push({ color: hit.color, from: hit.from, to: hit.to, progress: Math.min((t - hit.start) / (hit.end - hit.start), 1), hit: true });
        }
        const leg = flight.legs.find((l) => t < l.end) ?? flight.legs[flight.legs.length - 1];
        const progress = t < leg.start ? 0 : Math.min((t - leg.start) / (leg.end - leg.start), 1);
        // Between two hops the checker waits on the middle point, at the end of the previous one.
        const previous = flight.legs[flight.legs.indexOf(leg) - 1];
        if (t < leg.start && previous) movers.push({ color: flight.color, from: previous.from, to: previous.to, progress: 1, hit: false });
        else movers.push({ color: flight.color, from: leg.from, to: leg.to, progress, hit: false });
        return { board, movers, done: false };
    }
    return { board: boards[0], movers: [], done: false };
}

/**
 * The points the Trace marks after the Bot's play: where its checkers left from, and where they
 * landed (a checker borne off marks no arrival). A point both left and reached is an arrival.
 *
 * @param {Step[]} steps
 * @returns {{ from: number[], to: number[] }}
 */
export function traceOf(steps) {
    const groups = checkerGroups(steps);
    const to = [...new Set(groups.map((g) => g[g.length - 1].to).filter((p) => p !== OFF))];
    const from = [...new Set(groups.map((g) => g[0].from))].filter((p) => !to.includes(p));
    return { from, to };
}
