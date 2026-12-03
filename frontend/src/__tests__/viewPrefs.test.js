/**
 * viewPrefs.test.js
 *
 * Per-key display settings kept in the interface's storage: round trip, a bounded
 * least-recently-used window, namespaces apart, and a failing storage forgiven.
 */
import { describe, test, expect, beforeEach, vi } from 'vitest';
import { viewPrefs } from '../utils/viewPrefs.js';

beforeEach(() => localStorage.clear());

describe('viewPrefs', () => {
    test('keeps a value per key and per namespace', () => {
        const a = viewPrefs('a');
        a.set(1, [true, false]);
        expect(a.get(1)).toEqual([true, false]);
        expect(a.get('1')).toEqual([true, false]);
        expect(a.get(2)).toBeUndefined();
        expect(viewPrefs('b').get(1)).toBeUndefined();
    });

    test('forgets the least recently used key past the limit', () => {
        const p = viewPrefs('lru', 3);
        for (const k of [1, 2, 3]) p.set(k, k);
        p.get(1); // 1 is now the freshest, 2 the oldest
        p.set(4, 4);
        expect(p.get(2)).toBeUndefined();
        expect([1, 3, 4].map((k) => p.get(k))).toEqual([1, 3, 4]);
    });

    test('the default window is 200 keys', () => {
        const p = viewPrefs('big');
        for (let k = 0; k < 205; k++) p.set(k, k);
        expect(p.get(4)).toBeUndefined();
        expect(p.get(5)).toBe(5);
        expect(JSON.parse(localStorage.getItem('blunderdb.viewPrefs.big') ?? '[]')).toHaveLength(200);
    });

    test('a corrupt or throwing storage is only forgotten', () => {
        localStorage.setItem('blunderdb.viewPrefs.x', '{oops');
        expect(viewPrefs('x').get(1)).toBeUndefined();
        const spy = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
            throw new Error('blocked');
        });
        expect(() => viewPrefs('x').set(1, 1)).not.toThrow();
        spy.mockRestore();
    });
});
