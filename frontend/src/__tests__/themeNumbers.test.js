// L'encre des numéros de points suit le thème de la page, jamais la palette du plateau ; les
// rendus qui peignent leur propre fond (diagramme, export) gardent l'encre de ce fond.
import { describe, test, expect, vi } from 'vitest';

vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetBoardColors: vi.fn(),
    SaveBoardColors: vi.fn(() => Promise.resolve(undefined)),
    GetTheme: vi.fn(),
    SaveTheme: vi.fn(() => Promise.resolve(undefined))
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

test("l'export d'image repeint les numéros à l'encre de son fond", () => {
    document.body.innerHTML = `<div id="backgammon-board"><svg width="10" height="10"><text class="${PAGE_TEXT_CLASS}" style="fill: rgb(230, 230, 230)">7</text></svg></div>`;
    const snapshot = /** @type {any} */ (snapshotBoardSVG());
    expect(snapshot.svg).toMatch(/fill: (#000000|rgb\(0, 0, 0\))/);
    expect(snapshot.svg).not.toContain('230, 230, 230');
});

test("la copie plateau et analyse repeint les textes de la page à l'encre de son fond", async () => {
    const { copyBoardWithAnalysisImage } = await import('../services/clipboardService.js');
    const { statusBarModeStore } = await import('../stores/uiStore.js');
    const { evalAnalysisStore } = await import('../stores/analysisStore.js');
    statusBarModeStore.set('EVAL');
    evalAnalysisStore.set(/** @type {any} */ ({ analysisType: 'DoublingCube', doublingCubeAnalysis: { bestCubeAction: 'No double' } }));
    document.body.innerHTML = `<div id="backgammon-board"><svg width="10" height="10"><text class="${PAGE_TEXT_CLASS}" style="fill: rgb(230, 230, 230)">pip: 167</text></svg></div>`;
    /** @type {Blob[]} */
    const blobs = [];
    const createObjectURL = vi.fn((/** @type {Blob} */ b) => (blobs.push(b), 'blob:board'));
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL, revokeObjectURL: vi.fn() }));
    await copyBoardWithAnalysisImage();
    expect(blobs).toHaveLength(1);
    const svg = await blobs[0].text();
    expect(svg).toMatch(/fill: (#000000|rgb\(0, 0, 0\))/);
    expect(svg).not.toContain('230, 230, 230');
    expect(svg).toContain(BOARD_BACKGROUND);
});
