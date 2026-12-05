/**
 * AnkiPanel.exportApkg.test.js — a deck row's export button asks where to
 * write the package, then exports that deck in the interface language; a
 * cancelled dialog exports nothing.
 */
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', async () => (await import('./helpers/ankiPanelHarness.js')).ankiDatabaseMock());

vi.mock('../../wailsjs/go/gui/App.js', () => ({
    OpenExportApkgDialog: vi.fn(() => Promise.resolve('/tmp/Alpha.apkg'))
}));

import * as db from '../../wailsjs/go/database/Database.js';
import { OpenExportApkgDialog } from '../../wailsjs/go/gui/App.js';
import AnkiPanel from '../components/AnkiPanel.svelte';
import { ankiDecksStore, selectedAnkiDeckStore, ankiViewModeStore } from '../stores/ankiStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { statusBarTextStore } from '../stores/uiStore.js';
import { language, tMsg } from '../i18n';
import { settle } from './helpers/ankiPanelHarness.js';

const DECKS = [{ id: 1, name: 'Alpha', description: '', sourceType: 'collection', sourceId: 7, cardCount: 3, newCount: 2, dueCount: 2 }];

beforeEach(() => {
    vi.clearAllMocks();
    databasePathStore.set('/tmp/test.db');
    vi.mocked(db.GetAllAnkiDecks).mockResolvedValue(/** @type {any} */ (DECKS));
    ankiDecksStore.set(DECKS);
    selectedAnkiDeckStore.set(null);
    ankiViewModeStore.set('list');
});

afterEach(() => {
    cleanup();
    databasePathStore.set('');
});

describe('AnkiPanel .apkg export', () => {
    test('exports the deck to the chosen path, in the interface language', async () => {
        const { getByTestId } = render(AnkiPanel);
        await settle();
        await fireEvent.click(getByTestId('anki-export-apkg'));
        await settle();
        expect(OpenExportApkgDialog).toHaveBeenCalledWith('Alpha.apkg');
        expect(db.ExportAnkiPackage).toHaveBeenCalledWith(1, 0, get(language), '/tmp/Alpha.apkg');
        expect(get(statusBarTextStore)).toEqual(tMsg('anki.apkgExported', { name: 'Alpha', count: 3 }));
        // The button acts on its row; it does not open the deck.
        expect(get(selectedAnkiDeckStore)).toBeNull();
    });

    test('a cancelled dialog exports nothing', async () => {
        vi.mocked(OpenExportApkgDialog).mockResolvedValueOnce('');
        const { getByTestId } = render(AnkiPanel);
        await settle();
        await fireEvent.click(getByTestId('anki-export-apkg'));
        await settle();
        expect(db.ExportAnkiPackage).not.toHaveBeenCalled();
    });
});
