import { tMsg, translate } from '../i18n';
import { get } from 'svelte/store';
import { CopyImageToClipboard, GnubgID, ArkID, SaveBoardImageDialog, SaveBoardSVG, SaveBoardPNG } from '../../wailsjs/go/gui/App.js';
import { snapshotBoardSVG, svgToCanvas, snapshotToPNGBase64, boardImageFilename, logSnapshotFailure } from './boardSnapshot.js';
import { ClipboardSetText } from '../../wailsjs/runtime/runtime.js';

import { positionStore, clipboardPositionStore } from '../stores/positionStore.js';
import { analysisStore, evalAnalysisStore } from '../stores/analysisStore.js';
import { commentTextStore, statusBarModeStore } from '../stores/uiStore.js';
import { matchContextStore } from '../stores/positionStore.js';
import { setStatusBarMessage } from './databaseService.js';
import { generateXGID } from './positionService.js';
import { logger } from '../utils/logger.js';
import { cubeDecision, cubeTurnability, isMoneyPosition } from '../utils/cubeDecision.js';
import { cubeRows, cubeInfoRows, cubeFactRows, checkerRows } from '../utils/analysisRows.js';
import { playedMovePredicate, playedCubeActionPredicate } from '../utils/playedMarks.js';
import { STRIP_FONT, stripFont, measureColumns, tableHeight, paintTable } from '../utils/canvasTable.js';
import { exportPalette, exportFontFamily } from '../utils/exportPalette.js';
import { imageExportLook } from './imageExportSetting.js';

/** @typedef {{ xgid: string, analysisType: string, analysisEngineVersion: string, doublingCubeAnalysis: import('../../wailsjs/go/models.js').domain.DoublingCubeAnalysis, checkerAnalysis: { moves: import('../../wailsjs/go/models.js').domain.CheckerMove[] } }} PanelAnalysis */

// Write a canvas PNG to the clipboard down the ADR-0004 fallback ladder: the
// WebView clipboard first (no external tool), then the Go backend (xclip /
// wl-copy, else a file). Returns { method: 'clipboard' } or { method: 'file',
// path }; throws only if every rung fails.
/** @param {HTMLCanvasElement} canvas */
async function writeCanvasToClipboard(canvas) {
    // The PNG is encoded synchronously: `canvas.toBlob` may never call back (seen in headless
    // Chromium), which would leave the copy pending with no message and no fallback.
    const base64Data = canvas.toDataURL('image/png').replace(/^data:image\/png;base64,/, '');
    // Rung 1: native WebView clipboard.
    try {
        if (navigator.clipboard && typeof window.ClipboardItem === 'function') {
            const bytes = Uint8Array.from(atob(base64Data), (c) => c.charCodeAt(0));
            const blob = new Blob([bytes], { type: 'image/png' });
            await navigator.clipboard.write([new window.ClipboardItem({ 'image/png': blob })]);
            return { method: 'clipboard' };
        }
    } catch (err) {
        logger.log('Native clipboard image write unavailable, falling back to backend:', err);
    }
    // Rung 2+: Go backend. Returns the saved file path when it fell back to a
    // file, or an empty string when it reached the system clipboard.
    const savedPath = await CopyImageToClipboard(base64Data);
    return savedPath ? { method: 'file', path: savedPath } : { method: 'clipboard' };
}

/** The XGID of the position on the board. */
export function currentXGID() {
    const mode = get(statusBarModeStore);
    const analysis = /** @type {PanelAnalysis} */ (get(analysisStore));
    // On a scratch board (EVAL, EDIT) analysisStore describes ANOTHER position:
    // regenerate the XGID from the board.
    const scratchBoard = mode === 'EVAL' || mode === 'EDIT';
    return !scratchBoard && analysis.xgid ? analysis.xgid : generateXGID(get(positionStore));
}

/** Copies the XGID alone, the identifier other programs read. */
export async function copyXGID() {
    try {
        await writeTextToClipboard(`XGID=${currentXGID()}`);
        setStatusBarMessage(tMsg('status.xgidCopied'));
    } catch (err) {
        logger.error('Error copying to clipboard:', err);
        setStatusBarMessage(tMsg('status.errorCopyingClipboard'));
    }
}

