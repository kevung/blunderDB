// Drawing of the backgammon board, outside Board.svelte so the scene can be asserted without the
// component or a real two.js backend. Every function takes `two` (anything exposing two.js's
// shape factories: the Two instance, a layer adapter, or a test recorder), `geom`
// (boardMetrics()) and `cfg` (boardCfg), and reads no store: the component passes plain values.
// drawStaticScene() depends only on geometry, palette and label flip; drawDynamicScene() on the
// position; drawFrame() goes on top so the outline keeps its linewidth over the checkers.

import { pointLabel } from './arkBestiary.js';
import { computePipCount } from './boardGeometry.js';
import { THEMES, readableInk } from './themes.js';

/**
 * La classe de tout texte posé sur la page autour du plateau (numéros de points, comptes de pips,
 * pions sortis, scores), pour qu'un export les repeigne à l'encre de son propre fond.
 */
export const PAGE_TEXT_CLASS = 'board-page-text';

/** @typedef {import('./boardGeometry.js').BoardMetrics} BoardMetrics */
/** @typedef {import('./boardGeometry.js').BoardPosition} BoardPosition */
/** @typedef {import('./boardGeometry.js').StepMove} StepMove */
/** @typedef {import('./boardConfig.js').BoardConfig} BoardConfig */
/** @typedef {import('two.js').default} Two */
/** @typedef {Pick<Two, 'makeText' | 'makeCircle' | 'makeRectangle' | 'makeLine'> & { makePath: (...args: number[]) => ReturnType<Two['makePath']> }} Surface */
/** @typedef {Two['scene']} Group */
/** @typedef {{ x: number, y: number }} Pt */
/** @typedef {{ x: number, y: number, size: number }} CubeBox */

/**
 * A drawing surface that puts every shape into `group` (two.js factories add to the root and
 * Group.add() reparents). Keeps Board.svelte's static layer (rebuilt on resize, orientation or
 * palette change) and dynamic layer (emptied on every redraw) apart with the same functions.
 *
 * @param {Surface} two
 * @param {Group} group
 * @returns {Surface}
 */
export function layerOf(two, group) {
    /**
     * @template {(...args: never[]) => object} F
     * @param {F} factory
     * @returns {(...args: Parameters<F>) => ReturnType<F>}
     */
    const into =
        (factory) =>
        (...args) => {
            const shape = /** @type {ReturnType<F>} */ (Reflect.apply(factory, two, args));
            group.add(/** @type {Parameters<Group['add']>[0]} */ (shape));
            return shape;
        };
    return {
        makePath: into(two.makePath),
        makeText: into(two.makeText),
        makeCircle: into(two.makeCircle),
        makeRectangle: into(two.makeRectangle),
        makeLine: into(two.makeLine)
    };
}

// Sentinel colour stored on an exclude-structure point that must hold no checker.
export const EXCLUDE_EMPTY = 2;

// Bearoff tray pseudo-point used by move notation ("6/off").
export const BEAROFF_POINT = -1;

/**
 * X of the column of `point` (1..24, or 0/25 for the bar) in the given orientation.
 *
 * @param {BoardMetrics} geom
 * @param {string} orientation
 * @param {number} point
 * @returns {number}
 */
export function pointColumnX(geom, orientation, point) {
    const { originX, checkerSize } = geom;
    const sign = orientation === 'left' ? -1 : 1;
    if (point === 0 || point === 25) return originX;
    if (point <= 6) return originX + sign * (7 - point) * checkerSize;
    if (point <= 12) return originX - sign * (point - 6) * checkerSize;
    if (point <= 18) return originX - sign * (19 - point) * checkerSize;
    return originX + sign * (point - 18) * checkerSize;
}

/**
 * True when `point` stacks from the bottom edge upwards (points 1-12 and the top bar).
 *
 * @param {number} point
 * @returns {boolean}
 */
function stacksUpward(point) {
    return (point !== 0 && point <= 12) || point === 25;
}

/**
 * Centre of the `slot`-th checker (0-based) on `point`, as drawCheckers() paints it (also anchors
 * move arrows). Points 0 and 25 are the bars (stacking from the middle out), BEAROFF_POINT the
 * tray. Null for an unknown point.
 *
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {number} point
 * @param {number} slot
 * @returns {Pt | null}
 */
