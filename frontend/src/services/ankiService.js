// Spaced-repetition decks: everything AnkiPanel does that is not drawing —
// deck sources, (re)sync, walking review and cram sessions, and the stores the
// rest of the app reads. The panel keeps UI state and status messages.
// Pure helpers first, then the functions calling Wails and writing stores.

/** @typedef {Partial<Omit<import('../../wailsjs/go/models').domain.AnkiDeck, 'sessionLimit'>> & { id: number, sessionLimit?: number | null }} Deck */
/** @typedef {Partial<import('../../wailsjs/go/models').domain.AnkiReviewCard> & Pick<import('../../wailsjs/go/models').domain.AnkiReviewCard, 'card' | 'position'>} Card */
/** @typedef {import('../../wailsjs/go/models').domain.SearchFilters} SearchFilters */
/** @typedef {(key: string, params?: Record<string, unknown>) => string} Translate */

import { get } from 'svelte/store';
import {
    CreateAnkiDeck,
    GetAllAnkiDecks,
    UpdateAnkiDeckParams,
    GetAnkiDefaults,
    SaveAnkiDefaults,
    DeleteAnkiDeck,
    SyncAnkiDeck,
    SyncAnkiDeckWithPositions,
    GetAnkiDeckStats,
    GetAnkiDeckRetention,
    GetNextAnkiCard,
    GetLinkedAnkiCard,
    GetRandomAnkiCard,
    ReviewAnkiCard,
    UndoAnkiReview,
    SetAnkiCardSuspended,
    BuryAnkiCard,
    RemoveAnkiCard,
    ResetAnkiDeck,
    GetAllCollections,
    ListPositionIDs,
    LoadPositionIDsByFilters,
    ExportAnkiPackage
} from '../../wailsjs/go/database/Database.js';
import { OpenExportApkgDialog } from '../../wailsjs/go/gui/App.js';
import { ankiDecksStore, selectedAnkiDeckStore, ankiReviewCardStore, ankiDeckStatsStore, ankiViewModeStore, hideAnkiAnswer } from '../stores/ankiStore.js';
import { collectionsStore } from '../stores/collectionStore.js';
import { positionsStore, deckSource } from '../stores/positionStore.js';
import { selectedMoveStore } from '../stores/analysisStore.js';
import { currentPositionIndexStore, statusBarTextStore } from '../stores/uiStore.js';
import { language, tMsg } from '../i18n';
import { showPosition, leaveStudiedModeForList } from './positionService.js';
import { parseFilters } from '../commandProcessor.js';
import { buildSearchFilterPayload } from './searchFilterService.js';
import { logger } from '../utils/logger.js';
import { readOfLibrary, isLibraryLeft, libraryMark, writingOnLibrary } from '../stores/groupActivityStore.js';

// ---------------------------------------------------------------------------
// Pure helpers
// ---------------------------------------------------------------------------

/**
 * What a search-backed deck stored as its source: a JSON document
 * `{ command, position, ids }`, or (legacy) a comma-separated id list read as
 * ids only.
 *
 * @param {string} sourceCommand
 * A deck made from a list browsed by windows carries that list's descriptor
 * instead of its ids: `payload` (the search replayed) or `library`.
 *
 * @param {string} sourceCommand
 * @returns {{ ids: number[], command: string | null, position: object, payload?: any, library?: boolean }}
 */
export function parseSourceCommand(sourceCommand) {
    let data;
    try {
        data = JSON.parse(sourceCommand);
    } catch {
        return { ids: parseLegacyIds(sourceCommand), command: null, position: {} };
    }
    if (!data || typeof data !== 'object') return { ids: [], command: null, position: {} };
    let position = {};
    if (data.position) {
        try {
            position = typeof data.position === 'string' ? JSON.parse(data.position) : data.position;
        } catch {
            position = {};
        }
    }
    return {
        ids: Array.isArray(data.ids) ? data.ids : [],
        command: typeof data.command === 'string' && data.command ? data.command : null,
        position,
        ...(data.payload && typeof data.payload === 'object' ? { payload: data.payload } : {}),
        ...(data.library === true ? { library: true } : {})
    };
}

function parseLegacyIds(/** @type {string} */ text) {
    return String(text ?? '')
        .split(',')
        .map((s) => parseInt(s.trim(), 10))
        .filter((n) => !isNaN(n));
}

