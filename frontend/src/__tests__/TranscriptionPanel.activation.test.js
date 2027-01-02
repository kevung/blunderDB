/**
 * TranscriptionPanel.activation.test.js — l'assistant allumé en cours de transcription (ADR-0126) : la
 * vidéo est lue une fois, ses Propositions viennent de ce qui reste du match ; une correction recale,
 * retirer arrête, éteindre ou fermer le brouillon arrête tout. Ce que le moteur répond vient de Go.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';
import { assistAvancementStore } from '../services/assistAvancement.js';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    TranscriptionCandidates: vi.fn().mockResolvedValue({}),
    ListTranscriptions: vi.fn().mockResolvedValue([]),
    ApplyTranscriptionGesture: vi.fn(),
    ReadTranscribedPlay: vi.fn(),
    TranscriptionEvents: vi.fn()
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({
    LegalMoves: vi.fn().mockResolvedValue([]),
    PickTranscriptionVideo: vi.fn(),
    StartTranscriptionAssist: vi.fn().mockResolvedValue(undefined),
    CancelTranscriptionAssist: vi.fn().mockResolvedValue(undefined)
}));
/** @type {Map<string, Set<Function>>} */
const listeners = vi.hoisted(() => new Map());
vi.mock('../../wailsjs/runtime/runtime.js', async (original) => ({
    .../** @type {any} */ (await original()),
    EventsOn: (/** @type {string} */ name, /** @type {Function} */ cb) => {
        if (!listeners.has(name)) listeners.set(name, new Set());
        listeners.get(name)?.add(cb);
        return () => listeners.get(name)?.delete(cb);
    }
}));
vi.mock('../components/VideoPane.svelte', async () => await import('./fixtures/FakeVideoPane.svelte'));
vi.mock('../services/moveAssistant.js', () => ({ createMoveAssistant: () => ({ start() {}, cancel() {}, dispose() {} }) }));
const passes = vi.hoisted(() => ({ runs: /** @type {any[]} */ ([]) }));
vi.mock('../services/assistTrace.js', () => ({
    CalibrationColorError: class CalibrationColorError extends Error {},
    IntervalOutsideVideoError: class IntervalOutsideVideoError extends Error {},
    computeTrace: (/** @type {any} */ options) =>
        new Promise((resolve, reject) => {
            passes.runs.push({ options, resolve, reject });
        })
}));

import { ApplyTranscriptionGesture, TranscriptionCandidates } from '../../wailsjs/go/database/Database.js';
import { StartTranscriptionAssist, CancelTranscriptionAssist } from '../../wailsjs/go/gui/App.js';
import TranscriptionPanel from '../components/TranscriptionPanel.svelte';
import {
    transcriptionStore,
    setAssistAvailable,
    transcriptionDecodingStore,
    transcriptionAssistProgressStore,
    transcriptionAssistRestStore,
    transcriptionHistoryActionStore,
    transcriptionAssistStore,
    transcriptionSuiteStore,
    clearTranscription,
    setAssistOn
} from '../stores/transcriptionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { press, settle, twoPlayDraft } from './helpers/transcriptionPanel.js';
import { recalculations, recordedEngine, said } from './helpers/assistGestures.js';
import { QUIET_MS } from '../services/assistDecoding.js';
import { fakeVideo } from './fixtures/fakeVideo.js';
import { CalibrationColorError } from '../services/assistTrace.js';
import { BlackFrameError } from '../vision/frameCapture.js';

const SOURCE = 'C:/videos/match.mov';
const CANDIDATES = Array.from({ length: 6 }, (_, index) => ({ index, notation: `play ${index}`, steps: [] }));
const CALIBRATION = { name: 'table', clicks: [], modelToImage: [], corners: [[0, 0]], player1: { at: [0, 0], ms: 0 } };
const typed = (/** @type {number} */ n) => Array.from({ length: n }, (_, i) => ({ side: i % 2, kind: 'checker', dice: [3, 1], roll_tick_ms: 1000 * (i + 1) }));
const draft = (/** @type {any[]} */ actions) => ({ id: 1, revision: actions.length, annotated: twoPlayDraft(actions, actions.length, SOURCE, null) });

async function opened(/** @type {any[]} */ actions) {
    transcriptionStore.set(draft(actions));
    const view = render(TranscriptionPanel);
    await tick();
    fakeVideo.oncalibration?.(CALIBRATION);
    await settle();
    return view;
}

beforeEach(() => {
    vi.clearAllMocks();
    listeners.clear();
    passes.runs.length = 0;
    fakeVideo.reset();
    /** @type {any} */ (fakeVideo).currentSrc = 'http://127.0.0.1/video';
    setAssistAvailable(true);
    setAssistOn(true);
    databasePathStore.set('/tmp/test.db');
    activeTabStore.set('transcription');
    statusBarModeStore.set('TRANSCRIBE');
    /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(async () => get(transcriptionStore));
});

