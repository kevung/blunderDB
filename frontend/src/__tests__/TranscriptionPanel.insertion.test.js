/**
 * TranscriptionPanel.insertion.test.js — the keys of an insertion, typed against what the Go
 * engine answered (insertion-keys.json, written by TestInsertion_TheKeysOfAPanel): each gesture
 * the panel sends has to be the recorded one.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';

const engine = vi.hoisted(() => ({ recorded: /** @type {any} */ (null) }));

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    TranscriptionCandidates: vi.fn(() => Promise.resolve({ side: 0, dice: [0, 0], unranked: false, candidates: engine.recorded.now().candidates ?? [] })),
    ListTranscriptions: vi.fn(() => Promise.resolve([])),
    CreateTranscription: vi.fn(() => Promise.resolve(engine.recorded.state())),
    OpenTranscription: vi.fn(() => Promise.resolve(engine.recorded.state())),
    ApplyTranscriptionGesture: vi.fn(async (_id, gesture) => engine.recorded.apply(gesture)),
    TranscriptionMAT: vi.fn(() => Promise.resolve('')),
    FinishTranscription: vi.fn(() => Promise.resolve(0)),
    SuggestTranscriptionMatFilename: vi.fn(() => Promise.resolve('')),
    ExportTranscriptionMAT: vi.fn(() => Promise.resolve()),
    AbandonTranscription: vi.fn(() => Promise.resolve()),
    PendingTranscriptionAnalysis: vi.fn(() => Promise.resolve(null))
}));

vi.mock('../../wailsjs/go/gui/App.js', () => ({
    LegalMoves: vi.fn(() => Promise.resolve([])),
    OpenExportMatDialog: vi.fn(() => Promise.resolve('')),
    StartEngineMatchesBatch: vi.fn(() => Promise.resolve())
}));

import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { setTranscription, clearTranscription } from '../stores/transcriptionStore.js';
import { insertions } from './helpers/assistExchange.js';
import { recordedEngine } from './helpers/assistGestures.js';
import TranscriptionPanel from '../components/TranscriptionPanel.svelte';

const settle = async () => {
    for (let i = 0; i < 4; i++) {
        await new Promise((resolve) => setTimeout(resolve, 0));
        await tick();
    }
};

/** @param {string} code */
async function key(code) {
    const name = code.replace(/^(Digit|Key)/, '');
    await fireEvent.keyDown(/** @type {Element} */ (document.activeElement), { code, key: name.length === 1 ? name.toLowerCase() : name });
    await settle();
}
const click = async (/** @type {number} */ i) => {
    await fireEvent.click(/** @type {Element} */ (document.querySelector(`button.cell[data-index="${i}"]`)));
    await settle();
};

beforeEach(() => {
    clearTranscription();
    activeTabStore.set('match');
    statusBarModeStore.set('TRANSCRIBE');
    databasePathStore.set('/tmp/test.db');
});
afterEach(() => {
    clearTranscription();
    cleanup();
});

describe('an insertion typed at the keyboard', () => {
    test.each([
        ['walkedAway', [2, 'KeyI', 'KeyD', 'KeyT', 'Digit3', 'Digit3', 'KeyL']],
        ['digitsOnly', [2, 'KeyI', 'Digit4', 'Digit2', 'Digit6', 'Digit5', 'Enter', 'Digit3', 'Digit3', 'KeyL']],
        ['beforeAResignation', ['KeyR', 'Digit1', 6, 'KeyI', 'KeyD', 'KeyT']],
        ['clicked', [2, 'KeyI', 'KeyD', 'KeyT', 4, 'Digit3', 'Digit3']]
    ])('%s', async (name, keys) => {
        engine.recorded = recordedEngine(insertions[name], '');
        render(TranscriptionPanel);
        setTranscription(engine.recorded.state());
        await settle();
        /** @type {HTMLElement} */ (document.querySelector('#transcriptionPanel')).focus();
        for (const k of keys) await (typeof k === 'number' ? click(k) : key(k));
        expect(engine.recorded.left()).toBe(0);
    });
});
