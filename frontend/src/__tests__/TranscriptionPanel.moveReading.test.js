/**
 * TranscriptionPanel.moveReading.test.js — le coup d'un jet saisi, lu sur la vidéo (ADR-0126) : le
 * jet suivant ne prend que le coup sûr, et l'écrit comme Proposition ; une frappe l'emporte toujours
 * sur la lecture, qui ne s'attache qu'à son jet.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    TranscriptionCandidates: vi.fn(),
    ListTranscriptions: vi.fn().mockResolvedValue([]),
    ApplyTranscriptionGesture: vi.fn(),
    ReadTranscribedPlay: vi.fn()
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({ LegalMoves: vi.fn().mockResolvedValue([]), PickTranscriptionVideo: vi.fn() }));
vi.mock('../components/VideoPane.svelte', async () => await import('./fixtures/FakeVideoPane.svelte'));
const assistant = vi.hoisted(() => ({ made: /** @type {any[]} */ ([]), rolls: /** @type {any[]} */ ([]), cancels: 0, disposed: 0 }));
vi.mock('../services/moveAssistant.js', () => ({
    createMoveAssistant: (/** @type {any} */ options) => {
        assistant.made.push(options);
        return { start: (/** @type {any} */ r) => assistant.rolls.push(r), cancel: () => assistant.cancels++, dispose: () => assistant.disposed++ };
    }
}));

import { ApplyTranscriptionGesture, TranscriptionCandidates } from '../../wailsjs/go/database/Database.js';
import TranscriptionPanel from '../components/TranscriptionPanel.svelte';
import { transcriptionStore, transcriptionKeyStore, transcriptionHistoryActionStore, setTranscription, clearTranscription, setAssistOn } from '../stores/transcriptionStore.js';
import { freeStep, newBoardPlay } from '../services/transcriptionPlay.js';
import { quizPlayStore } from '../stores/quizPlayStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { candidatesAnswer } from './helpers/transcriptionCandidates.js';
import { gestures, settle, twoPlayDraft } from './helpers/transcriptionPanel.js';
import { fakeVideo } from './fixtures/fakeVideo.js';

const step = (/** @type {number} */ from, /** @type {number} */ to) => ({ from, to, hit: false });
const PLAYS = [
    { notation: '24/23 13/11', steps: [step(24, 23), step(13, 11)] },
    { notation: '8/5 6/5', steps: [step(8, 5), step(6, 5)] },
    { notation: '13/10 6/5', steps: [step(13, 10), step(6, 5)] }
];
const RANKED = [1, 0, 2].map((index, rank) => ({ index, move: PLAYS[index].notation, equity: 0.1 - rank / 10 }));
const ACTIONS = [
    { side: 0, kind: 'checker', dice: [3, 1] },
    { side: 1, kind: 'checker', dice: [5, 2] }
];
const CALIBRATION = { name: 'table', clicks: [], modelToImage: [], corners: [[0, 0]], player1: { at: [0, 0], ms: 0 } };

const draft = (/** @type {any} */ entry = null) => twoPlayDraft(ACTIONS, ACTIONS.length, 'C:/videos/match.mov', entry);

/** What the engine keeps of the play being typed: who picked it lives there, not in the panel. */
/** @type {{ entry: any, refuse: any, written: any[] }} */
const engine = { entry: null, refuse: null, written: [] };
async function apply(/** @type {any} */ _id, /** @type {any} */ g) {
    if (engine.refuse?.(g)) throw new Error('refused');
    const e = engine.entry;
    const write = () => {
        if (e?.selected) engine.written.push([e.notation, e.assist?.state ?? 'user']);
        engine.entry = null;
    };
    if (g.Kind === 'enter_die') {
        const dice = e && !e.dice[1] ? [e.dice[0], g.Die] : [g.Die, 0];
        engine.entry = { at: ACTIONS.length, replacing: false, side: 0, dice, selected: false, kind: 'checker' };
    } else if (g.Kind === 'select_candidate') {
        engine.entry = { ...e, selected: true, notation: PLAYS[g.Candidate].notation, assist: g.Assist?.state ? g.Assist : undefined };
    } else if (g.Kind === 'validate') {
        if (g.Confirmed && e) e.assist = undefined;
        write();
    } else if (['double', 'resign'].includes(g.Kind)) write();
    return { id: 1, annotated: draft(engine.entry) };
}

async function press(/** @type {string} */ key) {
    await fireEvent.keyDown(document.activeElement ?? document, { key, code: /\d/.test(key) ? `Digit${key}` : `Key${key.toUpperCase()}`, bubbles: true, cancelable: true });
    await settle();
}

