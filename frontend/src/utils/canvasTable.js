// canvasTable.js — paints {header?, rows} tables on a 2D canvas in the analysis panel's idiom
// (hairlines, small muted uppercase headers, figures right-aligned on their units, played row
// on its ground, best row in the accent); knows nothing of backgammon. Caller: clipboardService.
// Colours come from the caller's palette (utils/exportPalette.js), never from a fixed theme.

/** @typedef {import('./exportPalette.js').ExportPalette} ExportPalette */
/** @typedef {{ cells: string[], played?: boolean, best?: boolean, verdict?: boolean, muted?: boolean }} StripRow */
/**
 * A row with fewer cells than columns spans the remaining columns with its last cell.
 * `labelColumn` paints the first column as a row header; `sections` names the columns followed
 * by a heavier rule, as in the DOM table.
 * @typedef {{ header?: string[] | null, align: CanvasTextAlign[], rows: StripRow[], labelColumn?: boolean, zebra?: boolean, sections?: number[] }} StripTable
 */
/** @typedef {{ size: number, family: string, rowHeight: number, padX: number }} StripFont */

/** The panel's base size; below the minimum a strip is shrunk no further. */
export const STRIP_FONT = { base: 12, min: 8 };

/**
 * @param {number} size
 * @param {string} family
 * @returns {StripFont}
 */
export function stripFont(size, family) {
    return { size, family, rowHeight: Math.round(size * 1.8), padX: Math.round(size * 0.75) };
}

/**
 * @param {StripFont} font
 * @param {{ header?: boolean, bold?: boolean, italic?: boolean }} [style]
 */
function fontString(font, { header = false, bold = false, italic = false } = {}) {
    const size = header ? Math.max(font.size - 1, 1) : font.size;
    return `${italic ? 'italic ' : ''}${header || bold ? 600 : 400} ${size}px ${font.family}`;
}

/** @param {string} text */
const headerText = (text) => text.toLocaleUpperCase();

/**
 * @param {StripTable} table
 * @param {StripRow} row
 * @param {number} i
 */
function cellStyle(table, row, i) {
    const label = !!table.labelColumn && i === 0;
    return { header: label, bold: !!row.best || !!row.verdict, italic: !!row.muted };
}

/**
 * The columns' natural widths at `font`: each holds its widest cell and its padding; a spanning
 * cell wider than its columns widens the last of them.
 *
 * @param {CanvasRenderingContext2D} ctx
 * @param {StripTable} table
 * @param {StripFont} font
 * @returns {number[]}
 */
export function measureColumns(ctx, table, font) {
    const n = table.align.length;
    const widths = new Array(n).fill(0);
    /** @param {string} text */
    const measure = (text) => ctx.measureText(text).width + 2 * font.padX;
    if (table.header) {
        ctx.font = fontString(font, { header: true });
        table.header.forEach((text, i) => (widths[i] = Math.max(widths[i], measure(headerText(text)))));
    }
    /** @type {{ from: number, width: number }[]} */
    const spans = [];
    for (const row of table.rows) {
        row.cells.forEach((text, i) => {
            ctx.font = fontString(font, cellStyle(table, row, i));
            const w = measure(String(text ?? ''));
            if (i === row.cells.length - 1 && i < n - 1) spans.push({ from: i, width: w });
            else widths[i] = Math.max(widths[i], w);
        });
    }
    for (const { from, width } of spans) {
        const have = widths.slice(from).reduce((a, b) => a + b, 0);
        if (width > have) widths[n - 1] += width - have;
    }
    return widths.map(Math.ceil);
}

/**
 * @param {StripTable} table
 * @param {StripFont} font
 */
export function tableHeight(table, font) {
    return font.rowHeight * ((table.header ? 1 : 0) + table.rows.length);
}

/**
 * Writes a figure with every digit on the same advance, as `tabular-nums` does on screen: a
 * canvas has no such switch, and a proportional face would let a column of equities waver.
 *
 * @param {CanvasRenderingContext2D} ctx
 * @param {string} text
 * @param {number} x the anchor, per `align`
 * @param {number} y
 * @param {'left' | 'right'} align
 */
