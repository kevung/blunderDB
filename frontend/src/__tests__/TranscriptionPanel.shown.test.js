/**
 * TranscriptionPanel.shown.test.js — a play the video only SHOWS under the Cursor is never
 * replaced: what is typed goes to the end of the document, a key or a click that would act on
 * that play chooses it first, and the two states are told apart without a word (ADR-0092 rule 8).
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { cleanup, fireEvent } from '@testing-library/svelte';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    TranscriptionCandidates: vi.fn(),
    ListTranscriptions: vi.fn().mockResolvedValue([]),
    ApplyTranscriptionGesture: vi.fn()
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({ LegalMoves: vi.fn(), PickTranscriptionVideo: vi.fn(), YouTubeWatchURL: vi.fn().mockResolvedValue('') }));
vi.mock('../components/VideoPane.svelte', async () => await import('./fixtures/FakeVideoPane.svelte'));

import { ApplyTranscriptionGesture, TranscriptionCandidates } from '../../wailsjs/go/database/Database.js';
import { LegalMoves } from '../../wailsjs/go/gui/App.js';
import { candidatesAnswer } from './helpers/transcriptionCandidates.js';
import { gestures, openDraft, press, settle, timedDraft } from './helpers/transcriptionPanel.js';
import { transcriptionHistoryActionStore, transcriptionKeyStore, transcriptionWheelStore, clearTranscription } from '../stores/transcriptionStore.js';
import { quizPlayStore } from '../stores/quizPlayStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { initialKeyState, pressKey, MODE, PHASE } from '../services/transcriptionKeys.js';
import { fakeVideo } from './fixtures/fakeVideo.js';

const ACTIONS = [
    { side: 0, kind: 'checker', dice: [3, 1], roll: 10000, tick: 15000 },
    { side: 1, kind: 'checker', dice: [5, 2], roll: 20000, tick: 26000 },
    { side: 0, kind: 'checker', dice: [6, 4], roll: 30000, tick: 34000 }
];

/** The rules of the engine the panel leans on: where the Cursor is, and who put it there. */
const engine = { cursor: 3, shown: false, dice: [0, 0], expects: 'checker' };
function state() {
    const annotated = timedDraft(ACTIONS, engine.cursor, 'C:/match.mov');
    if (engine.cursor === ACTIONS.length && engine.dice[0]) {
        annotated.entry = /** @type {any} */ ({ at: 3, replacing: false, side: 1, dice: engine.dice, selected: false, kind: 'checker' });
    }
    return { id: 1, can_undo: true, annotated: { ...annotated, next: { ...annotated.next, expects: engine.expects }, shown: engine.shown } };
}

const CHOOSE = { Kind: 'cursor_to', At: 1, Hole: false };
const badge = () => document.querySelector('[data-testid="transcription-mode"]');
const cell = () => document.querySelector('button.cell.cursor');
const sent = () => gestures().filter((g) => g.Kind !== 'seek_cursor');

/** The draft open, the video gone back to its second play, which the Cursor followed. */
async function shownPlay() {
    await openDraft(state().annotated);
    for (const ms of [40000, 21000, 21500]) {
        fakeVideo.now = ms;
        vi.advanceTimersByTime(250);
        await settle(20);
    }
    expect(engine).toMatchObject({ cursor: 1, shown: true });
}

beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    vi.clearAllMocks();
    fakeVideo.reset();
    localStorage.clear();
    Object.assign(engine, { cursor: 3, shown: false, dice: [0, 0], expects: 'checker' });
    databasePathStore.set('/tmp/test.db');
    activeTabStore.set('transcription');
    statusBarModeStore.set('TRANSCRIBE');
    /** @type {any} */ (LegalMoves).mockResolvedValue([{ notation: '8/5 6/5' }]);
    /** @type {any} */ (TranscriptionCandidates).mockResolvedValue(
        candidatesAnswer(
            [{ notation: '8/5 6/5' }, { notation: '13/8' }],
            [
                { index: 0, move: '8/5 6/5', equity: 0.1 },
                { index: 1, move: '13/8', equity: 0 }
            ]
        )
    );
    /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(async (/** @type {any} */ _id, /** @type {any} */ g) => {
        if (g.Kind === 'seek_cursor') Object.assign(engine, { cursor: g.At, shown: g.Shown === true && g.At < ACTIONS.length });
        else if (g.Kind === 'cursor_to') Object.assign(engine, { cursor: g.At, shown: false });
        else if (engine.shown) Object.assign(engine, { cursor: ACTIONS.length, shown: false });
        if (['validate', 'resign', 'double', 'take'].includes(g.Kind)) engine.dice = [0, 0];
        if (g.Kind === 'double' || g.Kind === 'take') engine.expects = g.Kind === 'double' ? 'take' : 'checker';
        if (g.Kind === 'enter_die') engine.dice = engine.dice[0] && !engine.dice[1] ? [engine.dice[0], g.Die] : [g.Die, 0];
        return state();
    });
});

afterEach(() => {
    cleanup();
    clearTranscription();
    statusBarModeStore.set('NORMAL');
    activeTabStore.set('position');
    vi.useRealTimers();
});

