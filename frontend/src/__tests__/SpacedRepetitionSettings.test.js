import { describe, test, expect, vi, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { must } from './helpers/must.js';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    GetAnkiDefaults: vi.fn(() => Promise.resolve({ newPerDay: 50, sessionLimit: null, dayStartHour: 4, requestRetention: 0.9, maximumInterval: 365, enableFuzz: true })),
    SaveAnkiDefaults: vi.fn(() => Promise.resolve()),
    GetAllAnkiDecks: vi.fn(() => Promise.resolve([])),
    GetAllCollections: vi.fn(() => Promise.resolve([]))
}));

import * as db from '../../wailsjs/go/database/Database.js';
import SpacedRepetitionSettings from '../components/SpacedRepetitionSettings.svelte';

afterEach(cleanup);

// ADR-0123 rule 4: the library defaults are edited here; no cap is null, not 0.
describe('the spaced-repetition defaults', () => {
    test('open on the library values and save a lifted cap as null', async () => {
        const { container } = render(SpacedRepetitionSettings);
        await vi.waitFor(() => expect(db.GetAnkiDefaults).toHaveBeenCalled());
        await vi.waitFor(() => expect(/** @type {HTMLInputElement} */ (must(container.querySelector('[data-testid="srs-new-per-day"]'))).value).toBe('50'));
        await fireEvent.click(must(container.querySelector('[data-testid="srs-new-limited"]')));
        await vi.waitFor(() => expect(db.SaveAnkiDefaults).toHaveBeenCalledWith(expect.objectContaining({ newPerDay: null, sessionLimit: null, dayStartHour: 4 })));
    });
});
