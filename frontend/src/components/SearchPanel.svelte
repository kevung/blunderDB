<script>
    import { logger } from '../utils/logger.js';
    import { get as getStore } from 'svelte/store';
    import MinMaxFilterRow from './MinMaxFilterRow.svelte';
    import MatchTournamentPickerModal from './MatchTournamentPickerModal.svelte';
    import Modal from './Modal.svelte';
    import { t, tMsg } from '../i18n';
    import { formatDateTime } from '../utils/format.js';
    import { onMount, onDestroy, tick, untrack } from 'svelte';
    import { statusBarTextStore, currentPositionIndexStore, activeTabStore } from '../stores/uiStore';
    import { positionStore, positionBeforeFilterLibraryStore, positionIndexBeforeFilterLibraryStore } from '../stores/positionStore';
    import { searchExcludePositionStore, searchStructureModeStore, searchOfferedCubeStore, emptySearchBoardPosition, boardHasCheckers } from '../stores/searchExcludePositionStore';
    import { searchHistoryStore, MAX_SEARCH_HISTORY } from '../stores/searchHistoryStore';
    import { buildFilterTokens, buildSearchCommand, parseFilterTokens, filterTokenHint, describeCommandTokens, replaySearchArgs } from '../services/searchFilterService.js';
    import { NUMERIC_FILTERS, NUMERIC_FILTER_BY_LABEL, createFilterState, clear as clearNumeric, toStore as numericToStore, fromStore as numericFromStore } from '../services/filterModel.js';
    import { filterLibraryStore } from '../stores/filterLibraryStore';
    import { loadFilterLibrary, pinnedFilters, setFilterPinned } from '../services/filterLibraryService.js';
    import { searchParamsStore, searchEmptyStore, attachSearchForm } from '../stores/searchParamsStore';
    import { databaseLoadedStore, libraryChangedStore } from '../stores/databaseStore';
    import { withDisplayedPositionIDs } from '../services/positionService.js';
    import AssistantPanel from './AssistantPanel.svelte';
    import PanelHeader from './panels/PanelHeader.svelte';
    import EmptyState from './panels/EmptyState.svelte';
    import { assistantSettingsStore, loadAssistantSettings } from '../services/assistantService.js';
    import { SaveSearchHistory, LoadSearchHistory, DeleteSearchHistoryEntry, DeleteFilter, LoadEditPosition, LoadExcludePosition } from '../../wailsjs/go/database/Database.js';
    import { registerKeys } from '../services/keyDispatch.js';
    import { readOfLibrary, isLibraryLeft } from '../stores/groupActivityStore.js';

    let { onLoadPositionsByFilters, onAddToFilterLibrary } = $props();

    // Sub-tab state
    let activeSubTab = $state('search'); // 'search', 'history', 'saved', 'assistant'

    // Filter state
    let filterEnabled = $state(/** @type {Record<string, boolean>} */ ({}));
    let searchInCurrentResults = $state(false);
    let openInNewTab = $state(false);

    let searchText = $state('');
    // Comment filter: 'contains' (t"…") or 'has'/'none' (co / xco), mutually
    // exclusive — combining them only yields redundant or contradictory queries.
    let commentMode = $state('contains');
    let movePattern = $state('');
    let matchIDsSelected = $state(/** @type {number[]} */ ([]));
    let tournamentIDsSelected = $state(/** @type {number[]} */ ([]));
    let showPickerModal = $state(false);
    let playerName = $state('');

    // Numeric filters, one reactive entry per key declared in services/filterModel.js.
    let numeric = $state(createFilterState());
    // Backend arguments `${key}Filter`, read from a parse result keyed by short name.
    const numericArgs = (/** @type {(short: string) => unknown} */ get) => Object.fromEntries(NUMERIC_FILTERS.map((f) => [`${f.key}Filter`, get(f.short)]));
    let diceRollOption = $state('both'); // 'both' | 'first'
    // Decision-type filter: decisionMode follows the board (checker/cube);
    // cubeSubType refines a cube decision (all / double / take-pass).
    let decisionMode = $state('checker'); // 'checker' | 'cube' — meaningful while the filter is enabled
    let cubeSubType = $state('all'); // 'all' | 'double' | 'takepass'
    let lastCheckerDice = $state([3, 1]); // remembers the roll when toggling Pions ⇄ Cube from the panel
    let creationDateOption = $state('min');
    let creationDateMin = $state('');
    let creationDateMax = $state('');
    let creationDateRangeMin = $state('');
    let creationDateRangeMax = $state('');

    // History state — mirrors of stores, always current
    let searchHistory = $derived($searchHistoryStore);
    let selectedSearch = $state(/** @type {{ command: string, position: string, excludePosition?: string, timestamp: number } | null} */ (null));
    let showSaveDialog = $state(false);
    let filterName = $state('');

    // Saved (filter library) state
    let savedFilters = $derived($filterLibraryStore || []);
    // The pinned ones, in library order: the n-th answers ALT-n.
    let pinned = $derived(pinnedFilters(savedFilters));
    /** @type {{ id: number, name: string, command: string } | null} */
    let selectedSavedFilter = $state(null);

    // `xD65` and `id5,10` are command-line only on purpose (list-shaped, see
    // doc/source/cmd_mode.rst); they still parse on history/library replay.
    let availableFilters = [
        'Include Cube',
        'Include Score',
        'Include Decision Type',
        'Include Dice Roll',
        'No Contact',
        'Mirror Position',
        'Pipcount Difference',
        'Player Absolute Pipcount',
        'Equity (millipoints)',
        'Move Error (millipoints, Player 1)',
        'Win Rate',
        'Gammon Rate',
        'Backgammon Rate',
        'Opponent Win Rate',
        'Opponent Gammon Rate',
        'Opponent Backgammon Rate',
        'Player Checker-Off',
        'Opponent Checker-Off',
        'Player Back Checker',
        'Opponent Back Checker',
        'Player Checker in the Zone',
        'Opponent Checker in the Zone',
        'Player Outfield Blot',
        'Opponent Outfield Blot',
        'Player Jan Blot',
        'Opponent Jan Blot',
        'Comment',
        'Best Move or Cube Decision',
        'Creation Date',
        'Match IDs',
        'Tournament IDs',
        'Player',
        'Individually Imported',
        'Flagged'
    ];

    // Filter names are English logic keys; these maps give only the i18n slug of the label.
    /** @type {Record<string, string>} */
    const filterKeySlug = {
        'Include Cube': 'includeCube',
        'Include Score': 'includeScore',
        'Include Decision Type': 'includeDecisionType',
        'Include Dice Roll': 'includeDiceRoll',
        'No Contact': 'noContact',
        'Mirror Position': 'mirrorPosition',
        'Individually Imported': 'individuallyImported',
        Flagged: 'flagged',
        'Pipcount Difference': 'pipcountDifference',
        'Player Absolute Pipcount': 'playerAbsolutePipcount',
        'Equity (millipoints)': 'equity',
        'Move Error (millipoints, Player 1)': 'moveError',
        'Win Rate': 'winRate',
        'Gammon Rate': 'gammonRate',
        'Backgammon Rate': 'backgammonRate',
        'Opponent Win Rate': 'opponentWinRate',
        'Opponent Gammon Rate': 'opponentGammonRate',
        'Opponent Backgammon Rate': 'opponentBackgammonRate',
        'Player Checker-Off': 'playerCheckerOff',
        'Opponent Checker-Off': 'opponentCheckerOff',
        'Player Back Checker': 'playerBackChecker',
        'Opponent Back Checker': 'opponentBackChecker',
        'Player Checker in the Zone': 'playerCheckerInZone',
        'Opponent Checker in the Zone': 'opponentCheckerInZone',
        'Player Outfield Blot': 'playerOutfieldBlot',
        'Opponent Outfield Blot': 'opponentOutfieldBlot',
        'Player Jan Blot': 'playerJanBlot',
        'Opponent Jan Blot': 'opponentJanBlot',
        Comment: 'comment',
        'Best Move or Cube Decision': 'bestMoveOrCubeDecision',
        'Creation Date': 'creationDate',
        'Matches & Tournaments': 'matchesTournaments',
        Player: 'player'
    };
    /** @type {Record<string, string>} */
    const groupKeySlug = {
        Display: 'display',
        Position: 'position',
        Pipcount: 'pipcount',
        'Equity / Error': 'equityError',
        'Player Rates': 'playerRates',
        'Opponent Rates': 'opponentRates',
        Checkers: 'checkers',
        Blots: 'blots',
        'Text / Pattern': 'textPattern',
        Other: 'other'
    };
    function filterLabel(/** @type {string | { name?: string } | null | undefined} */ filter) {
        const name = typeof filter === 'string' ? filter : (filter?.name ?? '');
        return filterKeySlug[name] ? $t('search.filters.' + filterKeySlug[name]) : name;
    }
    function groupLabel(/** @type {unknown} */ group) {
        const name = String(group ?? '');
        return groupKeySlug[name] ? $t('search.filterGroups.' + groupKeySlug[name]) : name;
    }

    let filterGroups = [
        { name: 'Display', filters: ['Include Cube', 'Include Score', 'Include Decision Type', 'Include Dice Roll'] },
        { name: 'Position', filters: ['No Contact', 'Mirror Position'] },
        { name: 'Pipcount', filters: ['Pipcount Difference', 'Player Absolute Pipcount'] },
        { name: 'Equity / Error', filters: ['Equity (millipoints)', 'Move Error (millipoints, Player 1)'] },
        { name: 'Player Rates', filters: ['Win Rate', 'Gammon Rate', 'Backgammon Rate'] },
        { name: 'Opponent Rates', filters: ['Opponent Win Rate', 'Opponent Gammon Rate', 'Opponent Backgammon Rate'] },
        { name: 'Checkers', filters: ['Player Checker-Off', 'Opponent Checker-Off', 'Player Back Checker', 'Opponent Back Checker', 'Player Checker in the Zone', 'Opponent Checker in the Zone'] },
        { name: 'Blots', filters: ['Player Outfield Blot', 'Opponent Outfield Blot', 'Player Jan Blot', 'Opponent Jan Blot'] },
        { name: 'Text / Pattern', filters: ['Comment', 'Best Move or Cube Decision'] },
        { name: 'Other', filters: ['Creation Date', 'Matches & Tournaments', 'Player', 'Individually Imported', 'Flagged'] }
    ];

    // 'include' (au moins) or 'exclude' (sauf, include board stashed). Declared
    // before restoreSearchState(), which assigns it.
    let structureMode = $state('include');
    let includeBoardStash = $state(null);
    // A pinned filter run with ALT-n while the panel is open goes back to the
    // included structure through the store (filterLibraryService.js): follow.
    $effect(() => {
        if ($searchStructureModeStore === 'include' && untrack(() => structureMode) === 'exclude') {
            structureMode = 'include';
            includeBoardStash = null;
        }
    });

    // All filters disabled, then the previous search restored. Set in one forEach:
    // a lone top-level assignment draws the compiler's "only captures the initial value".
    [...availableFilters, 'Matches & Tournaments'].forEach((f) => (filterEnabled[f] = false));
    restoreSearchState();

    // The sub-views sit in the header strip (ADR-0085, G8): the dock is too short for a rail.
    let subTabs = $derived([
        { id: 'search', label: $t('search.criteriaTab') },
        { id: 'history', label: $t('search.historyTab') },
        { id: 'saved', label: $t('search.savedTab') },
        ...($assistantSettingsStore.on ? [{ id: 'assistant', label: $t('assistant.tab') }] : [])
    ]);
    let headerCount = $derived(
        activeSubTab === 'history' && searchHistory.length > 0 ? String(searchHistory.length) : activeSubTab === 'saved' && savedFilters.length > 0 ? String(savedFilters.length) : null
    );
    let toCriteria = $derived({ label: $t('search.criteriaTab'), onClick: () => (activeSubTab = 'search') });
    let activeFilterCount = $derived(availableFilters.filter((f) => filterEnabled[f]).length + (filterEnabled['Matches & Tournaments'] ? 1 : 0));
    // Track the board only while on the search tab: leaving it swaps positionStore
    // to a DB position before onDestroy, which must not overwrite savedSearchPosition.
    let savedSearchPosition = $state(null);
    $effect(() => {
        // Include structure only (in exclude mode the board holds the "Sauf" pattern).
        if ($activeTabStore === 'search' && structureMode === 'include') {
            savedSearchPosition = JSON.parse(JSON.stringify($positionStore));
        }
    });

    // Board → panel: editing the board (placing dice → checker, clicking a player
    // rectangle → cube) drives the Pions/Cube choice. Only tracks the include board.
    $effect(() => {
        const dt = $positionStore?.decision_type === 1 ? 'cube' : 'checker';
        if ($activeTabStore === 'search' && structureMode === 'include') {
            untrack(() => {
                if (decisionMode !== dt) decisionMode = dt;
            });
        }
    });

    // A cube decision has no dice, so the Dice Roll filter is meaningless when the
    // decision-type filter constrains to a cube decision.
    $effect(() => {
        if (filterEnabled['Include Decision Type'] && decisionMode === 'cube') {
            untrack(() => {
                filterEnabled['Include Dice Roll'] = false;
            });
        }
    });

    // Panel → board: choosing Pions/Cube edits the include board (and remembers the
    // last real roll so toggling back to Pions restores it).
    function selectDecisionMode(/** @type {string} */ mode) {
        if (structureMode !== 'include') return;
        positionStore.update((p) => {
            if (mode === 'cube') {
                if (p.decision_type !== 1) {
                    if (Array.isArray(p.dice) && (p.dice[0] || p.dice[1])) {
                        lastCheckerDice = [p.dice[0], p.dice[1]];
                    }
                    p.decision_type = 1;
                    p.dice = [0, 0];
                }
            } else {
                p.decision_type = 0;
                if (!Array.isArray(p.dice) || (!p.dice[0] && !p.dice[1])) {
                    p.dice = [lastCheckerDice[0], lastCheckerDice[1]];
                }
            }
            return p;
        });
        decisionMode = mode;
        if (mode === 'cube' && cubeSubType === 'takepass') applyOfferedCube();
    }

    // Centered offered cube (owner -1, value ≥ 2), as take/pass positions are stored.
    function applyOfferedCube() {
        if (structureMode !== 'include') return;
        positionStore.update((p) => {
            p.decision_type = 1;
            p.dice = [0, 0];
            p.cube.owner = -1;
            if (!p.cube.value || p.cube.value < 1) p.cube.value = 1;
            return p;
        });
    }

    // Panel → cube sub-type. Take/pass needs the board cube rendered/edited as a
    // centered offered cube; double/all use the normal owner-based cube.
    function selectCubeSubType(/** @type {string} */ value) {
        cubeSubType = value;
        if (value === 'takepass') {
            applyOfferedCube();
        } else if (structureMode === 'include') {
            // Leaving take/pass: offered cube back to centred 1; an owned cube is kept.
            positionStore.update((p) => {
                if (p.cube.owner === -1 && p.cube.value >= 1) {
                    p.cube.value = 0;
                }
                return p;
            });
        }
    }

    // Drive the offered-cube flag the board reads: on only while building a
    // take/pass query on the include board of the search tab.
    $effect(() => {
        const offered = $activeTabStore === 'search' && structureMode === 'include' && !!filterEnabled['Include Decision Type'] && decisionMode === 'cube' && cubeSubType === 'takepass';
        untrack(() => searchOfferedCubeStore.set(offered));
    });

    // Back to 'include' editing, loading the entry's "Sauf" board (or an empty one).
    function restoreExcludeStructure(/** @type {string | undefined} */ excludePositionJSON) {
        structureMode = 'include';
        searchStructureModeStore.set('include');
        includeBoardStash = null;
        if (excludePositionJSON) {
            try {
                searchExcludePositionStore.set(JSON.parse(excludePositionJSON));
                return;
            } catch (_e) {
                /* fall through to empty */
            }
        }
        searchExcludePositionStore.set(emptySearchBoardPosition());
    }

    // switchStructureMode swaps which checker structure the main board edits.
    function switchStructureMode(/** @type {string} */ mode) {
        if (mode === structureMode) return;
        if (mode === 'exclude') {
            includeBoardStash = JSON.parse(JSON.stringify($positionStore));
            structureMode = 'exclude';
            searchStructureModeStore.set('exclude');
            positionStore.set(JSON.parse(JSON.stringify($searchExcludePositionStore)));
        } else {
            searchExcludePositionStore.set(JSON.parse(JSON.stringify($positionStore)));
            positionStore.set(includeBoardStash ? JSON.parse(JSON.stringify(includeBoardStash)) : emptySearchBoardPosition());
            includeBoardStash = null;
            structureMode = 'include';
            searchStructureModeStore.set('include');
        }
    }
    $effect(() => {
        void $libraryChangedStore;
        if ($activeTabStore === 'search' && $databaseLoadedStore) {
            loadHistory();
            loadSavedFilters();
        }
    });

    async function loadHistory() {
        try {
            const history = await readOfLibrary(() => LoadSearchHistory());
            searchHistoryStore.set(history || []);
        } catch (error) {
            if (isLibraryLeft(error)) return;
            logger.error('Error loading search history:', error);
        }
    }

    async function loadSavedFilters() {
        await loadFilterLibrary();
    }

    function isInFilterLibrary(/** @type {{ command: string, position: string, excludePosition?: string, timestamp: number }} */ search) {
        return savedFilters.some((f) => f.command === search.command);
    }

    function handleSearch() {
        // The backend reads the include structure from positionStore: restore it first.
        if (structureMode === 'exclude') switchStructureMode('include');
        const excludeActive = boardHasCheckers($searchExcludePositionStore);

        const activeFilters = availableFilters.filter((f) => filterEnabled[f] || (filterEnabled['Matches & Tournaments'] && (f === 'Match IDs' || f === 'Tournament IDs')));
        const transformedFilters = buildFilterTokens(activeFilters, {
            ...numericToStore(numeric),
            diceRollOption,
            searchText,
            commentMode,
            movePattern,
            creationDateOption,
            creationDateMin,
            creationDateMax,
            creationDateRangeMin,
            creationDateRangeMax,
            matchIDsSelected,
            tournamentIDsSelected,
            playerName
        });

        // Cube sub-type: `dd` (double/no-double) or `dr` (take/pass) on top of `d`.
        if (filterEnabled['Include Decision Type'] && decisionMode === 'cube' && cubeSubType !== 'all') {
            transformedFilters.push(cubeSubType === 'takepass' ? 'dr' : 'dd');
        }

        const parsed = parseFilterTokens(transformedFilters);

        const searchCommand = buildSearchCommand(excludeActive ? [...transformedFilters, 'x'] : transformedFilters);

        const excludePositionJSON = excludeActive ? JSON.stringify($searchExcludePositionStore) : '';
        const entry = { command: searchCommand, position: JSON.stringify($positionStore), excludePosition: excludePositionJSON, timestamp: Date.now() };
        searchHistoryStore.update((h) => [entry, ...h].slice(0, MAX_SEARCH_HISTORY));
        SaveSearchHistory(searchCommand, JSON.stringify($positionStore), excludePositionJSON).catch((err) => logger.error('Error saving search history:', err));

        // Search within the list on screen (same rule as `ss`). An empty list is
        // refused: '' would mean "no restriction" to the backend.
        // null is the whole library: searching within it is a plain search.
        const send = (/** @type {number[] | null} */ displayed) => {
            let restrictToPositionIDs = '';
            if (displayed !== null) {
                restrictToPositionIDs = displayed.join(',');
                if (!restrictToPositionIDs) {
                    statusBarTextStore.set(tMsg('commands.noResultsToSearchIn'));
                    return;
                }
            }

            onLoadPositionsByFilters({
                filters: activeFilters.length > 0 ? transformedFilters : [],
                includeCube: parsed.incCube,
                includeScore: parsed.incScore,
                ...numericArgs((/** @type {string} */ short) => /** @type {Record<string, unknown>} */ (parsed)[`${short}Filter`]),
                // Only 'contains' sends text; a stale disabled box must not add a content filter.
                searchText: commentMode === 'contains' && searchText ? `t"${searchText}"` : '',
                decisionTypeFilter: parsed.dtFilter,
                diceRollFilter: parsed.drFilter,
                movePatternFilter: movePattern ? `m"${movePattern}"` : '',
                dateFilter: parsed.cdFilter,
                noContactFilter: parsed.ncFilter,
                mirrorPositionFilter: parsed.mirFilter,
                individuallyImportedFilter: parsed.iiFilter,
                flaggedFilter: parsed.flFilter,
                searchCommand,
                matchIDsFilter: parsed.matchIDs,
                tournamentIDsFilter: parsed.tournamentIDs,
                restrictToPositionIDs,
                openInNewTab,
                diceRollMode: parsed.drMode,
                playerFilter: playerName ? `pl"${playerName}"` : ''
            });

            saveSearchState();
        };
        if (searchInCurrentResults) withDisplayedPositionIDs(send);
        else send(null);
    }

    function clearFilters() {
        searchEmptyStore.set(false);
        availableFilters.forEach((f) => (filterEnabled[f] = false));
        filterEnabled['Matches & Tournaments'] = false;
        filterEnabled = filterEnabled;
        clearNumeric(numeric);
        searchText = '';
        commentMode = 'contains';
        movePattern = '';
        diceRollOption = 'both';
        decisionMode = 'checker';
        cubeSubType = 'all';
        searchOfferedCubeStore.set(false);
        matchIDsSelected = [];
        tournamentIDsSelected = [];
        playerName = '';
        creationDateOption = 'min';
        creationDateMin = '';
        creationDateMax = '';
        creationDateRangeMin = '';
        creationDateRangeMax = '';
        searchInCurrentResults = false;
        // Reset the (hidden) exclude structure and return to include editing mode.
        structureMode = 'include';
        searchStructureModeStore.set('include');
        includeBoardStash = null;
        searchExcludePositionStore.set(emptySearchBoardPosition());
    }

    // History functions
    function selectSearch(/** @type {{ command: string, position: string, excludePosition?: string, timestamp: number }} */ search) {
        if (selectedSearch === search) {
            selectedSearch = null;
            if ($positionBeforeFilterLibraryStore) {
                positionStore.set($positionBeforeFilterLibraryStore);
            }
            if ($positionIndexBeforeFilterLibraryStore >= 0) {
                const savedIndex = $positionIndexBeforeFilterLibraryStore;
                currentPositionIndexStore.set(-1);
                currentPositionIndexStore.set(savedIndex);
            }
        } else {
            if (!selectedSearch && !$positionBeforeFilterLibraryStore) {
                positionBeforeFilterLibraryStore.set(JSON.parse(JSON.stringify($positionStore)));
                positionIndexBeforeFilterLibraryStore.set($currentPositionIndexStore);
            }
            selectedSearch = search;
            if (search.position) {
                positionStore.set(JSON.parse(search.position));
            }
            restoreExcludeStructure(search.excludePosition);
            currentPositionIndexStore.set(-1);
        }
    }

    function executeSearch(/** @type {{ command: string, position: string, excludePosition?: string, timestamp?: number }} */ search) {
        if (search.position) {
            positionStore.set(JSON.parse(search.position));
        }
        restoreExcludeStructure(search.excludePosition);
        const replay = replaySearchArgs(search.command);
        if (replay) {
            // Un `like` nu vise le plateau conservé par l'entrée ; sans lui on
            // refuse plutôt que de viser en silence le plateau à l'écran.
            if (replay.f.likeFilter && !replay.f.likeTargetId && !search.position) {
                statusBarTextStore.set(tMsg('similar.noPosition'));
                return;
            }
            onLoadPositionsByFilters(replay.args);
        }
    }

    function handleDoubleClick(/** @type {{ command: string, position: string, excludePosition?: string, timestamp: number }} */ search) {
        executeSearch(search);
    }

    function showAddToLibraryDialog(/** @type {{ command: string, position: string, excludePosition?: string, timestamp: number }} */ search) {
        selectedSearch = search;
        showSaveDialog = true;
        filterName = '';
    }

    function cancelSaveDialog() {
        showSaveDialog = false;
        filterName = '';
    }

    async function saveToFilterLibrary() {
        if (!filterName || !selectedSearch) {
            statusBarTextStore.set(tMsg('searchHistory.enterFilterName'));
            return;
        }
        if (onAddToFilterLibrary) {
            await onAddToFilterLibrary(filterName, selectedSearch.command, selectedSearch.position, selectedSearch.excludePosition);
            await loadSavedFilters();
            statusBarTextStore.set(tMsg('searchHistory.filterSaved'));
        }
        cancelSaveDialog();
    }

    async function deleteSearch(/** @type {{ command: string, position: string, excludePosition?: string, timestamp: number }} */ search, /** @type {Event} */ event) {
        event.stopPropagation();
        try {
            await DeleteSearchHistoryEntry(search.timestamp);
            await loadHistory();
            statusBarTextStore.set(tMsg('searchHistory.searchDeleted'));
        } catch (_error) {
            statusBarTextStore.set(tMsg('searchHistory.errorDeleting'));
        }
    }

    function formatTimestamp(/** @type {number | string} */ timestamp) {
        return formatDateTime(timestamp);
    }

    // --- Saved filter (bookmarked search) functions ---
    async function selectSavedFilter(/** @type {{ id: number, name: string, command: string }} */ filter) {
        if (selectedSavedFilter && selectedSavedFilter.id === filter.id) {
            selectedSavedFilter = null;
            if ($positionBeforeFilterLibraryStore) {
                positionStore.set($positionBeforeFilterLibraryStore);
            }
            if ($positionIndexBeforeFilterLibraryStore >= 0) {
                const savedIndex = $positionIndexBeforeFilterLibraryStore;
                currentPositionIndexStore.set(-1);
                currentPositionIndexStore.set(savedIndex);
            }
            return;
        }
        if (!selectedSavedFilter && !$positionBeforeFilterLibraryStore) {
            positionBeforeFilterLibraryStore.set(JSON.parse(JSON.stringify($positionStore)));
            positionIndexBeforeFilterLibraryStore.set($currentPositionIndexStore);
        }
        selectedSavedFilter = filter;
        const editPosition = await LoadEditPosition(filter.name);
        if (editPosition) {
            positionStore.set(JSON.parse(editPosition));
        }
        const excludePosition = await LoadExcludePosition(filter.name);
        restoreExcludeStructure(excludePosition);
        currentPositionIndexStore.set(-1);
    }

    async function executeSavedFilter(/** @type {{ id: number, name: string, command: string }} */ filter) {
        const editPosition = await LoadEditPosition(filter.name);
        if (editPosition) {
            positionStore.set(JSON.parse(editPosition));
        }
        const excludePosition = await LoadExcludePosition(filter.name);
        executeSearch({ command: filter.command, position: editPosition, excludePosition });
    }

    // Enter runs a focused saved filter; Space stays the global command-line key.
    /**
     * @param {KeyboardEvent} event
     * @param {{ id: number, name: string, command: string }} filter
     */
    function handleSavedItemKeyDown(event, filter) {
        if (event.target !== event.currentTarget) return; // the delete button owns its keys
        if (event.key !== 'Enter') return;
        event.preventDefault();
        event.stopPropagation();
        executeSavedFilter(filter);
    }

    async function deleteSavedFilter() {
        if (selectedSavedFilter) {
            await DeleteFilter(selectedSavedFilter.id);
            await loadSavedFilters();
            selectedSavedFilter = null;
        }
    }

    function handleKeyDown(/** @type {KeyboardEvent} */ event) {
        if ($activeTabStore !== 'search') return;
        // Already handled: a dialog delegated on the app root runs first and claims its keys this way.
        if (event.defaultPrevented) return;
        if (/** @type {HTMLElement} */ (event.target).matches('input, textarea, select')) {
            // Escape reaches the global dispatcher (keyDispatch.js), which blurs the
            // field. Tab is stopped here so it moves between this form's fields.
            if (event.key === 'Escape') return;
            event.stopPropagation();
            if (event.key === 'Enter') {
                handleSearch();
            }
            return;
        }
        // Allow all keys to propagate to the global handler for position navigation
    }

    function saveSearchState() {
        // Sync the exclude board from the live board when it is the one being edited.
        const excludePosition = structureMode === 'exclude' ? JSON.parse(JSON.stringify($positionStore)) : JSON.parse(JSON.stringify($searchExcludePositionStore));
        searchParamsStore.set({
            position: savedSearchPosition,
            excludePosition,
            structureMode,
            filterEnabled: { ...filterEnabled },
            searchInCurrentResults,
            searchText,
            commentMode,
            movePattern,
            matchIDsSelected,
            tournamentIDsSelected,
            playerName,
            ...numericToStore(numeric),
            diceRollOption,
            cubeSubType,
            creationDateOption,
            creationDateMin,
            creationDateMax,
            creationDateRangeMin,
            creationDateRangeMax
        });
    }

    // Restores both boards from the saved params; called after tick() so
    // enterEditMode()'s board clear has already run.
    function restoreSearchBoard() {
        const saved = $searchParamsStore;
        structureMode = 'include';
        searchStructureModeStore.set('include');
        includeBoardStash = null;
        if (!saved) {
            searchExcludePositionStore.set(emptySearchBoardPosition());
            return;
        }
        if (saved.position) {
            positionStore.set(JSON.parse(JSON.stringify(saved.position)));
        }
        searchExcludePositionStore.set(saved.excludePosition ? JSON.parse(JSON.stringify(saved.excludePosition)) : emptySearchBoardPosition());
    }

    // The criteria of another library replace these on a switch (libraryScope.js): none is blank.
    function restoreSearchState() {
        // Read from the store itself: a switch writes it and asks for it back in the same turn.
        const saved = getStore(searchParamsStore);
        if (!saved) {
            [...availableFilters, 'Matches & Tournaments'].forEach((f) => (filterEnabled[f] = false));
            clearNumeric(numeric);
            searchInCurrentResults = false;
            searchText = '';
            commentMode = 'contains';
            movePattern = '';
            matchIDsSelected = [];
            tournamentIDsSelected = [];
            playerName = '';
            diceRollOption = 'both';
            cubeSubType = 'all';
            creationDateOption = 'min';
            creationDateMin = '';
            creationDateMax = '';
            creationDateRangeMin = '';
            creationDateRangeMax = '';
            return;
        }
        filterEnabled = { ...saved.filterEnabled };
        searchInCurrentResults = saved.searchInCurrentResults;
        searchText = saved.searchText;
        commentMode = saved.commentMode ?? 'contains';
        movePattern = saved.movePattern;
        matchIDsSelected = Array.isArray(saved.matchIDsSelected) ? saved.matchIDsSelected : [];
        tournamentIDsSelected = Array.isArray(saved.tournamentIDsSelected) ? saved.tournamentIDsSelected : [];
        playerName = saved.playerName ?? '';
        numericFromStore(numeric, saved);
        if (saved.diceRollOption) diceRollOption = saved.diceRollOption;
        if (saved.cubeSubType) cubeSubType = saved.cubeSubType;
        creationDateOption = saved.creationDateOption;
        creationDateMin = saved.creationDateMin;
        creationDateMax = saved.creationDateMax;
        creationDateRangeMin = saved.creationDateRangeMin;
        creationDateRangeMax = saved.creationDateRangeMax;
    }

    /** @type {(() => void) | null} */
    let unregisterKeys = null;
    // Set while the form holds criteria just handed over by a library switch: the switch may
    // unmount the panel in the same turn, and its unmount must not write the form back over them.
    let handedOver = false;
    const detachForm = attachSearchForm({
        save: saveSearchState,
        restore: () => {
            handedOver = true;
            setTimeout(() => (handedOver = false), 0);
            restoreSearchState();
            if (structureMode === 'exclude') {
                structureMode = 'include';
                searchStructureModeStore.set('include');
            }
            includeBoardStash = null;
        }
    });

    onMount(async () => {
        loadAssistantSettings();
        unregisterKeys = registerKeys('search', handleKeyDown);
        await tick();
        restoreSearchBoard();
    });

    onDestroy(() => {
        detachForm();
        if (!handedOver) saveSearchState();
        // Don't leak the offered-cube flag into normal position editing.
        searchOfferedCubeStore.set(false);
        unregisterKeys?.();
    });