describe('a play the video only shows', () => {
    test('is outlined where a chosen one is filled, in the Transcript and on the indicator', async () => {
        await shownPlay();
        expect(cell()?.classList.contains('chosen')).toBe(false);
        expect(cell()?.getAttribute('aria-current')).toBe('location');
        expect(badge()?.classList.contains('shown')).toBe(true);
        press('Enter');
        await settle(20);
        expect(cell()?.classList.contains('chosen')).toBe(true);
        expect(cell()?.getAttribute('aria-current')).toBe('true');
        expect(badge()?.classList.contains('shown')).toBe(false);
        expect(badge()?.getAttribute('data-mode')).toBe('edit');
    });

    test('a roll typed goes to the end, and takes no instant the video went back to', async () => {
        await shownPlay();
        press('Digit5');
        press('Digit2');
        await settle(20);
        expect(sent().slice(0, 2)).toEqual([
            { Kind: 'enter_die', Die: 5 },
            { Kind: 'enter_die', Die: 2 }
        ]);
        expect(engine).toMatchObject({ cursor: 3, shown: false, dice: [5, 2] });
        expect(get(transcriptionKeyStore)).toMatchObject({ phase: PHASE.ROLL, dice: [5, 2] });
    });

    test.each([
        ['Delete', 'Delete'],
        ['s', 'KeyS'],
        ['x', 'KeyX'],
        ['Enter', 'Enter'],
        ['j', 'KeyJ'],
        ['k', 'KeyK']
    ])('%s only chooses it', async (_name, code) => {
        await shownPlay();
        press(code);
        await settle(20);
        expect(sent()).toEqual([CHOOSE]);
        expect(get(transcriptionKeyStore)).toMatchObject({ phase: PHASE.ROLL, dice: [5, 2] });
    });

    test('an undo made there, the roll typed next still takes no instant the video went back to', async () => {
        await shownPlay();
        transcriptionHistoryActionStore.set('undo');
        await settle(20);
        press('Digit6');
        await settle(20);
        expect(sent()).toEqual([{ Kind: 'undo' }, { Kind: 'enter_die', Die: 6 }]);
    });

    test.each([
        ['the next roll', ['Digit6', 'Digit4', 'Enter', 'Digit3', 'Digit2', 'Enter'], 6],
        ['a resignation', ['Digit6', 'Digit4', 'KeyR', 'Digit1'], 3],
        ['a double and its answer', ['KeyD', 'KeyT'], 2]
    ])('%s takes no instant either while the video is behind', async (_name, keys, n) => {
        await shownPlay();
        for (const code of keys) {
            press(code);
            await settle(20);
        }
        const written = sent().filter((g) => g.Kind !== 'select_candidate');
        expect(written).toHaveLength(n);
        expect(written.filter((g) => g.HasTick)).toEqual([]);
        // Past the last Repère the instants count again.
        fakeVideo.now = 41000;
        press('Digit6');
        await settle(20);
        expect(sent().at(-1)).toMatchObject({ Kind: 'enter_die', TickMS: 41000, HasTick: true });
    });

    test('a roll begun at the end, the video taken back to look again: Enter takes no instant', async () => {
        await openDraft(state().annotated);
        for (const ms of [41000, 41500]) {
            fakeVideo.now = ms;
            vi.advanceTimersByTime(250);
            await settle(20);
        }
        press('Digit6');
        press('Digit4');
        await settle(20);
        for (const ms of [21000, 21500]) {
            fakeVideo.now = ms;
            vi.advanceTimersByTime(250);
            await settle(20);
        }
        expect(engine).toMatchObject({ cursor: 3, shown: false });
        press('Enter');
        await settle(20);
        expect(sent().find((g) => g.Kind === 'validate')).toEqual({ Kind: 'validate' });
    });

    test('a roll begun at the end, the video taken back short of it but past the last Repère: Enter takes no instant', async () => {
        await openDraft(state().annotated);
        for (const ms of [41000, 41500]) {
            fakeVideo.now = ms;
            vi.advanceTimersByTime(250);
            await settle(20);
        }
        press('Digit6');
        press('Digit4');
        await settle(20);
        for (const ms of [38000, 38000]) {
            fakeVideo.now = ms;
            vi.advanceTimersByTime(250);
            await settle(20);
        }
        press('Enter');
        await settle(20);
        expect(sent().find((g) => g.Kind === 'validate')).toEqual({ Kind: 'validate' });
    });

    test('a double-click on a line only chooses it', async () => {
        await shownPlay();
        const row = () => /** @type {HTMLElement} */ (document.querySelectorAll('[data-testid="transcription-candidates"] tbody tr')[1]);
        for (const detail of [1, 2]) {
            await fireEvent.click(row(), { detail });
            await settle(20);
        }
        await fireEvent.dblClick(row(), { detail: 2 });
        await settle(20);
        expect(sent()).toEqual([CHOOSE]);
        // Chosen, the next double-click writes.
        for (const detail of [1, 2]) await fireEvent.click(row(), { detail });
        await fireEvent.dblClick(row(), { detail: 2 });
        await settle(20);
        expect(sent().at(-1)).toMatchObject({ Kind: 'validate' });
    });

    test('a roll clicked on the triangle goes to the end', async () => {
        await shownPlay();
        await fireEvent.click(/** @type {HTMLElement} */ ([...document.querySelectorAll('.transcription-panel button')].find((b) => b.textContent?.trim() === '52')));
        await settle(20);
        expect(sent().slice(0, 2)).toEqual([
            { Kind: 'enter_die', Die: 5 },
            { Kind: 'enter_die', Die: 2 }
        ]);
        expect(engine).toMatchObject({ cursor: 3, shown: false });
    });

    test('a resignation waiting for its level is not walked away from', async () => {
        await openDraft(state().annotated);
        press('KeyR');
        for (const ms of [40000, 21000, 21500]) {
            fakeVideo.now = ms;
            vi.advanceTimersByTime(250);
            await settle(20);
        }
        expect(gestures()).toEqual([]);
    });

    test('a click on a line chooses it, the next one picks', async () => {
        await shownPlay();
        const row = () => /** @type {HTMLElement} */ (document.querySelectorAll('[data-testid="transcription-candidates"] tbody tr')[1]);
        await fireEvent.click(row());
        await settle(20);
        expect(sent()).toEqual([CHOOSE]);
        await fireEvent.click(row());
        await settle(20);
        expect(sent().at(-1)).toMatchObject({ Kind: 'select_candidate', Candidate: 1 });
    });

    test('the wheel and the board leave it alone, a click on its cell chooses it', async () => {
        await shownPlay();
        transcriptionWheelStore.set({ delta: 1, at: 1 });
        await settle(20);
        expect(get(quizPlayStore)).toBeNull();
        expect(sent()).toEqual([]);
        await fireEvent.click(/** @type {HTMLElement} */ (cell()));
        await settle(20);
        expect(sent()).toEqual([CHOOSE]);
    });

    test('chosen, the video keeps the Cursor on it until the playback leaves it', async () => {
        await shownPlay();
        press('Enter');
        await settle(20);
        for (const ms of [22000, 25000]) {
            fakeVideo.now = ms;
            vi.advanceTimersByTime(250);
            await settle(20);
        }
        expect(engine).toMatchObject({ cursor: 1, shown: false });
    });

    test('an insertion open among the plays is not left', async () => {
        await openDraft({ .../** @type {any} */ (timedDraft(ACTIONS, 1, 'C:/match.mov')), entry: { at: 1, replacing: false, side: 0, dice: [0, 0], selected: false, kind: 'checker' } });
        for (const ms of [31000, 32000, 11000, 12000]) {
            fakeVideo.now = ms;
            vi.advanceTimersByTime(250);
            await settle(20);
        }
        expect(gestures()).toEqual([]);
    });
});

