/**
 * The colours of the Stats charts. A canvas cannot read `var(--…)`, so they are read from the
 * theme tokens on `:root` when a chart is built; `chartPalette` changes when a theme is applied,
 * which rebuilds every chart that subscribes to it.
 */
import { writable } from 'svelte/store';
import { THEME_EVENT } from '../../../utils/themes.js';
import { tokenValue, tokenAlpha } from '../../../utils/tokenColors.js';

function read() {
    return {
        primary: tokenValue('--color-primary'),
        primaryAlpha: tokenAlpha('--color-primary', 0.15),
        grid: tokenValue('--color-border'),
        text: tokenValue('--color-text'),
        textMuted: tokenValue('--color-text-muted'),
        series2: tokenValue('--color-series-2'),
        series3: tokenValue('--color-series-3')
    };
}

export const chartPalette = writable(read());

if (typeof document !== 'undefined') {
    document.addEventListener(THEME_EVENT, () => chartPalette.set(read()));
}
