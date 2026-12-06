/**
 * ankiService.test.js — the deck logic behind AnkiPanel: parsing a deck's
 * stored search, syncing decks with their source, and walking a review or
 * cram session, with the Wails bindings mocked.
 */
import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    CreateAnkiDeck: vi.fn(() => Promise.resolve(42)),
    GetAllAnkiDecks: vi.fn(() => Promise.resolve([])),
    UpdateAnkiDeckParams: vi.fn(() => Promise.resolve()),
    DeleteAnkiDeck: vi.fn(() => Promise.resolve()),
    SyncAnkiDeck: vi.fn(() => Promise.resolve()),
    SyncAnkiDeckWithPositions: vi.fn(() => Promise.resolve()),
    GetAnkiDeckStats: vi.fn(() => Promise.resolve({ dueCount: 1, totalCount: 3 })),
    CountAnkiDeckPositions: vi.fn(() => Promise.resolve(2)),
    ListAnkiDeckPositionIDs: vi.fn((/** @type {number} */ _deck, offset = 0, limit = 0) => Promise.resolve([10, 11].slice(offset, limit > 0 ? offset + limit : undefined))),
    IndexOfAnkiDeckPosition: vi.fn((/** @type {number} */ _deck, /** @type {number} */ id) => Promise.resolve([10, 11].indexOf(id))),
    GetNextAnkiCard: vi.fn(() => Promise.resolve(null)),
    GetRandomAnkiCard: vi.fn(() => Promise.resolve(null)),
    ReviewAnkiCard: vi.fn(() => Promise.resolve(null)),
    ResetAnkiDeck: vi.fn(() => Promise.resolve()),
    GetAllCollections: vi.fn(() => Promise.resolve([])),
    LoadPositionIDsByFilters: vi.fn(() => Promise.resolve([])),
    ListPositionIDs: vi.fn(() => Promise.resolve([]))
}));
vi.mock('../utils/logger.js', () => ({ logger: { error: vi.fn(), perf: (/** @type {number} */ _n, /** @type {() => unknown} */ f) => f() } }));

import * as db from '../../wailsjs/go/database/Database.js';
import { logger } from '../utils/logger.js';
import { ankiDecksStore, selectedAnkiDeckStore, ankiReviewCardStore, ankiDeckStatsStore, ankiViewModeStore } from '../stores/ankiStore.js';
import { positionsStore, positionStore, emptyPosition } from '../stores/positionStore.js';
import { domain } from '../../wailsjs/go/models.js';
import { currentPositionIndexStore } from '../stores/uiStore.js';
import {
    parseSourceCommand,
    buildSearchSource,
    mergeIds,
    stateLabel,
    sourceLabel,
    resumedSessionCount,
    canStudy,
    canCram,
    sessionLimitOf,
    sessionLimitReached,
    resolveSearchDeckIds,
    syncDeckCards,
    syncAllDecksAndReload,
    createDeck,
    deleteDeck,
    selectDeck,
    saveDeckParams,
    startSession,
    reviewCard,
    nextCramCard
} from '../services/ankiService.js';

const card = (/** @type {number} */ id, /** @type {number} */ posId) => domain.AnkiReviewCard.createFrom({ card: { id, state: 0 }, position: { id: posId, board: [] } });

beforeEach(() => {
    vi.clearAllMocks();
    ankiDecksStore.set([]);
    selectedAnkiDeckStore.set(null);
    ankiReviewCardStore.set(null);
    ankiDeckStatsStore.set(null);
    ankiViewModeStore.set('list');
    positionsStore.set([]);
    positionStore.set(emptyPosition());
    currentPositionIndexStore.set(-1);
});

const tk = (/** @type {string} */ k) => k;

/** The card a session call returned; the service types it as a bare object. */
const reviewed = (/** @type {object | null} */ result) => /** @type {import('../../wailsjs/go/models').domain.AnkiReviewCard} */ (must(result));

