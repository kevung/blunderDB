/**
 * boardScene.test.js
 *
 * The board scene is drawn through two.js's shape factories only, so a
 * recorder standing in for the Two instance captures every primitive with
 * its arguments. The assertions below pin the shape of the scene for a known
 * position — how many checkers, where the cube and dice sit, where a move's
 * arrows leave from and land — and the two symmetries the component relies
 * on: mirrorPosition() reflects the stacks across the bar's horizontal axis,
 * and the 'left' orientation reflects the board across its vertical axis.
 */

import { describe, test, expect } from 'vitest';
import { defaultBoardConfig } from '../utils/boardConfig.js';
import { boardMetrics, mirrorPosition, parseMoveNotation } from '../utils/boardGeometry.js';
import {
    EXCLUDE_EMPTY,
    BEAROFF_POINT,
    pointColumnX,
    stackSlotCenter as maybeStackSlotCenter,
    cubeBox,
    drawStaticScene,
    drawDynamicScene,
    drawTriangles,
    drawLabels,
    drawCheckers,
    drawDoublingCube,
    drawDice,
    drawScores,
    drawBearoff,
    ARROW_COLORS,
    ILLEGAL_ARROW_COLOR,
    drawPipCounts,
    drawMoveArrows,
    setBoardMarks,
    drawCaptureDoubts,
    DOUBT_COLOR,
    drawFrame,
    estimateTextWidth
} from '../utils/boardScene.js';
import { THEMES } from '../utils/themes.js';

// ── Fixtures ────────────────────────────────────────────────────────────────

const W = 1000;
const H = 720;

/** @typedef {import('../utils/boardConfig.js').BoardConfig} BoardConfig */
/** @typedef {import('../utils/boardGeometry.js').BoardPosition} BoardPosition */
/** @typedef {import('../utils/boardGeometry.js').BoardMetrics} BoardMetrics */
/** @typedef {import('../utils/boardScene.js').Surface} Surface */
/** @typedef {{ kind: string, args: any[], translation: { set: (x: number, y: number) => void }, translated?: number[], [attribute: string]: any }} Shape */
/** @typedef {Surface & { shapes: Shape[], of: (kind: string) => Shape[] }} Recorder */

/**
 * The slots asked for here are on the board; a null would be this test's own mistake.
 * @param {BoardMetrics} geom
 * @param {BoardConfig} cfg
 * @param {number} point
 * @param {number} slot
 */
function stackSlotCenter(geom, cfg, point, slot) {
    const center = maybeStackSlotCenter(geom, cfg, point, slot);
    if (!center) throw new Error(`no slot ${slot} on point ${point}`);
    return center;
}

/** @param {Partial<BoardConfig>} [overrides] */
function makeCfg(overrides = {}) {
    return {
        ...defaultBoardConfig(),
        widthFactor: 0.75,
        orientation: 'right',
        fill: '#f0f0f0',
        stroke: '#333333',
        triangle: { fill1: '#d9d9d9', fill2: '#a6a6a6', stroke: '#333333', linewidth: 1.3 },
        label: { size: 20, distanceToBoard: 0.3 },
        checker: { sizeFactor: 0.97, colors: ['#333333', '#ffffff'], outline: '#333333', linewidth: 2.5 },
        dice: { fill: '#ffffff', dot: '#000000' },
        cube: { fill: '#ffffff' },
        ...overrides
    };
}

/** @returns {BoardPosition} */
function emptyPos() {
    return {
        board: { points: Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 })), bearoff: [0, 0] },
        cube: { owner: -1, value: 0 },
        dice: [3, 1],
        score: [7, 7],
        player_on_roll: 0,
        decision_type: 0
    };
}

// The opening position, colour 0 at the bottom bearing off towards point 1.
function startPos() {
    const pos = emptyPos();
    const put = (/** @type {number} */ p, /** @type {number} */ checkers, /** @type {number} */ color) => (pos.board.points[p] = { checkers, color });
    put(24, 2, 0);
    put(13, 5, 0);
    put(8, 3, 0);
    put(6, 5, 0);
    put(1, 2, 1);
    put(12, 5, 1);
    put(17, 3, 1);
    put(19, 5, 1);
    return pos;
}

