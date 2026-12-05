/**
 * The Stats filter bar reads what the database contains (players, tournaments, engines, date
 * bounds) and persists its fields in Config.yaml.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { get } from 'svelte/store';
import { render, waitFor, fireEvent } from '@testing-library/svelte';
import { showcasePlayerNames } from '../../tests/e2e/helpers/showcasePlayers.js';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    GetAllPlayerNames: vi.fn(),
    GetAllTournaments: vi.fn().mockResolvedValue([]),
    GetStatsAnalysisEngines: vi.fn(),
    GetStatsDateRange: vi.fn(),
    ComputeStats: vi.fn().mockResolvedValue({}),
    GetPlayerTable: vi.fn().mockResolvedValue([])
}));

vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetStatsFilter: vi.fn(),
    SaveStatsFilter: vi.fn().mockResolvedValue(undefined)
}));

vi.mock('../stores/uiStore.js', () => {
    const { writable } = require('svelte/store');
    return { dbMutationCounterStore: writable(0) };
});

vi.mock('../stores/databaseStore.js', () => {
    const { writable } = require('svelte/store');
    return { databasePathStore: writable('/some/db.db'), databaseLoadedStore: writable(true) };
});

import { GetAllPlayerNames, GetStatsAnalysisEngines, GetStatsDateRange } from '../../wailsjs/go/database/Database.js';
import { GetStatsFilter, SaveStatsFilter } from '../../wailsjs/go/main/Config.js';
import { dbMutationCounterStore } from '../stores/uiStore.js';
import { databasePathStore, databaseLoadedStore } from '../stores/databaseStore.js';
import { statsFilterStore, _resetStatsFilterForTests } from '../stores/statsStore.js';
import StatsFilterBar from '../components/stats/StatsFilterBar.svelte';

/** The mocked store is writable; the real one is derived. */
const loadedStore = /** @type {import('svelte/store').Writable<boolean>} */ (/** @type {unknown} */ (databaseLoadedStore));

/** The option elements the player field offers once focused. */
async function options(/** @type {HTMLElement} */ container) {
    await fireEvent.focus(/** @type {HTMLElement} */ (container.querySelector('#fb-player')));
    return /** @type {HTMLElement[]} */ ([...document.querySelectorAll('[role="option"] span')]);
}

/** The player names the field offers once focused. */
async function offered(/** @type {HTMLElement} */ container) {
    return (await options(container)).map((o) => o.title);
}

beforeEach(() => {
    vi.clearAllMocks();
    dbMutationCounterStore.set(0);
    databasePathStore.set('/some/db.db');
    loadedStore.set(true);
    _resetStatsFilterForTests();
    vi.mocked(GetStatsFilter).mockResolvedValue(/** @type {any} */ (null));
    vi.mocked(GetAllPlayerNames).mockResolvedValue([]);
    vi.mocked(GetStatsAnalysisEngines).mockResolvedValue([]);
    vi.mocked(GetStatsDateRange).mockResolvedValue(/** @type {any} */ ({ DateFrom: '2025-01-01', DateTo: '2026-01-01' }));
});

describe('StatsFilterBar with no database open', () => {
    /** @type {string[]} */
    let svelteErrors;
    /** @type {(() => void) | undefined} */
    let restore;

    beforeEach(() => {
        // The branch of loadLists() that never awaits: it used to read back the $state it had
        // just written, so the reload effect depended on its own writes and Svelte gave up with
        // effect_update_depth_exceeded, freezing the whole UI.
        databasePathStore.set('');
        loadedStore.set(false);
        svelteErrors = [];
        // Svelte reports effect_update_depth_exceeded by throwing inside the
        // flush; the message reaches console.error rather than the test body.
        const spy = vi.spyOn(console, 'error').mockImplementation((...args) => {
            svelteErrors.push(args.map(String).join(' '));
        });
        restore = () => spy.mockRestore();
    });

    afterEach(() => restore?.());

    test('mounting does not loop the reload effect', async () => {
        render(StatsFilterBar);
        await waitFor(() => expect(svelteErrors.length + 1).toBeGreaterThan(0));
        await new Promise((r) => setTimeout(r, 50));

        expect(svelteErrors.join('\n')).not.toMatch(/effect_update_depth_exceeded/);
    });

    test('a database mutation re-runs the reload once, without looping', async () => {
        render(StatsFilterBar);
        await new Promise((r) => setTimeout(r, 20));

        dbMutationCounterStore.set(1);
        await new Promise((r) => setTimeout(r, 50));

        expect(svelteErrors.join('\n')).not.toMatch(/effect_update_depth_exceeded/);
    });
});

