import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

const GetPanelPosition = vi.fn();
const SavePanelPosition = vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve(undefined));
const GetPanelWidth = vi.fn();
const SavePanelWidth = vi.fn((/** @type {unknown[]} */ ..._args) => Promise.resolve(undefined));

vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetPanelPosition: (/** @type {any[]} */ ...args) => GetPanelPosition(...args),
    SavePanelPosition: (/** @type {any[]} */ ...args) => SavePanelPosition(...args),
    GetPanelWidth: (/** @type {any[]} */ ...args) => GetPanelWidth(...args),
    SavePanelWidth: (/** @type {any[]} */ ...args) => SavePanelWidth(...args)
}));

import { panelWidthStore, DEFAULT_PANEL_WIDTH, initPanelSize, savePanelWidth } from '../stores/panelLayoutStore.js';

describe('panelLayoutStore — panel size', () => {
    beforeEach(() => {
        GetPanelWidth.mockReset();
        SavePanelWidth.mockClear();
        panelWidthStore.set(DEFAULT_PANEL_WIDTH);
    });

    test('initPanelSize loads the persisted width', async () => {
        GetPanelWidth.mockResolvedValueOnce(640);
        await initPanelSize();
        expect(get(panelWidthStore)).toBe(640);
    });

    test('initPanelSize falls back to the defaults on error', async () => {
        GetPanelWidth.mockRejectedValueOnce(new Error('boom'));
        await initPanelSize();
        expect(get(panelWidthStore)).toBe(DEFAULT_PANEL_WIDTH);
    });

    test('a width that is no width takes the default, not the floor of the clamp', async () => {
        for (const width of [null, undefined, 0, Number.NaN]) {
            panelWidthStore.set(1);
            GetPanelWidth.mockResolvedValueOnce(width);
            await initPanelSize();
            expect(get(panelWidthStore)).toBe(DEFAULT_PANEL_WIDTH);
        }
    });

    test('savePanelWidth updates the store and persists', () => {
        savePanelWidth(600);
        expect(get(panelWidthStore)).toBe(600);
        expect(SavePanelWidth).toHaveBeenCalledWith(600);
    });
});