// Stand-in for the Two instance: records each primitive with its arguments.
/** @returns {Recorder} */
function recorder() {
    /** @type {Shape[]} */
    const shapes = [];
    const make =
        (/** @type {string} */ kind) =>
        (/** @type {any[]} */ ...args) => {
            /** @type {Shape} */
            const shape = {
                kind,
                args,
                translation: {
                    set(/** @type {number} */ x, /** @type {number} */ y) {
                        shape.translated = [x, y];
                    }
                }
            };
            shapes.push(shape);
            return shape;
        };
    // A stand-in for two.js: only the factories the scene calls exist.
    return /** @type {Recorder} */ (
        /** @type {unknown} */ ({
            shapes,
            of: (/** @type {string} */ kind) => shapes.filter((s) => s.kind === kind),
            makePath: make('path'),
            makeText: make('text'),
            makeCircle: make('circle'),
            makeRectangle: make('rect'),
            makeLine: make('line')
        })
    );
}

// The shapes an arrow is drawn in, without the halo laid beneath each one.
const inked = (/** @type {Recorder} */ two, /** @type {string} */ kind) => two.of(kind).filter((s) => /** @type {any} */ (s).stroke !== THEMES.light.marks.halo);

const geom = boardMetrics(W, H, 0.75);
const cs = geom.checkerSize;
const near = (/** @type {number} */ v) => expect.closeTo(v, 6);

// ── Static scene ────────────────────────────────────────────────────────────

describe('drawStaticScene — triangles, labels, bar', () => {
    test('paints background, 24 triangles, 24 labels and the bar', () => {
        const two = recorder();
        drawStaticScene(two, geom, makeCfg(), false);
        expect(two.of('path')).toHaveLength(24);
        expect(two.of('text')).toHaveLength(24);
        expect(two.of('rect')).toHaveLength(2);
        expect(two.of('circle')).toHaveLength(0);
    });

    test('every triangle is five checkers tall, twelve of each shade, alternating along a quadrant', () => {
        const two = recorder();
        const cfg = makeCfg();
        drawTriangles(two, geom, cfg);
        const paths = two.of('path');
        for (const p of paths) {
            const [, y1, , , , y3] = p.args;
            expect(Math.abs(y3 - y1)).toBeCloseTo(5 * cs, 6);
        }
        expect(paths.filter((p) => p.fill === cfg.triangle.fill1)).toHaveLength(12);
        expect(paths.filter((p) => p.fill === cfg.triangle.fill2)).toHaveLength(12);
        // Sort a quadrant's six by x: neighbours never share a shade.
        const bottomRight = paths.filter((p) => p.args[0] > geom.originX && p.args[1] > geom.originY).sort((a, b) => a.args[0] - b.args[0]);
        expect(bottomRight).toHaveLength(6);
        for (let i = 1; i < 6; i++) expect(bottomRight[i].fill).not.toBe(bottomRight[i - 1].fill);
    });

    test('labels number the points 1..24 under their own column, 1-12 below and 13-24 above', () => {
        const two = recorder();
        const cfg = makeCfg();
        drawLabels(two, geom, cfg, false);
        const texts = two.of('text');
        expect(texts.map((t) => t.args[0]).sort((a, b) => a - b)).toEqual(Array.from({ length: 24 }, (_, i) => String(i + 1)));
        for (const t of texts) {
            const p = Number(t.args[0]);
            expect(t.args[1], `x of label ${p}`).toBeCloseTo(pointColumnX(geom, 'right', p), 6);
            if (p <= 12) {
                expect(t.args[2]).toBeGreaterThan(geom.originY + geom.boardHeight / 2);
                expect(t.baseline).toBe('top');
            } else {
                expect(t.args[2]).toBeLessThan(geom.originY - geom.boardHeight / 2);
                expect(t.baseline).toBe('middle');
            }
        }
    });

    test('flip numbers the board from the other side: the column of point p reads 25 - p', () => {
        const plain = recorder();
        const flipped = recorder();
        drawLabels(plain, geom, makeCfg(), false);
        drawLabels(flipped, geom, makeCfg(), true);
        // Points p and 25 - p share a column (one below the bar, one above),
        // so a label is found by its column AND its half.
        const at = (/** @type {Recorder} */ rec, /** @type {number} */ x, /** @type {boolean} */ bottom) =>
            rec.of('text').find((t) => Math.abs(t.args[1] - x) < 1e-6 && t.args[2] > geom.originY === bottom)?.args[0];
        for (let p = 1; p <= 24; p++) {
            const x = pointColumnX(geom, 'right', p);
            expect(at(plain, x, p <= 12)).toBe(String(p));
            expect(at(flipped, x, p <= 12)).toBe(String(25 - p));
        }
    });

    test("orientation 'left' reflects every triangle and label across the vertical axis", () => {
        const right = recorder();
        const left = recorder();
        drawStaticScene(right, geom, makeCfg({ orientation: 'right' }), false);
        drawStaticScene(left, geom, makeCfg({ orientation: 'left' }), false);
        const labelXs = (/** @type {Recorder} */ rec) =>
            rec
                .of('text')
                .map((t) => [t.args[0], t.args[1]])
                .sort();
        const mirrored = labelXs(right).map(([label, x]) => [label, 2 * geom.originX - x]);
        for (const [i, [label, x]] of labelXs(left).entries()) {
            expect(label).toBe(mirrored[i][0]);
            expect(x).toBeCloseTo(mirrored[i][1], 6);
        }
    });

    test('the frame is a transparent rectangle the size of the board in the border colour', () => {
        const two = recorder();
        const cfg = makeCfg();
        drawFrame(two, geom, cfg);
        const [frame] = two.of('rect');
        expect(frame.args).toEqual([geom.originX, geom.originY, near(geom.boardWidth), near(geom.boardHeight)]);
        expect(frame.fill).toBe('transparent');
        expect(frame.stroke).toBe(cfg.stroke);
    });
});

