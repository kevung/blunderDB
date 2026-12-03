/**
 * Backgammon skill-grade horizontal bands for progression charts.
 *
 * Thresholds follow XG / gnuBG PR conventions.
 * Each band names a `--grade-N` token; the chart paints it at low alpha so it stays visible but
 * non-invasive, and the legend pill at a higher one.
 */

import { tokenAlpha } from '../../utils/tokenColors.js';

/** The share of a band's colour painted behind a chart (the legend pill's 25 % is in its CSS). */
export const BAND_ALPHA = 0.1;

// `label` is the English name (test oracle); `key` the rendered i18n key
// under `stats.grade.*`. Upper bounds are excluded: PR 4 is Advanced.
export const GRADE_BANDS = [
    { key: 'worldClass', label: 'World Class', min: 0, max: 2, token: '--grade-1' },
    { key: 'expert', label: 'Expert', min: 2, max: 4, token: '--grade-2' },
    { key: 'advanced', label: 'Advanced', min: 4, max: 6, token: '--grade-3' },
    { key: 'intermediate', label: 'Intermediate', min: 6, max: 9, token: '--grade-4' },
    { key: 'casual', label: 'Casual', min: 9, max: 12, token: '--grade-5' },
    { key: 'beginner', label: 'Beginner', min: 12, max: Infinity, token: '--grade-6' }
];

/**
 * Return the grade band for a given PR value.
 * @param {number} pr
 * @returns {(typeof GRADE_BANDS)[number]}
 */
export function bandForPR(pr) {
    for (const band of GRADE_BANDS) {
        if (pr < band.max) return band;
    }
    return GRADE_BANDS[GRADE_BANDS.length - 1];
}

/**
 * Return the English grade label for a given PR value.
 * @param {number} pr
 * @returns {string}
 */
export function gradeForPR(pr) {
    return bandForPR(pr).label;
}

/**
 * Build a per-chart Chart.js plugin (passed in `plugins`, not registered)
 * drawing grade-band backgrounds behind the datasets.
 *
 * @param {typeof GRADE_BANDS} bands
 * @returns {import('chart.js').Plugin}
 */
export function makeGradeBandPlugin(bands) {
    return {
        id: 'gradeBands',
        beforeDraw(chart) {
            const { ctx, chartArea, scales } = chart;
            const y = scales.y;
            if (!y || !chartArea) return;

            const { top, bottom, left, right } = chartArea;
            const width = right - left;

            ctx.save();
            // Clip drawing to the inner chart area
            ctx.beginPath();
            ctx.rect(left, top, width, bottom - top);
            ctx.clip();

            for (const band of bands) {
                // Pixel y grows downward: band.max → pxTop, band.min → pxBot.
                const pxTop =
                    band.max === Infinity
                        ? top - 1 // extend past chart top to cover any high value
                        : y.getPixelForValue(band.max);
                const pxBot = y.getPixelForValue(band.min);

                // Clamp to visible chart area
                const drawTop = Math.max(top, Math.min(pxTop, pxBot));
                const drawBot = Math.min(bottom, Math.max(pxTop, pxBot));
                if (drawBot <= drawTop) continue; // band off-screen

                ctx.fillStyle = tokenAlpha(band.token, BAND_ALPHA);
                ctx.fillRect(left, drawTop, width, drawBot - drawTop);
            }

            ctx.restore();
        }
    };
}