/** Copies the GNUbg ID, "<Position ID>:<Match ID>", which GNU Backgammon loads with `set gnubgid`. */
export async function copyGnubgID() {
    try {
        await writeTextToClipboard(await GnubgID(/** @type {any} */ (get(positionStore))));
        setStatusBarMessage(tMsg('status.gnubgIdCopied'));
    } catch (err) {
        logger.error('Error copying the GNUbg ID:', err);
        setStatusBarMessage(tMsg('status.errorCopyingClipboard'));
    }
}

/**
 * Copies the ArkID, blunderDB's readable notation of the position: the canonical compact form, or
 * the developed one.
 * @param {boolean} [expanded]
 */
export async function copyArkID(expanded = false) {
    try {
        await writeTextToClipboard(await ArkID(/** @type {any} */ (get(positionStore)), expanded));
        setStatusBarMessage(tMsg('status.arkIdCopied'));
    } catch (err) {
        logger.error('Error copying the ArkID:', err);
        setStatusBarMessage(tMsg('status.errorCopyingClipboard'));
    }
}

// The copies read the board and the analysis on screen, never the database:
// they work with no database open (the Eval panel's scratch board).
export function copyPosition() {
    logger.log('copyPosition');
    const position = get(positionStore);
    const analysis = /** @type {PanelAnalysis} */ (get(analysisStore));
    const comment = get(commentTextStore);
    const mode = get(statusBarModeStore);

    clipboardPositionStore.set(
        JSON.parse(
            JSON.stringify({
                board: position.board,
                cube: position.cube,
                dice: position.dice,
                score: position.score,
                player_on_roll: position.player_on_roll,
                decision_type: position.decision_type,
                has_jacoby: position.has_jacoby,
                max_cube: position.max_cube,
                has_beaver: position.has_beaver
            })
        )
    );

    const scratchBoard = mode === 'EVAL' || mode === 'EDIT';
    const xgid = currentXGID();

    let clipboardContent = `XGID=${xgid}\n\n`;

    clipboardContent += `Position:\n`;
    clipboardContent += `Board: ${JSON.stringify(position.board)}\n`;
    clipboardContent += `Cube: ${JSON.stringify(position.cube)}\n`;
    clipboardContent += `Dice: ${position.dice.join(', ')}\n`;
    clipboardContent += `Score: ${position.score.join(', ')}\n`;
    clipboardContent += `Player on roll: ${position.player_on_roll}\n`;
    clipboardContent += `Decision type: ${position.decision_type}\n\n`;

    if (scratchBoard) {
        writeTextToClipboard(clipboardContent)
            .then(() => {
                logger.log('Scratch-board position copied to clipboard');
                setStatusBarMessage(tMsg('status.positionCopied'));
            })
            .catch((err) => {
                logger.error('Error copying to clipboard:', err);
                setStatusBarMessage(tMsg('status.errorCopyingClipboard'));
            });
        return;
    }

    clipboardContent += `Analysis:\n`;
    if (analysis.analysisType === 'DoublingCube') {
        clipboardContent += `Doubling Cube Analysis:\n`;
        clipboardContent += `Analysis Depth: "${analysis.doublingCubeAnalysis.analysisDepth}"\n`;
        clipboardContent += `Player Win Chances: ${analysis.doublingCubeAnalysis.playerWinChances}%\n`;
        clipboardContent += `Player Gammon Chances: ${analysis.doublingCubeAnalysis.playerGammonChances}%\n`;
        clipboardContent += `Player Backgammon Chances: ${analysis.doublingCubeAnalysis.playerBackgammonChances}%\n`;
        clipboardContent += `Opponent Win Chances: ${analysis.doublingCubeAnalysis.opponentWinChances}%\n`;
        clipboardContent += `Opponent Gammon Chances: ${analysis.doublingCubeAnalysis.opponentGammonChances}%\n`;
        clipboardContent += `Opponent Backgammon Chances: ${analysis.doublingCubeAnalysis.opponentBackgammonChances}%\n`;
        clipboardContent += `Cubeless No Double Equity: ${analysis.doublingCubeAnalysis.cubelessNoDoubleEquity}\n`;
        clipboardContent += `Cubeless Double Equity: ${analysis.doublingCubeAnalysis.cubelessDoubleEquity}\n`;
        clipboardContent += `Cubeful No Double Equity: ${analysis.doublingCubeAnalysis.cubefulNoDoubleEquity}\n`;
        clipboardContent += `Cubeful No Double Error: ${analysis.doublingCubeAnalysis.cubefulNoDoubleError}\n`;
        clipboardContent += `Cubeful Double Take Equity: ${analysis.doublingCubeAnalysis.cubefulDoubleTakeEquity}\n`;
        clipboardContent += `Cubeful Double Take Error: ${analysis.doublingCubeAnalysis.cubefulDoubleTakeError}\n`;
        clipboardContent += `Cubeful Double Pass Equity: ${analysis.doublingCubeAnalysis.cubefulDoublePassEquity}\n`;
        clipboardContent += `Cubeful Double Pass Error: ${analysis.doublingCubeAnalysis.cubefulDoublePassError}\n`;
        clipboardContent += `Best Cube Action: ${analysis.doublingCubeAnalysis.bestCubeAction}\n`;
        clipboardContent += `Wrong Pass Percentage: ${analysis.doublingCubeAnalysis.wrongPassPercentage}%\n`;
        clipboardContent += `Wrong Take Percentage: ${analysis.doublingCubeAnalysis.wrongTakePercentage}%\n`;

        if (comment && comment.trim() !== '') {
            clipboardContent += `\n${comment}\n\n`;
        }
    } else if (analysis.analysisType === 'CheckerMove') {
        clipboardContent += `Checker Move Analysis:\n`;
        analysis.checkerAnalysis.moves.forEach((move) => {
            clipboardContent += `Move ${move.index}: ${move.move}\n`;
            clipboardContent += `Analysis Depth: "${move.analysisDepth}"\n`;
            clipboardContent += `Equity: ${move.equity}\n`;
            if (move.equityError !== undefined) {
                clipboardContent += `Equity Error: ${move.equityError}\n`;
            }
            clipboardContent += `Player Win Chance: ${move.playerWinChance}%\n`;
            clipboardContent += `Player Gammon Chance: ${move.playerGammonChance}%\n`;
            clipboardContent += `Player Backgammon Chance: ${move.playerBackgammonChance}%\n`;
            clipboardContent += `Opponent Win Chance: ${move.opponentWinChance}%\n`;
            clipboardContent += `Opponent Gammon Chance: ${move.opponentGammonChance}%\n`;
            clipboardContent += `Opponent Backgammon Chance: ${move.opponentBackgammonChance}%\n\n`;
        });

        if (comment && comment.trim() !== '') {
            clipboardContent += `\n${comment}\n\n`;
        }
    }

    if (analysis.analysisEngineVersion) {
        clipboardContent += `eXtreme Gammon Version: ${analysis.analysisEngineVersion}\n`;
    }

    writeTextToClipboard(clipboardContent)
        .then(() => {
            logger.log('Position, analysis, and comment copied to clipboard');
            setStatusBarMessage(tMsg('status.positionCopied'));
        })
        .catch((err) => {
            logger.error('Error copying to clipboard:', err);
            setStatusBarMessage(tMsg('status.errorCopyingClipboard'));
        });
}

