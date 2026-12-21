/**
 * TranscriptionPanel.activation.test.js — l'assistant allumé en cours de transcription (ADR-0126) : la
 * vidéo est lue une fois, ses Propositions viennent de ce qui reste du match ; une correction recale,
 * retirer arrête, éteindre ou fermer le brouillon arrête tout.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';

const visionSwitch = vi.hoisted(() => ({ on: true }));
vi.mock('../vision/available.js', () => ({
    get VISION_AVAILABLE() {
        return visionSwitch.on;
    }
}));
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
    computeTrace: (/** @type {any} */ options) =>
        new Promise((resolve, reject) => {
            passes.runs.push({ options, resolve, reject });
        })
}));

import { ApplyTranscriptionGesture } from '../../wailsjs/go/database/Database.js';
import { StartTranscriptionAssist, CancelTranscriptionAssist } from '../../wailsjs/go/gui/App.js';
import TranscriptionPanel from '../components/TranscriptionPanel.svelte';
import { transcriptionStore, transcriptionDecodingStore, transcriptionAssistProgressStore, clearTranscription, setAssistOn } from '../stores/transcriptionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { settle, twoPlayDraft } from './helpers/transcriptionPanel.js';
import { fakeVideo } from './fixtures/fakeVideo.js';
import { CalibrationColorError } from '../services/assistTrace.js';

const CALIBRATION = { name: 'table', clicks: [], modelToImage: [], corners: [[0, 0]], player1: { at: [0, 0], ms: 0 } };
const typed = (/** @type {number} */ n) => Array.from({ length: n }, (_, i) => ({ side: i % 2, kind: 'checker', dice: [3, 1], roll_tick_ms: 1000 * (i + 1) }));
const draft = (/** @type {any[]} */ actions) => ({ id: 1, revision: actions.length, annotated: twoPlayDraft(actions, actions.length, 'C:/videos/match.mov', null) });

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
    visionSwitch.on = true;
    setAssistOn(true);
    databasePathStore.set('/tmp/test.db');
    activeTabStore.set('transcription');
    statusBarModeStore.set('TRANSCRIBE');
    /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(async () => get(transcriptionStore));
});

afterEach(() => {
    cleanup();
    clearTranscription();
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
        expect(document.querySelector('[data-testid="assist-progress"]')?.textContent).toContain('25');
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

    test('closing the draft stops the passes and the decoding', async () => {
        const view = await opened(typed(3));
        const { signal } = passes.runs[0].options;
        passes.runs[0].resolve({ trace: { v: 1 }, timings: {} });
        await settle();
        view.unmount();
        await settle();
        expect(signal.aborted).toBe(true);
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

describe('a change of the document once everything is proposed', () => {
    /** The panel with the video read and decoded to its end, the document holding two proposed plays. */
    async function decoded() {
        const actions = [...typed(2), { ...typed(3)[2], assist: { state: 'check' } }, { ...typed(4)[3], assist: { state: 'check' } }];
        await opened(actions);
        passes.runs[0].resolve({ trace: { v: 1 }, timings: {} });
        await settle();
        const tag = vi.mocked(StartTranscriptionAssist).mock.calls[0][2];
        for (const cb of listeners.get('transcription-assist:batch') ?? []) cb({ tag, at: 4, actions: [], done: true });
        await settle(30);
        expect(get(transcriptionDecodingStore)?.decoded).toBe(false);
        return actions;
    }

    test('a correction before the Propositions decodes the rest again from the rank that follows it', async () => {
        const actions = await decoded();
        const calls = vi.mocked(StartTranscriptionAssist).mock.calls.length;
        transcriptionStore.set(draft([actions[0], { ...actions[1], notation: 'corrected' }, ...actions.slice(2)]));
        await settle(30);
        expect(vi.mocked(StartTranscriptionAssist).mock.calls.length).toBe(calls + 1);
        expect(JSON.parse(vi.mocked(StartTranscriptionAssist).mock.calls.at(-1)?.[1] ?? '{}').at).toBe(2);
    });

    test('a Proposition taken back stops everything until a new request', async () => {
        const actions = await decoded();
        const calls = vi.mocked(StartTranscriptionAssist).mock.calls.length;
        transcriptionStore.set(draft(actions.slice(0, 2)));
        await settle(30);
        expect(get(transcriptionDecodingStore)?.stopped).toBe(true);
        expect(vi.mocked(StartTranscriptionAssist).mock.calls.length).toBe(calls);
    });

    test('a Proposition confirmed starts nothing', async () => {
        const actions = await decoded();
        const calls = vi.mocked(StartTranscriptionAssist).mock.calls.length;
        transcriptionStore.set(draft([...actions.slice(0, 2), { ...actions[2], assist: undefined }, actions[3]]));
        await settle(30);
        expect(vi.mocked(StartTranscriptionAssist).mock.calls.length).toBe(calls);
    });

    test('what is checked comes before what follows it: the sure ones after a doubtful one are not settled', async () => {
        const doc = [...typed(2), { ...typed(3)[2], assist: { state: 'check' } }, { ...typed(4)[3], assist: { state: 'sure' } }];
        await opened(doc);
        const cells = [...document.querySelectorAll('#transcriptionPanel .cell[data-assist]')];
        expect(cells.map((c) => c.getAttribute('data-follows'))).toEqual([null, 'true']);
    });

    test('a decoding started again greys what is left after its anchor until its first lot', async () => {
        const actions = await decoded();
        transcriptionStore.set(draft([actions[0], { ...actions[1], notation: 'corrected' }, ...actions.slice(2)]));
        await settle(30);
        expect([...document.querySelectorAll('#transcriptionPanel .cell[data-stale]')]).toHaveLength(2);
        const tag = vi.mocked(StartTranscriptionAssist).mock.calls.at(-1)?.[2];
        for (const cb of listeners.get('transcription-assist:batch') ?? []) cb({ tag, at: 2, actions: [], done: false });
        await settle(30);
        expect(document.querySelectorAll('#transcriptionPanel .cell[data-stale]')).toHaveLength(0);
    });
});