/**
 * The source document of a deck created from the current search. The ids
 * matched at creation are kept so a card survives the search no longer
 * matching its position.
 *
 * A list browsed by windows holds no ids: `list` then describes it (the
 * search it replays, or the library), and the deck is filled from that.
 *
 * @param {{ command?: string, position?: string } | null} lastSearch
 * @param {import('../stores/positionList.js').IdList} positionIds
 * @param {{ payload: any } | { library: true } | null} [list]
 * @returns {string}
 */
export function buildSearchSource(lastSearch, positionIds, list = null) {
    if (lastSearch && lastSearch.command) {
        return JSON.stringify({ command: lastSearch.command, position: lastSearch.position, ids: positionIds, ...(list ?? {}) });
    }
    return JSON.stringify({ ids: positionIds, ...(list ?? {}) });
}

/** Search results plus every stored id not among them, in that order, without duplicates. */
export function mergeIds(/** @type {number[]} */ searchIds, /** @type {number[]} */ storedIds) {
    const seen = new Set();
    const out = [];
    for (const id of [...searchIds, ...storedIds]) {
        if (seen.has(id)) continue;
        seen.add(id);
        out.push(id);
    }
    return out;
}

const STATE_KEYS = ['anki.state.new', 'anki.state.learning', 'anki.state.review', 'anki.state.relearning'];

/** The FSRS card state as a word, in the user's language (`t` is the i18n translate function). */
export function stateLabel(/** @type {number} */ state, /** @type {Translate} */ t) {
    return STATE_KEYS[state] ? t(STATE_KEYS[state]) : '?';
}

/** What a deck draws its cards from, as shown in the deck list. */
export function sourceLabel(
    /** @type {Partial<import("../../wailsjs/go/models").domain.AnkiDeck>} */ deck,
    /** @type {{ id: number, name: string }[]} */ collections = [],
    /** @type {Translate} */ t
) {
    if (deck.sourceType === 'collection') {
        const coll = collections.find((c) => c.id === deck.sourceId);
        return coll ? coll.name : t('anki.sourceCollectionN', { id: deck.sourceId });
    }
    if (deck.sourceType === SOURCE_SCORES) return t('anki.sourceScores');
    if (!deck.sourceCommand) return t('anki.sourceSearch');
    return parseSourceCommand(deck.sourceCommand).command ?? t('anki.sourceSearch');
}

/**
 * A deck of score sheets (ADR-0042 rule 2), filled with the 36 unordered
 * scores of 2 to 9 away. Its cards hold no position, hence the checks on a
 * card's KIND below.
 */
export const SOURCE_SCORES = 'scores';

/** A card that asks about a score rather than about a position. */
export function isScoreCard(/** @type {Card | null | undefined} */ card) {
    return card?.card?.kind === 'score';
}

/**
 * The two aways of a score card, smaller first, or null. Read from the key:
 * the deck states its scores, the view only renders.
 */
export function scoreCardAways(/** @type {Card | null | undefined} */ card) {
    const key = card?.card?.key ?? '';
    const [a, b] = key.split(':').map((/** @type {string} */ n) => Number.parseInt(n, 10));
    if (!Number.isFinite(a) || !Number.isFinite(b)) return null;
    return a <= b ? [a, b] : [b, a];
}

/**
 * Where a paused FSRS session on the same deck left off, else zero. Cram never
 * resumes.
 */
export function resumedSessionCount(/** @type {{ deckId: number, sessionCount: number } | null | undefined} */ pausedSession, /** @type {Deck} */ deck, cram = false) {
    if (cram || !pausedSession || !deck || pausedSession.deckId !== deck.id) return 0;
    return pausedSession.sessionCount;
}

/**
 * Whether a study session can serve anything: due cards, and a session limit
 * other than 0 (ADR-0026 rule 3) — otherwise the button is inactive. A null
 * limit is no limit.
 */
export function canStudy(/** @type {Partial<import("../../wailsjs/go/models").domain.AnkiDeckStats> | null | undefined} */ stats, /** @type {Deck | null} */ deck = null) {
    if (servableCount(stats) <= 0) return false;
    return sessionLimitOf(deck) !== 0;
}

/**
 * The due cards the queue will serve today: the new cards past the day's quota
 * wait for tomorrow (ADR-0123 rule 1). A stats object without `newToday` has
 * no quota to apply.
 */
