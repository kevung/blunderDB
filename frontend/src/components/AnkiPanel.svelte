<script>
    import { createInlineEdit } from '../utils/inlineEdit.svelte.js';
    import NewButton from './panels/NewButton.svelte';
    import { onMount, untrack } from 'svelte';
    import {
        ankiDecksStore,
        selectedAnkiDeckStore,
        ankiReviewCardStore,
        ankiDeckStatsStore,
        ankiViewModeStore,
        ankiReviewActionStore,
        ankiPausedSessionStore,
        ankiAnswerShownStore,
        showAnkiAnswer,
        hideAnkiAnswer
    } from '../stores/ankiStore';
    import { analysisStore, selectedMoveStore } from '../stores/analysisStore';
    import { positionStore } from '../stores/positionStore';
    import { onRollSideStore } from '../stores/onRollSideStore.js';
    import { cubeTurnability, isMoneyPosition } from '../utils/cubeDecision.js';
    import { playedMovePredicate, playedCubeActionPredicate } from '../utils/playedMarks.js';
    import { statusBarTextStore, activeTabStore } from '../stores/uiStore';
    import { databaseLoadedStore, libraryChangedStore, databasePathStore } from '../stores/databaseStore';
    import { collectionsStore } from '../stores/collectionStore';
    import { positionsStore } from '../stores/positionStore';
    import { listOriginStore } from '../stores/listOriginStore.js';
    import { lastSearchStore } from '../stores/searchHistoryStore';
    import { confirmAction } from '../services/confirmService.js';
    import * as anki from '../services/ankiService.js';
    import { invalidateTrainingStats } from '../stores/statsStore.js';
    import * as boardAnswer from '../services/ankiBoardAnswer.js';
    import { logger } from '../utils/logger.js';
    import { t, tMsg } from '../i18n';
    import { UpdateAnkiDeck, GetAnkiReviewLog } from '../../wailsjs/go/database/Database.js';
    import PanelTable from './panels/PanelTable.svelte';
    import PanelHeader from './panels/PanelHeader.svelte';
    import CountLink from './panels/CountLink.svelte';
    import ContextMenu from './ContextMenu.svelte';
    import { menuFor } from '../services/actionCatalog.js';
    import { sendContext } from '../services/sendActions.js';
    import AnalysisView from './AnalysisView.svelte';
    import ScoreCard from './ScoreCard.svelte';
    import ExplanationLine from './ExplanationLine.svelte';
    import AnswerMask from './AnswerMask.svelte';
    import { buildScoreCard, UNORDERED_SCORES } from '../services/scoreCard.js';
    import { readOfLibrary, isLibraryLeft, libraryMark, writingOnLibrary, libraryOnScreenMark } from '../stores/groupActivityStore.js';

    // Read-only store mirrors.
    let decks = $derived($ankiDecksStore || []);
    let selectedDeck = $derived($selectedAnkiDeckStore);
    let reviewCard = $derived($ankiReviewCardStore);
    let stats = $derived($ankiDeckStatsStore);
    let viewMode = $derived($ankiViewModeStore);
    let databaseLoaded = $derived($databaseLoadedStore);
    let collections = $derived($collectionsStore || []);
    let positionIds = $derived($positionsStore?.ids || []);
    let lastSearch = $derived($lastSearchStore);
    let pausedSession = $derived($ankiPausedSessionStore);
    let answerShown = $derived($ankiAnswerShownStore);
    // A score deck's cards are scores, not positions: its count opens nothing.
    const isScoreDeck = (/** @type {import("../services/ankiService.js").Deck} */ deck) => deck?.sourceType === anki.SOURCE_SCORES;

    // The answer of the card under review (ADR-0025). Board/analysis reads below
    // concern position cards; a score card's answer is the Training tab's sheet (ADR-0042).
    let isScoreCard = $derived(anki.isScoreCard(reviewCard));
    let scoreAways = $derived(anki.scoreCardAways(reviewCard));
    let scoreSheet = $derived(scoreAways ? buildScoreCard(scoreAways[0], scoreAways[1]) : null);
    // The stored analysis, never a live evaluation (rule 1).
    let analysis = $derived($analysisStore);
    // The record's own type picks the block, as in the Analysis tab outside MATCH mode.
    let answerKind = $derived(analysis?.analysisType === 'DoublingCube' ? 'cube' : 'checker');
    let answerMoves = $derived(analysis?.checkerAnalysis?.moves ?? []);
    // A position without stored analysis has an absent answer: named, not masked (rule 3).
    let hasAnswer = $derived(isScoreCard ? scoreSheet !== null : answerKind === 'cube' ? cubeAnalysesCount(analysis) > 0 : answerMoves.length > 0);
    let turnability = $derived(cubeTurnability($positionStore));
    let cubeValue = $derived($positionStore?.cube?.value ?? 0);
    // The screen side of the player on roll, as the board draws it (mirror included).
    let onRoll = $derived($onRollSideStore);
    // Referential and rule flags as in AnalysisPanel (ADR-0016 point 6).
    let isMoney = $derived(isMoneyPosition($positionStore));
    let jacoby = $derived(isMoney && $positionStore?.has_jacoby === 1);
    let beaver = $derived(isMoney && $positionStore?.has_beaver === 1);
    // The cube ceiling applies at any score: read off the position.
    let maxCube = $derived($positionStore?.max_cube ?? 0);

    // Never MATCH mode: every recorded play is highlighted, the card's blunder included.
    let isPlayedMove = $derived(playedMovePredicate(analysis, { position: $positionStore }));
    let isPlayedCubeAction = $derived(playedCubeActionPredicate(analysis));

    // A candidate click shows it on the board, as in the Analysis tab; a second click clears it.
    function handleMoveRowClick(/** @type {{ move: string }} */ move) {
        selectedMoveStore.set($selectedMoveStore === move.move ? null : move.move);
    }

    function cubeAnalysesCount(/** @type {{ allCubeAnalyses?: unknown[], doublingCubeAnalysis?: unknown } | null | undefined} */ a) {
        if (!a) return 0;
        if (a.allCubeAnalyses && a.allCubeAnalyses.length > 0) return a.allCubeAnalyses.length;
        return a.doublingCubeAnalysis ? 1 : 0;
    }

    // Heroicons outlines. They are declared once as <symbol>s of a sprite and referenced by <use>:
    // a deck row carries four icons, and an <svg> built per icon costs more in layout than in script.
    const ICON = {
        back: 'M10.5 19.5 3 12m0 0 7.5-7.5M3 12h18',
        plus: 'M12 4.5v15m7.5-7.5h-15',
        check: 'm4.5 12.75 6 6 9-13.5',
        cross: 'M6 18 18 6M6 6l12 12',
        edit: 'm16.862 4.487 1.687-1.688a1.875 1.875 0 1 1 2.652 2.652L6.832 19.82a4.5 4.5 0 0 1-1.897 1.13l-2.685.8.8-2.685a4.5 4.5 0 0 1 1.13-1.897L16.863 4.487Z',
        sync: 'M16.023 9.348h4.992v-.001M2.985 19.644v-4.992m0 0h4.992m-4.992 0 3.181 3.183a8.25 8.25 0 0 0 13.803-3.7M4.031 9.865a8.25 8.25 0 0 1 13.803-3.7l3.181 3.182',
        download: 'M3 16.5v2.25A2.25 2.25 0 0 0 5.25 21h13.5A2.25 2.25 0 0 0 21 18.75V16.5M16.5 12 12 16.5m0 0L7.5 12m4.5 4.5V3',
        trash: 'm14.74 9-.346 9m-4.788 0L9.26 9m9.968-3.21c.342.052.682.107 1.022.166m-1.022-.165L18.16 19.673a2.25 2.25 0 0 1-2.244 2.077H8.084a2.25 2.25 0 0 1-2.244-2.077L4.772 5.79m14.456 0a48.108 48.108 0 0 0-3.478-.397m-12 .562c.34-.059.68-.114 1.022-.165m0 0a48.11 48.11 0 0 1 3.478-.397m7.5 0v-.916c0-1.18-.91-2.164-2.09-2.201a51.964 51.964 0 0 0-3.32 0c-1.18.037-2.09 1.022-2.09 2.201v.916m7.5 0a48.667 48.667 0 0 0-7.5 0',
        play: 'M5.25 5.653c0-.856.917-1.398 1.667-.986l11.54 6.347a1.125 1.125 0 0 1 0 1.972l-11.54 6.347a1.125 1.125 0 0 1-1.667-.986V5.653Z',
        gear: [
            'M9.594 3.94c.09-.542.56-.94 1.11-.94h2.593c.55 0 1.02.398 1.11.94l.213 1.281c.063.374.313.686.645.87.074.04.147.083.22.127.325.196.72.257 1.075.124l1.217-.456a1.125 1.125 0 0 1 1.37.49l1.296 2.247a1.125 1.125 0 0 1-.26 1.431l-1.003.827c-.293.241-.438.613-.43.992a7.723 7.723 0 0 1 0 .255c-.008.378.137.75.43.991l1.004.827c.424.35.534.955.26 1.43l-1.298 2.247a1.125 1.125 0 0 1-1.369.491l-1.217-.456c-.355-.133-.75-.072-1.076.124a6.47 6.47 0 0 1-.22.128c-.331.183-.581.495-.644.869l-.213 1.281c-.09.543-.56.94-1.11.94h-2.594c-.55 0-1.019-.398-1.11-.94l-.213-1.281c-.062-.374-.312-.686-.644-.87a6.52 6.52 0 0 1-.22-.127c-.325-.196-.72-.257-1.076-.124l-1.217.456a1.125 1.125 0 0 1-1.369-.49l-1.297-2.247a1.125 1.125 0 0 1 .26-1.431l1.004-.827c.292-.24.437-.613.43-.991a6.932 6.932 0 0 1 0-.255c.007-.38-.138-.751-.43-.992l-1.004-.827a1.125 1.125 0 0 1-.26-1.43l1.297-2.247a1.125 1.125 0 0 1 1.37-.491l1.216.456c.356.133.751.072 1.076-.124.072-.044.146-.086.22-.128.332-.183.582-.495.644-.869l.214-1.28Z',
            'M15 12a3 3 0 1 1-6 0 3 3 0 0 1 6 0Z'
        ]
    };

    // Create deck form
    let newDeckName = $state('');
    let newDeckSourceType = $state('collection');
    let newDeckSourceId = $state(0);
    let showCreateForm = $state(false);

    // Edit deck (name + description inline)
    const deckEdit = createInlineEdit({
        onSave: async (deckId, draft, mark) => {
            const deck = decks.find((d) => d.id === deckId);
            if (!deck) return;
            try {
                if (!(await writingOnLibrary(mark, async () => (await UpdateAnkiDeck(deck.id, draft.name.trim() || deck.name, draft.description), true)))) return;
                await anki.loadDecks();
            } catch (e) {
                statusBarTextStore.set(tMsg('common.errorWithMsg', { msg: e }));
            }
        }
    });

    // Settings
    // Ids tying the settings labels to their inputs.
    const settingsId = $props.id();
    let settingsRetention = $state(0.9);
    let settingsMaxInterval = $state(36500);
    let settingsFuzz = $state(true);
    // Checkbox + number: nil (no limit) and 0 (serve nothing) differ (ADR-0026 rule 3).
    let settingsLimited = $state(false);
    let settingsSessionLimit = $state(20);
    // Same pair for the new cards a day (ADR-0123): nil is no cap.
    let settingsNewLimited = $state(true);
    let settingsNewPerDay = $state(50);
    let settingsDayStart = $state(4);
    // The settings this deck owns; the others show and follow the library default.
    let settingsOwn = $state(/** @type {Record<string, boolean>} */ ({}));
    let libraryDefaults = $state({ ...anki.DEFAULT_SETTINGS });
    let settingsBoardAnswer = $state(false);
    let boardAnswerWas = false;
    // Deck log measurement; null until loaded, unavailable below the sample floor.
    let retention = $state(/** @type {import('../../wailsjs/go/models').domain.AnkiRetention | null} */ (null));

    const deckColumns = $derived([
        { key: 'name', label: $t('anki.colName') },
        { key: 'description', label: $t('anki.colDescription') },
        { key: 'source', label: $t('anki.colSource') },
        { key: 'cards', label: $t('anki.colCards'), narrow: true, align: 'right' },
        { key: 'new', label: $t('anki.colNewToday'), title: $t('anki.colNewTodayTooltip'), narrow: true, align: 'right' },
        { key: 'learning', label: $t('anki.colLearning'), title: $t('anki.colLearningTooltip'), narrow: true, align: 'right' },
        { key: 'review', label: $t('anki.colReview'), title: $t('anki.colReviewTooltip'), narrow: true, align: 'right' },
        { key: 'actions', label: $t('anki.colActions'), actions: true }
    ]);

    // The review log: what the scheduler was told, the only place a mistaken
    // grade shows, since the schedule stays out of reach (ADR-0026).
    const REVIEW_LOG_LIMIT = 200;
    /** @type {any[]} */
    let reviewLog = $state([]);

    const reviewLogColumns = $derived([
        { key: 'reviewedAt', label: $t('anki.colReviewedAt') },
        { key: 'subject', label: $t('anki.colSubject'), narrow: true, align: 'center' },
        { key: 'rating', label: $t('anki.colRating'), narrow: true, align: 'center' },
        { key: 'state', label: $t('anki.colState'), narrow: true, align: 'center' },
        { key: 'scheduledDays', label: $t('anki.colInterval'), narrow: true, align: 'center' }
    ]);

    const RATING_KEYS = ['', 'anki.again', 'anki.hard', 'anki.good', 'anki.easy'];
    /** @type {[string, number][]} The four review buttons: i18n key, rating. */
    const RATING_BUTTONS = [
        ['anki.again', 1],
        ['anki.hard', 2],
        ['anki.good', 3],
        ['anki.easy', 4]
    ];

    let reviewLogRows = $derived(
        reviewLog.map((/** @type {any} */ e) => ({
            id: e.id,
            reviewedAt: (e.reviewedAt || '').replace('T', ' ').slice(0, 19),
            // Position number or score (ADR-0042); falls back on the id for older journals.
            subject: e.key || e.positionId,
            rating: RATING_KEYS[e.rating] ? $t(RATING_KEYS[e.rating]) : String(e.rating),
            state: anki.stateLabel(e.state, $t),
            // Days granted; 0 = back in the same session, not missing.
            scheduledDays: `${e.scheduledDays} ${$t('anki.days')}`
        }))
    );

    async function openReviewLog() {
        if (!selectedDeck) return;
        try {
            reviewLog = (await readOfLibrary(() => GetAnkiReviewLog(selectedDeck.id, REVIEW_LOG_LIMIT))) || [];
            ankiViewModeStore.set('log');
        } catch (e) {
            if (isLibraryLeft(e)) return;
            fail(e);
        }
    }

    // Review state
    let reviewSessionCount = $state(0);
    // The cards graded in this sitting, last on top: what « Annuler » walks back.
    // Kept once the sitting ends, so its last grade stays undoable from the
    // deck's band until another sitting starts.
    /** @typedef {import("../services/ankiService.js").Card & { mark: { epoch: number, path: string } }} GradedCard a card and the library it was graded in */
    /** @type {GradedCard[]} */
    let gradedCards = $state([]);
    // A grade belongs to the library it was given in: once another is on screen, an undo would
    // name a card of that other library.
    $effect(() => {
        void $libraryChangedStore;
        void $databasePathStore;
        untrack(() => {
            const live = gradedCards.filter((g) => g.mark.epoch === libraryOnScreenMark());
            if (live.length !== gradedCards.length) gradedCards = live;
        });
    });
    let canUndoFromList = $derived(gradedCards.length > 0 && !!selectedDeck && gradedCards[gradedCards.length - 1].card.deckId === selectedDeck.id);
    // Cram (free drill): serves random cards without touching the FSRS schedule.
    let cramMode = $state(false);

    // Listen for review key actions routed from App.svelte
    $effect(() => {
        const v = $ankiReviewActionStore;
        if (v !== null) {
            ankiReviewActionStore.set(null);
            if (v === 'back') {
                backToList();
            } else if (v === 'undo') {
                undoLastReview();
            } else if (v === 'validate') {
                if (reviewCard) boardAnswer.validateBoardAnswer(reviewCard);
            } else if (typeof v === 'number' && v >= 1 && v <= 4) {
                submitReview(v);
            }
        }
    });

    // « Répondre au damier » : armé tant qu'une carte de pions est à répondre sur l'onglet, rendu
    // dès que la réponse est montrée ou que l'on quitte la révision.
    const boardState = boardAnswer.ankiBoardAnswerStore;
    $effect(() => {
        if (viewMode === 'review' && $activeTabStore === 'anki' && reviewCard && selectedDeck && !cramMode) {
            if (answerShown) boardAnswer.releaseBoard();
            else boardAnswer.armBoardAnswer(selectedDeck, reviewCard);
        } else {
            boardAnswer.disarmBoardAnswer();
        }
    });

    // Reload and auto-sync all decks when the tab becomes active, and put the
    // current review card back on the board when returning mid-review.
    $effect(() => {
        void $libraryChangedStore;
        if ($activeTabStore === 'anki' && databaseLoaded) {
            anki.syncAllDecksAndReload();
            if (viewMode === 'review' && reviewCard) anki.showCard(reviewCard);
        }
    });

    onMount(() => {
        if (databaseLoaded) loadDecks();
    });

    async function loadDecks() {
        try {
            await anki.loadDecks();
        } catch (e) {
            logger.error('Error loading anki decks:', e);
        }
    }

    function fail(/** @type {unknown} */ e) {
        statusBarTextStore.set(tMsg('common.errorWithMsg', { msg: e }));
    }

    async function createDeck() {
        if (!newDeckName.trim()) return;
        try {
            await anki.createDeck({
                name: newDeckName.trim(),
                sourceType: newDeckSourceType,
                sourceId: newDeckSourceId,
                lastSearch,
                positionIds,
                origin: $listOriginStore
            });
            newDeckName = '';
            newDeckSourceType = 'collection';
            newDeckSourceId = 0;
            showCreateForm = false;
            statusBarTextStore.set(tMsg('anki.deckCreated'));
        } catch (e) {
            fail(e);
        }
    }

    async function deleteDeck(/** @type {import("../services/ankiService.js").Deck} */ deck, /** @type {Event} */ event) {
        event.stopPropagation();
        const mark = libraryMark();
        if (!(await confirmAction($t('anki.confirmDeleteDeck', { name: deck.name }), { confirmLabel: $t('common.delete') }))) return;
        try {
            if (!(await writingOnLibrary(mark, async () => (await anki.deleteDeck(deck.id), true)))) return;
            statusBarTextStore.set(tMsg('anki.deckDeleted', { name: deck.name }));
        } catch (e) {
            fail(e);
        }
    }

    async function selectDeck(/** @type {import("../services/ankiService.js").Deck} */ deck, filter = '') {
        try {
            await anki.selectDeck(deck, filter);
        } catch (e) {
            logger.error(e);
        }
    }

    // A study session walks the due cards through FSRS; a cram session draws
    // random cards and never schedules anything.
    async function startSession(/** @type {boolean} */ cram) {
        if (!selectedDeck) return;
        // A limit of 0 serves nothing, and says so (ADR-0026 rule 3).
        if (!cram && anki.sessionLimitReached(selectedDeck, 0)) {
            statusBarTextStore.set(tMsg('anki.sessionLimitZero'));
            return;
        }
        cramMode = cram;
        try {
            const card = await anki.startSession(selectedDeck, { cram });
            if (!card) {
                statusBarTextStore.set(tMsg(cram ? 'anki.deckEmpty' : 'anki.noCardsDue'));
                cramMode = false;
                if (!cram) ankiPausedSessionStore.set(null);
                return;
            }
            reviewSessionCount = anki.resumedSessionCount(pausedSession, selectedDeck, cram);
            gradedCards = [];
            ankiPausedSessionStore.set(null);
            ankiViewModeStore.set('review');
        } catch (e) {
            cramMode = false;
            fail(e);
        }
    }

    async function submitReview(/** @type {number} */ rating) {
        if (!reviewCard) return;
        // Counted when given, not once the next card is on the board: the next card shows before
        // its board has loaded, and a grade given on it then must not overtake this one's count.
        const count = ++reviewSessionCount;
        const graded = { ...reviewCard, mark: libraryMark() };
        let next;
        try {
            // In cram mode the rating is ignored — just advance, never schedule.
            next = cramMode ? await anki.nextCramCard(selectedDeck, reviewCard) : await anki.reviewCard(reviewCard, rating);
        } catch (e) {
            reviewSessionCount--;
            fail(e);
            return;
        }
        if (!cramMode) gradedCards = [...gradedCards, graded];
        try {
            invalidateTrainingStats();

            // The limit ended the sitting, not an empty queue: its own message
            // (ADR-0026 rule 4). No "keep going": cram serves more.
            if (next && anki.sessionLimitReached(selectedDeck, count, { cram: cramMode })) {
                ankiViewModeStore.set('list');
                ankiPausedSessionStore.set(null);
                await anki.loadDecks();
                const fresh = selectedDeck ? await anki.refreshDeckStats(selectedDeck.id) : null;
                statusBarTextStore.set(
                    tMsg('anki.sessionLimitReached', {
                        count,
                        remaining: fresh?.dueCount ?? stats?.dueCount ?? 0
                    })
                );
                return;
            }
            if (next) return;
            ankiViewModeStore.set('list');
            if (cramMode) {
                cramMode = false;
                return;
            }
            ankiPausedSessionStore.set(null);
            statusBarTextStore.set(tMsg('anki.reviewComplete', { count: reviewSessionCount }));
            await anki.loadDecks();
            if (selectedDeck) await anki.refreshDeckStats(selectedDeck.id);
        } catch (e) {
            fail(e);
        }
    }

    // Takes back the last grade of the sitting and shows that card again; cram
    // grades nothing, so it has nothing to undo.
    async function undoLastReview() {
        if (cramMode || gradedCards.length === 0) return;
        if (viewMode !== 'review' && !canUndoFromList) return;
        const card = gradedCards[gradedCards.length - 1];
        try {
            if (!(await writingOnLibrary(card.mark, async () => (await anki.undoReview(card), true)))) return;
            if (viewMode !== 'review') {
                // Back into the sitting, on the card whose grade was taken back.
                ankiPausedSessionStore.set(null);
                ankiViewModeStore.set('review');
            }
        } catch (e) {
            if (anki.isNothingToUndo(e)) {
                gradedCards = [];
                statusBarTextStore.set(tMsg('anki.nothingToUndo'));
            } else {
                fail(e);
            }
            return;
        }
        gradedCards = gradedCards.slice(0, -1);
        reviewSessionCount = Math.max(0, reviewSessionCount - 1);
        invalidateTrainingStats();
        statusBarTextStore.set(tMsg('anki.reviewUndone'));
    }

    // Suspend / bury / remove, in a context menu rather than beside the grading
    // buttons, where they would be pressed by mistake at speed.
    /** @type {{x: number, y: number, items: {label: string, onClick: () => void}[]} | null} */
    let cardMenu = $state(null);

    /** @param {MouseEvent} event */
    function openCardMenu(event) {
        if (!reviewCard) return;
        event.preventDefault();
        cardMenu = {
            x: event.clientX,
            y: event.clientY,
            items: [
                { label: $t('anki.suspendCard'), onClick: () => setAside(anki.suspendCard, 'anki.cardSuspended') },
                { label: $t('anki.buryCard'), onClick: () => setAside(anki.buryCard, 'anki.cardBuried') },
                { label: $t('anki.removeCard'), onClick: () => confirmRemoveCard() }
            ]
        };
    }

    // Removing is the only one not undoable from here.
    async function confirmRemoveCard() {
        const mark = libraryMark();
        if (!(await confirmAction($t('anki.removeCardConfirm'), { confirmLabel: $t('common.delete') }))) return;
        await setAside(anki.removeCard, 'anki.cardRemoved', mark);
    }

    /**
     * @param {(card: any, deck: any, opts: any) => Promise<any>} action
     * @param {string} messageKey
     * @param {{ epoch: number, path: string }} [mark] the library the card was read in
     */
    async function setAside(action, messageKey, mark = libraryMark()) {
        if (!reviewCard || !selectedDeck) return;
        const card = reviewCard;
        const deck = selectedDeck;
        try {
            const written = await writingOnLibrary(mark, async () => ({ next: await action(card, deck, { cram: cramMode }) }));
            if (!written) return;
            const next = written.next;
            statusBarTextStore.set(tMsg(messageKey));
            // Not an answer: the session count does not move.
            if (!next) {
                ankiViewModeStore.set('list');
                ankiPausedSessionStore.set(null);
                await anki.loadDecks();
                if (selectedDeck) await anki.refreshDeckStats(selectedDeck.id);
            }
        } catch (e) {
            fail(e);
        }
    }

    function openSettings() {
        if (!selectedDeck) return;
        settingsRetention = selectedDeck.requestRetention;
        settingsMaxInterval = selectedDeck.maximumInterval;
        settingsFuzz = selectedDeck.enableFuzz;
        const limit = anki.sessionLimitOf(selectedDeck);
        settingsLimited = limit !== null;
        settingsSessionLimit = limit === null ? 20 : limit;
        const perDay = selectedDeck.newPerDay;
        settingsNewLimited = perDay !== null && perDay !== undefined;
        settingsNewPerDay = settingsNewLimited ? Number(perDay) : 50;
        settingsDayStart = selectedDeck.dayStartHour ?? anki.DEFAULT_SETTINGS.dayStartHour;
        const own = selectedDeck.own || [];
        settingsOwn = Object.fromEntries(anki.SETTING_NAMES.map((n) => [n, own.includes(n)]));
        anki.loadDefaults().then((d) => (libraryDefaults = d));
        retention = null;
        anki.deckRetention(selectedDeck.id)
            .then((r) => (retention = r))
            .catch(() => (retention = null));
        boardAnswer.boardAnswerEnabled(selectedDeck.id).then((on) => (settingsBoardAnswer = boardAnswerWas = on));
        ankiViewModeStore.set('settings');
    }

    async function saveSettings() {
        if (!selectedDeck) return;
        try {
            await anki.saveDeckParams(selectedDeck.id, {
                own: anki.SETTING_NAMES.filter((n) => settingsOwn[n]),
                requestRetention: settingsRetention,
                maximumInterval: settingsMaxInterval,
                enableFuzz: settingsFuzz,
                sessionLimit: settingsLimited ? Math.max(0, Math.trunc(settingsSessionLimit)) : null,
                newPerDay: settingsNewLimited ? Math.max(0, Math.trunc(settingsNewPerDay)) : null,
                dayStartHour: Math.min(23, Math.max(0, Math.trunc(settingsDayStart)))
            });
            if (selectedDeck.sourceType !== anki.SOURCE_SCORES && settingsBoardAnswer !== boardAnswerWas) await boardAnswer.setBoardAnswer(selectedDeck.id, settingsBoardAnswer);
            ankiViewModeStore.set('list');
            statusBarTextStore.set(tMsg('anki.settingsSaved'));
        } catch (e) {
            fail(e);
        }
    }

    /** Hand a setting back to the library: the field shows the default again. */
    function inheritSetting(/** @type {string} */ name) {
        const d = libraryDefaults;
        if (name === 'requestRetention') settingsRetention = d.requestRetention;
        else if (name === 'maximumInterval') settingsMaxInterval = d.maximumInterval;
        else if (name === 'enableFuzz') settingsFuzz = d.enableFuzz;
        else if (name === 'dayStartHour') settingsDayStart = d.dayStartHour;
        else if (name === 'sessionLimit') {
            settingsLimited = d.sessionLimit !== null;
            if (d.sessionLimit !== null) settingsSessionLimit = d.sessionLimit;
        } else if (name === 'newPerDay') {
            settingsNewLimited = d.newPerDay !== null;
            if (d.newPerDay !== null) settingsNewPerDay = d.newPerDay;
        }
    }

    /** A cap as the default line shows it. */
    function capText(/** @type {number | null} */ v) {
        return v === null ? $t('anki.noLimit') : String(v);
    }

    function startEditing(/** @type {import("../services/ankiService.js").Deck} */ deck, /** @type {Event} */ event) {
        event.stopPropagation();
        deckEdit.start(deck.id, { name: deck.name, description: deck.description || '' });
    }

    async function syncDeck(/** @type {import("../services/ankiService.js").Deck} */ deck, /** @type {Event} */ event) {
        event.stopPropagation();
        try {
            await anki.syncDeckCards(deck);
            await anki.loadDecks();
            statusBarTextStore.set(tMsg('anki.deckSynced', { name: deck.name }));
        } catch (e) {
            fail(e);
        }
    }

    async function exportDeck(/** @type {import("../services/ankiService.js").Deck} */ deck, /** @type {Event} */ event) {
        event.stopPropagation();
        try {
            const res = await anki.exportDeckApkg(deck);
            if (res) statusBarTextStore.set(tMsg('anki.apkgExported', { name: deck.name, count: res.notes }));
        } catch (e) {
            fail(e);
        }
    }

    async function resetDeck(/** @type {import("../services/ankiService.js").Deck} */ deck, /** @type {Event} */ event) {
        event.stopPropagation();
        const mark = libraryMark();
        if (!(await confirmAction($t('anki.confirmResetDeck', { name: deck.name }), { confirmLabel: $t('common.reset') }))) return;
        try {
            if (!(await writingOnLibrary(mark, async () => (await anki.resetDeck(deck.id), true)))) return;
            statusBarTextStore.set(tMsg('anki.deckReset', { name: deck.name }));
        } catch (e) {
            fail(e);
        }
    }

    function backToList() {
        // Save a paused session if we were reviewing — but cram never
        // schedules, so it leaves no resumable session.
        if (viewMode === 'review' && selectedDeck && !cramMode) {
            ankiPausedSessionStore.set({ deckId: selectedDeck.id, sessionCount: reviewSessionCount });
        }
        cramMode = false;
        // Leaving clears the move selection (ADR-0025 rule 5): a set
        // selectedMoveStore freezes j/k browsing app-wide.
        hideAnkiAnswer();
        selectedMoveStore.set(null);
        ankiViewModeStore.set('list');
        if (selectedDeck) {
            anki.refreshDeckStats(selectedDeck.id).catch(() => {});
            loadDecks();
        }
    }
