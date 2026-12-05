/**
 * TabbedPanel.svelte: tab roles and keys, the active panel, Home and End.
 */
import { describe, test, expect, beforeEach, afterEach, vi } from 'vitest';
import TabbedPanel from '../components/TabbedPanel.svelte';
import { must } from './helpers/must.js';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { get } from 'svelte/store';
import { tick } from 'svelte';
import { activeTabStore } from '../stores/uiStore.js';
import { panels } from '../components/lazyComponents.js';
import { databasePathStore } from '../stores/databaseStore.js';

/**
 * fiche-09: the tab bar was driven only by onmousedown (drag-to-reorder) —
 * no onclick, no onkeydown, no role="tablist"/"tab". Tab + Enter did
 * nothing. This locks the keyboard behaviour added on top of the existing
 * drag: Enter/Space activate the focused tab, arrow keys move focus with a
 * roving tabindex (manual-activation ARIA tabs pattern — arrows move focus
 * only, they don't themselves switch tabs, since switching remounts the
 * panel below).
 *
 * Scope note: tests only navigate to tabs whose panel does nothing on mount
 * until its tab is the active one (matches/tournaments/collections) — see
 * MatchPanel/TournamentPanel/CollectionPanel `visible` guards, derived from
 * activeTabStore — so no Wails backend mocking is needed here.
 */
describe('tabs and keys', () => {
    function noop() {}

    function mount() {
        return render(TabbedPanel, {
            props: {
                onLoadPositionsByFilters: noop,
                onCloseAnalysis: noop,
                onCloseComment: noop,
                onOpenCollection: noop,
                onAddToFilterLibrary: noop
            }
        });
    }

    beforeEach(() => {
        activeTabStore.set('matches');
    });

    afterEach(() => {
        cleanup();
        activeTabStore.set('matches');
    });

    describe('TabbedPanel — l’ordre par défaut', () => {
        // L'ordre suit « calculer / retenir » (ADR-0040 règle 1) : Eval, puis la
        // Référence qui sert à juger l'évaluation, puis Entraînement et Anki.
        test('Entraînement suit Eval et Référence, précède Anki, et est visible par défaut', () => {
            const { container } = mount();
            const ids = [...container.querySelectorAll('[role="tab"]')].map((tab) => tab.getAttribute('data-testid'));
            expect(ids).toContain('tab-training');
            expect(ids.indexOf('tab-reference')).toBe(ids.indexOf('tab-eval') + 1);
            expect(ids.indexOf('tab-training')).toBe(ids.indexOf('tab-reference') + 1);
            expect(ids.indexOf('tab-anki')).toBe(ids.indexOf('tab-training') + 1);
        });
    });

    describe('TabbedPanel — roles', () => {
        test('the tab bar exposes role="tablist" and each tab role="tab"', () => {
            const { container } = mount();
            expect(container.querySelector('[role="tablist"]')).not.toBeNull();
            const tabs = container.querySelectorAll('[role="tab"]');
            expect(tabs.length).toBeGreaterThan(0);
        });

        test('aria-selected reflects activeTabStore', () => {
            const { container } = mount();
            const matchesTab = container.querySelector('[data-testid="tab-matches"]');
            const tournamentsTab = container.querySelector('[data-testid="tab-tournaments"]');
            expect(must(matchesTab).getAttribute('aria-selected')).toBe('true');
            expect(must(tournamentsTab).getAttribute('aria-selected')).toBe('false');
        });
    });

    describe('TabbedPanel — keyboard activation (Enter/Space)', () => {
        test('Enter on a focused tab activates it', async () => {
            const { container } = mount();
            const tournamentsTab = container.querySelector('[data-testid="tab-tournaments"]');

            await fireEvent.keyDown(must(tournamentsTab), { key: 'Enter' });
            await tick();

            expect(get(activeTabStore)).toBe('tournaments');
            expect(must(tournamentsTab).getAttribute('aria-selected')).toBe('true');
        });

        test('Space on a focused tab activates it', async () => {
            const { container } = mount();
            const collectionsTab = container.querySelector('[data-testid="tab-collections"]');

            await fireEvent.keyDown(must(collectionsTab), { key: ' ' });
            await tick();

            expect(get(activeTabStore)).toBe('collections');
        });
    });

    describe('TabbedPanel — roving tabindex + arrow navigation', () => {
        test('only the selected tab is tabbable initially', () => {
            const { container } = mount();
            const matchesTab = container.querySelector('[data-testid="tab-matches"]');
            const tournamentsTab = container.querySelector('[data-testid="tab-tournaments"]');
            expect(must(matchesTab).getAttribute('tabindex')).toBe('0');
            expect(must(tournamentsTab).getAttribute('tabindex')).toBe('-1');
        });

        test('ArrowRight moves focus to the next tab without switching tabs', async () => {
            const { container } = mount();
            const matchesTab = container.querySelector('[data-testid="tab-matches"]');
            const tournamentsTab = container.querySelector('[data-testid="tab-tournaments"]');

            /** @type {HTMLElement} */ (must(matchesTab)).focus();
            await fireEvent.keyDown(must(matchesTab), { key: 'ArrowRight' });
            await tick();

            expect(document.activeElement).toBe(tournamentsTab);
            expect(must(tournamentsTab).getAttribute('tabindex')).toBe('0');
            expect(must(matchesTab).getAttribute('tabindex')).toBe('-1');
            // Manual activation: moving focus does not select the tab.
            expect(get(activeTabStore)).toBe('matches');
        });

        test('ArrowLeft from the first tab wraps to the last tab', async () => {
            const { container } = mount();
            const tabs = container.querySelectorAll('[role="tab"]');
            const firstTab = tabs[0];
            const lastTab = tabs[tabs.length - 1];

            /** @type {HTMLElement} */ (firstTab).focus();
            await fireEvent.keyDown(firstTab, { key: 'ArrowLeft' });
            await tick();

            expect(document.activeElement).toBe(lastTab);
            expect(get(activeTabStore)).toBe('matches');
        });

        test('a tab activated via Enter becomes the new roving tabindex target', async () => {
            const { container } = mount();
            const tournamentsTab = container.querySelector('[data-testid="tab-tournaments"]');
            const matchesTab = container.querySelector('[data-testid="tab-matches"]');

            /** @type {HTMLElement} */ (must(tournamentsTab)).focus();
            await fireEvent.keyDown(must(tournamentsTab), { key: 'Enter' });
            await tick();

            expect(must(tournamentsTab).getAttribute('tabindex')).toBe('0');
            expect(must(matchesTab).getAttribute('tabindex')).toBe('-1');
        });
    });
});

