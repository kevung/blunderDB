/**
 * TranscriptionPanel.selection.test.js — several decisions selected in the Transcript and
 * deleted by one gesture, and the menu of a decision beside an open insertion.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { get } from 'svelte/store';
import { tick } from 'svelte';

const engine = vi.hoisted(() => ({ sent: /** @type {any[]} */ ([]), state: /** @type {any} */ (null) }));

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    TranscriptionCandidates: vi.fn(() => Promise.resolve({ side: 0, dice: [0, 0], unranked: false, candidates: [] })),
    ListTranscriptions: vi.fn(() => Promise.resolve([])),
    CreateTranscription: vi.fn(() => Promise.resolve(engine.state)),
    OpenTranscription: vi.fn(() => Promise.resolve(engine.state)),
    ApplyTranscriptionGesture: vi.fn((id, gesture) => {
        engine.sent.push(gesture);
        return Promise.resolve(engine.state);
    }),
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
import { closeOnEscape } from '../services/escapeService.js';
import { enterTheatre, exitTheatre, theatreStore } from '../services/transcriptionTheatre.js';
import TranscriptionPanel from '../components/TranscriptionPanel.svelte';

const POSITION = (dice = [0, 0]) => ({
    board: { points: Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 })), bearoff: [0, 0] },
    cube: { owner: -1, value: 0 },
    dice,
    score: [7, 7],
    player_on_roll: 0,
    decision_type: 0
});

/** A draft of four plays, the Cursor on `cursor`; `slot` opens an insertion in front of it. */
function draftState(cursor = 4, slot = false) {
    const sides = [0, 1, 0, 1];
    return {
        id: 1,
        can_undo: false,
        can_redo: false,
        annotated: {
            document: {
                header: { match_length: 7, player1: 'Kévin', player2: 'Alice' },
                actions: sides.map((side, i) => ({ side, kind: 'checker', dice: [i + 1, i + 2] })),
                cursor
            },
            actions: sides.map((side, index) => ({
                index,
                side,
                kind: 'checker',
                before: POSITION([index + 1, index + 2]),
                has_position: true,
                notation: '8/5 6/5',
                game_index: 0,
                game_number: 1,
                score: [0, 0],
                move_number: index,
                inconsistencies: []
            })),
            games: [{ number: 1, initial_score: [0, 0], winner: -1, points_won: 0, crawford: false, finished: false, first: 0, last: 3 }],
            next: { expects: 'checker', side: 0, position: POSITION(), crawford: false },
            score: [0, 0],
            cursor,
            entry: slot ? { at: cursor, side: 0, replacing: false, selected: false, review: false, dice: [0, 0], kind: 'checker', position: POSITION() } : undefined,
            finished: false,
            winner: -1
        }
    };
}

/** Monte le panneau sur un brouillon ouvert et laisse les effets s'installer. */
async function mount(/** @type {any} */ state) {
    engine.state = state;
    engine.sent = [];
    const view = render(TranscriptionPanel);
    setTranscription(state);
    await settle();
    return view;
}

async function settle() {
    await new Promise((resolve) => setTimeout(resolve, 0));
    for (let i = 0; i < 6; i++) await tick();
}

const kinds = () => engine.sent.map((g) => g.Kind);
const cell = (/** @type {number} */ i) => /** @type {HTMLElement} */ (document.querySelector(`button.cell[data-index="${i}"]:not([data-pending])`));
const picked = () => [...document.querySelectorAll('.cell[aria-pressed="true"]')].map((c) => Number(c.getAttribute('data-index')));
const menuItems = () => [...document.querySelectorAll('.context-menu button')].map((b) => b.textContent.trim());
const click = async (/** @type {number} */ i, /** @type {any} */ init = {}) => {
    await fireEvent.click(cell(i), init);
    await settle();
};
const press = async (/** @type {any} */ init) => {
    await fireEvent.keyDown(/** @type {Element} */ (document.activeElement), init);
    await settle();
};
const menuItemNamed = (/** @type {string} */ label) => /** @type {HTMLButtonElement} */ ([...document.querySelectorAll('.context-menu button')].find((b) => b.textContent.trim() === label));

beforeEach(() => {
    vi.clearAllMocks();
    engine.sent = [];
    clearTranscription();
    activeTabStore.set('match'); // la liste des brouillons ne nous concerne pas
    statusBarModeStore.set('TRANSCRIBE');
    databasePathStore.set('/tmp/test.db');
});

