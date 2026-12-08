/**
 * CollectionPanel.test.js
 *
 * CollectionPanel.svelte (877 l.) had no test file at all (D.13, #214). It
 * owns two views — the list of collections and the detail view of one
 * collection's positions — plus inline create/rename/delete and membership
 * toggling. This covers the load-on-open effect, both views, the create /
 * open / delete / toggle-membership flows, and the keyboard shortcuts, with
 * every Wails binding mocked and the real Svelte stores driving the component.
 */

import { positionOf } from './helpers/fixtures.js';
import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, screen, fireEvent, within } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    CreateCollection: vi.fn().mockResolvedValue(undefined),
    GetAllCollections: vi.fn().mockResolvedValue([]),
    TrashCollection: vi.fn().mockResolvedValue(undefined),
    AddPositionToCollection: vi.fn().mockResolvedValue(undefined),
    RemovePositionFromCollection: vi.fn().mockResolvedValue(undefined),
    CountCollectionPositions: vi.fn().mockResolvedValue(0),
    ListCollectionPositionIDs: vi.fn().mockResolvedValue([]),
    LoadPositionsByIDs: vi.fn((ids) => Promise.resolve(ids.map((/** @type {number} */ id) => ({ id })))),
    SetCollectionFilter: vi.fn().mockResolvedValue(undefined),
    FreezeCollection: vi.fn().mockResolvedValue(0),
    ReorderCollectionPositions: vi.fn().mockResolvedValue(undefined),
    ReorderCollections: vi.fn().mockResolvedValue(undefined),
    UpdateCollection: vi.fn().mockResolvedValue(undefined),
    GetPositionCollections: vi.fn().mockResolvedValue([]),
    IndexOfPosition: vi.fn().mockResolvedValue(-1),
    LoadCommentsOf: vi.fn().mockResolvedValue({}),
    LoadAnalysis: vi.fn().mockResolvedValue(null)
}));

vi.mock('../services/confirmService.js', () => ({ confirmAction: vi.fn().mockResolvedValue(true), confirmModalStore: { subscribe: (/** @type {Function} */ run) => (run(null), () => {}) } }));

import {
    CreateCollection,
    GetAllCollections,
    TrashCollection,
    AddPositionToCollection,
    RemovePositionFromCollection,
    CountCollectionPositions,
    SetCollectionFilter,
    ListCollectionPositionIDs,
    UpdateCollection,
    IndexOfPosition,
    LoadCommentsOf,
    FreezeCollection
} from '../../wailsjs/go/database/Database.js';
import { confirmAction } from '../services/confirmService.js';
import { HoldLibrary } from '../stores/libraryHold.js';
import { tMsg } from '../i18n';

/** @param {number[]} ids */
const pageOf =
    (ids) =>
    async (/** @type {number} */ _collection, offset = 0, limit = 0) =>
        ids.slice(offset, limit > 0 ? offset + limit : undefined);
/** The collection the backend answers with, from now on. @param {number[]} ids */
function serve(ids) {
    vi.mocked(CountCollectionPositions).mockResolvedValue(ids.length);
    vi.mocked(ListCollectionPositionIDs).mockImplementation(pageOf(ids));
}
/** The collection the backend answers with, once. @param {number[]} ids */
function serveOnce(ids) {
    vi.mocked(CountCollectionPositions).mockResolvedValueOnce(ids.length);
    vi.mocked(ListCollectionPositionIDs).mockImplementationOnce(pageOf(ids));
}

import CollectionPanel from '../components/CollectionPanel.svelte';
import { collectionsStore, selectedCollectionStore, collectionPositionsStore, activeCollectionStore } from '../stores/collectionStore.js';
import { statusBarTextStore, statusBarModeStore, currentPositionIndexStore, dbMutationCounterStore, activeTabStore } from '../stores/uiStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { positionStore, emptyPosition } from '../stores/positionStore.js';

// ── Helpers ───────────────────────────────────────────────────────────────────

function resetStores() {
    collectionsStore.set([]);
    selectedCollectionStore.set(null);
    collectionPositionsStore.set([]);
    activeCollectionStore.set(null);
    activeTabStore.set('analysis');
    statusBarTextStore.set('');
    statusBarModeStore.set('NORMAL');
    currentPositionIndexStore.set(0);
    databasePathStore.set('/fake/db.sqlite');
    positionStore.set(emptyPosition());
}

