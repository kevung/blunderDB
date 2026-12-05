/**
 * A Corpus row opens what it sums up: a match or a face-à-face opens matches in the Match panel,
 * a window opens its decisions' positions. A count inside a row opens the other half, and only that.
 */
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent, waitFor } from '@testing-library/svelte';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    GetAllPlayerNames: vi.fn(() => Promise.resolve([])),
    HeadToHead: vi.fn(() =>
        Promise.resolve({
            player_a: 'Alice',
            player_b: 'Bob',
            wins_a: 2,
            wins_b: 1,
            pr_a: 4.5,
            pr_b: 6.25,
            matches: [
                { id: 7, date: '2025-01-02', match_length: 7, outcome: 1, pr_a: 4, pr_b: 6 },
                { id: 8, date: '2025-02-02', match_length: 5, outcome: -1, pr_a: 5, pr_b: 6 }
            ]
        })
    ),
    PRByWindow: vi.fn(() => Promise.resolve([{ from: '2024-12', to: '2025-02', num_matches: 3, num_decisions: 420, pr: 5.12 }])),
    PlayerRanking: vi.fn(() => Promise.resolve([])),
    StatsMatchIDs: vi.fn(() => Promise.resolve([3, 4, 5]))
}));

vi.mock('../services/positionLoader.js', () => ({
    loadPositionsFromStatsSelection: vi.fn(() => Promise.resolve()),
    openMatchListInPanel: vi.fn(() => Promise.resolve()),
    openMatchInPanel: vi.fn()
}));

import { HeadToHead, PRByWindow, PlayerRanking, StatsMatchIDs } from '../../wailsjs/go/database/Database.js';
import { loadPositionsFromStatsSelection, openMatchListInPanel, openMatchInPanel } from '../services/positionLoader.js';
import StatsCorpusTab from '../components/stats/StatsCorpusTab.svelte';
import { must } from './helpers/must.js';
import { libraryReplaced } from '../stores/groupActivityStore.js';

const filter = { playerName: '', tournamentIDs: [], dateFrom: '', dateTo: '', decisionType: -1, matchLength: [], analysisEngine: 'gnubg', minAnalysisDepth: 2 };
const ALL = { Kind: 'all', OnlyWithError: false };

/** Render the tab and compute one section (1 h2h, 2 windows). */
async function computed(/** @type {number} */ section, props = { filter }) {
    const r = render(StatsCorpusTab, { props });
    if (section === 1) {
        await fireEvent.input(r.getByLabelText('Player A'), { target: { value: 'Alice' } });
        await fireEvent.input(r.getByLabelText('Player B'), { target: { value: 'Bob' } });
    }
    await fireEvent.click(/** @type {HTMLElement} */ (r.container.querySelector(`section:nth-of-type(${section}) .corpus-controls button`)));
    return r;
}

beforeEach(() => vi.clearAllMocks());
afterEach(() => cleanup());

describe('StatsCorpusTab', () => {
    test('head-to-head asks for the two players under the current filter and lists their matches', async () => {
        const { container, getByLabelText, findByText } = render(StatsCorpusTab, { props: { filter } });
        await fireEvent.input(getByLabelText('Player A'), { target: { value: 'Alice' } });
        await fireEvent.input(getByLabelText('Player B'), { target: { value: 'Bob' } });
        await fireEvent.click(must(container.querySelector('section:nth-of-type(1) button')));
        expect(HeadToHead).toHaveBeenCalledWith('Alice', 'Bob', filter);
        expect(await findByText('2025-01-02')).toBeTruthy();
        expect(container.textContent).toContain('Alice 2 – 1 Bob');
    });

    test('calendar windows pass the chosen width in months', async () => {
        const { container, getByLabelText, findByText } = render(StatsCorpusTab, { props: { filter } });
        await fireEvent.change(getByLabelText('Months per window'), { target: { value: '6' } });
        await fireEvent.click(must(container.querySelector('section:nth-of-type(2) button')));
        expect(PRByWindow).toHaveBeenCalledWith(filter, 6);
        expect(await findByText('5.12')).toBeTruthy();
    });

    test('the ranking is the Players tab: Corpus has no section of its own for it', () => {
        const { container } = render(StatsCorpusTab, { props: { filter } });
        expect(container.querySelectorAll('section')).toHaveLength(2);
        expect(PlayerRanking).not.toHaveBeenCalled();
    });

    test('a calculation whose library left before its answer lowers « Loading » and frees the buttons', async () => {
        /** @type {(v: any) => void} */
        let answer = () => {};
        vi.mocked(PRByWindow).mockImplementationOnce(() => new Promise((r) => (answer = r)));
        const { container } = render(StatsCorpusTab, { props: { filter } });
        const compute = /** @type {HTMLButtonElement} */ (must(container.querySelector('section:nth-of-type(2) button')));
        await fireEvent.click(compute);
        expect(container.querySelector('.corpus-busy')).toBeTruthy();
        libraryReplaced();
        answer([{ from: '1999-01-01', to: '1999-03-31', num_matches: 1, num_decisions: 1, pr: 9 }]);
        await waitFor(() => expect(container.querySelector('.corpus-busy')).toBeNull());
        expect(compute.disabled).toBe(false);
        expect(container.textContent).not.toContain('1999-01-01');
        // Dropped without a word: the library left is not an error of the one on screen.
        expect(container.textContent).not.toContain('library left');
    });
});

