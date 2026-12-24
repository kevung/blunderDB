<script>
    import { openCollectionPrint } from '../services/positionSheetService.js';
    import { logger } from '../utils/logger.js';
    import { refusalReason } from '../utils/refusal.js';
    import NewButton from './panels/NewButton.svelte';
    import PanelHeader from './panels/PanelHeader.svelte';
    import { formatDateTime } from '../utils/format.js';
    import { onMount, onDestroy, untrack } from 'svelte';
    import { SvelteSet } from 'svelte/reactivity';
    import { createReorder } from '../utils/reorder.js';
    import { createInlineEdit } from '../utils/inlineEdit.svelte.js';
    import { autofocus } from '../utils/autofocus.js';
    import { collectionsStore, selectedCollectionStore, collectionPositionsStore, activeCollectionStore } from '../stores/collectionStore';
    import { openPanels, PANEL, closePanel, statusBarTextStore, statusBarModeStore, currentPositionIndexStore, dbMutationCounterStore } from '../stores/uiStore';
    import { databaseLoadedStore, libraryChangedStore } from '../stores/databaseStore';
    import { positionStore, positionsStore, collectionSource } from '../stores/positionStore';
    import { analysisStore } from '../stores/analysisStore';
    import { lastSearchStore } from '../stores/searchHistoryStore';
    import { get } from 'svelte/store';
    import {
        CreateCollection,
        GetAllCollections,
        TrashCollection,
        AddPositionToCollection,
        RemovePositionFromCollection,
        CountCollectionPositions,
        ListCollectionPositionIDs,
        LoadPositionsByIDs,
        SetCollectionFilter,
        FreezeCollection,
        ReorderCollectionPositions,
        ReorderCollections,
        UpdateCollection,
        GetPositionCollections,
        IndexOfPosition,
        LoadCommentsOf,
        LoadAnalysis,
        PileCollectionID
    } from '../../wailsjs/go/database/Database.js';
    import { pileChangedStore, refreshPileState } from '../services/pileService.js';
    import { t, tMsg } from '../i18n';
    import { confirmAction } from '../services/confirmService.js';
    import PanelTable from './panels/PanelTable.svelte';
    import { menuFor } from '../services/actionCatalog.js';
    import { positionContext } from '../services/positionActions.js';
    import { sendContext } from '../services/sendActions.js';
    import { offerPositions } from '../services/analysisLauncher.js';
    import { selectedRows } from '../utils/multiSelect.js';
    import { refreshStudied } from '../services/studyQueueService.js';
    import ReferenceSuggest from './ReferenceSuggest.svelte';
    import { panelKeyGuard } from '../services/keyboardService.js';
    import { registerKeys } from '../services/keyDispatch.js';
    import { libraryDragAttrs } from '../utils/libraryDrag.js';
    import { activeGroupId, readOfLibrary, isLibraryLeft, libraryMark, writingOnLibrary } from '../stores/groupActivityStore.js';

    /** @typedef {import('../../wailsjs/go/models').database.Collection} Collection */
    /** @typedef {{ id: number }} PositionRow */

    /** @type {{ onOpenCollection?: (collection: Collection, source: ReturnType<typeof collectionSource>) => (void | Promise<void>) }} */
    let { onOpenCollection } = $props();

    // The detail lists the collection by id pages, never its whole membership: `collectionPositions`
    // holds the loaded prefix as `{ id }` rows, `collectionTotal` the real length.
    const ROW_PAGE = 500;
    let loadedTotal = $state(0);
    let collectionPositions = $derived($collectionPositionsStore || []);
    let collectionTotal = $derived(Math.max(loadedTotal, collectionPositions.length));
    let loadingRows = false;
    // The collection whose rows are loaded: one opened from outside the panel (the link of a
    // document import's report) sets the active store without the panel loading its rows.
    let rowsOf = 0;

    /**
     * Reload the rows from the start, keeping at least as many as were loaded; returns the total.
     * @param {number} collectionId
     * @param {number} [keep]
     */
    async function refreshRows(collectionId, keep = 0) {
        rowsOf = collectionId;
        const total = (await CountCollectionPositions(collectionId)) || 0;
        const want = Math.min(total, Math.max(keep, ROW_PAGE));
        const ids = want > 0 ? (await ListCollectionPositionIDs(collectionId, 0, want)) || [] : [];
        loadedTotal = total;
        collectionPositionsStore.set(ids.map((id) => ({ id })));
        return total;
    }

    /** The detail scrolled to its last loaded row: read the next page of ids. */
    async function loadMoreRows() {
        const id = activeCollection?.id;
        if (loadingRows || !id || collectionPositions.length >= collectionTotal) return;
        loadingRows = true;
        try {
            const ids = (await ListCollectionPositionIDs(id, collectionPositions.length, ROW_PAGE)) || [];
            if (activeCollection?.id === id && ids.length > 0) collectionPositionsStore.set([...collectionPositions, ...ids.map((rowId) => ({ id: rowId }))]);
        } catch (error) {
            logger.error('Error reading more collection rows:', error);
        } finally {
            loadingRows = false;
        }
    }

    /** Show the browsed list again from its first position after a change of membership. */
    async function reopenActive() {
        if (onOpenCollection && activeCollection && collectionTotal > 0) await onOpenCollection(activeCollection, collectionSource(activeCollection.id));
    }

    // Read-only mirrors of stores
    let collections = $derived($collectionsStore || []);
    let selectedCollection = $derived($selectedCollectionStore);
    let activeCollection = $derived($activeCollectionStore);
    let visible = $derived($openPanels.has(PANEL.COLLECTION));
    let currentPosition = $derived($positionStore);

    let mode = 'NORMAL';

    /** @type {number[]} */
    let positionCollectionIds = $state([]);

    // View: 'list' (all collections) or 'detail' (positions in active collection)
    let view = $state('list');

    // Collection editing (unified: name + description at the same time). The
    // fields of one row form a blur group: tabbing between them keeps editing.
    const collectionEdit = createInlineEdit({
        blurGroup: 'tr, .desc-bar',
        onSave: async (id, draft, mark) => {
            const collection = collections.find((c) => c.id === id) || (activeCollection?.id === id ? activeCollection : null);
            if (!collection) return;
            const newName = draft.name.trim() || collection.name;
            const newDesc = draft.description.trim();
            if (newName === collection.name && newDesc === (collection.description || '')) return;
            if (newName !== collection.name && isDuplicateName(newName, collection.id)) {
                statusBarTextStore.set(tMsg('collection.alreadyExists', { name: newName }));
                return;
            }
            try {
                if (!(await writingOnLibrary(mark, async () => (await UpdateCollection(collection.id, newName, newDesc), true)))) return;
                await loadCollections();
                if (activeCollection && activeCollection.id === collection.id) {
                    activeCollectionStore.set({ ...activeCollection, name: newName, description: newDesc });
                }
            } catch (error) {
                logger.error('Error updating collection:', error);
            }
        }
    });
    let inlineNewName = $state('');
    let creating = $state(false);

    /** @param {HTMLElement} node */
    function focusOnMount(node) {
        node.focus();
    }

    // Collection vivante : le titre dit ce que fera le clic ; la liste manuelle est conservée.
    let livingTitle = $derived(activeCollection?.filterQuery ? $t('collection.livingOff', { query: activeCollection.filterQuery }) : $t('collection.livingOn'));

    async function toggleLiving() {
        if (!activeCollection) return;
        /** @type {{ command?: string } | null} */
        const last = get(lastSearchStore);
        const query = activeCollection.filterQuery ? '' : (last?.command || '').trim();
        if (!activeCollection.filterQuery && !query) {
            statusBarTextStore.set(tMsg('collection.livingNeedsSearch'));
            return;
        }
        try {
            await SetCollectionFilter(activeCollection.id, query);
            activeCollectionStore.set({ ...activeCollection, filterQuery: query });
            await loadCollections();
            await refreshRows(activeCollection.id);
            statusBarTextStore.set(query ? tMsg('collection.livingSet', { query }) : tMsg('collection.livingCleared'));
        } catch (error) {
            logger.error('Error setting the collection filter:', error);
            // Une requête refusée (`like`, un jeton inconnu) le dit, au lieu d'un clic sans effet.
            const reason = await refusalReason(error);
            if (reason) statusBarTextStore.set(tMsg('collection.livingRefused', { reason }));
        }
    }

    async function freezeLiving() {
        if (!activeCollection?.filterQuery) return;
        try {
            const count = await FreezeCollection(activeCollection.id);
            activeCollectionStore.set({ ...activeCollection, filterQuery: '' });
            await loadCollections();
            await refreshRows(activeCollection.id);
            statusBarTextStore.set(tMsg('collection.frozen', { count }));
        } catch (error) {
            logger.error('Error freezing the collection:', error);
            // A query the search refuses (`like`) cannot be frozen: say so, and point to ◈.
            const reason = await refusalReason(error);
            if (reason) statusBarTextStore.set(tMsg('collection.freezeRefused', { reason }));
        }
    }

    // Indices into collectionPositions; a SvelteSet mutated in place.
    const selectedPositionIndices = new SvelteSet();

    // Position index map (position_id -> 1-based index in DB)
    // Rang en bibliothèque des seules lignes affichées, demandé une à une : une carte de toute la
    // base serait chargée pour trente lignes visibles.
    /** @type {Record<number, number>} */
    let positionIndexMap = $state.raw({});
    let indexGeneration = 0;

    // Inline new description
    let inlineNewDescription = $state('');

    const collectionColumns = $derived([
        { key: 'name', label: $t('collection.colName') },
        { key: 'positions', label: $t('collection.colPos'), narrow: true },
        { key: 'description', label: $t('collection.colDescription') },
        { key: 'modified', label: $t('collection.colModified'), narrow: true },
        { key: 'toggle', label: $t('collection.colPosCheck'), narrow: true, align: 'center', class: 'toggle-header', title: $t('collection.toggleHeaderTooltip') },
        { key: 'actions', actions: true }
    ]);

    const positionColumns = $derived([
        { key: 'index', label: '#', narrow: true },
        { key: 'id', label: $t('collection.colId'), narrow: true },
        { key: 'source', label: $t('collection.colSource') },
        { key: 'actions', actions: true }
    ]);

    // Sync view with activeCollection store
    $effect(() => {
        const c = $activeCollectionStore;
        if (c) {
            view = 'detail';
            if (c.id !== rowsOf && (rowsOf !== 0 || !($collectionPositionsStore || []).length)) refreshRows(c.id).catch((error) => logger.error('Error loading collection rows:', error));
        } else {
            view = 'list';
            rowsOf = 0;
        }
    });

    // Load collections when a library becomes available, and again when another takes its place
    // and after a write to it (a copy, an import, a restore).
    $effect(() => {
        void $libraryChangedStore;
        void $dbMutationCounterStore;
        if ($databaseLoadedStore) {
            loadCollections();
            loadPositionIndexMap();
        }
    });

    // Reload which collections contain the current position
    $effect(() => {
        const pos = $positionStore;
        positionCollectionIds = [];
        if (pos && pos.id) loadPositionCollections(pos.id);
    });

    // Sync mode; set view to detail when entering COLLECTION mode with an active collection
    $effect(() => {
        const v = $statusBarModeStore;
        mode = v;
        if (v === 'COLLECTION' && activeCollection) {
            view = 'detail';
        }
    });

    /** @type {Set<number> | null} */
    let keptSelection = null;

    // Sync position selection when navigating with j/k in COLLECTION mode
    $effect(() => {
        const value = $currentPositionIndexStore;
        if (mode === 'COLLECTION' && activeCollection && value >= 0) {
            // A menu opened on a row of the multiple selection displays that row and keeps the selection it sends.
            if (keptSelection?.has(value)) {
                keptSelection = null;
                return;
            }
            selectedPositionIndices.clear();
            selectedPositionIndices.add(value);
        }
    });

    async function loadCollections() {
        try {
            const loaded = await readOfLibrary(() => GetAllCollections());
            collectionsStore.set(loaded || []);
            // A membership change here may have taken the board's position off the Pile.
            refreshPileState();
        } catch (error) {
            if (isLibraryLeft(error)) return;
            logger.error('Error loading collections:', error);
            statusBarTextStore.set(tMsg('collection.errorLoading'));
        }
    }

    /** The rows mounted, with the position each shows: they ask for their rank again after a write. */
    // eslint-disable-next-line svelte/prefer-svelte-reactivity -- bookkeeping, never rendered
    const shownRows = new Map();

    // The source of a position — the reference an imported document wrote in its comment — asked
    // for the rows on screen, in one call per burst of mounts.
    let sources = $state.raw(/** @type {Record<number, string>} */ ({}));
    // eslint-disable-next-line svelte/prefer-svelte-reactivity -- bookkeeping, never rendered
    const sourceAsked = new Set();
    /** @type {number[]} */
    let sourceQueue = [];

    /** @param {number} id */
    function fetchSource(id) {
        if (sourceAsked.has(id)) return;
        sourceAsked.add(id);
        if (sourceQueue.push(id) > 1) return;
        queueMicrotask(() => {
            const ids = sourceQueue;
            sourceQueue = [];
            LoadCommentsOf(ids)
                .then((found) => {
                    sources = { ...sources, ...Object.fromEntries(ids.map((i) => [i, found?.[i] ?? ''])) };
                })
                .catch(() => {});
        });
    }

    /**
     * Action : demande la source de la position quand sa ligne est montée.
     * @param {HTMLElement} _node
     * @param {number} id
     */
    function wantSource(_node, id) {
        fetchSource(id);
        return {
            /** @param {number} next */
            update(next) {
                fetchSource(next);
            }
        };
    }

    /** @param {number} id */
    function fetchIndex(id) {
        const generation = indexGeneration;
        IndexOfPosition(id)
            .then((i) => {
                if (generation === indexGeneration) positionIndexMap = { ...positionIndexMap, [id]: i + 1 };
            })
            .catch(() => {});
    }

    /**
     * A write may shift every rank: the rows mounted ask for theirs again (an action runs only at
     * mount, so emptying the map would leave them at « ? » until scrolled), the others on mount.
     */
    function loadPositionIndexMap() {
        indexGeneration++;
        const shown = new Set(shownRows.values());
        // Untracked: called from the effect on writes, which must not rerun on each rank answered.
        const kept = untrack(() => Object.entries(positionIndexMap).filter(([id]) => shown.has(Number(id))));
        positionIndexMap = Object.fromEntries(kept);
        for (const id of shown) fetchIndex(id);
    }

    /**
     * Action : demande le rang de la position quand sa ligne est montée.
     * @param {HTMLElement} node
     * @param {number} id
     */
    function wantIndex(node, id) {
        shownRows.set(node, id);
        if (untrack(() => positionIndexMap[id]) === undefined) fetchIndex(id);
        return {
            /** @param {number} next */
            update(next) {
                shownRows.set(node, next);
                if (untrack(() => positionIndexMap[next]) === undefined) fetchIndex(next);
            },
            destroy() {
                shownRows.delete(node);
            }
        };
    }

    /** @param {number} positionId */
    async function loadPositionCollections(positionId) {
        try {
            const colls = await GetPositionCollections(positionId);
            positionCollectionIds = (colls || []).map((c) => c.id);
        } catch (_error) {
            positionCollectionIds = [];
        }
    }

    /**
     * @param {string} name
     * @param {number | null} [excludeId]
     */
    function isDuplicateName(name, excludeId = null) {
        const lower = name.trim().toLowerCase();
        return collections.some((c) => c.name.toLowerCase() === lower && c.id !== excludeId);
    }

    /** @param {string} [dateStr] */
    function formatDate(dateStr) {
        if (!dateStr) return '';
        // Handle multiple date formats: "YYYY-MM-DD HH:MM:SS", "YYYY-MM-DDTHH:MM:SSZ", or Go time.Time string format
        let normalized = dateStr;
        if (!normalized.includes('T')) {
            // SQLite format "YYYY-MM-DD HH:MM:SS" — take only the first 19 chars to avoid timezone suffix
            normalized = normalized.substring(0, 19).replace(' ', 'T') + 'Z';
        }
        return formatDateTime(normalized);
    }

    /**
     * @param {number} collectionId
     * @param {Event} [event]
     */
    async function togglePositionInCollection(collectionId, event) {
        if (event) event.stopPropagation();
        if (!currentPosition || !currentPosition.id || currentPosition.id === 0) {
            statusBarTextStore.set(tMsg('collection.noPositionSelected'));
            return;
        }
        const mark = libraryMark();
        try {
            const positionId = currentPosition.id;
            if (positionCollectionIds.includes(collectionId)) {
                if (!(await writingOnLibrary(mark, async () => (await RemovePositionFromCollection(collectionId, positionId), true)))) return;
                positionCollectionIds = positionCollectionIds.filter((id) => id !== collectionId);
                statusBarTextStore.set(tMsg('collection.positionRemoved'));
            } else {
                if (!(await writingOnLibrary(mark, async () => (await AddPositionToCollection(collectionId, positionId), true)))) return;
                positionCollectionIds = [...positionCollectionIds, collectionId];
                statusBarTextStore.set(tMsg('collection.positionAdded'));
            }
            await loadCollections();
            await loadPositionIndexMap();
            if (activeCollection && activeCollection.id === collectionId) {
                await refreshRows(collectionId, collectionPositions.length);
            }
        } catch (error) {
            logger.error('Error toggling position in collection:', error);
            statusBarTextStore.set(tMsg('collection.errorUpdating'));
        }
    }

    function cancelCreation() {
        inlineNewName = '';
        inlineNewDescription = '';
        creating = false;
    }

    /** @param {KeyboardEvent} e */
    function onCreationKeyDown(e) {
        e.stopPropagation();
        if (e.key === 'Enter') createCollectionInline();
        else if (e.key === 'Escape') cancelCreation();
    }

    async function createCollectionInline() {
        if (!inlineNewName.trim()) return;
        if (isDuplicateName(inlineNewName)) {
            statusBarTextStore.set(tMsg('collection.alreadyExists', { name: inlineNewName.trim() }));
            return;
        }
        try {
            await CreateCollection(inlineNewName.trim(), inlineNewDescription.trim());
            await loadCollections();
            statusBarTextStore.set(tMsg('collection.created', { name: inlineNewName.trim() }));
            inlineNewName = '';
            inlineNewDescription = '';
            creating = false;
        } catch (error) {
            logger.error('Error creating collection:', error);
            statusBarTextStore.set(tMsg('collection.errorCreating'));
        }
    }

    /** @param {Collection} collection */
    async function openCollection(collection) {
        keptSelection = null;
        if (collectionEdit.isEditing(collection.id)) return;
        try {
            const total = await refreshRows(collection.id);
            if (total === 0) {
                statusBarTextStore.set(tMsg('collection.isEmpty', { name: collection.name }));
                return;
            }
            selectedCollectionStore.set(collection);
            activeCollectionStore.set(collection);
            selectedPositionIndices.clear();
            view = 'detail';
            await loadPositionIndexMap();
            if (onOpenCollection) {
                await onOpenCollection(collection, collectionSource(collection.id));
            }
        } catch (error) {
            logger.error('Error opening collection:', error);
            // A living query the search refuses (`like`, a token no longer
            // read) still opens, empty, so the query can be taken off from
            // the detail; it is never frozen behind the user's back.
            const reason = await refusalReason(error);
            if (reason && collection.filterQuery) {
                loadedTotal = 0;
                collectionPositionsStore.set([]);
                selectedCollectionStore.set(collection);
                activeCollectionStore.set(collection);
                selectedPositionIndices.clear();
                view = 'detail';
                statusBarTextStore.set(tMsg('collection.livingUnreadable', { reason }));
            }
        }
    }

    function goBackToList() {
        view = 'list';
    }

    /**
     * @param {Collection} collection
     * @param {Event} [event]
     */
    async function deleteCollection(collection, event) {
        event?.stopPropagation();
        try {
            // Through the trash: restorable from the `trash` command.
            await TrashCollection(collection.id);
            if (selectedCollection && selectedCollection.id === collection.id) {
                selectedCollectionStore.set(null);
                collectionPositionsStore.set([]);
            }
            if (activeCollection && activeCollection.id === collection.id) {
                activeCollectionStore.set(null);
                view = 'list';
            }
            await loadCollections();
            if (currentPosition && currentPosition.id) {
                await loadPositionCollections(currentPosition.id);
            }
        } catch (error) {
            logger.error('Error deleting collection:', error);
        }
    }

    /**
     * @param {Collection} collection
     * @param {Event} [event]
     */
    function startEditing(collection, event) {
        if (event) event.stopPropagation();
        collectionEdit.start(collection.id, { name: collection.name, description: collection.description || '' });
    }

    // Collection reorder: ▲/▼ buttons and pointer drag share one helper.
    const collectionOrder = createReorder({
        get: () => collections,
        set: (next) => collectionsStore.set(next),
        persist: (next) => ReorderCollections(next.map((c) => c.id)),
        label: 'collections'
    });

    // Position reorder within the active collection; a selected row follows its move.
    const positionOrder = createReorder({
        get: () => (activeCollection ? collectionPositions : null),
        set: (next, from, to) => {
            collectionPositionsStore.set(next);
            if (selectedPositionIndices.has(from)) {
                selectedPositionIndices.delete(from);
                selectedPositionIndices.add(to);
            }
        },
        persist: (next) => {
            if (!activeCollection) return Promise.resolve();
            return ReorderCollectionPositions(
                activeCollection.id,
                next.map((p) => p.id)
            );
        },
        label: 'positions'
    });

    // Select a position and display it
    /**
     * @param {number} index
     * @param {MouseEvent} event
     */
    async function selectAndDisplayPosition(index, event) {
        event.stopPropagation();
        const isMultiSelectClick = event.shiftKey || event.ctrlKey || event.metaKey;
        if (event.shiftKey && selectedPositionIndices.size > 0) {
            const sorted = [...selectedPositionIndices].sort((a, b) => a - b);
            const last = sorted[sorted.length - 1];
            const start = Math.min(last, index);
            const end = Math.max(last, index);
            for (let i = start; i <= end; i++) {
                selectedPositionIndices.add(i);
            }
        } else if (event.ctrlKey || event.metaKey) {
            if (selectedPositionIndices.has(index)) {
                selectedPositionIndices.delete(index);
            } else {
                selectedPositionIndices.add(index);
            }
        } else {
            const wasOnlySelection = selectedPositionIndices.size === 1 && selectedPositionIndices.has(index);
            selectedPositionIndices.clear();
            if (!wasOnlySelection) selectedPositionIndices.add(index);
        }

        // Shift/Ctrl click must not touch currentPositionIndexStore: the sync
        // effect above would collapse the multi-selection to one index.
        if (isMultiSelectClick) return;

        const row = collectionPositions[index];
        if (row) {
            navigateToPosition(row, index);
        }
    }

    async function removeSelectedFromCollection() {
        if (!activeCollection || selectedPositionIndices.size === 0) return;
        const mark = libraryMark();
        if (!(await confirmAction($t('collection.confirmRemove', { count: selectedPositionIndices.size }), { confirmLabel: $t('common.delete') }))) return;
        const sorted = [...selectedPositionIndices].sort((a, b) => b - a);
        try {
            const collectionId = activeCollection.id;
            const positionIds = sorted.map((idx) => collectionPositions[idx].id);
            const removed = await writingOnLibrary(mark, async () => {
                for (const positionId of positionIds) await RemovePositionFromCollection(collectionId, positionId);
                return true;
            });
            if (!removed) return;
            selectedPositionIndices.clear();
            await refreshRows(activeCollection.id, collectionPositions.length);
            await loadCollections();
            await reopenActive();
        } catch (error) {
            logger.error('Error removing positions:', error);
        }
    }

    /**
     * @param {number} index
     * @param {Event} event
     */
    async function removePositionFromRow(index, event) {
        event.stopPropagation();
        if (!activeCollection) return;
        const positionId = collectionPositions[index].id;
        const collectionId = activeCollection.id;
        const mark = libraryMark();
        try {
            if (!(await writingOnLibrary(mark, async () => (await RemovePositionFromCollection(collectionId, positionId), true)))) return;
            // The rows after the removed one shift up by one.
            const shifted = [...selectedPositionIndices].filter((i) => i !== index).map((i) => (i > index ? i - 1 : i));
            selectedPositionIndices.clear();
            for (const i of shifted) selectedPositionIndices.add(i);
            await refreshRows(activeCollection.id, collectionPositions.length);
            await loadCollections();
            await reopenActive();
        } catch (error) {
            logger.error('Error removing position:', error);
        }
    }

    /**
     * A position row's menu acts on the position on the board, as the board's own menu does: the
     * row is displayed first, as a click displays it.
     * @param {PositionRow} row
     * @param {number} index
     */
    function positionRowMenu(row, index) {
        // The actions that name the current position read it in the list on screen: a row that
        // is not at its index there would have them act on another one.
        if (!row?.id || positionsStore.idAt(index) !== row.id) return [];
        // The ids come from the rows the collection holds, as a removal reads them: the position
        // list on screen pages its ids and may not hold every selected one.
        const selection = selectedRows(selectedPositionIndices, index, collectionPositions, (/** @type {PositionRow} */ p) => ({ id: p.id, label: `#${p.id}` }));
        if ($currentPositionIndexStore !== index || $positionStore?.id !== row.id) {
            if (selection.length > 1) keptSelection = new Set(selectedPositionIndices);
            navigateToPosition(row, index);
        }
        return menuFor('position', positionContext({ positionId: row.id, selection }), $t);
    }

    /**
     * @param {PositionRow} row
     * @param {number} index
     */
    async function navigateToPosition(row, index) {
        currentPositionIndexStore.set(index);
        try {
            const [position] = (await LoadPositionsByIDs([row.id])) || [];
            if (position) positionStore.set(position);
            const analysis = await LoadAnalysis(row.id);
            if (analysis) {
                analysisStore.set(/** @type {import('../stores/analysisStore.js').AnalysisRecord} */ (analysis));
            }
        } catch (error) {
            logger.error('Error loading analysis:', error);
        }
    }

    /** @param {Collection} collection */
    async function analyzeCollection(collection) {
        try {
            offerPositions((await readOfLibrary(() => ListCollectionPositionIDs(collection.id, 0, 0))) || [], collection.name);
        } catch (error) {
            if (!isLibraryLeft(error)) logger.error('Error reading the collection:', error);
        }
    }

    // Pointer-based drag reorder for positions within a collection. A
    // multi-selection moves as a block; anything else is a single-item move.
    /**
     * @param {number} fromIndex
     * @param {number} toIndex
     */
    async function handlePositionReorder(fromIndex, toIndex) {
        if (!activeCollection) return;

        if (selectedPositionIndices.size > 1 && selectedPositionIndices.has(fromIndex)) {
            const sorted = [...selectedPositionIndices].sort((a, b) => a - b);
            const items = sorted.map((i) => collectionPositions[i]);
            const newOrder = collectionPositions.filter((_, i) => !selectedPositionIndices.has(i));
            let insertAt = toIndex;
            const removedBefore = sorted.filter((i) => i < toIndex).length;
            insertAt -= removedBefore;
            if (insertAt < 0) insertAt = 0;
            newOrder.splice(insertAt, 0, ...items);
            collectionPositionsStore.set(newOrder);
            selectedPositionIndices.clear();
            for (let i = 0; i < items.length; i++) {
                selectedPositionIndices.add(insertAt + i);
            }
            try {
                await ReorderCollectionPositions(
                    activeCollection.id,
                    newOrder.map((p) => p.id)
                );
            } catch (error) {
                logger.error('Error reordering positions:', error);
            }
        } else {
            await positionOrder.reorder(fromIndex, toIndex);
        }
    }

    function closeCollectionPanel() {
        closePanel(PANEL.COLLECTION);
    }

    /** @param {KeyboardEvent} event */
    function handleKeyDown(event) {
        if (!visible) return;
        // Already handled: a dialog delegated on the app root runs first and claims its keys this way.
        if (event.defaultPrevented) return;

        // No in-panel list navigation: browsing keys also go to the global handler (panelKeyGuard).
        if (panelKeyGuard(event, { allowNavKeys: true })) return;

        // Only the keys this panel owns are claimed (shortcutMap.js, collectionPanel).
        if (event.key === 'Escape') {
            event.stopPropagation();
            if (view === 'detail' && mode !== 'COLLECTION') {
                view = 'list';
            } else if (selectedCollection) {
                selectedCollectionStore.set(null);
                collectionPositionsStore.set([]);
            } else {
                closeCollectionPanel();
            }
            return;
        }

        // Claimed in any mode: a Delete here never reaches the board's position.
        if (event.key === 'Delete') event.stopPropagation();

        if (mode === 'COLLECTION' && activeCollection && event.key === 'Delete') {
            if (selectedPositionIndices.size > 0) {
                event.preventDefault();
                removeSelectedFromCollection();
            } else {
                const idx = $currentPositionIndexStore;
                if (idx >= 0 && idx < collectionPositions.length) {
                    event.preventDefault();
                    removeFromCollectionSingle(collectionPositions[idx].id);
                }
            }
        }
    }

    /** @type {(() => void) | null} */
    let unregisterKeys = null;

    /** @param {number} positionId */
    async function removeFromCollectionSingle(positionId) {
        if (!activeCollection) return;
        const collectionId = activeCollection.id;
        const mark = libraryMark();
        if (!(await confirmAction($t('collection.confirmRemove', { count: 1 }), { confirmLabel: $t('common.delete') }))) return;
        try {
            if (!(await writingOnLibrary(mark, async () => (await RemovePositionFromCollection(collectionId, positionId), true)))) return;
            await refreshRows(activeCollection.id, collectionPositions.length);
            await loadCollections();
            await reopenActive();
        } catch (error) {
            logger.error('Error removing position:', error);
        }
    }

    onMount(async () => {
        unregisterKeys = registerKeys('collectionPanel', handleKeyDown);
        if (mode === 'COLLECTION' && activeCollection && activeCollection.id) {
            view = 'detail';
            try {
                await refreshRows(activeCollection.id);
            } catch (error) {
                logger.error('Error reloading active collection positions:', error);
            }
        }
    });

    // The Pile changed from elsewhere (key b, toolbar, board): its rows, when shown, and the
    // membership of the board's position follow. The first tick is the subscription's own.
    let pileTicks = 0;
    const unsubscribePile = pileChangedStore.subscribe(() => {
        if (pileTicks++ === 0) return;
        onPileChanged();
    });

    async function onPileChanged() {
        try {
            const active = get(activeCollectionStore);
            if (active?.id && (await PileCollectionID()) === active.id) await refreshRows(active.id, collectionPositions.length);
            const position = get(positionStore);
            if (position?.id) await loadPositionCollections(position.id);
        } catch (error) {
            logger.error('Error following the Pile:', error);
        }
    }

    onDestroy(() => {
        unregisterKeys?.();
        unsubscribePile();
    });
