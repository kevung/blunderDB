/**
 * SearchPanel.svelte: keys from a focused field, replayed filters, the save-filter dialog.
 */
import { describe, test, expect, vi, afterEach } from 'vitest';
import SearchPanel from '../components/SearchPanel.svelte';
import { must } from './helpers/must.js';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import { registerKeys } from '../services/keyDispatch.js';
import { activeTabStore } from '../stores/uiStore.js';
import { searchHistoryStore } from '../stores/searchHistoryStore.js';
import { filterLibraryStore } from '../stores/filterLibraryStore.js';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    SaveSearchHistory: vi.fn(() => Promise.resolve()),
    LoadSearchHistory: vi.fn(() => Promise.resolve([])),
    DeleteSearchHistoryEntry: vi.fn(() => Promise.resolve()),
    LoadFilters: vi.fn(() => Promise.resolve([])),
    DeleteFilter: vi.fn(() => Promise.resolve()),
    LoadEditPosition: vi.fn(() => Promise.resolve(null)),
    LoadExcludePosition: vi.fn(() => Promise.resolve(null))
}));

/**
 * While a field of the search form has the focus, the panel keeps the bare keys and Tab
 * (moving between fields) but lets Escape through to the global dispatcher, which blurs the
 * field: without it the user would be stuck in the field with no keyboard way out.
 */
describe('keys from a focused field', () => {
    afterEach(() => {
        cleanup();
        activeTabStore.set('matches');
    });

    async function mountWithFocusedField() {
        activeTabStore.set('search');
        const { container } = render(SearchPanel, { props: { onLoadPositionsByFilters: () => {}, onAddToFilterLibrary: () => {} } });
        await tick();
        const field = container.querySelector('.filter-checkbox input');
        expect(field).not.toBeNull();
        /** @type {HTMLElement} */ (must(field)).focus();
        const reachedWindow = vi.fn();
        const done = registerKeys('global', reachedWindow);
        return { field, reachedWindow, done };
    }

    describe('SearchPanel — keys from a focused field', () => {
        test('Escape reaches the global dispatcher on window', async () => {
            const { field, reachedWindow, done } = await mountWithFocusedField();
            await fireEvent.keyDown(must(field), { key: 'Escape' });
            expect(reachedWindow).toHaveBeenCalledTimes(1);
            expect(reachedWindow.mock.calls[0][0].key).toBe('Escape');
            done();
        });

        test('bare keys and Tab stay with the field', async () => {
            const { field, reachedWindow, done } = await mountWithFocusedField();
            await fireEvent.keyDown(must(field), { key: 'j' });
            await fireEvent.keyDown(must(field), { key: 'ArrowRight' });
            await fireEvent.keyDown(must(field), { key: 'Tab', code: 'Tab' });
            expect(reachedWindow).not.toHaveBeenCalled();
            done();
        });

        test('outside the search tab the panel does not intercept anything', async () => {
            const { field, reachedWindow, done } = await mountWithFocusedField();
            activeTabStore.set('analysis');
            await tick();
            await fireEvent.keyDown(must(field), { key: 'j' });
            expect(reachedWindow).toHaveBeenCalledTimes(1);
            done();
        });
    });
});

/**
 * SearchPanel.replaySearchFilters.test.js — #203
 *
 * `s D xD65` excludes the 6-5 roll; double-clicking the same line in the
 * search-history tab used to bring the 6-5 back, silently: `xD` (exclude
 * dice), `id` (position id) and the derived comment-presence mode were parsed
 * on the typed-command path (commandProcessor.js's parseFilters) but dropped
 * on the history/library replay path (searchFilterService.js's
 * parseSearchCommand, which had its own, less complete copy of the grammar).
 * Both paths now share one parser (parseSearchTokens); this locks the replay
 * path so the fields it used to drop reach onLoadPositionsByFilters again.
 */
