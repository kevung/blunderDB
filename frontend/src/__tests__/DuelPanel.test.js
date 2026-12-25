/**
 * L'onglet Duel monté : le formulaire sans Duel ouvert, les gestes de la décision attendue avec
 * un Duel, et rien du moteur. Chaque composant est monté, pour qu'une collision de nom entre une
 * prop et une rune se voie ici plutôt qu'au lancement.
 */
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import { must } from './helpers/must.js';

vi.mock('../services/duelService.js', () => ({
    loadDuelForm: vi.fn(() => ({ money: false, matchLength: 7, jacoby: true, start: 'opening', away: [7, 7], side: 0, level: '2-ply', cadence: '', timeOut: 'continue', player: '', record: true })),
    saveDuelForm: vi.fn(),
    duelOffer: vi.fn(() =>
        Promise.resolve({
            cadences: [
                { name: 'standard', reservePerPoint: 120, delay: 12 },
                { name: 'speed', reservePerPoint: 24, delay: 10 }
            ],
            botLevels: ['0-ply', '1-ply', '2-ply']
        })
    ),
    refreshDuels: vi.fn(() => Promise.resolve()),
    startDuel: vi.fn(),
    resumeDuel: vi.fn(),
    resumeSeriesGame: vi.fn(),
    holdSeriesCountdown: vi.fn(),
    suspendDuel: vi.fn(),
    confirmForfeitDuel: vi.fn(),
    confirmCancelDuel: vi.fn(),
    resignDuel: vi.fn(),
    nextSeriesGame: vi.fn(),
    reviewSeriesGame: vi.fn(),
    confirmStopSeries: vi.fn(),
    closeSeries: vi.fn()
}));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({ EventsOn: vi.fn(() => () => {}) }));
vi.mock('../services/pileService.js', async () => {
    const { writable } = await import('svelte/store');
    return { onPileStore: writable(false), togglePile: vi.fn() };
});

vi.mock('../services/modeMachine.js', () => ({ enterEvalOnDisplayed: vi.fn(), exitEvalMode: vi.fn() }));

import DuelPanel from '../components/DuelPanel.svelte';
import { get } from 'svelte/store';
import { statusBarModeStore, activeTabStore } from '../stores/uiStore.js';
import { positionStore } from '../stores/positionStore.js';
import { enterEvalOnDisplayed, exitEvalMode } from '../services/modeMachine.js';
import { saveDuelForm, loadDuelForm } from '../services/duelService.js';
import DuelClocks from '../components/DuelClocks.svelte';
import { duelStore, duelListStore, duelSeriesStore } from '../stores/duelStore.js';
import { newSeries } from '../services/duelSeries.js';
import { togglePile } from '../services/pileService.js';
import { databasePathStore } from '../stores/databaseStore.js';
import {
    startDuel,
    resumeDuel,
    suspendDuel,
    confirmForfeitDuel,
    confirmCancelDuel,
    resignDuel,
    nextSeriesGame,
    reviewSeriesGame,
    confirmStopSeries,
    closeSeries,
    resumeSeriesGame,
    holdSeriesCountdown
} from '../services/duelService.js';

const sheet = { document: { header: { match_length: 7 }, actions: [] }, actions: [], games: [], next: {}, cursor: 0 };

/** @param {any} awaiting */
function openDuel(awaiting) {
    duelStore.set({
        state: {
            id: 3,
            revision: 2,
            header: { match_length: 7, player1: 'Kévin', player2: 'Grebe 2-ply' },
            sides: [
                { kind: 'external', name: 'Kévin' },
                { kind: 'bot', level: '2-ply' }
            ],
            score: [2, 1],
            fingerprint: 'ab12cd34',
            awaiting
        },
        sheet
    });
}

beforeEach(() => {
    databasePathStore.set('/tmp/lib.db');
    statusBarModeStore.set('NORMAL');
    duelStore.set(null);
    duelListStore.set([]);
    duelSeriesStore.set(null);
});

afterEach(() => {
    cleanup();
    vi.clearAllMocks();
});

