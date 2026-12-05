import { describe, test, expect, vi } from 'vitest';

vi.mock('../../wailsjs/go/gui/App.js', () => ({ CopyImageToClipboard: vi.fn() }));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({ ClipboardSetText: vi.fn() }));
vi.mock('../services/databaseService.js', () => ({ setStatusBarMessage: vi.fn() }));

import { THEMES, THEME_NAMES, THEME_SYSTEM, applyThemeTokens, marksForBoard } from '../utils/themes.js';
import { exportPalette, boardRecolour, colourKey } from '../utils/exportPalette.js';
const { analysisStripLayout } = await import('../services/clipboardService.js');

const NAMED = THEME_NAMES.filter((n) => n !== THEME_SYSTEM);
const LIGHT = { board: THEMES.light.board, marks: marksForBoard(THEMES.light.marks, THEMES.light.board) };

describe("la palette d'une image exportée", () => {
    test.each(NAMED)('est celle du thème affiché (%s)', (name) => {
        applyThemeTokens(name);
        const p = exportPalette();
        expect([p.page, p.surface, p.text, p.played, p.primary]).toEqual(['--color-page', '--color-surface', '--color-text', '--color-played', '--color-primary'].map((k) => THEMES[name].ui[k]));
    });

    // A colour shared by two areas on screen (Contrast's white ground, points and checkers) is
    // one colour in the image too, the larger area's; an area with its own colour keeps its own.
    test.each(NAMED)('en fond clair, chaque surface distincte du plateau %s devient la sienne', (name) => {
        const { board, marks } = THEMES[name];
        const map = boardRecolour(board, marksForBoard(marks, board), LIGHT);
        const areas = ['background', 'point1', 'point2', 'checker1', 'checker2'];
        for (const key of areas) {
            const shared = areas.some((other) => other !== key && board[other] === board[key]);
            const expected = shared ? LIGHT.board[/** @type {string} */ (areas.find((other) => board[other] === board[key]))] : LIGHT.board[key];
            expect(map.get(/** @type {string} */ (colourKey(board[key]))), key).toBe(expected);
        }
    });

    test('reconnaît une couleur calculée comme sa forme hexadécimale', () => {
        expect(colourKey('rgb(51, 51, 51)')).toBe(colourKey('#333333'));
        expect(colourKey('rgba(51, 51, 51, 0.5)')).toBeNull();
    });
});

// Text 7 px a glyph: enough to lay a strip out without a real font.
function measuringContext() {
    return /** @type {CanvasRenderingContext2D} */ (/** @type {unknown} */ ({ font: '', measureText: (/** @type {string} */ s) => ({ width: 7 * String(s).length }) }));
}

const moves = Array.from({ length: 8 }, (_, i) => ({ move: `24/${20 - i} 13/${10 - i}`, equity: 0.2 - i / 50, equityError: -i / 50, analysisDepth: '4-ply', analysisEngine: 'XG' }));

describe("la bande d'analyse", () => {
    test('suit la largeur du plateau, marges comprises', () => {
        const ctx = measuringContext();
        const narrow = analysisStripLayout(ctx, { analysis: { checkerAnalysis: { moves } }, position: {}, width: 300 });
        const wide = analysisStripLayout(ctx, { analysis: { checkerAnalysis: { moves } }, position: {}, width: 1200 });
        // Six candidates and a header: the narrow board shrinks the font, hence the rows.
        expect(must(wide).height).toBeGreaterThan(must(narrow).height);
        expect(analysisStripLayout(ctx, { analysis: {}, position: {}, width: 600 })).toBeNull();
    });
});

/** @template T @param {T | null | undefined} v @returns {T} */
function must(v) {
    if (v == null) throw new Error('expected a value');
    return v;
}