/**
 * The bottom panel fetches its active tab at once, with or without a database: nothing covers it.
 */
describe('active panel', () => {
    function noop() {}

    const mount = () =>
        render(TabbedPanel, {
            props: { onLoadPositionsByFilters: noop, onCloseAnalysis: noop, onCloseComment: noop, onOpenCollection: noop, onAddToFilterLibrary: noop }
        });

    /** @type {import('vitest').MockInstance} */
    let load;

    beforeEach(() => {
        load = vi.spyOn(panels, 'load').mockResolvedValue(undefined);
        activeTabStore.set('matches');
        databasePathStore.set('');
    });

    afterEach(() => {
        cleanup();
        vi.restoreAllMocks();
        databasePathStore.set('');
    });

    describe('TabbedPanel', () => {
        test('the default tab is Matches', () => {
            expect(get(activeTabStore)).toBe('matches');
        });

        test('without a database, the active panel is fetched', async () => {
            mount();
            await tick();
            expect(load).toHaveBeenCalledWith('matches');
        });
    });
});

/**
 * Home / End on a tab move the tab focus and stop there: they must not also reach the global
 * handler, where they jump to the first / last position.
 */
describe('Home and End', () => {
    afterEach(cleanup);

    test('Home and End on a tab do not bubble', async () => {
        const noop = () => {};
        const { container } = render(TabbedPanel, { props: { onLoadPositionsByFilters: noop, onCloseAnalysis: noop, onCloseComment: noop, onOpenCollection: noop, onAddToFilterLibrary: noop } });
        let reached = 0;
        const spy = () => reached++;
        document.addEventListener('keydown', spy);
        const tab = /** @type {HTMLElement} */ (container.querySelector('[role="tab"]'));
        await fireEvent.keyDown(tab, { key: 'End' });
        await fireEvent.keyDown(tab, { key: 'Home' });
        document.removeEventListener('keydown', spy);
        expect(reached).toBe(0);
    });
});
