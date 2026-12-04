import { writable, get } from 'svelte/store';
import { GetTheme, SaveTheme } from '../../wailsjs/go/main/Config.js';
import { applyThemeTokens, applyMarkTokens, marksForBoard, THEMES, THEME_SYSTEM, THEME_NAMES } from '../utils/themes.js';
import { applyBoardPalette, boardColorsStore, useThemeBoard } from './boardColorsStore.js';
import { setBoardMarks, setPageInk } from '../utils/boardScene.js';
import { logger } from '../utils/logger.js';

// Le thème nommé courant. `system` par défaut : un outil
// n'impose pas son clair ou son sombre à un bureau qui a déjà tranché.
export const themeStore = writable(THEME_SYSTEM);

/**
 * Applique un thème : jetons de l'interface, puis palette du plateau. `withBoard` à false (au
 * démarrage) laisse primer la palette persistée de l'utilisateur.
 * @param {string} name
 * @param {{withBoard?: boolean}} [opts]
 */
export function applyTheme(name, { withBoard = true } = {}) {
    const theme = applyThemeTokens(name);
    themeMarks = theme.marks;
    themePageInk = theme.ui['--color-text'];
    if (withBoard) applyBoardPalette(theme.board);
    syncBoardMarks();
    return theme;
}

/**
 * Les marques posées sur le plateau, liseré compris. Le plateau ne les tient pas de sa palette :
 * il s'abonne ici pour se redessiner quand le thème ou le bureau change en cours de session.
 */
export const boardMarksStore = writable(THEMES.light.marks);

// L'encre des numéros de points, posés sur la page : celle du texte du thème, jamais la palette.
let themePageInk = THEMES.light.ui['--color-text'];

/** @type {import('../utils/themes.js').BoardMarks} */
let themeMarks = THEMES.light.marks;

// The halo is taken from the board actually shown, which may be the user's palette rather than
// the theme's: so it is recomputed whenever either changes.
function syncBoardMarks() {
    const marks = marksForBoard(themeMarks, get(boardColorsStore));
    setBoardMarks(marks);
    setPageInk(themePageInk);
    if (typeof document !== 'undefined') applyMarkTokens(marks);
    boardMarksStore.set(marks);
}
boardColorsStore.subscribe(() => syncBoardMarks());

/**
 * Charge le thème persisté et l'applique, sans toucher à la palette réglée ; à appeler avant
 * `initBoardColors`, qui compare la palette enregistrée à ce que donne le thème.
 */
export async function initTheme() {
    let name = THEME_SYSTEM;
    try {
        name = (await GetTheme()) || THEME_SYSTEM;
    } catch (err) {
        logger.error('could not read the theme:', err);
    }
    if (!THEME_NAMES.includes(name)) name = THEME_SYSTEM;
    themeStore.set(name);
    // Sans la palette : celle que l'utilisateur a réglée est déjà chargée par
    // initBoardColors, et la réécrire au démarrage effacerait son travail à
    // chaque lancement.
    // La barre et le contour que l'utilisateur n'a pas réglés suivent tout de même le thème.
    useThemeBoard(applyTheme(name, { withBoard: false }).board);

    // `system` suit le bureau, y compris quand il change en cours de session.
    if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
        const query = window.matchMedia('(prefers-color-scheme: dark)');
        const listener = () => {
            if (get(themeStore) === THEME_SYSTEM) useThemeBoard(applyTheme(THEME_SYSTEM, { withBoard: false }).board);
        };
        if (typeof query.addEventListener === 'function') query.addEventListener('change', listener);
    }
}

/** Choisit un thème : l'applique, palette comprise, et le persiste. */
export async function setTheme(/** @type {string} */ name) {
    if (!THEME_NAMES.includes(name)) return;
    themeStore.set(name);
    applyTheme(name);
    try {
        await SaveTheme(name);
    } catch (err) {
        logger.error('could not save the theme:', err);
    }
}
