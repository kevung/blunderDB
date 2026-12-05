import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

// The ArkID display chosen in the Settings is applied at once, persisted whole, and read back at
// start-up; nothing is shown by default and an unknown value falls back to it.

const config = vi.hoisted(() => ({ GetArkIDDisplay: vi.fn(), SaveArkIDDisplay: vi.fn(async () => {}) }));
vi.mock('../../wailsjs/go/main/Config.js', () => config);

const { initArkIDDisplay, setArkIDDisplay } = await import('../services/arkidSettings.js');
const { arkidDisplayStore, DEFAULT_ARKID_DISPLAY } = await import('../stores/arkidStore.js');

beforeEach(() => {
    arkidDisplayStore.set({ ...DEFAULT_ARKID_DISPLAY });
    config.SaveArkIDDisplay.mockClear();
});

describe('ArkID display setting', () => {
    test('nothing changes by default: no bar, compact form, numbered points', () => {
        expect(DEFAULT_ARKID_DISPLAY).toEqual({ bar: 'never', form: 'compact', labels: 'numbers' });
    });

    test('one field changed keeps the others, and the whole is persisted', () => {
        setArkIDDisplay({ labels: 'both' });
        expect(get(arkidDisplayStore)).toEqual({ bar: 'never', form: 'compact', labels: 'both' });
        expect(config.SaveArkIDDisplay).toHaveBeenCalledWith({ bar: 'never', form: 'compact', labels: 'both' });
    });

    test('start-up reads the persisted display; an unknown value falls back to its default', async () => {
        config.GetArkIDDisplay.mockResolvedValueOnce({ bar: 'always', form: 'sideways', labels: 'letters' });
        await initArkIDDisplay();
        expect(get(arkidDisplayStore)).toEqual({ bar: 'always', form: 'compact', labels: 'letters' });
    });
});
