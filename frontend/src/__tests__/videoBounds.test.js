import { describe, expect, it } from 'vitest';
import { boundsOf, boundsValid, clampToBounds, formatVideoTime, parseVideoTime } from '../utils/videoBounds.js';

describe('videoBounds', () => {
    it('reads what it writes, and none as none', () => {
        for (const ms of [0, 59_000, 61_000, 3_600_000, 3_723_000]) expect(parseVideoTime(formatVideoTime(ms))).toBe(ms);
        expect(formatVideoTime(null)).toBe('');
        expect(parseVideoTime('  ')).toBeNull();
    });

    it('takes seconds, m:ss and h:mm:ss, and refuses the rest', () => {
        expect(parseVideoTime('90')).toBe(90_000);
        expect(parseVideoTime('1:30')).toBe(90_000);
        expect(parseVideoTime('1:02:03')).toBe(3_723_000);
        for (const bad of ['1:60', 'a', '1:2:3:4', '-5', '1.5']) expect(parseVideoTime(bad)).toBeUndefined();
    });

    it('keeps an instant inside the match, and refuses an end before the start', () => {
        const b = boundsOf({ video_start_ms: 10_000, video_end_ms: 20_000 });
        expect([clampToBounds(0, b), clampToBounds(15_000, b), clampToBounds(30_000, b)]).toEqual([10_000, 15_000, 20_000]);
        expect(clampToBounds(5, boundsOf(null))).toBe(5);
        expect(boundsValid({ startMs: 20_000, endMs: 20_000 })).toBe(false);
        expect(boundsValid({ startMs: null, endMs: 1 })).toBe(true);
    });
});