describe('DuelPanel', () => {
    test('a Duel begun with another engine names both; any other names none', async () => {
        openDuel(null);
        const { queryByTestId } = render(DuelPanel);
        duelStore.update((/** @type {any} */ d) => ({ ...d, state: { ...d.state, botEngine: 'Grebe c12dc4b5' } }));
        await tick();
        expect(queryByTestId('duel-bot-engine')).toBeNull();
        duelStore.update((/** @type {any} */ d) => ({ ...d, state: { ...d.state, botEngine: 'gammonNet v1.9.0 → Grebe c12dc4b5' } }));
        await tick();
        expect(queryByTestId('duel-bot-engine')?.textContent).toContain('gammonNet v1.9.0 → Grebe c12dc4b5');
    });

    test('without a Duel: the form plays with what it holds', async () => {
        const { getByText } = render(DuelPanel);
        await tick();
        await fireEvent.click(getByText('Play'));
        expect(startDuel).toHaveBeenCalledTimes(1);
        expect(/** @type {any} */ (startDuel).mock.calls[0][0].matchLength).toBe(7);
    });

    test('Play ends the band; nothing suspended, no section', async () => {
        const { container } = render(DuelPanel);
        await tick();
        expect(container.querySelector('[data-testid="panel-header"] .panel-actions [data-testid="duel-play"]')).not.toBeNull();
        expect(container.querySelector('[data-testid="duel-suspended"]')).toBeNull();
    });

    test('the suspended Duels resume', async () => {
        duelListStore.set([{ id: 9, label: 'Kévin vs Grebe 2-ply, 7 points', createdAt: '', updatedAt: '', open: false }]);
        const { getByText } = render(DuelPanel);
        await tick();
        await fireEvent.click(getByText('Resume'));
        expect(resumeDuel).toHaveBeenCalledWith(9, expect.anything());
    });

    test('with a Duel: the strip holds Pile, Resign, Pause and Cancel; the moves are on the board', async () => {
        openDuel({ side: 0, kind: 'cube', position: { cube: { value: 1 } } });
        const { getByText, getByTestId, queryByText, container } = render(DuelPanel);
        await tick();
        expect(getByTestId('duel-hint').textContent).toBe('Your turn: dice or cube');
        expect(getByTestId('duel-hint').getAttribute('title')).toContain('Your turn: click the dice to roll, or the cube to double.');
        expect(queryByText('Double')).toBeNull();
        expect(queryByText('Validate')).toBeNull();
        await fireEvent.click(getByTestId('duel-pile'));
        expect(togglePile).toHaveBeenCalled();
        await fireEvent.click(getByTestId('duel-pause'));
        expect(suspendDuel).toHaveBeenCalled();
        await fireEvent.click(getByText('Cancel match'));
        expect(confirmCancelDuel).toHaveBeenCalled();
        expect(container.textContent).not.toMatch(/équité|equity|%/i);
    });

    test('one Resign menu: the game for the points the Arbiter names, or the match', async () => {
        openDuel({ side: 0, kind: 'cube', position: { cube: { value: 1 } }, resignPoints: [2, 4, 6] });
        const { getByTestId, getByText } = render(DuelPanel);
        await tick();
        await fireEvent.click(getByTestId('duel-resign'));
        await tick();
        expect(getByText('The game, single · 2 pt')).toBeTruthy();
        expect(getByText('The game, backgammon · 6 pts')).toBeTruthy();
        await fireEvent.click(getByText('The game, gammon · 4 pts'));
        expect(resignDuel).toHaveBeenCalledWith(2);
        await fireEvent.click(getByTestId('duel-resign'));
        await tick();
        await fireEvent.click(getByText('The match…'));
        expect(confirmForfeitDuel).toHaveBeenCalled();
    });

    test('the strip order: Pile, Resign, Pause, then Cancel apart', async () => {
        openDuel({ side: 0, kind: 'cube', position: { cube: { value: 1 } } });
        const { container } = render(DuelPanel);
        await tick();
        const gestures = [...container.querySelectorAll('.gestures button')].map((b) => b.getAttribute('data-testid'));
        expect(gestures).toEqual(['duel-pile', 'duel-resign', 'duel-pause', 'duel-cancel']);
    });

    test('in a series, the strip counts the games and Stop the series replaces Cancel', async () => {
        duelSeriesStore.set({
            ...newSeries(10, {}, 0, ['Kevin', 'Bot']),
            games: [{ number: 1, winner: 0, result: 'single', points: 1, matchId: 0, sheet: null, errors: null, blunders: null, worst: null, losses: null }]
        });
        openDuel({ side: 0, kind: 'cube', position: { cube: { value: 1 } } });
        const { getByTestId, queryByTestId } = render(DuelPanel);
        await tick();
        expect(getByTestId('duel-match').textContent).toContain('game 2 / 10');
        expect(getByTestId('duel-series-score').textContent).toBe('Kevin 1 – Bot 0');
        expect(queryByTestId('duel-cancel')).toBeNull();
        await fireEvent.click(getByTestId('duel-series-stop'));
        expect(confirmStopSeries).toHaveBeenCalled();
    });

    test('between two games: the result, Next and Review; at the end, the balance', async () => {
        const game = { number: 1, winner: 0, result: 'gammon', points: 2, matchId: 0, sheet: null, errors: 1, blunders: 0, worst: { notation: '13/7 8/7', loss: 0.092 }, losses: [0.092, 0] };
        duelSeriesStore.set({ ...newSeries(2, {}, 0, ['Kevin', 'Bot']), games: [game], countdown: 3 });
        const { getByTestId, getByText, queryByTestId } = render(DuelPanel);
        await tick();
        expect(getByText('Game 1 won — gammon, 2 pts')).toBeTruthy();
        expect(getByTestId('duel-series-next').textContent).toContain('3');
        expect(getByTestId('duel-series-list').textContent).toContain('13/7 8/7 (−0.092)');
        await fireEvent.click(getByTestId('duel-series-next'));
        expect(nextSeriesGame).toHaveBeenCalled();
        await fireEvent.click(getByTestId('duel-series-review'));
        expect(reviewSeriesGame).toHaveBeenCalled();
        duelSeriesStore.update((s) => ({ ...s, done: true, games: [game, { ...game, number: 2, winner: 1, result: 'single', points: 1 }] }));
        await tick();
        expect(queryByTestId('duel-series-interlude')).toBeNull();
        expect(getByTestId('duel-series-tally').textContent).toContain('1 / 2');
        expect(getByTestId('duel-series-tally').textContent).toContain('−0.046');
        await fireEvent.click(getByTestId('duel-series-close'));
        expect(closeSeries).toHaveBeenCalled();
    });

    test('a game of the series in suspense: the series stays, Resume picks it up', async () => {
        duelSeriesStore.set({ ...newSeries(10, {}, 0, ['Kevin', 'Bot']), suspendedId: 7 });
        const { getByTestId } = render(DuelPanel);
        await tick();
        expect(getByTestId('duel-series-suspended').textContent).toContain('game 1 / 10');
        await fireEvent.click(getByTestId('duel-series-resume'));
        expect(resumeSeriesGame).toHaveBeenCalled();
    });

    test('leaving the Duel tab or the panel going holds the countdown', async () => {
        activeTabStore.set('duel');
        duelSeriesStore.set({ ...newSeries(10, {}, 0, ['Kevin', 'Bot']), countdown: 3 });
        const { unmount } = render(DuelPanel);
        await tick();
        expect(holdSeriesCountdown).not.toHaveBeenCalled();
        activeTabStore.set('matches');
        await tick();
        expect(holdSeriesCountdown).toHaveBeenCalledTimes(1);
        unmount();
        expect(holdSeriesCountdown).toHaveBeenCalledTimes(2);
    });

    test('the form repeats: the choice goes to Play, Other takes a count, money needs a single game', async () => {
        const { getByTestId, getByText } = render(DuelPanel);
        await tick();
        const repeat = /** @type {HTMLSelectElement} */ (getByTestId('duel-repeat'));
        await fireEvent.change(repeat, { target: { value: '10' } });
        await tick();
        expect(getByTestId('duel-summary').textContent).toContain('×10');
        await fireEvent.click(getByText('Play'));
        expect(/** @type {any} */ (startDuel).mock.calls[0][0].repeat).toBe(10);
        await fireEvent.change(repeat, { target: { value: 'custom' } });
        await tick();
        expect(getByTestId('duel-repeat-count')).toBeTruthy();
    });

    test('the Bot’s turn says so', async () => {
        openDuel({ side: 1, kind: 'move', position: {} });
        const { getByText } = render(DuelPanel);
        await tick();
        expect(getByText('The Bot is playing…')).toBeTruthy();
    });

    test('the seed’s fingerprint is a tooltip, not text', async () => {
        openDuel({ side: 0, kind: 'cube', position: { cube: { value: 1 } } });
        const { container, queryByTestId } = render(DuelPanel);
        await tick();
        expect(container.textContent).not.toContain('ab12cd34');
        expect(queryByTestId('duel-hint')?.getAttribute('title')).toContain('ab12cd34');
        // The strip may cut the hint short: the tooltip gives it whole.
        expect(queryByTestId('duel-hint')?.getAttribute('title')).toContain(queryByTestId('duel-hint')?.textContent?.trim());
        // Without a Cadence there is no clock line, so no score either.
        expect(queryByTestId('duel-clocks')).toBeNull();
    });
});

