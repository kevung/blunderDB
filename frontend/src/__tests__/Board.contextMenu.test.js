/**
 * Board.contextMenu.test.js
 *
 * Right-clicking the board offers "Evaluate this position" (which opens the
 * Eval panel on the position the board is showing instead of the panel's
 * default bearoff), plus the small ergonomics batch added for #215: evaluate
 * the mirror, copy the board image with its analysis, open a new view, and —
 * only once the position has a database id — add it to an Anki deck. The
 * actions come from actionCatalog.js, grouped in submenus. In EDIT and EVAL
 * the menu leads with the two resets (clear, starting position);
 * during a play in progress it leads with the play's own reset.
 *
 * two.js is mocked exactly as in Board.redraw.test.js — the drawing backend is
 * irrelevant here, only the contextmenu handler and the menu it renders are.
 */

import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, screen } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';

vi.mock('two.js', () => {
    function makeFakeShape() {
        return { translation: { set: () => {} } };
    }
    class FakeTwo {
        constructor(/** @type {Record<string, unknown>} */ params) {
            this.width = params?.width ?? 0;
            this.height = params?.height ?? 0;
            this.renderer = { setSize: vi.fn() };
            this.clear = vi.fn();
            this.update = vi.fn();
        }
        appendTo() {
            return this;
        }
        makeGroup() {
            return { children: [], add: () => {}, remove: () => {} };
        }
        makeText() {
            return makeFakeShape();
        }
        makeCircle() {
            return makeFakeShape();
        }
        makeRectangle() {
            return makeFakeShape();
        }
        makeLine() {
            return makeFakeShape();
        }
        makePath() {
            return makeFakeShape();
        }
    }
    return { default: FakeTwo };
});

vi.mock('../services/positionService.js', () => ({ sendPositionToEval: vi.fn() }));
vi.mock('../services/clipboardService.js', () => ({ copyBoardWithAnalysisImage: vi.fn() }));
vi.mock('../services/ankiService.js', () => ({
    loadDecks: vi.fn(() => Promise.resolve()),
    addPositionToDeck: vi.fn(() => Promise.resolve(true))
}));

import { sendPositionToEval } from '../services/positionService.js';
import { copyBoardWithAnalysisImage } from '../services/clipboardService.js';
import * as anki from '../services/ankiService.js';
import Board from '../components/Board.svelte';
import { positionStore, emptyPosition } from '../stores/positionStore.js';
import { statusBarModeStore, statusBarTextStore } from '../stores/uiStore.js';
import { ankiDecksStore } from '../stores/ankiStore.js';
import { viewStore } from '../stores/viewStore.js';
import { quizPlayStore } from '../stores/quizPlayStore.js';
import { newPlay } from '../services/quizPlay.js';
import { resetBoardPlay } from '../services/transcriptionPlay.js';
import { applyStartingCheckers } from '../utils/boardInteractions.js';
import { moverSideShownStore } from '../stores/onRollSideStore.js';
import { boardOrientationStore, moverSideStore, moverSideChosenStore, sourceMoverSideStore } from '../stores/boardOrientationStore.js';
import { databasePathStore } from '../stores/databaseStore.js';

/** Mount the board and right-click its canvas. */
async function rightClickBoard() {
    render(Board);
    await tick();
    await tick();
    const canvas = document.getElementById('backgammon-board');
    const event = new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 120, clientY: 80 });
    must(canvas).dispatchEvent(event);
    await tick();
    return event;
}

/** Opens one group's submenu, as a click on it does. @param {string} name */
async function openGroup(name) {
    screen.getByRole('menuitem', { name: new RegExp(`^${name}`) }).click();
    await tick();
}

