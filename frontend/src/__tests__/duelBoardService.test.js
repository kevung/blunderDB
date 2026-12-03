/**
 * Les gestes du plateau d'un Duel jusqu'à l'Arbitre : le lancer, le double confirmé au plateau,
 * la prise, l'inversion et l'annulation du coup. Et la confirmation posée sur le plateau, montée.
 */
import { describe, test, expect, beforeEach, afterEach, vi } from 'vitest';
import { get } from 'svelte/store';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    CreateDuel: vi.fn(),
    OpenDuel: vi.fn(),
    SuspendDuel: vi.fn(),
    PlayDuel: vi.fn(() => Promise.resolve(null)),
    FlagDuel: vi.fn(),
    StopDuel: vi.fn(),
    ListDuels: vi.fn(() => Promise.resolve([])),
    DuelOffer: vi.fn()
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({ LegalMoves: vi.fn(), StartGammonNetMatchBatch: vi.fn() }));
vi.mock('../../wailsjs/go/main/Config.js', () => ({ GetGammonNetAnalysisPly: vi.fn(), GetGammonNetPruneK: vi.fn(), GetDuelForm: vi.fn(), SaveDuelForm: vi.fn() }));

import { PlayDuel } from '../../wailsjs/go/database/Database.js';
import { duelStore, duelBoardStore, duelAnimatingStore } from '../stores/duelStore.js';
import { quizPlayStore } from '../stores/quizPlayStore.js';
import { duelBoardPress, duelBoardContextMenu, duelBoardDrop, duelKeyGuard, confirmDouble, cancelDouble } from '../services/duelService.js';
import { newPlay } from '../services/quizPlay.js';
import { openingPosition } from './helpers/opening.js';
import DuelBoardPrompt from '../components/DuelBoardPrompt.svelte';

const opening = { ...openingPosition([7, 7]), dice: [3, 1], decision_type: 0 };
/** @type {any[]} */
const plays = [
    {
        steps: [
            { from: 8, to: 5 },
            { from: 6, to: 5 }
        ]
    },
    {
        steps: [
            { from: 13, to: 10 },
            { from: 10, to: 9 }
        ]
    }
];

/** @param {any} awaiting */
function open(awaiting) {
    duelStore.set({
        state: { id: 4, revision: 7, sides: [{ kind: 'external' }, { kind: 'bot' }], awaiting },
        sheet: { actions: [] }
    });
}

beforeEach(() => {
    duelBoardStore.set({ prompt: null });
    duelAnimatingStore.set(false);
    quizPlayStore.set(null);
});

afterEach(() => {
    cleanup();
    vi.clearAllMocks();
    duelStore.set(null);
});

