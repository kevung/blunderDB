import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { get } from 'svelte/store';

// The board reads the source orientation of the position on screen from the library as it moves,
// so a pasted position is drawn as its source drew it when the board comes back to it, in this
// session or the next; a position without one follows the preference. Only where the
// player-on-roll side applies: a match reads nothing.

/** @type {Record<number, string>} what the library holds */
let stored = {};
const SourceMoverSide = vi.fn(async (/** @type {number} */ id) => stored[id] ?? '');
const SetSourceMoverSide = vi.fn(async (/** @type {number} */ id, /** @type {string} */ side) => {
    stored[id] = side;
});
vi.mock('../../wailsjs/go/database/Database.js', () => ({ SourceMoverSide, SetSourceMoverSide }));
vi.mock('../../wailsjs/go/main/Config.js', () => ({ GetPasteOrientation: vi.fn(async () => 'source'), SavePasteOrientation: vi.fn(async () => {}) }));

const { followSourceOrientation, recordSourceOrientation } = await import('../services/sourceOrientation.js');
const { positionStore, matchContextStore } = await import('../stores/positionStore.js');
const { databasePathStore } = await import('../stores/databaseStore.js');
const { statusBarModeStore } = await import('../stores/uiStore.js');
const { moverSideStore, moverSideChosenStore, sourceMoverSideStore } = await import('../stores/boardOrientationStore.js');
const { moverSideShownStore } = await import('../stores/onRollSideStore.js');
const { setPasteOrientation } = await import('../services/pasteOrientationSetting.js');

/** @param {number} id @returns {any} a library position, only what the orientation reads */
const pos = (id) => ({ id, player_on_roll: 0 });
const flush = () => new Promise((resolve) => setTimeout(resolve, 0));
/** @param {number} id */
const show = async (id) => {
    positionStore.set(pos(id));
    await flush();
};

/** @type {() => void} */
let stop;
beforeEach(() => {
    vi.clearAllMocks();
    stored = { 42: 'top' };
    databasePathStore.set(`/tmp/lib-${Math.random()}.db`);
    statusBarModeStore.set('NORMAL');
    matchContextStore.set(/** @type {any} */ ({ isMatchMode: false, movePositions: [] }));
    moverSideStore.set('bottom');
    moverSideChosenStore.set(false);
    sourceMoverSideStore.set(null);
    setPasteOrientation('source');
    positionStore.set(pos(1));
    stop = followSourceOrientation();
});
afterEach(() => stop());

describe('the source orientation follows the position on screen', () => {
    test('a round trip finds the orientation again, read once from the library', async () => {
        await show(42);
        expect(get(moverSideShownStore)).toBe('top');
        await show(43);
        expect(get(moverSideShownStore), 'a position without one: the preference').toBe('bottom');
        await show(42);
        expect(get(moverSideShownStore)).toBe('top');
        expect(SourceMoverSide.mock.calls.filter(([id]) => id === 42)).toHaveLength(1);
    });

    test('a paste recorded while the read is on its way is not overwritten by the older read', async () => {
        stored = {};
        positionStore.set(pos(50));
        await recordSourceOrientation(50, 'top');
        await flush();
        expect(get(moverSideShownStore)).toBe('top');
    });

    test('the setting redraws a position read from the library', async () => {
        await show(42);
        setPasteOrientation('mover_bottom');
        expect(get(moverSideShownStore)).toBe('bottom');
        setPasteOrientation('source');
        expect(get(moverSideShownStore)).toBe('top');
    });

    test('a match reads nothing', async () => {
        statusBarModeStore.set('MATCH');
        matchContextStore.set(/** @type {any} */ ({ isMatchMode: true, movePositions: [{ player_on_roll: 0 }], currentIndex: 0 }));
        await show(42);
        expect(SourceMoverSide).not.toHaveBeenCalledWith(42);
    });
});