afterEach(() => {
    clearTranscription();
    cleanup();
});

describe('selecting several decisions', () => {
    test('Shift+click goes from the Cursor to the cell, Ctrl+click adds and takes back', async () => {
        await mount(draftState(1));
        await click(3, { shiftKey: true });
        expect(picked()).toEqual([1, 2, 3]);
        await click(2, { ctrlKey: true });
        expect(picked()).toEqual([1, 3]);
        await click(0, { ctrlKey: true });
        expect(picked()).toEqual([0, 1, 3]);
        expect(engine.sent).toEqual([]);
    });

    test('from the end of the draft or an open insertion, the range holds the decisions between only', async () => {
        await mount(draftState(4));
        await click(2, { shiftKey: true });
        expect(picked()).toEqual([2, 3]);
        cleanup();
        const open = draftState(2, true);
        /** @type {any} */ (open.annotated.entry).turn_missing = true;
        await mount(open);
        await click(1, { shiftKey: true });
        expect(picked()).toEqual([1]);
        await click(3, { shiftKey: true });
        expect(picked()).toEqual([2, 3]);
    });

    test('a click or Escape lifts it', async () => {
        await mount(draftState(1));
        await click(3, { shiftKey: true });
        await press({ key: 'Escape' });
        expect(picked()).toEqual([]);
        await click(3, { shiftKey: true });
        await click(0);
        expect(picked()).toEqual([]);
        expect(kinds()).toEqual(['cursor_to']);
    });

    test('Escape closes what opened over it first, whatever changed in the draft since', async () => {
        await mount(draftState(4));
        await click(2, { shiftKey: true });
        const over = vi.fn();
        const off = closeOnEscape(over);
        setTranscription(draftState(4));
        await settle();
        await press({ key: 'Escape' });
        off();
        expect(over).toHaveBeenCalledTimes(1);
        expect(picked()).toEqual([2, 3]);
    });

    test("Escape in a field out of the panel is that field's", async () => {
        await mount(draftState(4));
        await click(2, { shiftKey: true });
        const field = document.body.appendChild(document.createElement('input'));
        const seen = vi.fn();
        field.addEventListener('keydown', seen);
        field.focus();
        await press({ key: 'Escape' });
        field.remove();
        expect(seen).toHaveBeenCalledTimes(1);
        expect(picked()).toEqual([2, 3]);
    });

    test('the theatre lifts it: Delete there never removes what nobody sees', async () => {
        const state = draftState(4);
        Object.assign(state.annotated.document.header, { video_source: '/tmp/match.mp4' });
        await mount(state);
        activeTabStore.set('transcription');
        await settle();
        await click(2, { shiftKey: true });
        await enterTheatre();
        await settle();
        expect(get(theatreStore)).toBe(true);
        expect(picked()).toEqual([]);
        await fireEvent.keyDown(/** @type {Element} */ (document.querySelector('#transcriptionPanel')), { key: 'Delete' });
        await settle();
        expect(kinds()).not.toContain('delete_many');
        await exitTheatre();
    });

    test('decisions that changed under it lift it, and nothing is deleted for it', async () => {
        await mount(draftState(4));
        await click(2, { shiftKey: true });
        const moved = draftState(4);
        moved.annotated.document.actions[2].dice = [6, 6];
        setTranscription(moved);
        await settle();
        expect(picked()).toEqual([]);
    });

    test.each([{ key: 'Delete' }, { key: 'x', code: 'KeyX' }])('$key deletes the group in one gesture', async (key) => {
        await mount(draftState(4));
        await click(3, { ctrlKey: true });
        await click(1, { ctrlKey: true });
        await press(key);
        expect(engine.sent).toEqual([{ Kind: 'delete_many', Slots: [1, 3] }]);
        expect(picked()).toEqual([]);
    });

    test('a right-click in the selection offers the group, elsewhere the decision clicked', async () => {
        await mount(draftState(4));
        await click(2, { shiftKey: true });
        await fireEvent.contextMenu(cell(2));
        expect(menuItems()).toEqual(['Delete 2 decisions']);
        await fireEvent.click(menuItemNamed('Delete 2 decisions'));
        await settle();
        expect(engine.sent).toEqual([{ Kind: 'delete_many', Slots: [2, 3] }]);

        await click(2, { shiftKey: true });
        await fireEvent.contextMenu(cell(0));
        await tick();
        expect(picked()).toEqual([]);
        expect(menuItems()).toContain('Insert before');
    });
});