describe('pure helpers', () => {
    test('parseSourceCommand reads the JSON document and the legacy comma list', () => {
        expect(parseSourceCommand(JSON.stringify({ command: 's e>0.1', position: '{"cube":1}', ids: [1, 2] }))).toEqual({ command: 's e>0.1', position: { cube: 1 }, ids: [1, 2] });
        expect(parseSourceCommand(JSON.stringify({ ids: [5] }))).toEqual({ command: null, position: {}, ids: [5] });
        expect(parseSourceCommand('3, 4,x,5')).toEqual({ command: null, position: {}, ids: [3, 4, 5] });
        expect(parseSourceCommand('')).toEqual({ command: null, position: {}, ids: [] });
    });

    test('buildSearchSource keeps the command and board when there was a search, the ids otherwise', () => {
        expect(JSON.parse(buildSearchSource({ command: 's', position: '{}' }, [1]))).toEqual({ command: 's', position: '{}', ids: [1] });
        expect(JSON.parse(buildSearchSource(null, [1, 2]))).toEqual({ ids: [1, 2] });
    });

    test('mergeIds keeps search order, appends stored ids, drops duplicates', () => {
        expect(mergeIds([3, 1], [1, 2, 3])).toEqual([3, 1, 2]);
    });

    test('stateLabel names the four FSRS states', () => {
        expect([0, 1, 2, 3, 9].map((n) => stateLabel(n, tk))).toEqual(['anki.state.new', 'anki.state.learning', 'anki.state.review', 'anki.state.relearning', '?']);
    });

    test('sourceLabel names the collection, else the stored command, else "Search"', () => {
        const colls = [{ id: 7, name: 'Openings' }];
        expect(sourceLabel({ sourceType: 'collection', sourceId: 7 }, colls, tk)).toBe('Openings');
        expect(sourceLabel({ sourceType: 'collection', sourceId: 8 }, colls, tk)).toBe('anki.sourceCollectionN');
        expect(sourceLabel({ sourceType: 'search', sourceCommand: JSON.stringify({ command: 's b>0.05' }) }, [], tk)).toBe('s b>0.05');
        expect(sourceLabel({ sourceType: 'search', sourceCommand: '1,2' }, [], tk)).toBe('anki.sourceSearch');
        expect(sourceLabel({ sourceType: 'search', sourceCommand: '' }, [], tk)).toBe('anki.sourceSearch');
    });

    test('resumedSessionCount resumes only a paused FSRS session on the same deck', () => {
        const deck = { id: 1 };
        expect(resumedSessionCount({ deckId: 1, sessionCount: 4 }, deck)).toBe(4);
        expect(resumedSessionCount({ deckId: 2, sessionCount: 4 }, deck)).toBe(0);
        expect(resumedSessionCount({ deckId: 1, sessionCount: 4 }, deck, true)).toBe(0);
        expect(resumedSessionCount(null, deck)).toBe(0);
    });

    test('canStudy needs due cards, canCram only needs cards', () => {
        expect(canStudy({ dueCount: 0, totalCount: 3 })).toBe(false);
        expect(canCram({ dueCount: 0, totalCount: 3 })).toBe(true);
        expect(canStudy({ dueCount: 2, totalCount: 3 })).toBe(true);
        expect(canCram({ dueCount: 0, totalCount: 0 })).toBe(false);
        expect(canStudy(null)).toBe(false);
    });
});

