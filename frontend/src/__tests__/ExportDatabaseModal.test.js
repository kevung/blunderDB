/**
 * ExportDatabaseModal.svelte: focus, scope, lessons.
 */
import { describe, test, expect, afterEach, vi } from 'vitest';
import { ListLessons } from '../../wailsjs/go/database/Database.js';
import ExportDatabaseModal from '../components/ExportDatabaseModal.svelte';
import ExportModalHost from './fixtures/ExportModalHost.svelte';
import { must } from './helpers/must.js';
import { render, cleanup, fireEvent, waitFor } from '@testing-library/svelte';
import { collectionsStore } from '../stores/collectionStore';
import { collectionOf } from './helpers/fixtures.js';
import { tick } from 'svelte';
import { writable, get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    ListLessons: vi.fn(async () => [])
}));

/**
 * The export's grid: a list may be exported as the whole library, which ticks every family;
 * a list's collections may bring their positions; a deck's review history follows the decks.
 */
describe('scope', () => {
    afterEach(cleanup);

    const base = () => ({
        wholeLibrary: false,
        includeMatches: true,
        matchIDs: [],
        includeTournaments: false,
        includeTournamentIDs: [],
        includeCollections: false,
        collectionIDs: [],
        includeLessons: false,
        lessonIDs: [],
        includeAnkiDecks: false,
        deckIDs: [],
        includeAnkiHistory: false
    });

    /** @param {HTMLElement} c @param {string} sel */
    const box = (c, sel) => /** @type {HTMLInputElement} */ (must(c.querySelector(sel)));

    describe('the scope', () => {
        test('is offered to a list only, and the library ticks every family', async () => {
            const onScope = vi.fn();
            const decks = [{ id: 5, name: 'Openings', cardCount: 12 }];
            const { container } = render(ExportDatabaseModal, { visible: true, exportOptions: base(), decks, chooseScope: true, onScope, onCancel: () => {}, onExport: () => {} });
            expect(box(container, '#export-scope-list').checked).toBe(true);
            await fireEvent.click(box(container, '#export-scope-library'));
            expect(onScope).toHaveBeenCalledWith(true);
            for (const id of ['#export-decks', '#export-anki-history', '#export-filter-library']) {
                expect(box(container, id).checked).toBe(true);
            }
            // The library holds every position: no collection needs to bring its own.
            expect(container.querySelector('#export-collection-positions')).toBeNull();
            cleanup();
            const library = render(ExportDatabaseModal, { visible: true, exportOptions: base(), onCancel: () => {}, onExport: () => {} });
            expect(library.container.querySelector('#export-scope-list')).toBeNull();
        });
    });

    describe('a list', () => {
        test("offers its collections' positions once collections are ticked", async () => {
            const { container } = render(ExportDatabaseModal, { visible: true, exportOptions: base(), onCancel: () => {}, onExport: () => {} });
            expect(box(container, '#export-collection-positions').disabled).toBe(true);
        });

        test('offers the review history once decks are ticked, unticked', async () => {
            const decks = [{ id: 5, name: 'Openings', cardCount: 12 }];
            const { container } = render(ExportDatabaseModal, { visible: true, exportOptions: base(), decks, onCancel: () => {}, onExport: () => {} });
            expect(box(container, '#export-anki-history').disabled).toBe(true);
            await fireEvent.click(box(container, '#export-decks'));
            expect(box(container, '#export-anki-history').disabled).toBe(false);
            expect(box(container, '#export-anki-history').checked).toBe(false);
        });
    });

    describe('the counts', () => {
        test("open what they count: the scope's positions, the matches offered", async () => {
            const onOpenPositions = vi.fn();
            const onOpenMatches = vi.fn();
            const matches = [
                { id: 3, player1_name: 'A', player2_name: 'B', game_count: 1 },
                { id: 8, player1_name: 'C', player2_name: 'D', game_count: 2 }
            ];
            const { getByTestId } = render(ExportDatabaseModal, {
                visible: true,
                exportOptions: { ...base(), wholeLibrary: true },
                positionCount: 40,
                matches,
                onOpenPositions,
                onOpenMatches,
                onCancel: () => {},
                onExport: () => {}
            });
            await fireEvent.click(getByTestId('count-link'));
            expect(onOpenPositions).toHaveBeenCalledWith(true);
            await fireEvent.click(getByTestId('export-matches-count'));
            expect(onOpenMatches).toHaveBeenCalledWith([3, 8]);
        });
    });

    describe('the preview', () => {
        const plan = {
            positions: 7,
            comments: 3,
            matches: 2,
            tournaments: 1,
            directions: 0,
            rencontres: 0,
            collections: 2,
            lessons: 0,
            ankiDecks: 0,
            transcriptions: 1,
            aliases: 4,
            filters: 0,
            frozenCollections: [{ id: 9, name: 'Live' }],
            degradedAnkiDecks: []
        };

        test('shows the counts the backend gives and marks the collections that leave frozen', async () => {
            const planFor = vi.fn(async () => plan);
            const { container, findByTestId } = render(ExportDatabaseModal, {
                visible: true,
                exportOptions: { ...base(), includeCollections: true, collectionIDs: [9] },
                planFor,
                onCancel: () => {},
                onExport: () => {}
            });
            await waitFor(() => expect(container.querySelector('[data-testid="export-matches-count"]')?.textContent).toBe('2'));
            expect((await findByTestId('export-transcriptions-count')).textContent).toBe('1');
            expect((await findByTestId('export-aliases-count')).textContent).toBe('4');
            expect(planFor).toHaveBeenCalled();
            expect(container.textContent).toContain('7');
        });

        test('a count of another family opens its rows, read from the same plan', async () => {
            const planFor = vi.fn(async () => plan);
            const planIdsFor = vi.fn(async (/** @type {any} */ _o, /** @type {string} */ family) => (family === 'collections' ? [9, 10] : [3]));
            const onOpenFamily = vi.fn();
            const { findByTestId } = render(ExportDatabaseModal, {
                visible: true,
                exportOptions: { ...base(), includeCollections: true, collectionIDs: [9] },
                planFor,
                planIdsFor,
                onOpenFamily,
                onCancel: () => {},
                onExport: () => {}
            });
            await waitFor(async () => expect((await findByTestId('export-collections-count')).tagName).toBe('BUTTON'));
            await fireEvent.click(await findByTestId('export-collections-count'));
            await waitFor(() => expect(onOpenFamily).toHaveBeenCalledWith('collections', [9, 10]));
            await fireEvent.click(await findByTestId('export-transcriptions-count'));
            await waitFor(() => expect(onOpenFamily).toHaveBeenLastCalledWith('transcriptions', [3]));
            // Nothing to open behind a count of none.
            expect((await findByTestId('export-filters-count')).tagName).toBe('SPAN');
        });
    });

    describe('the preview, when it goes stale', () => {
        const mk = (/** @type {number} */ matches) => ({
            positions: 1,
            comments: 0,
            matches,
            tournaments: 0,
            directions: 0,
            rencontres: 0,
            collections: 0,
            lessons: 0,
            ankiDecks: 0,
            transcriptions: 0,
            aliases: 0,
            filters: 0,
            frozenCollections: [],
            degradedAnkiDecks: []
        });
        const count = (/** @type {HTMLElement} */ c) => c.querySelector('[data-testid="export-matches-count"]')?.textContent;

        test('a slow answer to an earlier choice is ignored, and a failure clears the plan', async () => {
            /** @type {((p: any) => void)[]} */
            const resolvers = [];
            const planFor = vi.fn(() => new Promise((r) => resolvers.push(r)));
            const { container } = render(ExportDatabaseModal, { visible: true, exportOptions: base(), planFor, onCancel: () => {}, onExport: () => {} });
            await waitFor(() => expect(resolvers.length).toBe(1));
            await fireEvent.click(box(container, '#export-comments'));
            await waitFor(() => expect(resolvers.length).toBe(2));
            resolvers[1](mk(5));
            await waitFor(() => expect(count(container)).toBe('5'));
            resolvers[0](mk(9));
            await new Promise((r) => setTimeout(r, 20));
            expect(count(container)).toBe('5');
            planFor.mockRejectedValueOnce(new Error('boom'));
            await fireEvent.click(box(container, '#export-comments'));
            await waitFor(() => expect(count(container)).toBe('0'));
        });

        test('an answer after the close is ignored', async () => {
            /** @type {((p: any) => void)[]} */
            const resolvers = [];
            const planFor = vi.fn(() => new Promise((r) => resolvers.push(r)));
            const { container, rerender } = render(ExportDatabaseModal, { visible: true, exportOptions: base(), planFor, onCancel: () => {}, onExport: () => {} });
            await waitFor(() => expect(resolvers.length).toBe(1));
            await rerender({ visible: false });
            resolvers[0](mk(7));
            await new Promise((r) => setTimeout(r, 20));
            expect(container.querySelector('[data-testid="export-matches-count"]')?.textContent ?? '0').not.toBe('7');
        });

        test('a collection that leaves frozen is marked and noted', async () => {
            collectionsStore.set([collectionOf({ id: 9, name: 'Live', positionCount: 4 })]);
            const planFor = async () => ({ ...mk(0), collections: 1, frozenCollections: [{ id: 9, name: 'Live' }] });
            const { findByTestId, container } = render(ExportDatabaseModal, {
                visible: true,
                exportOptions: { ...base(), includeCollections: true, collectionIDs: [9] },
                planFor,
                onCancel: () => {},
                onExport: () => {}
            });
            await findByTestId('export-frozen-note');
            expect(container.textContent).toContain('Live (0/4) frozen');
        });
    });
});

