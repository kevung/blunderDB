// canvasTable.js — a generic {header?, rows} table rasterizer for a 2D canvas (widths, borders,
// zebra, section rules); knows nothing of backgammon. Caller: clipboardService's paintAnalysisStrip.
import { tokenValue } from './tokenColors.js';

/** @typedef {{ label: string, cells: (string | null)[], highlight?: boolean, bold?: boolean }} PaintRow */
/** @typedef {{ bg?: string, bold?: boolean, align?: CanvasTextAlign }} CellStyle */

const STRIP = { rowHeight: 18, padding: 10, cellPad: 4, font: '12px monospace', headerFont: 'bold 12px monospace' };

// The table's inks are the theme's, read when the table is painted: the strip copied to the
// clipboard looks like the DOM table it stands for.
const INK = {
    get border() {
        return tokenValue('--color-border');
    },
    get section() {
        return tokenValue('--color-control-border');
    },
    get header() {
        return tokenValue('--color-chrome');
    },
    get white() {
        return tokenValue('--color-surface');
    },
    get even() {
        return tokenValue('--color-surface-alt');
    },
    get played() {
        return tokenValue('--color-played');
    },
    get text() {
        return tokenValue('--color-text');
    }
};

// splitWidth cuts a width into columns by fraction; the last column absorbs
// the rounding so the table ends exactly on its right edge.
/**
 * @param {number} width
 * @param {number[]} fractions
 */
function splitWidth(width, fractions) {
    const total = fractions.reduce((a, b) => a + b, 0);
    const widths = fractions.map((f) => Math.floor((width * f) / total));
    widths[widths.length - 1] += width - widths.reduce((a, b) => a + b, 0);
    return widths;
}

/**
 * @param {CanvasRenderingContext2D} ctx
 * @param {number} x
 * @param {number} y
 * @param {number} w
 * @param {string | null} text
 * @param {CellStyle} [style]
 */
function paintCell(ctx, x, y, w, text, { bg = INK.white, bold = false, align = 'center' } = {}) {
    const h = STRIP.rowHeight;
    ctx.fillStyle = bg;
    ctx.fillRect(x, y, w, h);
    ctx.strokeStyle = INK.border;
    ctx.lineWidth = 0.5;
    ctx.strokeRect(x, y, w, h);
    ctx.fillStyle = INK.text;
    ctx.font = bold ? STRIP.headerFont : STRIP.font;
    ctx.textBaseline = 'middle';
    ctx.textAlign = align;
    ctx.fillText(String(text), align === 'left' ? x + STRIP.cellPad : x + w / 2, y + h / 2);
}

// A row whose cells stop short of the last column spans it with its last cell. `sections` names
// the columns followed by a heavier rule, as in the DOM table.
/**
 * @param {CanvasRenderingContext2D} ctx
 * @param {number} x0
 * @param {number} y0
 * @param {number[]} widths
 * @param {{ header?: string[] | null, rows: PaintRow[] }} table
 * @param {{ boldLabels?: boolean, leftLabels?: boolean, labelBg?: string, zebra?: boolean, sections?: number[] }} [options]
 */
function paintTable(ctx, x0, y0, widths, { header = null, rows }, { boldLabels = false, leftLabels = false, labelBg = INK.white, zebra = false, sections = [] } = {}) {
    const h = STRIP.rowHeight;
    const edges = widths.reduce((acc, w) => [...acc, acc[acc.length - 1] + w], [x0]);
    let y = y0;

    /** @param {({ text: string | null } & CellStyle)[]} cells */
    function paintRow(cells) {
        cells.forEach((cell, i) => {
            const w = i === cells.length - 1 ? edges[widths.length] - edges[i] : widths[i];
            paintCell(ctx, edges[i], y, w, cell.text, cell);
        });
        ctx.strokeStyle = INK.section;
        ctx.lineWidth = 1.5;
        for (const s of sections) {
            ctx.beginPath();
            ctx.moveTo(edges[s + 1], y);
            ctx.lineTo(edges[s + 1], y + h);
            ctx.stroke();
        }
        y += h;
    }

    if (header) paintRow(header.map((text) => ({ text, bg: INK.header, bold: true })));
    rows.forEach((row, i) => {
        const bg = row.highlight ? INK.played : zebra && i % 2 === 1 ? INK.even : INK.white;
        paintRow([
            { text: row.label, bg: row.highlight ? bg : labelBg, bold: boldLabels || !!row.bold, align: leftLabels ? 'left' : 'center' },
            ...row.cells.map((text) => ({ text, bg, bold: !!row.bold }))
        ]);
    });
}

export { STRIP, INK, splitWidth, paintTable };
