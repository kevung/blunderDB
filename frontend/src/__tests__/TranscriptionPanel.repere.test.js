/**
 * TranscriptionPanel.repere.test.js — a decision timed at the wrong instant is moved, not
 * retyped: `,` / `.` or the arrows beside its Repère shift its roll and its action together,
 * each step from where the last one left it, and the video shows the new instant.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent, screen } from '@testing-library/svelte';
import { tick } from 'svelte';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    TranscriptionCandidates: vi.fn(),
    ListTranscriptions: vi.fn().mockResolvedValue([]),
    CreateTranscription: vi.fn(),
    OpenTranscription: vi.fn(),
    ApplyTranscriptionGesture: vi.fn(),
    TranscriptionMAT: vi.fn().mockResolvedValue('')
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({
    LegalMoves: vi.fn(),
    PickTranscriptionVideo: vi.fn().mockResolvedValue(''),
    YouTubeWatchURL: vi.fn().mockResolvedValue('')
}));
vi.mock('../components/VideoPane.svelte', async () => await import('./fixtures/FakeVideoPane.svelte'));

import { ApplyTranscriptionGesture, TranscriptionCandidates } from '../../wailsjs/go/database/Database.js';
import { LegalMoves } from '../../wailsjs/go/gui/App.js';

import TranscriptionPanel from '../components/TranscriptionPanel.svelte';
import TranscriptionTheatre from '../components/TranscriptionTheatre.svelte';
import { enterTheatre, exitTheatre } from '../services/transcriptionTheatre.js';
import { transcriptionStore, transcriptionHistoryActionStore, clearTranscription, setAssistAvailable } from '../stores/transcriptionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { fakeVideo } from './fixtures/fakeVideo.js';
import { gestures, settle, twoPlayDraft } from './helpers/transcriptionPanel.js';

const ACTIONS = [
    { side: 0, kind: 'checker', dice: [3, 1] },
    { side: 1, kind: 'checker', dice: [5, 2] }
];

let source = 'C:/videos/match.mov';
let at = ACTIONS.length;
/** The Repères the engine holds, written by set_timecode as the engine would. */
let ticks = /** @type {{ roll?: number, action?: number }[]} */ ([]);
/** What `undo` restores, one entry per gesture written: the engine's stack, in short. */
let undoStack = /** @type {string[]} */ ([]);

function annotated() {
    const doc = twoPlayDraft(ACTIONS, at, source, null);
    doc.actions.forEach((/** @type {any} */ a, /** @type {number} */ i) => {
        a.roll_tick_ms = ticks[i].roll;
        a.tick_ms = ticks[i].action;
    });
    return doc;
}

async function openedPanel(cursor = ACTIONS.length) {
    at = cursor;
    transcriptionStore.set({ id: 1, annotated: annotated() });
    render(TranscriptionPanel);
    await tick();
    panel().focus();
}

const panel = () => /** @type {HTMLElement} */ (document.getElementById('transcriptionPanel'));

/** @param {string} key */
async function type(key) {
    await fireEvent.keyDown(panel(), { code: key === ',' ? 'Comma' : 'Period', key, bubbles: true, cancelable: true });
}

const timecodes = () => gestures().filter((/** @type {any} */ g) => g.Kind === 'set_timecode');

beforeEach(() => {
    vi.clearAllMocks();
    fakeVideo.reset();
    fakeVideo.now = 65000;
    source = 'C:/videos/match.mov';
    ticks = [{ roll: 70000, action: 76000 }, { action: 90000 }];
    undoStack = [];
    databasePathStore.set('/tmp/test.db');
    activeTabStore.set('transcription');
    statusBarModeStore.set('TRANSCRIBE');
    /** @type {any} */ (LegalMoves).mockResolvedValue([]);
    /** @type {any} */ (TranscriptionCandidates).mockResolvedValue({ side: 0, dice: [0, 0], unranked: false, candidates: [] });
    /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation((/** @type {any} */ _id, /** @type {any} */ g) => {
        if (g.Kind === 'undo' && undoStack.length) ticks = JSON.parse(/** @type {string} */ (undoStack.pop()));
        if (g.Kind === 'set_timecode') {
            undoStack.push(JSON.stringify(ticks));
            if (g.HasRollTick) ticks[at].roll = g.RollTickMS;
            if (g.HasTick) ticks[at].action = g.TickMS;
        }
        return Promise.resolve({ id: 1, annotated: annotated(), can_undo: undoStack.length > 0 });
    });
});

afterEach(async () => {
    await exitTheatre();
    cleanup();
    clearTranscription();
    statusBarModeStore.set('NORMAL');
    activeTabStore.set('position');
});

