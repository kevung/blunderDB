/**
 * AnkiPanel.sessionLimit.test.js — the panel's side of the session limit
 * (ADR-0026 rules 3 and 4): the sitting stops at the limit and SAYS it stopped
 * there, the study button is inactive when the limit serves nothing, and cram
 * ignores the limit entirely.
 */
import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', async () =>
    (await import('./helpers/ankiPanelHarness.js')).ankiDatabaseMock({ ids: [10, 11], stats: { newCount: 5, learningCount: 0, reviewCount: 0, totalCount: 5, dueCount: 4 }, collections: [] })
);
vi.mock('../services/positionService.js', () => ({ showPosition: vi.fn(() => Promise.resolve()) }));

import * as db from '../../wailsjs/go/database/Database.js';
import { showPosition } from '../services/positionService.js';
import AnkiPanel from '../components/AnkiPanel.svelte';
import * as anki from '../services/ankiService.js';
import { ankiDecksStore, selectedAnkiDeckStore, ankiReviewCardStore, ankiDeckStatsStore, ankiViewModeStore, ankiReviewActionStore, ankiPausedSessionStore } from '../stores/ankiStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarTextStore } from '../stores/uiStore.js';
import { domain } from '../../wailsjs/go/models.js';
import { settle } from './helpers/ankiPanelHarness.js';

const POSITION = { id: 10, dice: [6, 1], cube: { value: 0, owner: -1 }, score: [-1, -1], player_on_roll: 0 };
const CARD = (/** @type {number} */ id) => domain.AnkiReviewCard.createFrom({ card: { id, state: 0 }, position: { ...POSITION, id: 10 + id } });

const deckWith = (/** @type {number | null} */ sessionLimit) => ({
    id: 1,
    name: 'Blunders',
    description: '',
    sourceType: 'collection',
    sourceId: 7,
    cardCount: 5,
    newCount: 5,
    dueCount: 4,
    requestRetention: 0.9,
    maximumInterval: 365,
    enableFuzz: true,
    sessionLimit
});

beforeEach(() => {
    vi.clearAllMocks();
    databasePathStore.set('/tmp/test.db');
    activeTabStore.set('search');
    statusBarTextStore.set('');
    ankiReviewActionStore.set(null);
    ankiPausedSessionStore.set(null);
    ankiDeckStatsStore.set({ newCount: 5, learningCount: 0, reviewCount: 0, totalCount: 5, dueCount: 4 });
});

afterEach(() => {
    cleanup();
    databasePathStore.set('');
    ankiViewModeStore.set('list');
    selectedAnkiDeckStore.set(null);
    ankiReviewCardStore.set(null);
});

/** The status bar holds a message descriptor here, never a bare string. */
function statusMessage() {
    const said = get(statusBarTextStore);
    if (typeof said === 'string') throw new Error(`expected a message descriptor, got "${said}"`);
    return said;
}

describe('the study button', () => {
    test('is inactive on a deck limited to zero, cards due or not', async () => {
        ankiDecksStore.set([deckWith(0)]);
        selectedAnkiDeckStore.set(deckWith(0));
        const { container } = render(AnkiPanel);
        await settle();
        expect(/** @type {HTMLButtonElement | HTMLInputElement} */ (must(container.querySelector('[data-testid="anki-study"]'))).disabled).toBe(true);
        // Cram is not bounded by the setting, so it stays available.
        expect(/** @type {HTMLButtonElement | HTMLInputElement} */ (must(container.querySelector('[data-testid="anki-cram"]'))).disabled).toBe(false);
    });

    test('is active on a deck with a positive limit', async () => {
        ankiDecksStore.set([deckWith(2)]);
        selectedAnkiDeckStore.set(deckWith(2));
        const { container } = render(AnkiPanel);
        await settle();
        expect(/** @type {HTMLButtonElement | HTMLInputElement} */ (must(container.querySelector('[data-testid="anki-study"]'))).disabled).toBe(false);
    });
});

describe('reaching the limit', () => {
    test('ends the sitting and says the limit ended it, not the queue', async () => {
        const deck = deckWith(1);
        ankiDecksStore.set([deck]);
        selectedAnkiDeckStore.set(deck);
        ankiReviewCardStore.set(CARD(1));
        ankiViewModeStore.set('review');
        // A card remains due: the queue is not what stops the session.
        vi.mocked(db.ReviewAnkiCard).mockResolvedValue(CARD(2));

        const { container } = render(AnkiPanel);
        await settle();
        await fireEvent.click(container.querySelectorAll('.btn-rating')[2]); // "Good"
        await settle();

        expect(get(ankiViewModeStore)).toBe('list');
        // The status bar holds a tMsg descriptor, so the KEY is what to assert:
        // it must be the limit's own message, never the ordinary completion one
        // that would claim the queue ran dry.
        const said = statusMessage();
        expect(said.i18nKey).toBe('anki.sessionLimitReached');
        expect(must(said.i18nParams).count).toBe(1);
    });

    test('a session without a limit runs on while cards remain', async () => {
        const deck = deckWith(null);
        ankiDecksStore.set([deck]);
        selectedAnkiDeckStore.set(deck);
        ankiReviewCardStore.set(CARD(1));
        ankiViewModeStore.set('review');
        vi.mocked(db.ReviewAnkiCard).mockResolvedValue(CARD(2));

        const { container } = render(AnkiPanel);
        await settle();
        await fireEvent.click(container.querySelectorAll('.btn-rating')[2]);
        await settle();

        expect(get(ankiViewModeStore)).toBe('review');
    });
});

