/**
 * TranscriptionPanel.barMenus.test.js — the draft bar's two menus: Video, anchored to its
 * button, names the attached source and holds the YouTube field; ⋯ holds the .mat text and
 * the export. Escape or a click outside closes them, and the focus goes back to the panel
 * so the next keystroke is a transcription key.
 */

import { handleEscapeCapture } from '../services/escapeService.js';
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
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
    PlayableVideoSource: vi.fn((/** @type {string} */ s) => Promise.resolve(s)),
    YouTubeWatchURL: vi.fn((/** @type {string} */ s) => Promise.resolve(/youtu/.test(s) ? (s.startsWith('https://') ? s : 'https://www.youtube.com/watch?v=dQw4w9WgXcQ') : ''))
}));
vi.mock('../components/VideoPane.svelte', async () => await import('./fixtures/FakeVideoPane.svelte'));

import { ApplyTranscriptionGesture, TranscriptionCandidates } from '../../wailsjs/go/database/Database.js';
import { LegalMoves, PickTranscriptionVideo } from '../../wailsjs/go/gui/App.js';

import { candidatesAnswer } from './helpers/transcriptionCandidates.js';
import TranscriptionPanel from '../components/TranscriptionPanel.svelte';
import { transcriptionStore, clearTranscription } from '../stores/transcriptionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { gestures, settle, timedDraft } from './helpers/transcriptionPanel.js';
import { fakeVideo } from './fixtures/fakeVideo.js';
import { must } from './helpers/must.js';

// Three plays: two timed in full, the last one timed only by its roll.
/** @type {{side: number, kind: string, dice: number[], roll?: number, tick?: number, estimate?: number}[]} */
let ACTIONS = [];

let source = 'C:/videos/match.mov';

// The rest of the video's header: its link and its bounds.
/** @type {Record<string, any>} */
let videoHeader = {};

const annotated = (/** @type {number} */ cursor) => {
    const d = timedDraft(ACTIONS, cursor, source);
    Object.assign(d.document.header, videoHeader);
    return d;
};

let at = 0;

async function openedPanel(cursor = ACTIONS.length) {
    at = cursor;
    transcriptionStore.set({ id: 1, annotated: annotated(cursor) });
    render(TranscriptionPanel);
    await tick();
    document.getElementById('transcriptionPanel')?.focus();
}

const panel = () => /** @type {HTMLElement} */ (document.getElementById('transcriptionPanel'));
const videoButton = () => /** @type {HTMLElement} */ (document.querySelector('[data-testid="transcription-video-button"]'));
const moreButton = () => /** @type {HTMLElement} */ (document.querySelector('[data-testid="transcription-more-button"]'));
const videoMenu = () => document.querySelector('[data-testid="transcription-video-menu"]');
const moreMenu = () => document.querySelector('[data-testid="transcription-more-menu"]');
const itemsOf = (/** @type {Element | null} */ menu) => [...(menu?.querySelectorAll('[role="menuitem"]') ?? [])].map((b) => b.textContent?.trim());
const item = (/** @type {Element | null} */ menu, /** @type {RegExp} */ name) =>
    /** @type {HTMLElement} */ ([...(menu?.querySelectorAll('[role="menuitem"]') ?? [])].find((b) => name.test(b.textContent ?? '')));

beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    source = 'C:/videos/match.mov';
    videoHeader = {};
    ACTIONS = [{ side: 0, kind: 'checker', dice: [3, 1] }];
    databasePathStore.set('/tmp/test.db');
    activeTabStore.set('transcription');
    statusBarModeStore.set('TRANSCRIBE');
    /** @type {any} */ (LegalMoves).mockResolvedValue([{ notation: '8/5 6/5' }]);
    /** @type {any} */ (TranscriptionCandidates).mockResolvedValue(candidatesAnswer([{ notation: '8/5 6/5' }], [{ index: 0, move: '8/5 6/5', equity: 0.1 }]));
    /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(() => Promise.resolve({ id: 1, annotated: annotated(at) }));
});

afterEach(() => {
    cleanup();
    clearTranscription();
});

