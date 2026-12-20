/** keyOrder.test.js — ce qui échoue, ou n'est plus voulu, ne retient pas les touches suivantes. */

import { describe, expect, test, vi } from 'vitest';
import { createKeyOrder } from '../services/keyOrder.js';

const order = () => createKeyOrder({ ours: () => true, sent: () => Promise.resolve(), inFlight: () => 0 });
const keyboard = () => /** @type {const} */ ('keyboard');

describe('the order of the keystrokes', () => {
    test('an answer that fails, or a key that throws, lets the next keys through', async () => {
        vi.spyOn(console, 'error').mockImplementation(() => {});
        const o = order();
        /** @type {string[]} */
        const served = [];
        o.settle(Promise.resolve(), () => Promise.reject(new Error('lost')));
        o.turn(keyboard, () => {
            served.push('a');
            throw new Error('refused');
        });
        o.settle(Promise.reject(new Error('lost')), () => served.push('never'));
        o.turn(keyboard, () => served.push('b'));
        await o.drained();
        o.turn(keyboard, () => served.push('c'));
        expect(served).toEqual(['a', 'b', 'c']);
        expect(o.live()).toBe(false);
    });

    test('an answer superseded does nothing; one that writes is waited for', async () => {
        const o = order();
        const read = vi.fn();
        const write = vi.fn();
        o.settle(Promise.resolve(), read);
        o.settle(Promise.resolve(), write, true);
        o.supersede();
        expect(o.ready(() => 'gestures')).toBe(false);
        await o.drained();
        expect(read).not.toHaveBeenCalled();
        expect(write).toHaveBeenCalled();
    });
});