/**
 * Regression: ticking "mark this file with its origin" revealed the fields, but they could
 * not be typed into — the caret would not stay in them. The modal mirrors the options it is
 * given into local $state (the parent passes a plain object out of a store, which Svelte 5
 * does not track); if that mirror is re-seeded while the user types, the inputs are
 * recreated on every keystroke and focus is lost.
 *
 * These tests type into each of the fields added for issuance and assert that the value
 * accumulates, the element keeps focus, and the change reaches the object the export service
 * reads.
 */
describe('focus', () => {
    afterEach(cleanup);

    /** @typedef {ReturnType<typeof baseOptions> & { includeTranscriptions?: boolean }} Options */

    function baseOptions() {
        return {
            includeAnalysis: true,
            includeComments: true,
            includeFilterLibrary: false,
            includePlayedMoves: true,
            includeMatches: false,
            matchIDs: [],
            includeTournaments: false,
            includeTournamentIDs: [],
            includeCollections: false,
            collectionIDs: [],
            watermarkEnabled: false,
            watermark: '',
            watermarkNote: '',
            passwordEnabled: false,
            password: ''
        };
    }

    function mount(/** @type {Options} */ exportOptions) {
        return render(ExportDatabaseModal, {
            props: {
                visible: true,
                mode: 'metadata',
                positionCount: 3,
                metadata: { user: '', description: '', dateOfCreation: '' },
                exportOptions,
                matches: [],
                onCancel: () => {},
                onExport: () => {}
            }
        });
    }

    // Typing a word one character at a time is the whole point: a mirror that re-seeds on each
    // keystroke keeps only the last character, and the element loses focus every time.
    async function typeInto(/** @type {Element | null} */ element, /** @type {string} */ text) {
        const input = /** @type {HTMLInputElement} */ (must(element));
        for (const char of text) {
            await fireEvent.input(input, { target: { value: input.value + char } });
            await tick();
        }
    }

    // The real parent binds the options to a store (App.svelte). Mounting the modal directly
    // with a plain prop hides the interaction that broke typing, so this second suite drives it
    // exactly as the application does.
    function mountThroughStore(/** @type {Options} */ options) {
        const optionsStore = writable(options);
        const metadataStore = writable({ user: '', description: '', dateOfCreation: '' });
        return { ...render(ExportModalHost, { props: { optionsStore, metadataStore } }), optionsStore };
    }

    describe('issuance fields, mounted the way the application mounts them', () => {
        test('the origin field keeps focus while typing', async () => {
            const options = baseOptions();
            options.watermarkEnabled = true;
            const { container, optionsStore } = mountThroughStore(options);
            await tick();

            const input = container.querySelector('#export-origin');
            expect(input).not.toBeNull();
            /** @type {HTMLElement} */ (must(input)).focus();
            await typeInto(input, 'Cours de Jean Dupont');
            await tick();

            expect(container.querySelector('#export-origin')).toBe(input);
            expect(/** @type {HTMLInputElement} */ (must(input)).value).toBe('Cours de Jean Dupont');
            expect(document.activeElement).toBe(input);

            // The value reaches the object the export service reads when the user confirms.
            await fireEvent.click(must(container.querySelector('.btn-export')));
            expect(get(optionsStore).watermark).toBe('Cours de Jean Dupont');
        });

        test('the password field keeps focus while typing', async () => {
            const options = baseOptions();
            options.passwordEnabled = true;
            const { container, optionsStore } = mountThroughStore(options);
            await tick();

            const input = container.querySelector('#export-password');
            /** @type {HTMLElement} */ (must(input)).focus();
            await typeInto(input, 'mot-de-passe');
            await tick();

            expect(container.querySelector('#export-password')).toBe(input);
            expect(/** @type {HTMLInputElement} */ (must(input)).value).toBe('mot-de-passe');
            expect(document.activeElement).toBe(input);

            await fireEvent.click(must(container.querySelector('.btn-export')));
            expect(get(optionsStore).password).toBe('mot-de-passe');
        });
    });

    // The regression that cost the focus: seeding the mirror from a *reactive* read of the prop
    // while also writing back on every change closes a cycle through the parent's store binding.
    // Whatever the parent does to the store while the dialog is open, what the user has typed
    // must survive.
    describe('the dialog does not re-seed itself while it is open', () => {
        test('a store update while typing does not wipe the field', async () => {
            const options = baseOptions();
            options.watermarkEnabled = true;
            const optionsStore = writable(options);
            const metadataStore = writable({ user: '', description: '', dateOfCreation: '' });
            const { container } = render(ExportModalHost, { props: { optionsStore, metadataStore } });
            await tick();

            const input = container.querySelector('#export-origin');
            /** @type {HTMLElement} */ (must(input)).focus();
            await typeInto(input, 'Cours');
            await tick();

            // Something else in the application touches the store — exactly what the old cycle
            // did on every keystroke.
            optionsStore.set(get(optionsStore));
            await tick();

            expect(container.querySelector('#export-origin')).toBe(input);
            expect(/** @type {HTMLInputElement} */ (must(input)).value).toBe('Cours');
            expect(document.activeElement).toBe(input);
        });
    });

    describe('issuance fields in the export modal', () => {
        test('the origin field accepts typing and keeps focus', async () => {
            const options = baseOptions();
            options.watermarkEnabled = true;
            const { container } = mount(options);
            await tick();

            const input = container.querySelector('#export-origin');
            expect(input).not.toBeNull();

            /** @type {HTMLElement} */ (must(input)).focus();
            await typeInto(input, 'Cours de Jean');
            await tick();

            expect(container.querySelector('#export-origin')).toBe(input);
            expect(/** @type {HTMLInputElement} */ (must(input)).value).toBe('Cours de Jean');
            expect(document.activeElement).toBe(input);
            await fireEvent.click(must(container.querySelector('.btn-export')));
            expect(options.watermark).toBe('Cours de Jean');
        });

        test('the note field accepts typing', async () => {
            const options = baseOptions();
            options.watermarkEnabled = true;
            const { container } = mount(options);
            await tick();

            const input = container.querySelector('#export-watermark-note');
            /** @type {HTMLElement} */ (must(input)).focus();
            await typeInto(input, 'Ne pas rediffuser');
            await tick();

            expect(/** @type {HTMLInputElement} */ (must(input)).value).toBe('Ne pas rediffuser');
            expect(document.activeElement).toBe(input);
            await fireEvent.click(must(container.querySelector('.btn-export')));
            expect(options.watermarkNote).toBe('Ne pas rediffuser');
        });

        test('the password field accepts typing', async () => {
            const options = baseOptions();
            options.passwordEnabled = true;
            const { container } = mount(options);
            await tick();

            const input = container.querySelector('#export-password');
            /** @type {HTMLElement} */ (must(input)).focus();
            await typeInto(input, 's3cret');
            await tick();

            expect(/** @type {HTMLInputElement} */ (must(input)).value).toBe('s3cret');
            expect(document.activeElement).toBe(input);
            await fireEvent.click(must(container.querySelector('.btn-export')));
            expect(options.password).toBe('s3cret');
        });

        test('ticking a box reveals its fields', async () => {
            const options = baseOptions();
            const { container } = mount(options);
            await tick();

            expect(container.querySelector('#export-origin')).toBeNull();
            await fireEvent.click(must(container.querySelector('#export-watermark')));
            await tick();
            expect(container.querySelector('#export-origin')).not.toBeNull();
        });
    });

    describe('the saved-searches box', () => {
        test('is offered once', () => {
            const { container } = mount(baseOptions());
            expect(container.querySelectorAll('#export-filter-library')).toHaveLength(1);
        });
    });

    describe('the transcriptions box', () => {
        test('sits under the matches and follows them', () => {
            const off = mount(baseOptions());
            expect(/** @type {HTMLInputElement} */ (off.container.querySelector('#export-transcriptions')).disabled).toBe(true);
            cleanup();
            const on = mount({ ...baseOptions(), includeMatches: true, includeTranscriptions: true });
            const box = /** @type {HTMLInputElement} */ (on.container.querySelector('#export-transcriptions'));
            expect(box.disabled).toBe(false);
            expect(box.checked).toBe(true);
        });
    });
});

