/**
 * assistDecoding.js — le décodage d'un brouillon : les lots posés par des gestes, la reprise après un
 * jet de l'utilisateur, l'ancre retrouvée dans un document qui a bougé, l'arrêt sans un lot de plus.
 */

import { describe, test, expect, vi, beforeEach } from 'vitest';

/** @type {Map<string, Set<Function>>} */
const listeners = vi.hoisted(() => new Map());
vi.mock('../../wailsjs/runtime/runtime.js', () => ({
    EventsOn: (/** @type {string} */ name, /** @type {Function} */ cb) => {
        if (!listeners.has(name)) listeners.set(name, new Set());
        listeners.get(name)?.add(cb);
        return () => listeners.get(name)?.delete(cb);
    }
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({
    StartTranscriptionAssist: vi.fn().mockResolvedValue(undefined),
    CancelTranscriptionAssist: vi.fn().mockResolvedValue(undefined)
}));

import { StartTranscriptionAssist, CancelTranscriptionAssist } from '../../wailsjs/go/gui/App.js';
import { anchorSlot, decodeDraft } from '../services/assistDecoding.js';

const start = vi.mocked(StartTranscriptionAssist);
const cancel = vi.mocked(CancelTranscriptionAssist);

const emit = (/** @type {string} */ what, /** @type {any} */ payload) => listeners.get(`transcription-assist:${what}`)?.forEach((cb) => cb(payload));
const flush = async () => {
    for (let i = 0; i < 20; i++) await Promise.resolve();
};
/** The requests sent to Go: the slot, the setting, the tag. */
const asked = () => start.mock.calls.map(([, body, tag]) => ({ ...JSON.parse(body), tag }));

const roll = (/** @type {number | null} */ ms, /** @type {any} */ assist = undefined) => ({ kind: 'checker', roll_tick_ms: ms ?? undefined, assist });
const CHECK = { state: 'check' };

/** @param {any[]} actions @param {any} [request] */
function decode(actions, request = { id: 3, trace: { v: 1 }, at: 1 }, noPrior = false) {
    /** @type {any[]} */
    const recorded = [];
    const onerror = vi.fn();
    const stop = decodeDraft(request, { noPrior, actions: () => actions, record: async (g) => void recorded.push(g), onerror });
    return { recorded, stop, request, onerror };
}

beforeEach(() => {
    vi.clearAllMocks();
    listeners.clear();
});

describe('the decoding of a draft', () => {
    test('asks from the anchor with the setting, and records each batch, the last one included', async () => {
        const { recorded, request } = decode([roll(1000)], undefined, true);
        await flush();
        expect(asked()).toEqual([{ at: 1, noPrior: true, trace: { v: 1 }, tag: expect.any(Number) }]);
        const { tag } = asked()[0];
        emit('batch', { tag, at: 1, actions: [roll(2000, CHECK)], done: false });
        emit('batch', { tag, at: 2, actions: [], done: true });
        await flush();
        expect(recorded).toEqual([
            { Kind: 'assist_propose', At: 1, Actions: [roll(2000, CHECK)] },
            { Kind: 'assist_propose', At: 2, Actions: [] }
        ]);
        expect(request.decoded).toBe(true);
        expect(cancel).not.toHaveBeenCalled();
    });

    test('goes on after the rolls of the user it stops at', async () => {
        const actions = [roll(1000), roll(2000, CHECK), roll(3000), roll(4000), roll(5000, CHECK)];
        const { request } = decode(actions);
        await flush();
        emit('batch', { tag: asked()[0].tag, at: 2, actions: [], done: true, until: 2 });
        await flush();
        expect(asked().map((r) => r.at)).toEqual([1, 4]);
        expect(request.decoded).toBeUndefined();
        emit('batch', { tag: asked()[1].tag, at: 4, actions: [], done: true });
        await flush();
        expect(request.decoded).toBe(false);
    });

    test('stopped, records nothing more and cancels before the next one starts', async () => {
        /** @type {string[]} */
        const order = [];
        start.mockImplementation(async (_id, _body, tag) => void order.push(`start ${tag}`));
        cancel.mockImplementation(async () => {
            for (let i = 0; i < 5; i++) await Promise.resolve();
            order.push('cancel');
        });
        const first = decode([roll(1000)]);
        await flush();
        const { tag } = asked()[0];
        first.stop();
        const second = decode([roll(1000)], first.request, true);
        await flush();
        emit('batch', { tag, at: 1, actions: [roll(2000, CHECK)], done: false });
        emit('cancelled', { tag });
        await flush();
        expect(first.recorded).toEqual([]);
        expect(order).toEqual([`start ${tag}`, 'cancel', `start ${tag + 1}`]);
        emit('batch', { tag: tag + 1, at: 1, actions: [], done: true });
        await flush();
        expect(second.recorded).toHaveLength(1);
        expect(second.request.decoded).toBe(true);
    });

    test('an error ends it and is said once', async () => {
        const { onerror, request } = decode([roll(1000)]);
        await flush();
        emit('error', { tag: asked()[0].tag, message: 'no' });
        emit('error', { tag: asked()[0].tag, message: 'no' });
        await flush();
        expect(onerror).toHaveBeenCalledTimes(1);
        expect(request.decoded).toBeUndefined();
        start.mockRejectedValueOnce(new Error('no'));
        const refused = decode([roll(1000)]);
        await flush();
        expect(refused.onerror).toHaveBeenCalledTimes(1);
    });
});

describe('the anchor', () => {
    test('follows the action it comes after when the document moves', () => {
        const before = [roll(1000), roll(2000, CHECK), roll(3000), roll(4000, CHECK)];
        const request = { id: 1, trace: null, at: 3 };
        expect(anchorSlot(request, before)).toBe(3);
        expect(anchorSlot(request, [before[0], before[2], before[3]])).toBe(2);
        expect(anchorSlot(request, [before[0], roll(1500), ...before.slice(1)])).toBe(4);
        expect(anchorSlot(request, before.slice(0, 1))).toBe(1);
    });

    test('a double of the user without an instant stays before it, what closes a game after', () => {
        const request = { id: 1, trace: null, at: 2 };
        const doubled = [roll(1000), { kind: 'double' }];
        anchorSlot(request, doubled);
        expect(anchorSlot(request, [...doubled, { kind: 'pass', tick_ms: 1000, assist: { state: 'uncertain', reason: 'gameEnd' } }])).toBe(2);
    });

    test('at the start of the draft, or before any instant, the slot itself', () => {
        const request = { id: 1, trace: null, at: 0 };
        expect(anchorSlot(request, [])).toBe(0);
        expect(anchorSlot(request, [roll(1000, CHECK)])).toBe(0);
    });
});