describe('beside an open insertion', () => {
    test('the menu of the decision it pushes back deletes that decision, not the insertion', async () => {
        await mount(draftState(2, true));
        await fireEvent.contextMenu(cell(2));
        await fireEvent.click(menuItemNamed('Delete'));
        await settle();
        expect(kinds()).toEqual(['cursor_to', 'delete']);
        expect(engine.sent[0].At).toBe(2);
    });

    test('f, in the insertion, types a roll there and validates nothing', async () => {
        const state = draftState(2, true);
        const info = state.annotated.actions[2];
        info.before.board.points[25] = { checkers: 1, color: 0 };
        await mount(state);
        /** @type {HTMLElement} */ (document.querySelector('#transcriptionPanel')).focus();
        await press({ key: 'f', code: 'KeyF' });
        await settle();
        expect(kinds().slice(0, 2)).toEqual(['enter_die', 'enter_die']);
        expect(kinds()).not.toContain('validate');
    });

    test('the menu of the insertion abandons it, and a click there stays on it', async () => {
        const state = draftState(2, true);
        /** @type {any} */ (state.annotated.entry).turn_missing = true;
        await mount(state);
        const slot = /** @type {HTMLElement} */ (document.querySelector('[data-pending]'));
        await fireEvent.click(slot);
        await settle();
        expect(engine.sent).toEqual([]);
        await fireEvent.contextMenu(slot);
        await fireEvent.click(menuItemNamed('Delete'));
        await settle();
        expect(kinds()).toEqual(['delete']);
    });
});

describe('the double nobody wrote down', () => {
    const LABEL = 'Double, take before this move';

    /** The menu of a cell, on a draft where the engine allows the double before `at` alone. */
    async function menuOf(/** @type {number} */ i, /** @type {number} */ at, slot = false) {
        const state = draftState(i, slot);
        /** @type {any} */ (state.annotated.actions[at]).may_double = true;
        if (slot) /** @type {any} */ (state.annotated.entry).turn_missing = true;
        await mount(state);
    }

    test('one entry, one gesture, on the decision clicked and wherever the Cursor is', async () => {
        await menuOf(0, 2);
        await fireEvent.contextMenu(cell(2));
        await fireEvent.click(menuItemNamed(LABEL));
        await settle();
        expect(engine.sent).toEqual([{ Kind: 'double_take_before', At: 2 }]);
    });

    test('greyed where the engine says the side may not double', async () => {
        await menuOf(0, 2);
        await fireEvent.contextMenu(cell(1));
        await tick();
        expect(menuItemNamed(LABEL).disabled).toBe(true);
    });

    test('greyed on an open insertion, which is no roll yet', async () => {
        await menuOf(2, 2, true);
        await fireEvent.contextMenu(/** @type {Element} */ (document.querySelector('[data-pending]')));
        await tick();
        expect(menuItemNamed(LABEL).disabled).toBe(true);
    });
});

describe('a roll, then the resignation of the side that rolled', () => {
    const LABEL = 'Roll, then resign▸';

    test('one gesture on the roll clicked, at the level picked, wherever the Cursor is', async () => {
        await mount(draftState(0));
        await fireEvent.contextMenu(cell(2));
        await fireEvent.click(menuItemNamed(LABEL));
        await settle();
        await fireEvent.click(menuItemNamed('Gammon'));
        await settle();
        expect(engine.sent).toEqual([{ Kind: 'resign_after_roll', At: 2, Level: 2 }]);
    });

    test('greyed on what has no roll, and on an open insertion', async () => {
        const state = draftState(0);
        state.annotated.document.actions[1] = { side: 1, kind: 'take', dice: [0, 0] };
        await mount(state);
        await fireEvent.contextMenu(cell(1));
        await tick();
        expect(menuItemNamed(LABEL).disabled).toBe(true);
        cleanup();
        const open = draftState(2, true);
        /** @type {any} */ (open.annotated.entry).turn_missing = true;
        await mount(open);
        await fireEvent.contextMenu(/** @type {Element} */ (document.querySelector('[data-pending]')));
        await tick();
        expect(menuItemNamed(LABEL).disabled).toBe(true);
    });
});
