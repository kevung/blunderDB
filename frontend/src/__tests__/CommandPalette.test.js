import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import fr from '../i18n/locales/fr.json';
import en from '../i18n/locales/en.json';
import de from '../i18n/locales/de.json';
import el from '../i18n/locales/el.json';
import es from '../i18n/locales/es.json';
import fi from '../i18n/locales/fi.json';
import it from '../i18n/locales/it.json';
import ja from '../i18n/locales/ja.json';
import ru from '../i18n/locales/ru.json';
import CommandPalette from '../components/CommandPalette.svelte';
import { COMMANDS } from '../commandVocabulary.js';
import { TABS } from '../services/tabCatalog.js';
import { buildPaletteItems, rankPaletteItems, commandLabelKey } from '../services/commandPalette.js';
import { translate } from '../i18n';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';
import { handleKeyDown } from '../services/keyboardService.js';
import { activeTabStore, commandPaletteOpenStore, matchOpenRequestStore, commandTextStore, showCommandInputStore } from '../stores/uiStore.js';
import { databasePathStore } from '../stores/databaseStore.js';

vi.mock('../../wailsjs/go/database/Database.js', async (importOriginal) => ({
    ...(await importOriginal()),
    GetAllMatches: vi.fn(() => Promise.resolve([{ id: 5, player1_name: 'Alice', player2_name: 'Bob', match_length: 7, match_date: '2026-01-15', tournament_name: 'Open de Lyon' }])),
    LoadFilters: vi.fn(() => Promise.resolve([{ id: 1, name: 'Blitz ratés', command: 's gt:blitz', pinned: true }]))
}));
vi.mock('../services/importService.js', () => ({
    importDatabase: vi.fn(),
    importPosition: vi.fn(),
    importFolder: vi.fn(),
    pastePosition: vi.fn()
}));

/**
 * commandPalette.test.js — what the palette lists and how it ranks it (#287).
 *
 * The palette owns no list: commands come from commandVocabulary.js, tabs from
 * tabCatalog.js, filters from the library, matches from GetAllMatches. These
 * tests hold the two promises that follow from it — every command of the
 * vocabulary is reachable, by its name and by each of its aliases, and has a
 * description in the nine locales.
 */
describe('a', () => {
    const LOCALES = { fr, en, de, el, es, fi, it, ja, ru };

    const MATCHES = [
        { id: 1, player1_name: 'Alice', player2_name: 'Bob', match_length: 7, match_date: '2026-01-15', tournament_name: 'Open de Lyon' },
        { id: 2, player1_name: 'Carla', player2_name: 'Dimitri', match_length: 11, match_date: '2026-03-02', event: 'Monte-Carlo' }
    ];
    const FILTERS = [
        { id: 10, name: 'Blitz ratés', command: 's gt:blitz E>100', pinned: false },
        { id: 11, name: 'Courses serrées', command: 's nc w45,55', pinned: true }
    ];

    const items = buildPaletteItems({ translate, matches: MATCHES, filters: FILTERS });
    const first = (/** @type {string} */ query) => rankPaletteItems(items, query)[0]?.item;

    describe('every command of the vocabulary is reachable in the palette', () => {
        for (const cmd of COMMANDS) {
            test(`${cmd.name}`, () => {
                expect(items.some((i) => i.id === `command:${cmd.name}`)).toBe(true);
                for (const form of [cmd.name, ...cmd.aliases]) {
                    expect(first(form)?.id, `typing "${form}" should put ${cmd.name} first`).toBe(`command:${cmd.name}`);
                }
            });
        }

        test('each has a description in the nine locales', () => {
            for (const [lang, messages] of Object.entries(LOCALES)) {
                for (const cmd of COMMANDS) {
                    const leaf = /** @type {any} */ (messages).palette?.cmd?.[cmd.name];
                    expect(typeof leaf === 'string' && leaf.length > 0, `${lang}: missing ${commandLabelKey(cmd.name)}`).toBe(true);
                }
            }
        });

        test('the locales describe no command the vocabulary has dropped', () => {
            const names = new Set(COMMANDS.map((c) => c.name));
            for (const [lang, messages] of Object.entries(LOCALES)) {
                for (const name of Object.keys(messages.palette.cmd)) expect(names.has(name), `${lang}: palette.cmd.${name}`).toBe(true);
            }
        });
    });

    describe('the other sources', () => {
        test('every tab of the tabbed panel is listed', () => {
            for (const tab of TABS) expect(items.some((i) => i.id === `tab:${tab.id}`)).toBe(true);
        });

        test('a match is found by a player, approximately, and by its tournament', () => {
            expect(first('dimtri')?.id).toBe('match:2');
            expect(first('lyon')?.id).toBe('match:1');
        });

        test('a saved filter is found by its name, accents folded', () => {
            expect(first('blitz rates')?.id).toBe('filter:10');
        });

        test('a description finds its command: "scores" is the score map', () => {
            const fr = buildPaletteItems({ translate: (key) => key.split('.').reduce((/** @type {any} */ o, k) => o?.[k], /** @type {any} */ (LOCALES).fr) ?? key });
            const hit = rankPaletteItems(fr, 'carte scores')[0]?.item;
            expect(hit?.id).toBe('command:sm');
            // The example manuel.rst gives, verbatim.
            expect(rankPaletteItems(fr, 'crsc')[0]?.item.id).toBe('command:sm');
        });

        test('at rest, pinned filters come first and matches last, newest first', () => {
            const resting = rankPaletteItems(items, '', 500).map((r) => r.item.id);
            expect(resting[0]).toBe('filter:11');
            expect(resting.slice(-2)).toEqual(['match:2', 'match:1']);
        });

        test('a query nothing matches returns nothing', () => {
            expect(rankPaletteItems(items, 'zzzzqqq')).toEqual([]);
        });
    });
});

