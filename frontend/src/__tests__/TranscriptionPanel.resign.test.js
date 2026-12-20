/**
 * TranscriptionPanel.resign.test.js — T1.5 : la résignation dans le panneau.
 *
 * Les transitions sont tenues à part (transcriptionKeys.resign.test.js). Ce qui
 * est vérifié ici est la jointure : `r` puis un niveau produit UN geste `resign`
 * portant ce niveau et AUCUN camp — le camp qui abandonne est celui au trait, et
 * c'est le moteur qui le sait (fonctionnel.md §1.2) — et l'attente du niveau se
 * voit à l'écran, faute de quoi `r` serait une touche qui ne fait rien.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { cleanup, fireEvent } from '@testing-library/svelte';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    TranscriptionCandidates: vi.fn(),
    ListTranscriptions: vi.fn().mockResolvedValue([]),
    CreateTranscription: vi.fn(),
    OpenTranscription: vi.fn(),
    ApplyTranscriptionGesture: vi.fn()
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({
    LegalMoves: vi.fn()
}));

import { ApplyTranscriptionGesture, ListTranscriptions, TranscriptionCandidates } from '../../wailsjs/go/database/Database.js';
import { LegalMoves } from '../../wailsjs/go/gui/App.js';

import { transcriptionListStore, clearTranscription, transcriptionPromptStore } from '../stores/transcriptionStore.js';
import { selectedMoveStore } from '../stores/analysisStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { gestures, press, emptyDraft, openDraft } from './helpers/transcriptionPanel.js';

const annotated = emptyDraft;

const state = (/** @type {any} */ ann) => ({ id: 1, annotated: ann });

const openedPanel = openDraft;

beforeEach(() => {
    vi.clearAllMocks();
    /** @type {any} */ (ListTranscriptions).mockResolvedValue([]);
    /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(() => Promise.resolve(state(annotated())));
    /** @type {any} */ (LegalMoves).mockResolvedValue([]);
    /** @type {any} */ (TranscriptionCandidates).mockResolvedValue({ side: 0, dice: [0, 0], unranked: false, candidates: [] });
    transcriptionListStore.set([]);
    clearTranscription();
    selectedMoveStore.set(null);
    databasePathStore.set('/tmp/library.db');
    activeTabStore.set('transcription');
    statusBarModeStore.set('TRANSCRIBE');
});

afterEach(cleanup);

const buttonNamed = (/** @type {string} */ label) => [...document.querySelectorAll('button')].find((b) => b.textContent.trim() === label);

describe('la résignation', () => {
    test('r puis 2 envoie un resign de niveau 2, sans camp', async () => {
        await openedPanel();
        await press('KeyR');
        await press('Digit2');
        await vi.waitFor(() => expect(gestures()).toEqual([{ Kind: 'resign', Level: 2 }]));
    });

    test('l’attente du niveau se voit : le camp au trait, les trois niveaux, l’échappatoire', async () => {
        await openedPanel(annotated({ side: 1 }));
        await press('KeyR');
        await vi.waitFor(() => {
            const prompt = get(transcriptionPromptStore);
            expect(prompt?.key).toBe('transcription.resignPrompt');
            expect(prompt?.params?.player).toBe('Alice');
        });
        // L'instruction permanente est partie (ADR-0048 décision 8). Ce qui
        // reste, et qui est la vraie affordance : les trois niveaux sont des
        // BOUTONS, et l'échappatoire aussi.
        expect(buttonNamed('Single')).toBeTruthy();
        // Les dés n'ont plus de sens tant que le niveau n'est pas donné.
        expect(document.querySelectorAll('.die')).toHaveLength(0);
    });

    test('Échap annule sans envoyer le moindre geste', async () => {
        await openedPanel();
        await press('KeyR');
        await press('Escape');
        expect(gestures()).toEqual([]);
        await vi.waitFor(() => {
            const prompt = get(transcriptionPromptStore);
            expect(prompt?.key).toBe('transcription.rollPrompt');
            expect(prompt?.params?.player).toBe('Kévin');
        });
    });

    test('entre r et son niveau, un 5 n’enregistre pas de dé', async () => {
        await openedPanel();
        await press('KeyR');
        await press('Digit5');
        expect(gestures()).toEqual([]);
        expect(get(transcriptionPromptStore)?.key).toBe('transcription.resignPrompt');
    });

    test('Entrée donne le niveau simple, sans modale hors du théâtre', async () => {
        await openedPanel();
        await press('KeyR');
        expect(document.querySelector('[data-testid="resign-modal"]')).toBeNull();
        await fireEvent.keyDown(document, { code: 'Enter', key: 'Enter' });
        await vi.waitFor(() => expect(gestures()).toEqual([{ Kind: 'resign', Level: 1 }]));
    });

    test('r tapé dans un champ texte du panneau reste une lettre', async () => {
        await openedPanel();
        const field = document.createElement('input');
        document.getElementById('transcriptionPanel')?.appendChild(field);
        field.focus();
        await fireEvent.keyDown(field, { code: 'KeyR', key: 'r', bubbles: true });
        expect(get(transcriptionPromptStore)?.key).not.toBe('transcription.resignPrompt');
        expect(buttonNamed('Single')).toBeFalsy();
    });

    test('l’invite nomme celui que le moteur désigne, jet tapé ou non', async () => {
        await openedPanel({ .../** @type {any} */ (emptyDraft()), resign_side: 1 });
        await press('KeyR');
        expect(get(transcriptionPromptStore)).toMatchObject({ key: 'transcription.resignPrompt', params: { player: 'Alice' } });
    });
});