describe('back to the end', () => {
    test.each([
        ['the End key', () => press('End')],
        ['the indicator', () => fireEvent.click(/** @type {HTMLElement} */ (badge()))]
    ])('%s brings the Cursor and the video back to where the typing was', async (_name, go) => {
        await shownPlay();
        await go();
        await settle(20);
        expect(sent()).toEqual([{ Kind: 'cursor_to', At: 3, Hole: false }]);
        expect(fakeVideo.seeks).toEqual([40000]);
    });

    test('a video that never reached the part to transcribe goes to the last Repère', async () => {
        engine.cursor = 1;
        await openDraft(state().annotated);
        fakeVideo.now = 12000;
        press('End');
        await settle(20);
        expect(fakeVideo.seeks).toEqual([34000]);
    });

    test('the video is never taken back', async () => {
        engine.cursor = 1;
        await openDraft(state().annotated);
        fakeVideo.now = 90000;
        press('End');
        await settle(20);
        expect(fakeVideo.seeks).toEqual([]);
    });
});

describe('the keyboard machine on a play only shown', () => {
    const loaded = { ...initialKeyState(), phase: PHASE.ROLL, dice: [5, 2], candidateCount: 2 };
    /** @param {Partial<KeyboardEvent>} event @param {string} [expects] */
    const on = (event, expects = 'checker') => pressKey(loaded, /** @type {any} */ (event), { expects, mode: MODE.ENTRY, shown: true });

    test('a digit begins a roll instead of validating or retyping the one shown', () => {
        const { state, commands } = on({ key: '4', code: 'Digit4' });
        expect(commands).toEqual([{ kind: 'die', value: 4 }]);
        expect(state).toMatchObject({ phase: PHASE.DIE1, dice: [4, 0] });
    });

    test('Backspace erases nothing, Escape is not taken', () => {
        expect(on({ key: 'Backspace' })).toMatchObject({ handled: true, commands: [] });
        expect(on({ key: 'Escape' }).handled).toBe(false);
    });

    test('a match already won takes no roll; the play can still be chosen', () => {
        expect(on({ key: '4', code: 'Digit4' }, '').handled).toBe(false);
        expect(on({ key: 'Enter' }, '').commands).toEqual([{ kind: 'choose' }]);
    });
});