// Text goes through the Go backend, not navigator.clipboard: writeText()
// needs user activation, which a Ctrl keydown does not grant in the WebView
// (so Ctrl-C failed where the toolbar click worked). The WebView call stays as
// a fallback.
/** @param {string} text */
export async function writeTextToClipboard(text) {
    try {
        if (await ClipboardSetText(text)) return;
        throw new Error('backend clipboard write returned false');
    } catch (err) {
        logger.log('Backend clipboard write unavailable, falling back to the WebView:', err);
        await navigator.clipboard.writeText(text);
    }
}

export async function copyBoardImage() {
    try {
        // Un seul rendu : la copie du plateau vient de snapshotBoardSVG
        // comme l'export en fichier, plutôt que d'un bloc réécrit ici.
        const snapshot = snapshotBoardSVG(imageExportLook());
        if (!snapshot) {
            setStatusBarMessage(tMsg('status.boardSvgNotFound'));
            return;
        }
        let canvas;
        try {
            canvas = await svgToCanvas(snapshot);
        } catch (err) {
            logSnapshotFailure(err);
            setStatusBarMessage(tMsg('status.failedRenderBoard'));
            return;
        }
        try {
            const res = await writeCanvasToClipboard(canvas);
            if (res.method === 'file') {
                setStatusBarMessage(tMsg('status.boardImageSavedToFile', { path: res.path }));
            } else {
                setStatusBarMessage(tMsg('status.boardImageCopied'));
            }
        } catch (err) {
            logger.error('Failed to copy image to clipboard:', err);
            setStatusBarMessage(tMsg('status.failedCopyImage', { err }));
        }
    } catch (error) {
        logger.error('Error copying board image:', error);
        setStatusBarMessage(tMsg('status.errorCopyingBoardImage'));
    }
}