afterEach(() => {
    cleanup();
    clearTranscription();
    transcriptionAssistRestStore.set(null);
    setAssistOn(false);
    statusBarModeStore.set('NORMAL');
    activeTabStore.set('position');
});

describe('the assistant turned on in the middle of a transcription', () => {
    test('reads the video of the draft once, shows where it is, and proposes the rest from the last action', async () => {
        await opened(typed(3));
        expect(passes.runs).toHaveLength(1);
        const { options } = passes.runs[0];
        expect(options.src).toBe('http://127.0.0.1/video');
        expect(options.calibration).toEqual(CALIBRATION);
        options.onprogress({ stage: 'dice', done: 25, total: 100 });
        await settle();
        // The dice step, second of four; the global bar weighs the steps by their usual length.
        expect(document.querySelector('[data-testid="assist-progress"]')?.textContent).toMatch(/2\/4 · 22 %/);
        options.onprogress({ stage: 'rests', done: 1, total: 4 });
        await settle();
        expect(document.querySelector('[data-testid="assist-progress"]')?.getAttribute('data-state')).toBe('rests');

        passes.runs[0].resolve({ trace: { v: 1 }, timings: { diceMs: 1, eventsMs: 1, restsMs: 1 } });
        await settle();
        expect(StartTranscriptionAssist).toHaveBeenCalledTimes(1);
        expect(JSON.parse(vi.mocked(StartTranscriptionAssist).mock.calls[0][1]).at).toBe(3);
        expect(get(transcriptionDecodingStore)).toMatchObject({ id: 1, at: 3 });
    });

    test('turned off while it reads, it stops the passes; with the trace read, turned on again it does not read again', async () => {
        await opened(typed(3));
        expect(passes.runs[0].options.signal.aborted).toBe(false);
        setAssistOn(false);
        await settle();
        expect(passes.runs[0].options.signal.aborted).toBe(true);
        expect(get(transcriptionAssistProgressStore)).toBeNull();
        setAssistOn(true);
        await settle();
        expect(passes.runs).toHaveLength(2);
        passes.runs[1].resolve({ trace: { v: 1 }, timings: {} });
        await settle();
        setAssistOn(false);
        await settle();
        expect(CancelTranscriptionAssist).toHaveBeenCalled();
        setAssistOn(true);
        await settle();
        expect(passes.runs).toHaveLength(2);
        expect(StartTranscriptionAssist).toHaveBeenCalledTimes(2);
    });

    test('paused, it stops the passes and keeps where it stood; played again, it reads on, and stopped it is off', async () => {
        await opened(typed(3));
        passes.runs[0].options.onprogress({ stage: 'dice', part: 'read', done: 50, total: 100, durationMs: 60_000 });
        await settle();
        const button = (/** @type {string} */ id) => /** @type {HTMLElement | null} */ (document.querySelector(`[data-testid="${id}"]`));
        button('assist-pause')?.click();
        await settle();
        expect(passes.runs[0].options.signal.aborted).toBe(true);
        expect(button('assist-progress')?.getAttribute('data-paused')).toBe('true');
        expect(get(transcriptionAssistStore)).toBe(true);
        button('assist-play')?.click();
        await settle();
        expect(passes.runs).toHaveLength(2);
        expect(button('assist-progress')?.getAttribute('data-paused')).toBeNull();
        button('assist-stop')?.click();
        await settle();
        expect(passes.runs[1].options.signal.aborted).toBe(true);
        expect(get(transcriptionAssistStore)).toBe(false);
        expect(button('assist-progress')).toBeNull();
    });

    test('leaving the panel keeps reading the video in the background; closing the draft stops it', async () => {
        const view = await opened(typed(3));
        const { signal } = passes.runs[0].options;
        view.unmount();
        await settle();
        expect(signal.aborted).toBe(false);
        render(TranscriptionPanel);
        await settle();
        expect(passes.runs).toHaveLength(1);
        clearTranscription();
        await settle();
        expect(signal.aborted).toBe(true);
    });

    test('the reading ended in another tab waits for the panel, with no time left to tell, and is decoded on return', async () => {
        const view = await opened(typed(3));
        view.unmount();
        await settle();
        passes.runs[0].resolve({ trace: { v: 1 }, timings: {} });
        await settle();
        expect(get(transcriptionAssistProgressStore)?.stage).toBe('read');
        expect(get(assistAvancementStore)?.remainingMs).toBeNull();
        expect(StartTranscriptionAssist).not.toHaveBeenCalled();
        render(TranscriptionPanel);
        await tick();
        fakeVideo.oncalibration?.(CALIBRATION);
        await settle();
        expect(StartTranscriptionAssist).toHaveBeenCalledTimes(1);
    });

    test('at rest on a draft decoded to its end, the assistant stays on for the next draft', async () => {
        transcriptionAssistRestStore.set(99);
        await opened(typed(3));
        expect(passes.runs).toHaveLength(1);
        expect(document.querySelector('[data-testid="transcription-assist-toggle"]')?.getAttribute('aria-pressed')).toBe('true');
    });

    test('at rest on this draft, it reads nothing until turned on again', async () => {
        transcriptionAssistRestStore.set(1);
        await opened(typed(3));
        expect(passes.runs).toHaveLength(0);
        expect(get(transcriptionAssistStore)).toBe(true);
        /** @type {HTMLElement} */ (document.querySelector('[data-testid="transcription-assist-toggle"]')).click();
        await settle();
        expect(get(transcriptionAssistRestStore)).toBeNull();
        expect(passes.runs).toHaveLength(1);
    });

    test('unmounted, the panel stops the decoding', async () => {
        const view = await opened(typed(3));
        passes.runs[0].resolve({ trace: { v: 1 }, timings: {} });
        await settle();
        view.unmount();
        await settle();
        expect(CancelTranscriptionAssist).toHaveBeenCalled();
    });

    test('a change of library stops the decoding under way', async () => {
        await opened(typed(3));
        passes.runs[0].resolve({ trace: { v: 1 }, timings: {} });
        await settle();
        expect(StartTranscriptionAssist).toHaveBeenCalledTimes(1);
        expect(CancelTranscriptionAssist).not.toHaveBeenCalled();
        // What the library switch does to the request of the draft that was open.
        transcriptionDecodingStore.set(null);
        await settle();
        expect(CancelTranscriptionAssist).toHaveBeenCalled();
    });

    test('a calibration click on no checker says so, and a click on it calibrates again', async () => {
        await opened(typed(3));
        passes.runs[0].reject(new CalibrationColorError());
        await settle();
        const progress = document.querySelector('[data-testid="assist-progress"]');
        expect(progress?.getAttribute('data-state')).toBe('color');
        expect(progress?.tagName).toBe('BUTTON');
    });

    test.each([
        ['a video that can no longer be read', 'video', () => new BlackFrameError(500, 'unpainted')],
        ['anything else that stops the reading', 'failed', () => new Error('worker')]
    ])('%s says so, and the video is read again on request', async (_, state, error) => {
        await opened(typed(3));
        vi.spyOn(console, 'error').mockImplementation(() => {});
        passes.runs[0].reject(error());
        await settle();
        expect(document.querySelector('[data-testid="assist-progress"]')?.getAttribute('data-state')).toBe(state);
        /** @type {HTMLElement} */ (document.querySelector('[data-testid="assist-resume"]')).click();
        await settle();
        expect(passes.runs).toHaveLength(2);
        expect(document.querySelector('[data-testid="assist-progress"]')?.getAttribute('data-state')).toBe('prepare');
        passes.runs[1].resolve({ trace: { v: 1 }, timings: {} });
        await settle();
        expect(StartTranscriptionAssist).toHaveBeenCalledTimes(1);
    });

    test('a video the player is repairing names that, and its reading waits for the copy', async () => {
        await opened(typed(3));
        vi.spyOn(console, 'error').mockImplementation(() => {});
        fakeVideo.muxProblem = 'muxRepairing';
        passes.runs[0].reject(new BlackFrameError(500, 'unpainted'));
        await settle();
        expect(document.querySelector('[data-testid="assist-progress"]')?.getAttribute('data-state')).toBe('muxRepairing');
        expect(document.querySelector('[data-testid="assist-resume"]')).toBeNull();
    });

    test('a badly multiplexed video left unrepaired says so, and can be read again on request', async () => {
        await opened(typed(3));
        vi.spyOn(console, 'error').mockImplementation(() => {});
        fakeVideo.muxProblem = 'mux';
        passes.runs[0].reject(new BlackFrameError(500, 'unpainted'));
        await settle();
        expect(document.querySelector('[data-testid="assist-progress"]')?.getAttribute('data-state')).toBe('mux');
        expect(document.querySelector('[data-testid="assist-resume"]')).not.toBeNull();
    });

    test('a roll with no mark on the video: the user is told what to do', async () => {
        await opened(typed(3));
        passes.runs[0].resolve({ trace: { v: 1 }, timings: {} });
        await settle();
        const tag = vi.mocked(StartTranscriptionAssist).mock.calls[0][2];
        for (const cb of listeners.get('transcription-assist:error') ?? []) cb({ tag, message: 'transcription: the roll before this slot has no place in the video' });
        await settle();
        const progress = document.querySelector('[data-testid="assist-progress"]');
        expect(progress?.getAttribute('data-state')).toBe('noRepere');
        expect(progress?.getAttribute('title')).toBeTruthy();
    });
});

