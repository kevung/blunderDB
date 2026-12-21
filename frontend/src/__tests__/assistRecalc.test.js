/**
 * assistRecalc.js — ce qu'un changement du document fait au décodage : recaler, arrêter, ou ne rien faire.
 */

import { describe, test, expect } from 'vitest';
import { classifyChange, requestAfter } from '../services/assistRecalc.js';

const roll = (/** @type {number} */ n, /** @type {any} */ extra = {}) => ({ side: n % 2, kind: 'checker', dice: [3, 1], roll_tick_ms: n * 1000, notation: `m${n}`, ...extra });
const proposed = (/** @type {number} */ n, state = 'check') => roll(n, { assist: { state } });
const user = (/** @type {number} */ n) => roll(n);

describe('classifyChange', () => {
    test('nothing moved, or only a mark: nothing to do', () => {
        const doc = [user(1), proposed(2), proposed(3)];
        expect(classifyChange(doc, doc).kind).toBe('none');
        expect(classifyChange(doc, [user(1), user(2), proposed(3)]).kind).toBe('marks');
        expect(classifyChange(doc, [user(1), proposed(2, 'sure'), proposed(3)]).kind).toBe('marks');
    });

    test('a lot the decoder lands is not a correction', () => {
        expect(classifyChange([user(1)], [user(1), proposed(2), proposed(3)]).kind).toBe('batch');
        expect(classifyChange([user(1), proposed(2)], [user(1), proposed(5), proposed(6)]).kind).toBe('batch');
    });

    test('a Proposition taken back, or a batch undone, stops everything', () => {
        expect(classifyChange([user(1), proposed(2), proposed(3)], [user(1)]).kind).toBe('stop');
        const asked = [user(1), { ...user(2), assist: { state: 'check', play_only: true } }];
        expect(classifyChange(asked, [user(1), { ...user(2), notation: undefined }]).kind).toBe('stop');
    });

    test('a correction decodes the rest from the next rank, an insertion from its own', () => {
        expect(classifyChange([user(1), proposed(2), proposed(3)], [user(1), user(2), proposed(3)])).toEqual({ kind: 'marks' });
        expect(classifyChange([user(1), proposed(2), proposed(3)], [user(1), { ...user(2), notation: 'other' }, proposed(3)])).toEqual({ kind: 'edit', at: 2 });
        expect(classifyChange([user(1), proposed(3), proposed(4)], [user(1), { ...user(2), dice: [6, 6] }, proposed(3), proposed(4)])).toEqual({ kind: 'edit', at: 2 });
    });

    test('an entry at the end of the document, a confirmation, a removal of the user’s own, an undo', () => {
        expect(classifyChange([user(1)], [user(1), user(2)])).toEqual({ kind: 'edit', at: 2 });
        expect(classifyChange([user(1), user(2)], [user(1)])).toEqual({ kind: 'edit', at: 1 });
    });
});

describe('requestAfter', () => {
    const trace = { v: 1 };
    const doc = [user(1), proposed(2), proposed(3)];

    test('a mark or a lot leaves the request as it is', () => {
        const request = { id: 1, trace, at: 1, decoded: false };
        expect(requestAfter(request, { kind: 'marks' }, doc)).toBe(request);
        expect(requestAfter(request, { kind: 'batch' }, doc)).toBe(request);
    });

    test('a stop keeps the trace and the anchor, and says so', () => {
        const request = { id: 1, trace, at: 1, decoded: false };
        expect(requestAfter(request, { kind: 'stop' }, doc)).toEqual({ ...request, stopped: true });
    });

    test('an edit after a finished decoding asks again from the rank that follows it', () => {
        const next = requestAfter({ id: 1, trace, at: 1, decoded: false }, { kind: 'edit', at: 2 }, doc);
        expect(next).toEqual({ id: 1, trace, at: 2 });
        expect(next.decoded).toBeUndefined();
    });

    test('an edit past the anchor of a decoding under way leaves it, which starts over by itself', () => {
        const request = { id: 1, trace, at: 1 };
        expect(requestAfter(request, { kind: 'edit', at: 2 }, doc)).toBe(request);
    });

    test('an edit before it, or a stopped one, takes the older of the two anchors', () => {
        const request = { id: 1, trace, at: 2 };
        expect(requestAfter(request, { kind: 'edit', at: 1 }, doc).at).toBe(1);
        const stopped = { id: 1, trace, at: 1, stopped: true };
        expect(requestAfter(stopped, { kind: 'edit', at: 2 }, doc)).toEqual({ id: 1, trace, at: 1 });
    });
});
