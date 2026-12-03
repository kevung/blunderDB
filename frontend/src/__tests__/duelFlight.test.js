/**
 * Le coup du Bot rejoué au plateau : un pion après l'autre, un saut par dé, la frappe une fois le
 * frappeur arrivé. Black (0) joue de 24 vers 1, entre depuis 25 ; White (1) a sa barre en 0.
 */
import { describe, test, expect } from 'vitest';
import { flightTimeline, frameAt, checkerGroups, traceOf, easeInOut, arcPoint, hopSeconds, TIMING, OFF } from '../services/duelFlight.js';

/**
 * @param {Record<number, [number, number]>} stacks point → [checkers, colour]
 * @param {number[]} [bearoff]
 */
function board(stacks, bearoff = [0, 0]) {
    const points = Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 }));
    for (const [p, [n, c]] of Object.entries(stacks)) points[Number(p)] = { checkers: n, color: c };
    return { points, bearoff: [...bearoff] };
}

/** @param {[number, number][]} pairs */
const steps = (pairs) => pairs.map(([from, to]) => ({ from, to }));

/** @param {import('../services/duelFlight.js').Board} b @param {number} p */
const at = (b, p) => b.points[p].checkers;

describe('checkerGroups', () => {
    test('two checkers to one point are two flights', () => {
        expect(
            checkerGroups(
                steps([
                    [13, 7],
                    [8, 7]
                ])
            ).map((g) => g.length)
        ).toEqual([1, 1]);
    });
    test('a checker playing both dice is one flight with a stop', () => {
        expect(
            checkerGroups(
                steps([
                    [13, 7],
                    [7, 6]
                ])
            ).map((g) => g.length)
        ).toEqual([2]);
    });
    test('nothing to play, nothing to fly', () => {
        expect(checkerGroups(null)).toEqual([]);
    });
});

describe('flightTimeline', () => {
    test('a simple play: one checker after the other, after the dice', () => {
        const before = board({ 13: [5, 0], 8: [3, 0], 6: [5, 0] });
        const tl = flightTimeline(
            before,
            steps([
                [13, 7],
                [8, 7]
            ]),
            0,
            'normal'
        );
        expect(tl.flights).toHaveLength(2);
        expect(tl.flights[0].start).toBe(TIMING.dice);
        expect(tl.flights[1].start).toBe(tl.flights[0].end + TIMING.gap);
        expect(tl.flights[0].legs[0].from).toEqual({ point: 13, slot: 4, color: 0 });
        expect(tl.flights[0].legs[0].to).toEqual({ point: 7, slot: 0, color: 0 });
        // The second lands on top of the first.
        expect(tl.flights[1].legs[0].to).toEqual({ point: 7, slot: 1, color: 0 });
        const final = tl.boards[2];
        expect([at(final, 13), at(final, 8), at(final, 7)]).toEqual([4, 2, 2]);
        expect(final.points[7].color).toBe(0);
        expect(tl.total).toBe(tl.flights[1].end);
    });

    test('a checker using both dice stops on the middle point', () => {
        const before = board({ 13: [5, 0], 7: [1, 0] });
        const tl = flightTimeline(
            before,
            steps([
                [13, 7],
                [7, 6]
            ]),
            0,
            'normal'
        );
        expect(tl.flights).toHaveLength(1);
        const [a, b] = tl.flights[0].legs;
        expect(a.to).toEqual({ point: 7, slot: 1, color: 0 });
        expect(b.from).toEqual(a.to);
        expect(b.start).toBe(a.end + TIMING.stop);
        expect(at(tl.boards[1], 7)).toBe(1);
        expect(at(tl.boards[1], 6)).toBe(1);
    });

    test('a double played by one checker is four hops', () => {
        const before = board({ 24: [2, 0] });
        const tl = flightTimeline(
            before,
            steps([
                [24, 20],
                [20, 16],
                [16, 12],
                [12, 8]
            ]),
            0,
            'normal'
        );
        expect(tl.flights).toHaveLength(1);
        expect(tl.flights[0].legs.map((l) => l.to.point)).toEqual([20, 16, 12, 8]);
        expect(tl.total).toBe(TIMING.dice + 4 * TIMING.hop + 3 * TIMING.stop);
    });

    test('entering from the bar leaves from the bar', () => {
        const before = board({ 25: [2, 0], 6: [5, 0] });
        const tl = flightTimeline(before, steps([[25, 20]]), 0, 'normal');
        expect(tl.flights[0].legs[0].from).toEqual({ point: 25, slot: 1, color: 0 });
        expect(at(tl.boards[1], 25)).toBe(1);
        expect(at(tl.boards[1], 20)).toBe(1);
    });

    test('White enters from its own bar', () => {
        const before = board({ 0: [1, 1] });
        const tl = flightTimeline(before, steps([[0, 3]]), 1, 'normal');
        expect(tl.flights[0].legs[0].from.point).toBe(0);
        expect(tl.boards[1].points[3]).toEqual({ checkers: 1, color: 1 });
        expect(tl.boards[1].points[0]).toEqual({ checkers: 0, color: -1 });
    });

    test('bearing off lands in the tray, the next one above it', () => {
        const before = board({ 3: [2, 0] }, [13, 0]);
        const tl = flightTimeline(
            before,
            steps([
                [3, OFF],
                [3, OFF]
            ]),
            0,
            'normal'
        );
        expect(tl.flights).toHaveLength(2);
        expect(tl.flights[0].legs[0].to).toEqual({ point: OFF, slot: 13, color: 0 });
        expect(tl.flights[1].legs[0].to).toEqual({ point: OFF, slot: 14, color: 0 });
        expect(tl.boards[2].bearoff).toEqual([15, 0]);
        expect(tl.boards[2].points[3]).toEqual({ checkers: 0, color: -1 });
    });

    test('a hit on the way: the blot leaves once the hitter stops, the hitter goes on', () => {
        const before = board({ 13: [5, 0], 7: [1, 1], 0: [1, 1] });
        const tl = flightTimeline(
            before,
            steps([
                [13, 7],
                [7, 6]
            ]),
            0,
            'normal'
        );
        const flight = tl.flights[0];
        expect(flight.hits).toHaveLength(1);
        const hit = flight.hits[0];
        expect(hit.start).toBe(flight.legs[0].end);
        expect(hit.end - hit.start).toBeLessThan(TIMING.hop);
        expect(hit.from).toEqual({ point: 7, slot: 0, color: 1 });
        expect(hit.to).toEqual({ point: 0, slot: 1, color: 1 });
        expect(flight.legs[0].to).toEqual({ point: 7, slot: 0, color: 0 });
        const final = tl.boards[1];
        expect(final.points[7]).toEqual({ checkers: 0, color: -1 });
        expect(final.points[6]).toEqual({ checkers: 1, color: 0 });
        expect(final.points[0]).toEqual({ checkers: 2, color: 1 });
    });

    test('a hit on arrival: the flight lasts until the blot reaches the bar', () => {
        const before = board({ 13: [5, 0], 7: [1, 1] });
        const tl = flightTimeline(before, steps([[13, 7]]), 0, 'normal');
        const flight = tl.flights[0];
        expect(flight.end).toBe(flight.hits[0].end);
        expect(flight.end).toBeGreaterThan(flight.legs[0].end);
        expect(tl.boards[1].points[7]).toEqual({ checkers: 1, color: 0 });
        expect(tl.boards[1].points[0]).toEqual({ checkers: 1, color: 1 });
    });

    test('the speed stretches every duration', () => {
        const before = board({ 13: [5, 0] });
        const fast = flightTimeline(before, steps([[13, 7]]), 0, 'fast').total;
        const normal = flightTimeline(before, steps([[13, 7]]), 0, 'normal').total;
        const slow = flightTimeline(before, steps([[13, 7]]), 0, 'slow').total;
        expect(fast).toBeLessThan(normal);
        expect(slow).toBeGreaterThan(normal);
    });
});