// ── Checkers ────────────────────────────────────────────────────────────────

describe('drawCheckers', () => {
    test('the opening position shows its 30 checkers, each once, in the owner colour', () => {
        const two = recorder();
        const cfg = makeCfg();
        drawCheckers(two, geom, cfg, startPos());
        const circles = two.of('circle');
        expect(circles).toHaveLength(30);
        expect(circles.filter((c) => c.fill === cfg.checker.colors[0])).toHaveLength(15);
        expect(circles.filter((c) => c.fill === cfg.checker.colors[1])).toHaveLength(15);
        expect(two.of('text')).toHaveLength(0); // no stack taller than five
    });

    test('a stack rises from the bottom edge on points 1-12 and hangs from the top edge on 13-24', () => {
        const two = recorder();
        const cfg = makeCfg();
        drawCheckers(two, geom, cfg, startPos());
        const step = cfg.checker.sizeFactor * cs;
        // Same column, different half: filter on y as well as x.
        const column = (/** @type {number} */ p) => two.of('circle').filter((c) => Math.abs(c.args[0] - pointColumnX(geom, 'right', p)) < 1e-6 && c.args[1] > geom.originY === p <= 12);
        const six = column(6)
            .map((c) => c.args[1])
            .sort((a, b) => b - a);
        expect(six).toHaveLength(5);
        six.forEach((y, i) => expect(y).toBeCloseTo(geom.originY + geom.boardHeight / 2 - (i + 0.5) * step, 6));
        const nineteen = column(19)
            .map((c) => c.args[1])
            .sort((a, b) => a - b);
        expect(nineteen).toHaveLength(5);
        nineteen.forEach((y, i) => expect(y).toBeCloseTo(geom.originY - geom.boardHeight / 2 + (i + 0.5) * step, 6));
    });

    test('a stack taller than five is capped at five checkers, the fifth carrying the count', () => {
        const two = recorder();
        const pos = emptyPos();
        pos.board.points[4] = { checkers: 7, color: 0 };
        drawCheckers(two, geom, makeCfg(), pos);
        expect(two.of('circle')).toHaveLength(5);
        const [count] = two.of('text');
        expect(count.args[0]).toBe('7');
        const fifth = stackSlotCenter(geom, makeCfg(), 4, 4);
        expect(count.args[1]).toBeCloseTo(fifth.x, 6);
        expect(count.args[2]).toBeCloseTo(fifth.y, 6);
        expect(count.fill).toBe('#ffffff'); // white on a dark checker
    });

    test('the count follows the checker it sits on, in any palette', () => {
        for (const [colors, ink] of [
            [
                ['#f4d03f', '#1a1a1a'],
                ['#000000', '#ffffff']
            ],
            [
                ['#222222', '#ffe9a8'],
                ['#ffffff', '#000000']
            ]
        ]) {
            const cfg = makeCfg({ checker: { ...makeCfg().checker, colors } });
            for (const color of [0, 1]) {
                const two = recorder();
                const pos = emptyPos();
                pos.board.points[4] = { checkers: 7, color };
                drawCheckers(two, geom, cfg, pos);
                expect(two.of('text')[0].fill).toBe(ink[color]);
            }
        }
    });

    test('bar checkers stack outward from the middle, and are painted exactly once each', () => {
        // Board.svelte used to paint the bar twice (a general loop over all 26
        // points, then a bar-only loop) — identical shapes on top of each other.
        const two = recorder();
        const cfg = makeCfg();
        const pos = emptyPos();
        pos.board.points[0] = { checkers: 2, color: 1 };
        pos.board.points[25] = { checkers: 3, color: 0 };
        drawCheckers(two, geom, cfg, pos);
        const circles = two.of('circle');
        expect(circles).toHaveLength(5);
        for (const c of circles) expect(c.args[0]).toBeCloseTo(geom.originX, 6);
        const step = cfg.checker.sizeFactor * cs;
        const lower = circles.filter((c) => c.args[1] > geom.originY).map((c) => c.args[1]);
        const upper = circles.filter((c) => c.args[1] < geom.originY).map((c) => c.args[1]);
        expect(lower.sort((a, b) => a - b)).toEqual([0, 1].map((i) => near(geom.originY + 0.5 * cs + (i + 0.5) * step)));
        expect(upper.sort((a, b) => b - a)).toEqual([0, 1, 2].map((i) => near(geom.originY - 0.5 * cs - (i + 0.5) * step)));
    });

    test('an EXCLUDE_EMPTY point shows the hatched marker and no checker', () => {
        const two = recorder();
        const pos = emptyPos();
        pos.board.points[5] = { checkers: 1, color: EXCLUDE_EMPTY };
        drawCheckers(two, geom, makeCfg(), pos);
        expect(two.of('circle')).toHaveLength(0);
        const [cell] = inked(two, 'rect');
        expect(cell.args[0]).toBeCloseTo(pointColumnX(geom, 'right', 5), 6);
        expect(cell.stroke).toBe(THEMES.light.marks.exclude);
        expect(two.of('line').length).toBeGreaterThan(0);
    });

    test('mirrorPosition() reflects the stacks across the horizontal axis and swaps colours', () => {
        const cfg = makeCfg();
        const plain = recorder();
        const mirrored = recorder();
        drawCheckers(plain, geom, cfg, startPos());
        drawCheckers(mirrored, geom, cfg, mirrorPosition(startPos()));
        const key = (/** @type {Shape} */ c, /** @type {boolean} */ flipY, /** @type {boolean} */ swap) =>
            `${c.args[0].toFixed(3)},${(flipY ? 2 * geom.originY - c.args[1] : c.args[1]).toFixed(3)},${swap ? (c.fill === cfg.checker.colors[0] ? 1 : 0) : c.fill === cfg.checker.colors[0] ? 0 : 1}`;
        const expected = plain
            .of('circle')
            .map((c) => key(c, true, true))
            .sort();
        const actual = mirrored
            .of('circle')
            .map((c) => key(c, false, false))
            .sort();
        expect(actual).toEqual(expected);
    });

    test("orientation 'left' reflects the stacks across the vertical axis", () => {
        const right = recorder();
        const left = recorder();
        drawCheckers(right, geom, makeCfg({ orientation: 'right' }), startPos());
        drawCheckers(left, geom, makeCfg({ orientation: 'left' }), startPos());
        const key = (/** @type {Shape} */ c, /** @type {boolean} */ flipX) => `${(flipX ? 2 * geom.originX - c.args[0] : c.args[0]).toFixed(3)},${c.args[1].toFixed(3)},${c.fill}`;
        expect(
            left
                .of('circle')
                .map((c) => key(c, false))
                .sort()
        ).toEqual(
            right
                .of('circle')
                .map((c) => key(c, true))
                .sort()
        );
    });
});