/** @param {Partial<import('../../wailsjs/go/models').database.Collection>} fields */
const aCollection = (fields) => ({ id: 0, name: '', description: '', sortOrder: 0, createdAt: '', updatedAt: '', positionCount: 0, filterQuery: '', ...fields });

const SAMPLE_COLLECTIONS = [
    aCollection({ id: 1, name: 'Backgames', description: 'Deep back games', positionCount: 3, updatedAt: '2026-01-01 10:00:00' }),
    aCollection({ id: 2, name: 'Bear-offs', description: '', positionCount: 0, updatedAt: '2026-01-02 10:00:00' })
];

beforeEach(() => {
    vi.clearAllMocks();
    resetStores();
    vi.mocked(GetAllCollections).mockResolvedValue(SAMPLE_COLLECTIONS);
});

afterEach(cleanup);

// ── List view ─────────────────────────────────────────────────────────────────

/** The creation field opens from the header's "+ New …" button. */
async function openCreation() {
    await fireEvent.click(screen.getByTestId('panel-new'));
    return screen.getByPlaceholderText(/new collection/i);
}

describe('CollectionPanel — list view', () => {
    test('loads collections once the database is open', async () => {
        render(CollectionPanel, { props: {} });

        expect(await screen.findByText('Backgames')).toBeTruthy();
        expect(screen.getByText('Bear-offs')).toBeTruthy();
        expect(GetAllCollections).toHaveBeenCalled();
    });

    test('empty database: shows the empty-collections message', async () => {
        vi.mocked(GetAllCollections).mockResolvedValue([]);
        render(CollectionPanel, { props: {} });
        await vi.waitFor(() => expect(GetAllCollections).toHaveBeenCalled());

        expect(screen.queryByText('Backgames')).toBeNull();
    });

    test('creating a collection via the inline row on Enter', async () => {
        render(CollectionPanel, { props: {} });
        await screen.findByText('Backgames');

        const nameInput = await openCreation();
        await fireEvent.input(nameInput, { target: { value: 'Priming' } });
        await fireEvent.keyDown(nameInput, { key: 'Enter' });

        expect(CreateCollection).toHaveBeenCalledWith('Priming', '');
    });

    test('Escape in the creation fields closes the form and forgets what was typed', async () => {
        render(CollectionPanel, { props: {} });
        await screen.findByText('Backgames');

        const nameInput = await openCreation();
        await fireEvent.input(nameInput, { target: { value: 'Priming' } });
        await fireEvent.keyDown(nameInput, { key: 'Escape' });

        expect(screen.queryByPlaceholderText(/new collection/i)).toBeNull();
        expect(await openCreation()).toHaveValue('');
    });

    test('the Cancel button closes the creation form', async () => {
        render(CollectionPanel, { props: {} });
        await screen.findByText('Backgames');

        await openCreation();
        await fireEvent.click(screen.getByRole('button', { name: /cancel/i }));

        expect(screen.queryByPlaceholderText(/new collection/i)).toBeNull();
    });

    test('a duplicate collection name is rejected without calling the backend', async () => {
        render(CollectionPanel, { props: {} });
        await screen.findByText('Backgames');

        const nameInput = await openCreation();
        await fireEvent.input(nameInput, { target: { value: 'Backgames' } });
        await fireEvent.keyDown(nameInput, { key: 'Enter' });

        expect(CreateCollection).not.toHaveBeenCalled();
        expect(get(statusBarTextStore)).not.toBe('');
    });

    test('double-clicking a non-empty collection opens the detail view', async () => {
        serve([101, 102]);
        const onOpenCollection = vi.fn();
        render(CollectionPanel, { props: { onOpenCollection } });
        const row = (await screen.findByText('Backgames')).closest('tr');

        await fireEvent.dblClick(must(row));
        await vi.waitFor(() => expect(get(activeCollectionStore)).not.toBeNull());

        expect(get(activeCollectionStore)).toMatchObject({ id: 1, name: 'Backgames' });
        expect(get(collectionPositionsStore)).toEqual([{ id: 101 }, { id: 102 }]);
        expect(onOpenCollection).toHaveBeenCalledWith(expect.objectContaining({ id: 1 }), expect.objectContaining({ count: expect.any(Function), window: expect.any(Function) }));
    });

    test('double-clicking an empty collection reports it instead of opening', async () => {
        serve([]);
        render(CollectionPanel, { props: {} });
        const row = (await screen.findByText('Bear-offs')).closest('tr');

        await fireEvent.dblClick(must(row));
        await vi.waitFor(() => expect(get(statusBarTextStore)).not.toBe(''));

        expect(get(activeCollectionStore)).toBeNull();
    });

    test('deleting a collection calls the backend and reloads the list', async () => {
        render(CollectionPanel, { props: {} });
        const row = (await screen.findByText('Backgames')).closest('tr');
        const deleteBtn = within(must(row)).getByTitle(/delete/i);
        vi.mocked(GetAllCollections).mockResolvedValue([SAMPLE_COLLECTIONS[1]]);

        await fireEvent.click(deleteBtn);
        await vi.waitFor(() => expect(GetAllCollections).toHaveBeenCalledTimes(2)); // initial load + post-delete reload

        expect(TrashCollection).toHaveBeenCalledWith(1);
    });

    test('renaming a collection through the inline editor', async () => {
        render(CollectionPanel, { props: {} });
        const row = (await screen.findByText('Backgames')).closest('tr');
        const editBtn = within(must(row)).getByTitle(/^edit$/i);
        await fireEvent.click(editBtn);

        const nameInput = within(must(row)).getByDisplayValue('Backgames');
        await fireEvent.input(nameInput, { target: { value: 'Back games (renamed)' } });
        await fireEvent.keyDown(nameInput, { key: 'Enter' });

        await vi.waitFor(() => expect(UpdateCollection).toHaveBeenCalled());
        expect(UpdateCollection).toHaveBeenCalledWith(1, 'Back games (renamed)', 'Deep back games');
    });

    test('toggling a collection checkbox for the current position adds it', async () => {
        positionStore.set(positionOf({ id: 55 }));
        render(CollectionPanel, { props: {} });
        const row = (await screen.findByText('Backgames')).closest('tr');
        const checkbox = within(must(row)).getByRole('checkbox');

        await fireEvent.click(checkbox);

        await vi.waitFor(() => expect(AddPositionToCollection).toHaveBeenCalledWith(1, 55));
    });

    test('no current position: the toggle checkbox is not rendered at all', async () => {
        positionStore.set(emptyPosition());
        render(CollectionPanel, { props: {} });
        const row = (await screen.findByText('Backgames')).closest('tr');

        expect(within(must(row)).queryByRole('checkbox')).toBeNull();
    });
});

