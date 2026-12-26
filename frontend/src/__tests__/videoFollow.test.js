/**
 * videoFollow.test.js — the stretch of video each timed Action covers, and when the
 * Cursor that follows it moves (ADR-0082 rule 3).
 */

import { describe, test, expect } from 'vitest';
import { actionSpans, coveringAt, createCursorFollower, createTypingPoint, isTyping, typedRoll } from '../services/videoFollow.js';

const checker = (/** @type {number | undefined} */ roll, /** @type {number | undefined} */ tick) => ({
    kind: 'checker',
    roll_tick_ms: roll,
    tick_ms: tick,
    before: { dice: [3, 1] },
    notation: '8/5 6/5'
});

describe('actionSpans', () => {
    test('an Action covers from its roll to the next one’s start; the last ends at its action', () => {
        expect(actionSpans([checker(1000, 5000), checker(8000, 12000)])).toEqual([
            { index: 0, start: 1000, end: 8000, closed: true },
            { index: 1, start: 8000, end: 12000, closed: true }
        ]);
    });

    test('a cube action starts at the previous Action’s instant; an Action without Repère covers nothing', () => {
        const spans = actionSpans([checker(1000, 5000), { kind: 'double', tick_ms: 7000 }, { kind: 'take' }, checker(9000, undefined)]);
        expect(spans).toEqual([
            { index: 0, start: 1000, end: 5000, closed: true },
            { index: 1, start: 5000, end: 9000, closed: true },
            { index: 3, start: 9000, end: 9000, closed: false }
        ]);
        expect(coveringAt(spans, 500)).toBeNull();
        expect(coveringAt(spans, 6000)).toBe(1);
        // Past the last Repère: the part not transcribed yet.
        expect(coveringAt(spans, 9000)).toBe('end');
    });

    // The assistant's own marks: rolls by their roll, cube decisions by their action.
    /** @type {any[]} */
    const assisted = [
        checker(1000, undefined),
        { kind: 'double', tick_ms: 5000 },
        { kind: 'take', tick_ms: 7000 },
        checker(9000, undefined),
        checker(12000, undefined),
        { kind: 'double', tick_ms: 16000 },
        { kind: 'pass', tick_ms: 18000 }
    ];

    test('a cube after a roll timed by its roll alone leaves the roll its own stretch', () => {
        const spans = actionSpans(assisted);
        for (let i = 1; i < spans.length; i++) expect(spans[i].start).toBeGreaterThanOrEqual(spans[i - 1].start);
        expect(spans[4]).toEqual({ index: 4, start: 12000, end: 16000, closed: true });
        expect(coveringAt(spans, 10000)).toBe(3);
        expect(coveringAt(spans, 13000)).toBe(4);
        expect(coveringAt(spans, 17000)).toBe(6);
    });

    test.each([0, 1, 2, 3, 4, 5, 6])('the Cursor placed on assisted Action %i stays there once the video is brought to it', (index) => {
        const f = createCursorFollower();
        const at = (/** @type {number} */ cursor) => ({ actions: assisted, cursor });
        f.step(20000, at(7), false);
        expect(f.step(20000, at(index), false)).toBeNull();
        const own = assisted[index].roll_tick_ms ?? assisted[index].tick_ms;
        expect(f.step(own - 1000, at(index), false)).toBeNull();
        expect(f.step(own - 500, at(index), false)).toBeNull();
        expect(f.step(own + 500, at(index), false)).toBeNull();
    });

    test('a play timed by its action only starts where the previous one ended', () => {
        expect(actionSpans([checker(1000, 5000), checker(undefined, 9000)])[1]).toEqual({ index: 1, start: 5000, end: 9000, closed: true });
    });
});

