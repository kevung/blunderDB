// Sous `system`, le plateau suit le thème résolu par le bureau : une palette enregistrée qui est
// celle d'un thème choisi auparavant ne le fige pas ; seules les couleurs réglées par
// l'utilisateur dans l'onglet Couleurs priment.
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

const persisted = /** @type {{ value: any }} */ ({ value: {} });
const SaveBoardColors = vi.fn((/** @type {any} */ colors) => {
    persisted.value = JSON.parse(JSON.stringify(colors));
    return Promise.resolve(undefined);
});

vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetBoardColors: vi.fn(() => Promise.resolve(persisted.value)),
    SaveBoardColors: (/** @type {any} */ colors) => SaveBoardColors(colors),
    GetTheme: vi.fn(() => Promise.resolve('system')),
    SaveTheme: vi.fn(() => Promise.resolve(undefined))
}));

import { initTheme, setTheme, boardMarksStore } from '../stores/themeStore.js';
import { boardColorsStore, initBoardColors, resetBoardColors, setBoardColor } from '../stores/boardColorsStore.js';
import { THEMES, marksForBoard } from '../utils/themes.js';

/** @param {Record<string, string>} board */
const withoutDerived = (board) => Object.fromEntries(Object.entries(board).filter(([key]) => key !== 'bar' && key !== 'outline'));

let dark = false;
/** @type {Array<() => void>} */
let listeners = [];

function desktop(/** @type {boolean} */ isDark) {
    dark = isDark;
    for (const fn of listeners) fn();
}

async function boot() {
    await initTheme();
    await initBoardColors();
}

describe('plateau sous le thème system', () => {
    beforeEach(() => {
        dark = false;
        listeners = [];
        window.matchMedia = /** @type {any} */ (
            vi.fn(() => ({
                get matches() {
                    return dark;
                },
                addEventListener: (/** @type {string} */ _type, /** @type {() => void} */ fn) => listeners.push(fn)
            }))
        );
        persisted.value = {};
        SaveBoardColors.mockClear();
    });

    test('bureau clair et palette Graphite enregistrée : plateau clair', async () => {
        persisted.value = withoutDerived(THEMES.dark.board);
        await boot();
        expect(get(boardColorsStore)).toEqual(THEMES.light.board);
    });

    test('la bascule du bureau entraîne le plateau', async () => {
        persisted.value = withoutDerived(THEMES.dark.board);
        await boot();
        desktop(true);
        expect(get(boardColorsStore)).toEqual(THEMES.dark.board);
        desktop(false);
        expect(get(boardColorsStore)).toEqual(THEMES.light.board);
    });

    test('les marques suivent le plateau affiché à chaque bascule', async () => {
        await boot();
        expect(get(boardMarksStore)).toEqual(marksForBoard(THEMES.light.marks, THEMES.light.board));
        desktop(true);
        expect(get(boardMarksStore)).toEqual(marksForBoard(THEMES.dark.marks, THEMES.dark.board));
    });

    test("une couleur réglée par l'utilisateur survit aux thèmes, aux bascules et au redémarrage", async () => {
        await boot();
        setBoardColor('checker1', '#c01020');
        await setTheme('night');
        expect(get(boardColorsStore)).toEqual({ ...THEMES.night.board, checker1: '#c01020' });
        await setTheme('system');
        desktop(true);
        expect(get(boardColorsStore)).toEqual({ ...THEMES.dark.board, checker1: '#c01020' });
        desktop(false);
        expect(get(boardColorsStore)).toEqual({ ...THEMES.light.board, checker1: '#c01020' });
        // Redémarrage, bureau sombre.
        dark = true;
        boardColorsStore.set(/** @type {any} */ ({ ...THEMES.light.board }));
        await boot();
        expect(get(boardColorsStore)).toEqual({ ...THEMES.dark.board, checker1: '#c01020' });
    });

    test('réinitialiser rend le plateau du thème résolu', async () => {
        await boot();
        setBoardColor('background', '#123456');
        desktop(true);
        resetBoardColors();
        expect(get(boardColorsStore)).toEqual(THEMES.dark.board);
        desktop(false);
        expect(get(boardColorsStore)).toEqual(THEMES.light.board);
    });

    test('ancienne config : palette Graphite dont une couleur a été changée, seule celle-ci reste', async () => {
        persisted.value = { ...withoutDerived(THEMES.dark.board), point1: '#7f2b2b' };
        await boot();
        expect(get(boardColorsStore)).toEqual({ ...THEMES.light.board, point1: '#7f2b2b' });
        desktop(true);
        expect(get(boardColorsStore)).toEqual({ ...THEMES.dark.board, point1: '#7f2b2b' });
    });
});
