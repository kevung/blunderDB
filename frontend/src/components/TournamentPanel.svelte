<script>
    import { confirmAction } from '../services/confirmService.js';
    import NewButton from './panels/NewButton.svelte';
    import { logger } from '../utils/logger.js';
    import { swapPlayersErrorKey } from '../utils/swapPlayersError.js';
    import { focusPanelUnlessTyping } from '../utils/panelFocus.js';
    import { fmtMwc7, mwc7Tooltip, mwc7Percent } from '../utils/mwc7.js';
    import { createInlineEdit } from '../utils/inlineEdit.svelte.js';
    import { autofocus } from '../utils/autofocus.js';
    import { onChange } from '../utils/onChange.js';
    import { onMount, onDestroy, untrack } from 'svelte';
    import { createReorder } from '../utils/reorder.js';
    import EntityAutocomplete from './EntityAutocomplete.svelte';
    import TournamentReview from './TournamentReview.svelte';
    import MatchSheet from './MatchSheet.svelte';
    import MatchPrintModal from './MatchPrintModal.svelte';
    import PaperArchiveModal from './PaperArchiveModal.svelte';
    import { modifierSelect, idsFor } from '../utils/multiSelect.js';
    import PanelTable, { navigationDelta, stepSelection } from './panels/PanelTable.svelte';
    import { menuFor } from '../services/actionCatalog.js';
    import { sendContext, otherBases } from '../services/sendActions.js';
    import { offerMatches, offerTournament } from '../services/analysisLauncher.js';
    import PanelHeader from './panels/PanelHeader.svelte';
    import CountLink from './panels/CountLink.svelte';
    import { loadPositionsFromSelection, openStatsFor } from '../services/positionLoader.js';
    import {
        GetAllTournaments,
        CreateTournament,
        DeleteTournament,
        UpdateTournament,
        GetTournamentMatches,
        RemoveMatchFromTournament,
        ListMatches,
        AddMatchToTournament,
        GetMatchMovePositions,
        LoadAnalysis,
        SwapMatchPlayers,
        SaveLastVisitedPosition,
        UpdateMatchComment,
        UpdateTournamentComment,
        UpdateTournamentOrigin,
        ReorderTournamentMatches,
        GetPositionIDsByTournament
    } from '../../wailsjs/go/database/Database.js';
    import { openPanels, PANEL, closePanel, statusBarTextStore, statusBarModeStore } from '../stores/uiStore';
    import { tournamentsStore, selectedTournamentStore, tournamentMatchesStore, tournamentOpenRequestStore, tournamentIDsFilterStore } from '../stores/tournamentStore';
    import {
        directionSummariesStore,
        openDirectionIdStore,
        refreshDirectionSummaries,
        createDirection,
        openDirection,
        closeDirection,
        directionIsLoading,
        defaultConfig
    } from '../stores/directionStore';
    import { directionOwnsKey, directionPageShown, directionSearchKey } from '../services/directionKeys.js';
    import { directionFullscreenKey } from '../services/directionFullscreen.js';
    import { positionStore, matchContextStore, lastVisitedMatchStore } from '../stores/positionStore';
    import { analysisStore, selectedMoveStore } from '../stores/analysisStore';
    import { commentTextStore, dbMutationCounterStore } from '../stores/uiStore';
    import { databaseLoadedStore, libraryChangedStore } from '../stores/databaseStore';
    import { maintenanceStore, maintenanceEndedStore, STATS_MATCHES } from '../stores/maintenanceStore.js';
    import { panelKeyGuard } from '../services/keyboardService.js';
    import { registerKeys } from '../services/keyDispatch.js';
    import { t, tMsg } from '../i18n';
    import { get } from 'svelte/store';
    import { noteSelection, forgetSelection } from '../stores/exchangeObjectStore.js';
    import { readOfLibrary, isLibraryLeft, libraryMark, writingOnLibrary, activeGroupId } from '../stores/groupActivityStore.js';
    import { libraryDragAttrs } from '../utils/libraryDrag.js';

    /** @typedef {import('../../wailsjs/go/models').domain.Tournament} Tournament */
    /** @typedef {import('../../wailsjs/go/models').domain.Match} Match */

    // Read-only mirrors of stores
    let tournaments = $derived($tournamentsStore || []);
    let selectedTournament = $derived($selectedTournamentStore);
    // The review (ADR-0081) reads every decision of the player's year: shown on demand.
    let reviewOpen = $state(false);
    let tournamentPlayers = $derived([...new Set(($tournamentMatchesStore || []).flatMap((m) => [m.player1_name, m.player2_name]).filter(Boolean))].sort());
    let tournamentMatches = $derived($tournamentMatchesStore || []);
    let visible = $derived($openPanels.has(PANEL.TOURNAMENT));

    /* Tournois dirigés, par identifiant : la liste le dit sans rejouer la Direction. */
    const directedById = $derived(new Map(($directionSummariesStore || []).map((d) => [d.tournamentId, d])));
    const selectedDirection = $derived(selectedTournament ? directedById.get(selectedTournament.id) || null : null);

    /* Diriger un tournoi : part de la configuration recommandée, modifiable tant que rien
       n'est lancé. */
    /** @param {Tournament} tournament */
    async function startDirecting(tournament) {
        try {
            // null: not created, and the status bar already says why.
            if ((await createDirection(tournament.id, defaultConfig(tournament.name))) === null) return;
            statusBarTextStore.set(tMsg('direction.settings.created'));
        } catch (e) {
            logger.error('direction: create failed', e);
            statusBarTextStore.set(tMsg('direction.settings.errorCreating'));
        }
    }

    /** @param {Tournament} tournament */
    async function toggleDirection(tournament) {
        if ($openDirectionIdStore === tournament.id) {
            if (directionIsLoading()) return;
            closeDirection();
            return;
        }
        await openDirection(tournament.id);
    }

    // Sorting state, cycled by the table header (asc → desc → unsorted)
    let sort = $state(/** @type {{ column: string | null, direction: string }} */ ({ column: null, direction: 'asc' }));
    let thenBy = $state(/** @type {{ column: string, direction: 'asc' | 'desc' }[]} */ ([]));
    let highlightedId = $state(/** @type {number | null} */ (null)); // a single click only highlights; opening is the double-click
    let listTable = $state(/** @type {{ scrollToRow: (row: Tournament) => Promise<void>, focusRow: (row: Tournament) => Promise<void> } | null} */ (null)); // PanelTable of the tournament list, mounted while none is selected
    // The list narrows as the user types: name, location, origin or date, every word must match.
    let filterText = $state('');
    // A Stats count restricts the list to the tournaments it counts, until cleared.
    const idSet = $derived($tournamentIDsFilterStore ? new Set($tournamentIDsFilterStore) : null);
    const narrowed = $derived(filterText.trim() !== '' || idSet !== null);
    const filteredTournaments = $derived.by(() => {
        const words = filterText.toLowerCase().split(/\s+/).filter(Boolean);
        const pool = idSet ? tournaments.filter((tr) => idSet.has(tr.id)) : tournaments;
        if (words.length === 0) return pool;
        return pool.filter((tr) => {
            const haystack = `${tr.name ?? ''} ${tr.location ?? ''} ${tr.origin ?? ''} ${tr.date || tr.effectiveDate || ''}`.toLowerCase();
            return words.every((w) => haystack.includes(w));
        });
    });
    const sortedTournaments = $derived(sortTournaments(filteredTournaments, [sort, ...thenBy]));

    const tournamentColumns = $derived([
        { key: 'index', label: '#', narrow: true },
        { key: 'date', label: $t('tournament.date'), sortable: true, narrow: true },
        { key: 'name', label: $t('tournament.name'), sortable: true },
        { key: 'matches', label: $t('tournament.matches'), sortable: true, narrow: true },
        { key: 'location', label: $t('tournament.location'), sortable: true },
        { key: 'origin', label: $t('tournament.origin'), sortable: true, title: $t('tournament.originHint') },
        { key: 'pr', label: 'PR', sortable: true, narrow: true },
        { key: 'mwc', label: 'MWC', sortable: true, narrow: true },
        { key: 'mwc7', label: $t('mwc7.short'), sortable: true, narrow: true, title: $t('mwc7.name') },
        { key: 'actions', actions: true }
    ]);

    const matchColumns = $derived([
        { key: 'index', label: '#', narrow: true },
        { key: 'player1', label: $t('tournament.player1') },
        { key: 'player2', label: $t('tournament.player2') },
        { key: 'length', label: $t('tournament.pts'), narrow: true },
        { key: 'pr', label: 'PR', narrow: true },
        { key: 'mwc', label: 'MWC', narrow: true },
        { key: 'mwc7', label: $t('mwc7.short'), narrow: true, title: $t('mwc7.name') },
        { key: 'comment', label: $t('tournament.comment'), class: 'comment-col' },
        { key: 'actions', actions: true }
    ]);

    // New tournament form
    let newTournamentName = $state('');
    let creating = $state(false);

    /** @param {HTMLElement} node */
    function focusOnMount(node) {
        node.focus();
    }
    let newTournamentDate = $state('');
    let newTournamentLocation = $state('');

    // Edit tournament (name, date, location and origin in one row)
    const tournamentEdit = createInlineEdit({
        onSave: async (id, draft, mark) => {
            const name = draft.name.trim();
            if (!name) return false; // a tournament keeps its name until a new one is typed
            try {
                const origin = draft.origin.trim();
                const before = get(tournamentsStore).find((tr) => tr.id === id);
                const write = async () => {
                    await UpdateTournament(id, name, draft.date.trim(), draft.location.trim());
                    if (origin !== (before?.origin ?? '')) await UpdateTournamentOrigin(id, origin);
                    return true;
                };
                if (!(await writingOnLibrary(mark, write))) return;
                await loadTournaments();
                if (selectedTournament && selectedTournament.id === id) {
                    // The effective date is derived by the database: only the
                    // reloaded row knows it once the entered date is cleared.
                    const saved = get(tournamentsStore).find((tr) => tr.id === id);
                    if (saved) selectedTournamentStore.set(saved);
                }
            } catch (error) {
                logger.error('Error updating tournament:', error);
            }
        }
    });

    // Add match to tournament: only matches not yet assigned to one are offered
    let addMatchSearch = $state('');
    // The matches that can still join a tournament: one bounded page from the
    // database, narrowed by what is typed (never the whole library).
    let availableMatches = $state.raw(/** @type {Match[]} */ ([]));

    // The database already filtered on the typed text.
    const matchMatchesQuery = () => true;

    // Match comment editing (one cell of the matches table)
    const matchCommentEdit = createInlineEdit({
        onSave: async (matchId, comment, mark) => {
            try {
                if (!(await writingOnLibrary(mark, async () => (await UpdateMatchComment(matchId, comment), true)))) return;
                tournamentMatchesStore.set(tournamentMatches.map((m) => (m.id === matchId ? /** @type {any} */ ({ ...m, comment }) : m)));
            } catch (error) {
                logger.error('Error saving match comment:', error);
            }
        }
    });

    // Tournament comment editing (detail header)
    const tournamentCommentEdit = createInlineEdit({
        onSave: async (tournamentId, comment, mark) => {
            if (!selectedTournament || selectedTournament.id !== tournamentId) return;
            try {
                if (!(await writingOnLibrary(mark, async () => (await UpdateTournamentComment(tournamentId, comment), true)))) return;
                selectedTournamentStore.set(/** @type {any} */ ({ ...selectedTournament, comment }));
            } catch (error) {
                logger.error('Error saving tournament comment:', error);
            }
        }
    });

    // Load/unload data when the panel is shown or hidden
    $effect(
        onChange(
            () => $openPanels.has(PANEL.TOURNAMENT),
            (/** @type {boolean} */ v) => {
                if (v) {
                    if ($databaseLoadedStore) loadTournaments();
                    selectedTournamentStore.set(null);
                    tournamentMatchesStore.set([]);
                } else {
                    listLoaded = false;
                    selectedTournamentStore.set(null);
                    tournamentMatchesStore.set([]);
                    tournamentEdit.cancel();
                    addMatchSearch = '';
                }
            },
            false
        )
    );

    // True once the list has been fetched since the panel was shown: an open request is judged against it, not a stale list.
    let listLoaded = $state(false);

    $effect(() => {
        void selectedTournament?.id;
        untrack(() => {
            sheetMatchId = null;
            multi = new Set();
        });
    });

    // The matches selected with Ctrl/Shift+click, and the dialogs of print and paper archive they open.
    let multi = $state(/** @type {Set<number>} */ (new Set()));
    let multiAnchor = /** @type {number | null} */ (null);
    const tournamentMatchLabel = (/** @type {any} */ m) => `${m.player1_name ?? ''} – ${m.player2_name ?? ''}`;
    /** The send group of a match of the tournament: a row of the multiple selection sends it all. */
    const sendTournamentMatch = (/** @type {any} */ match) =>
        sendContext(
            'match',
            match.id,
            tournamentMatchLabel(match),
            tournamentMatches.filter((/** @type {any} */ m) => multi.has(m.id)).map((/** @type {any} */ m) => ({ id: m.id, label: tournamentMatchLabel(m) }))
        );
    let printMatchIds = $state(/** @type {number[] | null} */ (null));
    let archiveMatchIds = $state(/** @type {number[] | null} */ (null));

    // The match whose sheet sits under the table: one click on its row.
    let sheetMatchId = $state(/** @type {number | null} */ (null));
    // Bumped when the sheet's match changed under it (players swapped): the sheet is read again.
    let sheetVersion = $state(0);
    /** @type {{ handleSheetKey: (e: KeyboardEvent) => boolean } | undefined} */
    let sheet = $state();

    /** The sheet follows the match list after a deletion made from the sheet itself. */
    async function onSheetDeleted() {
        sheetMatchId = null;
        if (!selectedTournament) return;
        try {
            tournamentMatchesStore.set((await readOfLibrary(() => GetTournamentMatches(selectedTournament.id))) || []);
            await loadTournaments();
        } catch (error) {
            if (isLibraryLeft(error)) return;
            logger.error('Error reloading tournament matches:', error);
        }
    }

    /** Prints every match of a tournament, read for the menu of a row that is not the open one. */
    async function printTournament(/** @type {any} */ tournament) {
        try {
            const matches = (await readOfLibrary(() => GetTournamentMatches(tournament.id))) || [];
            if (matches.length) printMatchIds = matches.map((/** @type {any} */ m) => m.id);
        } catch (error) {
            if (isLibraryLeft(error)) return;
            logger.error('Error reading tournament matches:', error);
        }
    }

    async function loadTournaments() {
        try {
            const loaded = await readOfLibrary(() => GetAllTournaments());
            tournamentsStore.set(loaded || []);
        } catch (error) {
            if (isLibraryLeft(error)) return;
            logger.error('Error loading tournaments:', error);
        } finally {
            listLoaded = true;
        }
    }

    /** @type {ReturnType<typeof setTimeout> | undefined} */
    let addMatchTimer;
    $effect(
        onChange(
            () => addMatchSearch.trim(),
            () => {
                clearTimeout(addMatchTimer);
                addMatchTimer = setTimeout(loadAllMatches, 200);
            },
            ''
        )
    );

    async function loadAllMatches() {
        try {
            availableMatches = (await readOfLibrary(() => ListMatches(/** @type {any} */ ({ Unassigned: true, Text: addMatchSearch.trim(), Limit: 50 })))) || [];
        } catch (error) {
            if (isLibraryLeft(error)) return;
            logger.error('Error loading matches:', error);
            availableMatches = [];
        }
    }

    /**
     * @param {Tournament} t
     * @param {string | null} column
     * @returns {string | number | null}
     */
    function sortValue(t, column) {
        switch (column) {
            case 'name':
                return (t.name || '').toLowerCase();
            case 'date':
                return t.effectiveDate || t.date || '';
            case 'location':
                return (t.location || '').toLowerCase();
            case 'origin':
                return (t.origin || '').toLowerCase();
            case 'matches':
                return t.matchCount || 0;
            case 'pr':
                return t.pr || 0;
            case 'mwc':
                return t.mwc_loss || 0;
            case 'mwc7':
                return mwc7Percent(t.mwc7) ?? -1;
            default:
                return null;
        }
    }

    /**
     * @param {Tournament[]} list
     * @param {{ column: string | null, direction: string }[]} keys the criteria, most significant first
     */
    function sortTournaments(list, keys) {
        const active = keys.filter((k) => k.column && sortValue(/** @type {any} */ ({}), k.column) !== null);
        if (!active.length) return list;
        return [...list].sort((a, b) => {
            for (const { column, direction } of active) {
                const valA = sortValue(a, column);
                const valB = sortValue(b, column);
                const cmp = typeof valA === 'number' ? valA - /** @type {number} */ (valB) : String(valA).localeCompare(String(valB));
                if (cmp) return direction === 'asc' ? cmp : -cmp;
            }
            return 0;
        });
    }

    // The positions of the open tournament: their count is the strip's link, and the link opens
    // exactly these ids. Re-read when a match joins or leaves.
    let tournamentPositionIds = $state(/** @type {number[]} */ ([]));
    $effect(() => {
        const id = selectedTournament?.id;
        void tournamentMatches.length;
        if (!id) {
            tournamentPositionIds = [];
            return;
        }
        let stale = false;
        Promise.resolve(GetPositionIDsByTournament(id))
            .then((ids) => {
                if (!stale) tournamentPositionIds = ids || [];
            })
            .catch((e) => logger.error('Error loading tournament positions:', e));
        return () => {
            stale = true;
        };
    });

    // Back from a tournament's matches to the list of tournaments.
    function leaveTournament() {
        selectedTournamentStore.set(null);
        forgetSelection('tournament');
        tournamentMatchesStore.set([]);
        addMatchSearch = '';
        tournamentCommentEdit.cancel();
    }

    /** @param {Tournament} tournament */
    async function selectTournament(tournament) {
        if (selectedTournament && selectedTournament.id === tournament.id) {
            selectedTournamentStore.set(null);
            forgetSelection('tournament');
            tournamentMatchesStore.set([]);
            addMatchSearch = '';
            return;
        }
        await openTournament(tournament);
    }

    /** Opens the tournament's detail, whatever was open before. @param {Tournament} tournament */
    async function openTournament(tournament) {
        selectedTournamentStore.set(tournament);
        noteSelection('tournament', { id: tournament.id, label: tournament.name });
        addMatchSearch = '';
        await loadAllMatches();
        try {
            const matches = await readOfLibrary(() => GetTournamentMatches(tournament.id));
            tournamentMatchesStore.set(matches || []);
        } catch (error) {
            if (isLibraryLeft(error)) return;
            logger.error('Error loading tournament matches:', error);
        }
    }

    // A tournament requested by another panel (Stats) opens as a click on its row does, once the list is loaded.
    $effect(() => {
        const requested = $tournamentOpenRequestStore;
        if (requested == null || !$openPanels.has(PANEL.TOURNAMENT) || !listLoaded) return;
        untrack(() => {
            tournamentOpenRequestStore.set(null);
            const found = tournaments.find((tr) => tr.id === requested);
            if (found) openTournament(found);
            else statusBarTextStore.set(tMsg('tournament.gone'));
        });
    });

    function cancelCreation() {
        newTournamentName = '';
        newTournamentDate = '';
        newTournamentLocation = '';
        creating = false;
    }

    async function createTournament() {
        if (!newTournamentName.trim()) return;
        try {
            const knownIds = new Set(sortedTournaments.map((x) => x.id));
            await CreateTournament(newTournamentName.trim(), newTournamentDate, newTournamentLocation.trim());
            await loadTournaments();
            // The creation field is about to vanish: the new row takes the focus, not <body>.
            const created = sortedTournaments.find((x) => !knownIds.has(x.id));
            if (created) {
                highlightedId = created.id;
                listTable?.focusRow(created);
            }
            statusBarTextStore.set(tMsg('tournament.created', { name: newTournamentName.trim() }));
            newTournamentName = '';
            newTournamentDate = '';
            newTournamentLocation = '';
            creating = false;
        } catch (error) {
            logger.error('Error creating tournament:', error);
            statusBarTextStore.set(tMsg('tournament.errorCreating'));
        }
    }

    /**
     * @param {Tournament} tournament
     * @param {Event | undefined} event
     */
    async function deleteTournamentEntry(tournament, event) {
        event?.stopPropagation();
        const mark = libraryMark();
        if (!(await confirmAction(get(t)('tournament.confirmDelete', { name: tournament.name }), { confirmLabel: get(t)('common.delete') }))) return;
        try {
            if (!(await writingOnLibrary(mark, async () => (await DeleteTournament(tournament.id), true)))) return;
            await loadTournaments();
            if (selectedTournament && selectedTournament.id === tournament.id) {
                selectedTournamentStore.set(null);
                forgetSelection('tournament');
                tournamentMatchesStore.set([]);
            }
            statusBarTextStore.set(tMsg('tournament.deleted'));
        } catch (error) {
            logger.error('Error deleting tournament:', error);
        }
    }

    /**
     * @param {Tournament} tournament
     * @param {Event | undefined} event
     */
    function startEdit(tournament, event) {
        event?.stopPropagation();
        // The derived date is only a placeholder: the form's date stays empty until one is typed.
        tournamentEdit.start(tournament.id, {
            name: tournament.name,
            date: tournament.date || '',

            location: tournament.location || '',
            origin: tournament.origin || ''
        });
    }

    /** The date typed in the edit form (the draft is typed as a bare string by the helper). */
    const draftDate = () => /** @type {any} */ (tournamentEdit.draft).date;

    /** @param {number} matchId */
    async function addMatchToTournament(matchId) {
        if (!selectedTournament) return;
        try {
            await AddMatchToTournament(selectedTournament.id, matchId);
            const matches = await readOfLibrary(() => GetTournamentMatches(selectedTournament.id));
            tournamentMatchesStore.set(matches || []);
            await loadTournaments();
            await loadAllMatches();
        } catch (error) {
            if (isLibraryLeft(error)) return;
            logger.error('Error adding match:', error);
        }
    }

    /** @param {number} matchId */
    async function removeMatch(matchId) {
        if (!selectedTournament) return;
        try {
            await RemoveMatchFromTournament(matchId);
            const matches = await readOfLibrary(() => GetTournamentMatches(selectedTournament.id));
            tournamentMatchesStore.set(matches || []);
            await loadTournaments();
        } catch (error) {
            if (isLibraryLeft(error)) return;
            logger.error('Error removing match:', error);
        }
    }

    // Match reordering: ▲/▼ buttons and pointer drag share one helper.
    const matchOrder = createReorder({
        get: () => (selectedTournament ? tournamentMatches : null),
        set: (next) => tournamentMatchesStore.set(next),
        persist: (next) =>
            ReorderTournamentMatches(
                /** @type {any} */ (selectedTournament).id,
                next.map((m) => m.id)
            ),
        label: 'matches'
    });

    /** @param {Match} match */
    async function swapMatchPlayersInTournament(match) {
        const mark = libraryMark();
        try {
            if (!(await writingOnLibrary(mark, async () => (await SwapMatchPlayers(match.id), true)))) return;
        } catch (error) {
            logger.error('Error swapping match players:', error);
            statusBarTextStore.set(tMsg(swapPlayersErrorKey(error, 'tournament.errorSwapping')));
            return;
        }
        sheetVersion += 1;
        // The write is done: said even when the library is left before the reload below answers.
        statusBarTextStore.set(tMsg('tournament.swappedPlayers'));
        try {
            if (selectedTournament) {
                const matches = await readOfLibrary(() => GetTournamentMatches(selectedTournament.id));
                tournamentMatchesStore.set(matches || []);
            }

            // If we are currently viewing this match in match mode, update context
            const currentContext = get(matchContextStore);
            if (currentContext && currentContext.isMatchMode && currentContext.matchID === match.id) {
                const movePositions = await GetMatchMovePositions(match.id);
                if (movePositions && movePositions.length > 0) {
                    const currentIndex = Math.min(currentContext.currentIndex, movePositions.length - 1);
                    matchContextStore.set({
                        isMatchMode: true,
                        matchID: match.id,
                        movePositions: movePositions,
                        currentIndex: currentIndex,
                        player1Name: movePositions[0].player1_name,
                        player2Name: movePositions[0].player2_name
                    });
                    positionStore.set(movePositions[currentIndex].position);
                }
            }
        } catch (error) {
            if (isLibraryLeft(error)) return;
            logger.error('Error reloading the tournament after a swap:', error);
        }
    }

    /** @param {Match} match */
    async function openMatch(match) {
        try {
            const movePositions = await GetMatchMovePositions(match.id);
            if (!movePositions || movePositions.length === 0) {
                statusBarTextStore.set(tMsg('tournament.noMovesFound'));
                return;
            }

            let startIndex = 0;
            const lastVisitedMatch = get(lastVisitedMatchStore);
            // First check in-memory store for same session, then check DB-persisted value
            if (lastVisitedMatch && lastVisitedMatch.matchID === match.id) {
                if (lastVisitedMatch.currentIndex >= 0 && lastVisitedMatch.currentIndex < movePositions.length) {
                    startIndex = lastVisitedMatch.currentIndex;
                }
            } else if (match.last_visited_position >= 0 && match.last_visited_position < movePositions.length) {
                startIndex = match.last_visited_position;
            }

            matchContextStore.set({
                isMatchMode: true,
                matchID: match.id,
                movePositions: movePositions,
                currentIndex: startIndex,
                player1Name: match.player1_name,
                player2Name: match.player2_name
            });

            const startMovePos = movePositions[startIndex];
            positionStore.set(startMovePos.position);

            let analysis = null;
            try {
                analysis = await readOfLibrary(() => LoadAnalysis(startMovePos.position.id));
            } catch (_e) {
                if (isLibraryLeft(_e)) return;
                /* ignored */
            }

            const currentPlayedMove = startMovePos.checker_move || '';
            const currentPlayedCubeAction = startMovePos.cube_action || '';

            analysisStore.set(
                /** @type {any} */ ({
                    positionId: analysis?.positionId || null,
                    xgid: analysis?.xgid || '',
                    player1: analysis?.player1 || '',
                    player2: analysis?.player2 || '',
                    analysisType: analysis?.analysisType || '',
                    analysisEngineVersion: analysis?.analysisEngineVersion || '',
                    checkerAnalysis: analysis?.checkerAnalysis || { moves: [] },
                    doublingCubeAnalysis: analysis?.doublingCubeAnalysis || {
                        analysisDepth: '',
                        playerWinChances: 0,
                        playerGammonChances: 0,
                        playerBackgammonChances: 0,
                        opponentWinChances: 0,
                        opponentGammonChances: 0,
                        opponentBackgammonChances: 0,
                        cubelessNoDoubleEquity: 0,
                        cubelessDoubleEquity: 0,
                        cubefulNoDoubleEquity: 0,
                        cubefulNoDoubleError: 0,
                        cubefulDoubleTakeEquity: 0,
                        cubefulDoubleTakeError: 0,
                        cubefulDoublePassEquity: 0,
                        cubefulDoublePassError: 0,
                        bestCubeAction: '',
                        wrongPassPercentage: 0,
                        wrongTakePercentage: 0
                    },
                    playedMove: currentPlayedMove,
                    playedCubeAction: currentPlayedCubeAction,
                    playedMoves: analysis?.playedMoves || [],
                    playedCubeActions: analysis?.playedCubeActions || [],
                    creationDate: analysis?.creationDate || '',
                    lastModifiedDate: analysis?.lastModifiedDate || ''
                })
            );

            commentTextStore.set('');
            selectedMoveStore.set(null);
            statusBarModeStore.set('MATCH');
            // Player names are in MatchInfoBar.svelte, not the status bar.
            lastVisitedMatchStore.set({
                matchID: match.id,
                currentIndex: startIndex,
                gameNumber: startMovePos.game_number
            });
            // Persist last visited position to database
            SaveLastVisitedPosition(match.id, startIndex).catch((e) => {
                logger.error('Error persisting last visited position:', e);
            });
            closeTournamentPanel();
        } catch (error) {
            logger.error('Error opening match:', error);
            statusBarTextStore.set(tMsg('tournament.errorOpening'));
        }
    }

    function closeTournamentPanel() {
        closePanel(PANEL.TOURNAMENT);
    }

    /** @param {KeyboardEvent} event */
    function handleKeyDown(event) {
        if (!visible) return;
        // Already handled: a dialog delegated on the app root runs first and claims its keys this way.
        if (event.defaultPrevented) return;

        // The open match sheet owns its video keys ([ ] and v), read before panelKeyGuard
        // as in the Matches panel (AltGr arrives as Ctrl+Alt on Windows).
        if (sheetMatchId != null && sheet?.handleSheetKey(event)) return;

        // Let Ctrl/Meta combos, Space, '?' and typing in an editable field pass
        // through to the global handler — see keyboardService.panelKeyGuard.
        if (panelKeyGuard(event)) return;

        // Sous la page Direction, ces touches vont à la file (services/directionKeys.js) :
        // ni stopPropagation ni navigation ici.
        if (directionOwnsKey(event)) return;
        // `/` opens the Direction's quick search, handled by the global dispatcher.
        if (directionSearchKey(event)) return;
        // F11 toggles the Direction's full screen, also handled by the global dispatcher.
        if (directionFullscreenKey(event)) return;

        // Only the keys this panel owns are claimed (shortcutMap.js, tournamentPanel).
        if (event.key === 'Escape') {
            event.stopPropagation();
            event.preventDefault();
            if (tournamentEdit.editingId !== null) {
                tournamentEdit.cancel();
            } else if (addMatchSearch) {
                addMatchSearch = '';
            } else if (multi.size > 0) {
                multi = new Set();
            } else if (sheetMatchId != null) {
                sheetMatchId = null;
            } else if (selectedTournament) {
                selectedTournamentStore.set(null);
                forgetSelection('tournament');
                tournamentMatchesStore.set([]);
            } else {
                closeTournamentPanel();
            }
            return;
        }

        // j/k walk the tournament list, also from the detail view (where the
        // list table is not mounted, hence the module-level helper).
        const delta = navigationDelta(event);
        if (delta !== 0) {
            event.stopPropagation();
            if (sortedTournaments.length === 0) return;
            event.preventDefault();
            const next = stepSelection(sortedTournaments, (t) => t.id, selectedTournament?.id, delta);
            if (next) {
                highlightedId = next.id; // the list's highlight follows, for when the detail is left
                selectTournament(next);
                listTable?.scrollToRow(next);
            }
        }
    }

    /** @type {(() => void) | null} */
    let unregisterKeys = null;

    // Deferred focus, its timer cleared on re-run and teardown, or it fires into a
    // torn-down document (vitest fails on it) or focuses a closed panel.
    $effect(() => {
        if (!visible) return;
        // Deferred, so the user may be typing by then: never take their field (utils/panelFocus.js).
        // Nor from the Direction page, which takes the keyboard when it opens
        // (services/directionKeys.js): read when the timer fires, not when it is armed.
        const timer = setTimeout(() => {
            if (!directionPageShown()) focusPanelUnlessTyping(document.getElementById('tournamentPanel'));
        }, 100);
        return () => clearTimeout(timer);
    });
    onMount(() => {
        unregisterKeys = registerKeys('tournamentPanel', handleKeyDown);
        refreshDirectionSummaries();
    });

    // The badges come with the match statistics: while they fill, the list comes without them,
    // and it is read again once the fill ends.
    let statsFilling = $derived($maintenanceStore?.kind === STATS_MATCHES);
    $effect(
        onChange(
            () => $maintenanceEndedStore,
            () =>
                untrack(() => {
                    if ($openPanels.has(PANEL.TOURNAMENT) && $databaseLoadedStore) loadTournaments();
                }),
            untrack(() => $maintenanceEndedStore)
        )
    );

    // Another library brought forward: its tournaments and Directions, not the previous one's.
    const libraryAtMount = untrack(() => $libraryChangedStore);
    $effect(() => {
        if ($libraryChangedStore === libraryAtMount) return;
        untrack(() => {
            refreshDirectionSummaries();
            if ($openPanels.has(PANEL.TOURNAMENT) && $databaseLoadedStore) loadTournaments();
        });
    });

    // A write to the library (a copy, an import, a restore) may have added or changed one.
    const mutationAtMount = untrack(() => $dbMutationCounterStore);
    $effect(() => {
        if ($dbMutationCounterStore === mutationAtMount) return;
        untrack(() => {
            if ($openPanels.has(PANEL.TOURNAMENT) && $databaseLoadedStore) loadTournaments();
        });
    });

    onDestroy(() => {
        unregisterKeys?.();
    });