/** The answer of the decoder, to the decoding last asked. */
async function answered(/** @type {string} */ what, /** @type {any} */ payload) {
    const tag = vi.mocked(StartTranscriptionAssist).mock.calls.at(-1)?.[2];
    for (const cb of listeners.get(`transcription-assist:${what}`) ?? []) cb({ tag, ...payload });
    await settle(30);
}
const batch = (/** @type {any} */ b) => answered('batch', { actions: [], done: false, ...b });
/** The slots decodings were asked from. */
const asked = () => vi.mocked(StartTranscriptionAssist).mock.calls.map(([, body]) => JSON.parse(body).at);
const cell = (/** @type {number} */ i) => /** @type {Element} */ (document.querySelector(`#transcriptionPanel .cell[data-index="${i}"]`));
const click = async (/** @type {Element | null} */ el) => (await fireEvent.click(/** @type {Element} */ (el)), await settle(30));
const button = (/** @type {string} */ id) => document.querySelector(`[data-testid="${id}"]`);
const key = async (/** @type {string} */ code) => (await press(code, document.getElementById('transcriptionPanel')), await settle(30));
const history = async (/** @type {'undo' | 'redo'} */ what) => (transcriptionHistoryActionStore.set(what), await settle(30));
const stale = () => [...document.querySelectorAll('#transcriptionPanel .cell[data-stale]')].map((c) => Number(c.getAttribute('data-index')));
const quiet = async () => (await new Promise((resolve) => setTimeout(resolve, QUIET_MS + 300)), await settle(30));