export function servableCount(/** @type {Partial<import("../../wailsjs/go/models").domain.AnkiDeckStats> | null | undefined} */ stats) {
    if (!stats) return 0;
    const due = stats.dueCount ?? 0;
    const held = (stats.newCount ?? 0) - (stats.newToday ?? stats.newCount ?? 0);
    return Math.max(0, due - Math.max(0, held));
}

/**
 * The session limit, or null for none. `0` is a limit, hence no `||`.
 */
export function sessionLimitOf(/** @type {Deck | null} */ deck = null) {
    const v = deck?.sessionLimit;
    return v === null || v === undefined ? null : v;
}

/**
 * Whether `count` served cards reach the limit. Cram is never bounded
 * (ADR-0026 rule 2): it schedules nothing.
 */
export function sessionLimitReached(/** @type {Deck} */ deck, /** @type {number} */ count, { cram = false } = {}) {
    if (cram) return false;
    const limit = sessionLimitOf(deck);
    return limit !== null && count >= limit;
}

export function canCram(/** @type {Pick<import("../../wailsjs/go/models").domain.AnkiDeckStats, "dueCount" | "totalCount"> | null | undefined} */ stats) {
    return !!stats && stats.totalCount > 0;
}

// ---------------------------------------------------------------------------
// Wails-backed operations
// ---------------------------------------------------------------------------

/** Reload the decks (and the collections the create form offers) into their stores. */
export async function loadDecks() {
    try {
        const decks = (await readOfLibrary(() => GetAllAnkiDecks())) || [];
        ankiDecksStore.set(decks);
        const colls = (await readOfLibrary(() => GetAllCollections())) || [];
        collectionsStore.set(colls);
        return decks;
    } catch (e) {
        // The library left: its decks are not this one's, and the switch reads them again.
        if (isLibraryLeft(e)) return [];
        throw e;
    }
}

/**
 * Re-run a search deck's stored search: the current results plus every stored
 * id. On error, an empty list, which `syncDeckCards` reads as "leave it alone".
 */
export async function resolveSearchDeckIds(/** @type {string} */ sourceCommand) {
    try {
        const { ids: storedIds, command, position, payload: listPayload, library } = parseSourceCommand(sourceCommand);
        // The list the deck was made from, when it was browsed by windows: its descriptor.
        if (library) return mergeIds((await ListPositionIDs(0, 0)) || [], storedIds);
        if (listPayload) return mergeIds((await LoadPositionIDsByFilters(listPayload)) || [], storedIds);
        if (!command) return storedIds;

        let payload;
        if (command === 's') {
            // Bare `s`: the board structure is the whole filter.
            payload = buildSearchFilterPayload(position);
        } else {
            const filters = command
                .slice(1)
                .trim()
                .split(' ')
                .map((f) => f.trim());
            const parsed = parseFilters(filters, command);
            // A refused form never runs without its token, and `like` ranks
            // rather than selects: the deck keeps the ids it was made of.
            if (parsed.likeRefused || parsed.likeFilter) return storedIds;
            payload = buildSearchFilterPayload(position, parsed, filters);
        }
        // Ids only: this only ever reads .id off the results, so
        // there is no reason to ship every matching position whole.
        const ids = await LoadPositionIDsByFilters(/** @type {SearchFilters} */ (/** @type {unknown} */ (payload)));
        return mergeIds(ids || [], storedIds);
    } catch (e) {
        logger.error('Error executing search for deck sync:', e);
        return [];
    }
}

/**
 * Bring a deck's cards in line with its source (collection or stored search).
 * A living collection is re-evaluated by the backend under a declared ceiling;
 * when the ceiling cuts it short the user is told, never left to guess.
 */
export async function syncDeckCards(/** @type {Deck} */ deck) {
    if (deck.sourceType === 'search' && deck.sourceCommand) {
        const ids = await resolveSearchDeckIds(deck.sourceCommand);
        if (ids.length > 0) await SyncAnkiDeckWithPositions(deck.id, ids);
        return;
    }
    const report = await SyncAnkiDeck(deck.id);
    const source = report?.source;
    if (source?.truncated) {
        statusBarTextStore.set(tMsg('collection.livingCapped', { name: deck.name ?? '', total: source.total, count: source.cap }));
    }
}