</script>

<section class="tournament-panel" id="tournamentPanel" tabindex="-1" aria-label={$t('tournament.title')}>
    <div class="panel-content">
        {#if !selectedTournament}
            <!-- Tournaments list -->
            <div class="tournament-list-pane">
                <PanelHeader
                    title={$t('tournament.title')}
                    count={tournaments.length === 0 ? null : narrowed ? $t('tournament.countOfTotal', { shown: filteredTournaments.length, total: tournaments.length }) : String(tournaments.length)}
                >
                    <input
                        class="tournament-filter"
                        type="search"
                        data-testid="tournament-filter"
                        bind:value={filterText}
                        onkeydown={(e) => {
                            if (e.key === 'Escape' && filterText) {
                                e.stopPropagation();
                                filterText = '';
                            }
                        }}
                        placeholder={$t('tournament.filterPlaceholder')}
                        aria-label={$t('tournament.filterAria')}
                    />
                    {#if $tournamentIDsFilterStore}
                        <button type="button" class="ids-chip" data-testid="tournament-ids-filter" onclick={() => tournamentIDsFilterStore.set(null)} title={$t('tournament.idsFilterClear')}>
                            {$t('tournament.idsFilter', { n: $tournamentIDsFilterStore.length })} ×
                        </button>
                    {/if}
                    {#snippet actions()}
                        <NewButton label={$t('tournament.newButton')} onclick={() => (creating = true)} />
                    {/snippet}
                </PanelHeader>
                <PanelTable
                    bind:this={listTable}
                    rows={sortedTournaments}
                    columns={tournamentColumns}
                    bind:sort
                    bind:thenBy
                    multiSort
                    selectedKey={highlightedId}
                    onSelect={(tournament) => (highlightedId = tournament.id)}
                    sortOptions={{ tristate: true }}
                    rowClass={(tournament) => (tournamentEdit.isEditing(tournament.id) ? 'editing-row' : '')}
                    rowAttrs={(tournament) =>
                        libraryDragAttrs(() => (tournamentEdit.isEditing(tournament.id) ? null : { group: $activeGroupId, kind: 'tournament', id: tournament.id, label: tournament.name }))}
                    onActivate={(tournament) => {
                        if (!tournamentEdit.isEditing(tournament.id)) selectTournament(tournament);
                    }}
                    rowMenu={(tournament) =>
                        tournamentEdit.isEditing(tournament.id)
                            ? []
                            : menuFor(
                                  'tournament',
                                  {
                                      otherBases: otherBases(),
                                      do: {
                                          ...sendContext('tournament', tournament.id, tournament.name).do,
                                          open: () => selectTournament(tournament),
                                          analyze: () => offerTournament(tournament),
                                          print: () => printTournament(tournament),
                                          edit: () => startEdit(tournament, undefined),
                                          delete: () => deleteTournamentEntry(tournament, undefined)
                                      }
                                  },
                                  $t
                              )}
                    emptyText={narrowed ? $t('tournament.noTournamentsFiltered') : $t('tournament.noTournaments')}
                    emptyActions
                    emptyClear={narrowed
                        ? {
                              label: $t('emptyState.clearFilter'),
                              onClick: () => {
                                  filterText = '';
                                  tournamentIDsFilterStore.set(null);
                              }
                          }
                        : null}
                >
                    {#snippet cells(tournament, /** @type {number} */ index)}
                        {#if tournamentEdit.isEditing(tournament.id)}
                            <td class="index-cell narrow-col no-select">{index + 1}</td>
                            <td class="narrow-col">
                                <input class="edit-input" type="date" bind:value={tournamentEdit.draft.date} onkeydown={tournamentEdit.onKeyDown} />{#if !draftDate() && tournament.effectiveDate}<span
                                        class="derived-date"
                                        data-testid="derived-date"
                                    >
                                        {tournament.effectiveDate}
                                    </span>{/if}
                            </td>
                            <td><input class="edit-input" type="text" bind:value={tournamentEdit.draft.name} onkeydown={tournamentEdit.onKeyDown} use:autofocus /></td>
                            <td class="narrow-col"></td>
                            <td><input class="edit-input" type="text" bind:value={tournamentEdit.draft.location} placeholder={$t('tournament.location')} onkeydown={tournamentEdit.onKeyDown} /></td>
                            <td><input class="edit-input" type="text" bind:value={tournamentEdit.draft.origin} placeholder={$t('tournament.origin')} onkeydown={tournamentEdit.onKeyDown} /></td>
                            <td class="narrow-col no-select"></td>
                            <td class="narrow-col no-select"></td>
                            <td class="actions-col no-select">
                                <span class="item-actions editing-actions">
                                    <button class="icon-btn" onclick={() => tournamentEdit.save()} title={$t('common.save')}>✓</button>
                                    <button class="icon-btn" onclick={() => tournamentEdit.cancel()} title={$t('common.cancel')}>✕</button>
                                </span>
                            </td>
                        {:else}
                            <td class="index-cell narrow-col no-select">{index + 1}</td>
                            <td class="narrow-col no-select" class:derived-date={!tournament.date && tournament.effectiveDate}>{tournament.date || tournament.effectiveDate || ''}</td>
                            <td class="no-select">{tournament.name}</td>
                            <td class="narrow-col no-select count-cell">{tournament.matchCount || 0}</td>
                            <td class="no-select">{tournament.location || ''}</td>
                            <td class="no-select" data-testid="tournament-origin">{tournament.origin || ''}</td>
                            <td class="narrow-col no-select stat-col" title={tournament.pr > 0 && tournament.ref_player ? $t('tournament.prReferencePlayer', { player: tournament.ref_player }) : ''}>
                                {tournament.pr > 0 ? tournament.pr.toFixed(2) : statsFilling ? '…' : '—'}
                            </td>
                            <td class="narrow-col no-select stat-col">{tournament.mwc_loss > 0 ? (tournament.mwc_loss * 100).toFixed(2) + '%' : statsFilling ? '…' : '—'}</td>
                            <td class="narrow-col no-select stat-col" title={mwc7Tooltip(tournament.mwc7, $t)}>{fmtMwc7(tournament.mwc7)}</td>
                            <td class="actions-col no-select">
                                <span class="item-actions">
                                    <button
                                        class="icon-btn"
                                        onclick={(e) => {
                                            e.stopPropagation();
                                            ((e) => startEdit(tournament, e))(e);
                                        }}
                                        title={$t('common.edit')}
                                    >
                                        ✎
                                    </button>
                                    <button
                                        class="icon-btn delete"
                                        onclick={(e) => {
                                            e.stopPropagation();
                                            ((e) => deleteTournamentEntry(tournament, e))(e);
                                        }}
                                        title={$t('common.delete')}
                                    >
                                        ×
                                    </button>
                                </span>
                            </td>
                        {/if}
                    {/snippet}
                </PanelTable>
                <!-- Always laid out: showing it on the first click must not move the row under the second one. -->
                <p class="open-hint" class:concealed={highlightedId === null || creating} aria-hidden={highlightedId === null || creating} data-testid="tournament-open-hint">
                    {$t('tournament.openHint')}
                </p>
                {#if creating}
                    <div class="add-area">
                        <input
                            class="add-input name"
                            use:focusOnMount
                            type="text"
                            bind:value={newTournamentName}
                            placeholder={$t('tournament.newTournamentPlaceholder')}
                            onkeydown={(e) => {
                                if (e.key === 'Enter') {
                                    e.stopPropagation();
                                    createTournament();
                                }
                                if (e.key === 'Escape') {
                                    e.stopPropagation();
                                    cancelCreation();
                                }
                            }}
                        />
                        <input
                            class="add-input date"
                            type="date"
                            bind:value={newTournamentDate}
                            onkeydown={(e) => {
                                if (e.key === 'Escape') {
                                    e.stopPropagation();
                                    cancelCreation();
                                }
                            }}
                        />
                        <input
                            class="add-input loc"
                            type="text"
                            bind:value={newTournamentLocation}
                            placeholder={$t('tournament.location')}
                            onkeydown={(e) => {
                                if (e.key === 'Enter') {
                                    e.stopPropagation();
                                    createTournament();
                                }
                                if (e.key === 'Escape') {
                                    e.stopPropagation();
                                    cancelCreation();
                                }
                            }}
                        />
                        <button class="add-cancel" type="button" onclick={cancelCreation}>{$t('common.cancel')}</button>
                    </div>
                {/if}
            </div>
        {:else}
            <!-- Matches for selected tournament -->
            <div class="tournament-list-pane">
                <!-- Notes and the director sit before the review, the one primary action, at the
                     strip's right end (ADR-0085, G3). -->
                <PanelHeader title={selectedTournament.name} onBack={leaveTournament} backHint={$t('tournament.backToTournaments')}>
                    {#if selectedTournament.date || selectedTournament.effectiveDate || selectedTournament.location}
                        <span class="header-meta">
                            {#if selectedTournament.date}{selectedTournament.date}{:else if selectedTournament.effectiveDate}<span class="derived-date">{selectedTournament.effectiveDate}</span>{/if}
                            {#if (selectedTournament.date || selectedTournament.effectiveDate) && selectedTournament.location}
                                ·
                            {/if}
                            {#if selectedTournament.location}{selectedTournament.location}{/if}
                        </span>
                    {/if}
                    {#if tournamentMatches.length > 0}
                        <span class="header-meta">{tournamentMatches.length === 1 ? $t('tournament.matchCountOne') : $t('tournament.matchCountMany', { n: tournamentMatches.length })}</span>
                    {/if}
                    {#if tournamentPositionIds.length > 0}
                        <span data-testid="tournament-positions">
                            <CountLink
                                label={$t('statusBar.countPositions', { n: tournamentPositionIds.length })}
                                title={$t('stats.openPositions')}
                                onclick={() => loadPositionsFromSelection(tournamentPositionIds)}
                            />
                        </span>
                    {/if}
                    <button
                        class="icon-btn edit-header-btn"
                        onclick={(e) => {
                            e.stopPropagation();
                            // Back to the list first: the editable row only renders there.
                            const t = selectedTournament;
                            leaveTournament();
                            startEdit(t, e);
                        }}
                        title={$t('common.edit')}
                    >
                        ✎
                    </button>
                    {#if selectedDirection}
                        <span class="direction-badge" title={$t('direction.title')}>
                            {$t('direction.directed')} &middot;
                            {$t(`direction.state.${selectedDirection.state}`)}
                        </span>
                    {/if}
                    {#snippet actions()}
                        {#if tournamentCommentEdit.isEditing(selectedTournament.id)}
                            <input
                                class="tournament-comment-inline"
                                type="text"
                                bind:value={tournamentCommentEdit.draft}
                                onkeydown={tournamentCommentEdit.onKeyDown}
                                onblur={tournamentCommentEdit.onBlur}
                                placeholder={$t('tournament.notesPlaceholder')}
                                use:autofocus
                            />
                        {:else}
                            <button
                                type="button"
                                class="tournament-comment-text"
                                class:has-comment={selectedTournament.comment}
                                onclick={(e) => {
                                    e.stopPropagation();
                                    tournamentCommentEdit.start(selectedTournament.id, selectedTournament.comment || '');
                                }}
                                title={selectedTournament.comment || $t('tournament.clickToAddNotes')}
                            >
                                {selectedTournament.comment || $t('tournament.notesPlaceholder')}
                            </button>
                        {/if}
                        <button
                            class="direction-btn"
                            data-testid="tournament-stats"
                            onclick={(e) => {
                                e.stopPropagation();
                                openStatsFor({ tournamentIDs: [selectedTournament.id] });
                            }}
                            title={$t('stats.openTournamentStats')}
                        >
                            {$t('stats.openStatsButton')}
                        </button>
                        {#if selectedDirection}
                            <button
                                class="direction-btn"
                                data-testid="tournament-direction-toggle"
                                onclick={(e) => {
                                    e.stopPropagation();
                                    toggleDirection(selectedTournament);
                                }}
                            >
                                {$openDirectionIdStore === selectedTournament.id ? $t('direction.close') : $t('direction.open')}
                            </button>
                        {:else}
                            <button
                                class="direction-btn"
                                data-testid="tournament-direct"
                                onclick={(e) => {
                                    e.stopPropagation();
                                    startDirecting(selectedTournament);
                                }}
                                title={$t('direction.named.suisse_tableauHint')}
                            >
                                {$t('direction.direct')}
                            </button>
                        {/if}
                        {#if multi.size > 1}
                            <button class="direction-btn" data-testid="tournament-selection-chip" onclick={() => (multi = new Set())}>{$t('matchSheet.selection', { n: multi.size })} ×</button>
                        {/if}
                        <button
                            class="direction-btn"
                            data-testid="tournament-analyze"
                            disabled={tournamentMatches.length === 0}
                            onclick={(e) => {
                                e.stopPropagation();
                                offerTournament(selectedTournament);
                            }}
                        >
                            {$t('analyze.menu')}
                        </button>
                        <button
                            class="direction-btn"
                            data-testid="tournament-print"
                            disabled={tournamentMatches.length === 0}
                            onclick={(e) => {
                                e.stopPropagation();
                                printMatchIds = tournamentMatches.map((m) => m.id);
                            }}
                        >
                            {$t('tournament.print')}
                        </button>
                        <button
                            class="review-btn"
                            class:active={reviewOpen}
                            data-testid="tournament-review-toggle"
                            aria-pressed={reviewOpen}
                            onclick={(e) => {
                                e.stopPropagation();
                                reviewOpen = !reviewOpen;
                            }}
                            title={$t('tournamentReview.toggleHint')}
                        >
                            {$t('tournamentReview.toggle')}
                        </button>
                    {/snippet}
                </PanelHeader>
                {#if reviewOpen}
                    <TournamentReview tournamentId={selectedTournament.id} players={tournamentPlayers} />
                {/if}
                <PanelTable
                    rows={tournamentMatches}
                    columns={matchColumns}
                    selectedKey={sheetMatchId}
                    selectedKeys={multi}
                    onSelect={(/** @type {any} */ match, /** @type {number} */ _i, /** @type {Event | undefined} */ ev) => {
                        const sel = modifierSelect(tournamentMatches, (/** @type {any} */ m) => m.id, multi, multiAnchor, match, /** @type {any} */ (ev) ?? {}, sheetMatchId);
                        if (sel) {
                            multi = sel.keys;
                            multiAnchor = sel.anchor;
                            return;
                        }
                        multi = new Set();
                        sheetMatchId = sheetMatchId === match.id ? null : match.id;
                    }}
                    onActivate={openMatch}
                    rowMenu={(/** @type {any} */ match) =>
                        menuFor(
                            'match',
                            {
                                ...sendTournamentMatch(match),
                                do: {
                                    ...sendTournamentMatch(match).do,
                                    analyze: () =>
                                        offerMatches(
                                            idsFor(tournamentMatches, (/** @type {any} */ m) => m.id, multi, match.id),
                                            tournamentMatchLabel(match)
                                        ),
                                    print: () => (printMatchIds = idsFor(tournamentMatches, (/** @type {any} */ m) => m.id, multi, match.id)),
                                    archive: () => (archiveMatchIds = idsFor(tournamentMatches, (/** @type {any} */ m) => m.id, multi, match.id))
                                }
                            },
                            $t
                        )}
                    onReorder={matchOrder.reorder}
                    emptyText={$t('tournament.noMatches')}
                >
                    {#snippet cells(match, index)}
                        <td class="index-cell narrow-col no-select">{index + 1}</td>
                        <td class="no-select">{match.player1_name}</td>
                        <td class="no-select">{match.player2_name}</td>
                        <td class="narrow-col no-select">{match.match_length}</td>
                        <td class="narrow-col no-select stat-col">{match.pr > 0 ? match.pr.toFixed(2) : '—'}</td>
                        <td class="narrow-col no-select stat-col">{match.mwc_loss > 0 ? (match.mwc_loss * 100).toFixed(2) + '%' : '—'}</td>
                        <td class="narrow-col no-select stat-col" title={mwc7Tooltip(match.mwc7, $t)}>{fmtMwc7(match.mwc7)}</td>
                        <td class="comment-col no-select">
                            {#if matchCommentEdit.isEditing(match.id)}
                                <input class="edit-input" type="text" bind:value={matchCommentEdit.draft} onkeydown={matchCommentEdit.onKeyDown} onblur={matchCommentEdit.onBlur} use:autofocus />
                            {:else}
                                <button
                                    type="button"
                                    class="comment-text"
                                    class:has-comment={match.comment}
                                    onclick={(e) => {
                                        e.stopPropagation();
                                        matchCommentEdit.start(match.id, match.comment || '');
                                    }}
                                    title={match.comment || $t('tournament.clickToAddComment')}
                                >
                                    {match.comment || ''}
                                </button>
                            {/if}
                        </td>
                        <td class="actions-col no-select">
                            <span class="item-actions">
                                <button
                                    class="icon-btn"
                                    onclick={(e) => {
                                        e.stopPropagation();
                                        matchOrder.moveUp(index);
                                    }}
                                    disabled={index === 0}
                                    title={$t('tournament.moveUp')}
                                >
                                    ▲
                                </button>
                                <button
                                    class="icon-btn"
                                    onclick={(e) => {
                                        e.stopPropagation();
                                        matchOrder.moveDown(index);
                                    }}
                                    disabled={index === tournamentMatches.length - 1}
                                    title={$t('tournament.moveDown')}
                                >
                                    ▼
                                </button>
                                <button
                                    class="icon-btn"
                                    onclick={(e) => {
                                        e.stopPropagation();
                                        (() => swapMatchPlayersInTournament(match))();
                                    }}
                                    title={$t('tournament.swap')}
                                >
                                    ⇄
                                </button>
                                <button
                                    class="icon-btn delete"
                                    onclick={(e) => {
                                        e.stopPropagation();
                                        (() => removeMatch(match.id))();
                                    }}
                                    title={$t('tournament.remove')}
                                >
                                    ×
                                </button>
                            </span>
                        </td>
                    {/snippet}
                </PanelTable>
                {#if sheetMatchId != null && tournamentMatches.some((m) => m.id === sheetMatchId)}
                    <div class="match-sheet" data-testid="tournament-match-sheet">
                        {#key sheetVersion}
                            <MatchSheet bind:this={sheet} matchId={sheetMatchId} onDeleted={onSheetDeleted} />
                        {/key}
                    </div>
                {/if}
                <div class="add-area">
                    <div class="add-match-wrap">
                        <EntityAutocomplete
                            bind:value={addMatchSearch}
                            items={availableMatches}
                            key={(/** @type {Match} */ m) => m.id}
                            label={(/** @type {Match} */ m) => `${m.player1_name} ${$t('tournament.vs')} ${m.player2_name}`}
                            filter={matchMatchesQuery}
                            variant="field"
                            placement="above"
                            maxHeight={90}
                            fillOnSelect={false}
                            placeholder={$t('tournament.addMatchPlaceholder')}
                            onFocus={loadAllMatches}
                            onSelect={(/** @type {Match} */ m) => addMatchToTournament(m.id)}
                            onCancel={() => (addMatchSearch = '')}
                        >
                            {#snippet item(/** @type {Match} */ match)}
                                {match.player1_name}
                                {$t('tournament.vs')}
                                {match.player2_name} <span class="match-pts">{match.match_length}pt</span>
                            {/snippet}
                        </EntityAutocomplete>
                    </div>
                </div>
            </div>
        {/if}
    </div>
</section>

<MatchPrintModal open={printMatchIds !== null} matchIds={printMatchIds ?? []} onclose={() => (printMatchIds = null)} />
<PaperArchiveModal open={archiveMatchIds !== null} matchIds={archiveMatchIds ?? []} onclose={() => (archiveMatchIds = null)} />

<style>
    /* La Direction d'un tournoi, dans l'en-tête du tournoi sélectionné : un badge d'état quand
       il est dirigé, et un seul bouton — ouvrir/fermer, ou commencer à diriger. */
    .direction-badge {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        white-space: nowrap;
    }

    .direction-btn,
    .review-btn {
        font-size: var(--font-size-small);
        padding: var(--space-1) var(--space-2);
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
        background: var(--color-surface);
        color: var(--color-text);
        cursor: pointer;
        white-space: nowrap;
        min-height: 24px;
    }

    /* The review is what a player opens a tournament for: the strip's primary action, drawn
       full (ADR-0085, G3); pressed while it shows. */
    .review-btn {
        border-color: var(--color-primary);
        background: var(--color-primary);
        color: white;
    }
    .review-btn.active {
        box-shadow: inset 0 0 0 2px color-mix(in srgb, black 25%, var(--color-primary));
    }

    .tournament-panel {
        width: 100%;
        height: 100%;
        background: var(--color-surface);
        box-sizing: border-box;
        outline: none;
        overflow: hidden;
        user-select: none;
        -webkit-user-select: none;
    }
    .panel-content {
        font-size: var(--font-size-base);
        color: var(--color-text);
        height: 100%;
        display: flex;
        overflow: hidden;
    }

    .tournament-filter {
        flex: 0 1 280px;
        min-width: 0;
        padding: var(--space-1) var(--space-2);
        font-size: var(--font-size-small);
        background: var(--color-surface);
        color: var(--color-text);
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
    }

    .ids-chip {
        flex-shrink: 0;
        background: none;
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        cursor: pointer;
        padding: var(--space-1) var(--space-2);
    }

    .ids-chip:hover {
        border-color: var(--color-primary);
        color: var(--color-text);
    }

    .match-sheet {
        flex: 1 1 55%;
        min-height: 0;
        overflow: hidden;
        border-top: 1px solid var(--color-border);
    }

    .open-hint.concealed {
        visibility: hidden;
    }

    .open-hint {
        margin: 0;
        padding: 2px 8px;
        color: var(--color-text-muted);
        font-size: var(--font-size-small);
    }

    .tournament-list-pane {
        flex: 1;
        min-width: 0;
        height: 100%;
        overflow: hidden;
        display: flex;
        flex-direction: column;
    }

    .edit-input {
        width: 100%;
        padding: 1px 4px;
        border: 1px solid var(--color-primary);
        border-radius: 2px;
        font-size: var(--font-size-small);
        box-sizing: border-box;
        outline: none;
    }

    /* Detail strip (PanelHeader's) of a tournament's matches */
    /* A date read from the matches, not entered: greyed, the way a placeholder is. */
    .derived-date {
        color: var(--color-text-muted);
    }

    .header-meta {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        flex-shrink: 0;
    }
    .edit-header-btn {
        visibility: hidden;
        flex-shrink: 0;
    }
    :global(.panel-header:hover) .edit-header-btn {
        visibility: visible;
    }

    /* Inline tournament comment in header */
    .tournament-comment-inline {
        width: 200px;
        padding: 1px 4px;
        border: 1px solid var(--color-primary);
        border-radius: 2px;
        font-size: var(--font-size-small);
        box-sizing: border-box;
        outline: none;
    }
    /* Both click-to-edit comments are <button>s (Tab, Enter) drawn as the
       plain text they replaced. */
    .tournament-comment-text,
    .comment-text {
        padding: 0;
        border: none;
        background: none;
        text-align: left;
    }
    .tournament-comment-text {
        flex-shrink: 1;
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        cursor: pointer;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        max-width: 200px;
        font-style: italic;
    }
    .tournament-comment-text.has-comment {
        color: var(--color-text-muted);
    }
    .tournament-comment-text:hover {
        color: var(--color-primary);
    }

    /* Add area */
    .add-area {
        border-top: 1px solid var(--color-border);
        padding: 3px 8px 4px;
        flex-shrink: 0;
        background: var(--color-surface-alt);
        display: flex;
        gap: 4px;
        align-items: center;
    }
    .add-cancel {
        font-size: var(--font-size-small);
        padding: 2px 8px;
    }
    .add-input {
        padding: 2px 4px;
        border: 1px solid var(--color-border);
        border-radius: 2px;
        font-size: var(--font-size-small);
        outline: none;
        box-sizing: border-box;
    }
    .add-input:focus {
        border-color: var(--color-primary);
    }
    .add-input.name {
        flex: 1;
        min-width: 0;
    }
    .add-input.date {
        width: 110px;
        flex-shrink: 0;
    }
    .add-input.loc {
        width: 90px;
        flex-shrink: 0;
    }

    /* Add match dropdown */
    .add-match-wrap {
        position: relative;
        flex: 1;
    }
    .match-pts {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }

    /* Match comment column, header and cells alike (the header is PanelTable's) */
    .tournament-panel :global(.comment-col) {
        max-width: 140px;
        overflow: hidden;
    }
    .comment-text {
        display: block;
        width: 100%;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        cursor: pointer;
        min-height: 16px;
    }
    .comment-text.has-comment {
        color: var(--color-text-muted);
    }
    .comment-text:hover {
        color: var(--color-primary);
    }
</style>