export function stackSlotCenter(geom, cfg, point, slot) {
    const { originX, originY, boardWidth, boardHeight, checkerSize } = geom;
    const orientation = cfg.orientation;
    const step = cfg.checker.sizeFactor * checkerSize;
    if (point === BEAROFF_POINT) {
        const sign = orientation === 'left' ? -1 : 1;
        return { x: originX + sign * (0.5 * boardWidth + 0.75 * checkerSize), y: originY };
    }
    if (point < 0 || point > 25) return null;
    let yBase;
    if (point === 0) yBase = originY + 0.5 * checkerSize;
    else if (point === 25) yBase = originY - 0.5 * checkerSize;
    else if (point <= 12) yBase = originY + 0.5 * boardHeight;
    else yBase = originY - 0.5 * boardHeight;
    const dir = stacksUpward(point) ? -1 : 1;
    return { x: pointColumnX(geom, orientation, point), y: yBase + dir * (slot + 0.5) * step };
}

/**
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {number} x
 * @param {number} y
 * @param {boolean} flip
 */
function makeTriangle(two, cfg, geom, x, y, flip) {
    const cs = geom.checkerSize;
    const th = geom.triangleHeight;
    const triangle = flip ? two.makePath(x, y + th, x + cs, y + th, x + 0.5 * cs, y + th - 5 * cs) : two.makePath(x, y, x + cs, y, x + 0.5 * cs, y + 5 * cs);
    triangle.stroke = cfg.triangle.stroke;
    triangle.linewidth = cfg.triangle.linewidth;
    return triangle;
}

/**
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {number} x
 * @param {number} y
 * @param {boolean} flip
 */
function drawQuadrant(two, geom, cfg, x, y, flip) {
    for (let i = 0; i < 6; i++) {
        const t = makeTriangle(two, cfg, geom, x + i * geom.checkerSize, y, flip);
        // Alternate the two point colours; a flipped (bottom) quadrant starts on
        // the other colour so opposite points share a shade.
        const odd = i % 2 === 1;
        t.fill = odd !== flip ? cfg.triangle.fill1 : cfg.triangle.fill2;
    }
}

/**
 * The 24 triangles: four quadrants of six, top ones pointing down, bottom ones up.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 */
export function drawTriangles(two, geom, cfg) {
    const { originX, originY, boardWidth, checkerSize, triangleHeight } = geom;
    const topY = originY - triangleHeight - 0.5 * checkerSize;
    const bottomY = originY + 0.5 * checkerSize;
    drawQuadrant(two, geom, cfg, originX + 0.5 * checkerSize, topY, false);
    drawQuadrant(two, geom, cfg, originX - 0.5 * boardWidth, topY, false);
    drawQuadrant(two, geom, cfg, originX - 0.5 * boardWidth, bottomY, true);
    drawQuadrant(two, geom, cfg, originX + 0.5 * checkerSize, bottomY, true);
}

/**
 * The 24 point labels under (1-12) or over (13-24) each column. `flip` numbers the board from
 * player 2's side (point p reads 25-p). `labels` names them by number (every drawing but the
 * main board), by ArkID letter, or both.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {boolean} flip
 * @param {string} [labels] 'numbers', 'letters' or 'both'
 */
export function drawLabels(two, geom, cfg, flip, labels = 'numbers') {
    const { originY, boardHeight, checkerSize } = geom;
    const offset = 0.5 * boardHeight + cfg.label.distanceToBoard * checkerSize;
    // The numbers sit in the strip between board and canvas edge, under a 1-12 baseline 'top'.
    const strip = (geom.height - boardHeight) / 2 - cfg.label.distanceToBoard * checkerSize;
    // The bottom numbers rise by half that distance, which leaves it free below them: the canvas
    // edge is the divider between the board and the panels, and they must not rest on it.
    const bottomOffset = offset - 0.5 * cfg.label.distanceToBoard * checkerSize;
    const widest = labels === 'both' ? 'Y24' : '24';
    const size = Math.max(0, Math.min(fittedTextSize([widest], 0.9 * checkerSize, cfg.label.size), strip));
    for (let p = 1; p <= 24; p++) {
        const bottom = p <= 12;
        const t = two.makeText(pointLabel(p, flip, labels), pointColumnX(geom, cfg.orientation, p), bottom ? originY + bottomOffset : originY - offset);
        t.size = size;
        t.alignment = 'center';
        t.baseline = bottom ? 'top' : 'middle';
        onPage(t, cfg);
    }
}

/**
 * The bar, painted before the checkers so those on the bar sit above it.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 */
export function drawBar(two, geom, cfg) {
    const bar = two.makeRectangle(geom.originX, geom.originY, geom.checkerSize, geom.boardHeight);
    bar.fill = cfg.bar;
    bar.stroke = cfg.stroke;
    bar.linewidth = 3.5;
    return bar;
}

/**
 * The board outline, painted last so its linewidth is not eaten by the checkers.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 */
