import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent, waitFor } from '@testing-library/svelte';
import { get } from 'svelte/store';

const A = { id: 11, player1_name: 'Alice', player2_name: 'Bob', event: 'Open', match_length: 7 };
const B = { id: 22, player1_name: 'Carl', player2_name: 'Dora', match_length: 5 };
const C = { id: 33, player1_name: 'Eve', player2_name: 'Finn', match_length: 3 };

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    GetMatchByID: vi.fn(() => Promise.resolve({ id: 11, player1_name: 'Alice', player2_name: 'Bob', event: 'Open', match_length: 7 })),
    GetPositionProvenance: vi.fn(),
    // The first move listed belongs to another match than the one the bar shows.
    GetPositionMatchMoves: vi.fn(() =>
        Promise.resolve([
            { match_id: 22, move_id: 900 },
            { match_id: 11, move_id: 100 }
        ])
    )
}));

import { GetPositionProvenance } from '../../wailsjs/go/database/Database.js';
import MatchInfoBar from '../components/MatchInfoBar.svelte';
import { matchContextStore, positionStore, emptyPosition } from '../stores/positionStore.js';
import { matchOpenRequestStore } from '../stores/uiStore.js';

const NO_MATCH = { isMatchMode: false, matchID: null, movePositions: [], currentIndex: 0, player1Name: '', player2Name: '' };

beforeEach(() => {
    matchContextStore.set({ ...NO_MATCH });
    positionStore.set({ ...emptyPosition(), id: 5 });
    matchOpenRequestStore.set(null);
    vi.mocked(GetPositionProvenance).mockResolvedValue(/** @type {any} */ ([A, B, C]));
});
afterEach(cleanup);

describe('MatchInfoBar provenance links', () => {
    test('the metadata opens the shown match at its move, not the first match listed', async () => {
        const { findByTestId } = render(MatchInfoBar);
        await fireEvent.click(await findByTestId('match-info-open'));
        await waitFor(() => expect(get(matchOpenRequestStore)).toEqual({ id: 11, moveId: 100 }));
    });

    test('+N opens the list of every match, the first included', async () => {
        const { findByTestId } = render(MatchInfoBar);
        const more = await findByTestId('match-info-more');
        expect(more.textContent).toBe('+2');
        const { matchListStore } = await import('../stores/matchListStore.js');
        const spy = vi.spyOn(matchListStore, 'setIDs').mockResolvedValue(undefined);
        await fireEvent.click(more);
        await waitFor(() => expect(spy).toHaveBeenCalledWith([11, 22, 33]));
    });

    test('in MATCH mode nothing is clickable', async () => {
        matchContextStore.set({ ...NO_MATCH, isMatchMode: true, matchID: 11, player1Name: 'Alice', player2Name: 'Bob' });
        const { findByText, queryByTestId } = render(MatchInfoBar);
        await findByText('Open · 7pt');
        expect(queryByTestId('match-info-open')).toBeNull();
        expect(queryByTestId('match-info-more')).toBeNull();
    });
});