describe('the board’s gestures reach the Arbiter', () => {
    test('a click on the dice rolls', async () => {
        open({ side: 0, kind: 'cube', position: opening });
        expect(duelBoardPress({ kind: 'die', index: 0 })).toBe(true);
        await tick();
        expect(PlayDuel).toHaveBeenCalledWith(4, 7, { side: 0, kind: 'roll' });
    });

    test('a click anywhere on the board rolls, the cube still proposes the double', async () => {
        open({ side: 0, kind: 'cube', position: opening });
        duelBoardPress({ kind: 'none' });
        await tick();
        expect(PlayDuel).toHaveBeenCalledWith(4, 7, { side: 0, kind: 'roll' });
        // The roll is answered (the library held, then the Arbiter) before the cube is pressed.
        await new Promise((resolve) => setTimeout(resolve, 0));
        vi.clearAllMocks();
        duelBoardPress({ kind: 'cube' });
        expect(PlayDuel).not.toHaveBeenCalled();
        expect(get(duelBoardStore).prompt).toBe('double');
    });

    test('the cube asks first; the double leaves only once confirmed, and cancel sends nothing', async () => {
        open({ side: 0, kind: 'cube', position: opening });
        duelBoardPress({ kind: 'cube' });
        expect(get(duelBoardStore).prompt).toBe('double');
        expect(PlayDuel).not.toHaveBeenCalled();
        cancelDouble();
        expect(get(duelBoardStore).prompt).toBeNull();
        duelBoardPress({ kind: 'cube' });
        confirmDouble();
        await tick();
        expect(PlayDuel).toHaveBeenCalledWith(4, 7, { side: 0, kind: 'double' });
    });

    test('checkers move on the board, a right click takes them back, then swaps the dice; no menu, even outside', () => {
        open({ side: 0, kind: 'move', position: opening });
        quizPlayStore.set(newPlay(opening, plays));
        duelBoardPress({ kind: 'point', point: 8 });
        expect(/** @type {any} */ (get(quizPlayStore)).steps).toHaveLength(1);
        expect(duelBoardContextMenu({ kind: 'point', point: 13 })).toBe(false);
        expect(/** @type {any} */ (get(quizPlayStore)).steps).toHaveLength(0);
        expect(duelBoardContextMenu({ kind: 'point', point: 13 })).toBe(false);
        expect(/** @type {any} */ (get(quizPlayStore)).swapped).toBe(true);
        expect(duelBoardContextMenu({ kind: 'point', point: 13 })).toBe(false);
        expect(/** @type {any} */ (get(quizPlayStore)).swapped).toBe(false);
        // Outside the frame: no menu either, the gestures are in the panel's strip.
        expect(duelBoardContextMenu({ kind: 'outside' })).toBe(false);
    });

    test('a click on the dice swaps them, before or during the play; a take-back keeps the order', () => {
        open({ side: 0, kind: 'move', position: opening });
        quizPlayStore.set(newPlay(opening, plays));
        duelBoardPress({ kind: 'die', index: 0 });
        expect(/** @type {any} */ (get(quizPlayStore)).swapped).toBe(true);
        // 1 first: from the 13 it lands on the 12, which no play offers; the 3 is played.
        duelBoardPress({ kind: 'point', point: 13 });
        expect(/** @type {any} */ (get(quizPlayStore)).steps).toEqual([{ from: 13, to: 10, die: 3 }]);
        duelBoardContextMenu({ kind: 'point', point: 13 });
        expect(/** @type {any} */ (get(quizPlayStore)).steps).toHaveLength(0);
        expect(/** @type {any} */ (get(quizPlayStore)).swapped).toBe(true);
    });

    test('a click on the dice validates the finished play', async () => {
        open({ side: 0, kind: 'move', position: opening });
        quizPlayStore.set(newPlay(opening, plays));
        duelBoardPress({ kind: 'point', point: 8 });
        duelBoardPress({ kind: 'point', point: 6 });
        duelBoardPress({ kind: 'die', index: 1 });
        await tick();
        expect(PlayDuel).toHaveBeenCalledWith(4, 7, expect.objectContaining({ side: 0, kind: 'move' }));
    });

    test('a drag plays one legal step, and nothing else', () => {
        open({ side: 0, kind: 'move', position: opening });
        quizPlayStore.set(newPlay(opening, plays));
        duelBoardDrop(8, 2);
        expect(/** @type {any} */ (get(quizPlayStore)).steps).toHaveLength(0);
        duelBoardDrop(13, 10);
        expect(/** @type {any} */ (get(quizPlayStore)).steps).toEqual([{ from: 13, to: 10 }]);
    });
});

describe('Space during a Duel', () => {
    const space = (/** @type {any} */ target) => {
        const event = new KeyboardEvent('keydown', { code: 'Space', key: ' ', cancelable: true });
        Object.defineProperty(event, 'target', { value: target });
        return event;
    };
    const finished = () => {
        open({ side: 0, kind: 'move', position: opening });
        quizPlayStore.set(newPlay(opening, plays));
        quizPlayStore.set(/** @type {any} */ ({ ...get(quizPlayStore), steps: plays[0].steps }));
    };

    test('validates a finished move and stops the page from scrolling', async () => {
        finished();
        const event = space(document.body);
        expect(duelKeyGuard(event)).toBe(true);
        expect(event.defaultPrevented).toBe(true);
        await tick();
        expect(PlayDuel).toHaveBeenCalledWith(4, 7, expect.objectContaining({ side: 0, kind: 'move' }));
    });

    test('does nothing on a partial move, but still does not press a focused button', async () => {
        open({ side: 0, kind: 'move', position: opening });
        quizPlayStore.set(newPlay(opening, plays));
        const button = document.createElement('button');
        const event = space(button);
        expect(duelKeyGuard(event)).toBe(true);
        expect(event.defaultPrevented).toBe(true);
        await tick();
        expect(PlayDuel).not.toHaveBeenCalled();
    });

    test('keeps its meaning in a field', () => {
        finished();
        const event = space(document.createElement('input'));
        expect(duelKeyGuard(event)).toBe(true);
        expect(event.defaultPrevented).toBe(false);
        expect(PlayDuel).not.toHaveBeenCalled();
    });
});

