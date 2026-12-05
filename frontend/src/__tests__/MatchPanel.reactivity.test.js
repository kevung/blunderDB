/**
 * MatchPanel.reactivity.test.js
 *
 * Vérifie que MatchPanel réagit correctement aux changements de openPanels :
 * - loadMatches (= ListMatches) n'est appelé que lorsque le panel s'ouvre
 * - Plusieurs ouvertures successives déclenchent autant d'appels
 * - Pas de race condition avec des bascules rapides
 *
 * Pattern : vi.mock hoisted → render(MatchPanel) → mutate openPanels → await tick() → assert calls.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup } from '@testing-library/svelte';
import { tick } from 'svelte';

// ── Wails mock ───────────────────────────────────────────────────────────────
vi.mock('../../wailsjs/go/database/Database.js', async () =>
    (await import('./helpers/matchPanelDatabase.js')).matchPanelDatabase({
        CountMatches: vi.fn(() => Promise.resolve(0))
    })
);

// ── Stores ───────────────────────────────────────────────────────────────────
import { matchPanelRefreshTriggerStore, activeTabStore } from '../stores/uiStore.js';
import { lastVisitedMatchStore } from '../stores/positionStore.js';
import { tournamentsStore } from '../stores/tournamentStore.js';
import { databasePathStore } from '../stores/databaseStore.js';

// ── DB mock ref (pour vérifier les appels) ────────────────────────────────────
import { ListMatches } from '../../wailsjs/go/database/Database.js';

// ── Composant ────────────────────────────────────────────────────────────────
import MatchPanel from '../components/MatchPanel.svelte';

// ── Reset stores ─────────────────────────────────────────────────────────────
function resetStores() {
    // A database must appear open: MatchPanel only loads when databaseLoadedStore
    // (derived from a non-empty databasePathStore) is true.
    databasePathStore.set('/tmp/test.db');
    activeTabStore.set('analysis');
    matchPanelRefreshTriggerStore.set(0);
    tournamentsStore.set([]);
    lastVisitedMatchStore.set({ matchID: null, currentIndex: 0, gameNumber: 1 });
}

/** What a step of a case does to the panel: open its tab, leave it, or ask for a refresh. */
const STEPS = {
    open: () => activeTabStore.set('matches'),
    close: () => activeTabStore.set('analysis'),
    refresh: () => matchPanelRefreshTriggerStore.update((n) => n + 1)
};

describe('MatchPanel — the list loads once per opening and per refresh while open', () => {
    beforeEach(() => {
        resetStores();
        vi.clearAllMocks();
    });
    afterEach(cleanup);

    // A number in a script is the count of loads expected at that point.
    test.each(
        /** @type {[string, (keyof typeof STEPS | number)[]][]} */ ([
            ['closed at mount: nothing is loaded', [0]],
            ['opened: one load', ['open', 1]],
            ['closed then reopened: a second load', ['open', 1, 'close', 'open', 2]],
            ['five alternate openings: five loads', ['open', 'close', 'open', 'close', 'open', 'close', 'open', 'close', 'open', 'close', 5]],
            ['a refresh while open reloads', ['open', 1, 'refresh', 2]],
            ['a refresh while closed loads nothing', ['refresh', 0]]
        ])
    )('%s', async (_, script) => {
        render(MatchPanel);
        // Two ticks: the visibility effect's async load would land on the second.
        await tick();
        await tick();
        for (const step of script) {
            if (typeof step === 'number') {
                expect(ListMatches).toHaveBeenCalledTimes(step);
                continue;
            }
            STEPS[step]();
            await tick();
            await tick();
        }
    });

    // ── Test 7 : montage différé, base déjà ouverte → une seule charge ──────
    test('T7 — montage avec panel ouvert et trigger déjà incrémenté : ListMatches appelé une fois', async () => {
        // The panel mounts after the database opened: the trigger already moved and the
        // panel is visible. Neither is news to the panel; it loads exactly once.
        matchPanelRefreshTriggerStore.set(3);
        activeTabStore.set('matches');
        render(MatchPanel);
        await tick();
        await tick();
        await tick();

        expect(ListMatches).toHaveBeenCalledTimes(1);
    });
});
