/**
 * TranscriptionPanel.videoFollow.test.js — the Cursor follows the playing video through
 * the timed part of the document (ADR-0082 rule 3, services/videoFollow.js), moves by a
 * seek that writes nothing, never seeks the video back, holds still after a placement by
 * hand so that `v` times the Action the user chose, and the duration column says it.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick, createRawSnippet } from 'svelte';
import { get } from 'svelte/store';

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
    YouTubeWatchURL: vi.fn((/** @type {string} */ s) => Promise.resolve(/youtu/.test(s) ? (s.startsWith('https://') ? s : 'https://www.youtube.com/watch?v=dQw4w9WgXcQ') : ''))
}));
vi.mock('../components/VideoPane.svelte', async () => await import('./fixtures/FakeVideoPane.svelte'));

import { ApplyTranscriptionGesture, TranscriptionCandidates } from '../../wailsjs/go/database/Database.js';
import { LegalMoves } from '../../wailsjs/go/gui/App.js';

import { candidatesAnswer } from './helpers/transcriptionCandidates.js';
import TranscriptionPanel from '../components/TranscriptionPanel.svelte';
import Modal from '../components/Modal.svelte';
import { transcriptionStore, transcriptionNoticeStore, clearTranscription } from '../stores/transcriptionStore.js';
import { selectedMoveStore } from '../stores/analysisStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { fakeVideo } from './fixtures/fakeVideo.js';
import { gestures, settle, timedDraft } from './helpers/transcriptionPanel.js';

// Three plays: two timed in full, the last one timed only by its roll.
/** @type {{side: number, kind: string, dice: number[], roll?: number, tick?: number, estimate?: number}[]} */
let ACTIONS = [];

let source = 'C:/videos/match.mov';

const annotated = (/** @type {number} */ cursor) => timedDraft(ACTIONS, cursor, source);

const seeksOfCursor = () => gestures().filter((g) => g.Kind === 'seek_cursor');

let at = 0;

async function openedPanel(cursor = ACTIONS.length) {
    at = cursor;
    transcriptionStore.set({ id: 1, annotated: annotated(cursor) });
    render(TranscriptionPanel);
    await tick();
    document.getElementById('transcriptionPanel')?.focus();
}

/** The video plays on to `ms`; the panel's clock ticks once. */
async function playTo(/** @type {number} */ ms) {
    fakeVideo.now = ms;
    vi.advanceTimersByTime(250);
    await settle(20);
}

beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    vi.clearAllMocks();
    fakeVideo.reset();
    localStorage.clear();
    source = 'C:/videos/match.mov';
    ACTIONS = [
        { side: 0, kind: 'checker', dice: [3, 1], roll: 10000, tick: 15000 },
        { side: 1, kind: 'checker', dice: [5, 2], roll: 20000, tick: 26000 },
        { side: 0, kind: 'checker', dice: [6, 4], roll: 30000 }
    ];
    databasePathStore.set('/tmp/test.db');
    activeTabStore.set('transcription');
    statusBarModeStore.set('TRANSCRIBE');
    /** @type {any} */ (LegalMoves).mockResolvedValue([{ notation: '8/5 6/5' }]);
    /** @type {any} */ (TranscriptionCandidates).mockResolvedValue(candidatesAnswer([{ notation: '8/5 6/5' }], [{ index: 0, move: '8/5 6/5', equity: 0.1 }]));
    /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation((/** @type {any} */ _id, /** @type {any} */ gesture) => {
        if (gesture.Kind === 'cursor_back') at = Math.max(0, at - 1);
        if (gesture.Kind === 'cursor_forward') at = Math.min(ACTIONS.length, at + 1);
        if (gesture.Kind === 'cursor_to') at = Math.max(0, Math.min(ACTIONS.length, gesture.At));
        if (gesture.Kind === 'seek_cursor') at = Math.max(0, Math.min(ACTIONS.length, gesture.At));
        if (gesture.Kind === 'set_timecode' && at < ACTIONS.length) {
            if (gesture.HasTick) ACTIONS[at] = { ...ACTIONS[at], tick: gesture.TickMS };
            if (gesture.HasRollTick) ACTIONS[at] = { ...ACTIONS[at], roll: gesture.RollTickMS };
        }
        return Promise.resolve({ id: 1, annotated: annotated(at) });
    });
});

