/**
 * assistDecoding.js — le décodage d'un brouillon : les lots posés par des gestes, la reprise après un
 * jet de l'utilisateur, l'ancre retrouvée dans un document qui a bougé, l'arrêt sans un lot de plus.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { readFileSync } from 'node:fs';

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
import { anchorSlot, decodeDraft, QUIET_MS, repereOf } from '../services/assistDecoding.js';

/** @type {{before: any, runs: {at: number, batches: any[], after: any[]}[]}} */
const said = JSON.parse(readFileSync('src/__tests__/fixtures/assist-resume.json', 'utf8'));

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

let lastId = 0;

/**
 * A draft and its decoding. `user` is a gesture of the user: the document it leaves, a revision later.
 *
 * @param {any[]} actions @param {any} [request]
 */
function decode(actions, request = { id: ++lastId, trace: { v: 1 }, at: 1 }, noPrior = false) {
    let doc = { revision: 1, actions };
    /** @type {any[]} */
    const recorded = [];
    const onerror = vi.fn();
    const onreach = vi.fn();
    const user = (/** @type {any[]} */ next) => void (doc = { revision: doc.revision + 1, actions: next });
    const record = async (/** @type {any} */ g, /** @type {number} */ revision) => {
        if (revision !== doc.revision) return null;
        recorded.push(g);
        const to = g.HasTo ? g.To : doc.actions.length;
        const kept = doc.actions.slice(g.At).filter((a, i) => !a.assist || g.At + i >= to);
        user([...doc.actions.slice(0, g.At), ...[...kept, ...g.Actions].sort((a, b) => a.roll_tick_ms - b.roll_tick_ms)]);
        return doc;
    };
    const stop = decodeDraft(request, { noPrior, draft: async () => doc, record, onerror, onreach });
    return { recorded, stop, request, onerror, onreach, user, doc: () => doc.actions };
}

const tickOf = (/** @type {any} */ a) => a.roll_tick_ms;

/** Go's answer to the last request. */
const answer = async (/** @type {any} */ batch) => {
    emit('batch', { tag: asked().at(-1)?.tag, done: false, actions: [], ...batch });
    await flush();
};
const quiet = async () => {
    await vi.advanceTimersByTimeAsync(QUIET_MS);
    await flush();
};

beforeEach(() => {
    vi.clearAllMocks();
    listeners.clear();
    vi.useFakeTimers();
});

afterEach(() => vi.useRealTimers());