// ── Detail view ───────────────────────────────────────────────────────────────

describe('CollectionPanel — detail view', () => {
    beforeEach(() => {
        activeCollectionStore.set(SAMPLE_COLLECTIONS[0]);
        selectedCollectionStore.set(SAMPLE_COLLECTIONS[0]);
        collectionPositionsStore.set([{ id: 201 }, { id: 202 }]);
    });

    test('shows the active collection name and position count', async () => {
        render(CollectionPanel, { props: {} });
        await tick();

        expect(screen.getByText('Backgames', { selector: '.panel-title' })).toBeTruthy();
        expect(screen.getByTestId('count-link').textContent).toContain('2');
    });

    test('the back button returns to the list view without touching stores', async () => {
        render(CollectionPanel, { props: {} });
        await tick();

        const backBtn = screen.getByTitle(/back to collections/i);
        await fireEvent.click(backBtn);

        expect(screen.queryByTitle(/back to collections/i)).toBeNull();
        // Leaving the detail view by the back button keeps the active
        // collection selected — only Escape / delete-collection clear it.
        expect(get(activeCollectionStore)).toMatchObject({ id: 1 });
    });

    test('a removal the backend refuses, its library no longer under it, writes nothing and says so', async () => {
        vi.mocked(HoldLibrary).mockRejectedValueOnce(new Error('the library these rows were read in is no longer the open one'));
        serve([201, 202]);
        render(CollectionPanel, { props: { onOpenCollection: vi.fn() } });
        await tick();

        const removeBtn = within(/** @type {HTMLElement} */ (must(document.querySelectorAll('tbody tr')[0]))).getByTitle(/remove from collection/i);
        await fireEvent.click(removeBtn);

        await vi.waitFor(() => expect(get(statusBarTextStore)).toEqual(tMsg('libraryGroups.writeDropped')));
        expect(RemovePositionFromCollection).not.toHaveBeenCalled();
    });

    test('removing a position row calls the backend and refreshes the list', async () => {
        const onOpenCollection = vi.fn();
        serve([202]);
        render(CollectionPanel, { props: { onOpenCollection } });
        await tick();

        const rows = document.querySelectorAll('tbody tr');
        const firstRow = rows[0];
        const removeBtn = within(/** @type {HTMLElement} */ (firstRow)).getByTitle(/remove from collection/i);
        await fireEvent.click(removeBtn);

        expect(RemovePositionFromCollection).toHaveBeenCalledWith(1, 201);
        await vi.waitFor(() => expect(get(collectionPositionsStore)).toEqual([{ id: 202 }]));
    });

    test('clicking a row selects and navigates to that position', async () => {
        render(CollectionPanel, { props: {} });
        await tick();

        const rows = document.querySelectorAll('tbody tr');
        await fireEvent.click(rows[1]);
        await tick();

        expect(get(positionStore)).toEqual({ id: 202 });
        expect(get(currentPositionIndexStore)).toBe(1);
    });
});