afterEach(() => {
    cleanup();
    clearTranscription();
    selectedMoveStore.set(null);
    statusBarModeStore.set('NORMAL');
    activeTabStore.set('position');
    vi.useRealTimers();
});

describe('the Cursor follows the video', () => {
    test('playing into an Action’s stretch puts the Cursor on it, without seeking the video back', async () => {
        await openedPanel();
        await playTo(5000);
        await playTo(12000);
        expect(seeksOfCursor()).toEqual([{ Kind: 'seek_cursor', At: 0, Shown: true }]);
        await playTo(17000);
        expect(seeksOfCursor()).toHaveLength(1);
        await playTo(21000);
        expect(seeksOfCursor()).toEqual([
            { Kind: 'seek_cursor', At: 0, Shown: true },
            { Kind: 'seek_cursor', At: 1, Shown: true }
        ]);
        expect(document.querySelector('.cell[aria-current]')?.getAttribute('data-index')).toBe('1');
        // The Cursor moved by the video never moves the video.
        expect(fakeVideo.seeks).toEqual([]);
        expect(gestures().some((g) => g.Kind === 'cursor_back' || g.Kind === 'cursor_forward')).toBe(false);
    });

    test('a Cursor moved by the video under an open dialog leaves it the focus, hence its Escape', async () => {
        await openedPanel();
        await playTo(5000);
        const onclose = vi.fn();
        render(Modal, { open: true, onclose, label: 'Settings', children: createRawSnippet(() => ({ render: () => '<button>tab</button>' })) });
        const dialog = /** @type {HTMLElement} */ (document.querySelector('[aria-modal="true"]'));
        expect(dialog.contains(document.activeElement)).toBe(true);
        await playTo(12000);
        expect(seeksOfCursor()).toHaveLength(1);
        expect(dialog.contains(document.activeElement)).toBe(true);
        await fireEvent.keyDown(/** @type {Element} */ (document.activeElement), { key: 'Escape' });
        expect(onclose).toHaveBeenCalledTimes(1);
    });

    test('past the last Repère the Cursor goes back to the end of the document, once', async () => {
        await openedPanel();
        await playTo(12000);
        await playTo(12500);
        expect(seeksOfCursor()).toEqual([{ Kind: 'seek_cursor', At: 0, Shown: true }]);
        await playTo(35000);
        await playTo(36000);
        await playTo(37000);
        expect(seeksOfCursor()).toEqual([
            { Kind: 'seek_cursor', At: 0, Shown: true },
            { Kind: 'seek_cursor', At: 3, Shown: true }
        ]);
    });

    test('the mode indicator says where the video took the Cursor: a decision, then the end', async () => {
        await openedPanel();
        const mode = () => document.querySelector('[data-testid="transcription-mode"]')?.getAttribute('data-mode');
        expect(mode()).toBe('entry');
        await playTo(12000);
        await playTo(12500);
        await settle();
        expect(mode()).toBe('edit');
        await playTo(35000);
        await playTo(36000);
        await settle();
        expect(mode()).toBe('entry');
    });

    test('a paused video takes the Cursor nowhere', async () => {
        await openedPanel();
        await playTo(12000);
        await playTo(12000);
        await playTo(12000);
        expect(seeksOfCursor()).toEqual([]);
    });

    test('after a click on a play with no end Repère, the Cursor holds and v times that play', async () => {
        await openedPanel();
        await playTo(40000);
        await playTo(41000);
        const cell = /** @type {HTMLElement} */ (document.querySelector('.cell[data-index="2"]'));
        await fireEvent.click(cell);
        await settle(20);
        expect(fakeVideo.seeks).toEqual([29000]);
        // The video, a second ahead of the roll, plays on through the play and a little past.
        await playTo(29000);
        await playTo(31000);
        await playTo(34000);
        expect(seeksOfCursor()).toEqual([]);
        await fireEvent.keyDown(document.activeElement ?? document, { code: 'KeyV', key: 'v', bubbles: true, cancelable: true });
        await settle(20);
        expect(gestures()).toContainEqual({ Kind: 'set_timecode', TickMS: 34000, HasTick: true });
        const duration = /** @type {HTMLElement} */ (document.querySelector('td.time[data-duration="2"]'));
        expect(duration.textContent).toBe('4 s · 4 s');
    });

    test('O turns the video one quarter, kept for the draft', async () => {
        localStorage.clear();
        await openedPanel();
        const press = () => fireEvent.keyDown(document.activeElement ?? document, { code: 'KeyO', key: 'o', bubbles: true, cancelable: true });
        await press();
        await settle(5);
        expect(localStorage.getItem('blunderdb.transcription.videoRotation.1')).toBe('90');
        await press();
        await press();
        await press();
        await settle(5);
        expect(localStorage.getItem('blunderdb.transcription.videoRotation.1')).toBeNull();
    });

    test('after a click on a timed play, the Cursor holds until the video leaves it', async () => {
        await openedPanel();
        await playTo(40000);
        await playTo(41000);
        await fireEvent.click(/** @type {HTMLElement} */ (document.querySelector('.cell[data-index="0"]')));
        await settle(20);
        expect(fakeVideo.seeks).toEqual([9000]);
        await playTo(9000);
        await playTo(14000);
        expect(seeksOfCursor()).toEqual([]);
        await playTo(25000);
        expect(seeksOfCursor()).toEqual([{ Kind: 'seek_cursor', At: 1, Shown: true }]);
    });

    test('a click while the video plays lands on the clicked play, though the clock ticks during the walk', async () => {
        ACTIONS = [
            { side: 0, kind: 'checker', dice: [3, 1], roll: 10000, tick: 12000 },
            { side: 1, kind: 'checker', dice: [5, 2], roll: 14000, tick: 16000 },
            { side: 0, kind: 'checker', dice: [6, 4], roll: 18000, tick: 20000 },
            { side: 1, kind: 'checker', dice: [4, 2], roll: 22000, tick: 24000 },
            { side: 0, kind: 'checker', dice: [6, 1], roll: 26000, tick: 28000 }
        ];
        await openedPanel(0);
        await playTo(10500);
        await playTo(11000);
        // Each step of the walk answers only after a tick of the clock, as a real engine
        // round trip may.
        const plain = /** @type {any} */ (ApplyTranscriptionGesture).getMockImplementation();
        /** @type {(() => void)[]} */
        const pending = [];
        /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation((/** @type {any} */ id, /** @type {any} */ gesture) => {
            if (gesture.Kind !== 'cursor_forward') return plain(id, gesture);
            return new Promise((resolve) => pending.push(() => resolve(plain(id, gesture))));
        });
        await fireEvent.click(/** @type {HTMLElement} */ (document.querySelector('.cell[data-index="3"]')));
        await settle(20);
        let ms = 11000;
        while (pending.length) {
            ms += 250;
            await playTo(ms);
            /** @type {() => void} */ (pending.shift())();
            await settle(20);
        }
        expect(fakeVideo.seeks).toEqual([21000]);
        await playTo(21000);
        await playTo(21500);
        await playTo(23000);
        expect(seeksOfCursor()).toEqual([]);
        expect(document.querySelector('.cell[aria-current]')?.getAttribute('data-index')).toBe('3');
    });

    test('nothing moves while a field has the focus', async () => {
        await openedPanel();
        const field = document.createElement('input');
        document.body.appendChild(field);
        field.focus();
        await playTo(12000);
        await playTo(13000);
        await playTo(22000);
        expect(seeksOfCursor()).toEqual([]);
        field.remove();
    });

    test('without a video nothing follows', async () => {
        source = '';
        await openedPanel();
        await playTo(12000);
        await playTo(13000);
        expect(seeksOfCursor()).toEqual([]);
    });
});