/** Sync every deck (each failure logged, the others still synced) and reload the list. */
export async function syncAllDecksAndReload() {
    try {
        const decks = (await GetAllAnkiDecks()) || [];
        for (const deck of decks) {
            try {
                await syncDeckCards(deck);
            } catch (e) {
                logger.error(`Error syncing deck "${deck.name}":`, e);
            }
        }
        await loadDecks();
    } catch (e) {
        logger.error('Error auto-syncing decks:', e);
    }
}

/**
 * Create a deck and fill it from its source.
 * @param {{ name: string, sourceType: string, sourceId: number, lastSearch?: any, positionIds?: import('../stores/positionList.js').IdList, origin?: any }} spec
 * @returns {Promise<number>} the new deck's id
 */
export async function createDeck({ name, sourceType, sourceId, lastSearch = null, positionIds = [], origin = null }) {
    const search = sourceType === 'search';
    // A list browsed by windows holds no ids: it is described by its origin instead.
    const list = search && positionsStore.isPaged() ? (origin?.kind === 'search' && origin.payload ? { payload: origin.payload } : { library: /** @type {true} */ (true) }) : null;
    // A score deck names no source of its own: syncDeckCards below asks the
    // backend to state its 36 cards.
    const sourceCommand = search ? buildSearchSource(lastSearch, positionIds, list) : '';
    const deckId = await CreateAnkiDeck(name, '', sourceType, search ? 0 : sourceId, sourceCommand);
    await syncDeckCards({ id: deckId, sourceType, sourceCommand });
    await loadDecks();
    return deckId;
}

/** Delete a deck; if it was the selected one, leave the detail and review views. */
export async function deleteDeck(/** @type {number} */ deckId) {
    await DeleteAnkiDeck(deckId);
    if (get(selectedAnkiDeckStore)?.id === deckId) clearSelection();
    await loadDecks();
}

export function clearSelection() {
    selectedAnkiDeckStore.set(null);
    ankiReviewCardStore.set(null);
    ankiDeckStatsStore.set(null);
    ankiViewModeStore.set('list');
}

export async function refreshDeckStats(/** @type {number} */ deckId) {
    const stats = await GetAnkiDeckStats(deckId);
    ankiDeckStatsStore.set(stats);
    return stats;
}

/**
 * Add one position's card to a deck. SyncWithPositions is `INSERT OR IGNORE`,
 * so this is safe on any sourceType and never touches the other cards.
 * Whether it was written: the ids name rows of the library of mark (libraryMark), taken where
 * they were read.
 * @param {number} deckId
 * @param {number} positionId
 * @param {{ epoch: number, path: string }} [mark]
 */
export async function addPositionToDeck(deckId, positionId, mark = libraryMark()) {
    if (!(await writingOnLibrary(mark, async () => (await SyncAnkiDeckWithPositions(deckId, [positionId]), true)))) return false;
    // Refresh the visible stats only if this is the deck currently open in
    // the Anki panel — otherwise there is nothing on screen to update, and
    // stomping a different deck's stats with these would be a bug.
    if (get(selectedAnkiDeckStore)?.id === deckId) {
        await refreshDeckStats(deckId);
    }
    return true;
}

/**
 * Select a deck: its stats, and its positions as the list the status bar counts — all of them, or
 * those behind one of its counters (`filter`, see deckSource).
 * @param {any} deck
 * @param {string} [filter]
 */
export async function selectDeck(deck, filter = '') {
    selectedAnkiDeckStore.set(deck);
    await refreshDeckStats(deck.id);
    leaveStudiedModeForList();
    const total = await positionsStore.setSource(deckSource(deck.id, filter));
    if (total > 0) {
        // Through -1: an index already at 0 would not redraw the board on the new list.
        currentPositionIndexStore.set(-1);
        currentPositionIndexStore.set(0);
    }
}

/** Wipe a deck's schedule; refresh its stats if it is the selected one. */
export async function resetDeck(/** @type {number} */ deckId) {
    await ResetAnkiDeck(deckId);
    await loadDecks();
    if (get(selectedAnkiDeckStore)?.id === deckId) await refreshDeckStats(deckId);
}

/**
 * The settings a deck can own (ADR-0123), in display order; the keys of
 * `domain.AnkiSettings`.
 */
