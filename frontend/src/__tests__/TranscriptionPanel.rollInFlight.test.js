/**
 * TranscriptionPanel.rollInFlight.test.js — le jet en cours de saisie reste celui du moteur : après
 * une annulation, à la réouverture d'un brouillon, et quand les touches arrivent plus vite que les
 * réponses. Ce qui attend son tour ne sort jamais de son brouillon, ni après lui.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    TranscriptionCandidates: vi.fn(),
    ListTranscriptions: vi.fn().mockResolvedValue([]),
    OpenTranscription: vi.fn(),
    ApplyTranscriptionGesture: vi.fn()
}));
vi.mock('../services/transcriptionSave.js', async (original) => ({
    .../** @type {any} */ (await original()),
    finishDraft: vi.fn(),
    exportDraftMat: vi.fn(),
    abandonDraft: vi.fn()
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({ LegalMoves: vi.fn().mockResolvedValue([]), PickTranscriptionVideo: vi.fn() }));

import { ApplyTranscriptionGesture, ListTranscriptions, OpenTranscription, TranscriptionCandidates } from '../../wailsjs/go/database/Database.js';
import { abandonDraft, exportDraftMat, finishDraft } from '../services/transcriptionSave.js';
import TranscriptionPanel from '../components/TranscriptionPanel.svelte';
import {
    transcriptionStore,
    transcriptionKeyStore,
    transcriptionHistoryActionStore,
    clearTranscription,
    setTranscription,
    resetTranscriptionKeys,
    bumpTranscriptionLibrary
} from '../stores/transcriptionStore.js';
import { EXIT_PATIENCE_MS } from '../services/keyOrder.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { candidatesAnswer } from './helpers/transcriptionCandidates.js';
import { blankPosition, emptyDraft } from './helpers/transcriptionPanel.js';

const PLAYS = [{ notation: '24/23 13/9' }, { notation: '13/8' }, { notation: '24/20 6/5' }];
const RANKED = [1, 0, 2].map((index, rank) => ({ index, move: PLAYS[index].notation, equity: 0.1 - rank / 10 }));

/** @typedef {{ before: string, after: string, typing: boolean }} Step */
/** The engine's rules the panel leans on: a free die, a roll started again, a play under a roll, the stack that counts a written turn for one. */
/** @type {{ id: number, library: number, actions: any[], entry: any, past: Step[], future: Step[], delay: number, dances: boolean }} */
const engine = { id: 1, library: 0, actions: [], entry: null, past: [], future: [], delay: 0, dances: false };
let answering = 0;
async function wait() {
    answering++;
    await new Promise((r) => setTimeout(r, engine.delay));
    answering--;
}

function state() {
    const n = engine.actions.length;
    const annotated = emptyDraft({ side: n % 2 });
    return {
        id: engine.id,
        can_undo: engine.past.length > 0,
        can_redo: engine.future.length > 0,
        annotated: {
            ...annotated,
            document: { ...annotated.document, actions: engine.actions },
            actions: engine.actions.map((a, index) => ({ index, kind: a.kind, side: index % 2, before: blankPosition(a.dice), notation: a.notation, inconsistencies: [] })),
            entry: engine.entry && { at: n, replacing: false, side: n % 2, kind: 'checker', ...engine.entry },
            cursor: n
        }
    };
}