/** The panel over a story of the recorded engine, its video read, once `before` is done. @param {any[]} story */
async function over(story, before = async () => {}) {
    const engine = recordedEngine(story, SOURCE);
    vi.mocked(ApplyTranscriptionGesture).mockImplementation(async (_id, gesture) => /** @type {any} */ (engine.apply(gesture)));
    /** @type {any} */ (TranscriptionCandidates).mockImplementation(async () => ({ unranked: true, candidates: engine.now().candidates ?? CANDIDATES }));
    transcriptionStore.set(/** @type {any} */ (engine.state()));
    const view = render(TranscriptionPanel);
    await tick();
    fakeVideo.oncalibration?.(CALIBRATION);
    await settle();
    await before();
    passes.runs[0].resolve({ trace: { v: 1 }, timings: {} });
    await settle(30);
    return { engine, view };
}

/** The same, everything decoded: the document holds two rolls typed and six proposed. @param {string} name */
async function decoded(name) {
    const opened = await over(said[name]);
    expect(asked()).toEqual([2]);
    const tail = said[name][0].actions.slice(2);
    await batch({ at: 2, actions: tail });
    await batch({ at: 8, done: true });
    expect(get(transcriptionDecodingStore)?.decoded).toBe(false);
    expect(stale()).toEqual([]);
    return opened;
}

describe('a correction, against the engine and the decoder of Go', () => {
    /**
     * Plays the user and the decoder over a recorded exchange.
     *
     * @param {string} name @param {string[]} [off] the gestures made with the assistant off
     */
    async function replay(name, off = []) {
        const story = recalculations[name];
        const { engine } = await over(story);
        /** @type {number[]} */
        const slots = [];
        /** @type {any[]} */
        let late = [];
        for (const step of story.slice(1)) {
            if (step.at !== undefined) {
                slots.push(step.at);
                if (!get(transcriptionAssistStore)) setAssistOn(true);
                await vi.waitFor(() => expect(asked(), 'the slots decoded from').toEqual(slots), { timeout: QUIET_MS + 1000 });
                expect(get(transcriptionAssistRestStore), 'a correction wakes it from its rest').toBeNull();
                late = step.late ?? [];
                for (const b of step.batches ?? []) await batch(b);
                // Stopped at a roll of the user, the old Propositions after it wait, greyed, for the request after it.
                const until = step.batches?.at(-1).until;
                if (step.batches && until == null) expect(stale()).toEqual([]);
                else if (step.batches) expect(stale().length && stale().every((i) => i > until)).toBeTruthy();
                expect(get(transcriptionAssistProgressStore)?.problem).toBeUndefined();
                continue;
            }
            if (step.comes) {
                const held = engine.now();
                await batch(late[0]);
                expect(engine.now(), 'the lot waits').toBe(held);
                continue;
            }
            // The panel holds the first play listed without a click.
            if (engine.now() === step) continue;
            const g = step.gesture;
            if (off.includes(g.Kind)) {
                setAssistOn(false);
                await settle();
            }
            fakeVideo.now = g.TickMS ?? null;
            if (g.Kind === 'cursor_to') await click(cell(g.At));
            else if (g.Kind === 'select_candidate') await click(document.querySelectorAll('.plain-candidate')[g.Candidate ?? 0]);
            else if (g.Kind === 'double_take_before') {
                await fireEvent.contextMenu(cell(g.At));
                await click([...document.querySelectorAll('.context-menu button')].find((b) => /Double, (take|prise)/.test(b.textContent ?? '')) ?? null);
            } else if (g.Kind === 'undo' || g.Kind === 'redo') await history(g.Kind);
            else if (g.Kind === 'enter_die') await key(`Digit${g.Die}`);
            else await key(/** @type {Record<string, string>} */ ({ insert_before: 'KeyI', double: 'KeyD', take: 'KeyT', pass: 'KeyP', validate: 'Enter' })[g.Kind]);
            if (g.Kind === 'double' && get(transcriptionAssistStore)) {
                expect(asked(), 'nothing is asked before the answer').toEqual(slots);
                expect(get(transcriptionAssistProgressStore)).toMatchObject({ stage: 'decoding', phase: 'unanswered' });
            }
        }
        expect(engine.left()).toBe(0);
        expect(asked()).toEqual(slots);
        expect(get(transcriptionStore)?.annotated?.document?.actions).toEqual(story.at(-1).actions);
        expect(get(transcriptionDecodingStore)?.decoded).toBe(false);
        // Decoded to the end, the assistant says so and rests on this draft; the switch of the machine stays on.
        expect(get(transcriptionAssistProgressStore)?.stage).toBe('done');
        expect(get(transcriptionAssistRestStore)).toBe(1);
        expect(get(transcriptionAssistStore)).toBe(true);
        expect(passes.runs).toHaveLength(1);
    }

    test.each([
        ['a roll the video misread, retyped in place', 'misread'],
        ['a roll the video missed, inserted', 'missed']
    ])('%s: the rest is decoded again right after it, and the match is given back', (_, name) => replay(name));

    test.each([
        ['inserted, taken', 'insertedTake'],
        ['inserted with its take by one entry of the menu', 'insertedTogether'],
        ['inserted, then a play corrected before it', 'insertedThenCorrected'],
        ['inserted, passed', 'insertedPass'],
        ['on a Proposition', 'onAProposition'],
        ['at the end', 'atTheEnd'],
        ['undone', 'undone'],
        ['its answer undone and redone', 'answerUndone']
    ])('a double, %s: decoded after its answer, never before', (_, name) => replay(name));

    test.each([
        ['both typed with the assistant off', ['double', 'take']],
        ['the answer alone', ['take']]
    ])('a double, %s: turned on again, it goes on after the answer', (_, off) => replay('insertedTake', off));

    test('turned on again on a double nobody answered, it says so, asks nothing, and goes on once answered', async () => {
        const story = recalculations.insertedTake;
        const { engine } = await over(story);
        for (const b of story[1].batches) await batch(b);
        await click(cell(4));
        await key('KeyI');
        fakeVideo.now = 48000;
        await key('KeyD');
        setAssistOn(false);
        await settle();
        setAssistOn(true);
        await settle(30);
        expect(asked()).toEqual([2]);
        expect(button('assist-progress')?.textContent?.trim()).toBeTruthy();
        expect(get(transcriptionAssistProgressStore)).toMatchObject({ stage: 'decoding', phase: 'unanswered' });
        expect(engine.now().actions[4].kind).toBe('double');
        fakeVideo.now = 49000;
        await key('KeyT');
        expect(asked()).toEqual([2, 6]);
    });

    test('a proposed roll typed again as it was, while a lot that would take it away comes: it is kept', () => replay('retyped'));
});