describe('createCursorFollower', () => {
    const ann = (/** @type {number} */ cursor) => ({ actions: [checker(1000, 5000), checker(8000, 12000)], cursor });

    test('moves on a transition only, and only while the clock runs', () => {
        const f = createCursorFollower();
        expect(f.step(2000, ann(2), false)).toBeNull();
        expect(f.step(2000, ann(2), false)).toBeNull();
        expect(f.step(2500, ann(2), false)).toBe(0);
        expect(f.step(3000, ann(0), false)).toBeNull();
        expect(f.step(9000, ann(0), false)).toBe(1);
        expect(f.step(13000, ann(1), false)).toBe(2);
        expect(f.step(14000, ann(2), false)).toBeNull();
    });

    test('a placement by hand holds until the playback leaves the Action', () => {
        const f = createCursorFollower();
        f.step(13000, ann(2), false);
        // Placed on 0 by hand; the video, a second ahead of its roll, plays through it.
        expect(f.step(13000, ann(0), false)).toBeNull();
        expect(f.step(500, ann(0), false)).toBeNull();
        expect(f.step(4000, ann(0), false)).toBeNull();
        expect(f.step(9000, ann(0), false)).toBeNull();
        expect(f.step(10500, ann(0), false)).toBe(1);
    });

    test('a hold on the last Action timed by its roll alone lasts until a roll is typed', () => {
        const open = (/** @type {number} */ cursor) => ({ actions: [checker(1000, 5000), checker(8000, undefined)], cursor });
        const f = createCursorFollower();
        f.step(9000, open(2), false);
        // Placed on the last Action by hand, the video a second ahead of its roll.
        expect(f.step(7000, open(1), false)).toBeNull();
        // A match's thinking time: a minute past the roll, the Cursor stays.
        expect(f.step(12000, open(1), false)).toBeNull();
        expect(f.step(68000, open(1), false)).toBeNull();
        expect(f.step(300000, open(1), false)).toBeNull();
    });

    test('a roll typed ends the hold on the Action left open', () => {
        const open = (/** @type {number} */ cursor) => ({ actions: [checker(1000, 5000), checker(8000, undefined)], cursor });
        const held = createCursorFollower();
        const freed = createCursorFollower();
        for (const f of [held, freed]) {
            f.step(9000, open(2), false);
            f.step(7000, open(1), false);
        }
        // Rewound into the stretch before the held Action, within the lead of a placement.
        expect(held.step(300000, open(1), false)).toBeNull();
        expect(freed.step(300000, open(1), false)).toBeNull();
        expect(held.step(7000, open(1), false)).toBeNull();
        expect(freed.step(7000, open(1), false, true)).toBe(0);
    });

    test('rewound into the last Action, then played past it: the Cursor leaves it for the end', () => {
        const f = createCursorFollower();
        f.step(14000, ann(2), false);
        expect(f.step(10000, ann(2), false)).toBe(1);
        expect(f.step(11000, ann(1), false)).toBeNull();
        expect(f.step(12500, ann(1), false)).toBe(2);
    });

    test('a video the panel placed at opening starts no transition: the Cursor stays at the end', () => {
        const f = createCursorFollower({ startMs: 9000 });
        // Reopened a little before the last Repère, the Cursor at the end where the user types.
        expect(f.step(9000, ann(2), false)).toBeNull();
        expect(f.step(9500, ann(2), false)).toBeNull();
        expect(f.step(11000, ann(2), false)).toBeNull();
        expect(f.step(13000, ann(2), false)).toBeNull();
        // Sent back by hand into an earlier stretch, the video is followed again.
        expect(f.step(3000, ann(2), false)).toBe(0);
    });

    test('a first instant away from where the panel placed the video is followed as before', () => {
        const f = createCursorFollower({ startMs: 9000 });
        expect(f.step(2000, ann(2), false)).toBeNull();
        expect(f.step(2500, ann(2), false)).toBe(0);
    });

    test('a quiet step never moves, and the transition it saw is spent', () => {
        const f = createCursorFollower();
        f.step(13000, ann(2), false);
        expect(f.step(2000, ann(2), true)).toBeNull();
        expect(f.step(2500, ann(2), false)).toBeNull();
    });
});

describe('isTyping', () => {
    const actions = [checker(1000, 5000)];

    test('an Action loaded as it is written is not typing; a new roll or a touched list is', () => {
        expect(isTyping({ actions, entry: { at: 0, replacing: true, dice: [1, 3], notation: '8/5 6/5' } }, { phase: 'roll' })).toBe(false);
        expect(isTyping({ actions, entry: { at: 0, replacing: true, dice: [5, 2], notation: '' } }, { phase: 'roll' })).toBe(true);
        expect(isTyping({ actions, entry: { at: 0, replacing: true, dice: [3, 1], notation: '8/5 6/5' } }, { phase: 'candidate' })).toBe(true);
        expect(isTyping({ actions, entry: { at: 1, replacing: false, dice: [6, 0] } }, { phase: 'die1' })).toBe(true);
        expect(isTyping({ actions, entry: null }, { phase: 'dice' })).toBe(false);
    });
});

describe('typedRoll', () => {
    const actions = [checker(1000, 5000)];

    test('only the roll counts: a die, or dice other than the written ones; not a picked play', () => {
        expect(typedRoll({ actions, entry: { at: 1, replacing: false, dice: [6, 0] } }, { phase: 'die1' })).toBe(true);
        expect(typedRoll({ actions, entry: { at: 0, replacing: true, dice: [5, 2], notation: '' } }, { phase: 'roll' })).toBe(true);
        expect(typedRoll({ actions, entry: { at: 0, replacing: true, dice: [3, 1], notation: '8/5 6/5' } }, { phase: 'candidate' })).toBe(false);
        expect(typedRoll({ actions, entry: { at: 0, replacing: true, dice: [1, 3], notation: '' } }, { phase: 'roll' })).toBe(false);
        expect(typedRoll({ actions, entry: null }, { phase: 'dice' })).toBe(false);
    });
});

describe('createTypingPoint', () => {
    const at = (/** @type {number} */ cursor, n = 2) => ({
        cursor,
        actions: Array.from({ length: n }, (_, i) => ({ roll_tick_ms: 10000 * (i + 1), tick_ms: 10000 * (i + 1) + 5000 }))
    });

    test('the furthest instant reached at the end since the last Action recorded', () => {
        const point = createTypingPoint();
        point.see(60000, at(2));
        point.see(55000, at(2));
        expect(point.at()).toBe(60000);
        // The video looked at over a written play, or before it, is no typing.
        point.see(90000, at(0));
        point.see(12000, at(2));
        expect(point.at()).toBe(60000);
        // An Action recorded from an earlier instant: that is where the typing is now.
        point.see(45000, at(3, 3));
        expect(point.at()).toBe(45000);
    });
});