</script>

<!-- A deck setting is its own or the library's (ADR-0123): unchecked, the value shown is the
     default and the field is locked; checking it starts from that value. -->
{#snippet ownToggle(/** @type {string} */ name, /** @type {string} */ defaultText)}
    <label class="own-toggle" title={$t('anki.libraryDefault', { value: defaultText })}>
        <input type="checkbox" data-testid="anki-own-{name}" bind:checked={settingsOwn[name]} onchange={() => !settingsOwn[name] && inheritSetting(name)} />
        {$t('anki.ownSetting')}
    </label>
{/snippet}

<!-- A deck counter opens the positions it counts (ADR-0085, G7); a score deck's cards are scores,
     and an empty counter opens nothing, so both stay text. -->
{#snippet deckCount(/** @type {any} */ deck, /** @type {number} */ n, /** @type {string} */ label, /** @type {string} */ filter, /** @type {string | null} */ testid)}
    <span class="band-count" data-testid={testid}>
        {#if n > 0 && !isScoreDeck(deck)}
            <CountLink
                {label}
                title={$t('collection.browsePositions')}
                onclick={(e) => {
                    e.stopPropagation();
                    selectDeck(deck, filter);
                }}
            />
        {:else}
            {label}
        {/if}
    </span>
{/snippet}

{#snippet icon(/** @type {string} */ name, size = 14)}
    <svg width={size} height={size} aria-hidden="true"><use href="#anki-icon-{name}" /></svg>
{/snippet}

<div class="anki-panel">
    <svg class="icon-sprite" aria-hidden="true" width="0" height="0">
        {#each Object.entries(ICON) as [name, path] (name)}
            <symbol id="anki-icon-{name}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5">
                {#each Array.isArray(path) ? path : [path] as d, i (i)}
                    <path stroke-linecap="round" stroke-linejoin="round" {d} />
                {/each}
            </symbol>
        {/each}
    </svg>
    {#if viewMode === 'review' && reviewCard}
        <!-- Review Mode -->
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="view-header" oncontextmenu={openCardMenu} title={$t('anki.cardMenuHint')}>
            <button class="btn-back" onclick={backToList} title={$t('anki.backToDeckList') + ' (Esc)'}>{@render icon('back')}</button>
            <span class="view-title">{selectedDeck?.name}</span>
            <span class="review-count">#{reviewSessionCount + 1}</span>
            {#if cramMode}
                <span class="card-state state-cram">{$t('anki.cramBadge')}</span>
            {:else}
                <span class="card-state state-{reviewCard.card.state}">{anki.stateLabel(reviewCard.card.state, $t)}</span>
            {/if}
        </div>

        <!-- The grading strip stays put; the answer scrolls under it (ADR-0025). -->
        <div class="review-body">
            <div class="review-strip">
                <div class="review-position-id">
                    {#if isScoreCard}
                        {$t('anki.scoreQuestion', { a: scoreAways?.[0] ?? 0, b: scoreAways?.[1] ?? 0 })}
                    {:else}
                        {$t('anki.positionNumber', { id: reviewCard.position.id })}
                    {/if}
                </div>
                {#if cramMode}
                    <div class="review-buttons">
                        <button class="btn-rating" onclick={() => submitReview(1)} title={$t('anki.next') + ' (1-4)'}>
                            <span class="rating-label">{$t('anki.next')}</span>
                        </button>
                    </div>
                {:else}
                    <div class="review-buttons">
                        {#each RATING_BUTTONS as [key, rating] (rating)}
                            <button
                                class="btn-rating"
                                class:suggested={$boardState?.phase === 'graded' && $boardState.suggested === rating}
                                onclick={() => submitReview(rating)}
                                title={$t(key) + ` (${rating})`}
                            >
                                <span class="rating-label">{$t(key)}</span>
                                <span class="rating-key">{rating}</span>
                            </button>
                        {/each}
                    </div>
                    <button class="btn-undo" data-testid="anki-undo-review" disabled={gradedCards.length === 0} onclick={undoLastReview} title={$t('anki.undoReview') + ' (u)'}>
                        {$t('anki.undoReview')}
                    </button>
                {/if}
            </div>

            {#if $boardState?.phase === 'play'}
                <div class="board-answer" data-testid="anki-board-play">
                    <span>{$t('anki.boardAnswerHint')}</span>
                </div>
            {:else if $boardState?.phase === 'graded'}
                <div class="board-answer" data-testid="anki-board-verdict">
                    {#if !$boardState.verdict.legal}
                        {$t('anki.boardAnswerIllegal')}
                    {:else if $boardState.suggested === null}
                        {$t('anki.boardAnswerUnranked')}
                    {:else}
                        {$t('anki.boardAnswerSuggest', { rating: $t(RATING_KEYS[$boardState.suggested]), error: $boardState.verdict.errorMp })}
                    {/if}
                </div>
            {/if}

            <div class="review-answer">
                {#if !hasAnswer}
                    <div class="answer-absent">{isScoreCard ? $t('anki.badScoreKey') : $t('anki.noAnalysis')}</div>
                {:else if answerShown && isScoreCard}
                    <!-- The whole sheet, no fault ticking: Anki schedules a memory (ADR-0042 rule 3). -->
                    <ScoreCard card={scoreSheet} revealed locked />
                {:else if answerShown}
                    <AnalysisView
                        {analysis}
                        kind={answerKind}
                        {turnability}
                        {cubeValue}
                        {onRoll}
                        moves={answerMoves}
                        selectedMove={$selectedMoveStore}
                        {isPlayedMove}
                        {isPlayedCubeAction}
                        onRowClick={handleMoveRowClick}
                        {isMoney}
                        {jacoby}
                        {beaver}
                        {maxCube}
                    />
                    <!-- Silencieuse quand aucune règle ne s'applique. -->
                    <ExplanationLine {analysis} played={$boardState?.phase === 'graded' ? $boardState.verdict.notation : ''} neighbours={false} />
                {:else}
                    <div class="answer-slot"><AnswerMask class="answer-masked" onReveal={showAnkiAnswer} title={$t('anki.clickToReveal')} /></div>
                {/if}
            </div>
        </div>
    {:else if viewMode === 'settings' && selectedDeck}
        <!-- Settings Mode -->
        <div class="view-header">
            <button class="btn-back" onclick={backToList} title={$t('common.back')}>{@render icon('back')}</button>
            <span class="view-title">{$t('anki.settingsTitle', { name: selectedDeck.name })}</span>
        </div>
        <div class="settings-body">
            <div class="settings-row">
                <label>
                    <input type="checkbox" bind:checked={settingsNewLimited} disabled={!settingsOwn.newPerDay} />
                    {$t('anki.limitNewPerDay')}
                </label>
                {#if settingsNewLimited}
                    <input type="number" data-testid="anki-new-per-day" bind:value={settingsNewPerDay} min="0" max="9999" step="1" disabled={!settingsOwn.newPerDay} />
                {/if}
                {@render ownToggle('newPerDay', capText(libraryDefaults.newPerDay))}
            </div>
            <div class="settings-row">
                <label>
                    <input type="checkbox" data-testid="anki-session-limited" bind:checked={settingsLimited} disabled={!settingsOwn.sessionLimit} />
                    {$t('anki.limitSession')}
                </label>
                {#if settingsLimited}
                    <input type="number" bind:value={settingsSessionLimit} min="0" max="9999" step="1" disabled={!settingsOwn.sessionLimit} />
                {/if}
                {@render ownToggle('sessionLimit', capText(libraryDefaults.sessionLimit))}
            </div>
            <div class="settings-note">{$t('anki.limitSessionHint')}</div>
            <div class="settings-row">
                <label for="{settingsId}-day-start">{$t('anki.dayStartHour')}</label>
                <input id="{settingsId}-day-start" type="number" bind:value={settingsDayStart} min="0" max="23" step="1" disabled={!settingsOwn.dayStartHour} />
                {@render ownToggle('dayStartHour', `${libraryDefaults.dayStartHour} h`)}
            </div>
            <div class="settings-row">
                <label for="{settingsId}-retention">{$t('anki.retentionTarget')}</label>
                <input id="{settingsId}-retention" type="number" bind:value={settingsRetention} min="0.7" max="0.99" step="0.01" disabled={!settingsOwn.requestRetention} />
                <span class="settings-hint">{Math.round(settingsRetention * 100)}%</span>
                {@render ownToggle('requestRetention', `${Math.round(libraryDefaults.requestRetention * 100)}%`)}
            </div>
            <!-- The target is a choice; this is its outcome, shown and never
                 acted upon (ADR-0026 rule 5). -->
            <div class="settings-note">
                {#if retention && retention.sampleSize >= anki.RETENTION_MIN_SAMPLE}
                    {$t('anki.retentionMeasured', { measured: Math.round(retention.observedRetention * 100), sample: retention.sampleSize })}
                {:else if retention}
                    {$t('anki.retentionNotEnough', { sample: retention.sampleSize, needed: anki.RETENTION_MIN_SAMPLE })}
                {/if}
            </div>
            <!-- The change applies review by review, moving no due date (rule 8). -->
            <div class="settings-note">{$t('anki.retentionNotRetroactive')}</div>
            <div class="settings-row">
                <label for="{settingsId}-max-interval">{$t('anki.maxInterval')}</label>
                <input id="{settingsId}-max-interval" type="number" bind:value={settingsMaxInterval} min="1" max="36500" step="1" disabled={!settingsOwn.maximumInterval} />
                {@render ownToggle('maximumInterval', String(libraryDefaults.maximumInterval))}
            </div>
            <div class="settings-row">
                <label>
                    <input type="checkbox" bind:checked={settingsFuzz} disabled={!settingsOwn.enableFuzz} />
                    {$t('anki.enableFuzz')}
                </label>
                {@render ownToggle('enableFuzz', libraryDefaults.enableFuzz ? '✓' : '✗')}
            </div>
            {#if selectedDeck.sourceType !== anki.SOURCE_SCORES}
                <div class="settings-row">
                    <label>
                        <input type="checkbox" data-testid="anki-board-answer-option" bind:checked={settingsBoardAnswer} />
                        {$t('anki.boardAnswerOption')}
                    </label>
                </div>
                <div class="settings-note">{$t('anki.boardAnswerOptionHint')}</div>
            {/if}
            <div class="settings-actions">
                <button class="btn-primary wide" onclick={saveSettings}>{$t('common.save')}</button>
                <button class="btn-outline wide" onclick={backToList}>{$t('common.cancel')}</button>
            </div>
            <div class="settings-row">
                <button class="btn-outline wide" onclick={openReviewLog}>{$t('anki.openReviewLog')}</button>
            </div>
            <div class="settings-note">{$t('anki.reviewLogHint')}</div>
        </div>
    {:else if viewMode === 'log' && selectedDeck}
        <!-- Review log: a reading of what was answered, never a control. -->
        <div class="view-header">
            <button class="btn-back" onclick={() => ankiViewModeStore.set('settings')} title={$t('common.back')}>{@render icon('back')}</button>
            <span class="view-title">{$t('anki.reviewLogTitle', { name: selectedDeck.name })}</span>
        </div>
        {#if reviewLog.length === 0}
            <div class="settings-note">{$t('anki.reviewLogEmpty')}</div>
        {:else}
            <PanelTable rows={reviewLogRows} columns={reviewLogColumns}>
                {#snippet cells(/** @type {any} */ entry)}
                    <td>{entry.reviewedAt}</td>
                    <td class="num">{entry.subject}</td>
                    <td class="num">{entry.rating}</td>
                    <td class="num">{entry.state}</td>
                    <td class="num">{entry.scheduledDays}</td>
                {/snippet}
            </PanelTable>
            <div class="settings-note">{$t('anki.reviewLogCount', { n: reviewLog.length, limit: REVIEW_LOG_LIMIT })}</div>
        {/if}
    {:else}
        <!-- Deck List Mode. A selected deck takes over the strip: its counts, its settings and
             the study that Enter would start (ADR-0085, G1-G3). -->
        {#if selectedDeck && stats}
            <PanelHeader title={selectedDeck.name} onBack={() => anki.clearSelection()} backHint={$t('anki.allDecks')}>
                {@render deckCount(
                    selectedDeck,
                    stats.totalCount,
                    isScoreDeck(selectedDeck) ? $t('anki.cardsShort', { n: stats.totalCount }) : $t('statusBar.countPositions', { n: stats.totalCount }),
                    '',
                    'anki-total'
                )}
                {@render deckCount(selectedDeck, stats.dueCount, $t('anki.dueShort', { n: stats.dueCount }), 'due', 'anki-due')}
                <span class="band-sep">·</span>
                {@render deckCount(selectedDeck, stats.newCount, $t('anki.newTodayShort', { today: stats.newToday ?? stats.newCount, left: stats.newCount }), 'new', 'anki-new')}
                {@render deckCount(selectedDeck, stats.learningCount, $t('anki.learningShort', { n: stats.learningCount }), 'learning', 'anki-learning')}
                {@render deckCount(selectedDeck, stats.reviewCount, $t('anki.reviewShort', { n: stats.reviewCount }), 'review', 'anki-review')}
                {#snippet actions()}
                    <button class="icon-btn" data-testid="anki-settings" onclick={openSettings} title={$t('anki.deckSettingsTooltip')}>{@render icon('gear')}</button>
                    <button class="icon-btn" onclick={(e) => resetDeck(selectedDeck, e)} title={$t('anki.resetTooltip')}>{@render icon('sync')}</button>
                    {#if canUndoFromList}
                        <button class="btn-outline" data-testid="anki-undo-last" onclick={undoLastReview} title={$t('anki.undoReview') + ' (u)'}>{$t('anki.undoReview')}</button>
                    {/if}
                    <button class="btn-outline" data-testid="anki-cram" onclick={() => startSession(true)} disabled={!anki.canCram(stats)} title={$t('anki.cramTooltip')}>{$t('anki.cram')}</button>
                    <button class="btn-launch" data-testid="anki-study" onclick={() => startSession(false)} disabled={!anki.canStudy(stats, selectedDeck)}>
                        {@render icon('play', 12)}
                        {#if pausedSession && pausedSession.deckId === selectedDeck.id}
                            {$t('anki.resumeShort', { reviewed: pausedSession.sessionCount })}
                        {:else}
                            {$t('anki.studyShort')}
                        {/if}
                    </button>
                {/snippet}
            </PanelHeader>
        {:else}
            <PanelHeader title={$t('anki.title')} count={decks.length > 0 ? String(decks.length) : null}>
                {#snippet actions()}
                    {#if !showCreateForm}
                        <NewButton label={$t('anki.newDeck')} title={$t('anki.createNewDeckTooltip')} onclick={() => (showCreateForm = true)} />
                    {/if}
                {/snippet}
            </PanelHeader>
        {/if}
        {#if showCreateForm}
            <div class="deck-toolbar">
                <div class="create-form">
                    <input
                        type="text"
                        bind:value={newDeckName}
                        placeholder={$t('anki.deckNamePlaceholder')}
                        class="input-name"
                        onkeydown={(e) => {
                            if (e.key === 'Enter') createDeck();
                            if (e.key === 'Escape') showCreateForm = false;
                        }}
                    />
                    <select bind:value={newDeckSourceType} class="input-source">
                        <option value="collection">{$t('anki.sourceCollection')}</option>
                        <option value="search">{$t('anki.sourceCurrentSearch')}</option>
                        <option value={anki.SOURCE_SCORES}>{$t('anki.sourceScores')}</option>
                    </select>
                    {#if newDeckSourceType === 'collection'}
                        <select bind:value={newDeckSourceId} class="input-source">
                            <option value={0}>{$t('anki.selectCollection')}</option>
                            {#each collections as coll (coll.id)}
                                <option value={coll.id}>{coll.name} ({coll.positionCount})</option>
                            {/each}
                        </select>
                    {:else if newDeckSourceType === anki.SOURCE_SCORES}
                        <!-- Fixed: the 36 unordered scores of 2 to 9 away (ADR-0042 rule 2). -->
                        <span class="search-hint">{$t('anki.scoresCount', { count: UNORDERED_SCORES.length })}</span>
                    {:else}
                        <span class="search-hint">{$t('anki.positionsCount', { count: $positionsStore?.length ?? 0 })}</span>
                    {/if}
                    <button class="btn-outline" onclick={createDeck} title={$t('common.create')}>{@render icon('check')}</button>
                    <button class="btn-outline" onclick={() => (showCreateForm = false)}>{@render icon('cross')}</button>
                </div>
            </div>
        {/if}

        <PanelTable
            rows={decks}
            columns={deckColumns}
            selectedKey={selectedDeck?.id}
            pointerRows
            onSelect={(/** @type {import("../services/ankiService.js").Deck} */ deck) => selectDeck(deck)}
            onActivate={(/** @type {import("../services/ankiService.js").Deck} */ deck) => {
                selectDeck(deck);
                startSession(false);
            }}
            rowMenu={(/** @type {import("../services/ankiService.js").Deck} */ deck) =>
                deckEdit.isEditing(deck.id)
                    ? []
                    : menuFor(
                          'deck',
                          {
                              ...sendContext('deck', deck.id, deck.name ?? ''),
                              do: {
                                  ...sendContext('deck', deck.id, deck.name ?? '').do,
                                  open: () => selectDeck(deck),
                                  edit: () => deckEdit.start(deck.id, { name: deck.name, description: deck.description || '' })
                              }
                          },
                          $t
                      )}
            emptyText={$t('anki.empty')}
            emptyActions
            emptyAction={{ label: $t('anki.newDeck'), onClick: () => (showCreateForm = true) }}
        >
            {#snippet cells(deck)}
                {#if deckEdit.isEditing(deck.id)}
                    <td colspan="8">
                        <div class="deck-edit">
                            <input type="text" bind:value={deckEdit.draft.name} class="edit-field" onkeydown={deckEdit.onKeyDown} />
                            <input type="text" bind:value={deckEdit.draft.description} class="edit-field" placeholder={$t('anki.colDescription')} onkeydown={deckEdit.onKeyDown} />
                            <button class="icon-btn" onclick={() => deckEdit.save()} title={$t('common.save')}>{@render icon('check', 12)}</button>
                        </div>
                    </td>
                {:else}
                    <td class="name-cell"><span class="deck-name">{deck.name}</span></td>
                    <td class="desc-cell">{deck.description || ''}</td>
                    <td class="source-cell">{anki.sourceLabel(deck, collections, $t)}</td>
                    <td class="narrow-col count-cell num">{@render deckCount(deck, deck.cardCount, String(deck.cardCount), '', null)}</td>
                    <td class="narrow-col count-cell num">{@render deckCount(deck, deck.newAvailable ?? 0, deck.newAvailable ? `${deck.newToday ?? 0}/${deck.newAvailable}` : '', 'new', null)}</td>
                    <td class="narrow-col count-cell num">{@render deckCount(deck, deck.learningCount ?? 0, deck.learningCount ? String(deck.learningCount) : '', 'learning', null)}</td>
                    <td class="narrow-col count-cell num">{@render deckCount(deck, deck.reviewCount ?? 0, deck.reviewCount ? String(deck.reviewCount) : '', 'review', null)}</td>
                    <td class="actions-col">
                        <span class="item-actions">
                            <button class="icon-btn" onclick={(e) => startEditing(deck, e)} title={$t('anki.renameTooltip')}>{@render icon('edit', 12)}</button>
                            <button class="icon-btn" onclick={(e) => syncDeck(deck, e)} title={$t('anki.syncTooltip')}>{@render icon('sync', 12)}</button>
                            <button class="icon-btn" data-testid="anki-export-apkg" onclick={(e) => exportDeck(deck, e)} title={$t('anki.exportApkgTooltip')}>{@render icon('download', 12)}</button>
                            <button class="icon-btn delete" onclick={(e) => deleteDeck(deck, e)} title={$t('anki.deleteDeckTooltip')}>{@render icon('trash', 12)}</button>
                        </span>
                    </td>
                {/if}
            {/snippet}
        </PanelTable>
    {/if}

    {#if cardMenu}
        <ContextMenu x={cardMenu.x} y={cardMenu.y} items={cardMenu.items} onClose={() => (cardMenu = null)} />
    {/if}
</div>

<style>
    .icon-sprite {
        position: absolute;
        width: 0;
        height: 0;
        overflow: hidden;
    }

    .anki-panel {
        display: flex;
        flex-direction: column;
        height: 100%;
        font-size: var(--font-size-base);
        overflow: hidden;
        background: var(--color-surface);
        user-select: none;
        -webkit-user-select: none;
    }
    .anki-panel input {
        user-select: text;
        -webkit-user-select: text;
    }

    /* --- Buttons: one outlined family; the primary one carries the accent border, as in the other panels --- */
    .btn-outline {
        display: flex;
        align-items: center;
        gap: 4px;
        padding: 3px 8px;
        border: 1px solid var(--color-border);
        border-radius: 3px;
        background: var(--color-surface);
        color: var(--color-text);
        cursor: pointer;
        font-size: var(--font-size-small);
    }
    .btn-outline:hover:not(:disabled) {
        background: var(--color-surface-alt);
    }
    .btn-outline:disabled {
        opacity: 0.5;
        cursor: default;
    }

    .btn-primary {
        display: flex;
        align-items: center;
        gap: 4px;
        padding: 4px 12px;
        border: 1px solid var(--color-primary);
        border-radius: 3px;
        background: var(--color-surface);
        color: var(--color-text);
        cursor: pointer;
        font-size: var(--font-size-base);
    }
    .btn-primary:hover:not(:disabled) {
        background: var(--color-surface-alt);
    }
    .btn-primary:disabled {
        opacity: 0.5;
        cursor: not-allowed;
    }

    .wide {
        padding: 4px 16px;
        font-size: var(--font-size-base);
    }

    /* --- Deck toolbar --- */
    .deck-toolbar {
        display: flex;
        min-height: 24px;
        align-items: center;
        padding: 4px 8px;
        border-bottom: 1px solid var(--color-border);
        background: var(--color-surface-alt);
        flex-shrink: 0;
    }

    .create-form {
        display: flex;
        align-items: center;
        gap: 4px;
        flex: 1;
    }

    .input-name,
    .input-source,
    .edit-field {
        padding: 2px 6px;
        border: 1px solid var(--color-border);
        border-radius: 3px;
        font-size: var(--font-size-small);
    }
    .input-name,
    .edit-field {
        flex: 1;
        min-width: 80px;
    }

    .search-hint {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }

    /* --- Deck table cells --- */
    .name-cell,
    .desc-cell,
    .source-cell {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        max-width: 0;
    }
    .deck-name {
        font-weight: 500;
    }
    .desc-cell {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }
    .source-cell {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        font-family: var(--font-family-mono);
    }

    .deck-edit {
        display: flex;
        align-items: center;
        gap: 4px;
        width: 100%;
    }

    /* Numbers read down a column when they align on their units (ADR-0085, G4). */
    .anki-panel td.num {
        text-align: right;
        font-variant-numeric: tabular-nums;
    }

    /* --- Selected deck's strip --- */
    .band-count {
        flex-shrink: 0;
        font-variant-numeric: tabular-nums;
    }
    .band-sep {
        flex-shrink: 0;
    }

    /* The strip's primary action launches a session: drawn full, the one filled button of the
       view (ADR-0085, G3). */
    .btn-launch {
        display: inline-flex;
        align-items: center;
        gap: var(--space-1);
        padding: var(--space-1) var(--space-2);
        border: 1px solid var(--color-primary);
        border-radius: var(--radius);
        background: var(--color-primary);
        color: var(--color-on-primary);
        cursor: pointer;
        font-size: var(--font-size-small);
    }
    .btn-launch:disabled {
        opacity: 0.5;
        cursor: not-allowed;
    }

    /* --- Review and settings views --- */
    .view-header {
        display: flex;
        align-items: center;
        gap: 8px;
        padding: 5px 8px;
        background: var(--color-surface-alt);
        border-bottom: 1px solid var(--color-border);
        flex-shrink: 0;
    }

    .btn-back {
        background: none;
        border: none;
        cursor: pointer;
        font-size: var(--font-size-title);
        color: var(--color-text-muted);
        padding: 2px 6px;
        line-height: 1;
    }
    .btn-back:hover {
        color: var(--color-text);
    }

    .view-title {
        font-size: var(--font-size-base);
        font-weight: 600;
        color: var(--color-text);
        flex: 1;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }
    .review-count {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }

    .card-state {
        font-size: var(--font-size-small);
        padding: 1px 6px;
        border-radius: 3px;
        font-weight: 500;
        background: var(--color-surface);
        color: var(--color-text-muted);
    }

    .review-body {
        flex: 1;
        display: flex;
        flex-direction: column;
        padding: 12px;
        gap: 8px;
        min-height: 0;
        /* Query container: the answer lays out on the panel's own width. */
        container-type: inline-size;
    }

    /* The grading strip: fixed, above the answer, never scrolled away. */
    .review-strip {
        flex: 0 0 auto;
        display: flex;
        flex-direction: column;
        align-items: center;
        gap: 8px;
    }

    .review-position-id {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }

    .review-buttons {
        display: flex;
        gap: 6px;
        width: 100%;
        max-width: 320px;
    }

    /* The only part that scrolls, both axes (never clip revealed columns);
       top-aligned so the answer stays near the grading buttons. */
    .review-answer {
        flex: 1;
        min-height: 0;
        overflow: auto;
        display: flex;
        flex-direction: column;
        align-items: center;
        justify-content: flex-start;
        padding-top: 10px;
    }

    .answer-slot {
        width: 100%;
        max-width: 320px;
    }

    .answer-absent {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }

    .btn-rating {
        flex: 1;
        display: flex;
        flex-direction: column;
        align-items: center;
        padding: 4px 4px;
        border: 1px solid var(--color-border);
        border-radius: 3px;
        cursor: pointer;
        background: var(--color-surface);
        color: var(--color-text);
        gap: 2px;
    }
    .btn-undo {
        padding: 2px 8px;
        border: 1px solid var(--color-border);
        border-radius: 3px;
        cursor: pointer;
        background: var(--color-surface);
        color: var(--color-text);
        font-size: var(--font-size-small);
    }
    .btn-undo:disabled {
        cursor: default;
        opacity: 0.5;
    }
    .btn-rating.suggested {
        outline: 2px solid var(--color-primary);
    }

    .board-answer {
        display: flex;
        align-items: center;
        gap: 8px;
        padding: 6px 8px;
        font-size: var(--font-size-small);
    }

    .btn-rating:hover {
        background: var(--color-surface-alt);
    }

    .rating-label {
        font-size: var(--font-size-small);
        font-weight: 500;
    }
    .rating-key {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }

    .settings-body {
        padding: 12px;
        display: flex;
        flex-direction: column;
        gap: 10px;
    }

    .settings-note {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        margin: -2px 0 6px;
    }

    .settings-row {
        display: flex;
        align-items: center;
        gap: 8px;
    }

    .settings-row label {
        min-width: 140px;
        font-size: var(--font-size-small);
        display: flex;
        align-items: center;
        gap: 4px;
    }

    .settings-row input[type='number'] {
        width: 80px;
        padding: 2px 6px;
        border: 1px solid var(--color-border);
        border-radius: 3px;
        font-size: var(--font-size-small);
    }

    .settings-hint {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }

    .own-toggle {
        margin-left: auto;
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        white-space: nowrap;
    }

    .settings-actions {
        display: flex;
        gap: 8px;
        margin-top: 4px;
    }
</style>