describe('the Video button', () => {
    test('names the attached file, or YouTube, or says Video when none is attached', async () => {
        await openedPanel();
        expect(videoButton().textContent).toContain('match.mov');
        cleanup();
        source = 'youtu.be/dQw4w9WgXcQ';
        await openedPanel();
        expect(videoButton().textContent).toContain('YouTube');
        cleanup();
        source = '';
        await openedPanel();
        expect(videoButton().textContent).toContain('Video');
    });

    test('opens a menu under it: a local file, a YouTube link, and Remove the video while one is attached', async () => {
        await openedPanel();
        await fireEvent.click(videoButton());
        await settle();
        expect(videoMenu()?.getAttribute('role')).toBe('menu');
        expect(videoButton().getAttribute('aria-expanded')).toBe('true');
        expect(itemsOf(videoMenu())).toEqual(['Local file…', 'YouTube link…', 'Fallback internet link…', 'Match starts here (0:00)', 'Match ends here', 'Remove video']);
        expect(videoMenu()?.contains(document.activeElement)).toBe(true);
        cleanup();
        source = '';
        await openedPanel();
        await fireEvent.click(videoButton());
        await settle();
        expect(itemsOf(videoMenu())).toEqual(['Local file…', 'YouTube link…']);
    });

    test('a local file chosen is attached, the menu closes and the panel has the focus', async () => {
        /** @type {any} */ (PickTranscriptionVideo).mockResolvedValue('/home/k/new.mp4');
        await openedPanel();
        await fireEvent.click(videoButton());
        await settle();
        await fireEvent.click(item(videoMenu(), /Local file/));
        await settle();
        expect(videoMenu()).toBeNull();
        expect(gestures()).toContainEqual(expect.objectContaining({ Kind: 'set_video', VideoSource: '/home/k/new.mp4' }));
        expect(document.activeElement).toBe(panel());
    });

    test('another video chosen drops the link and the bounds of the previous one; a relocated file keeps them', async () => {
        videoHeader = { video_url: 'https://youtu.be/abcdefghijk', video_start_ms: 5000, video_end_ms: 90000 };
        /** @type {any} */ (PickTranscriptionVideo).mockResolvedValue('/home/k/other.mp4');
        await openedPanel();
        await fireEvent.click(videoButton());
        await settle();
        await fireEvent.click(item(videoMenu(), /Local file/));
        await settle();
        expect(gestures()).toContainEqual({ Kind: 'set_video', VideoSource: '/home/k/other.mp4', VideoURL: '', VideoStartMS: null, VideoEndMS: null });
        must(fakeVideo.onrelocate)('/moved/match.mov');
        await settle();
        expect(gestures()).toContainEqual({ Kind: 'set_video', VideoSource: '/moved/match.mov', VideoURL: 'https://youtu.be/abcdefghijk', VideoStartMS: 5000, VideoEndMS: 90000 });
    });

    test('the YouTube field opens inside the menu, prefilled and selected over a YouTube video', async () => {
        source = 'youtu.be/dQw4w9WgXcQ';
        await openedPanel();
        await fireEvent.click(videoButton());
        await settle();
        await fireEvent.click(item(videoMenu(), /YouTube/));
        await settle(20);
        const input = /** @type {HTMLInputElement} */ (videoMenu()?.querySelector('input'));
        expect(input.value).toBe('https://www.youtube.com/watch?v=dQw4w9WgXcQ');
        expect(document.activeElement).toBe(input);
        expect([input.selectionStart, input.selectionEnd]).toEqual([0, input.value.length]);
        // Typing a URL is not transcription: the digits stay in the field.
        await fireEvent.keyDown(input, { key: '3', code: 'Digit3' });
        expect(gestures()).toEqual([]);
        input.value = 'https://youtu.be/abcdefghijk';
        await fireEvent.input(input);
        await fireEvent.submit(/** @type {HTMLFormElement} */ (input.form));
        await settle();
        expect(gestures()).toContainEqual(expect.objectContaining({ Kind: 'set_video', VideoSource: 'https://youtu.be/abcdefghijk' }));
        expect(videoMenu()).toBeNull();
        expect(document.activeElement).toBe(panel());
    });

    test('Remove video detaches the video', async () => {
        await openedPanel();
        await fireEvent.click(videoButton());
        await settle();
        await fireEvent.click(item(videoMenu(), /Remove video/));
        await settle();
        expect(gestures()).toContainEqual({ Kind: 'set_video', VideoSource: '', VideoURL: '', VideoStartMS: null, VideoEndMS: null });
        expect(document.activeElement).toBe(panel());
    });

    test('the fallback link of a local file is stated beside it, the file kept', async () => {
        await openedPanel();
        await fireEvent.click(videoButton());
        await settle();
        await fireEvent.click(item(videoMenu(), /Fallback internet link/));
        await settle(20);
        const input = /** @type {HTMLInputElement} */ (videoMenu()?.querySelector('input'));
        input.value = 'https://youtu.be/abcdefghijk';
        await fireEvent.input(input);
        await fireEvent.submit(/** @type {HTMLFormElement} */ (input.form));
        await settle();
        expect(gestures()).toContainEqual(expect.objectContaining({ Kind: 'set_video', VideoSource: source, VideoURL: 'https://youtu.be/abcdefghijk' }));
    });

    test('Escape closes the menu, even from the YouTube field, and gives the focus back to the panel', async () => {
        await openedPanel();
        await fireEvent.click(videoButton());
        await settle();
        await fireEvent.keyDown(/** @type {HTMLElement} */ (document.activeElement), { key: 'Escape', code: 'Escape' });
        await settle();
        expect(videoMenu()).toBeNull();
        expect(document.activeElement).toBe(panel());

        await fireEvent.click(videoButton());
        await settle();
        await fireEvent.click(item(videoMenu(), /YouTube/));
        await settle(20);
        await fireEvent.keyDown(/** @type {HTMLElement} */ (document.activeElement), { key: 'Escape', code: 'Escape' });
        await settle();
        expect(videoMenu()).toBeNull();
        expect(document.activeElement).toBe(panel());
    });

    test('a click outside closes it', async () => {
        await openedPanel();
        await fireEvent.click(videoButton());
        await settle();
        await fireEvent.click(document.body);
        await settle();
        expect(videoMenu()).toBeNull();
    });

    test('a digit typed while the menu has the focus does not reach the dice', async () => {
        await openedPanel();
        await fireEvent.click(videoButton());
        await settle();
        await fireEvent.keyDown(/** @type {HTMLElement} */ (document.activeElement), { key: '3', code: 'Digit3' });
        await settle();
        expect(gestures()).toEqual([]);
    });
});