async function apply(/** @type {any} */ _id, /** @type {any} */ g) {
    const { library } = engine;
    await wait();
    if (library !== engine.library) return state();
    const was = JSON.stringify([engine.actions, engine.entry]);
    const now = () => JSON.stringify([engine.actions, engine.entry]);
    const step = (typing = true) => {
        let before = was;
        while (!typing && engine.past.at(-1)?.typing) before = /** @type {Step} */ (engine.past.pop()).before;
        engine.past.push({ before, after: now(), typing });
        engine.future = [];
        return state();
    };
    if (g.Kind === 'clear_dice') {
        if (!engine.entry) throw new Error('transcript: nothing is being typed');
        engine.entry = { dice: [0, 0], selected: false };
        return step();
    }
    if (g.Kind === 'undo' || g.Kind === 'redo') {
        const undoes = g.Kind === 'undo';
        const last = (undoes ? engine.past : engine.future).pop();
        if (!last) return state();
        if (undoes && last.typing) last.after = was;
        (undoes ? engine.future : engine.past).push(last);
        [engine.actions, engine.entry] = JSON.parse(undoes ? last.before : last.after);
        return state();
    }
    const e = engine.entry?.dice[0] > 0 ? engine.entry : null;
    const full = e && e.dice[1] > 0;
    if (g.Kind === 'enter_die') engine.entry = { dice: e && !full ? [e.dice[0], g.Die] : [g.Die, 0], selected: false };
    else if (!full) throw new Error('transcript: the roll is not entered');
    else if (g.Kind === 'select_candidate') {
        engine.entry = { ...e, selected: true, notation: PLAYS[g.Candidate].notation };
        return state();
    } else if (g.Kind === 'validate' || g.Kind === 'dance') {
        if (g.Kind === 'validate' && !e.selected) throw new Error('transcript: no play is selected');
        engine.actions = [...engine.actions, { kind: g.Kind === 'dance' ? 'dance' : 'checker', dice: e.dice, notation: g.Kind === 'dance' ? 'Cannot Move' : e.notation }];
        engine.entry = null;
        return step(false);
    }
    return step();
}

/** Until the engine and the panel have nothing left in flight. */
async function rest() {
    for (let still = 0; still < 4; still = answering ? 0 : still + 1) {
        await new Promise((r) => setTimeout(r));
        await tick();
    }
}
const key = (/** @type {string} */ k) => fireEvent.keyDown(document.activeElement ?? document, { key: k, code: /\d/.test(k) ? `Digit${k}` : k, bubbles: true, cancelable: true });
async function typed(/** @type {string} */ keys) {
    for (const k of keys) {
        key(k);
        await rest();
    }
}
async function history(/** @type {'undo' | 'redo'} */ way) {
    transcriptionHistoryActionStore.set(/** @type {any} */ (way));
    await rest();
}
/** What the keyboard holds, and what the engine does. */
const dice = () => ({ keys: get(transcriptionKeyStore).dice, engine: engine.entry?.dice ?? [0, 0] });
const error = () => document.querySelector('[role="alert"]')?.textContent ?? '';

beforeEach(async () => {
    vi.clearAllMocks();
    databasePathStore.set('/tmp/test.db');
    activeTabStore.set('transcription');
    statusBarModeStore.set('TRANSCRIBE');
    Object.assign(engine, { id: 1, actions: [], entry: null, past: [], future: [], delay: 0, dances: false });
    /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(apply);
    /** @type {any} */ (TranscriptionCandidates).mockImplementation(async () => {
        await wait();
        return engine.dances ? candidatesAnswer([], []) : candidatesAnswer(PLAYS, RANKED);
    });
});

afterEach(() => {
    cleanup();
    clearTranscription();
    statusBarModeStore.set('NORMAL');
    activeTabStore.set('position');
});

async function open() {
    transcriptionStore.set(/** @type {any} */ (state()));
    render(TranscriptionPanel);
    await tick();
    document.getElementById('transcriptionPanel')?.focus();
}