export const SETTING_NAMES = /** @type {const} */ (['newPerDay', 'sessionLimit', 'dayStartHour', 'requestRetention', 'maximumInterval', 'enableFuzz']);

/** @typedef {{ newPerDay: number | null, sessionLimit: number | null, dayStartHour: number, requestRetention: number, maximumInterval: number, enableFuzz: boolean }} AnkiDefaults */

/** The library defaults a library that never set them reads as. */
export const DEFAULT_SETTINGS = /** @type {AnkiDefaults} */ ({ newPerDay: 50, sessionLimit: null, dayStartHour: 4, requestRetention: 0.9, maximumInterval: 365, enableFuzz: true });

/**
 * Save a deck's settings — its values and the names it owns, the others
 * following the library defaults — and refresh the selected deck from the
 * reloaded list.
 */
export async function saveDeckParams(
    /** @type {number} */ deckId,
    /** @type {{ own: string[], requestRetention: number, maximumInterval: number, enableFuzz: boolean, sessionLimit?: number | null, newPerDay?: number | null, dayStartHour?: number }} */ settings
) {
    const { own, requestRetention, maximumInterval, enableFuzz, sessionLimit = null, newPerDay = null, dayStartHour = DEFAULT_SETTINGS.dayStartHour } = settings;
    await UpdateAnkiDeckParams(deckId, /** @type {any} */ ({ own, requestRetention, maximumInterval, enableFuzz, sessionLimit, newPerDay, dayStartHour }));
    const decks = await loadDecks();
    const updated = decks.find((d) => d.id === deckId);
    if (updated && get(selectedAnkiDeckStore)?.id === deckId) selectedAnkiDeckStore.set(updated);
}

/** The library's spaced-repetition defaults, or the built-in ones without a library. */
export async function loadDefaults() {
    try {
        return /** @type {AnkiDefaults} */ ({ ...DEFAULT_SETTINGS, ...((await GetAnkiDefaults()) || {}) });
    } catch {
        return /** @type {AnkiDefaults} */ ({ ...DEFAULT_SETTINGS });
    }
}

/** Record the library defaults; the decks that own nothing follow them at once. */
export async function saveDefaults(/** @type {AnkiDefaults} */ settings) {
    await SaveAnkiDefaults(/** @type {any} */ (settings));
    await loadDecks();
}

/**
 * Put a card's position on the board and point the status bar at it. Through
 * showPosition, the only path that also loads analysis and comment: set by
 * hand, the Analysis tab would show the previously browsed position's numbers
 * during review (ADR-0025 rule 1).
 */
export async function showCard(/** @type {Card} */ card) {
    // A score card has no position: leave the board as is; the review view
    // renders the score sheet.
    if (isScoreCard(card)) return;
    await showPosition(card.position);
    const idx = await positionsStore.findIndex(card.position.id);
    if (idx >= 0) currentPositionIndexStore.set(idx);
}

/**
 * A new question: hide the answer and drop the previously picked move
 * (ADR-0025 rule 5). Not in showCard, which reruns whenever the Anki tab
 * regains focus. A leftover selectedMoveStore freezes j/k browsing app-wide.
 */
function newQuestion() {
    hideAnkiAnswer();
    selectedMoveStore.set(null);
}

/**
 * Start a session: resync the deck, load its positions, draw and show the
 * first card (next due, or random when cramming).
 * @returns {Promise<object | null>} the first card, or null when there is none
 */
export async function startSession(/** @type {Deck} */ deck, { cram = false } = {}) {
    await syncDeckCards(deck);
    leaveStudiedModeForList();
    await positionsStore.setSource(deckSource(deck.id));
    const card = cram ? await GetRandomAnkiCard(deck.id, 0) : await GetNextAnkiCard(deck.id);
    if (!card) return null;
    ankiReviewCardStore.set(card);
    newQuestion();
    await showCard(card);
    return card;
}

/**
 * Grade the current card and move to the next one.
 *
 * Une décision de videau est deux positions (« double ? », « prend ? ») : si
 * la seconde est due dans le même paquet, elle suit immédiatement (ADR-0025).
 * Le chaînage ordonne les cartes dues sans avancer aucune échéance, pour ne
 * pas fausser FSRS. Pas de chaînage en cram (tirage aléatoire).
 *
 * @returns {Promise<Card | null>} the next card, or null when the session is over
 */
