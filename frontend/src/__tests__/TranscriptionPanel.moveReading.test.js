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
import { transcriptionStore, transcriptionKeyStore, clearTranscription, setAssistOn } from '../stores/transcriptionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { candidatesAnswer } from './helpers/transcriptionCandidates.js';
import { gestures, settle, twoPlayDraft } from './helpers/transcriptionPanel.js';
import { fakeVideo } from './fixtures/fakeVideo.js';

const PLAYS = [{ notation: '24/23 13/11' }, { notation: '8/5 6/5' }, { notation: '13/10 6/5' }];
const RANKED = [1, 0, 2].map((index, rank) => ({ index, move: PLAYS[index].notation, equity: 0.1 - rank / 10 }));
const ACTIONS = [
    { side: 0, kind: 'checker', dice: [3, 1] },
    { side: 1, kind: 'checker', dice: [5, 2] }
];
const CALIBRATION = { name: 'table', clicks: [], modelToImage: [], corners: [[0, 0]], player1: { at: [0, 0], ms: 0 } };

const draft = (/** @type {any} */ entry = null) => twoPlayDraft(ACTIONS, ACTIONS.length, 'C:/videos/match.mov', entry);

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

/** @param {any} verdict @param {any} [over] */
async function tell(verdict, over = {}) {
    assistant.made[0].onreading({ key: assistant.rolls.at(-1).key, reading: true, readToMs: 70000, verdict: { state: 'sure', ms: 0, answered: false, ...verdict }, ...over });
    await settle();
}

const since = (/** @type {number} */ n) =>
    gestures()
        .slice(n)
        .map((g) => [g.Kind, g.Candidate, g.Assist?.state].filter((v) => v !== undefined).join(' '));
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
    /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(async () => ({ id: 1, annotated: draft() }));
});

afterEach(() => {
    cleanup();
    clearTranscription();
    setAssistOn(false);
    statusBarModeStore.set('NORMAL');
    activeTabStore.set('position');
});

describe('the play read on the video', () => {
    test('a sure play goes under the next roll, which writes it as a Proposition', async () => {
        await rolled();
        expect(assistant.rolls).toHaveLength(1);
        expect(assistant.rolls[0]).toMatchObject({ rollMs: 65000, position: { dice: [2, 1] } });
        let n = gestures().length;
        await tell({ index: 2 });
        expect(since(n)).toEqual(['select_candidate 2']);
        expect(get(transcriptionKeyStore).selected).toBe(2);
        expect(status()?.getAttribute('data-state')).toBe('sure');
        n = gestures().length;
        await press('4');
        expect(since(n)).toEqual(['validate sure', 'enter_die']);
        expect(gestures().at(-2).Assist).toEqual({ state: 'sure' });
    });

    test('a double ends the turn as the next roll does', async () => {
        await rolled();
        await tell({ index: 2 });
        const n = gestures().length;
        await press('d');
        expect(since(n)).toEqual(['validate sure', 'double']);
    });

    test('Enter is the user’s own validation', async () => {
        await rolled();
        await tell({ index: 2 });
        const n = gestures().length;
        await fireEvent.keyDown(/** @type {Element} */ (document.activeElement), { key: 'Enter', code: 'Enter', bubbles: true, cancelable: true });
        await settle();
        expect(since(n)).toEqual(['validate']);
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
    });

    test('a play no longer sure goes back to the engine’s line', async () => {
        await rolled();
        await tell({ index: 2 });
        await tell({ index: 2, state: 'check', reason: 'unsettled' });
        expect(get(transcriptionKeyStore).selected).toBe(0);
        const n = gestures().length;
        await press('4');
        expect(since(n)).toEqual(['validate', 'enter_die']);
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