describe('DuelBoardPrompt', () => {
    test('take or pass on the board when the Bot doubles', async () => {
        open({ side: 0, kind: 'answer', position: opening });
        const { getByTestId } = render(DuelBoardPrompt);
        await tick();
        await fireEvent.click(getByTestId('duel-take'));
        expect(PlayDuel).toHaveBeenCalledWith(4, 7, { side: 0, kind: 'take' });
    });

    test('a cube decision is set at the anchor', async () => {
        open({ side: 0, kind: 'answer', position: opening });
        const { getByTestId, component } = render(DuelBoardPrompt, { props: { anchor: { dx: 120, dy: -30 } } });
        await tick();
        const box = getByTestId('duel-board-prompt');
        // Buttons on the board, no dialog: the question is the tooltip, not written text.
        expect(box.getAttribute('title')).toBeTruthy();
        expect(box.querySelector('.question')).toBeNull();
        expect(box.getAttribute('style')).toContain('calc(50% + 120px)');
        expect(box.getAttribute('style')).toContain('30px');
        expect(component).toBeDefined();
    });

    test('double or cancel once the cube is clicked; nothing before', async () => {
        open({ side: 0, kind: 'cube', position: opening });
        const { queryByTestId, getByTestId } = render(DuelBoardPrompt);
        await tick();
        expect(queryByTestId('duel-board-prompt')).toBeNull();
        duelBoardStore.set({ prompt: 'double' });
        await tick();
        await fireEvent.click(getByTestId('duel-cancel-double'));
        expect(get(duelBoardStore).prompt).toBeNull();
        expect(PlayDuel).not.toHaveBeenCalled();
    });

    test('a finished move rings the dice with a halo, no button, nothing written on the board', async () => {
        open({ side: 0, kind: 'move', position: opening });
        quizPlayStore.set(newPlay(opening, plays));
        const { queryByTestId, getByTestId, container } = render(DuelBoardPrompt, { props: { dice: { dx: 10, dy: -20, w: 90, h: 50 } } });
        await tick();
        expect(queryByTestId('duel-dice-halo')).toBeNull();
        duelBoardPress({ kind: 'point', point: 8 });
        duelBoardPress({ kind: 'point', point: 6 });
        await tick();
        const halo = getByTestId('duel-dice-halo');
        expect(halo.getAttribute('style')).toContain('calc(50% + 10px)');
        expect(halo.getAttribute('style')).toContain('width: 90px');
        expect(halo.getAttribute('title')).toBe('Validate the move (Enter, or click the dice)');
        expect(queryByTestId('duel-validate')).toBeNull();
        expect(queryByTestId('duel-board-prompt')).toBeNull();
        expect(container.textContent?.trim()).toBe('');
        await fireEvent.click(halo);
        expect(PlayDuel).toHaveBeenCalledWith(4, 7, expect.objectContaining({ side: 0, kind: 'move' }));
    });

    test('take and pass go the moment one is clicked, before the Bot answers', async () => {
        open({ side: 0, kind: 'answer', position: opening });
        /** @type {(v: any) => void} */
        let answer = () => {};
        vi.mocked(PlayDuel).mockReturnValueOnce(/** @type {any} */ (new Promise((resolve) => (answer = resolve))));
        const { queryByTestId, getByTestId } = render(DuelBoardPrompt);
        await tick();
        await fireEvent.click(getByTestId('duel-take'));
        await tick();
        expect(queryByTestId('duel-board-prompt')).toBeNull();
        answer(null);
    });

    test('the outline goes the moment the move is validated, before the Bot answers', async () => {
        open({ side: 0, kind: 'move', position: opening });
        quizPlayStore.set(newPlay(opening, plays));
        /** @type {(v: any) => void} */
        let answer = () => {};
        vi.mocked(PlayDuel).mockReturnValueOnce(/** @type {any} */ (new Promise((resolve) => (answer = resolve))));
        const { queryByTestId, getByTestId } = render(DuelBoardPrompt);
        duelBoardPress({ kind: 'point', point: 8 });
        duelBoardPress({ kind: 'point', point: 6 });
        await tick();
        await fireEvent.click(getByTestId('duel-dice-halo'));
        await tick();
        expect(queryByTestId('duel-dice-halo')).toBeNull();
        answer(null);
    });
});

describe('the tab and library keys during a Duel', () => {
    test('reach their handler, which refuses with a message instead of swallowing them', () => {
        open({ side: 0, kind: 'move', position: opening });
        const key = (/** @type {KeyboardEventInit} */ init) => new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init });
        expect(duelKeyGuard(key({ key: 'PageDown', ctrlKey: true, shiftKey: true }))).toBe(false);
        expect(duelKeyGuard(key({ key: 'PageUp', ctrlKey: true }))).toBe(false);
        expect(duelKeyGuard(key({ key: 'PageDown' }))).toBe(true);
    });
});