</script>

<div class="search-panel">
    <PanelHeader title={$t('tabbedPanel.search')} count={headerCount}>
        <div class="segmented" role="tablist" aria-label={$t('tabbedPanel.search')}>
            {#each subTabs as tab (tab.id)}
                <button type="button" role="tab" class="sub-tab-btn" class:active={activeSubTab === tab.id} aria-selected={activeSubTab === tab.id} onclick={() => (activeSubTab = tab.id)}>
                    {tab.label}
                </button>
            {/each}
        </div>
        {#if activeSubTab === 'search'}
            <div class="segmented structure-toggle" class:exclude-active={structureMode === 'exclude'}>
                <button type="button" class="structure-btn" class:active={structureMode === 'include'} onclick={() => switchStructureMode('include')} title={$t('search.atLeastTooltip')}>
                    {$t('search.atLeast')}
                </button>
                <button type="button" class="structure-btn exclude" class:active={structureMode === 'exclude'} onclick={() => switchStructureMode('exclude')} title={$t('search.exceptTooltip')}>
                    {$t('search.except')}
                </button>
            </div>
        {/if}
        {#snippet actions()}
            {#if activeSubTab === 'search'}
                <button type="button" class="btn-clear" data-testid="search-clear" onclick={clearFilters}>{$t('common.clear')}</button>
                <button type="button" class="btn-search" data-testid="search-run" onclick={handleSearch}>{$t('common.search')}</button>
            {/if}
        {/snippet}
    </PanelHeader>
    {#if pinned.length > 0}
        <div class="pinned-bar" role="toolbar" aria-label={$t('search.pinnedBar')} data-testid="pinned-bar">
            {#each pinned as pf, i (pf.id)}
                <button class="pinned-chip" onclick={() => executeSavedFilter(pf)} title={i < 9 ? $t('search.pinnedChipTitle', { command: pf.command, n: i + 1 }) : pf.command}>
                    {#if i < 9}<span class="pinned-rank">{i + 1}</span>{/if}{pf.name}
                </button>
            {/each}
        </div>
    {/if}
    <div class="sub-tab-content">
        <div class="sub-tab-body">
            {#if activeSubTab === 'search'}
                <div class="filter-section">
                    <div class="options-row" class:exclude-active={structureMode === 'exclude'}>
                        <label class="search-in-results" title={$t('search.inResults')}><input type="checkbox" bind:checked={searchInCurrentResults} /> {$t('search.inResultsShort')}</label>
                        <label class="search-in-results" title={$t('search.newTab')}><input type="checkbox" bind:checked={openInNewTab} /> {$t('search.newTabShort')}</label>
                        <span class="active-count">{$t('search.activeCount', { n: activeFilterCount })}</span>
                        {#if boardHasCheckers($searchExcludePositionStore) || structureMode === 'exclude'}
                            <span class="structure-hint">{structureMode === 'exclude' ? $t('search.editingExcluded') : $t('search.exclusionSet')}</span>
                        {/if}
                    </div>
                    {#if $searchEmptyStore}
                        <div class="no-results" role="status">
                            <strong title={$t('search.noResultsHint')}>{$t('search.noResultsTitle')}</strong>
                            <button class="btn-clear" onclick={clearFilters}>{$t('search.clearFilters')}</button>
                        </div>
                    {/if}
                    <div class="filter-groups">
                        {#each filterGroups as group (group.name)}
                            <div class="filter-group">
                                <div class="group-header">{groupLabel(group.name)}</div>
                                {#each group.filters as filter (filter)}
                                    <div class="filter-item" class:active={filterEnabled[filter]}>
                                        <label class="filter-checkbox">
                                            <input
                                                type="checkbox"
                                                bind:checked={filterEnabled[filter]}
                                                disabled={filter === 'Include Dice Roll' && filterEnabled['Include Decision Type'] && decisionMode === 'cube'}
                                            />
                                            <span
                                                class="filter-label"
                                                class:label-disabled={filter === 'Include Dice Roll' && filterEnabled['Include Decision Type'] && decisionMode === 'cube'}
                                                title={filterTokenHint(filter)}
                                            >
                                                {filterLabel(filter)}
                                            </span>
                                        </label>
                                        {#if filterEnabled[filter]}
                                            <div class="filter-params">
                                                {#if filter === 'Include Decision Type'}
                                                    <div class="decision-mode-controls">
                                                        <div class="decision-segment">
                                                            <button type="button" class="decision-btn" class:active={decisionMode === 'checker'} onclick={() => selectDecisionMode('checker')}>
                                                                {$t('search.decision.checker')}
                                                            </button>
                                                            <button type="button" class="decision-btn" class:active={decisionMode === 'cube'} onclick={() => selectDecisionMode('cube')}>
                                                                {$t('search.decision.cube')}
                                                            </button>
                                                        </div>
                                                        {#if decisionMode === 'cube'}
                                                            <div class="minmax-controls">
                                                                <label>
                                                                    <input type="radio" name="cubeSubType" value="all" checked={cubeSubType === 'all'} onchange={() => selectCubeSubType('all')} />
                                                                    {$t('search.decision.cubeAll')}
                                                                </label>
                                                                <label>
                                                                    <input
                                                                        type="radio"
                                                                        name="cubeSubType"
                                                                        value="double"
                                                                        checked={cubeSubType === 'double'}
                                                                        onchange={() => selectCubeSubType('double')}
                                                                    />
                                                                    {$t('search.decision.cubeDouble')}
                                                                </label>
                                                                <label>
                                                                    <input
                                                                        type="radio"
                                                                        name="cubeSubType"
                                                                        value="takepass"
                                                                        checked={cubeSubType === 'takepass'}
                                                                        onchange={() => selectCubeSubType('takepass')}
                                                                    />
                                                                    {$t('search.decision.cubeTakePass')}
                                                                </label>
                                                            </div>
                                                        {/if}
                                                    </div>
                                                {:else if filter === 'Include Dice Roll'}
                                                    <div class="minmax-controls">
                                                        <label><input type="radio" bind:group={diceRollOption} value="both" /> {$t('search.bothDice')}</label>
                                                        <label><input type="radio" bind:group={diceRollOption} value="first" /> {$t('search.firstDieOnly')}</label>
                                                    </div>
                                                {:else if NUMERIC_FILTER_BY_LABEL[filter]}
                                                    {@const nf = NUMERIC_FILTER_BY_LABEL[filter]}
                                                    <MinMaxFilterRow
                                                        bind:option={numeric[nf.key].option}
                                                        bind:minVal={numeric[nf.key].min}
                                                        bind:maxVal={numeric[nf.key].max}
                                                        bind:rangeMin={numeric[nf.key].rangeMin}
                                                        bind:rangeMax={numeric[nf.key].rangeMax}
                                                        min={nf.bounds.min}
                                                        max={nf.bounds.max}
                                                    />
                                                {:else if filter === 'Comment'}
                                                    <div class="minmax-controls">
                                                        <label>
                                                            <input type="radio" name="commentMode" value="contains" checked={commentMode === 'contains'} onchange={() => (commentMode = 'contains')} />
                                                            {$t('search.comment.contains')}
                                                        </label><label>
                                                            <input type="radio" name="commentMode" value="has" checked={commentMode === 'has'} onchange={() => (commentMode = 'has')} />
                                                            {$t('search.comment.has')}
                                                        </label><label>
                                                            <input type="radio" name="commentMode" value="none" checked={commentMode === 'none'} onchange={() => (commentMode = 'none')} />
                                                            {$t('search.comment.none')}
                                                        </label>
                                                    </div>
                                                    {#if commentMode === 'contains'}
                                                        <div class="text-control">
                                                            <input
                                                                type="text"
                                                                bind:value={searchText}
                                                                class="text-input"
                                                                placeholder={$t('search.searchTextHint')}
                                                                title={$t('search.searchTextHint')}
                                                            />
                                                        </div>
                                                    {/if}
                                                {:else if filter === 'Best Move or Cube Decision'}
                                                    <div class="text-control">
                                                        <input
                                                            type="text"
                                                            bind:value={movePattern}
                                                            class="text-input"
                                                            placeholder={$t('search.movePatternHint')}
                                                            title={$t('search.movePatternHint')}
                                                        />
                                                    </div>
                                                {:else if filter === 'Creation Date'}
                                                    <div class="minmax-controls">
                                                        <label>
                                                            <input type="radio" bind:group={creationDateOption} value="min" />
                                                            {$t('common.min')} <input type="date" bind:value={creationDateMin} class="date-input" disabled={creationDateOption !== 'min'} />
                                                        </label><label>
                                                            <input type="radio" bind:group={creationDateOption} value="max" />
                                                            {$t('common.max')} <input type="date" bind:value={creationDateMax} class="date-input" disabled={creationDateOption !== 'max'} />
                                                        </label><label>
                                                            <input type="radio" bind:group={creationDateOption} value="range" />
                                                            {$t('common.range')} <input type="date" bind:value={creationDateRangeMin} class="date-input" disabled={creationDateOption !== 'range'} />
                                                            <input type="date" bind:value={creationDateRangeMax} class="date-input" disabled={creationDateOption !== 'range'} />
                                                        </label>
                                                    </div>
                                                {:else if filter === 'Matches & Tournaments'}
                                                    <div class="text-control">
                                                        <span class="hint">
                                                            {$t('search.matchesTournamentsCount', { matches: matchIDsSelected.length, tournaments: tournamentIDsSelected.length })}
                                                        </span>
                                                        <button type="button" class="small-btn" onclick={() => (showPickerModal = true)}>{$t('search.openPicker')}</button>
                                                    </div>
                                                {:else if filter === 'Player'}
                                                    <div class="text-control">
                                                        <input type="text" bind:value={playerName} class="text-input" placeholder={$t('search.playerHint')} title={$t('search.playerHint')} />
                                                    </div>
                                                {/if}
                                            </div>
                                        {/if}
                                    </div>
                                {/each}
                            </div>
                        {/each}
                    </div>
                </div>
            {:else if activeSubTab === 'history'}
                <div class="history-section">
                    {#if searchHistory.length === 0}
                        <EmptyState text={$t('search.noHistory')} action={toCriteria} />
                    {:else}
                        <div class="history-table-container">
                            <table class="history-table">
                                <thead><tr><th>{$t('search.date')}</th><th>{$t('search.command')}</th><th>{$t('search.actions')}</th></tr></thead>
                                <tbody>
                                    {#each searchHistory as search (search.timestamp)}
                                        <tr class:selected={selectedSearch === search} onclick={() => selectSearch(search)} ondblclick={() => handleDoubleClick(search)}>
                                            <td class="date-cell">{formatTimestamp(search.timestamp)}</td>
                                            <!-- Chaque jeton devient une pastille lisible ;
                                             la commande exacte reste en infobulle, parce que
                                             c'est elle qu'on relance. -->
                                            <td class="command-cell" title={search.command}>
                                                {#each describeCommandTokens(search.command) as part (part.token)}
                                                    <span class="token-chip" title={part.token}>{part.label}</span>
                                                {/each}
                                            </td>
                                            <td class="actions-cell">
                                                <button
                                                    class="action-btn"
                                                    class:in-library={isInFilterLibrary(search)}
                                                    onclick={(e) => {
                                                        e.stopPropagation();
                                                        (() => showAddToLibraryDialog(search))();
                                                    }}
                                                    title={$t('search.saveToBookmarks')}
                                                >
                                                    <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" stroke-width="1.5" stroke="currentColor" width="14" height="14">
                                                        <path
                                                            stroke-linecap="round"
                                                            stroke-linejoin="round"
                                                            d="M17.593 3.322c1.1.128 1.907 1.077 1.907 2.185V21L12 17.25 4.5 21V5.507c0-1.108.806-2.057 1.907-2.185a48.507 48.507 0 0 1 11.186 0Z"
                                                        />
                                                    </svg>
                                                </button>
                                                <button
                                                    class="action-btn delete-btn"
                                                    onclick={(e) => {
                                                        e.stopPropagation();
                                                        ((e) => deleteSearch(search, e))(e);
                                                    }}
                                                    title={$t('common.delete')}
                                                >
                                                    <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" stroke-width="1.5" stroke="currentColor" width="14" height="14">
                                                        <path
                                                            stroke-linecap="round"
                                                            stroke-linejoin="round"
                                                            d="m14.74 9-.346 9m-4.788 0L9.26 9m9.968-3.21c.342.052.682.107 1.022.166m-1.022-.165L18.16 19.673a2.25 2.25 0 0 1-2.244 2.077H8.084a2.25 2.25 0 0 1-2.244-2.077L4.772 5.79m14.456 0a48.108 48.108 0 0 0-3.478-.397m-12 .562c.34-.059.68-.114 1.022-.165m0 0a48.11 48.11 0 0 1 3.478-.397m7.5 0v-.916c0-1.18-.91-2.164-2.09-2.201a51.964 51.964 0 0 0-3.32 0c-1.18.037-2.09 1.022-2.09 2.201v.916m7.5 0a48.667 48.667 0 0 0-7.5 0"
                                                        />
                                                    </svg>
                                                </button>
                                            </td>
                                        </tr>
                                    {/each}
                                </tbody>
                            </table>
                        </div>
                    {/if}
                </div>
            {:else if activeSubTab === 'assistant'}
                <AssistantPanel />
            {:else if activeSubTab === 'saved'}
                <div class="saved-section">
                    {#if savedFilters.length === 0}
                        <EmptyState text={$t('search.noSaved')} action={toCriteria} />
                    {:else}
                        <div class="saved-list" role="listbox" aria-label={$t('search.savedTab')}>
                            {#each savedFilters as sf (sf.id)}
                                <div
                                    class="saved-item"
                                    class:selected={selectedSavedFilter && selectedSavedFilter.id === sf.id}
                                    role="option"
                                    aria-selected={!!(selectedSavedFilter && selectedSavedFilter.id === sf.id)}
                                    tabindex="0"
                                    onclick={() => selectSavedFilter(sf)}
                                    ondblclick={() => executeSavedFilter(sf)}
                                    onkeydown={(e) => handleSavedItemKeyDown(e, sf)}
                                >
                                    <span class="saved-name">{sf.name}</span>
                                    <span class="saved-cmd">{sf.command}</span>
                                    <button
                                        class="action-btn pin-btn"
                                        class:pinned={sf.pinned}
                                        aria-pressed={!!sf.pinned}
                                        onclick={(e) => {
                                            e.stopPropagation();
                                            setFilterPinned(sf, !sf.pinned);
                                        }}
                                        title={sf.pinned ? $t('search.unpin') : $t('search.pin')}
                                        aria-label={sf.pinned ? $t('search.unpin') : $t('search.pin')}
                                    >
                                        <svg
                                            xmlns="http://www.w3.org/2000/svg"
                                            fill={sf.pinned ? 'currentColor' : 'none'}
                                            viewBox="0 0 24 24"
                                            stroke-width="1.5"
                                            stroke="currentColor"
                                            width="14"
                                            height="14"
                                        >
                                            <path
                                                stroke-linecap="round"
                                                stroke-linejoin="round"
                                                d="M11.48 3.499a.562.562 0 0 1 1.04 0l2.125 5.111a.563.563 0 0 0 .475.345l5.518.442c.499.04.701.663.321 1.001l-4.204 3.602a.563.563 0 0 0-.182.557l1.285 5.385a.562.562 0 0 1-.84.61l-4.725-2.885a.562.562 0 0 0-.586 0L6.982 20.54a.562.562 0 0 1-.84-.61l1.285-5.386a.562.562 0 0 0-.182-.557l-4.204-3.602a.562.562 0 0 1 .321-1.001l5.518-.442a.563.563 0 0 0 .475-.345L11.48 3.5Z"
                                            />
                                        </svg>
                                    </button>
                                    <button
                                        class="action-btn delete-btn"
                                        onclick={(e) => {
                                            e.stopPropagation();
                                            selectedSavedFilter = sf;
                                            deleteSavedFilter();
                                        }}
                                        title={$t('search.remove')}
                                    >
                                        <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" stroke-width="1.5" stroke="currentColor" width="14" height="14">
                                            <path
                                                stroke-linecap="round"
                                                stroke-linejoin="round"
                                                d="m14.74 9-.346 9m-4.788 0L9.26 9m9.968-3.21c.342.052.682.107 1.022.166m-1.022-.165L18.16 19.673a2.25 2.25 0 0 1-2.244 2.077H8.084a2.25 2.25 0 0 1-2.244-2.077L4.772 5.79m14.456 0a48.108 48.108 0 0 0-3.478-.397m-12 .562c.34-.059.68-.114 1.022-.165m0 0a48.11 48.11 0 0 1 3.478-.397m7.5 0v-.916c0-1.18-.91-2.164-2.09-2.201a51.964 51.964 0 0 0-3.32 0c-1.18.037-2.09 1.022-2.09 2.201v.916m7.5 0a48.667 48.667 0 0 0-7.5 0"
                                            />
                                        </svg>
                                    </button>
                                </div>
                            {/each}
                        </div>
                    {/if}
                </div>
            {/if}
        </div>
    </div>
</div>

<MatchTournamentPickerModal
    visible={showPickerModal}
    {matchIDsSelected}
    {tournamentIDsSelected}
    onApply={(/** @type {number[]} */ matches, /** @type {number[]} */ tournaments) => {
        matchIDsSelected = matches;
        tournamentIDsSelected = tournaments;
        showPickerModal = false;
    }}
    onCancel={() => (showPickerModal = false)}
/>

<Modal open={showSaveDialog} onclose={cancelSaveDialog} size="small" closeButton={false} closeOnOverlay={true} label={$t('search.saveSearch')}>
    <h3 class="dialog-title">{$t('search.saveSearch')}</h3>
    <p class="command-preview">{selectedSearch?.command || ''}</p>
    <div class="dialog-form">
        <label for="filterNameInput">{$t('search.name')}</label>
        <input type="text" id="filterNameInput" bind:value={filterName} placeholder={$t('search.enterName')} onkeydown={(e) => e.key === 'Enter' && saveToFilterLibrary()} />
    </div>
    {#snippet footer()}
        <button class="btn-search" onclick={saveToFilterLibrary}>{$t('common.save')}</button>
        <button class="btn-clear" onclick={cancelSaveDialog}>{$t('common.cancel')}</button>
    {/snippet}
</Modal>

<style>
    .search-panel {
        display: flex;
        flex-direction: column;
        height: 100%;
        text-align: start;
        background: var(--color-surface);
        overflow: hidden;
        font-size: var(--font-size-base);
        user-select: none;
        -webkit-user-select: none;
    }
    .search-panel input {
        user-select: text;
        -webkit-user-select: text;
    }
    /* A segmented control in the header strip: sub-views, then At least │ Except. */
    .segmented {
        display: inline-flex;
        flex-shrink: 0;
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
        overflow: hidden;
    }
    .sub-tab-btn,
    .structure-btn {
        border: none;
        background: var(--color-surface);
        padding: 2px var(--space-2);
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        cursor: pointer;
        white-space: nowrap;
    }
    .sub-tab-btn + .sub-tab-btn,
    .structure-btn + .structure-btn {
        border-left: 1px solid var(--color-border);
    }
    .sub-tab-btn:hover,
    .structure-btn:hover {
        color: var(--color-text);
    }
    .sub-tab-btn.active,
    .structure-btn.active {
        color: var(--color-text);
        font-weight: 600;
        background: color-mix(in srgb, var(--color-text) 10%, var(--color-surface));
    }
    .structure-btn.exclude.active {
        color: var(--color-exclude);
        background: color-mix(in srgb, var(--color-exclude) 16%, var(--color-surface));
    }
    .sub-tab-content {
        flex: 1;
        min-width: 0;
        display: flex;
        flex-direction: column;
        overflow: hidden;
    }
    .sub-tab-body {
        flex: 1;
        min-height: 0;
        overflow-y: auto;
        overflow-x: hidden;
    }
    .pinned-bar {
        display: flex;
        flex-wrap: wrap;
        gap: 4px;
        padding: 4px 8px;
        flex-shrink: 0;
        border-bottom: 1px solid var(--color-border);
        background: var(--color-surface-alt);
    }
    .pinned-chip {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        max-width: 16em;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        padding: 2px 8px;
        border: 1px solid var(--color-border);
        border-radius: 10px;
        background: var(--color-surface);
        color: var(--color-text);
        font-size: var(--font-size-small);
        cursor: pointer;
    }
    .pinned-chip:hover {
        background: color-mix(in srgb, var(--color-text) 6%, var(--color-surface));
    }
    .pinned-rank {
        color: var(--color-text-muted);
        font-weight: 600;
    }
    .pin-btn {
        color: var(--color-text-muted);
    }
    .pin-btn.pinned {
        color: var(--color-text);
    }
    .filter-section {
        display: flex;
        flex-direction: column;
        height: 100%;
    }
    .structure-toggle.exclude-active {
        border-color: var(--color-exclude);
    }
    .options-row {
        display: flex;
        align-items: center;
        flex-wrap: wrap;
        gap: var(--space-1) var(--space-2);
        padding: var(--space-1) var(--space-2);
        border-bottom: 1px solid var(--color-border);
        background: var(--color-surface);
        position: sticky;
        top: 0;
        z-index: 2;
    }
    .options-row.exclude-active {
        background: color-mix(in srgb, var(--color-exclude) 10%, var(--color-surface));
    }
    .structure-hint {
        font-size: var(--font-size-small);
        color: var(--color-exclude);
    }
    .filter-groups {
        flex: 1;
        overflow-y: auto;
        padding: 4px 8px 8px;
    }
    .filter-group {
        margin-bottom: 2px;
    }
    .group-header {
        font-size: var(--font-size-small);
        font-weight: 600;
        color: var(--color-text-muted);
        padding: 6px 0 2px;
        border-bottom: 1px solid var(--color-border);
        margin-bottom: 2px;
        user-select: none;
        -webkit-user-select: none;
    }
    .filter-item {
        padding: 2px 0 2px 4px;
        border-radius: 3px;
    }
    .filter-item.active {
        background: color-mix(in srgb, var(--color-primary) 6%, var(--color-surface));
    }
    .filter-checkbox {
        display: flex;
        align-items: center;
        gap: 6px;
        cursor: pointer;
        padding: 1px 0;
    }
    .filter-checkbox input[type='checkbox'] {
        margin: 0;
        cursor: pointer;
        accent-color: var(--color-primary);
    }
    .filter-label {
        font-size: var(--font-size-base);
        color: var(--color-text);
        user-select: none;
    }
    .filter-item.active .filter-label {
        font-weight: 500;
        color: var(--color-text);
    }
    .filter-params {
        margin: 2px 0 4px 22px;
    }
    .active-count {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        font-variant-numeric: tabular-nums;
    }
    .search-in-results {
        display: flex;
        align-items: center;
        gap: 3px;
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        cursor: pointer;
        user-select: none;
        -webkit-user-select: none;
    }
    .btn-search {
        padding: 2px var(--space-2);
        border: none;
        border-radius: 3px;
        cursor: pointer;
        font-size: var(--font-size-base);
        font-weight: 600;
        background: var(--color-primary);
        color: var(--color-on-primary);
    }
    .btn-search:hover {
        background: color-mix(in srgb, var(--color-primary) 85%, var(--color-text));
    }
    .no-results {
        display: flex;
        align-items: center;
        gap: 8px;
        flex-wrap: wrap;
        padding: 6px 10px;
        margin: 4px 0;
        border: 1px solid var(--color-border);
        border-left: 3px solid var(--color-danger);
        border-radius: 3px;
        background: var(--color-surface-alt);
    }
    .btn-clear {
        padding: 2px var(--space-2);
        border: none;
        border-radius: 3px;
        cursor: pointer;
        font-size: var(--font-size-base);
        background: var(--color-border);
        color: var(--color-text);
    }
    .btn-clear:hover {
        background: color-mix(in srgb, var(--color-text) 15%, var(--color-border));
    }
    .decision-mode-controls {
        display: flex;
        flex-direction: column;
        gap: 4px;
    }
    .decision-segment {
        display: flex;
        gap: 4px;
    }
    .decision-btn {
        font-size: var(--font-size-small);
        padding: 3px 10px;
        border: 1px solid var(--color-border);
        background: var(--color-surface);
        color: var(--color-text-muted);
        border-radius: 3px;
        cursor: pointer;
    }
    .decision-btn:hover {
        background: var(--color-surface-alt);
    }
    .decision-btn.active {
        color: var(--color-text);
        font-weight: 600;
        border-color: var(--color-text-muted);
        background: var(--color-surface);
    }
    .label-disabled {
        opacity: 0.45;
    }
    .minmax-controls {
        display: flex;
        flex-direction: column;
        gap: 2px;
    }
    .minmax-controls label {
        display: flex;
        align-items: center;
        gap: 4px;
        font-size: var(--font-size-base);
        user-select: none;
        -webkit-user-select: none;
    }
    .date-input {
        font-size: var(--font-size-base);
        padding: 2px 3px;
    }
    .text-control {
        display: flex;
        align-items: center;
        gap: 6px;
    }
    .hint {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        white-space: nowrap;
    }
    .text-input {
        flex: 1;
        font-size: var(--font-size-base);
        padding: 3px 4px;
        max-width: 200px;
    }
    .small-btn {
        padding: 3px 10px;
        border: none;
        border-radius: 3px;
        cursor: pointer;
        font-size: var(--font-size-small);
        background: var(--color-border);
        color: var(--color-text);
    }
    .small-btn:hover {
        background: color-mix(in srgb, var(--color-text) 15%, var(--color-border));
    }

    .history-section {
        flex: 1;
        display: flex;
        flex-direction: column;
        overflow: hidden;
        padding: 4px;
    }
    .history-table-container {
        flex: 1;
        overflow-y: auto;
    }
    .history-table {
        width: 100%;
        border-collapse: collapse;
    }
    .history-table thead {
        position: sticky;
        top: 0;
        background: var(--color-surface-alt);
        z-index: 1;
    }
    .history-table th {
        padding: 2px 4px;
        text-align: start;
        font-weight: bold;
        font-size: var(--font-size-small);
        border: 1px solid var(--color-border);
        user-select: none;
    }
    .history-table td {
        padding: 2px 4px;
        border: 1px solid var(--color-border);
        text-align: start;
        font-size: var(--font-size-small);
    }
    .history-table tbody tr {
        cursor: pointer;
    }
    .history-table tbody tr:hover {
        background-color: color-mix(in srgb, var(--color-primary) 8%, var(--color-surface));
    }
    .history-table tbody tr.selected {
        background-color: color-mix(in srgb, var(--color-primary) 30%, var(--color-surface)) !important;
    }
    .date-cell {
        width: 140px;
        white-space: nowrap;
    }
    /* Les pastilles de l'historique : discrètes, sur la surface
       alternée de la palette, et jamais colorées — elles nomment un filtre,
       elles n'alertent pas. */
    .token-chip {
        display: inline-block;
        margin: 0 0.2em 0.15em 0;
        padding: 0 0.35em;
        border: 1px solid var(--color-border);
        border-radius: 3px;
        background: var(--color-surface-alt);
        font-size: var(--font-size-small);
        white-space: nowrap;
    }

    .command-cell {
        font-family: var(--font-family-mono);
    }
    .actions-cell {
        width: 60px;
        white-space: nowrap;
    }
    .history-table td.actions-cell,
    .history-table th:last-child {
        text-align: end;
    }
    .action-btn {
        background: none;
        border: none;
        cursor: pointer;
        padding: 1px 3px;
        color: var(--color-text-muted);
        display: inline-flex;
        align-items: center;
    }
    .action-btn:hover {
        color: var(--color-text);
    }
    .action-btn.in-library {
        color: var(--color-text);
    }
    .delete-btn:hover {
        color: var(--color-danger);
    }

    .saved-section {
        padding: 4px;
        overflow-y: auto;
        height: 100%;
    }
    .saved-list {
        display: flex;
        flex-direction: column;
        gap: 1px;
    }
    .saved-item {
        display: flex;
        align-items: center;
        gap: 8px;
        padding: 4px 8px;
        cursor: pointer;
        border-bottom: 1px solid var(--color-border);
    }
    .saved-item:hover {
        background: color-mix(in srgb, var(--color-primary) 8%, var(--color-surface));
    }
    .saved-item.selected {
        background: color-mix(in srgb, var(--color-primary) 30%, var(--color-surface));
    }
    .saved-name {
        font-weight: 600;
        min-width: 120px;
        font-size: var(--font-size-small);
    }
    .saved-cmd {
        flex: 1;
        font-family: var(--font-family-mono);
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    /* 15 % of the ink over the surface: light grey in the light theme, and a
       grey that stays below the ink in the dark one — a literal light grey left a
       disabled field light on a dark panel, its text in the scheme's grey. */
    input:disabled {
        background-color: color-mix(in srgb, var(--color-text) 15%, var(--color-surface));
        color: var(--color-text-muted);
    }
    .dialog-title {
        margin: 0 0 12px;
        font-size: var(--font-size-base);
    }
    .command-preview {
        background: var(--color-surface-alt);
        padding: 8px;
        border-radius: var(--radius);
        font-family: var(--font-family-mono);
        font-size: var(--font-size-base);
        margin-bottom: 12px;
        word-break: break-all;
    }
    .dialog-form {
        margin-bottom: 12px;
    }
    .dialog-form label {
        display: block;
        margin-bottom: 4px;
        font-weight: bold;
        font-size: var(--font-size-base);
        user-select: none;
        -webkit-user-select: none;
    }
    .dialog-form input {
        width: 100%;
        padding: 6px;
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
        font-size: var(--font-size-base);
        box-sizing: border-box;
    }
</style>