describe('frameAt', () => {
    const before = board({ 13: [5, 0], 7: [1, 1] });
    const tl = flightTimeline(before, steps([[13, 7]]), 0, 'normal');
    const leg = tl.flights[0].legs[0];

    test('the dice show alone first: the board as it was, nothing in flight', () => {
        const f = frameAt(tl, TIMING.dice / 2);
        expect(f.board).toBe(tl.boards[0]);
        expect(f.movers).toEqual([]);
        expect(f.done).toBe(false);
    });

    test('mid-hop the checker is off its point and partway', () => {
        const f = frameAt(tl, (leg.start + leg.end) / 2);
        expect(at(f.board, 13)).toBe(4);
        expect(at(f.board, 7)).toBe(1);
        expect(f.movers).toHaveLength(1);
        expect(f.movers[0].progress).toBeCloseTo(0.5);
        expect(f.movers[0].hit).toBe(false);
    });

    test('once arrived, the blot flies to the bar while the hitter sits', () => {
        const f = frameAt(tl, leg.end + 1);
        expect(at(f.board, 7)).toBe(0);
        expect(f.movers.map((m) => [m.hit, m.progress === 1])).toEqual([
            [true, false],
            [false, true]
        ]);
    });

    test('past the end, the final board', () => {
        const f = frameAt(tl, tl.total);
        expect(f.done).toBe(true);
        expect(f.board).toBe(tl.boards[1]);
    });

    test('between two hops the checker waits on the middle point', () => {
        const two = flightTimeline(
            board({ 13: [5, 0] }),
            steps([
                [13, 7],
                [7, 6]
            ]),
            0,
            'normal'
        );
        const [a] = two.flights[0].legs;
        const f = frameAt(two, a.end + TIMING.stop / 2);
        expect(f.movers).toEqual([{ color: 0, from: a.from, to: a.to, progress: 1, hit: false }]);
    });
});

describe('traceOf', () => {
    test('departures and arrivals, a middle stop not among them', () => {
        expect(
            traceOf(
                steps([
                    [13, 7],
                    [7, 6],
                    [8, 5]
                ])
            )
        ).toEqual({ from: [13, 8], to: [6, 5] });
    });
    test('a checker borne off marks only its departure', () => {
        expect(traceOf(steps([[3, OFF]]))).toEqual({ from: [3], to: [] });
    });
});

describe('the hop curve', () => {
    test('ease-in-out ends where it should, no overshoot', () => {
        expect(easeInOut(0)).toBe(0);
        expect(easeInOut(1)).toBe(1);
        for (let p = 0; p <= 1; p += 0.05) expect(easeInOut(p)).toBeLessThanOrEqual(1);
    });
    test('the arch bulges toward the middle of the board and lands exactly', () => {
        const a = { x: 0, y: 100 };
        const b = { x: 100, y: 100 };
        expect(arcPoint(a, b, 0.5, 20, 0).y).toBeLessThan(100);
        expect(arcPoint(a, b, 0.5, 20, 200).y).toBeGreaterThan(100);
        expect(arcPoint(a, b, 1, 20, 0)).toEqual(b);
    });
    test('the tooltip reads seconds per hop', () => {
        expect(hopSeconds('normal')).toBeCloseTo(0.28);
        expect(hopSeconds('off')).toBe(0);
    });
});
