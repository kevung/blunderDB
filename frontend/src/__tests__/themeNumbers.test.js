// L'encre des numéros de points suit le thème de la page, jamais la palette du plateau ; le
// diagramme de rapport garde l'encre de son fond fixe, l'export d'image la palette qu'il peint.
import { describe, test, expect, vi } from 'vitest';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetBoardColors: vi.fn(),
    SaveBoardColors: vi.fn(() => Promise.resolve(undefined)),
    GetTheme: vi.fn(),
    SaveTheme: vi.fn(() => Promise.resolve(undefined)),
    GetImageExport: vi.fn(),
    SaveImageExport: vi.fn(() => Promise.resolve(undefined))
}));

import { applyTheme } from '../stores/themeStore.js';
import { THEMES } from '../utils/themes.js';
import { drawLabels, PAGE_TEXT_CLASS } from '../utils/boardScene.js';
import { boardMetrics } from '../utils/boardGeometry.js';
import { defaultBoardConfig } from '../utils/boardConfig.js';
import { renderPositionSVG } from '../services/diagramService.js';
import { BOARD_BACKGROUND, BOARD_PAGE_INK, snapshotBoardSVG } from '../services/boardSnapshot.js';

/** @param {any} cfg */
function numberFills(cfg) {
    /** @type {string[]} */
    const fills = [];
    const two = {
        makeText: () => ({
            set fill(/** @type {string} */ v) {
                fills.push(v);
            },
            set className(/** @type {string} */ v) {
                expect(v).toBe(PAGE_TEXT_CLASS);
            }
        })
    };
    drawLabels(/** @type {any} */ (two), boardMetrics(600, 400, 0.75), cfg, false);
    return fills;
}

describe("l'encre des numéros", () => {
    test('suit le thème appliqué, sous les huit thèmes, palette persistée ou non', () => {
        for (const [name, theme] of Object.entries(THEMES)) {
            applyTheme(name, { withBoard: false });
            const fills = numberFills(defaultBoardConfig());
            expect(new Set(fills), name).toEqual(new Set([theme.ui['--color-text']]));
        }
    });

    test('un rendu qui impose son encre ne suit pas le thème', () => {
        applyTheme('dark', { withBoard: false });
        expect(new Set(numberFills({ ...defaultBoardConfig(), pageInk: '#123456' }))).toEqual(new Set(['#123456']));
    });

    test('le diagramme garde l’encre de son fond sous un thème sombre', () => {
        applyTheme('night', { withBoard: false });
        const svg = renderPositionSVG(
            /** @type {any} */ ({
                board: { points: Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 })), bearoff: [0, 0] },
                cube: { owner: -1, value: 0 },
                dice: [0, 0],
                score: [0, 0],
                player_on_roll: 0,
                decision_type: 0
            })
        );
        expect(svg).toContain(BOARD_PAGE_INK);
        expect(svg).toContain(PAGE_TEXT_CLASS);
    });
});

/** @param {string} svg @param {string} hex the fill, whether serialised as hex or rgb() */
function hasFill(svg, hex) {
    const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
    return svg.includes(`fill: ${hex}`) || svg.includes(`fill: rgb(${r}, ${g}, ${b})`);
}

test("l'export d'image a la palette de l'écran : fond de page et encre du texte du thème", () => {
    applyTheme('night', { withBoard: false });
    document.body.innerHTML = `<div id="backgammon-board"><svg width="10" height="10"><text class="${PAGE_TEXT_CLASS}" style="fill: rgb(230, 230, 230)">7</text></svg></div>`;
    const snapshot = /** @type {any} */ (snapshotBoardSVG());
    expect(snapshot.background).toBe(THEMES.night.ui['--color-page']);
    expect(snapshot.svg).toContain(THEMES.night.ui['--color-page']);
    expect(hasFill(snapshot.svg, THEMES.night.ui['--color-text'])).toBe(true);
    expect(snapshot.svg).not.toContain(BOARD_BACKGROUND);
});

test("en fond clair, plateau, pourtour et bande prennent le thème clair, quel que soit l'écran", async () => {
    applyTheme('night');
    const { imageExportStore, imageExportLook } = await import('../services/imageExportSetting.js');
    const { boardColorsStore } = await import('../stores/boardColorsStore.js');
    const onScreen = get(boardColorsStore).checker1;
    imageExportStore.set('light');
    document.body.innerHTML = `<div id="backgammon-board"><svg width="10" height="10"><circle style="fill: ${onScreen}"></circle><text class="${PAGE_TEXT_CLASS}" style="fill: rgb(230, 230, 230)">7</text></svg></div>`;
    const look = imageExportLook();
    const snapshot = /** @type {any} */ (snapshotBoardSVG(look));
    expect(look.palette.surface).toBe(THEMES.light.ui['--color-surface']);
    expect(snapshot.background).toBe(THEMES.light.ui['--color-page']);
    expect(hasFill(snapshot.svg, THEMES.light.board.checker1)).toBe(true);
    expect(hasFill(snapshot.svg, THEMES.light.ui['--color-text'])).toBe(true);
    imageExportStore.set('screen');
});
