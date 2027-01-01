/**
 * MatchPanel.video.test.js
 *
 * A match that carries a video source offers « View in the video » on each decision that
 * carries a Repère (the icon of its row, or the `v` key), by the path its source calls for:
 * the pane for a file, the browser at the timestamped link for YouTube. Without a source,
 * nothing changes on screen.
 */

import { setMatchContext } from './helpers/matchContext.js';
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';

const state = vi.hoisted(() => ({ source: '', kind: '', link: '', playable: '' }));

const MOVES = [
    { move_id: 101, game_number: 1, move_number: 1, move_type: 'checker', player_on_roll: 0, position: { dice: [3, 1] }, checker_move: '8/5 6/5', roll_tick_ms: 65000, tick_ms: 70000 },
    { move_id: 102, game_number: 1, move_number: 2, move_type: 'checker', player_on_roll: 1, position: { dice: [6, 5] }, checker_move: '24/13' },
    { move_id: 103, game_number: 1, move_number: 3, move_type: 'cube', player_on_roll: 0, position: { dice: [0, 0] }, cube_action: 'Double', tick_ms: 500 }
];

vi.mock('../../wailsjs/go/gui/App.js', () => ({
    VideoSourceKind: vi.fn((/** @type {string} */ s) => Promise.resolve(s === state.link && state.link ? 'youtube' : state.kind)),
    PlayableVideoSource: vi.fn(() => Promise.resolve(state.playable)),
    OpenVideoExternally: vi.fn(() => Promise.resolve()),
    PickTranscriptionVideo: vi.fn(() => Promise.resolve('')),
    MediaURL: vi.fn(() => Promise.resolve('http://127.0.0.1:1/m/x')),
    YouTubeEmbedURL: vi.fn(() => Promise.resolve('http://127.0.0.1:1/yt/x')),
    ReleaseMedia: vi.fn(() => Promise.resolve())
}));

vi.mock('../../wailsjs/go/database/Database.js', async () =>
    (await import('./helpers/matchPanelDatabase.js')).matchPanelDatabase({
        ListMatches: vi.fn(() =>
            Promise.resolve([
                {
                    id: 7,
                    player1_name: 'Alice',
                    player2_name: 'Bob',
                    match_length: 7,
                    match_date: '2026-01-15',
                    game_count: 1,
                    video_source: state.source || undefined,
                    video_url: state.link || undefined
                }
            ])
        ),
        GetMatchMovePositions: vi.fn(() => Promise.resolve(MOVES)),
        GetGamesByMatch: vi.fn(() => Promise.resolve([{ game_number: 1, initial_score: [0, 0], winner: 1, points_won: 1 }])),
        SetMatchVideo: vi.fn(() => Promise.resolve())
    })
);

import { activeTabStore } from '../stores/uiStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { lastVisitedMatchStore } from '../stores/positionStore.js';
import { ListMatches, SetMatchVideo } from '../../wailsjs/go/database/Database.js';
import MatchPanel from '../components/MatchPanel.svelte';
import VideoStageHarness from './fixtures/VideoStageHarness.svelte';
import { setVideoPlacement } from '../stores/videoStageStore.js';

import { OpenVideoExternally, PickTranscriptionVideo, PlayableVideoSource, VideoSourceKind } from '../../wailsjs/go/gui/App.js';
import { openTab } from './matchTabHelper.js';
import { must } from './helpers/must.js';

async function openTranscript() {
    const view = render(MatchPanel);
    const { container } = view;
    await vi.waitFor(() => expect(ListMatches).toHaveBeenCalledTimes(1));
    await new Promise((r) => setTimeout(r, 0));
    for (let i = 0; i < 6; i++) await tick();
    if (!container.querySelector('tbody tr.selected')) {
        const cell = [...container.querySelectorAll('tbody tr td')].find((td) => td.textContent.includes('Alice'));
        await fireEvent.click(must(cell));
    }
    await vi.waitFor(() => expect(container.querySelector('details.game-section')).not.toBeNull());
    for (let i = 0; i < 4; i++) await tick();
    return container;
}