describe('a change of the document once everything is proposed', () => {
    test('another play with the same dice decodes the rest again after it, greyed until its first lot', async () => {
        await decoded('otherPlay');
        await click(cell(3));
        await fireEvent.dblClick(document.querySelectorAll('.plain-candidate')[4]);
        await settle(30);
        expect(asked()).toEqual([2, 4]);
        expect(stale()).toEqual([4, 5, 6, 7]);
    });

    test('an action of the user removed stops, also once undone', async () => {
        await decoded('deleteUser');
        await click(cell(1));
        await key('KeyX');
        expect(get(transcriptionDecodingStore)?.stopped).toBe(true);
        await history('undo');
        await quiet();
        expect(asked()).toEqual([2]);
    });

    test('accepted decisions deleted one by one leave the Propositions behind them, and nothing is decoded again', async () => {
        const { engine } = await decoded('deleteAccepted');
        await click(cell(7));
        await click(button('assist-accept-upto'));
        await click(cell(4));
        await key('KeyX');
        await quiet();
        expect(engine.now().actions).toHaveLength(7);
        await key('KeyX');
        await quiet();
        expect(asked()).toEqual([2]);
        expect(engine.now().actions).toHaveLength(6);
        const left = () => [...document.querySelectorAll('#transcriptionPanel .cell[data-assist]')].length;
        expect(left()).toBe(3);
        await history('undo');
        await quiet();
        expect(engine.left()).toBe(0);
        expect(asked()).toEqual([2]);
        expect(left()).toBe(3);
    }, 15000); // three quiet delays of the decoder outlast the default timeout

    test('a Repère moved decodes again after it', async () => {
        await decoded('userTime');
        await click(cell(1));
        fakeVideo.now = said.userTime[2].gesture.RollTickMS;
        await fireEvent.keyDown(/** @type {Element} */ (document.getElementById('transcriptionPanel')), { code: 'KeyV', key: 'V', shiftKey: true });
        await settle(30);
        expect(asked()).toEqual([2, 2]);
    });

    test('a Proposition confirmed, undone and redone, neither stops nor starts anything', async () => {
        const { engine } = await decoded('confirm');
        const request = get(transcriptionDecodingStore);
        await click(cell(3));
        await key('Enter');
        await history('undo');
        await history('redo');
        await quiet();
        expect(engine.left()).toBe(0);
        expect(asked()).toEqual([2]);
        expect(get(transcriptionDecodingStore)).toBe(request);
        expect(stale()).toEqual([]);
    });

    test('Propositions taken back stop everything; turned off and on, it proposes again without reading the video', async () => {
        await decoded('withdrawAll');
        await click(button('assist-withdraw-all'));
        await quiet();
        expect(get(transcriptionDecodingStore)?.stopped).toBe(true);
        expect(asked()).toEqual([2]);
        setAssistOn(false);
        await settle();
        setAssistOn(true);
        await settle(30);
        expect(asked()).toEqual([2, 2]);
        expect(passes.runs).toHaveLength(1);
    });

    test('a Proposition deleted stops, also undone and redone', async () => {
        await decoded('deleteProposed');
        await click(cell(3));
        await key('KeyX');
        expect(get(transcriptionDecodingStore)?.stopped).toBe(true);
        await history('undo');
        await history('redo');
        await quiet();
        expect(asked()).toEqual([2]);
    });

    test('accept up to here stops before the first one not sure, and goes there', async () => {
        const { engine } = await decoded('accepts');
        await click(cell(7));
        await click(button('assist-accept-upto'));
        expect(engine.left()).toBe(0);
        expect(engine.now().cursor).toBe(5);
        expect(cell(5).getAttribute('data-assist')).toBe('check');
        expect(asked()).toEqual([2]);
    });

    test('what is checked comes before what follows it: the sure ones after a doubtful one are not settled', async () => {
        await decoded('otherPlay');
        expect(cell(4).getAttribute('data-follows')).toBeNull();
        expect(cell(6).getAttribute('data-follows')).toBe('true');
    });
});

