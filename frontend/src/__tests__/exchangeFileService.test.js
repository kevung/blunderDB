import { describe, test, expect, vi, beforeEach } from 'vitest';

vi.mock('../services/tabToggles.js', () => ({ showTab: vi.fn() }));
vi.mock('../services/importService.js', () => ({ importDatabase: vi.fn() }));
vi.mock('../services/exportService.js', () => ({ exportDatabase: vi.fn() }));

import { mergeFromFile, exportToFile } from '../services/exchangeFileService.js';
import { showTab } from '../services/tabToggles.js';
import { importDatabase } from '../services/importService.js';
import { exportDatabase } from '../services/exportService.js';
import { exchangeWhatStore, exchangeWithoutStore } from '../stores/transferBasketStore.js';

/** CTRL-MAJ-I / :idb and CTRL-MAJ-S / :edb bring the « Autres bases » panel, pre-filled (ADR-0125). */
describe('the file end of the exchange', () => {
    beforeEach(() => vi.clearAllMocks());

    test('a merge shows the panel, then asks for the file', async () => {
        await mergeFromFile();
        expect(showTab).toHaveBeenCalledWith('elsewhere');
        expect(importDatabase).toHaveBeenCalled();
    });

    test('an export takes the bar’s choice: the whole base for « Tout », its families left out', async () => {
        exchangeWhatStore.set('all');
        exchangeWithoutStore.set(['filters', 'decks']);
        await exportToFile();
        expect(showTab).toHaveBeenCalledWith('elsewhere');
        expect(exportDatabase).toHaveBeenCalledWith({ whole: true, without: ['filters', 'decks'] });
        exchangeWhatStore.set('list');
        exchangeWithoutStore.set(null);
        await exportToFile();
        expect(exportDatabase).toHaveBeenLastCalledWith({ whole: false, without: [] });
    });
});