</script>

<section class="collection-panel" id="collectionPanel" tabindex="-1" aria-label={$t('collection.title')}>
    {#if view === 'list'}
        <!-- Collections list -->
        <div class="table-wrapper">
            <PanelHeader title={$t('collection.title')} count={collections.length > 0 ? String(collections.length) : null}>
                {#snippet actions()}
                    <button type="button" class="secondary-btn" data-testid="collection-suggest" onclick={() => (view = 'suggest')} title={$t('collection.suggestHint')}>
                        {$t('collection.suggestButton')}
                    </button>
                    <NewButton label={$t('collection.newButton')} onclick={() => (creating = true)} />
                {/snippet}
            </PanelHeader>
            <PanelTable
                rows={collections}
                columns={collectionColumns}
                selectedKey={selectedCollection?.id}
                rowClass={(collection) => (positionCollectionIds.includes(collection.id) ? 'in-collection' : '')}
                onSelect={(collection, _index, e) => togglePositionInCollection(collection.id, e)}
                onActivate={(collection) => openCollection(collection)}
                rowMenu={(collection) =>
                    collectionEdit.isEditing(collection.id)
                        ? []
                        : menuFor(
                              'collection',
                              {
                                  ...sendContext('collection', collection.id, collection.name),
                                  do: {
                                      ...sendContext('collection', collection.id, collection.name).do,
                                      open: () => openCollection(collection),
                                      analyze: () => analyzeCollection(collection),
                                      print: () => openCollectionPrint(collection),
                                      edit: () => startEditing(collection),
                                      trash: () => deleteCollection(collection, undefined)
                                  }
                              },
                              $t
                          )}
                onReorder={collectionOrder.reorder}
                rowAttrs={(collection) =>
                    libraryDragAttrs(() => (collectionEdit.isEditing(collection.id) ? null : { group: $activeGroupId, kind: 'collection', id: collection.id, label: collection.name }))}
                emptyText={$t('collection.empty')}
                emptyExtra={{ label: $t('documentImport.importMenu'), onClick: () => import('../services/documentImportService.js').then((m) => m.startDocumentImport()) }}
                emptyActions
                emptyAction={{ label: $t('collection.newButton'), onClick: () => (creating = true) }}
            >
                {#snippet cells(collection, index)}
                    <td class="name-cell">
                        {#if collectionEdit.isEditing(collection.id)}
                            <input
                                class="inline-edit"
                                type="text"
                                bind:value={collectionEdit.draft.name}
                                onblur={collectionEdit.onBlur}
                                onkeydown={collectionEdit.onKeyDown}
                                onclick={(e) => e.stopPropagation()}
                                ondblclick={(e) => e.stopPropagation()}
                                use:autofocus
                            />
                        {:else}
                            <span title={collection.name}>{collection.name}</span>
                        {/if}
                    </td>
                    <td class="narrow-col count-cell">{collection.positionCount || 0}</td>
                    <td class="desc-cell">
                        {#if collectionEdit.isEditing(collection.id)}
                            <input
                                class="inline-edit"
                                type="text"
                                bind:value={collectionEdit.draft.description}
                                onblur={collectionEdit.onBlur}
                                onkeydown={collectionEdit.onKeyDown}
                                onclick={(e) => e.stopPropagation()}
                                ondblclick={(e) => e.stopPropagation()}
                                placeholder={$t('collection.descriptionPlaceholder')}
                            />
                        {:else}
                            <span class="desc-text" title={collection.description || ''}>{collection.description || ''}</span>
                        {/if}
                    </td>
                    <td class="narrow-col date-cell">{formatDate(collection.updatedAt)}</td>
                    <td class="narrow-col toggle-cell">
                        {#if currentPosition && currentPosition.id}
                            <input
                                type="checkbox"
                                checked={positionCollectionIds.includes(collection.id)}
                                onclick={(e) => {
                                    e.stopPropagation();
                                    ((e) => togglePositionInCollection(collection.id, e))(e);
                                }}
                                title={positionCollectionIds.includes(collection.id) ? $t('collection.removePositionTooltip') : $t('collection.addPositionTooltip')}
                            />
                        {/if}
                    </td>
                    <td class="actions-col">
                        <span class="item-actions">
                            <button
                                class="icon-btn"
                                onclick={(e) => {
                                    e.stopPropagation();
                                    collectionOrder.moveUp(index);
                                }}
                                disabled={index === 0}
                                title={$t('collection.moveUp')}
                            >
                                ▲
                            </button>
                            <button
                                class="icon-btn"
                                onclick={(e) => {
                                    e.stopPropagation();
                                    collectionOrder.moveDown(index);
                                }}
                                disabled={index === collections.length - 1}
                                title={$t('collection.moveDown')}
                            >
                                ▼
                            </button>
                            <button
                                class="icon-btn"
                                onclick={(e) => {
                                    e.stopPropagation();
                                    ((e) => startEditing(collection, e))(e);
                                }}
                                title={$t('common.edit')}
                            >
                                ✎
                            </button>
                            <button
                                class="icon-btn delete"
                                onclick={(e) => {
                                    e.stopPropagation();
                                    ((e) => deleteCollection(collection, e))(e);
                                }}
                                title={$t('common.delete')}
                            >
                                ×
                            </button>
                        </span>
                    </td>
                {/snippet}
            </PanelTable>
            <!-- The creation fields open from the header's "+ Nouvelle collection". -->
            {#if creating}
                <div class="add-row">
                    <input class="add-input" use:focusOnMount type="text" bind:value={inlineNewName} placeholder={$t('collection.newCollectionPlaceholder')} onkeydown={onCreationKeyDown} />
                    <input class="add-input desc" type="text" bind:value={inlineNewDescription} placeholder={$t('collection.descriptionInputPlaceholder')} onkeydown={onCreationKeyDown} />
                    <button class="add-cancel" type="button" onclick={cancelCreation}>{$t('common.cancel')}</button>
                </div>
            {/if}
        </div>
    {:else if view === 'suggest'}
        <ReferenceSuggest onClose={() => (view = 'list')} onCollectionCreated={loadCollections} />
    {:else if view === 'detail' && activeCollection}
        <!-- Positions in active collection -->
        <div class="table-wrapper">
            <PanelHeader
                title={activeCollection.name}
                onBack={goBackToList}
                backHint={$t('collection.backToCollections')}
                count={$t('statusBar.countPositions', { n: collectionTotal })}
                onCount={reopenActive}
                countHint={$t('collection.browsePositions')}
            >
                <!-- Collection vivante : la dernière recherche, réévaluée à chaque ouverture. -->
                <button class="icon-btn" onclick={toggleLiving} title={livingTitle}>
                    {activeCollection.filterQuery ? '◈' : '◇'}
                </button>
                {#if activeCollection.filterQuery}
                    <button class="icon-btn" onclick={freezeLiving} title={$t('collection.freezeTitle')}>❄</button>
                {/if}
                {#snippet actions()}
                    {#if currentPosition && currentPosition.id}
                        <label class="membership" title={positionCollectionIds.includes(activeCollection.id) ? $t('collection.removePositionTooltip') : $t('collection.addPositionTooltip')}>
                            <input type="checkbox" checked={positionCollectionIds.includes(activeCollection.id)} onclick={(e) => togglePositionInCollection(activeCollection.id, e)} />
                            {$t('collection.inThisCollection')}
                        </label>
                    {/if}
                {/snippet}
            </PanelHeader>
            <PanelTable
                rows={collectionPositions}
                onNearEnd={loadMoreRows}
                columns={positionColumns}
                rowClass={(_position, index) => [$currentPositionIndexStore === index ? 'current' : '', selectedPositionIndices.has(index) ? 'multi-selected' : ''].join(' ')}
                onSelect={(_position, index, e) => selectAndDisplayPosition(index, /** @type {MouseEvent} */ (e))}
                rowMenu={positionRowMenu}
                rowMenuSettled={(row) => refreshStudied(row.id)}
                onReorder={handlePositionReorder}
                rowAttrs={(position) => libraryDragAttrs(() => (position?.id ? { group: $activeGroupId, kind: 'position', id: position.id, label: `#${position.id}` } : null))}
                emptyText={$t('collection.emptyCollection')}
            >
                {#snippet subheader()}
                    {#if collectionEdit.isEditing(activeCollection.id)}
                        <div class="desc-bar">
                            <input
                                class="inline-edit full-width"
                                type="text"
                                bind:value={collectionEdit.draft.description}
                                onblur={collectionEdit.onBlur}
                                onkeydown={collectionEdit.onKeyDown}
                                placeholder={$t('collection.descriptionPlaceholder')}
                                use:autofocus
                            />
                        </div>
                    {:else}
                        <button type="button" class="desc-bar clickable" onclick={(e) => startEditing(activeCollection, e)}>
                            <span class="desc-text" title={$t('collection.clickToEdit')}>{activeCollection.description || $t('collection.addDescription')}</span>
                        </button>
                    {/if}
                {/snippet}
                {#snippet cells(position, index)}
                    <td class="narrow-col idx-cell">{index + 1}</td>
                    <td class="narrow-col id-cell" use:wantIndex={position.id}>{positionIndexMap[position.id] || '?'}</td>
                    <td class="source-cell" title={sources[position.id] ?? ''} use:wantSource={position.id}>{sources[position.id] ?? ''}</td>
                    <td class="actions-col">
                        <span class="item-actions">
                            <button
                                class="icon-btn"
                                onclick={(e) => {
                                    e.stopPropagation();
                                    positionOrder.moveUp(index);
                                }}
                                disabled={index === 0}
                                title={$t('collection.moveUp')}
                            >
                                ▲
                            </button>
                            <button
                                class="icon-btn"
                                onclick={(e) => {
                                    e.stopPropagation();
                                    positionOrder.moveDown(index);
                                }}
                                disabled={index >= collectionPositions.length - 1}
                                title={$t('collection.moveDown')}
                            >
                                ▼
                            </button>
                            <button
                                class="icon-btn delete"
                                onclick={(e) => {
                                    e.stopPropagation();
                                    ((e) => removePositionFromRow(index, e))(e);
                                }}
                                title={$t('collection.removeFromCollection')}
                            >
                                ×
                            </button>
                        </span>
                    </td>
                {/snippet}
            </PanelTable>
        </div>
    {/if}
</section>

<style>
    .collection-panel {
        width: 100%;
        height: 100%;
        background: var(--color-surface);
        box-sizing: border-box;
        outline: none;
        overflow: hidden;
        user-select: none;
        -webkit-user-select: none;
    }
    .collection-panel * {
        user-select: none;
        -webkit-user-select: none;
    }
    .collection-panel input {
        user-select: text;
        -webkit-user-select: text;
    }

    .table-wrapper {
        height: 100%;
        display: flex;
        flex-direction: column;
        min-height: 0;
    }

    .date-cell {
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }

    /* Row states (the rows are PanelTable's elements) */
    .collection-panel :global(tr.in-collection) {
        border-left: 3px solid var(--color-primary);
    }
    .collection-panel :global(tr.current),
    .collection-panel :global(tr.multi-selected) {
        background-color: color-mix(in srgb, var(--color-primary) 16%, var(--color-surface));
    }

    /* Cell styles */
    .name-cell {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        max-width: 0;
    }
    .desc-cell {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        max-width: 0;
    }
    .desc-text {
        color: var(--color-text-muted);
        font-style: italic;
        cursor: pointer;
        font-size: var(--font-size-small);
    }
    .desc-text:hover {
        color: var(--color-text);
    }
    .idx-cell {
        text-align: right;
        color: var(--color-text-muted);
    }
    .id-cell {
        color: var(--color-text-muted);
    }

    .inline-edit {
        width: 100%;
        font-size: var(--font-size-base);
        padding: 1px 4px;
        border: 1px solid var(--color-border);
        outline: none;
        box-sizing: border-box;
    }

    .collection-panel :global(th.toggle-header) {
        color: var(--color-text-muted);
    }
    .toggle-cell {
        text-align: center;
    }
    .toggle-cell input[type='checkbox'] {
        cursor: pointer;
        margin: 0;
        width: 15px;
        height: 15px;
        accent-color: var(--color-primary);
    }

    /* Add row */
    .add-row {
        padding: 4px 8px;
        background: var(--color-surface-alt);
        border-top: 1px solid var(--color-border);
        flex-shrink: 0;
    }
    .add-row {
        display: flex;
        gap: 4px;
    }
    .add-cancel {
        font-size: var(--font-size-small);
        padding: 2px 8px;
    }
    .add-input {
        flex: 1;
        padding: 3px 6px;
        border: 1px solid var(--color-border);
        background: var(--color-surface);
        color: var(--color-text);
        border-radius: 3px;
        font-size: var(--font-size-base);
        outline: none;
        box-sizing: border-box;
    }
    .add-input.desc {
        flex: 1;
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }
    .add-input:focus {
        border-color: var(--color-text-muted);
    }

    /* Header strip (PanelHeader's): a secondary action drawn as NewButton, the primary. */
    .secondary-btn {
        padding: var(--space-1) var(--space-2);
        border: 1px solid var(--color-border);
        border-radius: var(--radius);
        background: var(--color-surface);
        color: var(--color-text);
        font-size: var(--font-size-small);
        cursor: pointer;
    }
    .membership {
        display: inline-flex;
        align-items: center;
        gap: var(--space-1);
        cursor: pointer;
    }

    /* Description bar */
    .source-cell {
        max-width: 24em;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        color: var(--color-text-muted);
    }
    .desc-bar {
        padding: 3px 8px 3px 32px;
        border-bottom: 1px solid var(--color-border);
        flex-shrink: 0;
    }
    /* A <button> (click-to-edit, reachable with Tab and Enter) drawn as the
       plain bar it replaced. */
    .desc-bar.clickable {
        display: block;
        box-sizing: border-box;
        width: 100%;
        margin: 0;
        /* Only the bottom edge, whose colour .desc-bar already gives. */
        border-width: 0 0 1px;
        background: none;
        text-align: left;
        cursor: pointer;
    }
    .desc-bar .desc-text {
        font-size: var(--font-size-small);
    }
    .full-width {
        width: 100%;
    }
</style>
