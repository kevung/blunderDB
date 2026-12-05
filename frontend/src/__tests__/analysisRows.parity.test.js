/**
 * analysisRows.parity.test.js
 *
 * "Copy board with analysis" paints the analysis on a canvas, and used to
 * replay the DOM tables' formatting rules by hand — four formatEquity, six
 * duplicated .toFixed(2) — so the image could say something the screen did
 * not (it captioned a centred cube "Redouble"). Both surfaces now read
 * utils/analysisRows.js; this test holds them to it: every string the DOM
 * tables render is a string the canvas hands fillText, in the same order,
 * with the same row highlighted, in whatever language is active. Headers are
 * compared case-blind (both surfaces set them in capitals, the DOM by CSS);
 * the image's rank column has no DOM counterpart.
 *
 * The "played" highlight is built from utils/playedMarks.js — the same
 * predicates AnalysisPanel and AnkiPanel call — not a second copy local to
 * this test or to clipboardService: fiche D.10 (#210) removed
 * analysisRows.js's own playedMovePredicate/playedCubePredicate (a duplicate
 * with a different, positional-boolean signature) once nothing needed it any
 * more, so this file now imports the same functions the production panel
 * does and actually exercises the two sides it claims to compare.
 */

import { must } from './helpers/must.js';
import { describe, test, expect, vi, afterEach } from 'vitest';
import { render, cleanup } from '@testing-library/svelte';

vi.mock('../../wailsjs/go/gui/App.js', () => ({ CopyImageToClipboard: vi.fn() }));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({ ClipboardSetText: vi.fn() }));
vi.mock('../services/databaseService.js', () => ({ setStatusBarMessage: vi.fn() }));
vi.mock('../services/positionService.js', () => ({ generateXGID: () => 'XGID-STUB' }));

const { paintAnalysisStrip, analysisStrip, stripMoves } = await import('../services/clipboardService.js');
const { default: CubeVerdictTable } = await import('../components/CubeVerdictTable.svelte');
const { default: CandidateMovesTable } = await import('../components/CandidateMovesTable.svelte');
const { cubeDecision, cubeTurnability } = await import('../utils/cubeDecision.js');
const { playedMovePredicate, playedCubeActionPredicate } = await import('../utils/playedMarks.js');
const { language, initLanguage } = await import('../i18n');
const { emptyAnalysis } = await import('../stores/analysisStore.js');

import { THEMES } from '../utils/themes.js';

const PLAYED_BG = THEMES.light.ui['--color-played'];

// A 2D context that keeps what it is asked to write, and the ground each
// string was written on.
function fakeContext() {
    /** @type {{ text: string, bg: string | null }[]} */
    const painted = [];
    /** @type {string | null} */
    let lastFill = null;
    const ctx = {
        fillStyle: '#000',
        strokeStyle: '#000',
        lineWidth: 1,
        font: '',
        textAlign: 'left',
        textBaseline: 'alphabetic',
        fillRect() {
            lastFill = this.fillStyle;
        },
        fillText(/** @type {unknown} */ text) {
            painted.push({ text: String(text), bg: lastFill });
        },
        strokeRect() {},
        // Every glyph one advance: digits are already tabular, each string is one fillText.
        measureText(/** @type {string} */ text) {
            return { width: 7 * String(text).length };
        },
        beginPath() {},
        moveTo() {},
        lineTo() {},
        stroke() {},
        scale() {},
        drawImage() {}
    };
    return { ctx: /** @type {CanvasRenderingContext2D} */ (/** @type {unknown} */ (ctx)), painted };
}

const caseBlind = (/** @type {string} */ s) => s.toLocaleUpperCase();

function domTexts(/** @type {ParentNode} */ container) {
    return [...container.querySelectorAll('th, td')].map((el) => caseBlind((el.textContent ?? '').trim()));
}

// The checker strip's first column is the rank among all candidates.
const CHECKER_COLUMNS_PAINTED = 12;
const withoutRank = (/** @type {string[]} */ texts) => texts.filter((_, i) => i % CHECKER_COLUMNS_PAINTED !== 0);

// The DOM sequence must occur, contiguous and in order, in the painted one.
function indexOfRun(/** @type {unknown[]} */ haystack, /** @type {unknown[]} */ needle) {
    outer: for (let i = 0; i + needle.length <= haystack.length; i++) {
        for (let j = 0; j < needle.length; j++) if (haystack[i + j] !== needle[j]) continue outer;
        return i;
    }
    return -1;
}

const position = { cube: { owner: -1, value: 0 }, score: [-1, -1], player_on_roll: 0 };