describe('MatchPanel — View in the video', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        state.source = '';
        state.kind = '';
        state.link = '';
        state.playable = '';
        databasePathStore.set('/tmp/test.db');
        activeTabStore.set('matches');
        lastVisitedMatchStore.set({ matchID: 7, currentIndex: 0, gameNumber: 1 });
    });
    afterEach(() => {
        cleanup();
        lastVisitedMatchStore.set({ matchID: null, currentIndex: 0, gameNumber: 1 });
        setMatchContext({ isMatchMode: false, matchID: null, currentIndex: 0 });
        activeTabStore.set('analysis');
    });

    test('a match without a source shows no video gesture', async () => {
        const container = await openTranscript();
        expect(container.querySelector('[data-testid="view-in-video"]')).toBeNull();
        expect(container.querySelector('[data-testid="match-video"]')).toBeNull();
    });

    test('only the decisions that carry a Repère get the gesture', async () => {
        state.source = 'https://youtu.be/dQw4w9WgXcQ';
        state.kind = 'youtube';
        const container = await openTranscript();
        await vi.waitFor(() => expect(container.querySelectorAll('[data-testid="view-in-video"]').length).toBe(2));
        expect(container.querySelector('[data-testid="match-video"]')).not.toBeNull();
    });

    test('a YouTube source opens the browser one second before the dice fell', async () => {
        state.source = 'https://youtu.be/dQw4w9WgXcQ';
        state.kind = 'youtube';
        const container = await openTranscript();
        await vi.waitFor(() => expect(container.querySelectorAll('[data-testid="view-in-video"]').length).toBe(2));
        await fireEvent.click(container.querySelectorAll('[data-testid="view-in-video"]')[0]);
        expect(OpenVideoExternally).toHaveBeenCalledWith('https://youtu.be/dQw4w9WgXcQ', 64000);
        // A cube action has only its action instant; the start never goes below zero.
        await fireEvent.click(container.querySelectorAll('[data-testid="view-in-video"]')[1]);
        expect(OpenVideoExternally).toHaveBeenLastCalledWith('https://youtu.be/dQw4w9WgXcQ', 0);
    });

    test('a file opens the pane in the panel, not the browser', async () => {
        state.source = '/videos/final.mp4';
        state.kind = 'file';
        const container = await openTranscript();
        await vi.waitFor(() => expect(container.querySelectorAll('[data-testid="view-in-video"]').length).toBe(2));
        await fireEvent.click(container.querySelectorAll('[data-testid="view-in-video"]')[0]);
        await vi.waitFor(() => expect(container.querySelector('[data-testid="video-pane"]')).not.toBeNull());
        expect(OpenVideoExternally).not.toHaveBeenCalled();
    });

    test('the source is detached from the match information', async () => {
        state.source = '/videos/final.mp4';
        state.kind = 'file';
        const container = await openTranscript();
        await openTab(container, 'info');
        await fireEvent.click(must(container.querySelector('[data-testid="video-detach"]')));
        await vi.waitFor(() => expect(SetMatchVideo).toHaveBeenCalledWith(7, { source: '', url: '', start_ms: undefined, end_ms: undefined }));
    });

    test('relocating the file keeps the pane open and the source is written once', async () => {
        state.source = '/videos/final.mp4';
        state.kind = 'file';
        vi.mocked(PickTranscriptionVideo).mockResolvedValueOnce('/moved/final.mp4');
        const container = await openTranscript();
        await vi.waitFor(() => expect(container.querySelectorAll('[data-testid="view-in-video"]').length).toBe(2));
        await fireEvent.click(container.querySelectorAll('[data-testid="view-in-video"]')[0]);
        await vi.waitFor(() => expect(container.querySelector('[data-testid="video-pane"]')).not.toBeNull());
        await openTab(container, 'info');
        await fireEvent.click(must([...container.querySelectorAll('.meta-value button')].find((b) => b.textContent.trim() === 'File…')));
        await vi.waitFor(() => expect(SetMatchVideo).toHaveBeenCalledWith(7, expect.objectContaining({ source: '/moved/final.mp4' })));
        for (let i = 0; i < 6; i++) await tick();
        expect(SetMatchVideo).toHaveBeenCalledTimes(1);
        expect(container.querySelector('[data-testid="video-pane"]')).not.toBeNull();
    });

    test('another file chosen drops the link of the previous video', async () => {
        state.source = '/videos/final.mp4';
        state.kind = 'file';
        state.link = 'https://example.org/final.mp4';
        state.playable = state.source;
        vi.mocked(PickTranscriptionVideo).mockResolvedValueOnce('/videos/semi.mp4');
        const container = await openTranscript();
        await openTab(container, 'info');
        await fireEvent.click(must([...container.querySelectorAll('.meta-value button')].find((b) => b.textContent.trim() === 'File…')));
        await vi.waitFor(() => expect(SetMatchVideo).toHaveBeenCalledWith(7, { source: '/videos/semi.mp4', url: '', start_ms: undefined, end_ms: undefined }));
    });

    test('a file with a link is not loaded before the answer says which one plays', async () => {
        state.source = '/gone/final.mp4';
        state.kind = 'file';
        state.link = 'https://www.youtube.com/watch?v=abc';
        /** @type {(to: string) => void} */
        let answer = () => {};
        vi.mocked(PlayableVideoSource).mockImplementationOnce(() => new Promise((r) => (answer = r)));
        await openTranscript();
        await vi.waitFor(() => expect(PlayableVideoSource).toHaveBeenCalled());
        for (let i = 0; i < 6; i++) await tick();
        expect(VideoSourceKind).not.toHaveBeenCalledWith(state.source);
        answer(state.link);
        await vi.waitFor(() => expect(VideoSourceKind).toHaveBeenCalledWith(state.link));
        expect(VideoSourceKind).not.toHaveBeenCalledWith(state.source);
    });

    test('a file missing here plays from the internet link, and a decision opens the link', async () => {
        state.source = '/gone/final.mp4';
        state.kind = 'file';
        state.link = 'https://www.youtube.com/watch?v=abc';
        state.playable = state.link;
        const container = await openTranscript();
        await vi.waitFor(() => expect(container.querySelectorAll('[data-testid="view-in-video"]').length).toBe(2));
        await fireEvent.click(container.querySelectorAll('[data-testid="view-in-video"]')[0]);
        await vi.waitFor(() => expect(OpenVideoExternally).toHaveBeenCalledWith(state.link, 64000));
    });

    test('the match is bounded in its video from its information, the link and the source kept', async () => {
        state.source = '/videos/final.mp4';
        state.kind = 'file';
        state.link = 'https://example.org/final.mp4';
        state.playable = state.source;
        const container = await openTranscript();
        await openTab(container, 'info');
        const start = /** @type {HTMLInputElement} */ (must(container.querySelector('[data-testid="video-start"]')));
        start.value = '1:05';
        await fireEvent.input(start);
        await fireEvent.change(start);
        await vi.waitFor(() => expect(SetMatchVideo).toHaveBeenCalledWith(7, { source: state.source, url: state.link, start_ms: 65000, end_ms: undefined }));
        const end = /** @type {HTMLInputElement} */ (must(container.querySelector('[data-testid="video-end"]')));
        end.value = '0:30';
        await fireEvent.input(end);
        await fireEvent.change(end);
        for (let i = 0; i < 6; i++) await tick();
        // An end before the start is refused, not written.
        expect(SetMatchVideo).toHaveBeenCalledTimes(1);
    });

    test('with no bound set the match covers its whole video: 0:00, then its length once read, nothing written', async () => {
        state.source = '/videos/final.mp4';
        state.kind = 'file';
        state.playable = state.source;
        const container = await openTranscript();
        await vi.waitFor(() => expect(container.querySelectorAll('[data-testid="view-in-video"]').length).toBe(2));
        await fireEvent.click(container.querySelectorAll('[data-testid="view-in-video"]')[0]);
        const video = /** @type {HTMLVideoElement} */ (await vi.waitFor(() => document.querySelector('video') ?? expect.fail('no video')));
        Object.defineProperty(video, 'duration', { configurable: true, value: 3725 });
        await fireEvent(video, new Event('loadedmetadata'));
        await openTab(container, 'info');
        const start = /** @type {HTMLInputElement} */ (must(container.querySelector('[data-testid="video-start"]')));
        const end = /** @type {HTMLInputElement} */ (must(container.querySelector('[data-testid="video-end"]')));
        expect([start.value, start.placeholder]).toEqual(['', '0:00']);
        await vi.waitFor(() => expect([end.value, end.placeholder]).toEqual(['', '1:02:05']));
        expect(SetMatchVideo).not.toHaveBeenCalled();
    });

    test('the file plays beside the board, and [ ] set its speed there, never from a field', async () => {
        setVideoPlacement('board');
        render(VideoStageHarness, { props: { withVideo: false } });
        state.source = '/videos/final.mp4';
        state.kind = 'file';
        const container = await openTranscript();
        await vi.waitFor(() => expect(container.querySelectorAll('[data-testid="view-in-video"]').length).toBe(2));
        await fireEvent.click(container.querySelectorAll('[data-testid="view-in-video"]')[0]);
        const stage = await vi.waitFor(() => document.querySelector('[data-testid="video-stage"]') ?? expect.fail('no stage'));
        const video = /** @type {HTMLVideoElement} */ (await vi.waitFor(() => stage.querySelector('video') ?? expect.fail('no video in the stage')));
        expect(container.querySelector('video')).toBeNull();
        await fireEvent(video, new Event('loadedmetadata'));
        await fireEvent.keyDown(document.body, { key: ']', code: 'BracketRight', bubbles: true, cancelable: true });
        await fireEvent.keyDown(document.body, { key: ']', code: 'Minus', altKey: true, bubbles: true, cancelable: true });
        expect(video.playbackRate).toBe(1.5);
        await fireEvent.keyDown(document.body, { key: '[', code: 'BracketLeft', bubbles: true, cancelable: true });
        expect(video.playbackRate).toBe(1.25);
        const field = /** @type {HTMLInputElement} */ (container.querySelector('input'));
        field.focus();
        await fireEvent.keyDown(field, { key: '[', code: 'BracketLeft', bubbles: true, cancelable: true });
        expect(video.playbackRate).toBe(1.25);
    });

    test('in the panel, the file plays under the match card', async () => {
        setVideoPlacement('panel');
        state.source = '/videos/final.mp4';
        state.kind = 'file';
        const container = await openTranscript();
        await fireEvent.click(must(container.querySelector('[data-testid="match-video"]')));
        await vi.waitFor(() => expect(container.querySelector('.match-video-slot [data-testid="video-pane"]')).not.toBeNull());
        setVideoPlacement('board');
    });
});