// ── Cube, dice, scores, bearoff, pip counts ─────────────────────────────────

describe('drawDoublingCube', () => {
    const restX = geom.originX - geom.boardWidth / 2 - (0.9 * cs) / 2 - 0.75 * cs;

    test.each([
        [-1, restX, geom.originY],
        [0, restX, geom.originY + geom.boardHeight / 2 - 1.5 * cs],
        [1, restX, geom.originY - geom.boardHeight / 2 + 1.5 * cs]
    ])('owner %i puts the cube at (%f, %f)', (owner, x, y) => {
        const pos = emptyPos();
        pos.cube = { owner, value: 2 };
        expect(cubeBox(geom, pos, false)).toEqual({ x: near(x), y: near(y), size: near(0.9 * cs) });
    });

    test('an offered cube sits in the middle of the left pan whoever owns it', () => {
        const pos = emptyPos();
        pos.cube = { owner: 1, value: 1 };
        expect(cubeBox(geom, pos, true)).toEqual({ x: near(geom.originX - 3.5 * cs), y: near(geom.originY), size: near(0.9 * cs) });
    });

    test('shows 2^value and returns the box it was drawn in', () => {
        const two = recorder();
        const pos = emptyPos();
        pos.cube = { owner: 0, value: 3 };
        const box = drawDoublingCube(two, geom, makeCfg(), pos, false);
        const [face] = two.of('rect');
        const [label] = two.of('text');
        expect(face.args).toEqual([near(box.x), near(box.y), near(box.size), near(box.size)]);
        expect(label.args[0]).toBe('8');
        expect(label.translated?.[0]).toBeCloseTo(box.x, 6);
    });
});