export function drawFrame(two, geom, cfg) {
    const board = two.makeRectangle(geom.originX, geom.originY, geom.boardWidth, geom.boardHeight);
    board.fill = 'transparent';
    board.stroke = cfg.stroke;
    board.linewidth = 3.5;
    return board;
}

/**
 * The board's own colour, under the triangles: without it the page shows through the points.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 */
export function drawBackground(two, geom, cfg) {
    const ground = two.makeRectangle(geom.originX, geom.originY, geom.boardWidth, geom.boardHeight);
    ground.fill = cfg.fill;
    ground.stroke = 'transparent';
    return ground;
}

/**
 * Everything that survives a position change: triangles, labels, bar.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {boolean} flip
 * @param {string} [labels] how the points are labelled, drawLabels
 */
export function drawStaticScene(two, geom, cfg, flip, labels = 'numbers') {
    drawBackground(two, geom, cfg);
    drawLabels(two, geom, cfg, flip, labels);
    drawTriangles(two, geom, cfg);
    drawBar(two, geom, cfg);
}

// "Must be empty" exclusion marker: a red hatched, crossed-out cell spanning
// the point's checker column to make the block obvious.
/**
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {number} point
 */
function drawExcludeMarker(two, geom, cfg, point) {
    const cs = cfg.checker.sizeFactor * geom.checkerSize;
    const spanSlots = 3; // cover ~3 checker slots
    const { x, y: firstSlotY } = /** @type {Pt} */ (stackSlotCenter(geom, cfg, point, 0));
    const dir = stacksUpward(point) ? -1 : 1;
    const cy = firstSlotY - dir * 0.5 * cs + dir * (spanSlots / 2) * cs;
    const w = cs;
    const h = spanSlots * cs;
    const under = two.makeRectangle(x, cy, w, h);
    under.fill = 'transparent';
    under.stroke = boardMarks.halo;
    under.linewidth = 5;
    const cell = two.makeRectangle(x, cy, w, h);
    cell.fill = withAlpha(boardMarks.exclude, 0.18);
    cell.stroke = boardMarks.exclude;
    cell.linewidth = 2;
    // Diagonal hatching across the cell.
    const top = cy - h / 2;
    const left = x - w / 2;
    const step = cs / 2;
    for (let d = step; d < w + h; d += step) {
        let ax = left + d,
            ay = top;
        let bx = left,
            by = top + d;
        if (ax > left + w) {
            ay = top + (ax - (left + w));
            ax = left + w;
        }
        if (by > top + h) {
            bx = left + (by - (top + h));
            by = top + h;
        }
        const hatch = two.makeLine(ax, ay, bx, by);
        hatch.stroke = boardMarks.exclude;
        hatch.linewidth = 1;
    }
}

/**
 * The checkers of every point and both bars: at most five per stack, the
 * fifth carrying the true count when the stack is taller. An EXCLUDE_EMPTY
 * point draws the exclusion marker instead.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {BoardPosition} position
 */
export function drawCheckers(two, geom, cfg, position) {
    const radius = (cfg.checker.sizeFactor * geom.checkerSize) / 2;
    position.board.points.forEach((point, index) => {
        if (point.color === EXCLUDE_EMPTY) {
            drawExcludeMarker(two, geom, cfg, index);
            return;
        }
        const checkersToDraw = Math.min(point.checkers, 5);
        for (let i = 0; i < checkersToDraw; i++) {
            const { x, y } = /** @type {Pt} */ (stackSlotCenter(geom, cfg, index, i));
            const checker = two.makeCircle(x, y, radius);
            checker.fill = cfg.checker.colors[point.color];
            checker.stroke = cfg.checker.outline;
            checker.linewidth = cfg.checker.linewidth;
            if (i === 4 && point.checkers > 5) {
                const text = two.makeText(point.checkers.toString(), x, y);
                text.size = fittedTextSize([point.checkers.toString()], 1.6 * radius, 20);
                text.alignment = 'center';
                text.baseline = 'middle';
                text.weight = 'bold';
                // Contrast against the checker it sits on, whatever the palette.
                text.fill = readableInk(cfg.checker.colors[point.color]);
            }
        }
    });
}

/**
 * Where the cube sits: centred on the left when nobody owns it, beside the owner's home board
 * otherwise, mid left pan when offered. Returns the square for hit-testing.
 *
 * @param {BoardMetrics} geom
 * @param {BoardPosition} position
 * @param {boolean} offered
 * @returns {CubeBox}
 */
