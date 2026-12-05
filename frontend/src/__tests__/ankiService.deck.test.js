/**
 * The deck-side gestures of ankiService that leave the scheduler alone.
 *
 * Suspend, bury and remove take a card out of a session without grading it.
 * What they must NOT do is tell the scheduler anything. A card set aside is
 * not a card answered, and routing them through reviewCard — the obvious
 * shortcut, since it already advances — would record a grade for a card the
 * user explicitly declined to grade.
 *
 * A deck fed by a living collection is resynchronised under a declared ceiling; when the
 * ceiling cuts the query's result short the status bar says so, and stays silent otherwise.
 */
import { partial } from './helpers/partial.js';
import { mayResolveNull } from './helpers/nullable.js';
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

vi.mock('../services/positionService.js', () => ({
    showPosition: vi.fn(() => Promise.resolve())
}));
vi.mock('../../wailsjs/go/database/Database.js', () => ({
    CreateAnkiDeck: vi.fn(),
    GetAllAnkiDecks: vi.fn(() => Promise.resolve([])),
    UpdateAnkiDeckParams: vi.fn(),
    DeleteAnkiDeck: vi.fn(),
    SyncAnkiDeck: vi.fn(() => Promise.resolve()),
    SyncAnkiDeckWithPositions: vi.fn(() => Promise.resolve()),
    GetAnkiDeckStats: vi.fn(() => Promise.resolve({ dueCount: 1, totalCount: 2 })),
    CountAnkiDeckPositions: vi.fn(() => Promise.resolve(0)),
    ListAnkiDeckPositionIDs: vi.fn((/** @type {number} */ _deck, offset = 0, limit = 0) => Promise.resolve(/** @type {number[]} */ ([]).slice(offset, limit > 0 ? offset + limit : undefined))),
    IndexOfAnkiDeckPosition: vi.fn((/** @type {number} */ _deck, /** @type {number} */ id) => Promise.resolve(/** @type {number[]} */ ([]).indexOf(id))),
    GetNextAnkiCard: vi.fn(() => Promise.resolve(null)),
    GetRandomAnkiCard: vi.fn(() => Promise.resolve(null)),
    ReviewAnkiCard: vi.fn(() => Promise.resolve(null)),
    SetAnkiCardSuspended: vi.fn(() => Promise.resolve()),
    BuryAnkiCard: vi.fn(() => Promise.resolve()),
    RemoveAnkiCard: vi.fn(() => Promise.resolve()),
    ResetAnkiDeck: vi.fn(),
    GetAllCollections: vi.fn(() => Promise.resolve([])),
    LoadPositionIDsByFilters: vi.fn(() => Promise.resolve([]))
}));
vi.mock('../utils/logger.js', () => ({ logger: { error: vi.fn(), perf: (/** @type {number} */ _n, /** @type {() => unknown} */ f) => f() } }));

import * as db from '../../wailsjs/go/database/Database.js';
import { suspendCard, buryCard, removeCard, syncDeckCards } from '../services/ankiService.js';
import { statusBarTextStore } from '../stores/uiStore.js';

/** @type {(v: import('./helpers/partial.js').DeepPartial<import('../../wailsjs/go/models').domain.AnkiReviewCard>) => import('../../wailsjs/go/models').domain.AnkiReviewCard} */
const reviewCard = partial;
import { ankiReviewCardStore } from '../stores/ankiStore.js';

const deck = { id: 7, name: 'deck' };
const card = { card: { id: 42 }, position: { id: 100 } };

describe('setting a card aside', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        ankiReviewCardStore.set(card);
        mayResolveNull(vi.mocked(db.GetNextAnkiCard)).mockResolvedValue(null);
        mayResolveNull(vi.mocked(db.GetRandomAnkiCard)).mockResolvedValue(null);
    });

    test('suspend calls the right backend and never grades', async () => {
        await suspendCard(card, deck);
        expect(db.SetAnkiCardSuspended).toHaveBeenCalledWith(42, true);
        expect(db.ReviewAnkiCard).not.toHaveBeenCalled();
    });

    test('bury calls the right backend and never grades', async () => {
        await buryCard(card, deck);
        expect(db.BuryAnkiCard).toHaveBeenCalledWith(42);
        expect(db.ReviewAnkiCard).not.toHaveBeenCalled();
    });

    test('remove calls the right backend and never grades', async () => {
        await removeCard(card, deck);
        expect(db.RemoveAnkiCard).toHaveBeenCalledWith(42);
        expect(db.ReviewAnkiCard).not.toHaveBeenCalled();
    });

    test('the session moves on to the next due card', async () => {
        const next = reviewCard({ card: { id: 43 }, position: { id: 101 } });
        vi.mocked(db.GetNextAnkiCard).mockResolvedValue(next);
        const got = await buryCard(card, deck);
        expect(db.GetNextAnkiCard).toHaveBeenCalledWith(7);
        expect(got).toBe(next);
        expect(get(ankiReviewCardStore)).toBe(next);
    });

    test('an empty queue ends the session rather than leaving the card up', async () => {
        const got = await suspendCard(card, deck);
        expect(got).toBe(null);
        expect(get(ankiReviewCardStore)).toBe(null);
    });

    test('cramming draws at random, never the card just set aside', async () => {
        const next = reviewCard({ card: { id: 44 }, position: { id: 102 } });
        vi.mocked(db.GetRandomAnkiCard).mockResolvedValue(next);
        await removeCard(card, deck, { cram: true });
        expect(db.GetRandomAnkiCard).toHaveBeenCalledWith(7, 100);
        expect(db.GetNextAnkiCard).not.toHaveBeenCalled();
    });
});

const livingDeck = { id: 3, name: 'Gaffes', sourceType: 'collection', sourceCommand: '' };

describe('a deck fed by a living collection', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        statusBarTextStore.set('');
    });

    test('a truncated evaluation is reported', async () => {
        /** @type {import('vitest').Mock} */ (db.SyncAnkiDeck).mockResolvedValueOnce({ deckId: 3, source: { total: 9000, cap: 5000, truncated: true, positionIds: [] } });
        await syncDeckCards(livingDeck);
        expect(db.SyncAnkiDeck).toHaveBeenCalledWith(3);
        const msg = /** @type {any} */ (get(statusBarTextStore));
        expect(msg).toBeTruthy();
        expect(msg.i18nKey).toBe('collection.livingCapped');
        expect(msg.i18nParams).toMatchObject({ name: 'Gaffes', total: 9000, count: 5000 });
    });

    test('a whole evaluation says nothing', async () => {
        /** @type {import('vitest').Mock} */ (db.SyncAnkiDeck).mockResolvedValueOnce({ deckId: 3, source: { total: 12, cap: 5000, truncated: false, positionIds: [] } });
        await syncDeckCards(livingDeck);
        expect(get(statusBarTextStore)).toBe('');
    });
});