describe('drawDice', () => {
    test('a checker decision shows the pips of both dice on the roller side', () => {
        const two = recorder();
        drawDice(two, geom, makeCfg(), startPos()); // dice [3, 1], player 0 on roll
        expect(two.of('rect')).toHaveLength(2);
        expect(two.of('circle')).toHaveLength(4);
        for (const face of two.of('rect')) expect(face.args[1]).toBeCloseTo(geom.originY + geom.boardHeight / 2 - 1.5 * cs, 6);
        expect(two.of('rect')[0].args[0]).toBeGreaterThan(geom.originX + geom.boardWidth / 2);
    });

    test('a cube decision shows blank faces', () => {
        const two = recorder();
        const pos = startPos();
        pos.decision_type = 1;
        pos.dice = [0, 0];
        drawDice(two, geom, makeCfg(), pos);
        expect(two.of('rect')).toHaveLength(2);
        expect(two.of('circle')).toHaveLength(0);
    });

    test('player 2 on roll moves the dice to the top half', () => {
        const two = recorder();
        const pos = startPos();
        pos.player_on_roll = 1;
        drawDice(two, geom, makeCfg(), pos);
        for (const face of two.of('rect')) expect(face.args[1]).toBeCloseTo(geom.originY - geom.boardHeight / 2 + 1.5 * cs, 6);
    });

    test('a die is veiled by how much of it is played: half a double, a spent die, a fresh one', () => {
        const two = recorder();
        drawDice(two, geom, makeCfg(), startPos(), [0.5, true]);
        const [left, right] = two.of('rect').map((/** @type {any} */ r) => r.opacity);
        expect(right).toBeLessThan(left);
        expect(left).toBeLessThan(1);
        const fresh = recorder();
        drawDice(fresh, geom, makeCfg(), startPos(), [0, false]);
        expect(fresh.of('rect').map((/** @type {any} */ r) => r.opacity)).toEqual([1, 1]);
    });
});

describe('drawScores / drawBearoff / drawPipCounts', () => {
    test('scores read "n away", crawford, post-crawford (two lines) and unlimited', () => {
        const away = recorder();
        const pos = emptyPos();
        pos.score = [7, 1];
        drawScores(away, geom, makeCfg(), pos);
        expect(away.of('text').map((t) => t.args[0])).toEqual(['7 away', 'crawford']);

        const post = recorder();
        pos.score = [0, -1];
        drawScores(post, geom, makeCfg(), pos);
        expect(post.of('text').map((t) => t.args[0])).toEqual(['post', 'crawford', 'unlimited']);
        const scoreY = geom.originY + geom.boardHeight / 2 + 0.2 * cs;
        const lineGap = post.of('text')[0].size / 2;
        expect(post.of('text')[0].args[2]).toBeCloseTo(scoreY - lineGap, 6);
        expect(post.of('text')[1].args[2]).toBeCloseTo(scoreY + lineGap, 6);
    });

    test('bearoff counts follow the orientation, scores stay on the right', () => {
        const pos = emptyPos();
        pos.board.bearoff = [3, 0];
        const right = recorder();
        drawBearoff(right, geom, makeCfg({ orientation: 'right' }), pos);
        expect(right.of('text').map((t) => t.args[0])).toEqual(['(3 OFF)', '(0 OFF)']);
        for (const t of right.of('text')) expect(t.args[1]).toBeGreaterThan(geom.originX + geom.boardWidth / 2);
        const left = recorder();
        drawBearoff(left, geom, makeCfg({ orientation: 'left' }), pos);
        for (const t of left.of('text')) expect(t.args[1]).toBeLessThan(geom.originX - geom.boardWidth / 2);
        const scores = recorder();
        drawScores(scores, geom, makeCfg({ orientation: 'left' }), pos);
        for (const t of scores.of('text')) expect(t.args[1]).toBeGreaterThan(geom.originX + geom.boardWidth / 2);
    });

    test('pip counts of the opening position are 167 each, on the left', () => {
        const two = recorder();
        drawPipCounts(two, geom, makeCfg(), startPos());
        expect(two.of('text').map((t) => t.args[0])).toEqual(['pip: 167', 'pip: 167']);
        for (const t of two.of('text')) expect(t.args[1]).toBeLessThan(geom.originX - geom.boardWidth / 2);
    });
});