describe('the duration column', () => {
    test('shows each play’s decision, the cube decision second', async () => {
        await openedPanel();
        const head = [...document.querySelectorAll('th.time')].map((th) => th.textContent);
        expect(head).toEqual(['time', 'time']);
        expect(document.querySelector('td.time[data-duration="0"]')?.textContent).toBe('5 s');
        expect(document.querySelector('td.time[data-duration="1"]')?.textContent).toBe('6 s · 5 s');
        expect(document.querySelector('td.time[data-duration="2"]')?.textContent).toBe('4 s');
    });

    test('is absent without a video or a Repère', async () => {
        source = '';
        ACTIONS = ACTIONS.map(({ roll: _r, tick: _t, ...a }) => a);
        await openedPanel();
        expect(document.querySelector('th.time')).toBeNull();
    });

    test('an estimated duration reads as a measured one; its tooltip says it is estimated', async () => {
        ACTIONS[1] = { ...ACTIONS[1], tick: undefined, estimate: 10000 };
        await openedPanel();
        const cell = /** @type {HTMLElement} */ (document.querySelector('td.time[data-duration="1"]'));
        expect(cell.textContent).toBe('10 s · 5 s');
        expect(cell.textContent).not.toContain('≈');
        expect(cell.querySelector('.estimated')).toBeNull();
        expect(cell.getAttribute('title')).toContain('estimated');
        expect(cell.getAttribute('title')).toContain('up to the next roll');
        expect(document.querySelector('td.time[data-duration="0"]')?.getAttribute('title')).not.toContain('estimated');
    });

    test('a click on a duration walks the Cursor to its Action and brings the video there', async () => {
        await openedPanel();
        await fireEvent.click(/** @type {HTMLElement} */ (document.querySelector('td.time[data-duration="1"]')));
        await settle(20);
        expect(document.querySelector('.cell[aria-current]')?.getAttribute('data-index')).toBe('1');
        expect(fakeVideo.seeks).toEqual([19000]);
    });
});