describe('DuelClocks', () => {
    test('mounts with a clock and without one', async () => {
        const duel = {
            header: { match_length: 5 },
            sides: [{ kind: 'external' }, { kind: 'bot' }],
            score: [1, 3],
            awaiting: { side: 0, since: new Date().toISOString(), position: { cube: { value: 2 } } },
            clock: { cadence: { delay: 12 }, reserve: [60000, 90000], turn: 0, spent: 0 }
        };
        const { container } = render(DuelClocks, { props: { duel } });
        await tick();
        expect(container.textContent).toContain('1:00');
        expect(container.textContent).toContain('1:30');
        cleanup();
        const bare = render(DuelClocks, { props: { duel: { ...duel, clock: null }, compact: true } });
        await tick();
        expect(bare.container.textContent).toContain('3');
        cleanup();
        const only = render(DuelClocks, { props: { duel, clocksOnly: true } });
        await tick();
        expect(only.container.textContent).toContain('1:30');
        expect(only.container.querySelector('.points')).toBeNull();
    });
});

/** @param {any} over */
function fromBoard(over = {}) {
    vi.mocked(loadDuelForm).mockReturnValueOnce(/** @type {any} */ ({ matchLength: 7, start: 'board', away: [7, 7], reroll: false, afterCube: false, ...over }));
}

