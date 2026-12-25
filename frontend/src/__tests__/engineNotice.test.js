import { beforeEach, expect, test, vi } from 'vitest';
import { get } from 'svelte/store';

const config = vi.hoisted(() => ({
    TakeEngineNotice: vi.fn(),
    GetDisplaySettings: () => Promise.resolve({ engine: 'Grebe', level: 'Quick' }),
    GetAnalysisSettings: () => Promise.resolve({ engine: 'Grebe', level: 'Smart' })
}));
const confirmAction = vi.hoisted(() => vi.fn());
vi.mock('../../wailsjs/go/main/Config.js', () => config);
vi.mock('../services/confirmService.js', async (original) => ({ .../** @type {object} */ (await original()), confirmAction }));

import { sayEngineConverted } from '../services/engineNotice.js';
import { MODAL, activeModal, closeModal, configInitialTabStore } from '../stores/uiStore.js';

beforeEach(() => {
    vi.clearAllMocks();
    closeModal();
});

test('a converted choice says the levels it became, and leads to the setting', async () => {
    config.TakeEngineNotice.mockResolvedValue(true);
    confirmAction.mockResolvedValue(true);
    await sayEngineConverted();
    expect(confirmAction.mock.lastCall?.[0]).toContain('Grebe 1-ply (Quick)');
    expect(confirmAction.mock.lastCall?.[0]).toContain('Grebe 2-ply (Smart)');
    expect(get(configInitialTabStore)).toBe('gammonnet');
    expect(get(activeModal)).toBe(MODAL.CONFIG);
});

test('without one, or closed, nothing opens', async () => {
    config.TakeEngineNotice.mockResolvedValue(false);
    await sayEngineConverted();
    expect(confirmAction).not.toHaveBeenCalled();
    config.TakeEngineNotice.mockResolvedValue(true);
    confirmAction.mockResolvedValue(false);
    await sayEngineConverted();
    expect(get(activeModal)).not.toBe(MODAL.CONFIG);
});
