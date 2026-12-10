/**
 * The diagrams drawn in the board's place — the in-place swap with another library and the
 * frozen pane of the split screen — draw a library position with the main board's orientation:
 * the player on roll at the top after CTRL-HAUT, at the bottom after CTRL-BAS.
 */
import { describe, test, expect, vi, afterEach, beforeEach } from 'vitest';
import { render, cleanup } from '@testing-library/svelte';
import { tick } from 'svelte';

const draw = vi.hoisted(() => ({ renderPositionSVG: vi.fn(() => '<svg></svg>') }));
vi.mock('../services/diagramService.js', () => draw);

const app = vi.hoisted(() => ({ ViewerSteps: vi.fn(), ViewerShow: vi.fn() }));
vi.mock('../../wailsjs/go/gui/App.js', () => app);

import ElsewhereSwap from '../components/ElsewhereSwap.svelte';
import SplitViewer from '../components/SplitViewer.svelte';
import { elsewherePeekStore } from '../stores/elsewhereStore.js';
import { moverSideStore } from '../stores/boardOrientationStore.js';
import { emptyPosition } from '../stores/positionStore.js';

const libraryPosition = () => ({ ...emptyPosition(), id: 5, player_on_roll: 0 });
/** The player on roll of the position last handed to the diagram. */
const drawnOnRoll = () => /** @type {any} */ (draw.renderPositionSVG.mock.calls.at(-1))?.[0]?.player_on_roll;

beforeEach(() => {
    draw.renderPositionSVG.mockClear();
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue(/** @type {DOMRect} */ ({ left: 0, top: 0, width: 400, height: 300 }));
});

afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    elsewherePeekStore.set(null);
    moverSideStore.set('bottom');
    document.body.innerHTML = '';
});

describe('ElsewhereSwap', () => {
    test('draws the other library’s position as the board would: mover on top after CTRL-HAUT', async () => {
        document.body.innerHTML = '<div class="canvas-container"><div id="backgammon-board"></div></div>';
        moverSideStore.set('top');
        render(ElsewhereSwap);
        elsewherePeekStore.set(/** @type {any} */ ({ group: 1, path: '/tmp/other.db', position: libraryPosition(), report: null, pinned: false }));
        await tick();
        await tick();
        expect(drawnOnRoll()).toBe(1);

        moverSideStore.set('bottom');
        await tick();
        expect(drawnOnRoll()).toBe(0);
    });
});

describe('SplitViewer', () => {
    test('the frozen pane follows CTRL-HAUT / CTRL-BAS', async () => {
        /** @type {(entries: any[]) => void} */
        let resized = () => {};
        vi.stubGlobal(
            'ResizeObserver',
            class {
                /** @param {(entries: any[]) => void} cb */
                constructor(cb) {
                    resized = cb;
                }
                observe() {}
                disconnect() {}
            }
        );
        app.ViewerSteps.mockResolvedValue([{ positionId: 5 }]);
        app.ViewerShow.mockResolvedValue({ position: libraryPosition(), analysis: null });
        render(SplitViewer, { props: { group: 1, side: 'right', name: 'other' } });
        await vi.waitFor(() => expect(app.ViewerShow).toHaveBeenCalled());
        await tick();
        resized([{ contentRect: { width: 520, height: 380 } }]);
        await tick();
        expect(drawnOnRoll()).toBe(0);

        moverSideStore.set('top');
        await tick();
        expect(drawnOnRoll()).toBe(1);
        vi.unstubAllGlobals();
    });
});