// ── Capture doubts ──────────────────────────────────────────────────────────

describe('drawCaptureDoubts', () => {
    const cfg = makeCfg();

    test('rings the base of each doubtful point and the cube, in the doubt colour', () => {
        const two = recorder();
        drawCaptureDoubts(two, geom, cfg, startPos(), { points: [7, 0], cube: true }, false);
        const rings = inked(two, 'circle');
        expect(rings).toHaveLength(3);
        expect(two.of('circle')).toHaveLength(6);
        expect(rings.every((r) => r.stroke === DOUBT_COLOR)).toBe(true);
        const at7 = stackSlotCenter(geom, cfg, 7, 0);
        expect(rings[0].args[0]).toBeCloseTo(at7.x, 6);
        expect(rings[0].args[1]).toBeCloseTo(at7.y, 6);
    });

    test('draws nothing when nothing is in doubt', () => {
        const two = recorder();
        drawCaptureDoubts(two, geom, cfg, startPos(), { points: [], cube: false }, false);
        expect(two.of('circle')).toHaveLength(0);
    });
});

// ── Move arrows ─────────────────────────────────────────────────────────────

describe('drawMoveArrows', () => {
    const cfg = makeCfg();
    const tip = (/** @type {Shape} */ path) => ({ x: path.args[0], y: path.args[1] });

    test('one shaft and one head per checker moved, from the top of the source stack to the next free slot', () => {
        const two = recorder();
        drawMoveArrows(two, geom, cfg, startPos(), parseMoveNotation('13/7 24/18'));
        expect(inked(two, 'line')).toHaveLength(2);
        expect(inked(two, 'path')).toHaveLength(2);
        const [first, second] = inked(two, 'line');
        const from13 = stackSlotCenter(geom, cfg, 13, 4); // 5 checkers → top slot 4
        expect(first.args[0]).toBeCloseTo(from13.x, 6);
        expect(first.args[1]).toBeCloseTo(from13.y, 6);
        const to7 = stackSlotCenter(geom, cfg, 7, 0); // empty → slot 0
        expect(tip(inked(two, 'path')[0])).toEqual({ x: near(to7.x), y: near(to7.y) });
        const from24 = stackSlotCenter(geom, cfg, 24, 1); // 2 checkers → slot 1
        expect(second.args[0]).toBeCloseTo(from24.x, 6);
        expect(second.args[1]).toBeCloseTo(from24.y, 6);
    });

    test('a doubled move stacks its second checker on the first', () => {
        const two = recorder();
        drawMoveArrows(two, geom, cfg, startPos(), parseMoveNotation('13/7(2)'));
        const [head1, head2] = inked(two, 'path');
        expect(tip(head1)).toEqual({ x: near(stackSlotCenter(geom, cfg, 7, 0).x), y: near(stackSlotCenter(geom, cfg, 7, 0).y) });
        expect(tip(head2)).toEqual({ x: near(stackSlotCenter(geom, cfg, 7, 1).x), y: near(stackSlotCenter(geom, cfg, 7, 1).y) });
        const [shaft1, shaft2] = inked(two, 'line');
        expect(shaft1.args[1]).toBeCloseTo(stackSlotCenter(geom, cfg, 13, 4).y, 6);
        expect(shaft2.args[1]).toBeCloseTo(stackSlotCenter(geom, cfg, 13, 3).y, 6);
    });

    test('bar and off are anchored on the bar and the tray', () => {
        const two = recorder();
        const pos = startPos();
        // The side at the bottom enters from its own bar, point 25.
        pos.board.points[25] = { checkers: 1, color: 0 };
        drawMoveArrows(two, geom, cfg, pos, parseMoveNotation('bar/20 6/off'));
        const [fromBar, fromSix] = inked(two, 'line');
        expect(fromBar.args[0]).toBeCloseTo(geom.originX, 6);
        expect(fromBar.args[1]).toBeCloseTo(stackSlotCenter(geom, cfg, 25, 0).y, 6);
        expect(fromSix.args[1]).toBeCloseTo(stackSlotCenter(geom, cfg, 6, 4).y, 6);
        const tray = stackSlotCenter(geom, cfg, BEAROFF_POINT, 0);
        expect(tip(inked(two, 'path')[1])).toEqual({ x: near(tray.x), y: near(tray.y) });
        expect(tray.x).toBeGreaterThan(geom.originX + geom.boardWidth / 2);
    });

    test('an illegal step leaves the empty point written: dashed, in the alert colour, its source ringed', () => {
        const two = recorder();
        const pos = startPos();
        pos.board.points[9] = { checkers: 0, color: -1 };
        drawMoveArrows(
            two,
            geom,
            cfg,
            pos,
            [
                { from: 9, to: 6, index: 0, illegal: true },
                { from: 8, to: 5, index: 0 }
            ],
            'record'
        );
        const [bad, good] = /** @type {any[]} */ (inked(two, 'line'));
        expect(bad.stroke).toBe(ILLEGAL_ARROW_COLOR);
        expect(bad.dashes?.length).toBe(2);
        expect(bad.args[1]).toBeCloseTo(stackSlotCenter(geom, cfg, 9, 0).y, 6);
        expect(good.stroke).toBe(ARROW_COLORS.record);
        expect(good.dashes).toBeUndefined();
        const ring = /** @type {any} */ (two.of('circle').at(-1));
        expect(ring.stroke).toBe(ILLEGAL_ARROW_COLOR);
        expect(ring.args.slice(0, 2)).toEqual([stackSlotCenter(geom, cfg, 9, 0).x, stackSlotCenter(geom, cfg, 9, 0).y]);
    });

    test('a line of the analysis pointed at in transcription has its own colour', () => {
        const two = recorder();
        drawMoveArrows(two, geom, cfg, startPos(), parseMoveNotation('13/7'), 'engine');
        expect(/** @type {any} */ (inked(two, 'line')[0]).stroke).toBe(ARROW_COLORS.engine);
        expect(ARROW_COLORS.engine).not.toBe(ARROW_COLORS.record);
        expect(ARROW_COLORS.engine).not.toBe(ILLEGAL_ARROW_COLOR);
    });

    test('the written move is neutral: neither the alert red nor the analysis colour', () => {
        const rgb = (/** @type {string} */ c) => (c.match(/\d+/g) ?? []).slice(0, 3).map(Number);
        const [r, g, b] = rgb(ARROW_COLORS.record);
        expect(Math.max(r, g, b) - Math.min(r, g, b)).toBeLessThan(24);
        expect(ARROW_COLORS.record).not.toBe(ARROW_COLORS.candidate);
        expect(ARROW_COLORS.record).not.toBe(ILLEGAL_ARROW_COLOR);
    });

    test('every shaft and head lies on a halo of the opposite ink, drawn first', () => {
        const two = recorder();
        drawMoveArrows(two, geom, cfg, startPos(), parseMoveNotation('13/7'), 'record');
        const lines = /** @type {any[]} */ (two.of('line'));
        expect(lines.map((l) => l.stroke)).toEqual([THEMES.light.marks.halo, ARROW_COLORS.record]);
        expect(lines[0].linewidth).toBeGreaterThan(lines[1].linewidth);
        expect(lines[0].args).toEqual(lines[1].args);
        const paths = /** @type {any[]} */ (two.of('path'));
        expect(paths.map((p) => p.fill)).toEqual([THEMES.light.marks.halo, ARROW_COLORS.record]);
    });

    test('a theme installs its own arrow colours', () => {
        const two = recorder();
        setBoardMarks(THEMES.dark.marks);
        try {
            drawMoveArrows(two, geom, cfg, startPos(), parseMoveNotation('13/7'), 'engine');
        } finally {
            setBoardMarks(THEMES.light.marks);
        }
        expect(/** @type {any[]} */ (two.of('line')).map((l) => l.stroke)).toEqual([THEMES.dark.marks.halo, THEMES.dark.marks.engine]);
    });

    test('nothing is drawn without a move', () => {
        const two = recorder();
        drawMoveArrows(two, geom, cfg, startPos(), []);
        drawMoveArrows(two, geom, cfg, startPos(), undefined);
        expect(two.shapes).toHaveLength(0);
    });
});