const cubeAnalysis = {
    analysisType: 'DoublingCube',
    analysisEngineVersion: 'eXtreme Gammon 2.19',
    playedCubeAction: 'No Double',
    playedCubeActions: ['No Double'],
    doublingCubeAnalysis: {
        analysisDepth: 'XG Roller++',
        playerWinChances: 72.15,
        playerGammonChances: 20.5,
        playerBackgammonChances: 1.02,
        opponentWinChances: 27.85,
        opponentGammonChances: 5.1,
        opponentBackgammonChances: 0,
        cubelessNoDoubleEquity: 0.612,
        cubelessDoubleEquity: 1.224,
        cubefulNoDoubleEquity: 0.85,
        cubefulNoDoubleError: -0.15,
        cubefulDoubleTakeEquity: 1.0,
        cubefulDoubleTakeError: 0,
        cubefulDoublePassEquity: 1.0,
        cubefulDoublePassError: 0,
        bestCubeAction: 'Double/Take'
    }
};

const checkerAnalysis = {
    analysisType: 'CheckerMove',
    playedMove: '13/10 24/23',
    playedMoves: ['13/10 24/23'],
    checkerAnalysis: {
        moves: [
            {
                index: 0,
                move: '8/5 6/5',
                analysisDepth: '4-ply',
                analysisEngine: 'XG',
                equity: 0.201,
                playerWinChance: 58.4,
                playerGammonChance: 15.25,
                playerBackgammonChance: 0.6,
                opponentWinChance: 41.6,
                opponentGammonChance: 8.8,
                opponentBackgammonChance: 0.2
            },
            {
                index: 1,
                move: '24/23 13/10',
                analysisDepth: '4-ply',
                analysisEngine: 'XG',
                equity: 0.123,
                equityError: -0.078,
                playerWinChance: 55.123,
                playerGammonChance: 12.5,
                playerBackgammonChance: 0.4,
                opponentWinChance: 44.877,
                opponentGammonChance: 9.99,
                opponentBackgammonChance: 0
            },
            {
                index: 2,
                move: '24/21 13/12',
                analysisDepth: '2-ply',
                analysisEngine: 'GNU',
                equity: -0.02,
                equityError: -0.221,
                playerWinChance: 50,
                playerGammonChance: 10,
                playerBackgammonChance: 0.1,
                opponentWinChance: 50,
                opponentGammonChance: 11,
                opponentBackgammonChance: 0.5
            }
        ]
    }
};

function paint(/** @type {unknown} */ analysis, extra = {}) {
    const { ctx, painted } = fakeContext();
    paintAnalysisStrip(ctx, { analysis, position, isMatchMode: false, y: 0, width: 900, ...extra });
    return painted;
}