export function cubeBox(geom, position, offered) {
    const { originX, originY, boardWidth, boardHeight, checkerSize } = geom;
    const size = 0.9 * checkerSize;
    const gap = 0.75 * checkerSize;
    const restX = originX - boardWidth / 2 - size / 2 - gap;
    if (offered) {
        // 13 checkers wide (6 + bar + 6): the left pan's midpoint is -3.5 from centre, clear of
        // the bear-off indication on the right.
        return { x: originX - 3.5 * checkerSize, y: originY, size };
    }
    if (position.cube.owner === 0) return { x: restX, y: originY + 0.5 * boardHeight - 1.5 * checkerSize, size };
    if (position.cube.owner === 1) return { x: restX, y: originY - 0.5 * boardHeight + 1.5 * checkerSize, size };
    return { x: restX, y: originY, size };
}

/**
 * The doubling cube with its face value (2^value). Returns its box.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {BoardPosition} position
 * @param {boolean} offered
 * @returns {CubeBox}
 */
export function drawDoublingCube(two, geom, cfg, position, offered) {
    const box = cubeBox(geom, position, offered);
    const cube = two.makeRectangle(box.x, box.y, box.size, box.size);
    cube.fill = cfg.cube.fill;
    cube.stroke = cfg.stroke; // follows the board border colour
    cube.linewidth = 2.5;
    const face = Math.pow(2, position.cube.value).toString();
    const text = two.makeText(face, box.x, box.y);
    text.size = Math.min(fittedTextSize([face], box.size, 34), 0.8 * box.size);
    text.alignment = 'center';
    text.baseline = 'middle';
    text.fill = readableInk(cfg.cube.fill);
    text.translation.set(box.x, box.y + 0.05 * box.size); // optically centred
    return box;
}

/** @typedef {(key: string, params?: Record<string, unknown>) => string} SceneText */

const ENGLISH_TEXT = {
    pip: 'pip: {n}',
    away: '{n} away',
    crawford: 'crawford',
    post: 'post',
    unlimited: 'unlimited',
    off: '({n} OFF)'
};

/**
 * The scene reads no store, so its words come in as a function; this fallback keeps the
 * recorder-based tests and any caller without a translator on the English text.
 *
 * @type {SceneText}
 */
export const defaultSceneText = (key, params = {}) => ENGLISH_TEXT[/** @type {keyof typeof ENGLISH_TEXT} */ (key)].replace(/\{(\w+)\}/g, (m, k) => (k in params ? String(params[k]) : m));

const LABEL_MAX_SIZE = 20;
const LABEL_MIN_SIZE = 9;

/**
 * Rendered width of `content` at `size`, estimated per character: the canvas has no text metrics
 * before it paints, and a label must be sized before it is drawn. Bold Latin is ~0.62 em, an
 * ideographic character a full em.
 *
 * @param {string} content
 * @param {number} size
 */
export function estimateTextWidth(content, size) {
    let em = 0;
    for (const ch of content) em += /** @type {number} */ (ch.codePointAt(0)) >= 0x2e80 ? 1 : 0.62;
    return em * size;
}

/**
 * The configured font size `max`, shrunk so the widest of `contents` stays within `room`: the
 * point numbers, cube face and stack count are sized by the checker, which shrinks with the panel
 * above the board, and a fixed size would overflow their column, face or checker.
 *
 * @param {string[]} contents
 * @param {number} room
 * @param {number} max
 */
export function fittedTextSize(contents, room, max) {
    const widest = Math.max(...contents.map((c) => estimateTextWidth(c, 1)));
    return Math.min(max, room / widest);
}

/**
 * Half the room a side label may take: centred 1.2 checkers from the board edge, it must stay
 * clear of the board (point numbers sit against it) and of the canvas edge.
 *
 * @param {BoardMetrics} geom
 */
function sideLabelHalfWidth(geom) {
    const margin = (geom.width - geom.boardWidth) / 2;
    return Math.min(1.2 * geom.checkerSize, margin - 1.2 * geom.checkerSize) - 3;
}

/**
 * One font size for a whole side column: the largest that keeps its widest label inside the
 * margin, bounded so a very narrow canvas degrades to small text rather than to none.
 *
 * @param {BoardMetrics} geom
 * @param {string[]} contents
 */
export function sideLabelSize(geom, contents) {
    const widest = Math.max(...contents.map((c) => estimateTextWidth(c, 1)));
    const fitted = Math.floor((2 * sideLabelHalfWidth(geom)) / widest);
    return Math.max(LABEL_MIN_SIZE, Math.min(LABEL_MAX_SIZE, fitted));
}

/**
 * @param {Surface} two
 * @param {{ pageInk?: string }} cfg
 * @param {string} content
 * @param {number} x
 * @param {number} y
 * @param {number} [size]
 */
