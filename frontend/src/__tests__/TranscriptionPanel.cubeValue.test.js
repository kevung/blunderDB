/**
 * TranscriptionPanel.cubeValue.test.js — the cube value typed on an end of game: the keys act on
 * an end the assistant proposed, or on the one whose value the engine just recorded, never on an
 * end typed by hand, even after a value the engine refused.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { cleanup } from '@testing-library/svelte';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    TranscriptionCandidates: vi.fn(),
    ListTranscriptions: vi.fn(),
    CreateTranscription: vi.fn(),
    OpenTranscription: vi.fn(),
    ApplyTranscriptionGesture: vi.fn()
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({
    LegalMoves: vi.fn()
}));

import { ApplyTranscriptionGesture, ListTranscriptions, TranscriptionCandidates } from '../../wailsjs/go/database/Database.js';
import { LegalMoves } from '../../wailsjs/go/gui/App.js';
import { t } from '../i18n';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { setTranscription, clearTranscription } from '../stores/transcriptionStore.js';
import { gestures, press, openDraft, settle } from './helpers/transcriptionPanel.js';

const POSITION = (dice = [0, 0]) => ({
    board: { points: Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 })), bearoff: [0, 0] },
    cube: { owner: -1, value: 0 },
    dice,
    score: [7, 7],
    player_on_roll: 0,
    decision_type: 0
});

/** Two plays, Black's double and White's pass, the Cursor on the pass; `proposed` marks the end the assistant's. */
function endState(proposed = true, points = 1) {
    const kinds = ['checker', 'checker', 'double', 'pass'];
    const assist = proposed ? { assist: { state: 'uncertain', reason: 'gameEnd' } } : {};
    return {
        id: 1,
        can_undo: false,
        can_redo: false,
        annotated: {
            document: {
                header: { match_length: 7, player1: 'Kévin', player2: 'Alice' },
                actions: kinds.map((kind, i) => ({ side: i % 2 === 0 || kind === 'double' ? 0 : 1, kind, dice: kind === 'checker' ? [3, 1] : [0, 0], ...(i > 1 ? assist : {}) })),
                cursor: 3
            },
            actions: kinds.map((kind, index) => ({
                index,
                side: index % 2,
                kind,
                before: POSITION(),
                has_position: true,
                notation: '',
                game_index: 0,
                game_number: 1,
                score: [0, 0],
                move_number: index,
                inconsistencies: []
            })),
            games: [{ number: 1, initial_score: [0, 0], winner: 0, points_won: points, crawford: false, finished: true, first: 0, last: 3 }],
            next: { expects: 'checker', side: 0, position: POSITION(), crawford: false, game_start: true },
            score: [points, 0],
            cursor: 3,
            finished: false,
            winner: -1
        }
    };
}

const answer = (/** @type {any} */ state) => /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(() => Promise.resolve(state));
const cubeValues = () => gestures().filter((g) => g.Kind === 'cube_value');
const type = async (/** @type {string} */ code, init = {}) => {
    await press(code, document, init);
    await settle();
};

beforeEach(() => {
    vi.clearAllMocks();
    /** @type {any} */ (ListTranscriptions).mockResolvedValue([]);
    /** @type {any} */ (LegalMoves).mockResolvedValue([]);
    /** @type {any} */ (TranscriptionCandidates).mockResolvedValue({ side: 0, dice: [0, 0], unranked: false, candidates: [] });
    clearTranscription();
    activeTabStore.set('transcription');
    statusBarModeStore.set('TRANSCRIBE');
    databasePathStore.set('/tmp/library.db');
});

afterEach(() => {
    cleanup();
    clearTranscription();
});

describe('the cube value typed on an end of game', () => {
    test('a value recorded keeps the keys on its end: + doubles it', async () => {
        await openDraft(endState(true, 1).annotated);
        answer(endState(false, 2));
        await type('Digit2');
        expect(cubeValues()).toEqual([{ Kind: 'cube_value', At: 3, Cube: 2 }]);
        await type('NumpadAdd', { key: '+' });
        expect(cubeValues().at(-1)).toEqual({ Kind: 'cube_value', At: 3, Cube: 4 });
    });

    test('a value refused says so in words and leaves an end typed by hand to the dice', async () => {
        await openDraft(endState(true, 1).annotated);
        /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(() => Promise.reject(new Error('transcript: the game cannot reach this cube value')));
        await type('Digit8');
        expect(cubeValues()).toHaveLength(1);
        expect(document.body.textContent).not.toContain('transcript: the game cannot reach');
        expect(document.querySelector('p.error')?.textContent).toBe(get(t)('transcription.cubeValueRefused'));
        answer(endState(false, 1));
        setTranscription(endState(false, 1));
        await settle();
        await type('Digit4');
        expect(cubeValues()).toHaveLength(1);
    });
});