describe('resolveSearchDeckIds', () => {
    test('returns the stored ids when no command was stored', async () => {
        expect(await resolveSearchDeckIds(JSON.stringify({ ids: [4, 5] }))).toEqual([4, 5]);
        expect(db.LoadPositionIDsByFilters).not.toHaveBeenCalled();
    });

    test('re-runs a bare `s` on the stored board and merges the stored ids in', async () => {
        vi.mocked(db.LoadPositionIDsByFilters).mockResolvedValueOnce([9, 4]);
        const ids = await resolveSearchDeckIds(JSON.stringify({ command: 's', position: '{"cube":1}', ids: [4, 5] }));
        expect(db.LoadPositionIDsByFilters).toHaveBeenCalledTimes(1);
        expect(ids).toEqual([9, 4, 5]);
    });

    test('a filtered command goes through the command parser', async () => {
        vi.mocked(db.LoadPositionIDsByFilters).mockResolvedValueOnce([1]);
        const ids = await resolveSearchDeckIds(JSON.stringify({ command: 's e>0.1', position: '{}', ids: [] }));
        expect(ids).toEqual([1]);
        const payload = vi.mocked(db.LoadPositionIDsByFilters).mock.calls[0][0];
        expect(payload).toBeTruthy();
    });

    // Une commande refusée ne lance rien : sans son jeton, la recherche
    // rendrait toute la base filtrée par le reste.
    for (const command of ['s like42*', 's like42<12* e>0.1', 's like42', 's like']) {
        test(`${command} keeps the deck's frozen ids and runs no search`, async () => {
            const ids = await resolveSearchDeckIds(JSON.stringify({ command, position: '{}', ids: [4, 5] }));
            expect(db.LoadPositionIDsByFilters).not.toHaveBeenCalled();
            expect(ids).toEqual([4, 5]);
        });
    }

    test('a failing search is logged and yields no ids', async () => {
        vi.mocked(db.LoadPositionIDsByFilters).mockRejectedValueOnce(new Error('boom'));
        expect(await resolveSearchDeckIds(JSON.stringify({ command: 's', position: '{}', ids: [1] }))).toEqual([]);
        expect(logger.error).toHaveBeenCalled();
    });
});

describe('syncing', () => {
    test('a collection deck syncs from its collection', async () => {
        await syncDeckCards({ id: 3, sourceType: 'collection' });
        expect(db.SyncAnkiDeck).toHaveBeenCalledWith(3);
        expect(db.SyncAnkiDeckWithPositions).not.toHaveBeenCalled();
    });

    test('a search deck syncs from its resolved ids, and is left alone when they are empty', async () => {
        await syncDeckCards({ id: 3, sourceType: 'search', sourceCommand: JSON.stringify({ ids: [1, 2] }) });
        expect(db.SyncAnkiDeckWithPositions).toHaveBeenCalledWith(3, [1, 2]);

        await syncDeckCards({ id: 4, sourceType: 'search', sourceCommand: JSON.stringify({ ids: [] }) });
        expect(db.SyncAnkiDeckWithPositions).toHaveBeenCalledTimes(1);
        expect(db.SyncAnkiDeck).not.toHaveBeenCalled();
    });

    test('syncAllDecksAndReload syncs every deck, survives one failing, then reloads the store', async () => {
        const decks = [
            { id: 1, name: 'a', sourceType: 'collection' },
            { id: 2, name: 'b', sourceType: 'collection' }
        ];
        vi.mocked(db.GetAllAnkiDecks).mockResolvedValue(decks.map((d) => domain.AnkiDeck.createFrom(d)));
        /** @type {import('vitest').Mock} */ (db.SyncAnkiDeck).mockImplementation((id) => (id === 1 ? Promise.reject(new Error('x')) : Promise.resolve()));
        await syncAllDecksAndReload();
        expect(db.SyncAnkiDeck).toHaveBeenCalledTimes(2);
        expect(logger.error).toHaveBeenCalledWith('Error syncing deck "a":', expect.any(Error));
        expect(get(ankiDecksStore)).toEqual(decks);
    });
});