/**
 * Copies the board with its analysis strip — C-X C-X.
 *
 * @param {{ moves?: string[] }} [options] moves: the plays to keep in the strip
 *   (by their notation); empty or absent, the strip is the top of the list.
 */
export async function copyBoardWithAnalysisImage({ moves: only = [] } = {}) {
    try {
        const boardEl = document.getElementById('backgammon-board');
        if (!boardEl) {
            setStatusBarMessage(tMsg('status.boardElementNotFound'));
            return;
        }
        const svgEl = boardEl.querySelector('svg');
        if (!svgEl) {
            setStatusBarMessage(tMsg('status.boardSvgNotFound'));
            return;
        }

        // On a scratch board analysisStore describes another position: EVAL copies
        // the panel's live evaluation, EDIT has none.
        const mode = get(statusBarModeStore);
        const analysis = mode === 'EVAL' ? get(evalAnalysisStore) : mode === 'EDIT' ? null : get(analysisStore);
        const position = get(positionStore);
        const strip = analysisStrip(analysis, only);
        if (!strip) {
            setStatusBarMessage(tMsg('status.noAnalysisToExport'));
            return;
        }

        // The same copy as every other board export, in the same palette as the strip under it.
        const look = imageExportLook();
        const { palette } = look;
        const snapshot = snapshotBoardSVG(look);
        if (!snapshot) {
            setStatusBarMessage(tMsg('status.boardSvgNotFound'));
            return;
        }
        const { svg: svgString, width: svgWidth, height: svgHeight } = snapshot;
        const svgBlob = new Blob([svgString], { type: 'image/svg+xml;charset=utf-8' });
        const url = URL.createObjectURL(svgBlob);

        const img = new Image();
        img.onload = async () => {
            const scale = 2;
            const canvas = document.createElement('canvas');
            canvas.width = svgWidth * scale;
            const ctx = canvas.getContext('2d');
            if (!ctx) throw new Error('2D canvas context unavailable');
            const layout = analysisStripLayout(ctx, { analysis, position, isMatchMode: get(matchContextStore).isMatchMode, width: svgWidth, only, palette });
            const stripHeight = layout?.height ?? 0;
            // Setting the height resets the context, scale included.
            canvas.height = (svgHeight + stripHeight) * scale;
            ctx.scale(scale, scale);

            ctx.fillStyle = palette.page;
            ctx.fillRect(0, 0, svgWidth, svgHeight);
            ctx.drawImage(img, 0, 0, svgWidth, svgHeight);
            URL.revokeObjectURL(url);

            layout?.paint(ctx, svgHeight);

            try {
                const res = await writeCanvasToClipboard(canvas);
                if (res.method === 'file') {
                    setStatusBarMessage(tMsg('status.boardImageSavedToFile', { path: res.path }));
                } else {
                    setStatusBarMessage(tMsg('status.boardAnalysisCopied'));
                }
            } catch (err) {
                logger.error('Failed to copy image to clipboard:', err);
                setStatusBarMessage(tMsg('status.failedCopyImage', { err }));
            }
        };
        img.onerror = () => {
            URL.revokeObjectURL(url);
            setStatusBarMessage(tMsg('status.failedRenderBoard'));
        };
        img.src = url;
    } catch (error) {
        logger.error('Error copying board+analysis image:', error);
        setStatusBarMessage(tMsg('status.errorCopyingBoardAnalysis'));
    }
}

// ---------------------------------------------------------------------------
// The analysis strip under the board. Every string comes from
// utils/analysisRows.js (the on-screen tables' rows), so the image cannot
// disagree with the screen; only geometry and colours live here.
// ---------------------------------------------------------------------------

// The image ranks the candidates itself and keeps the top of the list.
const MAX_IMAGE_MOVES = 6;
// The cube strip is as tall as its tallest block: the facts grid (a header
// and five rows).
const CUBE_STRIP_ROWS = 6;

/**
 * stripMoves ranks the candidates by equity and keeps what the image shows:
 * the top of the list, or — `only` naming plays — exactly those, in ranking
 * order. Each keeps its rank among all candidates and its stored error, which
 * is measured from the true best play, not the best one kept.
 *
 * @param {any} analysis
 * @param {string[]} [only]
 * @returns {{ move: any, rank: number }[]}
 */