describe('moving the Repère of a decision', () => {
    test('`.` moves the roll and the action together a quarter second later, and the video shows the roll', async () => {
        await openedPanel(0);
        await type('.');
        await settle();
        expect(timecodes()).toEqual([{ Kind: 'set_timecode', TickMS: 76250, HasTick: true, RollTickMS: 70250, HasRollTick: true }]);
        expect(fakeVideo.seeks.at(-1)).toBe(70250);
    });

    test('two quick `,` each start where the one before left the Repère', async () => {
        await openedPanel(0);
        await type(',');
        await type(',');
        await vi.waitFor(() => expect(timecodes()).toHaveLength(2));
        expect(timecodes()[1]).toEqual({ Kind: 'set_timecode', TickMS: 75500, HasTick: true, RollTickMS: 69500, HasRollTick: true });
    });

    test('a decision timed only at its action moves that one alone', async () => {
        await openedPanel(1);
        await type(',');
        await settle();
        expect(timecodes()).toEqual([{ Kind: 'set_timecode', TickMS: 89750, HasTick: true }]);
        expect(fakeVideo.seeks.at(-1)).toBe(89750);
    });

    test('past the last decision there is nothing to move', async () => {
        await openedPanel();
        expect(screen.queryByTestId('repere-nudge')).toBeNull();
        await type('.');
        await settle();
        expect(timecodes()).toEqual([]);
    });

    test('without a video the control is absent and the keys write nothing', async () => {
        source = '';
        await openedPanel(0);
        expect(screen.queryByTestId('repere-nudge')).toBeNull();
        await type('.');
        await settle();
        expect(timecodes()).toEqual([]);
    });

    test('the arrows beside the Repère are the keys, ⌖ is `v`, and the focus stays on the panel', async () => {
        await openedPanel(0);
        expect(screen.getByTestId('repere-at').textContent).toBe('1:10.0');
        await fireEvent.click(screen.getByTestId('repere-later'));
        await settle();
        expect(screen.getByTestId('repere-at').textContent).toBe('1:10.2');
        await fireEvent.click(screen.getByTestId('repere-earlier'));
        await settle();
        await fireEvent.click(screen.getByTestId('repere-stamp'));
        await settle();
        expect(timecodes()).toEqual([
            { Kind: 'set_timecode', TickMS: 76250, HasTick: true, RollTickMS: 70250, HasRollTick: true },
            { Kind: 'set_timecode', TickMS: 76000, HasTick: true, RollTickMS: 70000, HasRollTick: true },
            { Kind: 'set_timecode', TickMS: 65000, HasTick: true }
        ]);
        expect(document.activeElement).toBe(panel());
    });

    test('the theatre bar carries the same control', async () => {
        render(TranscriptionTheatre);
        await openedPanel(0);
        await enterTheatre();
        await settle();
        const bar = /** @type {HTMLElement} */ (document.querySelector('[data-testid="transcription-theatre"]'));
        const later = /** @type {HTMLElement} */ (bar.querySelector('[data-testid="repere-later"]'));
        await fireEvent.click(later);
        await settle();
        expect(timecodes()).toEqual([{ Kind: 'set_timecode', TickMS: 76250, HasTick: true, RollTickMS: 70250, HasRollTick: true }]);
    });

    test('an undo puts the Repère back where it was', async () => {
        await openedPanel(0);
        await type('.');
        await settle();
        expect(screen.getByTestId('repere-at').textContent).toBe('1:10.2');
        transcriptionHistoryActionStore.set('undo');
        await settle();
        expect(gestures().at(-1)).toEqual({ Kind: 'undo' });
        expect(screen.getByTestId('repere-at').textContent).toBe('1:10.0');
    });
});

describe('a stop of the review by exception', () => {
    test('the video goes to just before the roll, plays, and waits once the play is set down', async () => {
        setAssistAvailable(true);
        const plain = annotated;
        // The first decision is a doubtful Proposition, the engine's one stop.
        const withDoubt = () => {
            const ann = /** @type {any} */ (plain());
            ann.document.actions[0] = { ...ann.document.actions[0], assist: { state: 'check' } };
            ann.review = [{ index: 0, reasons: ['doubtful'] }];
            return ann;
        };
        /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation((/** @type {any} */ _id, /** @type {any} */ g) => {
            if (g.Kind === 'cursor_to') at = g.At;
            return Promise.resolve({ id: 1, annotated: withDoubt(), can_undo: false });
        });
        at = ACTIONS.length;
        transcriptionStore.set({ id: 1, annotated: withDoubt() });
        render(TranscriptionPanel);
        await tick();
        panel().focus();
        await fireEvent.keyDown(panel(), { key: 'u', code: 'KeyU', bubbles: true, cancelable: true });
        await settle();
        expect(fakeVideo.seeks.at(-1)).toBe(69000);
        expect(fakeVideo.playing).toBe(true);
        fakeVideo.now = 76000 + 700;
        await new Promise((resolve) => setTimeout(resolve, 300));
        expect(fakeVideo.playing).toBe(false);
        setAssistAvailable(false);
    });
});