describe('the decoding of a draft', () => {
    test('a Proposition confirmed before the lot lands is no reason to start over', async () => {
        const { user, doc, recorded, request } = decode([roll(1000), roll(2000, CHECK), roll(3000, CHECK)]);
        await flush();
        user(doc().map((a, i) => (i === 1 ? { ...a, assist: undefined } : a)));
        await answer({ at: 3, actions: [roll(4000, CHECK)] });
        expect(recorded).toHaveLength(1);
        await answer({ at: 4, done: true });
        expect(asked()).toHaveLength(1);
        expect(request.decoded).toBe(false);
    });

    test('a Proposition confirmed past the rank of the lot starts it over', async () => {
        const { user, doc, recorded } = decode([roll(1000), roll(2000, CHECK), roll(3000, CHECK)], { id: ++lastId, trace: {}, at: 2 });
        await flush();
        user(doc().map((a, i) => (i === 2 ? { ...a, assist: undefined } : a)));
        await answer({ at: 2, actions: [roll(4000, CHECK)] });
        expect(recorded).toHaveLength(0);
        await quiet();
        expect(asked()).toHaveLength(2);
    });

    test('says where it is: waiting for the first lot, then landing, then done', async () => {
        const phases = /** @type {string[]} */ ([]);
        const request = { id: ++lastId, trace: {}, at: 1 };
        decodeDraft(request, {
            noPrior: false,
            draft: async () => ({ revision: 1, actions: [roll(1000)] }),
            record: async () => ({ revision: 2, actions: [roll(1000), roll(2000, CHECK)] }),
            onphase: (p) => phases.push(p)
        });
        await flush();
        await answer({ at: 1, actions: [roll(2000, CHECK)], done: true });
        expect(phases).toEqual(['waiting', 'landing', 'done']);
    });

    test('a provisional trace is asked for open, so that Go leaves its last game unfinished', async () => {
        decode([roll(1000)], { id: ++lastId, trace: { v: 1 }, at: 1, open: true });
        await flush();
        expect(asked()).toEqual([{ at: 1, noPrior: false, trace: { v: 1 }, open: true, tag: expect.any(Number) }]);
    });

    test('decoded to its end, a provisional trace leaves the decoding unfinished', async () => {
        const { request } = decode([roll(1000)], { id: ++lastId, trace: { v: 1 }, at: 1, open: true });
        await flush();
        await answer({ at: 1, done: true });
        expect(request.decoded).toBeUndefined();
    });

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

    test('a batch replaces only the Propositions Go says it has gone past: stopped, the others stay', async () => {
        const { recorded, stop, doc } = decode([roll(1000), roll(2000, CHECK), roll(3000, CHECK), roll(9000, CHECK)]);
        await flush();
        await answer({ at: 1, to: 2, actions: [roll(2000)] });
        stop();
        expect(recorded).toEqual([{ Kind: 'assist_propose', At: 1, To: 2, HasTo: true, Actions: [roll(2000)] }]);
        expect(doc().map(tickOf)).toEqual([1000, 2000, 3000, 9000]);
        expect(doc()[1].assist).toBeUndefined();
    });

    test('says it has reached the latest instant of the batch, whatever the user wrote among it', async () => {
        const { onreach, doc } = decode([roll(1000), roll(2500), roll(2800, CHECK), roll(9000, CHECK)]);
        await flush();
        await answer({ at: 1, to: 3, actions: [roll(3000)] });
        expect(doc().map(tickOf)).toEqual([1000, 2500, 3000, 9000]);
        expect(onreach).toHaveBeenLastCalledWith(3000);
    });

    test('goes on after the rolls of the user it stops at, over those nothing was proposed between', async () => {
        const { request } = decode([roll(1000), roll(2000, CHECK), roll(3000), roll(4000), roll(5000, CHECK)]);
        await flush();
        await answer({ at: 1, done: true, until: 1 });
        expect(asked().map((r) => r.at)).toEqual([1, 3]);
        expect(request.decoded).toBeUndefined();
        await answer({ at: 3, done: true });
        expect(request.decoded).toBe(false);
    });

    test('asks between two rolls the removal of a Proposition made neighbours', async () => {
        const { doc } = decode([roll(1000), roll(2000, CHECK), roll(3000), roll(4000, CHECK), roll(5000)]);
        await flush();
        await answer({ at: 1, actions: [roll(2000, CHECK)] });
        expect(doc()).toHaveLength(4);
        await answer({ at: 2, done: true, until: 2 });
        expect(asked().at(-1)?.at).toBe(3);
        await answer({ at: 3, actions: [roll(4000, CHECK)] });
        await answer({ at: 4, done: true, until: 4 });
        expect(asked().map((r) => r.at)).toEqual([1, 3, 5]);
    });

    test('the request that replaces an interrupted one still asks between them', async () => {
        const first = decode([roll(1000), roll(2000, CHECK), roll(3000), roll(4000, CHECK), roll(5000), roll(6000)]);
        await flush();
        await answer({ at: 1, actions: [roll(2000, CHECK)] });
        first.stop();
        decode(first.doc(), { id: first.request.id, trace: {}, at: 1 });
        await flush();
        await answer({ at: 1, done: true, until: 1 });
        expect(asked().at(-1)?.at).toBe(2);
        await answer({ at: 2, done: true, until: 2 });
        expect(asked().at(-1)?.at).toBe(4);
    });

    test('a Proposition confirmed as it comes does not hide what follows it', async () => {
        const { user, doc } = decode([roll(1000), roll(9000)]);
        await flush();
        await answer({ at: 1, actions: [roll(2000, CHECK)] });
        user(doc().map((a) => ({ ...a, assist: undefined })));
        await answer({ at: 2, actions: [roll(3000, CHECK)] });
        await quiet();
        expect(asked().at(-1)?.at).toBe(1);
        await answer({ at: 1, done: true, until: 1 });
        expect(asked().at(-1)?.at).toBe(2);
    });

    test('a roll of the user without an instant is gone over: Go decodes nothing after it', async () => {
        decode([roll(1000), roll(2000, CHECK), roll(null), roll(null), roll(5000)]);
        await flush();
        await answer({ at: 1, done: true, until: 1 });
        expect(asked().map((r) => r.at)).toEqual([1, 4]);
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

    test('a play confirmed before the first batch is not proposed again', async () => {
        const { recorded, user, request, doc } = decode([roll(1000), roll(2000, CHECK)]);
        await flush();
        user([roll(1000), roll(2000)]);
        await answer({ at: 1, actions: [roll(2000, CHECK)] });
        await answer({ at: 2, done: true });
        expect(recorded).toEqual([]);
        expect(cancel).toHaveBeenCalledTimes(1);
        await quiet();
        expect(asked().map((r) => r.at)).toEqual([1, 1]);
        await answer({ at: 1, done: true, until: 1 });
        await answer({ at: 2, done: true });
        expect(doc()).toEqual([roll(1000), roll(2000)]);
        expect(request.decoded).toBe(false);
    });

    test('a Proposition withdrawn or undone under way, it starts over from the anchor and gets to the end', async () => {
        const { user, request, doc, onerror } = decode([roll(1000)]);
        await flush();
        await answer({ at: 1, actions: [roll(2000, CHECK), roll(3000, CHECK)] });
        user([roll(1000)]);
        await answer({ at: 3, actions: [roll(4000, CHECK)] });
        expect(request.decoded).toBeUndefined();
        await quiet();
        await answer({ at: 1, actions: [roll(2000, CHECK), roll(3000, CHECK)] });
        await answer({ at: 3, actions: [roll(4000, CHECK)] });
        await answer({ at: 4, done: true });
        expect(doc()).toHaveLength(4);
        expect(request.decoded).toBe(false);
        expect(onerror).not.toHaveBeenCalled();
    });

    test('the draft changed before the request is read: a slot Go refuses is no failure', async () => {
        const { user, onerror, request } = decode([roll(1000), roll(2000)], { id: ++lastId, trace: {}, at: 2 });
        await flush();
        user([roll(1000)]);
        emit('error', { tag: asked()[0].tag, message: 'no slot 2' });
        await flush();
        await quiet();
        expect(asked().map((r) => r.at)).toEqual([2, 1]);
        await answer({ at: 1, done: true });
        expect(request.decoded).toBe(false);
        expect(onerror).not.toHaveBeenCalled();
    });

    test('a user who goes on acting is waited for, never raced', async () => {
        const { user, doc, request } = decode([roll(1000)]);
        await flush();
        user([...doc(), roll(2500)]);
        await answer({ at: 1, actions: [roll(2000, CHECK)] });
        for (let i = 0; i < 50; i++) {
            user([...doc(), roll(3000 + i)]);
            await quiet();
        }
        expect(start).toHaveBeenCalledTimes(1);
        await quiet();
        expect(start).toHaveBeenCalledTimes(2);
        await answer({ at: 1, done: true });
        expect(request.decoded).toBe(false);
        await vi.advanceTimersByTimeAsync(10 * QUIET_MS);
        expect(start).toHaveBeenCalledTimes(2);
    });

    test('stopped while it waits, it does not start again', async () => {
        const { user, doc, stop } = decode([roll(1000)]);
        await flush();
        user([...doc()]);
        await answer({ at: 1, actions: [] });
        stop();
        await quiet();
        expect(start).toHaveBeenCalledTimes(1);
    });

    test('a batch that cannot be recorded ends it, undone', async () => {
        const request = { id: ++lastId, trace: {}, at: 1 };
        const onerror = vi.fn();
        const record = vi.fn().mockRejectedValue(new Error('disk'));
        decodeDraft(request, { noPrior: false, draft: async () => ({ revision: 1, actions: [roll(1000)] }), record, onerror });
        await flush();
        await answer({ at: 1, actions: [roll(2000, CHECK)] });
        await answer({ at: 2, done: true });
        expect(record).toHaveBeenCalledTimes(1);
        expect(onerror).toHaveBeenCalledTimes(1);
        expect(request).not.toHaveProperty('decoded', false);
    });

    test('interrupted, what the one before had finished is no longer said done', async () => {
        const { request } = decode([roll(1000)]);
        await flush();
        await answer({ at: 1, done: true });
        expect(request.decoded).toBe(false);
        decode([roll(1000)], request, true).stop();
        expect(request.decoded).toBeUndefined();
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

describe('against the answers of the Service (assist_test.go writes them)', () => {
    test('2, 4 and 5 confirmed, the setting changed: the play between them is proposed again', async () => {
        let state = said.before;
        const request = { id: ++lastId, trace: {}, at: 0 };
        const answers = said.runs.flatMap((run) => run.batches.map((batch, i) => ({ batch, after: run.after[i] })));
        const record = async (/** @type {any} */ g, /** @type {number} */ revision) => {
            const { batch, after } = /** @type {any} */ (answers.shift());
            expect([g.At, revision]).toEqual([batch.at, state.revision]);
            return (state = after);
        };
        const onerror = vi.fn();
        decodeDraft(request, { noPrior: true, draft: async () => state, record, onerror });
        for (const [i, run] of said.runs.entries()) {
            await flush();
            expect(asked().map((r) => r.at)).toEqual(said.runs.slice(0, i + 1).map((r) => r.at));
            for (const batch of run.batches) await answer(batch);
        }
        expect(request).toHaveProperty('decoded', true);
        expect(onerror).not.toHaveBeenCalled();
        expect(state.actions.map(tickOf)).toEqual(said.before.actions.map(tickOf));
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

    test('a double of the user without an instant stays before it, and so does its answer, the assistant’s included', () => {
        const request = { id: 1, trace: null, at: 2 };
        const doubled = [roll(1000), { kind: 'double' }];
        anchorSlot(request, doubled);
        expect(anchorSlot(request, [...doubled, { kind: 'pass', tick_ms: 1000, assist: { state: 'uncertain', reason: 'gameEnd' } }])).toBe(3);
    });

    test('a roll the user typed is his even where its play is proposed', () => {
        const picked = [roll(1000), roll(2000, { ...CHECK, play_only: true })];
        const request = { id: 1, trace: null, at: 2 };
        anchorSlot(request, picked);
        expect(anchorSlot(request, picked)).toBe(2);
    });

    test('at the start of the draft, or before any instant, the slot itself', () => {
        const request = { id: 1, trace: null, at: 0 };
        expect(anchorSlot(request, [])).toBe(0);
        expect(anchorSlot(request, [roll(1000, CHECK)])).toBe(0);
    });
});

test('where an action stands in the video is what the engine says', () => {
    // Written by TestAssist_WhereAnActionStands.
    const cases = JSON.parse(readFileSync('src/__tests__/fixtures/assist-reperes.json', 'utf8'));
    expect(cases.length).toBeGreaterThan(0);
    for (const { action, ms } of cases) expect(repereOf(action), JSON.stringify(action)).toBe(ms);
});