describe('Board context menu', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        const pos = emptyPosition();
        pos.id = 42;
        positionStore.set(pos);
        statusBarModeStore.set('NORMAL');
        ankiDecksStore.set([]);
    });

    afterEach(() => {
        cleanup();
        statusBarModeStore.set('NORMAL');
        ankiDecksStore.set([]);
    });

    test('offers "evaluate this position" in NORMAL mode and hands the board to the Eval panel', async () => {
        const event = await rightClickBoard();

        expect(event.defaultPrevented, 'the native menu never shows').toBe(true);
        const item = screen.getByRole('menuitem', { name: 'Evaluate this position' });
        item.click();

        expect(sendPositionToEval).toHaveBeenCalledTimes(1);
        expect(vi.mocked(sendPositionToEval).mock.calls[0][0].id).toBe(42);
    });

    test('offers "evaluate the mirror of this position", sending the mirrored board', async () => {
        await rightClickBoard();
        await openGroup('Analyze');

        screen.getByRole('menuitem', { name: 'Evaluate the mirror of this position' }).click();

        expect(sendPositionToEval).toHaveBeenCalledTimes(1);
        const sent = vi.mocked(sendPositionToEval).mock.calls[0][0];
        // player_on_roll flips under mirroring; the position stays the one on
        // screen (id preserved) but the checkers are swapped.
        expect(sent.player_on_roll).toBe(1);
    });

    test('offers "copy the board image with the analysis"', async () => {
        await rightClickBoard();
        await openGroup('Copy / share');

        screen.getByRole('menuitem', { name: 'Copy the board image with the analysis' }).click();

        expect(copyBoardWithAnalysisImage).toHaveBeenCalledTimes(1);
    });

    test('offers "new view", which opens another view', async () => {
        const addView = vi.spyOn(viewStore, 'addView');

        await rightClickBoard();
        await openGroup('Navigate');
        screen.getByRole('menuitem', { name: 'New view' }).click();

        expect(addView).toHaveBeenCalledTimes(1);
    });

    test('does not offer an Anki deck when the position has no database id (scratch board)', async () => {
        const pos = emptyPosition();
        pos.id = 0;
        positionStore.set(pos);
        ankiDecksStore.set([{ id: 7, name: 'Openings' }]);

        await rightClickBoard();
        if (screen.queryByRole('menuitem', { name: /^Train/ })) await openGroup('Train');

        expect(screen.queryByRole('menuitem', { name: /Add to Anki deck/ })).toBeNull();
        expect(anki.loadDecks).not.toHaveBeenCalled();
    });

    test('offers each already-loaded Anki deck, and adds the position to it on click', async () => {
        ankiDecksStore.set([{ id: 7, name: 'Openings' }]);

        await rightClickBoard();
        await openGroup('Train');
        const deckItem = screen.getByRole('menuitem', { name: 'Add to Anki deck: Openings' });
        deckItem.click();
        await tick();

        expect(anki.addPositionToDeck).toHaveBeenCalledWith(7, 42, expect.objectContaining({ path: expect.any(String) }));
        // The status bar holds a deferred i18n descriptor (tMsg), not a
        // resolved string — see i18n/index.js — so check its key/params
        // rather than the rendered text.
        expect(get(statusBarTextStore)).toMatchObject({
            i18nKey: 'status.positionAddedToDeck',
            i18nParams: { deck: 'Openings' }
        });
    });

    test('EDIT: the menu holds the two resets; "clear" blanks the board as Backspace does', async () => {
        statusBarModeStore.set('EDIT');
        positionStore.set(applyStartingCheckers(emptyPosition()));

        const event = await rightClickBoard();

        expect(event.defaultPrevented, 'the native menu is still suppressed').toBe(true);
        expect(
            screen
                .getAllByRole('menuitem')
                .slice(0, 2)
                .map((item) => item.textContent?.trim())
        ).toEqual(['Clear the position', 'Starting position']);
        // The search board is not evaluated: no evaluation is offered on it.
        expect(screen.queryByRole('menuitem', { name: 'Evaluate this position' })).toBeNull();
        screen.getByRole('menuitem', { name: 'Clear the position' }).click();

        const pos = get(positionStore);
        expect(pos.board.points.every((p) => p.checkers === 0)).toBe(true);
        expect(pos.board.bearoff).toEqual([15, 15]);
        expect(pos.score).toEqual([7, 7]);
        expect(pos.dice).toEqual([3, 1]);
    });

    test('EDIT: "starting position" sets the checkers of a new game over the clear', async () => {
        statusBarModeStore.set('EDIT');

        await rightClickBoard();
        screen.getByRole('menuitem', { name: 'Starting position' }).click();

        const pos = get(positionStore);
        expect(pos.board.points[24]).toEqual({ checkers: 2, color: 0 });
        expect(pos.board.points[1]).toEqual({ checkers: 2, color: 1 });
        expect(pos.board.bearoff).toEqual([0, 0]);
        expect(pos.score).toEqual([7, 7]);
        expect(pos.dice).toEqual([3, 1]);
    });

    test("EVAL: the resets keep Eval's money defaults", async () => {
        statusBarModeStore.set('EVAL');

        await rightClickBoard();
        screen.getByRole('menuitem', { name: 'Starting position' }).click();
        let pos = get(positionStore);
        expect(pos.board.points[13]).toEqual({ checkers: 5, color: 0 });
        expect(pos.score).toEqual([-1, -1]);
        expect(pos.dice).toEqual([0, 0]);

        cleanup();
        await rightClickBoard();
        screen.getByRole('menuitem', { name: 'Clear the position' }).click();
        pos = get(positionStore);
        expect(pos.board.points.every((p) => p.checkers === 0)).toBe(true);
        expect(pos.score).toEqual([-1, -1]);
    });

    test('a play in progress: the menu opens with "start over", which resets the play, not the position', async () => {
        const play = { ...newPlay(get(positionStore), []), selected: 6 };
        quizPlayStore.set(play);

        await rightClickBoard();
        screen.getByRole('menuitem', { name: 'Start over' }).click();

        expect(get(quizPlayStore)).toEqual(resetBoardPlay(play, get(positionStore)));
        expect(get(positionStore).id).toBe(42);
        expect(screen.queryByRole('menuitem', { name: 'Clear the position' })).toBeNull();
        quizPlayStore.set(null);
    });
});

