/**
 * TranscriptionPanel.rollInFlight.test.js — le jet en cours de saisie reste celui du moteur : après
 * une annulation, à la réouverture d'un brouillon, et quand les chiffres arrivent plus vite que les
 * coups du jet précédent.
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
vi.mock('../../wailsjs/go/gui/App.js', () => ({ LegalMoves: vi.fn().mockResolvedValue([]), PickTranscriptionVideo: vi.fn() }));

import { ApplyTranscriptionGesture, ListTranscriptions, OpenTranscription, TranscriptionCandidates } from '../../wailsjs/go/database/Database.js';
import TranscriptionPanel from '../components/TranscriptionPanel.svelte';
import { transcriptionStore, transcriptionKeyStore, transcriptionHistoryActionStore, clearTranscription } from '../stores/transcriptionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { candidatesAnswer } from './helpers/transcriptionCandidates.js';
import { blankPosition, emptyDraft } from './helpers/transcriptionPanel.js';

const PLAYS = [{ notation: '24/23 13/9' }, { notation: '13/8' }, { notation: '24/20 6/5' }];
const RANKED = [1, 0, 2].map((index, rank) => ({ index, move: PLAYS[index].notation, equity: 0.1 - rank / 10 }));

/** The engine's rules the panel leans on: a free die, a roll started again, a play under a roll, the stack. */
/** @type {{ actions: any[], entry: any, past: string[], future: string[], delay: number, dances: boolean }} */
const engine = { actions: [], entry: null, past: [], future: [], delay: 0, dances: false };
const wait = () => new Promise((r) => setTimeout(r, engine.delay));

function state() {
    const n = engine.actions.length;
    const annotated = emptyDraft({ side: n % 2 });
    return {
        id: 1,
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
    await wait();
    const was = JSON.stringify([engine.actions, engine.entry]);
    const restore = (/** @type {string[]} */ from, /** @type {string[]} */ to) => {
        const doc = from.pop();
        if (doc === undefined) return;
        to.push(was);
        [engine.actions, engine.entry] = JSON.parse(doc);
    };
    if (g.Kind === 'undo') return (restore(engine.past, engine.future), state());
    if (g.Kind === 'redo') return (restore(engine.future, engine.past), state());
    const e = engine.entry;
    const full = e && e.dice[1] > 0;
    if (g.Kind === 'enter_die') engine.entry = { dice: e && !full ? [e.dice[0], g.Die] : [g.Die, 0], selected: false };
    else if (!full) throw new Error('transcript: the roll is not entered');
    else if (g.Kind === 'select_candidate') engine.entry = { ...e, selected: true, notation: PLAYS[g.Candidate].notation };
    else if (g.Kind === 'validate' || g.Kind === 'dance') {
        if (g.Kind === 'validate' && !e.selected) throw new Error('transcript: no play is selected');
        engine.actions = [...engine.actions, { kind: g.Kind === 'dance' ? 'dance' : 'checker', dice: e.dice, notation: g.Kind === 'dance' ? 'Cannot Move' : e.notation }];
        engine.entry = null;
    }
    engine.past.push(was);
    engine.future = [];
    return state();
}

/** Until the engine and the panel have nothing left in flight. */
async function rest() {
    for (let i = 0; i < 12; i++) {
        await new Promise((r) => setTimeout(r, engine.delay));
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
    Object.assign(engine, { actions: [], entry: null, past: [], future: [], delay: 0, dances: false });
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

    test('redo gives the roll back with its list', async () => {
        await open();
        await typed('14');
        await typed('j');
        await history('undo');
        await history('undo');
        await history('redo');
        expect(dice()).toEqual({ keys: [1, 4], engine: [1, 4] });
        expect(get(transcriptionKeyStore)).toMatchObject({ phase: 'roll', candidateCount: 3, selected: 0 });
        await history('redo');
        expect(get(transcriptionKeyStore).selected).toBe(1);
        expect(engine.entry.notation).toBe(RANKED[1].move);
    });

    test('back to a play already validated: its list, and the line it holds', async () => {
        await open();
        await typed('14');
        await typed('j');
        await typed('3');
        await history('undo');
        await history('undo');
        expect(dice()).toEqual({ keys: [1, 4], engine: [1, 4] });
        expect(get(transcriptionKeyStore)).toMatchObject({ candidateCount: 3, selected: 1 });
        expect(engine.entry.notation).toBe(RANKED[1].move);
    });

    test('a dance goes with the die that made it', async () => {
        await open();
        engine.dances = true;
        await typed('66');
        expect(engine.actions).toHaveLength(1);
        await history('undo');
        expect(dice()).toEqual({ keys: [6, 0], engine: [6, 0] });
        await history('redo');
        expect(engine.actions).toHaveLength(1);
    });
});

test('a draft reopened on a roll being typed takes it up', async () => {
    Object.assign(engine, { entry: { dice: [1, 4], selected: true, notation: PLAYS[0].notation }, past: ['[[],null]'] });
    /** @type {any} */ (ListTranscriptions).mockResolvedValue([{ id: 1, player1: 'A', player2: 'B', match_length: 7, action_count: 0, updated_at: '2026-01-01' }]);
    /** @type {any} */ (OpenTranscription).mockImplementation(async () => state());
    render(TranscriptionPanel);
    await rest();
    await fireEvent.click(/** @type {Element} */ (document.querySelector('#transcriptionPanel tbody tr')));
    await rest();
    expect(dice()).toEqual({ keys: [1, 4], engine: [1, 4] });
    expect(get(transcriptionKeyStore)).toMatchObject({ candidateCount: 3, selected: 1 });
});

test('digits typed faster than the plays come back are all written', async () => {
    engine.delay = 15;
    await open();
    for (const k of '1463522') {
        key(k);
        await new Promise((r) => setTimeout(r, 10));
    }
    await rest();
    await rest();
    expect(error()).toBe('');
    expect(engine.actions.map((a) => a.dice)).toEqual([
        [1, 4],
        [6, 3],
        [5, 2]
    ]);
    expect(dice()).toEqual({ keys: [2, 0], engine: [2, 0] });
});