// ── Whole dynamic scene ─────────────────────────────────────────────────────

describe('drawDynamicScene', () => {
    test('paints checkers, cube, bearoff, dice and scores, and returns the cube box', () => {
        const two = recorder();
        const pos = startPos();
        const box = drawDynamicScene(two, geom, makeCfg(), pos, {});
        expect(box).toEqual(cubeBox(geom, pos, false));
        expect(two.of('circle')).toHaveLength(30 + 4); // checkers + dice pips
        expect(two.of('rect')).toHaveLength(1 + 2); // cube + two dice
        expect(two.of('text').map((t) => t.args[0])).toEqual(['1', '(0 OFF)', '(0 OFF)', '7 away', '7 away']);
        expect(inked(two, 'line')).toHaveLength(0);
    });

    test('showPipcount adds the two pip counts, moves add their arrows, offeredCube centres the cube', () => {
        const two = recorder();
        const pos = startPos();
        const box = drawDynamicScene(two, geom, makeCfg(), pos, { showPipcount: true, offeredCube: true, moves: parseMoveNotation('8/5 6/5') });
        expect(box.x).toBeCloseTo(geom.originX - 3.5 * cs, 6);
        expect(two.of('text').map((t) => t.args[0])).toContain('pip: 167');
        expect(inked(two, 'line')).toHaveLength(2);
        expect(inked(two, 'path')).toHaveLength(2);
    });
});