describe('a recalculation under way', () => {
    const correct = async (/** @type {number} */ at) => {
        await click(cell(at));
        await fireEvent.dblClick(document.querySelectorAll('.plain-candidate')[4]);
        await settle(30);
    };

    test('corrected with the assistant off, before Propositions and a roll typed after them: on, it starts from there', async () => {
        setAssistOn(false);
        await over(said.closedCorrected, async () => {
            await correct(1);
            setAssistOn(true);
            await settle(30);
        });
        expect(asked()).toEqual([2]);
    });

    test('two corrections close together, the second one earlier: decoded from the second', async () => {
        const { engine } = await decoded('corrections');
        await correct(3);
        await correct(1);
        expect(engine.left()).toBe(0);
        expect(asked()).toEqual([2, 4, 2]);
        expect(stale()).toEqual([2, 4, 5, 6, 7]);
    });

    test('a roll being retyped holds the lot that would take it away, and is kept', async () => {
        const { engine } = await over(said.otherRoll);
        await click(cell(3));
        await key('Digit5');
        await batch({ at: 2, actions: said.otherRoll[0].actions.slice(2, 4) });
        expect(engine.now().entry.dice).toEqual([5, 0]);
        await key('Digit2');
        await click(document.querySelectorAll('.plain-candidate')[1]);
        await key('Enter');
        expect(engine.left()).toBe(0);
        // The lot was for the draft before it: the decoding starts over, the correction in it.
        await quiet();
        expect(asked()).toEqual([2, 2]);
        expect(engine.now().actions[3]).toMatchObject({ dice: [5, 2] });
    });

    test('the double and the take the user typed stay when the lots come', async () => {
        const { engine } = await decoded('doubled');
        fakeVideo.now = 85000;
        await key('KeyD');
        fakeVideo.now = 86000;
        await key('KeyT');
        await correct(1);
        expect(asked().at(-1)).toBe(2);
        await batch({ at: 2, actions: said.doubled[6].gesture.Actions });
        await batch({ at: 4, actions: said.doubled[7].gesture.Actions });
        expect(engine.left()).toBe(0);
        expect(
            engine
                .now()
                .actions.slice(8)
                .map((/** @type {any} */ a) => [a.kind, a.assist])
        ).toEqual([
            ['double', undefined],
            ['take', undefined]
        ]);
        expect(get(transcriptionDecodingStore)?.stopped).toBeFalsy();
    });

    /** The user's play corrected and the first of the two lots not there yet: `lot` is the engine's own. */
    async function corrected(story = 'recalculation') {
        const opened = await decoded(story);
        await click(cell(1));
        await fireEvent.dblClick(document.querySelectorAll('.plain-candidate')[4]);
        await settle(30);
        expect(asked()).toEqual([2, 2]);
        const lot = { at: 2, actions: said[story][4].gesture.Actions };
        return { ...opened, lot };
    }

    test('a lot shorter than the old suite, with the same start, neither stops it nor starts it over', async () => {
        const { lot, engine } = await corrected();
        expect(stale()).toEqual([2, 3, 4, 5, 6, 7]);
        await batch(lot);
        expect(engine.now().actions).toHaveLength(4);
        expect(stale()).toEqual([]);
        expect(get(transcriptionDecodingStore)?.stopped).toBeFalsy();
        await quiet();
        expect(asked()).toEqual([2, 2]);
    });

    test('its lot undone, it stops and what comes back is greyed; undone further, the document is whole again', async () => {
        const { lot } = await corrected();
        await batch(lot);
        await history('undo');
        expect(get(transcriptionDecodingStore)?.stopped).toBe(true);
        expect(stale()).toEqual([2, 3, 4, 5, 6, 7]);
        await history('undo');
        expect(stale()).toEqual([]);
        await quiet();
        expect(asked()).toEqual([2, 2]);
    });

    test('nothing greyed is accepted in bulk', async () => {
        await corrected();
        vi.mocked(ApplyTranscriptionGesture).mockClear();
        await click(button('assist-accept-upto'));
        expect(vi.mocked(ApplyTranscriptionGesture).mock.calls.map(([, g]) => g.Kind)).not.toContain('assist_accept');
    });

    test('accepted in bulk while a lot lands: what is no longer sure in it is left', async () => {
        const { lot, engine } = await corrected('unsureLot');
        /** @type {(v?: any) => void} */
        let land = () => {};
        const landing = new Promise((resolve) => (land = resolve));
        vi.mocked(ApplyTranscriptionGesture).mockImplementationOnce(async (_id, gesture) => (await landing, /** @type {any} */ (engine.apply(gesture))));
        await batch(lot);
        await click(button('assist-accept-upto'));
        land();
        await settle(40);
        expect(engine.left()).toBe(0);
        expect(vi.mocked(ApplyTranscriptionGesture).mock.calls.map(([, g]) => g.Kind)).not.toContain('assist_accept');
    });

    test('turned off and on, it goes on from the hole and reads nothing again', async () => {
        const { lot } = await corrected();
        await batch(lot);
        setAssistOn(false);
        await settle();
        expect(CancelTranscriptionAssist).toHaveBeenCalled();
        await batch({ at: 4, actions: [] });
        setAssistOn(true);
        await settle(30);
        expect(asked()).toEqual([2, 2, 2]);
        expect(passes.runs).toHaveLength(1);
    });

    test('unticked in the settings, it stops as when turned off and loses nothing; ticked again, it goes on', async () => {
        const { lot } = await corrected();
        await batch(lot);
        const before = get(transcriptionStore);
        const written = vi.mocked(ApplyTranscriptionGesture).mock.calls.length;
        setAssistAvailable(false);
        await settle();
        expect(CancelTranscriptionAssist).toHaveBeenCalled();
        expect(document.querySelector('[data-testid^="assist-"], [data-assist]')).toBeNull();
        await batch({ at: 4, actions: [] });
        expect(ApplyTranscriptionGesture).toHaveBeenCalledTimes(written);
        expect(get(transcriptionStore)).toBe(before);
        setAssistAvailable(true);
        await settle();
        fakeVideo.oncalibration?.(CALIBRATION);
        await settle(30);
        expect(asked()).toEqual([2, 2, 2]);
        expect(passes.runs).toHaveLength(1);
    });

    test('the panel left and come back to, stopped, what no longer holds is still greyed', async () => {
        const { lot, view } = await corrected();
        await batch(lot);
        await history('undo');
        view.unmount();
        await settle();
        render(TranscriptionPanel);
        await tick();
        fakeVideo.oncalibration?.(CALIBRATION);
        await settle(30);
        expect(stale()).toEqual([2, 3, 4, 5, 6, 7]);
        expect(asked()).toEqual([2, 2]);
        expect(passes.runs).toHaveLength(1);
    });
});