describe('the cube decision has no estimate', () => {
    test('a double after a play with no action Repère says how to measure it', async () => {
        await openedPanel();
        await fireEvent.keyDown(document.activeElement ?? document, { code: 'KeyD', key: 'd', bubbles: true, cancelable: true });
        await settle(20);
        expect(get(transcriptionNoticeStore)?.key).toBe('transcription.notice.cubeUntimed');
    });

    test('after a timed play it says nothing', async () => {
        ACTIONS[2] = { ...ACTIONS[2], tick: 33000 };
        await openedPanel();
        await fireEvent.keyDown(document.activeElement ?? document, { code: 'KeyD', key: 'd', bubbles: true, cancelable: true });
        await settle(20);
        expect(get(transcriptionNoticeStore)?.key).not.toBe('transcription.notice.cubeUntimed');
    });
});

describe('a draft reopened with its video', () => {
    test('opens the video where the user left it, and the Cursor stays at the end', async () => {
        localStorage.setItem('blunderdb.transcription.videoResume.1', '11000');
        await openedPanel();
        expect(fakeVideo.startMs).toBe(11000);
        // The player reports where it was put, then plays through the stretch it lies in.
        await playTo(11000);
        await playTo(12000);
        await playTo(14000);
        expect(seeksOfCursor()).toEqual([]);
        expect(document.querySelector('.cell[aria-current]')).toBeNull();
        // Into the next stretch, the Cursor follows again.
        await playTo(21000);
        expect(seeksOfCursor()).toEqual([{ Kind: 'seek_cursor', At: 1, Shown: true }]);
    });

    test('without a kept instant, a little before the last Repère', async () => {
        await openedPanel();
        expect(fakeVideo.startMs).toBe(27000);
        await playTo(27000);
        await playTo(28000);
        expect(seeksOfCursor()).toEqual([]);
    });

    test('keeps the instant reached when the playback stops, and when the draft closes', async () => {
        await openedPanel();
        await playTo(40000);
        await playTo(42000);
        await playTo(42000);
        expect(localStorage.getItem('blunderdb.transcription.videoResume.1')).toBe('42000');
        await playTo(43500);
        cleanup();
        expect(localStorage.getItem('blunderdb.transcription.videoResume.1')).toBe('43500');
    });
});

