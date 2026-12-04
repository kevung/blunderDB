/**
 * ankiService.showCard.test.js — a review card is displayed through
 * showPosition, the one function that loads the position's analysis.
 *
 * showCard used to set positionStore by hand, so analysisStore kept the
 * analysis of whatever position was browsed last. The Analysis tab stays
 * reachable during a review (the review key guard lets Ctrl combos through),
 * and it showed ANOTHER position's numbers — the reason ADR-0025 rule 1 makes
 * the stored analysis the answer only once this path is fixed.
 */
import { must } from './helpers/must.js';
import { mayResolveNull } from './helpers/nullable.js';
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

vi.mock('../services/positionService.js', () => ({
    showPosition: vi.fn(() => Promise.resolve()),
    leaveStudiedModeForList: vi.fn()
}));
vi.mock('../../wailsjs/go/database/Database.js', () => ({
    CreateAnkiDeck: vi.fn(),
    GetAllAnkiDecks: vi.fn(() => Promise.resolve([])),
    UpdateAnkiDeckParams: vi.fn(),
    DeleteAnkiDeck: vi.fn(),
    SyncAnkiDeck: vi.fn(() => Promise.resolve()),
    SyncAnkiDeckWithPositions: vi.fn(() => Promise.resolve()),
    GetAnkiDeckStats: vi.fn(() => Promise.resolve({ dueCount: 1, totalCount: 2 })),
    CountAnkiDeckPositions: vi.fn(() => Promise.resolve(2)),
    ListAnkiDeckPositionIDs: vi.fn((/** @type {number} */ _deck, offset = 0, limit = 0) => Promise.resolve([10, 11].slice(offset, limit > 0 ? offset + limit : undefined))),
    IndexOfAnkiDeckPosition: vi.fn((/** @type {number} */ _deck, /** @type {number} */ id) => Promise.resolve([10, 11].indexOf(id))),
    GetNextAnkiCard: vi.fn(() => Promise.resolve(null)),
    GetRandomAnkiCard: vi.fn(() => Promise.resolve(null)),
    ReviewAnkiCard: vi.fn(() => Promise.resolve(null)),
    ResetAnkiDeck: vi.fn(),
    GetAllCollections: vi.fn(() => Promise.resolve([])),
    LoadPositionIDsByFilters: vi.fn(() => Promise.resolve([]))
}));
vi.mock('../utils/logger.js', () => ({ logger: { error: vi.fn(), perf: (/** @type {number} */ _n, /** @type {() => unknown} */ f) => f() } }));

import * as db from '../../wailsjs/go/database/Database.js';
import { showPosition } from '../services/positionService.js';
import { showCard, startSession, reviewCard } from '../services/ankiService.js';
import { ankiAnswerShownStore } from '../stores/ankiStore.js';
import { selectedMoveStore } from '../stores/analysisStore.js';
import { positionsStore } from '../stores/positionStore.js';
import { currentPositionIndexStore } from '../stores/uiStore.js';
import { domain } from '../../wailsjs/go/models.js';

const card = (/** @type {number} */ id) => domain.AnkiReviewCard.createFrom({ card: { id: id * 100, state: 0 }, position: { id } });

beforeEach(() => {
    vi.clearAllMocks();
    positionsStore.set([{ id: 10 }, { id: 11 }]);
    currentPositionIndexStore.set(0);
    ankiAnswerShownStore.set(false);
    selectedMoveStore.set(null);
});

describe('showCard', () => {
    test('displays the card through showPosition, so its analysis is loaded', async () => {
        await showCard(card(11));
        expect(showPosition).toHaveBeenCalledTimes(1);
        expect(showPosition).toHaveBeenCalledWith(expect.objectContaining({ id: 11 }));
    });

    test('points the status bar at the card position', async () => {
        await showCard(card(11));
        expect(get(currentPositionIndexStore)).toBe(1);
    });

    test('a position outside the loaded list leaves the index alone', async () => {
        currentPositionIndexStore.set(1);
        await showCard(card(99));
        expect(get(currentPositionIndexStore)).toBe(1);
    });
});

describe('what resets the reveal', () => {
    // ADR-0025 rule 5: a change of QUESTION re-hides the answer, a change of
    // VIEW does not. AnkiPanel calls showCard again every time the Anki tab
    // regains focus — so putting the reset inside showCard erased the answer
    // of someone who had merely gone to look at the Eval panel.
    test('re-showing the SAME card leaves the answer revealed', async () => {
        ankiAnswerShownStore.set(true);
        selectedMoveStore.set('13/7 8/7');

        await showCard(card(10));

        expect(get(ankiAnswerShownStore)).toBe(true);
        expect(get(selectedMoveStore)).toBe('13/7 8/7');
    });

    test('the next card of a session hides its answer', async () => {
        ankiAnswerShownStore.set(true);
        selectedMoveStore.set('13/7 8/7');
        vi.mocked(db.ReviewAnkiCard).mockResolvedValueOnce(card(11));

        await reviewCard(card(10), 3);

        expect(get(ankiAnswerShownStore)).toBe(false);
        expect(get(selectedMoveStore)).toBeNull();
    });

    test('starting a session hides the first card answer', async () => {
        ankiAnswerShownStore.set(true);
        vi.mocked(db.GetNextAnkiCard).mockResolvedValueOnce(card(10));

        await startSession({ id: 1 });

        expect(get(ankiAnswerShownStore)).toBe(false);
    });
});

describe('session walking', () => {
    test('the first card of a session is displayed through showPosition', async () => {
        vi.mocked(db.GetNextAnkiCard).mockResolvedValueOnce(card(10));
        await startSession({ id: 1 });
        expect(showPosition).toHaveBeenCalledWith(expect.objectContaining({ id: 10 }));
    });

    test('grading a card displays the next one before resolving', async () => {
        vi.mocked(db.ReviewAnkiCard).mockResolvedValueOnce(card(11));
        const next = await reviewCard(card(10), 3);
        expect(must(next).position.id).toBe(11);
        expect(showPosition).toHaveBeenCalledWith(expect.objectContaining({ id: 11 }));
    });

    test('the end of a session displays nothing', async () => {
        mayResolveNull(vi.mocked(db.ReviewAnkiCard)).mockResolvedValueOnce(null);
        const next = await reviewCard(card(10), 3);
        expect(next).toBeNull();
        expect(showPosition).not.toHaveBeenCalled();
    });
});