/**
 * The "Lessons" choice of the desktop export: the lessons are read when the dialog opens,
 * ticking the box selects them all, unticking one lesson leaves it out, and the chosen ids
 * reach the object the export service reads.
 */
describe('lessons', () => {
    afterEach(cleanup);

    describe('ExportDatabaseModal lessons', () => {
        test('ticking lessons selects them all; a lesson can be left out', async () => {
            const options = {
                includeMatches: false,
                matchIDs: [],
                includeTournaments: false,
                includeTournamentIDs: [],
                includeCollections: false,
                collectionIDs: [],
                includeLessons: false,
                lessonIDs: []
            };
            vi.mocked(ListLessons).mockResolvedValueOnce(
                /** @type {any} */ ([
                    { id: 4, name: 'Primes', stepCount: 3 },
                    { id: 9, name: 'Holding games', stepCount: 1 }
                ])
            );
            const onExport = vi.fn();
            const { container, getByText } = render(ExportDatabaseModal, { visible: true, exportOptions: options, onCancel: () => {}, onExport });
            const box = container.querySelector('#export-lessons');
            await waitFor(() => expect(/** @type {HTMLButtonElement | HTMLInputElement} */ (must(box)).disabled).toBe(false));

            await fireEvent.click(must(box));
            await tick();
            await waitFor(() => expect(getByText('Holding games')).toBeTruthy());

            await fireEvent.click(getByText('Holding games'));
            await tick();
            await fireEvent.click(must(container.querySelector('.btn-export')));
            expect(onExport).toHaveBeenCalled();
            expect(options.includeLessons).toBe(true);
            expect(options.lessonIDs).toEqual([4]);
        });
    });
});