describe('grading faster than the board loads', () => {
    test('a grade given while the previous card is still loading counts both', async () => {
        const deck = deckWith(null);
        ankiDecksStore.set([deck]);
        selectedAnkiDeckStore.set(deck);
        ankiReviewCardStore.set(CARD(1));
        ankiViewModeStore.set('review');
        /** @type {import('vitest').Mock<(id: number) => Promise<import('../../wailsjs/go/models').domain.AnkiReviewCard | null>>} */ (vi.mocked(db.ReviewAnkiCard)).mockImplementation(
            (/** @type {number} */ id) => Promise.resolve(id === 1 ? CARD(2) : null)
        );
        // The second card is on screen, its board still loading.
        /** @type {(value?: void) => void} */
        let release = () => {};
        vi.mocked(showPosition).mockImplementationOnce(() => new Promise((/** @type {(value?: void) => void} */ resolve) => (release = resolve)));

        const { container } = render(AnkiPanel);
        await settle();
        await fireEvent.click(container.querySelectorAll('.btn-rating')[2]);
        await settle();
        expect(get(ankiReviewCardStore)?.card.id).toBe(2);
        await fireEvent.click(container.querySelectorAll('.btn-rating')[0]);
        await settle();
        release();
        await settle();

        const said = statusMessage();
        expect(said.i18nKey).toBe('anki.reviewComplete');
        expect(must(said.i18nParams).count).toBe(2);
    });
});

describe('the setting in the deck settings view', () => {
    test('opens unchecked on a deck without a limit, and saves null', async () => {
        const deck = deckWith(null);
        ankiDecksStore.set([deck]);
        selectedAnkiDeckStore.set(deck);
        const { container } = render(AnkiPanel);
        await settle();
        // Through the gear: that is what loads the deck's own values into the
        // form. Setting the view mode by hand would test the initial state of
        // the component instead.
        await fireEvent.click(must(container.querySelector('[data-testid="anki-settings"]')));
        await settle();

        const limited = must(container.querySelector('[data-testid="anki-session-limited"]'));
        expect(/** @type {HTMLInputElement} */ (limited).checked).toBe(false);

        await fireEvent.click(must(container.querySelector('.settings-actions .btn-primary')));
        await settle();
        expect(db.UpdateAnkiDeckParams).toHaveBeenCalledWith(1, { own: [], requestRetention: 0.9, maximumInterval: 365, enableFuzz: true, sessionLimit: null, newPerDay: null, dayStartHour: 4 });
    });

    test('opens checked on a limited deck and saves the number', async () => {
        const deck = deckWith(7);
        ankiDecksStore.set([deck]);
        selectedAnkiDeckStore.set(deck);
        const { container } = render(AnkiPanel);
        await settle();
        await fireEvent.click(must(container.querySelector('[data-testid="anki-settings"]')));
        await settle();

        expect(/** @type {HTMLInputElement} */ (must(container.querySelector('[data-testid="anki-session-limited"]'))).checked).toBe(true);

        await fireEvent.click(must(container.querySelector('.settings-actions .btn-primary')));
        await settle();
        expect(db.UpdateAnkiDeckParams).toHaveBeenCalledWith(1, { own: [], requestRetention: 0.9, maximumInterval: 365, enableFuzz: true, sessionLimit: 7, newPerDay: null, dayStartHour: 4 });
    });
});

// ADR-0123: a deck follows the library default until it owns a setting.
describe('the daily pace of a deck', () => {
    test('owning the new-cards cap unlocks it and saves it as the deck own', async () => {
        const deck = { ...deckWith(null), newPerDay: 50, own: [] };
        ankiDecksStore.set([deck]);
        selectedAnkiDeckStore.set(deck);
        const { container } = render(AnkiPanel);
        await settle();
        await fireEvent.click(must(container.querySelector('[data-testid="anki-settings"]')));
        await settle();

        const input = /** @type {HTMLInputElement} */ (must(container.querySelector('[data-testid="anki-new-per-day"]')));
        expect(input.disabled).toBe(true);
        await fireEvent.click(must(container.querySelector('[data-testid="anki-own-newPerDay"]')));
        await settle();
        expect(input.disabled).toBe(false);
        await fireEvent.input(input, { target: { value: '10' } });
        await fireEvent.click(must(container.querySelector('.settings-actions .btn-primary')));
        await settle();
        expect(db.UpdateAnkiDeckParams).toHaveBeenCalledWith(1, expect.objectContaining({ own: ['newPerDay'], newPerDay: 10 }));
    });

    test('new cards past the day quota do not make a deck studiable', () => {
        expect(anki.canStudy({ dueCount: 5, newCount: 5, newToday: 0, totalCount: 5 })).toBe(false);
        expect(anki.canStudy({ dueCount: 6, newCount: 5, newToday: 0, totalCount: 6 })).toBe(true);
        expect(anki.servableCount({ dueCount: 8, newCount: 5, newToday: 2, totalCount: 8 })).toBe(5);
    });
});