describe('Corpus › head-to-head', () => {
    test('the summary opens the matches of the face-à-face', async () => {
        const { findByTestId } = await computed(1);
        await fireEvent.click(await findByTestId('corpus-h2h-summary'));
        expect(openMatchListInPanel).toHaveBeenCalledWith([7, 8]);
    });

    test('a match row opens that match, by click or by Enter', async () => {
        const { findAllByTestId } = await computed(1);
        const rows = await findAllByTestId('corpus-h2h-row');
        await fireEvent.click(rows[1]);
        expect(openMatchInPanel).toHaveBeenLastCalledWith(8);
        await fireEvent.keyDown(rows[0], { key: 'Enter' });
        expect(openMatchInPanel).toHaveBeenLastCalledWith(7);
        expect(openMatchListInPanel).not.toHaveBeenCalled();
        expect(loadPositionsFromStatsSelection).not.toHaveBeenCalled();
    });
});

describe('Corpus › windows', () => {
    test('its decisions count opens the window positions', async () => {
        const { findAllByTestId } = await computed(2);
        const links = await findAllByTestId('count-link');
        await fireEvent.click(must(links.find((l) => l.textContent === '420')));
        expect(loadPositionsFromStatsSelection).toHaveBeenCalledWith({ ...filter, dateFrom: '2024-12-01', dateTo: '2025-02-28' }, ALL);
    });

    test('a window row opens the positions of its months, inside the filter', async () => {
        const { findByTestId } = await computed(2);
        await fireEvent.click(await findByTestId('corpus-window-row'));
        expect(loadPositionsFromStatsSelection).toHaveBeenCalledWith({ ...filter, dateFrom: '2024-12-01', dateTo: '2025-02-28' }, ALL);
        expect(openMatchListInPanel).not.toHaveBeenCalled();
    });

    test('a narrower filter keeps its own bounds', async () => {
        const narrow = { ...filter, dateFrom: '2025-01-15', dateTo: '2025-02-10' };
        const { findByTestId } = await computed(2, { filter: narrow });
        await fireEvent.click(await findByTestId('corpus-window-row'));
        expect(loadPositionsFromStatsSelection).toHaveBeenCalledWith({ ...narrow, dateFrom: '2025-01-15', dateTo: '2025-02-10' }, ALL);
    });

    test('its matches count opens the window matches, not its positions', async () => {
        const { findByTestId } = await computed(2);
        const row = await findByTestId('corpus-window-row');
        await fireEvent.click(/** @type {HTMLElement} */ (row.querySelector('.count-link')));
        expect(StatsMatchIDs).toHaveBeenCalledWith({ ...filter, dateFrom: '2024-12-01', dateTo: '2025-02-28' });
        await waitFor(() => expect(openMatchListInPanel).toHaveBeenCalledWith([3, 4, 5]));
        expect(loadPositionsFromStatsSelection).not.toHaveBeenCalled();
    });
});