function boldText(two, cfg, content, x, y, size = LABEL_MAX_SIZE) {
    const t = two.makeText(content, x, y);
    t.size = size;
    t.alignment = 'center';
    t.baseline = 'middle';
    t.weight = 'bold';
    onPage(t, cfg);
    return t;
}

/**
 * Both pip counts, on the left at the height of the scores.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {BoardPosition} position
 * @param {SceneText} [text]
 */
export function drawPipCounts(two, geom, cfg, position, text = defaultSceneText) {
    const { pipCount1, pipCount2 } = computePipCount(position);
    const { originX, originY, boardWidth, boardHeight, checkerSize } = geom;
    const x = originX - boardWidth / 2 - 1.2 * checkerSize;
    const labels = [text('pip', { n: pipCount1 }), text('pip', { n: pipCount2 })];
    const size = sideLabelSize(geom, labels);
    boldText(two, cfg, labels[0], x, originY + boardHeight / 2 + 0.2 * checkerSize, size);
    boldText(two, cfg, labels[1], x, originY - boardHeight / 2 - 0.2 * checkerSize, size);
}

/**
 * Layout of the side column (bearoff counts, dice, scores) beside the board.
 *
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {number} playerOnRoll
 */
export function sideLayout(geom, cfg, playerOnRoll) {
    const { originX, originY, boardWidth, boardHeight, checkerSize } = geom;
    const sign = cfg.orientation === 'left' ? -1 : 1;
    const diceGap = 0.325 * checkerSize;
    const diceSize = 0.7 * checkerSize;
    return {
        // Scores and dice always sit on the right; the bearoff counts follow
        // the orientation (the tray is on the side the checkers leave from).
        bearoffX: originX + sign * (boardWidth / 2 + 1.2 * checkerSize),
        bearoff1Y: originY + boardHeight / 2 - 3.7 * checkerSize,
        bearoff2Y: originY - boardHeight / 2 + 3.7 * checkerSize,
        scoreX: originX + boardWidth / 2 + 1.2 * checkerSize,
        score1Y: originY + boardHeight / 2 + 0.2 * checkerSize,
        score2Y: originY - boardHeight / 2 - 0.2 * checkerSize,
        scoreWidth: 1.5 * checkerSize,
        scoreHeight: 0.5 * checkerSize,
        diceGap,
        diceSize,
        diceX: originX + boardWidth / 2 + 2 * diceGap,
        diceY: playerOnRoll === 0 ? originY + 0.5 * boardHeight - 1.5 * checkerSize : originY - 0.5 * boardHeight + 1.5 * checkerSize
    };
}

/**
 * "(n OFF)" for both players.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {BoardPosition} position
 * @param {SceneText} [text]
 */
export function drawBearoff(two, geom, cfg, position, text = defaultSceneText) {
    const side = sideLayout(geom, cfg, position.player_on_roll);
    const labels = [0, 1].map((i) => text('off', { n: position.board.bearoff[i] }));
    const size = sideLabelSize(geom, labels);
    for (const [i, y] of [side.bearoff1Y, side.bearoff2Y].entries()) {
        const t = two.makeText(labels[i], side.bearoffX, y);
        t.size = size;
        t.alignment = 'center';
        t.baseline = 'middle';
        onPage(t, cfg);
    }
}

// Pip layout of each die face, in thirds of the die size.
const DIE_DOTS = [
    [],
    [[0, 0]],
    [
        [-0.7, -0.7],
        [0.7, 0.7]
    ],
    [
        [-0.7, -0.7],
        [0, 0],
        [0.7, 0.7]
    ],
    [
        [-0.7, -0.7],
        [0.7, -0.7],
        [-0.7, 0.7],
        [0.7, 0.7]
    ],
    [
        [-0.7, -0.7],
        [0.7, -0.7],
        [0, 0],
        [-0.7, 0.7],
        [0.7, 0.7]
    ],
    [
        [-0.7, -0.7],
        [0.7, -0.7],
        [-0.7, 0],
        [0.7, 0],
        [-0.7, 0.7],
        [0.7, 0.7]
    ]
];

/** A played die stays readable, but steps back. */
const USED_DIE_OPACITY = 0.35;

/**
 * Two dice on the roller's side; blank faces for a cube decision.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {BoardPosition} position
 * @param {(boolean|number)[] | null} [used] how much of each die is played, drawn faded: true or 1
 *   fully, 0.5 half (a double's die after its first step)
 */