/** @param {any} pos */
function scratch(pos) {
    statusBarModeStore.set('EVAL');
    positionStore.set({ board: { points: [], bearoff: [0, 0] }, cube: { owner: -1, value: 0 }, dice: [0, 0], score: [7, 7], player_on_roll: 0, decision_type: 0, ...pos });
}

/** @param {Element} el @param {string} value */
async function choose(el, value) {
    /** @type {HTMLSelectElement} */ (el).value = value;
    await fireEvent.change(el);
}

describe('DuelPanel: the start', () => {
    test('the band holds the settings summary and Play at its end; the settings sit in four columns', async () => {
        const { container } = render(DuelPanel);
        await tick();
        const band = must(container.querySelector('[data-testid="panel-header"]'));
        expect(band.querySelector('[data-testid="duel-start-opening"]')).toBeNull();
        expect(band.querySelector('[data-testid="duel-cadence"]')).toBeNull();
        expect(band.querySelector('[data-testid="duel-summary"]')?.textContent).toMatch(/^Match to \d+ · Player 1 · Bot .+ · No time control$/);
        expect(band.querySelector('.panel-actions [data-testid="duel-play"]')).not.toBeNull();
        const columns = container.querySelectorAll('.columns > .col');
        expect(columns).toHaveLength(4);
        expect(columns[1].querySelector('[data-testid="duel-start-board"]')).not.toBeNull();
        expect(columns[3].querySelector('[data-testid="duel-cadence"]')).not.toBeNull();
    });

    test('from the board, the board is edited as in Eval; from the opening, it is left', async () => {
        fromBoard();
        render(DuelPanel);
        await tick();
        await tick();
        expect(enterEvalOnDisplayed).toHaveBeenCalled();
        cleanup();
        statusBarModeStore.set('EVAL');
        render(DuelPanel);
        await tick();
        await tick();
        expect(exitEvalMode).toHaveBeenCalled();
    });

    test('the board score fills the fields, Crawford included, and the fields write the board', async () => {
        fromBoard();
        scratch({ score: [1, 4] });
        const { container } = render(DuelPanel);
        await tick();
        await tick();
        const p1 = /** @type {HTMLSelectElement} */ (must(container.querySelector('[data-testid="duel-away-1"]')));
        const p2 = /** @type {HTMLSelectElement} */ (must(container.querySelector('[data-testid="duel-away-2"]')));
        expect(p1.selectedOptions[0].textContent).toBe('1 (Crawford)');
        expect(p2.value).toBe('4');
        await choose(p2, '3');
        expect(get(positionStore).score).toEqual([1, 3]);
        await choose(p1, '0');
        expect(get(positionStore).score).toEqual([0, 3]);
        positionStore.update((pos) => ({ ...pos, score: [5, 2] }));
        await tick();
        expect(p1.value).toBe('5');
        expect(p2.value).toBe('2');
    });

    test('the roll and the cube choices are disabled until the board calls for them', async () => {
        const idle = render(DuelPanel);
        await tick();
        expect(/** @type {HTMLSelectElement} */ (must(idle.container.querySelector('[data-testid="duel-dice"]'))).disabled).toBe(true);
        expect(/** @type {HTMLSelectElement} */ (must(idle.container.querySelector('[data-testid="duel-cube"]'))).disabled).toBe(true);
        cleanup();
        fromBoard();
        scratch({ score: [5, 5], dice: [6, 5] });
        const { container } = render(DuelPanel);
        await tick();
        await tick();
        const dice = /** @type {HTMLSelectElement} */ (must(container.querySelector('[data-testid="duel-dice"]')));
        expect(dice.disabled).toBe(false);
        expect(dice.selectedOptions[0].textContent).toBe('Board dice');
        expect(/** @type {HTMLSelectElement} */ (must(container.querySelector('[data-testid="duel-cube"]'))).disabled).toBe(true);
        await choose(dice, 'true');
        const cube = /** @type {HTMLSelectElement} */ (must(container.querySelector('[data-testid="duel-cube"]')));
        expect(cube.disabled).toBe(false);
        expect(cube.selectedOptions[0].textContent).toBe('Before the cube');
        await choose(cube, 'true');
        await fireEvent.click(must(container.querySelector('[data-testid="duel-play"]')));
        expect(/** @type {any} */ (startDuel).mock.calls[0][0]).toMatchObject({ reroll: true, afterCube: true, start: 'board' });
    });

    test('without a library, Jouer plays and the record box, disabled, says so in its tooltip', async () => {
        databasePathStore.set('');
        const { container } = render(DuelPanel);
        await tick();
        const record = /** @type {HTMLInputElement} */ (must(container.querySelector('[data-testid="duel-record"]')));
        expect(record.disabled).toBe(true);
        expect(record.checked).toBe(false);
        expect(record.closest('label')?.getAttribute('title')).toBeTruthy();
        const play = /** @type {HTMLButtonElement} */ (must(container.querySelector('[data-testid="duel-play"]')));
        expect(play.disabled).toBe(false);
        await fireEvent.click(play);
        expect(startDuel).toHaveBeenCalledTimes(1);
    });

    test('with a library, the record box is the form’s', async () => {
        databasePathStore.set('/tmp/lib.db');
        const { container } = render(DuelPanel);
        await tick();
        const record = /** @type {HTMLInputElement} */ (must(container.querySelector('[data-testid="duel-record"]')));
        expect(record.disabled).toBe(false);
    });

    test('a time off the field step still plays: the form is clamped, not refused by the webview', async () => {
        const { container } = render(DuelPanel);
        await tick();
        await tick();
        await choose(must(container.querySelector('[data-testid="duel-cadence"]')), 'speed');
        const minutes = /** @type {HTMLInputElement} */ (must(container.querySelector('[data-testid="duel-minutes"]')));
        await fireEvent.input(minutes, { target: { value: '1.25' } });
        expect(/** @type {HTMLFormElement} */ (must(container.querySelector('#duel-form'))).checkValidity()).toBe(false);
        await fireEvent.click(must(container.querySelector('[data-testid="duel-play"]')));
        expect(startDuel).toHaveBeenCalledTimes(1);
    });

    test('a single game is played as ticked', async () => {
        const { container } = render(DuelPanel);
        await tick();
        await fireEvent.click(must(container.querySelector('[data-testid="duel-single-game"]')));
        await fireEvent.click(must(container.querySelector('[data-testid="duel-play"]')));
        expect(/** @type {any} */ (startDuel).mock.calls[0][0].singleGame).toBe(true);
    });

    test('a time control: a preset fills the two fields, one is saved under a name and deleted', async () => {
        const { container } = render(DuelPanel);
        await tick();
        await tick();
        await choose(must(container.querySelector('[data-testid="duel-cadence"]')), 'speed');
        expect(/** @type {HTMLInputElement} */ (must(container.querySelector('[data-testid="duel-minutes"]'))).value).toBe('0.4');
        expect(/** @type {HTMLInputElement} */ (must(container.querySelector('[data-testid="duel-delay"]'))).value).toBe('10');
        expect(container.querySelector('[data-testid="duel-cadence-delete"]')).toBeNull();
        await fireEvent.input(must(container.querySelector('[data-testid="duel-minutes"]')), { target: { value: '1' } });
        await fireEvent.input(must(container.querySelector('[data-testid="duel-cadence-name"]')), { target: { value: 'Club' } });
        await fireEvent.click(must(container.querySelector('[data-testid="duel-cadence-save"]')));
        const saved = /** @type {any} */ (saveDuelForm).mock.calls.at(-1)[0];
        expect(saved.cadences).toEqual([{ name: 'Club', minutesPerPoint: 1, delay: 10 }]);
        expect(saved.cadence).toBe('Club');
        await fireEvent.click(must(container.querySelector('[data-testid="duel-cadence-delete"]')));
        expect(/** @type {any} */ (saveDuelForm).mock.calls.at(-1)[0].cadences).toEqual([]);
    });
});