describe('undoing a roll', () => {
    test('each step takes one die back, on screen as in the engine', async () => {
        await open();
        await typed('14');
        await history('undo');
        expect(dice()).toEqual({ keys: [1, 0], engine: [1, 0] });
        await history('undo');
        expect(dice()).toEqual({ keys: [0, 0], engine: [0, 0] });
        await typed('142');
        expect(error()).toBe('');
        expect(engine.actions.map((a) => a.dice)).toEqual([[1, 4]]);
        expect(dice()).toEqual({ keys: [2, 0], engine: [2, 0] });
    });

    test('one undo, then the second die alone', async () => {
        await open();
        await typed('14');
        await history('undo');
        await typed('5');
        expect(dice()).toEqual({ keys: [1, 5], engine: [1, 5] });
        expect(engine.entry.selected).toBe(true);
    });

    test('redo gives the roll back with its list, and the line picked', async () => {
        await open();
        await typed('14');
        await typed('j');
        await history('undo');
        await history('redo');
        expect(dice()).toEqual({ keys: [1, 4], engine: [1, 4] });
        expect(get(transcriptionKeyStore)).toMatchObject({ phase: 'roll', candidateCount: 3, selected: 1 });
        expect(engine.entry.notation).toBe(RANKED[1].move);
    });

    test('a turn written goes in one undo and comes back in one redo', async () => {
        await open();
        await typed('14');
        await typed('j');
        await typed('3');
        await history('undo');
        expect(dice()).toEqual({ keys: [0, 0], engine: [0, 0] });
        expect(engine.actions).toHaveLength(1);
        await history('undo');
        expect(engine.actions).toHaveLength(0);
        expect(dice()).toEqual({ keys: [0, 0], engine: [0, 0] });
        await history('redo');
        expect(engine.actions).toMatchObject([{ dice: [1, 4], notation: RANKED[1].move }]);
        expect(/** @type {any} */ (ApplyTranscriptionGesture).mock.calls.filter((/** @type {any[]} */ [, g]) => /do$/.test(g.Kind))).toHaveLength(3);
    });

    test('a dance is one turn like any other', async () => {
        await open();
        engine.dances = true;
        await typed('66');
        expect(engine.actions).toHaveLength(1);
        await history('undo');
        expect(dice()).toEqual({ keys: [0, 0], engine: [0, 0] });
        expect(engine.actions).toHaveLength(0);
        await history('redo');
        expect(engine.actions).toHaveLength(1);
    });
});

test('on a play written, the line shown is the one picked over it, when an undo gives it back', async () => {
    engine.actions = [{ kind: 'checker', dice: [1, 4], notation: PLAYS[0].notation }];
    engine.past = [{ before: '[[],null]', after: '', typing: false }];
    await open();
    const back = state();
    Object.assign(back.annotated, { cursor: 0, entry: { at: 0, replacing: true, side: 0, kind: 'checker', dice: [1, 4], selected: true, notation: PLAYS[2].notation } });
    setTranscription(state());
    /** @type {any} */ (ApplyTranscriptionGesture).mockResolvedValueOnce(back);
    await history('undo');
    expect(get(transcriptionKeyStore)).toMatchObject({ phase: 'roll', dice: [1, 4], selected: 2 });
});

test('a draft reopened on a roll being typed takes it up', async () => {
    Object.assign(engine, { entry: { dice: [1, 4], selected: true, notation: PLAYS[0].notation }, past: [{ before: '[[],null]', after: '', typing: true }] });
    /** @type {any} */ (ListTranscriptions).mockResolvedValue([{ id: 1, player1: 'A', player2: 'B', match_length: 7, action_count: 0, updated_at: '2026-01-01' }]);
    /** @type {any} */ (OpenTranscription).mockImplementation(async () => state());
    render(TranscriptionPanel);
    await rest();
    await fireEvent.click(/** @type {Element} */ (document.querySelector('#transcriptionPanel tbody tr')));
    await rest();
    expect(dice()).toEqual({ keys: [1, 4], engine: [1, 4] });
    expect(get(transcriptionKeyStore)).toMatchObject({ candidateCount: 3, selected: 1 });
});

/** Types `keys` without waiting for anything but `gap` ms; Z undoes, E is Escape, B Backspace, N End. */
async function rushed(/** @type {string} */ keys, gap = 0) {
    /** @type {Record<string, string>} */
    const names = { E: 'Escape', B: 'Backspace', N: 'End' };
    for (const k of keys) {
        if (k === 'Z') transcriptionHistoryActionStore.set('undo');
        else key(names[k] ?? k);
        await (gap ? new Promise((r) => setTimeout(r, gap)) : tick());
    }
}
const written = () => engine.actions.map((a) => a.dice.join(''));