export function drawDice(two, geom, cfg, position, used = null) {
    const side = sideLayout(geom, cfg, position.player_on_roll);
    const { diceSize, diceGap, diceY } = side;
    position.dice.forEach((die, index) => {
        const dieX = side.diceX + index * (diceSize + diceGap);
        const spent = used?.[index] === true ? 1 : Number(used?.[index] ?? 0) || 0;
        const opacity = 1 - spent * (1 - USED_DIE_OPACITY);
        const face = two.makeRectangle(dieX, diceY, diceSize, diceSize);
        face.fill = cfg.dice.fill;
        face.stroke = cfg.stroke; // follows the board border colour
        face.linewidth = 2.5;
        face.opacity = opacity;
        if (position.decision_type !== 0) return;
        (DIE_DOTS[die] || []).forEach(([dx, dy]) => {
            const dot = two.makeCircle(dieX + (dx * diceSize) / 3, diceY + (dy * diceSize) / 3, diceSize / 12);
            dot.fill = cfg.dice.dot;
            dot.opacity = opacity;
        });
    });
}

/**
 * The rectangle that holds both dice as drawn, in drawing coordinates: centre, width, height,
 * padded by a fraction of a die.
 *
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {number} playerOnRoll
 * @returns {{ cx: number, cy: number, w: number, h: number }}
 */
export function diceFrame(geom, cfg, playerOnRoll) {
    const { diceSize, diceGap, diceX, diceY } = sideLayout(geom, cfg, playerOnRoll);
    const pad = 0.2 * diceSize;
    const span = 2 * diceSize + diceGap;
    return { cx: diceX + (diceSize + diceGap) / 2, cy: diceY, w: span + 2 * pad, h: diceSize + 2 * pad };
}

/**
 * The score label for one player: away count, crawford, post-crawford or money.
 *
 * @param {number} score
 * @param {SceneText} [text]
 * @returns {string}
 */
export function scoreLabel(score, text = defaultSceneText) {
    if (score === 1) return text('crawford');
    if (score === 0) return text('post');
    if (score === -1) return text('unlimited');
    return text('away', { n: score });
}

/**
 * Both scores on the right; post-crawford takes two lines.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {BoardPosition} position
 * @param {SceneText} [text]
 */
export function drawScores(two, geom, cfg, position, text = defaultSceneText) {
    const side = sideLayout(geom, cfg, position.player_on_roll);
    const lines = position.score.slice(0, 2).map((score) => scoreLabel(score, text));
    const size = sideLabelSize(geom, [...lines, text('crawford')]);
    for (const [i, y] of [side.score1Y, side.score2Y].entries()) {
        const score = position.score[i];
        boldText(two, cfg, lines[i], side.scoreX, y - (score === 0 ? size / 2 : 0), size);
        if (score === 0) boldText(two, cfg, text('crawford'), side.scoreX, y + size / 2, size);
    }
}

/** @typedef {'candidate' | 'record' | 'engine'} ArrowTone */

export const DOUBT_COLOR = THEMES.light.marks.doubt;

/**
 * Rings what a capture reading could not settle: the stack base of a doubtful point (`points`,
 * already mirrored to the display) and the cube. Other doubts have no place on the board.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {BoardPosition} position
 * @param {{ points: number[], cube: boolean }} doubts
 * @param {boolean} offered
 */
export function drawCaptureDoubts(two, geom, cfg, position, doubts, offered) {
    const cs = geom.checkerSize;
    const width = Math.max(cs * 0.08, 2);
    for (const point of doubts.points) {
        const at = stackSlotCenter(geom, cfg, point, 0);
        if (!at) continue;
        markRing(two, at.x, at.y, cs * 0.55, boardMarks.doubt, width);
    }
    if (doubts.cube) {
        const box = cubeBox(geom, position, offered);
        markRing(two, box.x, box.y, box.size * 0.75, boardMarks.doubt, width);
    }
}

/**
 * Shades the square an ArkID letter names: a point's column of five checkers, a bar's half, or
 * the cube. `target` is a display index (arkBestiary.arkTarget).
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {BoardPosition} position
 * @param {{ point: number } | { cube: true }} target
 * @param {boolean} offered
 */
export function drawHighlight(two, geom, cfg, position, target, offered) {
    const cs = geom.checkerSize;
    const width = Math.max(cs * 0.08, 2);
    if ('cube' in target) {
        const box = cubeBox(geom, position, offered);
        markRing(two, box.x, box.y, box.size * 0.75, boardMarks.doubt, width);
        return;
    }
    const first = stackSlotCenter(geom, cfg, target.point, 0);
    const last = stackSlotCenter(geom, cfg, target.point, 4);
    if (!first || !last) return;
    const shade = two.makeRectangle(first.x, (first.y + last.y) / 2, cs, Math.abs(last.y - first.y) + cs);
    shade.fill = withAlpha(boardMarks.doubt, 0.3);
    shade.stroke = boardMarks.doubt;
    shade.linewidth = width;
}