export function stripMoves(analysis, only = []) {
    const ranked = [...(analysis?.checkerAnalysis?.moves ?? [])].sort((a, b) => (b.equity || 0) - (a.equity || 0)).map((move, i) => ({ move, rank: i + 1 }));
    if (!only?.length) return ranked.slice(0, MAX_IMAGE_MOVES);
    return ranked.filter(({ move }) => only.includes(move.move));
}

// analysisStrip says which block the image gets — a cube record, or the top
// of a checker list (the `only` plays when named) — and how many rows it
// takes. Null when there is nothing to paint.
/**
 * @param {any} analysis
 * @param {string[]} [only]
 */
export function analysisStrip(analysis, only = []) {
    const cube = analysis?.doublingCubeAnalysis;
    const moves = analysis?.checkerAnalysis?.moves ?? [];
    // emptyAnalysis() always carries a zeroed cube block: an untyped record is a
    // cube only when it names a best action.
    const isCube = analysis?.analysisType === 'DoublingCube' || (!analysis?.analysisType && !moves.length && !!cube?.bestCubeAction);
    if (isCube && cube) return { kind: 'cube', rows: CUBE_STRIP_ROWS };
    const kept = stripMoves(analysis, only).length;
    if (kept) return { kind: 'checker', rows: kept + 1 };
    return null;
}

// The strip's inner margin, and the gap between the cube blocks.
const STRIP_PAD = 12;
const STRIP_GUTTER = 20;

/**
 * The tables the strip shows, in painting order, with where each stands from left to right.
 *
 * @param {any} analysis
 * @param {any} position
 * @param {{ isMatchMode: boolean, only: string[] }} opts
 * @returns {{ tables: import('../utils/canvasTable.js').StripTable[], slots: number[] } | null}
 */
function stripTables(analysis, position, { isMatchMode, only }) {
    const strip = analysisStrip(analysis, only);
    if (!strip) return null;
    const t = translate;
    // ADR-0016 point 6: the same referential the DOM tables read off position, so the copied
    // image's equity header never drifts from the screen's.
    const isMoney = isMoneyPosition(position);

    if (strip.kind === 'cube') {
        const cube = analysis.doublingCubeAnalysis;
        // A live evaluation brings the panel's own decision (race regime included).
        const decision = analysis.decision ?? cubeDecision({ cubeAnalysis: cube, turnability: cubeTurnability(position) ?? undefined, stored: true });
        const block = cubeRows(decision, { t, cubeValue: position?.cube?.value ?? 0, isPlayedCubeAction: playedCubeActionPredicate(analysis, { matchMode: isMatchMode }), isMoney });
        const facts = cubeFactRows(cube);
        /** @type {CanvasTextAlign[]} */
        const three = ['left', 'right', 'right'];
        return {
            // Painted facts first, the decision and its provenance last (the parity test reads
            // them as one run); shown decision first, facts, provenance.
            tables: [
                { header: facts.header, align: three, rows: facts.rows.map((r) => ({ cells: [r.label, ...r.cells] })), labelColumn: true },
                {
                    header: block.header,
                    align: three,
                    rows: [
                        ...block.rows.map((r) => ({ cells: [r.label, ...r.cells], played: r.highlight, best: r.best })),
                        { cells: [block.verdict.label, block.verdict.text], verdict: true, muted: block.verdict.unavailable }
                    ]
                },
                { align: ['left', 'right'], rows: cubeInfoRows(cube, { t, engineFallback: analysis.analysisEngineVersion }).map((r) => ({ cells: [r.label, ...r.cells] })), labelColumn: true }
            ],
            slots: [1, 0, 2]
        };
    }

    const kept = stripMoves(analysis, only);
    const block = checkerRows(
        kept.map((k) => k.move),
        { t, isPlayedMove: playedMovePredicate(analysis, { matchMode: isMatchMode, position }), isMoney }
    );
    // The rank among all candidates: a chosen subset has gaps in its ranking.
    return {
        tables: [
            {
                header: ['#', ...block.header],
                align: ['right', 'left', ...block.header.slice(1).map(() => /** @type {CanvasTextAlign} */ ('right'))],
                rows: block.rows.map((row, i) => ({ cells: [String(kept[i].rank), row.label, .../** @type {string[]} */ (row.cells)], played: row.highlight, best: kept[i].rank === 1 })),
                labelColumn: true,
                zebra: true,
                sections: [3, 6, 9]
            }
        ],
        slots: [0]
    };
}

