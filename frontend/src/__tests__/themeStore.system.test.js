// Le thème `system` suit le bureau en cours de session : la barre et le contour que l'utilisateur
// n'a pas réglés suivent alors le thème résolu, comme ils le feraient après un redémarrage.
import { describe, test, expect, vi } from 'vitest';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetBoardColors: vi.fn(() => Promise.resolve({})),
    SaveBoardColors: vi.fn(() => Promise.resolve(undefined)),
    GetTheme: vi.fn(() => Promise.resolve('system')),
    SaveTheme: vi.fn(() => Promise.resolve(undefined))
}));

import { initTheme } from '../stores/themeStore.js';
import { boardColorsStore, initBoardColors } from '../stores/boardColorsStore.js';
import { THEMES } from '../utils/themes.js';

describe('thème system', () => {
    test('le contour non réglé suit le thème du bureau quand il bascule', async () => {
        let dark = true;
        /** @type {Array<() => void>} */
        const listeners = [];
        window.matchMedia = /** @type {any} */ (
            vi.fn(() => ({
                get matches() {
                    return dark;
                },
                addEventListener: (/** @type {string} */ _type, /** @type {() => void} */ fn) => listeners.push(fn)
            }))
        );
        await initTheme();
        await initBoardColors();
        expect(THEMES.dark.board.outline).not.toBe(THEMES.dark.board.border);
        expect(get(boardColorsStore).outline).toBe(THEMES.dark.board.outline);

        dark = false;
        for (const fn of listeners) fn();
        // La palette affichée est celle de l'utilisateur (ici celle par défaut) : son contour suit sa bordure.
        expect(get(boardColorsStore).outline).toBe(get(boardColorsStore).border);
    });
});