/**
 * Where a checker of the Bot's replay sits on screen: a display point and slot (a stack never
 * draws past its fifth), or the bearoff count of its colour for one borne off.
 *
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {{ point: number, slot: number }} spot
 * @param {number} color the display colour, 0 at the bottom
 * @returns {Pt | null}
 */
export function flightSpot(geom, cfg, spot, color) {
    if (spot.point === BEAROFF_POINT) {
        const side = sideLayout(geom, cfg, 0);
        return { x: side.bearoffX, y: color === 0 ? side.bearoff1Y : side.bearoff2Y };
    }
    return stackSlotCenter(geom, cfg, spot.point, Math.min(spot.slot, 4));
}

/**
 * The Bot's checkers in flight, drawn over everything else on the board: each already placed on
 * screen along its hop, in its display colour.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {{ color: number, at: Pt }[]} movers
 */
export function drawFlyingCheckers(two, geom, cfg, movers) {
    const radius = (cfg.checker.sizeFactor * geom.checkerSize) / 2;
    for (const mover of movers) {
        const checker = two.makeCircle(mover.at.x, mover.at.y, radius);
        checker.fill = cfg.checker.colors[mover.color];
        checker.stroke = cfg.checker.outline;
        checker.linewidth = cfg.checker.linewidth;
    }
}

/**
 * Arrow colours, the Référence theme's. `candidate`: a line of the analysis outside transcription.
 * `record`: the move written in a transcribed decision. `engine`: a line of the analysis the user
 * points at while transcribing, set apart from the record so the two cannot be mistaken. An
 * illegal step is drawn in the alert colour, dashed, whatever the tone. Every theme carries its
 * own set (themes.js); setBoardMarks installs it.
 * @type {Record<ArrowTone, string>}
 */
export const ARROW_COLORS = Object.freeze({
    candidate: THEMES.light.marks.candidate,
    record: THEMES.light.marks.record,
    engine: THEMES.light.marks.engine
});
export const ILLEGAL_ARROW_COLOR = THEMES.light.marks.illegal;

/**
 * L'encre des textes posés sur la page autour du plateau affiché, pas sur le plateau : celle du
 * thème. Un rendu hors écran qui peint son propre fond la remplace par `cfg.pageInk`.
 */
let pageInk = THEMES.light.ui['--color-text'];

/**
 * Habille un texte posé hors du plateau : l'encre de la page, et la classe qu'un export repeint.
 * @param {{ fill: unknown, className: string }} t
 * @param {{ pageInk?: string }} cfg
 */
function onPage(t, cfg) {
    t.fill = cfg.pageInk ?? pageInk;
    t.className = PAGE_TEXT_CLASS;
}

/** @param {string} ink */
export function setPageInk(ink) {
    pageInk = ink;
}

/** @typedef {import('./themes.js').BoardMarks} BoardMarks */
/** @type {BoardMarks} */
let boardMarks = THEMES.light.marks;

/**
 * A #rrggbb colour at an opacity, as an rgba() every renderer reads.
 * @param {string} hex
 * @param {number} alpha
 */
function withAlpha(hex, alpha) {
    const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
    return `rgba(${r}, ${g}, ${b}, ${alpha})`;
}

/**
 * A ring in a mark colour, on a wider ring of the halo ink so it reads on any ground.
 * @param {Surface} two
 * @param {number} x
 * @param {number} y
 * @param {number} r
 * @param {string} colour
 * @param {number} width
 */
function markRing(two, x, y, r, colour, width) {
    const under = two.makeCircle(x, y, r);
    under.fill = 'transparent';
    under.stroke = boardMarks.halo;
    under.linewidth = width * 2;
    const ring = two.makeCircle(x, y, r);
    ring.fill = 'transparent';
    ring.stroke = colour;
    ring.linewidth = width;
}

/**
 * The current theme's colours for what is drawn ON the board (arrows, their halo,
 * doubts, the excluded point), for every board drawn from now on.
 * @param {BoardMarks} palette
 */
export function setBoardMarks(palette) {
    if (palette) boardMarks = palette;
}

/**
 * Arrows for a move, one per checker moved (`moves` already mirrored to the display position).
 * Each leaves from the top of its source stack and lands on the next free slot, simulating the
 * intermediate board so two checkers on one point stack. A step flagged `illegal` still leaves
 * from the point written, empty or not: dashed, in the alert colour, its source ringed.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {BoardPosition} position
 * @param {StepMove[] | null | undefined} moves
 * @param {ArrowTone} [tone]
 */