describe('Board context menu: the orientation, where Ctrl+Up / Ctrl+Down act', () => {
    beforeEach(() => {
        const pos = emptyPosition();
        pos.id = 42;
        positionStore.set(pos);
        statusBarModeStore.set('NORMAL');
        ankiDecksStore.set([]);
        moverSideStore.set('bottom');
        moverSideChosenStore.set(false);
        sourceMoverSideStore.set(null);
        boardOrientationStore.set('right');
    });

    afterEach(() => {
        cleanup();
        statusBarModeStore.set('NORMAL');
        moverSideStore.set('bottom');
        boardOrientationStore.set('right');
    });

    /** @param {string} name */
    const item = (name) => /** @type {HTMLButtonElement} */ (screen.getByRole('menuitem', { name: new RegExp(`^${name}`) }));

    test('the library: the current sides are disabled, the others set the session preference', async () => {
        await rightClickBoard();
        expect(item('Player on roll at the bottom').disabled).toBe(true);
        expect(item('Bear-off trays on the right').disabled).toBe(true);
        item('Player on roll at the top').click();
        expect(get(moverSideStore)).toBe('top');

        cleanup();
        await rightClickBoard();
        item('Bear-off trays on the left').click();
        expect(get(boardOrientationStore)).toBe('left');
    });

    test('a pasted position shown as its source drew it: the menu wins over the source', async () => {
        sourceMoverSideStore.set({ positionId: 42, path: get(databasePathStore), side: 'top' });
        await rightClickBoard();
        expect(item('Player on roll at the top').disabled, 'the side shown, not the preference').toBe(true);
        item('Player on roll at the bottom').click();
        expect(get(moverSideChosenStore), 'a choice for the session').toBe(true);
        expect(get(moverSideShownStore)).toBe('bottom');
        expect(get(sourceMoverSideStore)?.side, 'the source orientation is kept').toBe('top');
    });

    test.each([['EDIT'], ['EVAL']])('%s: no orientation item, the right button keeps editing', async (mode) => {
        statusBarModeStore.set(mode);
        await rightClickBoard();
        expect(screen.queryByRole('menuitem', { name: /^Player on roll/ })).toBeNull();
        expect(screen.queryByRole('menuitem', { name: /^Bear-off trays/ })).toBeNull();
    });
});