describe('keys typed faster than the engine answers', () => {
    test.each([
        ['digits', '1463522', ['14', '63', '52'], [2, 0]],
        ['a die after an undo', '5Z4Z5E34', [], [3, 4]],
        ['a die after several undos', '146ZZ52', [], [5, 2]],
        ['a line picked, then the next roll', '14j63', ['14'], [6, 3]],
        ['a roll taken back before its plays', '14B52', [], [5, 2]],
        ['a roll taken back before its plays, given back, then the next', '45BZ2', ['45'], [2, 0]]
    ])('%s: the keyboard says what the engine holds', async (_name, keys, actions, held) => {
        for (const [delay, gap] of [
            [15, 10],
            [30, 3],
            [3, 0]
        ]) {
            Object.assign(engine, { actions: [], entry: null, past: [], future: [], delay });
            await open();
            await rushed(keys, gap);
            await rest();
            expect(error()).toBe('');
            expect(written()).toEqual(actions);
            expect(dice()).toEqual({ keys: held, engine: held });
            cleanup();
            resetTranscriptionKeys();
        }
    });

    test('whatever is typed, at once or key by key, the draft is the same', { timeout: 30000 }, async () => {
        let seed = 7;
        const draw = (/** @type {number} */ n) => (seed = (seed * 48271) % 2147483647) % n;
        for (let i = 0; i < 8; i++) {
            const keys = Array.from({ length: 12 }, () => '123456123456123456ZZjksNB'[draw(25)]).join('');
            const ends = [];
            for (const [delay, pause] of [
                [0, true],
                [4, false]
            ]) {
                Object.assign(engine, { library: engine.library + 1, actions: [], entry: null, past: [], future: [], delay });
                await open();
                for (const k of keys) {
                    await rushed(k);
                    if (pause) await rest();
                    else if (draw(3) === 0) await new Promise((r) => setTimeout(r, draw(6)));
                }
                await rest();
                expect(dice().keys, keys).toEqual(dice().engine);
                ends.push(JSON.stringify([engine.actions, engine.entry]));
                cleanup();
                resetTranscriptionKeys();
            }
            expect(ends[1], keys).toBe(ends[0]);
        }
    });

    test('Escape does not wait for the ranking of the roll it takes back', async () => {
        await open();
        await typed('1');
        /** @type {(v: any) => void} */
        let release = () => {};
        /** @type {any} */ (TranscriptionCandidates).mockImplementationOnce(() => new Promise((r) => (release = r)));
        await typed('4');
        expect(TranscriptionCandidates).toHaveBeenCalledTimes(1);
        await rushed('E');
        await rest();
        expect(dice()).toEqual({ keys: [0, 0], engine: [0, 0] });
        // The list of the roll taken back is not shown when it comes.
        release(candidatesAnswer(PLAYS, RANKED));
        await rest();
        expect(get(transcriptionKeyStore).candidateCount).toBe(0);
        await typed('52');
        expect(dice()).toEqual({ keys: [5, 2], engine: [5, 2] });
        expect(get(transcriptionKeyStore).candidateCount).toBe(3);
    });

    test('`f` waits its turn and comes after the digits typed before it', async () => {
        engine.delay = 5;
        await open();
        await rushed('14f');
        await rest();
        // The roll before it is written first; nobody is on the bar, so that is all it does.
        expect(written()).toEqual(['14']);
    });

    test('a ranking that fails does not silence the keyboard: the die refused goes, the roll is ranked again', async () => {
        engine.delay = 5;
        await open();
        /** @type {any} */ (TranscriptionCandidates).mockRejectedValueOnce(new Error('no ranking'));
        await typed('14');
        await typed('3');
        expect(dice()).toEqual({ keys: [1, 4], engine: [1, 4] });
        await typed('3');
        expect(dice()).toEqual({ keys: [3, 0], engine: [3, 0] });
        expect(written()).toEqual(['14']);
    });
});