// A panel raised over the board shrinks the checker while a fixed font size stays: the labels
// would then spill over the next column, the cube face and the checker they sit on.
describe('text follows the size of the board', () => {
    const small = boardMetrics(300, 220, 0.75);
    const scs = small.checkerSize;

    test('a point number never grows past its column on a small board', () => {
        const two = recorder();
        drawLabels(two, small, makeCfg(), false);
        for (const label of two.of('text')) {
            expect(estimateTextWidth(label.args[0], label.size)).toBeLessThanOrEqual(scs);
        }
    });

    test('the numbers under points 1-12 stay inside the canvas on a small board', () => {
        const two = recorder();
        drawLabels(two, small, makeCfg(), false);
        for (const label of two.of('text').filter((t) => t.baseline === 'top')) {
            expect(label.args[2] + label.size).toBeLessThanOrEqual(small.height);
        }
    });

    test('the cube face holds its number on a small board', () => {
        const two = recorder();
        const pos = emptyPos();
        pos.cube = { owner: -1, value: 6 };
        const box = drawDoublingCube(two, small, makeCfg(), pos, false);
        const [label] = two.of('text');
        expect(estimateTextWidth(label.args[0], label.size)).toBeLessThanOrEqual(box.size);
        expect(label.size).toBeLessThanOrEqual(box.size);
    });

    test('the count on a tall stack stays inside its checker on a small board', () => {
        const two = recorder();
        const pos = emptyPos();
        pos.board.points[6] = { checkers: 15, color: 0 };
        drawCheckers(two, small, makeCfg(), pos);
        const [count] = two.of('text');
        expect(estimateTextWidth(count.args[0], count.size)).toBeLessThanOrEqual(scs);
    });

    test('the bottom numbers leave room under them before the canvas edge', () => {
        const two = recorder();
        drawLabels(two, geom, makeCfg(), false);
        const [bottomLabel] = two.of('text');
        const stripBottom = geom.originY + geom.height / 2;
        expect(bottomLabel.args[2] + bottomLabel.size).toBeLessThan(stripBottom);
    });

    test('a full-size board keeps the configured sizes', () => {
        const two = recorder();
        const pos = startPos();
        pos.board.points[6] = { checkers: 12, color: 0 };
        pos.cube = { owner: -1, value: 6 };
        drawLabels(two, geom, makeCfg(), false);
        drawCheckers(two, geom, makeCfg(), pos);
        drawDoublingCube(two, geom, makeCfg(), pos, false);
        const sizes = two.of('text').map((t) => t.size);
        expect(sizes.slice(0, 24)).toEqual(Array(24).fill(20));
        expect(sizes.slice(24)).toEqual([20, 34]);
    });
});
