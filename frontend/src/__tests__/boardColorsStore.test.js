import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

const GetBoardColors = vi.fn();
const SaveBoardColors = vi.fn(() => Promise.resolve(undefined));

vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetBoardColors: (/** @type {any[]} */ ...args) => GetBoardColors(...args),
    SaveBoardColors: (/** @type {any[]} */ ...args) => SaveBoardColors(...args)
}));

import { THEMES } from '../utils/themes.js';
import { applyBoardPalette, boardColorsStore, DEFAULT_BOARD_COLORS, initBoardColors, setBoardColor, resetBoardColors } from '../stores/boardColorsStore.js';

describe('boardColorsStore', () => {
    beforeEach(() => {
        GetBoardColors.mockReset();
        SaveBoardColors.mockClear();
        boardColorsStore.set({ ...DEFAULT_BOARD_COLORS });
    });

    test('defaults match the historical palette', () => {
        expect(DEFAULT_BOARD_COLORS.background).toBe('#f0f0f0');
        expect(DEFAULT_BOARD_COLORS.checker2).toBe('#ffffff');
    });

    test('initBoardColors loads persisted colours', async () => {
        GetBoardColors.mockResolvedValueOnce({ ...DEFAULT_BOARD_COLORS, background: '#000000' });
        await initBoardColors();
        expect(get(boardColorsStore).background).toBe('#000000');
    });

    test('initBoardColors fills missing/blank fields with defaults', async () => {
        GetBoardColors.mockResolvedValueOnce({ background: '#111111', border: '' });
        await initBoardColors();
        const colors = get(boardColorsStore);
        expect(colors.background).toBe('#111111');
        expect(colors.border).toBe(DEFAULT_BOARD_COLORS.border); // blank -> default
        expect(colors.checker1).toBe(DEFAULT_BOARD_COLORS.checker1); // missing -> default
    });

    test('une palette enregistrée sans les clés nouvelles se charge, sans rien réécrire', async () => {
        const legacy = {
            background: '#101010',
            border: '#202020',
            point1: '#303030',
            point2: '#404040',
            checker1: '#505050',
            checker2: '#606060',
            dice: '#707070',
            diceDot: '#808080',
            cube: '#909090'
        };
        GetBoardColors.mockResolvedValueOnce(legacy);
        await initBoardColors();
        const colors = get(boardColorsStore);
        for (const key of Object.keys(legacy)) expect(colors[key], key).toBe(legacy[key]);
        expect(colors.bar).toBe('#101010');
        expect(colors.outline).toBe('#202020');
        expect(SaveBoardColors).not.toHaveBeenCalled();
    });

    test('la palette enregistrée ne porte jamais les clés de la page', async () => {
        resetBoardColors();
        expect(Object.keys(must(SaveBoardColors.mock.calls[0][0]))).not.toContain('numbers');
        expect(Object.keys(get(boardColorsStore))).not.toContain('shadow');
    });

    test('initBoardColors falls back to defaults on error', async () => {
        GetBoardColors.mockRejectedValueOnce(new Error('boom'));
        await initBoardColors();
        expect(get(boardColorsStore)).toEqual(DEFAULT_BOARD_COLORS);
    });

    test('setBoardColor updates one key and persists the whole palette', () => {
        setBoardColor('checker1', '#ff0000');
        expect(get(boardColorsStore).checker1).toBe('#ff0000');
        expect(SaveBoardColors).toHaveBeenCalledTimes(1);
        expect(must(SaveBoardColors.mock.calls[0][0]).checker1).toBe('#ff0000');
    });

    test('setBoardColor ignores unknown keys', () => {
        setBoardColor('bogus', '#ff0000');
        expect(SaveBoardColors).not.toHaveBeenCalled();
    });

    test('resetBoardColors restores and persists defaults', () => {
        boardColorsStore.set({ ...DEFAULT_BOARD_COLORS, background: '#123456' });
        resetBoardColors();
        expect(get(boardColorsStore)).toEqual(DEFAULT_BOARD_COLORS);
        const persisted = { ...DEFAULT_BOARD_COLORS };
        delete (/** @type {any} */ (persisted).bar);
        delete (/** @type {any} */ (persisted).outline);
        expect(SaveBoardColors).toHaveBeenCalledWith(persisted);
    });

    test("la barre et le contour suivent le fond et la bordure tant qu'ils ne sont pas réglés, sans être enregistrés", () => {
        applyBoardPalette({});
        SaveBoardColors.mockClear();
        setBoardColor('background', '#111111');
        setBoardColor('border', '#222222');
        expect(get(boardColorsStore).bar).toBe('#111111');
        expect(get(boardColorsStore).outline).toBe('#222222');
        const saved = must(SaveBoardColors.mock.calls.at(-1))[0];
        expect(Object.keys(saved)).not.toContain('bar');
        expect(Object.keys(saved)).not.toContain('outline');
    });

    test('une barre réglée est enregistrée et ne suit plus le fond ; Réinitialiser rend le suivi', () => {
        applyBoardPalette({});
        setBoardColor('bar', '#abcdef');
        setBoardColor('background', '#111111');
        expect(get(boardColorsStore).bar).toBe('#abcdef');
        expect(must(SaveBoardColors.mock.calls.at(-1))[0].bar).toBe('#abcdef');
        expect(Object.keys(must(SaveBoardColors.mock.calls.at(-1))[0])).not.toContain('outline');
        resetBoardColors();
        setBoardColor('background', '#222222');
        expect(get(boardColorsStore).bar).toBe('#222222');
        expect(Object.keys(must(SaveBoardColors.mock.calls.at(-1))[0])).not.toContain('bar');
    });

    test.each(['dark', 'night', 'contrast'])('le thème %s ne fige ni la barre ni le contour, avant comme après redémarrage', async (name) => {
        const board = /** @type {any} */ (THEMES)[name]?.board ?? THEMES.light.board;
        applyBoardPalette(board);
        expect(Object.keys(must(SaveBoardColors.mock.calls.at(-1))[0])).not.toContain('bar');
        setBoardColor('background', '#123456');
        setBoardColor('border', '#654321');
        expect(get(boardColorsStore).bar).toBe('#123456');
        expect(get(boardColorsStore).outline).toBe('#654321');
        const saved = must(SaveBoardColors.mock.calls.at(-1))[0];
        expect(Object.keys(saved)).not.toContain('bar');
        expect(Object.keys(saved)).not.toContain('outline');
        GetBoardColors.mockResolvedValueOnce(saved);
        await initBoardColors();
        setBoardColor('background', '#abcdef');
        expect(get(boardColorsStore).bar).toBe('#abcdef');
    });
});