export function drawMoveArrows(two, geom, cfg, position, moves, tone = 'candidate') {
    if (!moves || moves.length === 0) return;
    /** @type {Record<number, number>} */
    const counts = {};
    position.board.points.forEach((point, index) => {
        counts[index] = point.checkers;
    });
    counts[BEAROFF_POINT] = 0;

    const cs = geom.checkerSize;
    const baseColor = boardMarks[tone] ?? boardMarks.candidate;
    // No single colour holds 3:1 over both the light and the dark points an arrow crosses: the
    // halo, in the board's opposite ink, gives every arrow an edge whatever lies beneath.
    const halo = Math.max(cs * 0.035, 1.5);
    const arrowWidth = Math.max(cs * 0.22, 6);
    const headLength = cs * 0.45;
    const headWidth = cs * 0.38;

    for (const move of moves) {
        const fromCount = counts[move.from] || 0;
        const toCount = counts[move.to] || 0;
        const from = stackSlotCenter(geom, cfg, move.from, Math.min(Math.max(fromCount - 1, 0), 4));
        const to = stackSlotCenter(geom, cfg, move.to, Math.min(toCount, 4));
        if (counts[move.from] > 0) counts[move.from]--;
        counts[move.to] = toCount + 1;
        if (!from || !to) continue;
        const color = move.illegal ? boardMarks.illegal : baseColor;

        if (move.illegal) {
            const ring = two.makeCircle(from.x, from.y, cs * 0.5);
            ring.fill = 'transparent';
            ring.stroke = boardMarks.illegal;
            ring.linewidth = Math.max(cs * 0.08, 2);
        }

        const dx = to.x - from.x;
        const dy = to.y - from.y;
        const length = Math.sqrt(dx * dx + dy * dy);
        if (length < 1) continue;
        const ndx = dx / length;
        const ndy = dy / length;

        const baseX = to.x - headLength * ndx;
        const baseY = to.y - headLength * ndy;
        const headPoints = [to.x, to.y, baseX - headWidth * ndy, baseY + headWidth * ndx, baseX + headWidth * ndy, baseY - headWidth * ndx];

        const underlay = two.makeLine(from.x, from.y, baseX, baseY);
        underlay.stroke = boardMarks.halo;
        underlay.linewidth = arrowWidth + 2 * halo;
        underlay.cap = 'round';
        if (move.illegal) underlay.dashes = [arrowWidth * 1.2, arrowWidth * 1.2];
        const underHead = two.makePath(...headPoints);
        underHead.fill = boardMarks.halo;
        underHead.stroke = boardMarks.halo;
        underHead.linewidth = 2 * halo;
        underHead.closed = true;

        // Shaft from the source centre to the base of the arrowhead.
        const line = two.makeLine(from.x, from.y, to.x - headLength * ndx, to.y - headLength * ndy);
        line.stroke = color;
        line.linewidth = arrowWidth;
        line.cap = 'round';
        if (move.illegal) line.dashes = [arrowWidth * 1.2, arrowWidth * 1.2];

        // Arrowhead pointing into the destination centre.
        const head = two.makePath(...headPoints);
        head.fill = color;
        head.stroke = color;
        head.linewidth = 1;
        head.closed = true;
    }
}

/**
 * Everything that depends on the position. `opts`: offeredCube, showPipcount, moves (arrows, or
 * `arrows` with their tone),
 * Returns the cube's box for hit-testing.
 *
 * @param {Surface} two
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {BoardPosition} position
 * @param {{ text?: SceneText, offeredCube?: boolean, showPipcount?: boolean, diceUsed?: (boolean|number)[] | null, moves?: StepMove[] | null, arrows?: { moves: StepMove[], tone: ArrowTone } | null, doubts?: { points: number[], cube: boolean } | null, highlight?: { point: number } | { cube: true } | null}} [opts]
 * @returns {CubeBox}
 */
export function drawDynamicScene(two, geom, cfg, position, opts = {}) {
    const box = drawDoublingCube(two, geom, cfg, position, !!opts.offeredCube);
    drawCheckers(two, geom, cfg, position);
    drawBearoff(two, geom, cfg, position, opts.text);
    if (opts.showPipcount) drawPipCounts(two, geom, cfg, position, opts.text);
    drawDice(two, geom, cfg, position, opts.diceUsed ?? null);
    drawScores(two, geom, cfg, position, opts.text);
    if (opts.arrows) drawMoveArrows(two, geom, cfg, position, opts.arrows.moves, opts.arrows.tone);
    else drawMoveArrows(two, geom, cfg, position, opts.moves);
    if (opts.doubts) drawCaptureDoubts(two, geom, cfg, position, opts.doubts, !!opts.offeredCube);
    if (opts.highlight) drawHighlight(two, geom, cfg, position, opts.highlight, !!opts.offeredCube);
    return box;
}