describe('the YouTube field', () => {
    const openField = async () => {
        await fireEvent.click(/** @type {HTMLElement} */ (document.querySelector('[aria-expanded]')));
        await settle();
        const button = [...document.querySelectorAll('[data-testid="transcription-video-menu"] button')].find((b) => b.textContent === 'YouTube' || /youtube/i.test(b.textContent ?? ''));
        await fireEvent.click(/** @type {HTMLElement} */ (button));
        await settle(20);
        return /** @type {HTMLInputElement} */ (document.querySelector('.video-url input'));
    };

    test('over an attached YouTube video it shows its address, selected for a paste', async () => {
        source = 'youtu.be/dQw4w9WgXcQ';
        await openedPanel();
        const input = await openField();
        expect(input.value).toBe('https://www.youtube.com/watch?v=dQw4w9WgXcQ');
        expect(document.activeElement).toBe(input);
        expect([input.selectionStart, input.selectionEnd]).toEqual([0, input.value.length]);
    });

    test('a full URL is shown as it was attached', async () => {
        source = 'https://youtu.be/dQw4w9WgXcQ?t=12';
        await openedPanel();
        expect((await openField()).value).toBe('https://youtu.be/dQw4w9WgXcQ?t=12');
    });

    test('over a file it opens empty', async () => {
        await openedPanel();
        expect((await openField()).value).toBe('');
    });
});

describe('a decision held to be retimed', () => {
    const held = () => /** @type {HTMLElement} */ (document.querySelector('[data-testid="repere-hold"]')).getAttribute('aria-pressed');
    /** @param {string} key */
    const press = async (key) => {
        await fireEvent.keyDown(/** @type {Element} */ (document.getElementById('transcriptionPanel')), { key, code: `Key${key.toUpperCase()}`, bubbles: true, cancelable: true });
        await settle(20);
    };

    test('`c` keeps the Cursor on it while the video is searched, and `v` stamps and lets go', async () => {
        await openedPanel(0);
        await playTo(12000);
        await press('c');
        expect(held()).toBe('true');
        await playTo(21000);
        await playTo(90000);
        await playTo(2000);
        await playTo(23000);
        expect(seeksOfCursor()).toEqual([]);
        await press('v');
        expect(gestures().at(-1)).toEqual({ Kind: 'set_timecode', TickMS: 23000, HasTick: true });
        expect(held()).toBe('false');
        // Followed again from the next stretch on.
        await playTo(31000);
        expect(seeksOfCursor()).toEqual([{ Kind: 'seek_cursor', At: 3, Shown: true }]);
    });

    test('Escape lets it go without writing, and the video is followed again', async () => {
        await openedPanel(0);
        await playTo(12000);
        await press('c');
        await playTo(21000);
        await fireEvent.keyDown(window, { key: 'Escape' });
        await settle(20);
        expect(held()).toBe('false');
        expect(gestures().some((g) => g.Kind === 'set_timecode')).toBe(false);
        await playTo(22000);
        expect(seeksOfCursor()).toEqual([]);
        await playTo(31000);
        expect(seeksOfCursor()).toEqual([{ Kind: 'seek_cursor', At: 3, Shown: true }]);
    });

    test('the Cursor placed elsewhere drops the hold, and coming back does not take it up', async () => {
        await openedPanel(0);
        await fireEvent.click(/** @type {Element} */ (document.querySelector('[data-testid="repere-hold"]')));
        await settle(20);
        expect(held()).toBe('true');
        await press('l');
        expect(held()).toBe('false');
        await press('h');
        expect(held()).toBe('false');
    });
});
