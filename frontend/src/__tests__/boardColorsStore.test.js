import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

const GetBoardColors = vi.fn((/** @type {any[]} */ ..._args) => Promise.resolve(/** @type {any} */ (undefined)));
const SaveBoardColors = vi.fn((/** @type {Record<string, string>} */ _colors) => Promise.resolve(undefined));

vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetBoardColors: (/** @type {any[]} */ ...args) => GetBoardColors(...args),
    SaveBoardColors: (/** @type {Record<string, string>} */ colors) => SaveBoardColors(colors)
}));

import { THEMES } from '../utils/themes.js';
import { applyBoardPalette, boardColorsStore, DEFAULT_BOARD_COLORS, initBoardColors, setBoardColor, resetBoardColors, useThemeBoard } from '../stores/boardColorsStore.js';

describe('boardColorsStore', () => {
    beforeEach(() => {
        useThemeBoard({});
        resetBoardColors();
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

    test('une ancienne palette sans les clés nouvelles se charge, ses couleurs tenues pour des réglages et réécrites comme tels', async () => {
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
        for (const key of Object.keys(legacy)) expect(/** @type {Record<string, string>} */ (colors)[key], key).toBe(/** @type {Record<string, string>} */ (legacy)[key]);
        expect(colors.bar).toBe('#101010');
        expect(colors.outline).toBe('#202020');
        expect(must(SaveBoardColors.mock.calls.at(-1))[0]).toEqual({ ...legacy, set: Object.keys(legacy) });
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
        expect(SaveBoardColors).toHaveBeenCalledWith({ ...persisted, set: [] });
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

    test.each(['dark', 'night', 'contrast'])("le thème %s ne fige ni la barre ni le contour, et rien n'en est enregistré", async (name) => {
        const board = /** @type {any} */ (THEMES)[name].board;
        applyBoardPalette(board);
        expect(get(boardColorsStore).bar).toBe(board.bar ?? board.background);
        expect(get(boardColorsStore).outline).toBe(board.outline ?? board.border);
        setBoardColor('background', '#123456');
        const saved = must(SaveBoardColors.mock.calls.at(-1))[0];
        expect(Object.keys(saved)).not.toContain('bar');
        expect(Object.keys(saved)).not.toContain('outline');
        GetBoardColors.mockResolvedValueOnce(saved);
        await initBoardColors();
        setBoardColor('background', '#abcdef');
        expect(get(boardColorsStore).bar).toBe('#abcdef');
    });

    test("une valeur de thème pour la barre ou le contour n'est ni figée ni enregistrée, et ne survit pas au thème", () => {
        const graphite = { ...DEFAULT_BOARD_COLORS, background: '#101010', border: '#16171a', bar: '#101010', outline: '#434549' };
        const reference = { ...DEFAULT_BOARD_COLORS, background: '#f0f0f0', border: '#333333', bar: '#f0f0f0', outline: '#333333' };
        applyBoardPalette(graphite);
        expect(get(boardColorsStore).outline).toBe('#434549');
        expect(Object.keys(must(SaveBoardColors.mock.calls.at(-1))[0])).not.toContain('outline');
        applyBoardPalette(reference);
        expect(get(boardColorsStore).outline).toBe('#333333');
        expect(Object.keys(must(SaveBoardColors.mock.calls.at(-1))[0])).not.toContain('outline');
        applyBoardPalette({ ...reference, border: '#444444', outline: '' });
        expect(get(boardColorsStore).outline).toBe('#444444');
    });

    test("un contour réglé par l'utilisateur survit au changement de thème et à un redémarrage", async () => {
        applyBoardPalette({ ...DEFAULT_BOARD_COLORS, border: '#16171a', outline: '#434549' });
        setBoardColor('outline', '#ff0000');
        applyBoardPalette({ ...DEFAULT_BOARD_COLORS, border: '#333333', outline: '#333333' });
        expect(get(boardColorsStore).outline).toBe('#ff0000');
        const saved = must(SaveBoardColors.mock.calls.at(-1))[0];
        expect(saved.outline).toBe('#ff0000');
        GetBoardColors.mockResolvedValueOnce(saved);
        await initBoardColors();
        setBoardColor('border', '#222222');
        expect(get(boardColorsStore).outline).toBe('#ff0000');
    });

    // Un thème qui distingue le contour de la bordure, comme le tapis clair des plateaux sombres.
    const tapis = { ...DEFAULT_BOARD_COLORS, background: '#2b2d31', border: '#16171a', bar: '#3a3c41', outline: '#434549' };

    test('au redémarrage, la barre et le contour non réglés reprennent la valeur du thème', async () => {
        applyBoardPalette(tapis);
        const saved = must(SaveBoardColors.mock.calls.at(-1))[0];
        expect(Object.keys(saved)).not.toContain('outline');
        boardColorsStore.set({ ...DEFAULT_BOARD_COLORS });
        useThemeBoard({});
        // Ordre du démarrage : le thème, puis la palette enregistrée.
        useThemeBoard(tapis);
        GetBoardColors.mockResolvedValueOnce(saved);
        await initBoardColors();
        expect(get(boardColorsStore).outline).toBe('#434549');
        expect(get(boardColorsStore).bar).toBe('#3a3c41');
        setBoardColor('border', '#000000');
        expect(get(boardColorsStore).outline).toBe('#434549');
        expect(Object.keys(must(SaveBoardColors.mock.calls.at(-1))[0])).not.toContain('outline');
    });

    test('réinitialiser rend la barre et le contour au thème courant', () => {
        applyBoardPalette(tapis);
        setBoardColor('outline', '#ff0000');
        setBoardColor('bar', '#00ff00');
        resetBoardColors();
        expect(get(boardColorsStore).outline).toBe('#434549');
        expect(get(boardColorsStore).bar).toBe('#3a3c41');
        const saved = must(SaveBoardColors.mock.calls.at(-1))[0];
        expect(Object.keys(saved)).not.toContain('outline');
        expect(Object.keys(saved)).not.toContain('bar');
    });

    test("une barre ou un contour enregistrés égaux au thème ne sont pas des réglages de l'utilisateur", async () => {
        useThemeBoard(tapis);
        GetBoardColors.mockResolvedValueOnce({ ...tapis, outline: '#434549', bar: '#ff00ff' });
        await initBoardColors();
        applyBoardPalette({ ...tapis, outline: '#555555' });
        expect(get(boardColorsStore).outline).toBe('#555555');
        expect(get(boardColorsStore).bar).toBe('#ff00ff');
        const saved = must(SaveBoardColors.mock.calls.at(-1))[0];
        expect(Object.keys(saved)).not.toContain('outline');
        expect(saved.bar).toBe('#ff00ff');
    });
});

describe('palettes enregistrées des thèmes remplacés', () => {
    // La palette de Graphite des versions publiées, telle que Config.go la rend (sans barre ni contour).
    const OLD_GRAPHITE = {
        background: '#2a2a2a',
        border: '#8a8a8a',
        point1: '#3d3d3d',
        point2: '#565656',
        checker1: '#111111',
        checker2: '#dcdcdc',
        dice: '#dcdcdc',
        diceDot: '#111111',
        cube: '#dcdcdc'
    };
    const OLD_NIGHT = {
        background: '#3b4a60',
        border: '#0d1219',
        point1: '#5d6f8a',
        point2: '#8395b0',
        checker1: '#0f141c',
        checker2: '#eef3fa',
        dice: '#eef3fa',
        diceDot: '#0f141c',
        cube: '#eef3fa'
    };
    // Enregistrée, la palette du thème n'a ni barre ni contour : ils suivent le thème sans être figés.
    const graphiteBoard = Object.fromEntries(Object.entries(THEMES.dark.board).filter(([key]) => key !== 'bar' && key !== 'outline'));

    beforeEach(() => {
        useThemeBoard({});
        resetBoardColors();
        GetBoardColors.mockReset();
        SaveBoardColors.mockClear();
    });

    test("l'ancienne palette exacte d'un thème cède au plateau du thème courant, et l'enregistre", async () => {
        useThemeBoard(THEMES.dark.board);
        GetBoardColors.mockResolvedValueOnce(OLD_GRAPHITE);
        await initBoardColors();
        expect(get(boardColorsStore)).toEqual(THEMES.dark.board);
        expect(must(SaveBoardColors.mock.calls.at(-1))[0]).toEqual({ ...graphiteBoard, set: [] });
    });

    test('une barre et un contour qui suivent le fond et la bordure sont tolérés, en majuscules aussi', async () => {
        useThemeBoard(THEMES.night.board);
        GetBoardColors.mockResolvedValueOnce({ ...OLD_NIGHT, background: '#3B4A60', bar: '#3b4a60', outline: '#0d1219' });
        await initBoardColors();
        expect(get(boardColorsStore).background).toBe(THEMES.night.board.background);
    });

    test('la migration est idempotente : la palette enregistrée ensuite se charge telle quelle', async () => {
        useThemeBoard(THEMES.dark.board);
        GetBoardColors.mockResolvedValueOnce(OLD_GRAPHITE);
        await initBoardColors();
        const saved = must(SaveBoardColors.mock.calls.at(-1))[0];
        SaveBoardColors.mockClear();
        GetBoardColors.mockResolvedValueOnce(saved);
        await initBoardColors();
        expect(get(boardColorsStore)).toEqual(THEMES.dark.board);
        expect(SaveBoardColors).not.toHaveBeenCalled();
    });

    test("une seule couleur modifiée par l'utilisateur : elle seule reste, le reste suit le thème", async () => {
        useThemeBoard(THEMES.dark.board);
        GetBoardColors.mockResolvedValueOnce({ ...OLD_GRAPHITE, checker1: '#123456' });
        await initBoardColors();
        expect(get(boardColorsStore)).toEqual({ ...THEMES.dark.board, checker1: '#123456' });
        expect(must(SaveBoardColors.mock.calls.at(-1))[0].set).toEqual(['checker1']);
    });

    test("une barre réglée par l'utilisateur : elle seule reste", async () => {
        useThemeBoard(THEMES.dark.board);
        GetBoardColors.mockResolvedValueOnce({ ...OLD_GRAPHITE, bar: '#ff00ff' });
        await initBoardColors();
        expect(get(boardColorsStore)).toEqual({ ...THEMES.dark.board, bar: '#ff00ff' });
        expect(must(SaveBoardColors.mock.calls.at(-1))[0].set).toEqual(['bar']);
    });

    test('une palette entière du thème courant, sans liste de réglages : aucun réglage', async () => {
        useThemeBoard(THEMES.night.board);
        GetBoardColors.mockResolvedValueOnce({ ...THEMES.dark.board });
        await initBoardColors();
        expect(get(boardColorsStore)).toEqual(THEMES.night.board);
    });

    test('la liste des réglages fait foi, même pour une valeur égale à celle d’un thème', async () => {
        useThemeBoard(THEMES.night.board);
        GetBoardColors.mockResolvedValueOnce({ ...THEMES.dark.board, set: ['point1'] });
        await initBoardColors();
        expect(get(boardColorsStore)).toEqual({ ...THEMES.night.board, point1: THEMES.dark.board.point1 });
        expect(SaveBoardColors).not.toHaveBeenCalled();
    });

    test('une config sans palette : le plateau du thème, rien enregistré', async () => {
        useThemeBoard(THEMES.dark.board);
        GetBoardColors.mockResolvedValueOnce(undefined);
        await initBoardColors();
        expect(get(boardColorsStore)).toEqual(THEMES.dark.board);
        expect(SaveBoardColors).not.toHaveBeenCalled();
    });
});