describe('the ⋯ menu', () => {
    test('holds the .mat text and the export, and Escape gives the focus back to the panel', async () => {
        await openedPanel();
        expect(moreMenu()).toBeNull();
        await fireEvent.click(moreButton());
        await settle();
        expect(moreButton().getAttribute('aria-expanded')).toBe('true');
        expect(itemsOf(moreMenu())).toEqual(['.mat text', 'Export .mat']);
        await fireEvent.keyDown(/** @type {HTMLElement} */ (document.activeElement), { key: 'Escape', code: 'Escape' });
        await settle();
        expect(moreMenu()).toBeNull();
        expect(document.activeElement).toBe(panel());
    });
});

describe('the Metadata button', () => {
    const metadataButton = () => /** @type {HTMLElement} */ ([...document.querySelectorAll('.draft-bar button')].find((b) => b.textContent?.trim() === 'Metadata'));

    test('the open form replaces the entry; the same button and Escape bring it back', async () => {
        await openedPanel();
        expect(document.querySelector('[data-testid="transcription-dice"]')).not.toBeNull();
        await fireEvent.click(metadataButton());
        await settle();
        expect(document.querySelector('[data-testid="transcription-metadata"]')).not.toBeNull();
        expect(document.querySelector('[data-testid="transcription-dice"]')).toBeNull();
        expect(document.querySelector('[data-testid="transcription-candidates"]')).toBeNull();
        expect(document.querySelector('.transcript-col')).not.toBeNull();
        await fireEvent.click(metadataButton());
        await settle();
        expect(document.querySelector('[data-testid="transcription-metadata"]')).toBeNull();
        expect(document.querySelector('[data-testid="transcription-dice"]')).not.toBeNull();
        await fireEvent.click(metadataButton());
        await settle();
        handleEscapeCapture(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }));
        await settle();
        expect(document.querySelector('[data-testid="transcription-metadata"]')).toBeNull();
        expect(document.querySelector('[data-testid="transcription-dice"]')).not.toBeNull();
    });
});