describe('deck lifecycle', () => {
    test('createDeck from a collection creates, syncs, reloads and returns the id', async () => {
        const id = await createDeck({ name: 'N', sourceType: 'collection', sourceId: 7 });
        expect(id).toBe(42);
        expect(db.CreateAnkiDeck).toHaveBeenCalledWith('N', '', 'collection', 7, '');
        expect(db.SyncAnkiDeck).toHaveBeenCalledWith(42);
        expect(db.GetAllAnkiDecks).toHaveBeenCalled();
    });

    test('createDeck from a search stores the search and syncs the matched ids', async () => {
        vi.mocked(db.LoadPositionIDsByFilters).mockResolvedValueOnce([8]);
        await createDeck({ name: 'S', sourceType: 'search', sourceId: 99, lastSearch: { command: 's', position: '{}' }, positionIds: [8, 9] });
        const [, , type, sourceId, sourceCommand] = vi.mocked(db.CreateAnkiDeck).mock.calls[0];
        expect(type).toBe('search');
        expect(sourceId).toBe(0);
        expect(JSON.parse(sourceCommand)).toEqual({ command: 's', position: '{}', ids: [8, 9] });
        expect(db.SyncAnkiDeckWithPositions).toHaveBeenCalledWith(42, [8, 9]);
    });

    test('a deck made while browsing a list by windows carries its descriptor, then its ids', async () => {
        const source = { count: async () => 3, window: async () => [], indexOf: async () => -1 };
        await positionsStore.setSource(source);
        const payload = { gamePhaseFilter: 'bearoff' };
        vi.mocked(db.LoadPositionIDsByFilters).mockResolvedValueOnce([4, 5, 6]);
        await createDeck({ name: 'P', sourceType: 'search', sourceId: 0, lastSearch: null, positionIds: [], origin: { kind: 'search', payload } });
        expect(JSON.parse(must(vi.mocked(db.CreateAnkiDeck).mock.calls.at(-1))[4])).toEqual({ ids: [], payload });
        expect(db.LoadPositionIDsByFilters).toHaveBeenLastCalledWith(payload);
        expect(db.SyncAnkiDeckWithPositions).toHaveBeenLastCalledWith(42, [4, 5, 6]);

        vi.mocked(db.ListPositionIDs).mockResolvedValueOnce([1, 2, 3]);
        await createDeck({ name: 'L', sourceType: 'search', sourceId: 0, lastSearch: null, positionIds: [], origin: { kind: 'library' } });
        expect(JSON.parse(must(vi.mocked(db.CreateAnkiDeck).mock.calls.at(-1))[4])).toEqual({ ids: [], library: true });
        expect(db.SyncAnkiDeckWithPositions).toHaveBeenLastCalledWith(42, [1, 2, 3]);
        positionsStore.setIds([]);
    });

    test('deleteDeck clears the selection only when the deleted deck was selected', async () => {
        selectedAnkiDeckStore.set({ id: 5 });
        ankiViewModeStore.set('review');
        await deleteDeck(6);
        expect(get(selectedAnkiDeckStore)).toEqual({ id: 5 });
        expect(get(ankiViewModeStore)).toBe('review');
        await deleteDeck(5);
        expect(get(selectedAnkiDeckStore)).toBeNull();
        expect(get(ankiViewModeStore)).toBe('list');
    });

    test('selectDeck loads the stats and makes the deck positions the counted list', async () => {
        await selectDeck({ id: 5 });
        expect(get(selectedAnkiDeckStore)).toEqual({ id: 5 });
        expect(get(ankiDeckStatsStore)).toEqual({ dueCount: 1, totalCount: 3 });
        expect(get(positionsStore)).toMatchObject({ ids: null, length: 2, paged: true });
        expect(db.CountAnkiDeckPositions).toHaveBeenCalledWith(5);
        expect(get(currentPositionIndexStore)).toBe(0);
    });

    test('saveDeckParams updates, reloads and refreshes the selected deck object', async () => {
        selectedAnkiDeckStore.set({ id: 5, requestRetention: 0.9 });
        vi.mocked(db.GetAllAnkiDecks).mockResolvedValueOnce([domain.AnkiDeck.createFrom({ id: 5, requestRetention: 0.95 })]);
        await saveDeckParams(5, { own: [], requestRetention: 0.95, maximumInterval: 100, enableFuzz: false });
        expect(db.UpdateAnkiDeckParams).toHaveBeenCalledWith(5, { own: [], requestRetention: 0.95, maximumInterval: 100, enableFuzz: false, sessionLimit: null, newPerDay: null, dayStartHour: 4 });
        expect(get(selectedAnkiDeckStore)).toEqual({ id: 5, requestRetention: 0.95 });
    });
});