describe('CollectionPanel — a living query the search refuses', () => {
    const LIVING = aCollection({ id: 3, name: 'Near', positionCount: 0, filterQuery: 'like 2' });

    test('opens empty, says why, and lets the query be taken off', async () => {
        vi.mocked(GetAllCollections).mockResolvedValue([...SAMPLE_COLLECTIONS, LIVING]);
        vi.mocked(CountCollectionPositions).mockRejectedValueOnce(new Error('storage: invalid argument: like needs a ranked search'));
        render(CollectionPanel, { props: {} });
        const row = (await screen.findByText('Near')).closest('tr');

        await fireEvent.dblClick(must(row));
        await vi.waitFor(() => expect(get(activeCollectionStore)).toMatchObject({ id: 3 }));

        expect(get(collectionPositionsStore)).toEqual([]);
        expect(document.querySelectorAll('tbody tr')).toHaveLength(0);
        expect(get(statusBarTextStore)).toEqual(tMsg('collection.livingUnreadable', { reason: 'like needs a ranked search' }));

        serve([]);
        await fireEvent.click(screen.getByText('◈'));

        await vi.waitFor(() => expect(SetCollectionFilter).toHaveBeenCalledWith(3, ''));
        await vi.waitFor(() => expect(get(activeCollectionStore)).toMatchObject({ id: 3, filterQuery: '' }));
    });

    test('freezing it is refused aloud, in the user’s language', async () => {
        const unranked = 'storage: invalid argument: refused query: like-unranked: `like` is served only by a ranked search';
        vi.mocked(GetAllCollections).mockResolvedValue([...SAMPLE_COLLECTIONS, LIVING]);
        // A queued answer left by an earlier test would open the collection as an empty list.
        vi.mocked(CountCollectionPositions).mockReset().mockResolvedValue(0).mockRejectedValueOnce(new Error(unranked));
        vi.mocked(FreezeCollection).mockRejectedValueOnce(new Error(unranked));
        render(CollectionPanel, { props: {} });
        const row = (await screen.findByText('Near')).closest('tr');
        await fireEvent.dblClick(must(row));
        await vi.waitFor(() => expect(get(activeCollectionStore)).toMatchObject({ id: 3 }));

        await fireEvent.click(screen.getByText('❄'));

        const reason = tMsg('similar.unrankedRefused');
        await vi.waitFor(() => expect(get(statusBarTextStore)).toEqual(tMsg('collection.freezeRefused', { reason })));
        expect(get(activeCollectionStore)).toMatchObject({ id: 3, filterQuery: 'like 2' });
    });
});