describe('the calibration and the player', () => {
    test('nothing is read before the first calibration, nor without the click on a checker of player 1', async () => {
        transcriptionStore.set(draft(typed(3)));
        render(TranscriptionPanel);
        await settle();
        expect(passes.runs).toHaveLength(0);
        fakeVideo.oncalibration?.({ ...CALIBRATION, player1: undefined });
        await settle();
        expect(passes.runs).toHaveLength(0);
        fakeVideo.oncalibration?.(CALIBRATION);
        await settle();
        expect(passes.runs).toHaveLength(1);
    });

    test('calibrated again, the decoding of the old reading stops and the video is read again', async () => {
        await opened(typed(3));
        passes.runs[0].resolve({ trace: { v: 1 }, timings: {} });
        await settle(30);
        fakeVideo.oncalibration?.({ ...CALIBRATION, corners: [[1, 1]] });
        await settle(30);
        expect(CancelTranscriptionAssist).toHaveBeenCalled();
        expect(passes.runs).toHaveLength(2);
    });

    test('the draft of the same number in another library is another draft', async () => {
        await opened(typed(3));
        passes.runs[0].resolve({ trace: { v: 1 }, timings: {} });
        await settle(30);
        databasePathStore.set('/tmp/other.db');
        await settle(30);
        expect(CancelTranscriptionAssist).toHaveBeenCalled();
        expect(passes.runs).toHaveLength(2);
        expect(get(transcriptionDecodingStore)).toBeNull();
    });

    test('off before the player has its address, nothing stays behind; never one, it is said', async () => {
        vi.useFakeTimers();
        try {
            /** @type {any} */ (fakeVideo).currentSrc = '';
            await opened(typed(3));
            setAssistOn(false);
            await settle();
            await vi.advanceTimersByTimeAsync(6000);
            expect(get(transcriptionAssistProgressStore)).toBeNull();
            setAssistOn(true);
            await settle();
            await vi.advanceTimersByTimeAsync(6000);
            expect(get(transcriptionAssistProgressStore)?.problem).toBe('video');
            expect(passes.runs).toHaveLength(0);
        } finally {
            vi.useRealTimers();
        }
    });
});