function fillTabular(ctx, text, x, y, align) {
    const digits = '0123456789'.split('').map((d) => ctx.measureText(d).width);
    const advance = Math.max(...digits);
    if (align === 'left' || !/\d/.test(text) || digits.every((w) => w === advance)) {
        ctx.textAlign = align;
        ctx.fillText(text, x, y);
        return;
    }
    const chars = [...text];
    const widths = chars.map((c) => (c >= '0' && c <= '9' ? advance : ctx.measureText(c).width));
    let cx = x - widths.reduce((a, b) => a + b, 0);
    ctx.textAlign = 'left';
    chars.forEach((c, i) => {
        const pad = c >= '0' && c <= '9' ? (advance - ctx.measureText(c).width) / 2 : 0;
        ctx.fillText(c, cx + pad, y);
        cx += widths[i];
    });
}

/**
 * @param {CanvasRenderingContext2D} ctx
 * @param {string} colour
 * @param {number} width
 * @param {number} x1
 * @param {number} y1
 * @param {number} x2
 * @param {number} y2
 */
function rule(ctx, colour, width, x1, y1, x2, y2) {
    ctx.strokeStyle = colour;
    ctx.lineWidth = width;
    ctx.beginPath();
    ctx.moveTo(x1, y1);
    ctx.lineTo(x2, y2);
    ctx.stroke();
}

/**
 * Paints a table at (x0, y0) on the given column widths. Every row paints its own ground, so
 * each string is written on a known background.
 *
 * @param {CanvasRenderingContext2D} ctx
 * @param {number} x0
 * @param {number} y0
 * @param {number[]} widths
 * @param {StripTable} table
 * @param {{ palette: ExportPalette, font: StripFont }} paint
 */
export function paintTable(ctx, x0, y0, widths, table, { palette, font }) {
    const h = font.rowHeight;
    const edges = widths.reduce((acc, w) => [...acc, acc[acc.length - 1] + w], [x0]);
    const right = edges[edges.length - 1];
    let y = y0;
    ctx.textBaseline = 'middle';

    /**
     * @param {string[]} cells
     * @param {(i: number) => { colour: string, font: string }} styleOf
     */
    function writeRow(cells, styleOf) {
        cells.forEach((text, i) => {
            const spans = i === cells.length - 1 && i < widths.length - 1;
            const align = table.align[spans ? widths.length - 1 : i] === 'left' ? 'left' : 'right';
            const { colour, font: f } = styleOf(i);
            ctx.fillStyle = colour;
            ctx.font = f;
            const x = align === 'left' ? edges[i] + font.padX : (spans ? right : edges[i + 1]) - font.padX;
            fillTabular(ctx, String(text ?? ''), x, y + h / 2, align);
        });
    }

    if (table.header) {
        ctx.fillStyle = palette.surface;
        ctx.fillRect(x0, y, right - x0, h);
        writeRow(table.header.map(headerText), () => ({ colour: palette.muted, font: fontString(font, { header: true }) }));
        y += h;
        rule(ctx, palette.border, 1, x0, y - 0.5, right, y - 0.5);
    }

    table.rows.forEach((row, r) => {
        ctx.fillStyle = row.played ? palette.played : table.zebra && r % 2 === 1 ? palette.surfaceAlt : palette.surface;
        ctx.fillRect(x0, y, right - x0, h);
        if (row.verdict) rule(ctx, palette.border, 2, x0, y + 1, right, y + 1);
        else if (r > 0) rule(ctx, palette.border, 1, x0, y + 0.5, right, y + 0.5);
        writeRow(row.cells, (i) => {
            const style = cellStyle(table, row, i);
            const colour = row.muted || style.header ? palette.muted : row.best || row.verdict ? palette.primary : palette.text;
            return { colour, font: fontString(font, style) };
        });
        y += h;
    });

    for (const s of table.sections ?? []) rule(ctx, palette.border, 2, edges[s + 1], y0, edges[s + 1], y);
}