/** The panel with the assistant on, the 2-1 roll typed at 65 s. @param {any} [calibration] */
async function rolled(calibration = CALIBRATION) {
    transcriptionStore.set({ id: 1, annotated: draft() });
    const view = render(TranscriptionPanel);
    await tick();
    fakeVideo.oncalibration?.(calibration);
    await settle();
    document.getElementById('transcriptionPanel')?.focus();
    await press('2');
    await press('1');
    return view;
}

/** `index` is the play's in PLAYS; the verdict names it by its steps. @param {any} verdict @param {any} [over] */
async function tell({ index, ...verdict }, over = {}) {
    verdict.steps = PLAYS[index]?.steps ?? null;
    assistant.made[0].onreading({ key: assistant.rolls.at(-1).key, reading: true, readToMs: 70000, verdict: { state: 'sure', ms: 0, answered: false, ...verdict }, ...over });
    await settle();
}

const since = (/** @type {number} */ n) =>
    gestures()
        .slice(n)
        .map((g) => [g.Kind, g.Candidate, g.Assist && (g.Assist.state || 'engine'), g.Confirmed && 'confirmed'].filter((v) => v !== undefined && v !== false).join(' '));
const status = () => document.querySelector('[data-testid="assist-status"]');

beforeEach(() => {
    vi.clearAllMocks();
    Object.assign(assistant, { made: [], rolls: [], cancels: 0, disposed: 0 });
    fakeVideo.reset();
    fakeVideo.now = 65000;
    /** @type {any} */ (fakeVideo).currentSrc = 'http://127.0.0.1/video';
    setAssistOn(true);
    databasePathStore.set('/tmp/test.db');
    activeTabStore.set('transcription');
    statusBarModeStore.set('TRANSCRIBE');
    /** @type {any} */ (TranscriptionCandidates).mockResolvedValue(candidatesAnswer(PLAYS, RANKED));
    Object.assign(engine, { entry: null, refuse: null, written: [] });
    /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(apply);
});

afterEach(() => {
    cleanup();
    clearTranscription();
    setAssistOn(false);
    statusBarModeStore.set('NORMAL');
    activeTabStore.set('position');
});