describe('sessions', () => {
    const deck = { id: 5, sourceType: 'collection' };

    test('startSession syncs, loads positions, draws the next due card and shows it', async () => {
        vi.mocked(db.GetNextAnkiCard).mockResolvedValueOnce(card(1, 11));
        const first = await startSession(deck);
        expect(db.SyncAnkiDeck).toHaveBeenCalledWith(5);
        expect(reviewed(first).card.id).toBe(1);
        expect(get(ankiReviewCardStore)).toEqual(first);
        expect(get(positionStore)).toEqual({ id: 11, board: [] });
        expect(get(positionStore)).not.toBe(reviewed(first).position); // a copy: the board edits its own object
        expect(get(currentPositionIndexStore)).toBe(1);
    });

    test('startSession returns null when nothing is due, and draws randomly when cramming', async () => {
        expect(await startSession(deck)).toBeNull();
        expect(db.GetRandomAnkiCard).not.toHaveBeenCalled();

        vi.mocked(db.GetRandomAnkiCard).mockResolvedValueOnce(card(2, 10));
        const c = await startSession(deck, { cram: true });
        expect(db.GetRandomAnkiCard).toHaveBeenCalledWith(5, 0);
        expect(reviewed(c).card.id).toBe(2);
    });

    test('reviewCard grades the card and shows the next one; the session ends on null', async () => {
        vi.mocked(db.ReviewAnkiCard).mockResolvedValueOnce(card(2, 10));
        const next = await reviewCard(card(1, 11), 3);
        expect(db.ReviewAnkiCard).toHaveBeenCalledWith(1, 3);
        expect(reviewed(next).card.id).toBe(2);
        expect(get(ankiReviewCardStore)).toEqual(next);

        expect(await reviewCard(reviewed(next), 4)).toBeNull();
        expect(get(ankiReviewCardStore)).toBeNull();
    });

    test('nextCramCard never schedules and skips the card just shown', async () => {
        vi.mocked(db.GetRandomAnkiCard).mockResolvedValueOnce(card(3, 10));
        const next = await nextCramCard(deck, card(1, 11));
        expect(db.GetRandomAnkiCard).toHaveBeenCalledWith(5, 11);
        expect(db.ReviewAnkiCard).not.toHaveBeenCalled();
        expect(reviewed(next).card.id).toBe(3);
    });
});

// How many cards one sitting serves (ADR-0026 rules 2 and 3): "no limit" and "a limit of zero"
// are different states; collapsing them is the Anki trap where 0 quietly means "none".
const limitedDeck = (/** @type {number | null | undefined} */ sessionLimit) => ({ id: 1, sessionLimit });

describe('sessionLimitOf', () => {
    test('null and undefined are no limit', () => {
        expect(sessionLimitOf(limitedDeck(null))).toBeNull();
        expect(sessionLimitOf(limitedDeck(undefined))).toBeNull();
        expect(sessionLimitOf(undefined)).toBeNull();
    });

    test('zero is a limit, not the absence of one', () => {
        expect(sessionLimitOf(limitedDeck(0))).toBe(0);
    });

    test('a number is that number', () => {
        expect(sessionLimitOf(limitedDeck(20))).toBe(20);
    });
});

describe('sessionLimitReached', () => {
    test('a deck without a limit never reaches one', () => {
        expect(sessionLimitReached(limitedDeck(null), 0)).toBe(false);
        expect(sessionLimitReached(limitedDeck(null), 9999)).toBe(false);
    });

    test('a limit of zero is reached before the first card', () => {
        expect(sessionLimitReached(limitedDeck(0), 0)).toBe(true);
    });

    test('the limit bites once the count catches up with it', () => {
        expect(sessionLimitReached(limitedDeck(3), 2)).toBe(false);
        expect(sessionLimitReached(limitedDeck(3), 3)).toBe(true);
        expect(sessionLimitReached(limitedDeck(3), 4)).toBe(true);
    });

    test('cram is never bounded: free drill schedules nothing, so nothing needs pacing', () => {
        expect(sessionLimitReached(limitedDeck(0), 0, { cram: true })).toBe(false);
        expect(sessionLimitReached(limitedDeck(3), 10, { cram: true })).toBe(false);
    });
});

describe('canStudy and the session limit', () => {
    const stats = (/** @type {number} */ dueCount) => ({ dueCount, totalCount: 10 });

    test('a deck limited to zero cannot be studied even with cards due', () => {
        // Otherwise the button stays active, the click does nothing, and the
        // user discovers the setting by bumping into it.
        expect(canStudy(stats(5), limitedDeck(0))).toBe(false);
    });

    test('a positive limit does not block starting', () => {
        expect(canStudy(stats(5), limitedDeck(1))).toBe(true);
    });
});