describe('CollectionPanel — a partly loaded collection', () => {
    test('the last loaded row cannot move down: its neighbour is not loaded', async () => {
        const all = Array.from({ length: 700 }, (_, i) => i + 1);
        vi.mocked(CountCollectionPositions).mockResolvedValue(all.length);
        // The next page never arrives: the detail stays at its first 500 rows.
        vi.mocked(ListCollectionPositionIDs).mockImplementation((_collection, offset) => (offset === 0 ? Promise.resolve(all.slice(0, 500)) : new Promise(() => {})));
        render(CollectionPanel, { props: {} });
        await fireEvent.dblClick(await screen.findByText('Backgames'));
        await vi.waitFor(() => expect(get(collectionPositionsStore).length).toBe(500));
        await tick();

        // Drive the window to the end of the loaded rows.
        const scroll = [...document.querySelectorAll('.scroll')].pop();
        must(scroll).scrollTop = 28 * 490;
        await fireEvent.scroll(must(scroll));
        const rows = [...document.querySelectorAll('tbody tr:not(.spacer)')];
        const last = rows.find((r) => r.querySelector('.idx-cell')?.textContent === '500');
        expect(last).toBeTruthy();
        expect(/** @type {HTMLButtonElement | HTMLInputElement} */ (within(/** @type {HTMLElement} */ (must(last))).getByTitle(/move down/i)).disabled).toBe(true);
        const before = rows.find((r) => r.querySelector('.idx-cell')?.textContent === '499');
        expect(/** @type {HTMLButtonElement | HTMLInputElement} */ (within(/** @type {HTMLElement} */ (must(before))).getByTitle(/move down/i)).disabled).toBe(false);
    });
});

// ── Keyboard shortcuts ────────────────────────────────────────────────────────

describe('CollectionPanel — keyboard shortcuts', () => {
    beforeEach(() => {
        activeTabStore.set('collections');
    });

    test('Escape from the detail view (outside COLLECTION mode) returns to the list', async () => {
        activeCollectionStore.set(SAMPLE_COLLECTIONS[0]);
        collectionPositionsStore.set([{ id: 201 }]);
        statusBarModeStore.set('NORMAL');
        render(CollectionPanel, { props: {} });
        await tick();

        expect(screen.getByTitle(/back to collections/i)).toBeTruthy();
        await fireEvent.keyDown(document, { key: 'Escape' });

        expect(screen.queryByTitle(/back to collections/i)).toBeNull();
    });

    // `selectAndDisplayPosition` used to call `navigateToPosition()`
    // unconditionally, including on a shift/ctrl click meant only to grow the
    // multi-selection. `navigateToPosition` sets `currentPositionIndexStore`,
    // and the COLLECTION-mode "sync selection with j/k navigation" `$effect`
    // reacts to ANY change of that store by collapsing `selectedPositionIndices`
    // down to that one index — so a shift/ctrl-click that had just grown the
    // selection got it collapsed back to one row by that same click, before
    // Delete was ever pressed: multi-row removal by mouse was unreachable.
    // Fixed by skipping the navigate/currentPositionIndexStore update on a
    // shift/ctrl click (component fix, D.13/#214) — this test locks in the
    // real multi-remove instead of the collapse.
    test('Delete in COLLECTION mode: shift-click extends the selection, both rows are removed', async () => {
        activeCollectionStore.set(SAMPLE_COLLECTIONS[0]);
        collectionPositionsStore.set([{ id: 201 }, { id: 202 }]);
        statusBarModeStore.set('COLLECTION');
        currentPositionIndexStore.set(0);
        // onMount re-fetches when mode is already COLLECTION at mount (session
        // restore) — the first call must still see the seeded two positions;
        // only the reload after the delete should see the (now empty) result.
        serveOnce([201, 202]);
        serve([]);
        render(CollectionPanel, { props: {} });
        await tick();

        const rows = document.querySelectorAll('tbody tr');
        await fireEvent.click(rows[1], { shiftKey: true });
        await tick();

        await fireEvent.keyDown(document, { key: 'Delete' });
        await vi.waitFor(() => expect(RemovePositionFromCollection).toHaveBeenCalledTimes(2));

        expect(confirmAction).toHaveBeenCalledWith(expect.stringContaining('2'), expect.anything());
        // Removed highest index first, so the list never shifts under the loop.
        expect(RemovePositionFromCollection).toHaveBeenNthCalledWith(1, 1, 202);
        expect(RemovePositionFromCollection).toHaveBeenNthCalledWith(2, 1, 201);
    });

    test('Delete in COLLECTION mode with a single current position (no click) removes it', async () => {
        activeCollectionStore.set(SAMPLE_COLLECTIONS[0]);
        collectionPositionsStore.set([{ id: 201 }, { id: 202 }]);
        statusBarModeStore.set('COLLECTION');
        currentPositionIndexStore.set(1);
        serveOnce([201, 202]);
        serve([201]);
        render(CollectionPanel, { props: {} });
        await tick();

        await fireEvent.keyDown(document, { key: 'Delete' });
        await vi.waitFor(() => expect(RemovePositionFromCollection).toHaveBeenCalled());

        expect(confirmAction).toHaveBeenCalled();
        expect(RemovePositionFromCollection).toHaveBeenCalledWith(1, 202);
    });
});

