// Chaque texte du plateau tient 4,5:1 contre le fond qu'il recouvre réellement : la page autour du
// plateau (thème), le videau ou le pion sur lequel il est posé (palette). Le fond est retrouvé par
// la géométrie de la scène, pas supposé d'après le rôle du texte.
import { describe, test, expect, vi } from 'vitest';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetBoardColors: vi.fn(),
    SaveBoardColors: vi.fn(() => Promise.resolve(undefined)),
    GetTheme: vi.fn(),
    SaveTheme: vi.fn(() => Promise.resolve(undefined))
}));

import { applyTheme } from '../stores/themeStore.js';
import { applyBoardPalette, boardColorsStore } from '../stores/boardColorsStore.js';
import { THEMES } from '../utils/themes.js';
import { drawStaticScene, drawDynamicScene, drawFrame } from '../utils/boardScene.js';
import { boardMetrics } from '../utils/boardGeometry.js';
import { applyPalette, defaultBoardConfig } from '../utils/boardConfig.js';
import { renderPositionSVG } from '../services/diagramService.js';
import { BOARD_BACKGROUND } from '../services/boardSnapshot.js';

/** @param {string} hex */
function luminance(hex) {
    const c = (/** @type {number} */ i) => {
        const v = parseInt(hex.slice(i, i + 2), 16) / 255;
        return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
    };
    return 0.2126 * c(1) + 0.7152 * c(3) + 0.0722 * c(5);
}

/** @param {string} a @param {string} b */
function contrast(a, b) {
    const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
    return (hi + 0.05) / (lo + 0.05);
}

/**
 * Une scène enregistrée dans l'ordre du dessin : chaque forme garde ses arguments et ce que la
 * scène lui affecte (fill, className…).
 */
function recorder() {
    /** @type {any[]} */
    const shapes = [];
    const make =
        (/** @type {string} */ kind) =>
        (/** @type {any[]} */ ...args) => {
            /** @type {any} */
            const shape = { kind, args, translation: { set: (/** @type {number} */ x, /** @type {number} */ y) => (shape.at = [x, y]) } };
            shapes.push(shape);
            return shape;
        };
    return { shapes, makePath: make('path'), makeText: make('text'), makeCircle: make('circle'), makeRectangle: make('rect'), makeLine: make('line') };
}

/** Une position qui montre chaque texte : pile de plus de cinq pions des deux couleurs, videau, Crawford, pions sortis. */
function position() {
    const points = Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 }));
    points[6] = { checkers: 7, color: 0 };
    points[19] = { checkers: 6, color: 1 };
    points[13] = { checkers: 2, color: 0 };
    return {
        board: { points, bearoff: [6, 9] },
        cube: { owner: 0, value: 6 },
        dice: [3, 1],
        score: [0, 5],
        player_on_roll: 0,
        decision_type: 0
    };
}

const HEX = /^#[0-9a-f]{6}$/i;

/**
 * Une couleur que le test sait mesurer : #rrggbb. Toute autre forme (rgb, rgba, #abc, nom) le fait
 * échouer plutôt que d'être ignorée, car un fond ou une encre ignorés passeraient sans mesure.
 * @param {string} color
 * @param {string} what
 */
function measurable(color, what) {
    if (!HEX.test(color)) throw new Error(`${what} : couleur non mesurable ${color}`);
    return color;
}

/** @param {any} s @param {number} x @param {number} y */
function covers(s, x, y) {
    if (s.fill === undefined || s.fill === 'transparent' || s.fill === 'none') return false;
    measurable(s.fill, `fond ${s.kind}`);
    if (s.kind === 'rect') {
        const [cx, cy, w, h] = s.args;
        return Math.abs(x - cx) <= w / 2 && Math.abs(y - cy) <= h / 2;
    }
    if (s.kind === 'circle') {
        const [cx, cy, r] = s.args;
        return Math.hypot(x - cx, y - cy) <= r;
    }
    return false;
}

/**
 * Chaque texte de la scène avec le fond réellement dessous : la dernière forme pleine dessinée
 * avant lui qui contient son point d'ancrage, sinon la page. Un texte posé dans le cadre du
 * plateau sans forme pleine dessous n'a pas de fond connu : le test le refuse.
 * @param {any} cfg
 * @param {string} page
 */
function textsOnGround(cfg, page) {
    return VARIANTS.flatMap(({ orientation, offeredCube }) => textsOnGroundIn({ ...cfg, orientation }, page, offeredCube));
}

// Les plateaux de sortie changent de côté avec l'orientation ; le videau proposé quitte sa place.
const VARIANTS = ['right', 'left'].flatMap((orientation) => [false, true].map((offeredCube) => ({ orientation, offeredCube })));

/**
 * @param {any} cfg
 * @param {string} page
 * @param {boolean} offeredCube
 */
