import { describe, test, expect } from 'vitest';
import { get } from 'svelte/store';
import { openPanels, PANEL, openPanel } from '../stores/uiStore.js';

describe('uiStore — panels', () => {
    test('opening another panel closes this one', () => {
        openPanel(PANEL.STATS);
        openPanel(PANEL.MATCH);
        expect(get(openPanels).has(PANEL.STATS)).toBe(false);
        expect(get(openPanels).has(PANEL.MATCH)).toBe(true);
    });
});