export async function reviewCard(/** @type {Card} */ card, /** @type {number} */ rating, { cram = false } = {}) {
    const next = await ReviewAnkiCard(card.card.id, rating);
    if (!cram) {
        let linked = null;
        try {
            linked = await GetLinkedAnkiCard(card.card.deckId, card.card.id);
        } catch (error) {
            // Le chaînage est un confort, pas le contrat de la révision : une
            // panne ici ne doit pas interrompre une session.
            logger.error('could not look up the linked card:', error);
        }
        if (linked) return await advance(linked);
    }
    return await advance(next);
}

/**
 * Undo the last grade of a card: the card takes back its schedule from before
 * that grade, leaves the review log and is shown again.
 *
 * @returns {Promise<object | null>} the restored card
 */
export async function undoReview(/** @type {Card} */ card) {
    return await advance(await UndoAnkiReview(card.card.id));
}

/**
 * Whether an error is the backend's refusal to undo a card no review of which
 * kept its prior state (storage.ErrNoReviewToUndo).
 */
export function isNothingToUndo(/** @type {unknown} */ error) {
    return String(error).includes('the card has no review to undo');
}

/**
 * Suspend, bury or remove: take a card out of the session without grading it —
 * the scheduler is told nothing. Cram advances with another random card,
 * never the one just seen.
 *
 * @param {Card} card the card under review
 * @param {Deck} deck the deck being reviewed
 * @param {boolean} cram whether this is a cram session
 */
async function setAsideAndAdvance(card, deck, cram) {
    const next = cram ? await GetRandomAnkiCard(deck.id, isScoreCard(card) ? 0 : card.position.id) : await GetNextAnkiCard(deck.id);
    return await advance(next);
}

/**
 * Suspend the current card: it keeps its schedule and never comes up.
 *
 * @param {any} card
 * @param {any} deck
 * @param {{cram?: boolean}} [opts]
 */
export async function suspendCard(card, deck, { cram = false } = {}) {
    await SetAnkiCardSuspended(card.card.id, true);
    return await setAsideAndAdvance(card, deck, cram);
}

/**
 * Bury the current card until the start of the next day.
 *
 * @param {any} card
 * @param {any} deck
 * @param {{cram?: boolean}} [opts]
 */
export async function buryCard(card, deck, { cram = false } = {}) {
    await BuryAnkiCard(card.card.id);
    return await setAsideAndAdvance(card, deck, cram);
}

/**
 * Remove the current card from its deck. The position itself is untouched.
 *
 * @param {any} card
 * @param {any} deck
 * @param {{cram?: boolean}} [opts]
 */
export async function removeCard(card, deck, { cram = false } = {}) {
    await RemoveAnkiCard(card.card.id);
    return await setAsideAndAdvance(card, deck, cram);
}

/** Draw the next random card of a cram session, never the one just shown. */
export async function nextCramCard(/** @type {Deck} */ deck, /** @type {Card} */ card) {
    // The exclusion names the POSITION just served, so a card that has none
    // excludes nothing — a score deck simply draws freely from its 36 cards.
    const next = await GetRandomAnkiCard(deck.id, isScoreCard(card) ? 0 : card.position.id);
    return await advance(next);
}

async function advance(/** @type {Card | null} */ next) {
    if (next) {
        ankiReviewCardStore.set(next);
        newQuestion();
        await showCard(next);
    } else {
        ankiReviewCardStore.set(null);
    }
    return next ?? null;
}

/**
 * Minimum review-state reviews before a deck's retention is reported; below
 * it, callers show the absence rather than a noisy rate. Retention is a
 * reading, never a control (ADR-0026 rule 5).
 */
export const RETENTION_MIN_SAMPLE = 20;

export async function deckRetention(/** @type {number} */ deckId) {
    return await GetAnkiDeckRetention(deckId);
}

/**
 * Writes a deck as an Anki package (.apkg) where the user chooses, its cards in
 * the interface language. Resolves to null when the user cancels the dialog.
 * @param {Deck} deck
 * @returns {Promise<import("../../wailsjs/go/models").apkg.Result | null>}
 */
export async function exportDeckApkg(deck) {
    const path = await OpenExportApkgDialog(`${deck.name}.apkg`);
    if (!path) return null;
    return ExportAnkiPackage(deck.id, 0, get(language), path);
}