describe('the play read on the video', () => {
    test('the play is found by its steps, in whatever order the engine lists them', async () => {
        const others = [PLAYS[2], PLAYS[0], PLAYS[1]];
        /** @type {any} */ (TranscriptionCandidates).mockResolvedValue(
            candidatesAnswer(
                others,
                [0, 1, 2].map((index) => ({ index, move: others[index].notation, equity: 0.1 - index / 10 }))
            )
        );
        await rolled();
        await tell({ index: 1 });
        expect(gestures().at(-1)).toMatchObject({ Kind: 'select_candidate', Candidate: 2, Steps: PLAYS[1].steps, Assist: { state: 'sure' } });
    });

    test('a play the list does not have is not picked', async () => {
        await rolled();
        const n = gestures().length;
        await tell({ index: 1 }, { verdict: { steps: [step(6, 4)], state: 'sure', ms: 0, answered: false } });
        expect(since(n)).toEqual([]);
        expect(status()?.getAttribute('data-state')).not.toBe('sure');
    });

    test.each([
        ['the assistant turned on', null, async () => setAssistOn(true)],
        ['the board calibrated', { name: 'old', clicks: [], modelToImage: [] }, async () => fakeVideo.oncalibration?.(CALIBRATION)]
    ])('a roll typed before %s is read', async (_name, calibration, act) => {
        setAssistOn(calibration !== null);
        await rolled(calibration ?? CALIBRATION);
        expect(assistant.rolls).toHaveLength(0);
        await act();
        await settle();
        expect(assistant.rolls).toHaveLength(1);
        expect(assistant.rolls[0]).toMatchObject({ rollMs: 65000, position: { dice: [2, 1] } });
        await tell({ index: 2 });
        expect(status()?.getAttribute('data-state')).toBe('sure');
    });

    test('a sure play goes under the next roll, which writes it as a Proposition', async () => {
        await rolled();
        expect(assistant.rolls).toHaveLength(1);
        expect(assistant.rolls[0]).toMatchObject({ rollMs: 65000, position: { dice: [2, 1] } });
        const n = gestures().length;
        await tell({ index: 2 });
        expect(since(n)).toEqual(['select_candidate 2 sure']);
        expect(get(transcriptionKeyStore).selected).toBe(2);
        expect(status()?.getAttribute('data-state')).toBe('sure');
        await press('4');
        expect(since(n + 1)).toEqual(['validate', 'enter_die']);
        expect(engine.written).toEqual([['13/10 6/5', 'sure']]);
    });

    test('the first line read sure is the assistant’s too', async () => {
        await rolled();
        await tell({ index: 1 });
        await press('4');
        expect(engine.written).toEqual([['8/5 6/5', 'sure']]);
    });

    test('a double ends the turn as the next roll does', async () => {
        await rolled();
        await tell({ index: 2 });
        await press('d');
        expect(engine.written).toEqual([['13/10 6/5', 'sure']]);
    });

    test('Enter is the user’s own validation', async () => {
        await rolled();
        await tell({ index: 2 });
        await fireEvent.keyDown(/** @type {Element} */ (document.activeElement), { key: 'Enter', code: 'Enter', bubbles: true, cancelable: true });
        await settle();
        expect(engine.written).toEqual([['13/10 6/5', 'user']]);
    });

    test.each([
        ['the assistant turned off', async () => setAssistOn(false)],
        ['another calibration', async () => fakeVideo.oncalibration?.({ ...CALIBRATION, name: 'other' })]
    ])('%s after a sure play: it is still written as a Proposition', async (_name, act) => {
        await rolled();
        await tell({ index: 2 });
        await act();
        await settle();
        await press('4');
        expect(engine.written).toEqual([['13/10 6/5', 'sure']]);
    });

    test('behind the playback, the status says what the next roll will write', async () => {
        await rolled();
        await tell({ index: 2 });
        expect(status()?.textContent).toContain('○');
        await tell({ index: 2 }, { readToMs: -10000 });
        expect(status()?.getAttribute('data-state')).toBe('check');
        expect(status()?.textContent).not.toContain('○');
        await press('4');
        expect(engine.written).toEqual([['8/5 6/5', 'user']]);
    });

    test('a pick the engine refuses is neither shown nor written', async () => {
        await rolled();
        engine.refuse = (/** @type {any} */ g) => g.Assist;
        await tell({ index: 2 });
        expect(status()?.getAttribute('data-state')).not.toBe('sure');
        expect(get(transcriptionKeyStore).selected).toBe(0);
        await press('4');
        expect(engine.written).toEqual([['8/5 6/5', 'user']]);
    });

    test('a verdict that falls while a resignation is being typed is followed', async () => {
        await rolled();
        await tell({ index: 2 });
        await press('r');
        await tell({ index: 2, state: 'check', reason: 'close' });
        await press('1');
        expect(engine.written).toEqual([['8/5 6/5', 'user']]);
    });

    test('a resignation given up finds the line the engine holds', async () => {
        await rolled();
        await press('r');
        await tell({ index: 2 });
        await press('Escape');
        expect(get(transcriptionKeyStore).selected).toBe(2);
    });

    test.each([
        ['to check', { index: 2, state: 'check', reason: 'close' }, {}],
        ['no play', { index: -1, state: 'check', reason: 'noPlay' }, {}],
        ['sure, but read behind the playback', { index: 2 }, { readToMs: 55000 }],
        ['a problem', { index: 2 }, { problem: 'unreadable' }]
    ])('%s: the next roll takes the engine’s line, as without the assistant', async (_name, verdict, over) => {
        await rolled();
        const n = gestures().length;
        fakeVideo.now = 65000;
        await new Promise((r) => setTimeout(r, 300));
        await tell(verdict, over);
        await press('4');
        expect(since(n)).toEqual(['validate', 'enter_die']);
        expect(engine.written).toEqual([['8/5 6/5', 'user']]);
    });

    test('a play no longer sure goes back to the engine’s line', async () => {
        await rolled();
        await tell({ index: 2 });
        await tell({ index: 2, state: 'check', reason: 'unsettled' });
        expect(get(transcriptionKeyStore).selected).toBe(0);
        // No step for undo either way.
        expect(gestures().at(-1)).toMatchObject({ Kind: 'select_candidate', Assist: { state: '' } });
        await press('4');
        expect(engine.written).toEqual([['8/5 6/5', 'user']]);
    });

    test('the user’s choice of a line ends the reading, and a late answer changes nothing', async () => {
        await rolled();
        await tell({ index: 2 });
        const cancels = assistant.cancels;
        await press('k');
        expect(assistant.cancels).toBeGreaterThan(cancels);
        const { selected } = get(transcriptionKeyStore);
        const n = gestures().length;
        await tell({ index: 2 });
        expect(get(transcriptionKeyStore).selected).toBe(selected);
        await press('4');
        expect(since(n)).toEqual(['validate', 'enter_die']);
        expect(engine.written.at(-1)?.[1]).toBe('user');
    });

    test('a reading of another roll is dropped', async () => {
        await rolled();
        const n = gestures().length;
        await tell({ index: 2 }, { key: 'another roll' });
        expect(since(n)).toEqual([]);
        expect(status()).toBeNull();
    });

    test('a play to check is one click away', async () => {
        await rolled();
        await tell({ index: 2, state: 'check', reason: 'close' });
        const n = gestures().length;
        await fireEvent.click(/** @type {Element} */ (status()));
        await settle();
        await press('4');
        expect(since(n)).toEqual(['select_candidate 2', 'validate', 'enter_die']);
        expect(engine.written).toEqual([['13/10 6/5', 'user']]);
    });

    test('the play clicked is found in the list the steps on the board left', async () => {
        setAssistOn(false);
        await rolled();
        // Un plateau où 24/23 ne laisse qu'un des trois coups de la liste.
        const points = Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 }));
        for (const [at, checkers] of [
            [24, 1],
            [13, 2],
            [8, 1],
            [6, 2]
        ])
            points[at] = { checkers, color: 0 };
        const position = { board: { points, bearoff: [0, 0] }, player_on_roll: 0, dice: [2, 1] };
        quizPlayStore.set(/** @type {any} */ (freeStep(newBoardPlay(position, [], { rolled: [2, 1] }), 24, 23)));
        quizPlayStore.update((play) => /** @type {any} */ ({ ...play, free: false }));
        await settle();
        setAssistOn(true);
        await settle();
        await tell({ index: 1, state: 'check', reason: 'close' });
        let n = gestures().length;
        await fireEvent.click(/** @type {Element} */ (status()));
        await settle();
        expect(since(n)).toEqual([]);
        await tell({ index: 0, state: 'check', reason: 'close' });
        n = gestures().length;
        await fireEvent.click(/** @type {Element} */ (status()));
        await settle();
        expect(since(n)).toEqual(['select_candidate 0']);
    });

    test('a key that waited is timed when it was typed', async () => {
        await rolled();
        /** @type {(v: any) => void} */
        let release = () => {};
        /** @type {any} */ (TranscriptionCandidates).mockReturnValueOnce(new Promise((r) => (release = r)));
        await press('6');
        await press('5');
        fakeVideo.now = 71000;
        await press('4');
        fakeVideo.now = 78000;
        release(candidatesAnswer(PLAYS, RANKED));
        await settle();
        expect(gestures().at(-1)).toMatchObject({ Kind: 'enter_die', Die: 4, TickMS: 71000 });
    });

    test('a roll the engine gives back is read from its own instant, unless its play is picked', async () => {
        await rolled();
        const back = async (/** @type {any} */ over) => {
            const entry = { at: ACTIONS.length, replacing: false, side: 0, dice: [2, 1], selected: true, kind: 'checker', notation: PLAYS[0].notation, roll_tick_ms: 61000, ...over };
            /** @type {any} */ (ApplyTranscriptionGesture).mockResolvedValueOnce({ id: 1, annotated: draft(entry), can_undo: true, can_redo: true });
            setTranscription(/** @type {any} */ ({ ...get(transcriptionStore), can_undo: true }));
            transcriptionHistoryActionStore.set('undo');
            await settle(20);
        };
        await back({});
        expect(assistant.rolls).toHaveLength(2);
        expect(assistant.rolls[1]).toMatchObject({ rollMs: 61000 });
        await back({ assist: { state: 'sure', play_only: true } });
        expect(assistant.rolls).toHaveLength(2);
    });

    test('a calibration from before the nine clicks asks for them and reads nothing', async () => {
        await rolled({ name: 'old', clicks: [], modelToImage: [] });
        expect(assistant.made).toHaveLength(0);
        expect(status()?.getAttribute('data-state')).toBe('calibrate');
    });

    test('off, nothing is read; turned off, the reading is dropped', async () => {
        await rolled();
        await tell({ index: 2 });
        setAssistOn(false);
        await settle();
        expect(assistant.disposed).toBe(1);
        expect(status()).toBeNull();
        cleanup();
        Object.assign(assistant, { made: [], rolls: [] });
        await rolled();
        expect(assistant.made).toHaveLength(0);
    });
});