describe('provisional traces while the video is read', () => {
    const body = (/** @type {number} */ n) => JSON.parse(vi.mocked(StartTranscriptionAssist).mock.calls[n][1]);
    const partial = async (/** @type {number} */ v, run = 0) => (passes.runs[run].options.onpartial({ trace: { v }, readToMs: v * 60_000, provisional: false }), await settle(30));
    const whole = async (run = 0) => (passes.runs[run].resolve({ trace: { v: 0 }, timings: {} }), await settle(30));

    test('each provisional trace is decoded open, from the same anchor; the whole one at last, closed, as alone', async () => {
        await opened(typed(3));
        await partial(1);
        expect(body(0)).toMatchObject({ at: 3, open: true, trace: { v: 1 } });
        await batch({ at: 3, done: true });
        await partial(2);
        expect(body(1)).toMatchObject({ at: 3, open: true, trace: { v: 2 } });
        await batch({ at: 3, done: true });
        await whole();
        expect(body(2)).toEqual({ at: 3, noPrior: expect.any(Boolean), trace: { v: 0 } });
        await batch({ at: 3, done: true });
        expect(get(transcriptionDecodingStore)).toMatchObject({ decoded: expect.any(Boolean) });
    });

    test('paused or stopped after a provisional trace, played again it reads on to the whole trace', async () => {
        await opened(typed(3));
        await partial(1);
        await batch({ at: 3, done: true });
        /** @type {HTMLElement} */ (button('assist-pause')).click();
        await settle();
        /** @type {HTMLElement} */ (button('assist-play')).click();
        await settle();
        expect(passes.runs).toHaveLength(2);
        /** @type {HTMLElement} */ (button('assist-stop')).click();
        await settle();
        setAssistOn(true);
        await settle();
        expect(passes.runs).toHaveLength(3);
        await whole(2);
        expect(body(vi.mocked(StartTranscriptionAssist).mock.calls.length - 1)).toEqual({ at: 3, noPrior: expect.any(Boolean), trace: { v: 0 } });
    });

    test('stopped by the user, it does not start again by itself; asked again, it decodes the whole trace', async () => {
        await opened(typed(3));
        await partial(1);
        await batch({ at: 3, done: true });
        transcriptionDecodingStore.update((r) => r && { ...r, stopped: true });
        await settle(30);
        await partial(2);
        await whole();
        expect(StartTranscriptionAssist).toHaveBeenCalledTimes(1);
        expect(get(transcriptionDecodingStore)).toMatchObject({ stopped: true, trace: { v: 0 } });
        setAssistOn(false);
        await settle();
        setAssistOn(true);
        await settle();
        expect(body(1)).toEqual({ at: 3, noPrior: expect.any(Boolean), trace: { v: 0 } });
    });

    test('a provisional trace that fails costs itself only: the next one waits, the whole one is decoded', async () => {
        await opened(typed(3));
        await partial(1);
        await answered('error', { message: 'no trace' });
        expect(document.querySelector('[data-testid="assist-progress"]')?.getAttribute('data-state')).not.toBe('decoding');
        await partial(2);
        expect(StartTranscriptionAssist).toHaveBeenCalledTimes(1);
        await whole();
        expect(body(1)).toEqual({ at: 3, noPrior: expect.any(Boolean), trace: { v: 0 } });
    });

    test('what is proposed stays shown while the next trace is decoded, and one under way ends first', async () => {
        await opened(typed(3));
        passes.runs[0].options.onprogress({ stage: 'dice', part: 'read', done: 50, total: 100, durationMs: 600_000 });
        await partial(1);
        // The bar stays on the reading while a provisional trace is decoded.
        expect(get(transcriptionAssistProgressStore)).toMatchObject({ stage: 'dice', done: 50 });
        await batch({ at: 3, done: false });
        await partial(2);
        expect(StartTranscriptionAssist).toHaveBeenCalledTimes(1);
        await batch({ at: 3, done: true });
        expect(StartTranscriptionAssist).toHaveBeenCalledTimes(2);
        expect(body(1)).toMatchObject({ open: true, trace: { v: 2 } });
        expect(get(transcriptionSuiteStore).stale).toBe(false);
        expect(get(transcriptionAssistProgressStore)).toMatchObject({ stage: 'dice', done: 50 });
    });
});