describe('StatsFilterBar provenance persistence', () => {
    beforeEach(() => {
        vi.mocked(GetAllPlayerNames).mockResolvedValue([{ Name: 'Ada', Count: 1 }]);
        vi.mocked(GetStatsAnalysisEngines).mockResolvedValue(['XG', 'GNUbg']);
        vi.mocked(GetStatsDateRange).mockResolvedValue(/** @type {any} */ (null));
        vi.mocked(GetStatsFilter).mockResolvedValue(/** @type {any} */ ({ player_name: '', decision_type: null, analysis_engine: 'XG', min_analysis_depth: 3 }));
    });

    test('restores and saves the engine and the minimum depth', async () => {
        const { container } = render(StatsFilterBar);
        await waitFor(() => expect(get(statsFilterStore).analysisEngine).toBe('XG'));
        expect(get(statsFilterStore).minAnalysisDepth).toBe(3);

        const depth = /** @type {HTMLInputElement} */ (container.querySelector('#fb-min-depth'));
        expect(depth.value).toBe('3');
        depth.value = '4';
        await fireEvent.change(depth);
        await waitFor(() => expect(SaveStatsFilter).toHaveBeenCalled(), { timeout: 2000 });
        expect(SaveStatsFilter).toHaveBeenLastCalledWith(expect.objectContaining({ analysis_engine: 'XG', min_analysis_depth: 4 }));
    });

    test('the engine is a menu of the stored labels, and choosing one sets the filter', async () => {
        const { container } = render(StatsFilterBar);
        const menu = /** @type {HTMLSelectElement} */ (container.querySelector('select#fb-engine'));
        await waitFor(() => expect(menu.options.length).toBe(3));
        expect(Array.from(menu.options).map((o) => [o.value, o.textContent])).toEqual([
            ['', 'any'],
            ['XG', 'eXtreme Gammon'],
            ['GNUbg', 'GNU Backgammon']
        ]);
        await waitFor(() => expect(menu.value).toBe('XG'));
        menu.value = 'GNUbg';
        await fireEvent.change(menu);
        await waitFor(() => expect(/** @type {any} */ (get(statsFilterStore)).analysisEngine).toBe('GNUbg'));
        menu.value = '';
        await fireEvent.change(menu);
        await waitFor(() => expect(/** @type {any} */ (get(statsFilterStore)).analysisEngine).toBe(''));
    });
});

const BEFORE_MERGE = [
    { Name: 'K. Unger', Count: 3 },
    { Name: 'Kevin Unger', Count: 5 },
    { Name: 'Bob', Count: 4 }
];
const AFTER_MERGE = [
    { Name: 'Kevin Unger', Count: 8 },
    { Name: 'Bob', Count: 4 }
];

describe('StatsFilterBar refresh', () => {
    // Read once at mount, the list went stale after a merge elsewhere in the app.
    beforeEach(() => {
        vi.mocked(GetAllPlayerNames).mockResolvedValue(BEFORE_MERGE);
    });

    test('re-reads the player list when the database changes', async () => {
        const { container } = render(StatsFilterBar);
        await waitFor(async () => {
            expect(await offered(container)).toEqual(BEFORE_MERGE.map((p) => p.Name));
        });

        // A merge happened elsewhere in the app.
        vi.mocked(GetAllPlayerNames).mockResolvedValue(AFTER_MERGE);
        dbMutationCounterStore.update((n) => n + 1);

        await waitFor(async () => {
            const names = await offered(container);
            expect(names).not.toContain('K. Unger');
            expect(names).toContain('Kevin Unger');
        });
    });

    test('drops a selected player who was merged away', async () => {
        // The user had picked the name that is about to disappear.
        vi.mocked(GetStatsFilter).mockResolvedValue(/** @type {any} */ ({ player_name: 'K. Unger' }));

        render(StatsFilterBar);
        await waitFor(() => {
            expect(get(statsFilterStore).playerName).toBe('K. Unger');
        });

        vi.mocked(GetAllPlayerNames).mockResolvedValue(AFTER_MERGE);
        dbMutationCounterStore.update((n) => n + 1);

        // Left in place, the filter would match nothing and every tab would
        // report empty statistics for a player the database no longer knows.
        await waitFor(() => {
            expect(get(statsFilterStore).playerName).toBe('');
        });
    });

    test('keeps a selected player who survived the merge', async () => {
        vi.mocked(GetStatsFilter).mockResolvedValue(/** @type {any} */ ({ player_name: 'Bob' }));

        render(StatsFilterBar);
        await waitFor(() => {
            expect(get(statsFilterStore).playerName).toBe('Bob');
        });

        vi.mocked(GetAllPlayerNames).mockResolvedValue(AFTER_MERGE);
        dbMutationCounterStore.update((n) => n + 1);

        await waitFor(() => {
            expect(GetAllPlayerNames).toHaveBeenCalledTimes(2);
        });
        expect(get(statsFilterStore).playerName).toBe('Bob');
    });
});

// The documentation gallery's mocked list must key every option on a defined Name.
describe('StatsFilterBar with the showcase player list', () => {
    test('mounts one option per player, keyed by a defined name', async () => {
        vi.mocked(GetAllPlayerNames).mockResolvedValue(showcasePlayerNames);
        const { container } = render(StatsFilterBar);
        await waitFor(async () => {
            expect((await options(container)).map((o) => o.title)).toEqual(showcasePlayerNames.map((p) => p.Name));
        });
    });

    test('a long name keeps its full text as the option title', async () => {
        const long = 'Alexandre-Jean-Baptiste de la Tour du Pin Gouvernet de La Charce';
        vi.mocked(GetAllPlayerNames).mockResolvedValue([{ Name: long, Count: 3 }]);
        const { container } = render(StatsFilterBar);
        await waitFor(async () => {
            expect((await options(container))[0]?.title).toBe(long);
        });
    });
});
