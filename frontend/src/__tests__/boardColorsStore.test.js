import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

const GetBoardColors = vi.fn();
const SaveBoardColors = vi.fn(() => Promise.resolve(undefined));

vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetBoardColors: (/** @type {any[]} */ ...args) => GetBoardColors(...args),
    SaveBoardColors: (/** @type {any[]} */ ...args) => SaveBoardColors(...args)
}));

import { boardColorsStore, DEFAULT_BOARD_COLORS, initBoardColors, setBoardColor, resetBoardColors, setThemeBoardColors } from '../stores/boardColorsStore.js';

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

    test('numéros et ombre absents prennent la valeur du thème, avant ou après le chargement', async () => {
        GetBoardColors.mockResolvedValueOnce({ background: '#111111' });
        await initBoardColors();
        setThemeBoardColors({ numbers: '#e4e4e6', shadow: '#010101' });
        expect(get(boardColorsStore).numbers).toBe('#e4e4e6');
        expect(get(boardColorsStore).shadow).toBe('#010101');
        expect(SaveBoardColors).not.toHaveBeenCalled();
        GetBoardColors.mockResolvedValueOnce({ background: '#111111', numbers: '#abcdef' });
        await initBoardColors();
        setThemeBoardColors({ numbers: '#e4e4e6' });
        expect(get(boardColorsStore).numbers).toBe('#abcdef');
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
        expect(SaveBoardColors).toHaveBeenCalledWith(DEFAULT_BOARD_COLORS);
    });
});