/**
 * CommandPalette.render.test.js — the palette mounted, driven by the keyboard
 * the way the app drives it (#287).
 *
 * The global dispatcher is registered on window BEFORE the component is
 * rendered, as App.svelte does (its onMount runs after the children mount, but
 * the escape registry listens in capture): a keyboard test that registers it
 * afterwards hides the ordering bugs #414 was about.
 */
describe('b', () => {
    async function settle() {
        for (let i = 0; i < 4; i++) {
            await new Promise((r) => setTimeout(r, 0));
            await tick();
        }
    }

    /** @param {string} key @param {KeyboardEventInit} [init] */
    function pressOnWindow(key, init = {}) {
        const target = document.activeElement || document.body;
        target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init }));
    }

    function input() {
        return /** @type {HTMLInputElement} */ (document.querySelector('.palette-input'));
    }

    function options() {
        return [...document.querySelectorAll('[role="option"]')];
    }

    beforeEach(() => {
        window.addEventListener('keydown', handleKeyDown);
        databasePathStore.set('/tmp/test.db');
        activeTabStore.set('analysis');
        commandPaletteOpenStore.set(false);
        matchOpenRequestStore.set(null);
    });

    afterEach(() => {
        window.removeEventListener('keydown', handleKeyDown);
        cleanup();
        commandPaletteOpenStore.set(false);
        showCommandInputStore.set(false);
        commandTextStore.set('');
        databasePathStore.set('');
    });

    describe('the command palette', () => {
        test('Ctrl+Maj+P opens it with the field focused, and does not open the comments', async () => {
            render(CommandPalette);
            pressOnWindow('P', { ctrlKey: true, shiftKey: true });
            await settle();
            expect(document.querySelector('[data-testid="command-palette"]')).toBeTruthy();
            expect(document.activeElement).toBe(input());
            expect(get(activeTabStore)).toBe('analysis');
            // At rest it lists the pinned filter first, then the tabs and commands.
            expect(options()[0].textContent).toContain('Blitz ratés');
        });

        test('Ctrl+K is still the Anki tab, not the palette', async () => {
            render(CommandPalette);
            pressOnWindow('k', { ctrlKey: true });
            await settle();
            expect(get(commandPaletteOpenStore)).toBe(false);
            expect(get(activeTabStore)).toBe('anki');
        });

        test('typing ranks approximately, arrows move, Enter runs the choice', async () => {
            render(CommandPalette);
            commandPaletteOpenStore.set(true);
            await settle();
            await fireEvent.input(input(), { target: { value: 'anki' } });
            await tick();
            expect(options()[0].textContent).toContain('Anki');
            expect(options()[0].getAttribute('aria-selected')).toBe('true');
            // "a" alone matches more than one entry: the arrows have somewhere to go.
            await fireEvent.input(input(), { target: { value: 'a' } });
            await tick();
            expect(options().length).toBeGreaterThan(1);

            await fireEvent.keyDown(input(), { key: 'ArrowDown' });
            await tick();
            expect(options()[1].getAttribute('aria-selected')).toBe('true');
            await fireEvent.keyDown(input(), { key: 'ArrowUp' });
            await tick();
            expect(options()[0].getAttribute('aria-selected')).toBe('true');

            await fireEvent.input(input(), { target: { value: 'anki' } });
            await tick();
            await fireEvent.keyDown(input(), { key: 'Enter' });
            await settle();
            expect(get(commandPaletteOpenStore)).toBe(false);
            expect(get(activeTabStore)).toBe('anki');
        });

        test('a match is found by its player and opened through the match panel', async () => {
            render(CommandPalette);
            commandPaletteOpenStore.set(true);
            await settle();
            await fireEvent.input(input(), { target: { value: 'alce bob' } });
            await tick();
            expect(options()[0].textContent).toContain('Alice – Bob');
            await fireEvent.keyDown(input(), { key: 'Enter' });
            await settle();
            expect(get(matchOpenRequestStore)).toBe(5);
            expect(get(activeTabStore)).toBe('matches');
        });

        test('a search command opens the command line with the command written', async () => {
            render(CommandPalette);
            commandPaletteOpenStore.set(true);
            await settle();
            await fireEvent.input(input(), { target: { value: 's' } });
            await tick();
            await fireEvent.keyDown(input(), { key: 'Enter' });
            await settle();
            expect(get(showCommandInputStore)).toBe(true);
            expect(get(commandTextStore)).toBe('s ');
        });

        test('Escape closes it before anything else sees the key', async () => {
            render(CommandPalette);
            commandPaletteOpenStore.set(true);
            await settle();
            pressOnWindow('Escape');
            await settle();
            expect(get(commandPaletteOpenStore)).toBe(false);
            expect(document.querySelector('[data-testid="command-palette"]')).toBeNull();
        });

        test('Ctrl+Maj+P again closes it, from inside its own field', async () => {
            render(CommandPalette);
            commandPaletteOpenStore.set(true);
            await settle();
            pressOnWindow('P', { ctrlKey: true, shiftKey: true });
            await settle();
            expect(get(commandPaletteOpenStore)).toBe(false);
        });

        test('a query that matches nothing says so', async () => {
            render(CommandPalette);
            commandPaletteOpenStore.set(true);
            await settle();
            await fireEvent.input(input(), { target: { value: 'zzzzqqq' } });
            await tick();
            expect(options()).toHaveLength(0);
            expect(document.querySelector('.palette-list .empty')).toBeTruthy();
        });
    });
});