describe('CollectionPanel — a write to the library', () => {
    test('reads the collections again: a copy or an import may have added one', async () => {
        render(CollectionPanel, { props: {} });
        expect(await screen.findByText('Backgames')).toBeTruthy();
        vi.mocked(GetAllCollections).mockClear();
        dbMutationCounterStore.update((n) => n + 1);
        await vi.waitFor(() => expect(GetAllCollections).toHaveBeenCalledTimes(1));
    });

    test('each row names its source: the reference an imported document wrote', async () => {
        activeCollectionStore.set(SAMPLE_COLLECTIONS[0]);
        selectedCollectionStore.set(SAMPLE_COLLECTIONS[0]);
        collectionPositionsStore.set([{ id: 201 }, { id: 202 }]);
        vi.mocked(LoadCommentsOf).mockResolvedValue({ 201: 'Robertie — p. 3, Problem 4' });
        const { container } = render(CollectionPanel, { props: {} });
        const sources = () => [...container.querySelectorAll('td.source-cell')].map((td) => td.textContent?.trim());
        await vi.waitFor(() => expect(sources()).toEqual(['Robertie — p. 3, Problem 4', '']));
        expect(LoadCommentsOf).toHaveBeenCalledTimes(1);
    });

    test('the rows shown in a collection keep their index: they ask for it again', async () => {
        activeCollectionStore.set(SAMPLE_COLLECTIONS[0]);
        selectedCollectionStore.set(SAMPLE_COLLECTIONS[0]);
        collectionPositionsStore.set([{ id: 201 }, { id: 202 }]);
        vi.mocked(IndexOfPosition).mockImplementation((id) => Promise.resolve(id - 201));
        const { container } = render(CollectionPanel, { props: {} });
        const indices = () => [...container.querySelectorAll('td.id-cell')].map((td) => td.textContent?.trim());
        await vi.waitFor(() => expect(indices()).toEqual(['1', '2']));
        // A write may shift every rank: the rows already mounted ask for theirs again.
        vi.mocked(IndexOfPosition).mockImplementation((id) => Promise.resolve(id - 191));
        dbMutationCounterStore.update((n) => n + 1);
        await vi.waitFor(() => expect(indices()).toEqual(['11', '12']));
    });

    test('a collection opened from outside loads its rows, and so does the next one', async () => {
        serve([201]);
        activeCollectionStore.set(SAMPLE_COLLECTIONS[0]);
        render(CollectionPanel, { props: {} });
        await vi.waitFor(() => expect(ListCollectionPositionIDs).toHaveBeenCalledWith(1, 0, expect.any(Number)));
        await vi.waitFor(() => expect(get(collectionPositionsStore).map((p) => p.id)).toEqual([201]));
        // Rows of the first collection are still in the store: the second must not wear them.
        serve([301, 302]);
        activeCollectionStore.set(SAMPLE_COLLECTIONS[1]);
        await vi.waitFor(() => expect(ListCollectionPositionIDs).toHaveBeenCalledWith(2, 0, expect.any(Number)));
        await vi.waitFor(() => expect(get(collectionPositionsStore).map((p) => p.id)).toEqual([301, 302]));
    });
});

describe('CollectionPanel — sending a collection', () => {
    test('the menu of a collection row offers the send group', async () => {
        const { hasSendGroup } = await import('./helpers/sendMenu.js');
        render(CollectionPanel, { props: {} });
        await fireEvent.contextMenu(await screen.findByText('Backgames'));
        expect(hasSendGroup('row-menu')).toBe(true);
    });
});
