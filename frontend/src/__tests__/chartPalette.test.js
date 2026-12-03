import { describe, test, expect } from 'vitest';
import { get } from 'svelte/store';
import { chartPalette } from '../components/stats/charts/palette.js';
import { applyThemeTokens, THEMES } from '../utils/themes.js';
import { INK } from '../utils/canvasTable.js';
import { GRADE_BANDS } from '../components/stats/gradeBands.js';
import { tokenAlpha } from '../utils/tokenColors.js';

describe('les graphiques de Stats suivent le thème', () => {
    test('la palette suit le thème appliqué, l’encre du tableau copié reste celle du thème clair', () => {
        applyThemeTokens('light');
        expect(get(chartPalette).primary).toBe(THEMES.light.ui['--color-primary']);
        applyThemeTokens('night');
        expect(get(chartPalette).primary).toBe(THEMES.night.ui['--color-primary']);
        expect(get(chartPalette).series2).toBe(THEMES.night.ui['--color-series-2']);
        expect(INK.white).toBe(THEMES.light.ui['--color-surface']);
    });

    test('une bande de niveau est son jeton à faible alpha', () => {
        applyThemeTokens('light');
        expect(tokenAlpha(GRADE_BANDS[0].token, 0.1)).toBe('rgba(46, 125, 50, 0.1)');
    });
});