/**
 * Lays the analysis strip out across `width`: every column at its content, the slack shared in
 * proportion so the strip spans the board, the font shrunk when the content is wider than the
 * board. Null when there is nothing to paint.
 *
 * @param {CanvasRenderingContext2D} ctx used to measure text
 * @param {{ analysis: any, position: any, isMatchMode?: boolean, width: number, only?: string[], palette?: import('../utils/exportPalette.js').ExportPalette }} params
 * @returns {{ height: number, paint: (ctx: CanvasRenderingContext2D, y: number) => void } | null}
 */
export function analysisStripLayout(ctx, { analysis, position, isMatchMode = false, width, only = [], palette = exportPalette() }) {
    const built = stripTables(analysis, position, { isMatchMode, only });
    if (!built) return null;
    const { tables, slots } = built;
    const family = exportFontFamily();
    const room = width - 2 * STRIP_PAD - STRIP_GUTTER * (tables.length - 1);

    let font = stripFont(STRIP_FONT.base, family);
    let natural = tables.map((tb) => measureColumns(ctx, tb, font));
    const total = (/** @type {number[][]} */ ws) => ws.flat().reduce((a, b) => a + b, 0);
    if (total(natural) > room) {
        font = stripFont(Math.max(STRIP_FONT.min, Math.floor((STRIP_FONT.base * room * 10) / total(natural)) / 10), family);
        natural = tables.map((tb) => measureColumns(ctx, tb, font));
    }
    const ratio = room / total(natural);
    const widths = natural.map((ws) => ws.map((w) => Math.floor(w * ratio)));
    // The rounding goes to the last column shown, so the strip ends on its margin.
    const last = slots.indexOf(tables.length - 1);
    const lastWidths = widths[last];
    lastWidths[lastWidths.length - 1] += room - total(widths);

    const height = 2 * STRIP_PAD + Math.max(...tables.map((tb) => tableHeight(tb, font)));
    return {
        height,
        paint(target, y) {
            target.fillStyle = palette.surface;
            target.fillRect(0, y, width, height);
            target.strokeStyle = palette.border;
            target.lineWidth = 1;
            target.beginPath();
            target.moveTo(0, y + 0.5);
            target.lineTo(width, y + 0.5);
            target.stroke();
            const order = slots.map((_, i) => slots.indexOf(i));
            /** @type {number[]} */
            const xs = [];
            let x = STRIP_PAD;
            for (const i of order) {
                xs[i] = x;
                x += widths[i].reduce((a, b) => a + b, 0) + STRIP_GUTTER;
            }
            tables.forEach((tb, i) => paintTable(target, xs[i], y + STRIP_PAD, widths[i], tb, { palette, font }));
        }
    };
}

// paintAnalysisStrip paints the strip at y and returns its height. Exported for the parity
// test: what it hands fillText is what the DOM tables show.
/**
 * @param {CanvasRenderingContext2D} ctx
 * @param {{ analysis: any, position: any, isMatchMode?: boolean, y: number, width: number, only?: string[], palette?: import('../utils/exportPalette.js').ExportPalette }} params
 */
export function paintAnalysisStrip(ctx, { y, ...params }) {
    const layout = analysisStripLayout(ctx, params);
    layout?.paint(ctx, y);
    return layout?.height ?? 0;
}

/**
 * Enregistre l'image du plateau dans un fichier choisi (SVG, la forme native
 * du plateau, ou PNG). Pas d'échelle de repli ADR-0004 : le chemin est
 * désigné, un échec est une erreur qui nomme le fichier.
 *
 * @param {'svg'|'png'} format
 */
export async function exportBoardImage(format) {
    const snapshot = snapshotBoardSVG(imageExportLook());
    if (!snapshot) {
        setStatusBarMessage(tMsg('status.boardSvgNotFound'));
        return;
    }
    let path;
    try {
        path = await SaveBoardImageDialog(format, boardImageFilename(format));
    } catch (err) {
        logSnapshotFailure(err);
        setStatusBarMessage(tMsg('status.boardImageSaveFailed', { err }));
        return;
    }
    if (!path) return; // annulé

    try {
        if (format === 'svg') {
            await SaveBoardSVG(path, snapshot.svg);
        } else {
            await SaveBoardPNG(path, await snapshotToPNGBase64(snapshot));
        }
        setStatusBarMessage(tMsg('status.boardImageSaved', { path }));
    } catch (err) {
        logSnapshotFailure(err);
        setStatusBarMessage(tMsg('status.boardImageSaveFailed', { err }));
    }
}
