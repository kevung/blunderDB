/**
 * Le dialogue du texte .mat : un refus du presse-papiers est annoncé dans la barre d'état, il ne
 * remonte pas en promesse rejetée non gérée ; un brouillon rechargé dialogue ouvert y laisse le focus.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    TranscriptionCandidates: vi.fn(),
    ListTranscriptions: vi.fn().mockResolvedValue([]),
    CreateTranscription: vi.fn(),
    OpenTranscription: vi.fn(),
    ApplyTranscriptionGesture: vi.fn(),
    TranscriptionMAT: vi.fn().mockResolvedValue('; [Site "blunderDB"]')
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({
    LegalMoves: vi.fn().mockResolvedValue([])
}));
vi.mock('../services/clipboardService.js', () => ({
    writeTextToClipboard: vi.fn()
}));

import { writeTextToClipboard } from '../services/clipboardService.js';
import TranscriptionPanel from '../components/TranscriptionPanel.svelte';
import { transcriptionListStore, transcriptionStore, clearTranscription } from '../stores/transcriptionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore, statusBarTextStore } from '../stores/uiStore.js';

const POSITION = {
    board: { points: Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 })), bearoff: [0, 0] },
    cube: { owner: -1, value: 0 },
    dice: [0, 0],
    score: [7, 7],
    player_on_roll: 0,
    decision_type: 0
};

const annotated = {
    document: { header: { match_length: 7, player1: 'Kévin', player2: 'Alice' }, actions: [], cursor: 0 },
    actions: [],
    games: [],
    next: { expects: 'checker', side: 0, position: POSITION, crawford: false, game_number: 1 },
    score: [0, 0],
    finished: false,
    winner: -1,
    cursor: 0
};

const buttonNamed = (/** @type {string} */ label) => [...document.querySelectorAll('button')].find((b) => b.textContent.trim() === label);

beforeEach(() => {
    vi.clearAllMocks();
    transcriptionListStore.set([]);
    clearTranscription();
    databasePathStore.set('/tmp/library.db');
    activeTabStore.set('transcription');
    statusBarModeStore.set('TRANSCRIBE');
    statusBarTextStore.set('');
});

afterEach(cleanup);

/** Ouvre le dialogue .mat d'un brouillon : il vit dans le menu ⋯ de la barre. */
async function openMatDialog() {
    transcriptionStore.set({ id: 1, annotated });
    render(TranscriptionPanel);
    await tick();
    await fireEvent.click(/** @type {HTMLElement} */ (document.querySelector('[data-testid="transcription-more-button"]')));
    await fireEvent.click(/** @type {HTMLElement} */ (buttonNamed('.mat text')));
    await tick();
}

describe('Dialogue du texte .mat', () => {
    test('un presse-papiers refusé est annoncé dans la barre d’état', async () => {
        /** @type {any} */ (writeTextToClipboard).mockRejectedValue(new Error('NotAllowedError'));
        await openMatDialog();
        await fireEvent.click(/** @type {HTMLElement} */ (document.querySelector('.mat-body button')));
        await vi.waitFor(() => expect(writeTextToClipboard).toHaveBeenCalledTimes(1));
        await vi.waitFor(() => expect(get(statusBarTextStore)).not.toBe(''));
        expect(document.querySelector('.mat-body button')?.textContent?.trim()).not.toBe('Copied');
    });

    test('un brouillon rechargé dialogue ouvert laisse le focus dans le dialogue', async () => {
        await openMatDialog();
        const overlay = /** @type {HTMLElement} */ (document.querySelector('.modal-overlay'));
        expect(overlay.contains(document.activeElement)).toBe(true);

        transcriptionStore.set({ id: 1, annotated: { ...annotated } });
        await tick();

        expect(overlay.contains(document.activeElement)).toBe(true);
    });
});