describe('the copied image paints exactly what the tables show', () => {
    afterEach(() => {
        cleanup();
        language.set('en');
    });

    test.each(['en', 'fr', 'ja'])('cube decision, %s', async (lang) => {
        await initLanguage(lang);
        const { container } = render(CubeVerdictTable, {
            props: {
                decision: cubeDecision({ cubeAnalysis: cubeAnalysis.doublingCubeAnalysis, turnability: cubeTurnability(position), stored: true }),
                cubeAnalysis: cubeAnalysis.doublingCubeAnalysis,
                cubeValue: position.cube.value,
                isPlayedCubeAction: playedCubeActionPredicate(cubeAnalysis, { matchMode: false }),
                engineVersionFallback: cubeAnalysis.analysisEngineVersion,
                // `position.score` is [-1, -1] (money) — the same isMoney
                // paintAnalysisStrip now derives from the same position
                // (#190/C.3 point 4), kept in sync here so the DOM's equity
                // header and the canvas's stay identical.
                isMoney: true
            }
        });
        const dom = domTexts(container);
        const painted = paint(cubeAnalysis);
        const texts = painted.map((p) => caseBlind(p.text));

        // 3 headers, 3 × 3 option cells, 2 verdict cells, 2 × 2 info cells.
        expect(dom).toHaveLength(18);
        expect(dom).toContain('+0.850');
        if (lang === 'en') expect(dom).toContain('DOUBLE/TAKE');
        const at = indexOfRun(texts, dom);
        expect(at, `DOM strings must be a run of the painted ones\nDOM: ${dom.join(' | ')}\ncanvas: ${texts.join(' | ')}`).toBeGreaterThanOrEqual(0);
        // Nothing painted after that run: the DOM table is the last block.
        expect(texts.slice(at)).toEqual(dom);

        // The same row is marked played on both surfaces.
        const playedRows = [...container.querySelectorAll('tr.played')].map((tr) => caseBlind(must(tr.querySelector('td')).textContent.trim()));
        expect(playedRows).toHaveLength(1);
        const paintedPlayed = painted.filter((p) => p.bg === PLAYED_BG).map((p) => caseBlind(p.text));
        expect(paintedPlayed[0]).toBe(playedRows[0]);
        expect(paintedPlayed).toHaveLength(3);
    });

    test('a centred cube is captioned "No Double" on the image as on the screen (it used to say "Redouble")', () => {
        const texts = paint(cubeAnalysis).map((p) => p.text);
        expect(texts).toContain('No Double');
        expect(texts.some((s) => s.includes('Redouble'))).toBe(false);
    });

    test.each(['en', 'fr'])('checker candidates, %s', async (lang) => {
        await initLanguage(lang);
        const { container } = render(CandidateMovesTable, {
            props: {
                moves: checkerAnalysis.checkerAnalysis.moves,
                sortKeys: [],
                isPlayedMove: playedMovePredicate(checkerAnalysis, { matchMode: false }),
                isMoney: true
            }
        });
        const dom = domTexts(container);
        const painted = paint(checkerAnalysis);
        const texts = painted.map((p) => caseBlind(p.text));

        expect(dom).toHaveLength(11 * 4);
        expect(withoutRank(texts)).toEqual(dom);
        expect(texts.filter((_, i) => i % CHECKER_COLUMNS_PAINTED === 0)).toEqual(['#', '1', '2', '3']);

        const playedRows = [...container.querySelectorAll('tr.played')].map((tr) => must(tr.querySelector('td')).textContent.trim());
        expect(playedRows).toEqual(['24/23 13/10']);
        const paintedPlayed = painted.filter((p) => p.bg === PLAYED_BG).map((p) => p.text);
        expect(paintedPlayed).toHaveLength(12);
        expect(paintedPlayed[1]).toBe('24/23 13/10');
    });

    test('the best move, whose error is absent by construction, reads +0.000 on both surfaces', () => {
        const { container } = render(CandidateMovesTable, { props: { moves: checkerAnalysis.checkerAnalysis.moves, sortKeys: [] } });
        const firstRow = [...container.querySelectorAll('tbody tr')[0].querySelectorAll('td')].map((td) => td.textContent.trim());
        expect(firstRow.slice(0, 3)).toEqual(['8/5 6/5', '+0.201', '+0.000']);
        expect(paint(checkerAnalysis).map((p) => p.text)).toContain('+0.000');
        expect(paint(checkerAnalysis).map((p) => p.text)).not.toContain('—');
    });

    test('the strip is sized by what it paints', () => {
        expect(analysisStrip(cubeAnalysis)).toEqual({ kind: 'cube', rows: 6 });
        expect(analysisStrip(checkerAnalysis)).toEqual({ kind: 'checker', rows: 4 });
        expect(analysisStrip({ checkerAnalysis: { moves: new Array(10).fill({ move: 'x' }) } })).toEqual({ kind: 'checker', rows: 7 });
        expect(analysisStrip({})).toBeNull();
        expect(analysisStrip(null)).toBeNull();
        // A position with no analysis: emptyAnalysis() carries a zeroed cube block.
        expect(analysisStrip(emptyAnalysis())).toBeNull();
    });
});

describe('the copied image of the selected plays', () => {
    const ten = {
        checkerAnalysis: {
            moves: Array.from({ length: 10 }, (_, i) => ({ move: `m${i}`, equity: 0.5 - i / 10, equityError: -i / 10 }))
        }
    };

    test('keeps only the named plays, in ranking order, with their rank among all candidates', () => {
        // Named out of order and with a play beyond the six the full image keeps.
        expect(stripMoves(ten, ['m8', 'm2']).map(({ move, rank }) => [move.move, rank])).toEqual([
            ['m2', 3],
            ['m8', 9]
        ]);
        expect(analysisStrip(ten, ['m8', 'm2'])).toEqual({ kind: 'checker', rows: 3 });
    });

    test('each row carries its rank and its error from the true best play', () => {
        language.set('en');
        const texts = paint(checkerAnalysis, { only: ['24/21 13/12'] }).map((p) => p.text);
        // Best play +0.201, this one -0.020: the error stays -0.221, not +0.000.
        expect(texts.slice(CHECKER_COLUMNS_PAINTED, CHECKER_COLUMNS_PAINTED + 2)).toEqual(['3', '24/21 13/12']);
        expect(texts).toContain('-0.221');
        expect(texts).not.toContain('+0.000');
        expect(texts).not.toContain('8/5 6/5');
    });

    test('no selection paints what C-X C-X always painted', () => {
        language.set('en');
        const before = paint(checkerAnalysis);
        expect(paint(checkerAnalysis, { only: [] })).toEqual(before);
        expect(before.map((p) => p.text)).toContain('8/5 6/5');
        expect(stripMoves(ten).map(({ move }) => move.move)).toEqual(['m0', 'm1', 'm2', 'm3', 'm4', 'm5']);
    });

    test('a cube record ignores a selection', () => {
        expect(analysisStrip(cubeAnalysis, ['8/5 6/5'])).toEqual({ kind: 'cube', rows: 6 });
    });
});