function textsOnGroundIn(cfg, page, offeredCube) {
    const geom = boardMetrics(800, 520, cfg.widthFactor);
    const two = recorder();
    drawStaticScene(/** @type {any} */ (two), geom, cfg, false);
    drawDynamicScene(/** @type {any} */ (two), geom, cfg, position(), { showPipcount: true, offeredCube });
    drawFrame(/** @type {any} */ (two), geom, cfg);
    const inBoard = (/** @type {number} */ x, /** @type {number} */ y) => Math.abs(x - geom.originX) < geom.boardWidth / 2 && Math.abs(y - geom.originY) < geom.boardHeight / 2;
    return two.shapes.flatMap((t, i) => {
        if (t.kind !== 'text') return [];
        const [x, y] = t.at ?? [t.args[1], t.args[2]];
        const under = two.shapes
            .slice(0, i)
            .reverse()
            .find((s) => covers(s, x, y));
        if (!under && inBoard(x, y)) throw new Error(`« ${t.args[0]} » sur le plateau sans fond connu`);
        const where = `« ${t.args[0]} » (${cfg.orientation}${offeredCube ? ', videau proposé' : ''})`;
        // Sans encre affectée, two.js peint en noir.
        return [{ text: `${where}`, ink: measurable(t.fill ?? '#000000', where), ground: under ? under.fill : measurable(page, 'page') }];
    });
}

/** @param {Record<string, string>} palette */
const configFor = (palette) => applyPalette(defaultBoardConfig(), palette);

// Une palette claire et une sombre, chacune posée sous un thème du schéma opposé.
const LIGHT_PALETTE = THEMES.light.board;
const DARK_PALETTE = { ...THEMES.dark.board, cube: '#202124', checker1: '#101010', checker2: '#3a3a3a' };

describe('les textes du plateau sur leur fond réel', () => {
    test('chacun tient 4,5:1 sous les huit thèmes, palette du thème', () => {
        for (const [name, theme] of Object.entries(THEMES)) {
            applyTheme(name);
            const texts = textsOnGround(configFor(get(boardColorsStore)), theme.ui['--color-page']);
            for (const label of ['pip: ', ' OFF)', 'away', 'crawford', '64'])
                expect(
                    texts.some((t) => t.text.includes(label)),
                    `${name} ${label}`
                ).toBe(true);
            for (const t of texts) expect(contrast(t.ink, t.ground), `${name} ${t.text} ${t.ink} sur ${t.ground}`).toBeGreaterThanOrEqual(4.5);
        }
    });

    test('chacun tient 4,5:1 avec une palette personnalisée du schéma opposé au thème', () => {
        for (const [name, theme] of Object.entries(THEMES)) {
            applyBoardPalette(theme.scheme === 'dark' ? LIGHT_PALETTE : DARK_PALETTE);
            applyTheme(name, { withBoard: false });
            for (const t of textsOnGround(configFor(get(boardColorsStore)), theme.ui['--color-page'])) {
                expect(contrast(t.ink, t.ground), `${name} ${t.text} ${t.ink} sur ${t.ground}`).toBeGreaterThanOrEqual(4.5);
            }
        }
    });

    test("le diagramme, sur son propre fond, n'emprunte pas l'encre d'un thème sombre", () => {
        applyBoardPalette(LIGHT_PALETTE);
        applyTheme('dark', { withBoard: false });
        const svg = renderPositionSVG(/** @type {any} */ (position()));
        // Le SVG sérialisé porte deux xmlns : DOMParser le refuserait, on lit les balises.
        const texts = [...svg.matchAll(/<text[^>]*\bfill="([^"]*)"[^>]*>([^<]*)<\/text>/g)].map(([, fill, content]) => ({ fill: fill.toLowerCase(), content }));
        expect(texts.length).toBeGreaterThan(24);
        for (const t of texts) expect(t.fill, t.content).not.toBe(THEMES.dark.ui['--color-text']);
        const pageTexts = texts.filter((t) => /pip|OFF|away|crawford/.test(t.content));
        expect(pageTexts.length).toBeGreaterThan(0);
        for (const t of pageTexts) expect(contrast(t.fill, BOARD_BACKGROUND), t.content).toBeGreaterThanOrEqual(4.5);
    });

    test.each(Object.keys(THEMES))("le plateau posé dans l'interface (%s) suit le thème : encre de page, pas de fond crème", (name) => {
        applyTheme(name);
        const svg = renderPositionSVG(/** @type {any} */ (position()), { onScreen: true });
        expect(svg.toLowerCase()).not.toContain(BOARD_BACKGROUND);
        const texts = [...svg.matchAll(/<text[^>]*\bfill="([^"]*)"[^>]*>([^<]*)<\/text>/g)].map(([, fill, content]) => ({ fill: fill.toLowerCase(), content }));
        const pageTexts = texts.filter((t) => /pip|OFF|away|crawford/.test(t.content));
        expect(pageTexts.length).toBeGreaterThan(0);
        for (const t of pageTexts) expect(t.fill, t.content).toBe(THEMES[name].ui['--color-text'].toLowerCase());
    });
});