describe('replayed filters', () => {
    afterEach(() => {
        cleanup();
        searchHistoryStore.set([]);
        filterLibraryStore.set([]);
    });

    async function replayHistoryEntry(/** @type {string} */ command) {
        searchHistoryStore.set(/** @type {any} */ ([{ timestamp: 1700000000000, command, position: null, excludePosition: null }]));
        const onLoadPositionsByFilters = vi.fn();
        const utils = render(SearchPanel, { props: { onLoadPositionsByFilters, onAddToFilterLibrary: vi.fn() } });
        await tick();

        // Switch to the "history" sub-tab (index 1, as in SearchPanel.saveFilterDialog.test.js).
        const subTabButtons = utils.container.querySelectorAll('.sub-tab-btn');
        await fireEvent.click(subTabButtons[1]);
        await tick();

        const row = utils.container.querySelector('.history-table tbody tr');
        expect(row).not.toBeNull();
        await fireEvent.dblClick(must(row));
        await tick();

        expect(onLoadPositionsByFilters).toHaveBeenCalledTimes(1);
        return onLoadPositionsByFilters.mock.calls[0][0];
    }

    describe('SearchPanel — replaying a history entry keeps every filter (#203)', () => {
        test('xD (exclude-dice) survives the double-click replay', async () => {
            const opts = await replayHistoryEntry('s D xD65');
            expect(opts.diceRollFilter).toBe(true);
            expect(opts.exceptDiceFilter).toBe('65');
        });

        test('several xD tokens survive, joined with ";"', async () => {
            const opts = await replayHistoryEntry('s xD65 xD54');
            expect(opts.exceptDiceFilter).toBe('65;54');
        });

        test('id (position id) survives the double-click replay', async () => {
            const opts = await replayHistoryEntry('s id5,10');
            expect(opts.positionIDsFilter).toBe('5,10');
        });

        // #362 : `n`, `gt:` et `#tag` étaient lus au rejeu et jamais transmis.
        // Le filtre de la bibliothèque rejoue par le même executeSearch.
        test('n (rencontres) survives the double-click replay', async () => {
            expect((await replayHistoryEntry('s n>3')).encounterFilter).toBe('n>3');
            expect((await replayHistoryEntry('s n2,5')).encounterFilter).toBe('n2,5');
        });

        test('gt: (plan de jeu) and #tag survive the double-click replay', async () => {
            const opts = await replayHistoryEntry('s gt:holding #prime');
            expect(opts.gameTypeFilter).toBe('holding');
            expect(opts.tagFilter).toBe('#prime');
        });

        test('co/xco keep resolving to the right comment presence on replay', async () => {
            expect((await replayHistoryEntry('s co')).filters).toContain('co');
            expect((await replayHistoryEntry('s xco')).filters).toContain('xco');
        });
    });
});

/**
 * fiche-09: the "save this search as a filter" mini-dialog (search history →
 * bookmark icon) had no role="dialog", no focus trap, no Escape, no
 * autofocus — plain divs styled to look like a dialog but invisible to
 * assistive tech and unusable from the keyboard. This locks the fix: the
 * dialog now gets role="dialog" + aria-modal, use:trapFocus (which also
 * autofocuses the name field), and Escape closes it.
 */
describe('save-filter dialog', () => {
    afterEach(() => {
        cleanup();
        searchHistoryStore.set([]);
        filterLibraryStore.set([]);
    });

    function noop() {}

    async function openSaveDialog() {
        searchHistoryStore.set(/** @type {any} */ ([{ timestamp: 1700000000000, command: 't"blunder"', position: null, excludePosition: null }]));
        const utils = render(SearchPanel, {
            props: { onLoadPositionsByFilters: noop, onAddToFilterLibrary: vi.fn().mockResolvedValue(undefined) }
        });
        await tick();

        // Switch to the "history" sub-tab, where the bookmark action lives.
        const subTabButtons = utils.container.querySelectorAll('.sub-tab-btn');
        await fireEvent.click(subTabButtons[1]);
        await tick();

        const bookmarkBtn = utils.container.querySelector('.action-btn');
        expect(bookmarkBtn).not.toBeNull();
        await fireEvent.click(must(bookmarkBtn));
        await tick();

        return utils;
    }

    describe('SearchPanel — save-filter dialog accessibility', () => {
        test('opens as a labelled dialog with the name field auto-focused', async () => {
            const { container } = await openSaveDialog();

            const dialog = container.querySelector('[role="dialog"]');
            expect(dialog).not.toBeNull();
            expect(must(dialog).getAttribute('aria-modal')).toBe('true');
            expect(must(dialog).hasAttribute('aria-label')).toBe(true);

            const input = container.querySelector('#filterNameInput');
            expect(input).not.toBeNull();
            expect(document.activeElement).toBe(input);
        });

        test('Escape closes the dialog', async () => {
            const { container } = await openSaveDialog();

            const dialog = container.querySelector('[role="dialog"]');
            await fireEvent.keyDown(must(dialog), { key: 'Escape' });
            await tick();

            expect(container.querySelector('[role="dialog"]')).toBeNull();
        });
    });
});