test.each([
    ['another draft', () => ((engine.id = 2), state())],
    ['the draft of the same number in another library', () => (bumpTranscriptionLibrary(), state())]
])('what waits for its turn is never served in %s', async (_name, other) => {
    engine.delay = 20;
    await open();
    await rushed('1463Z');
    const calls = /** @type {any} */ (ApplyTranscriptionGesture).mock.calls;
    Object.assign(engine, { library: engine.library + 1, actions: [], entry: null, past: [], future: [] });
    setTranscription(other());
    resetTranscriptionKeys();
    const before = calls.length;
    await rest();
    expect(calls.slice(before)).toEqual([]);
    expect(get(transcriptionKeyStore)).toMatchObject({ phase: 'dice', dice: [0, 0] });
    // Its own keys do not wait for what the other one was doing.
    await typed('52');
    expect(calls.slice(before).map((/** @type {any} */ c) => c[0])).toEqual([other().id, other().id, other().id]);
    expect(dice().keys).toEqual([5, 2]);
});

describe('leaving a draft', () => {
    test.each([
        ['Terminer', finishDraft, () => fireEvent.keyDown(document.activeElement ?? document, { key: 'Enter', ctrlKey: true, bubbles: true, cancelable: true })],
        ['Abandonner', abandonDraft, () => fireEvent.click(/** @type {Element} */ (document.querySelector('.danger-btn')))],
        [
            'Exporter',
            exportDraftMat,
            async () => {
                await fireEvent.click(/** @type {Element} */ (document.querySelector('[data-testid="transcription-more-button"]')));
                await fireEvent.click(/** @type {Element} */ ([...document.querySelectorAll('button, [role="menuitem"]')].find((b) => b.textContent?.trim() === 'Export .mat')));
            }
        ]
    ])('%s comes after every key typed before it, and takes none typed after', async (_name, exit, act) => {
        engine.delay = 15;
        await open();
        await rushed('14635');
        await act();
        key('2');
        await vi.waitFor(() => expect(exit).toHaveBeenCalledTimes(1));
        expect(written()).toEqual(['14', '63']);
        expect(engine.entry.dice).toEqual([5, 0]);
        expect(/** @type {any} */ (exit).mock.calls[0][0].annotated.actions).toHaveLength(2);
    });

    test('back to the list, what was typed is in the draft', async () => {
        engine.delay = 15;
        await open();
        await rushed('1463');
        await fireEvent.click(/** @type {Element} */ ([...document.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Drafts')));
        await vi.waitFor(() => expect(get(transcriptionStore)).toBeNull());
        expect(written()).toEqual(['14']);
        expect(engine.entry).toMatchObject({ dice: [6, 3], selected: true });
    });

    test('a ranking that never comes back keeps nobody in the draft; the button says it is leaving', async () => {
        await open();
        await typed('1');
        /** @type {any} */ (TranscriptionCandidates).mockImplementationOnce(() => new Promise(() => {}));
        await typed('4');
        await rushed('6');
        vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
        try {
            const drafts = () => /** @type {HTMLButtonElement} */ ([...document.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Drafts'));
            await fireEvent.click(drafts());
            expect(drafts().disabled).toBe(true);
            await vi.advanceTimersByTimeAsync(EXIT_PATIENCE_MS + 100);
        } finally {
            vi.useRealTimers();
        }
        await vi.waitFor(() => expect(get(transcriptionStore)).toBeNull());
        expect(engine.entry).toMatchObject({ dice: [1, 4] });
    });

    test('another tab shown, what was typed is written all the same', async () => {
        engine.delay = 15;
        await open();
        await rushed('1463');
        cleanup();
        await rest();
        expect(written()).toEqual(['14']);
        expect(engine.entry).toMatchObject({ dice: [6, 3], selected: true });
    });
});

test.each([
    ['changing the side of nothing', 's'],
    ['going to the end it is at', 'N']
])('%s leaves the die typed where it is', async (_name, k) => {
    await open();
    await typed('4');
    await rushed(k);
    await rest();
    expect(dice()).toEqual({ keys: [4, 0], engine: [4, 0] });
    await typed('1');
    expect(dice()).toEqual({ keys: [4, 1], engine: [4, 1] });
});
