import { describe, test, expect, vi, afterEach } from 'vitest';
import { render, cleanup, screen, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';

vi.mock('../services/positionLoader.js', () => ({ loadPositionsFromSelection: vi.fn() }));
vi.mock('../services/goalService.js', () => ({
    loadGoal: vi.fn(async () => ({ target: 4.5, weeks: 12 })),
    saveGoal: vi.fn(async () => ({})),
    suggestTarget: vi.fn(() => 4)
}));
vi.mock('../../wailsjs/go/database/Database.js', () => ({
    ComputeCategoryStats: vi.fn(async () => null),
    CategoryPositionIDs: vi.fn(async () => [7, 8])
}));

import StatsCategories from '../components/stats/StatsCategories.svelte';
import StatsCategoryGoal from '../components/stats/StatsCategoryGoal.svelte';
import StatsCategoryMatrix from '../components/stats/StatsCategoryMatrix.svelte';
import CategoryPrecisionBadge from '../components/stats/CategoryPrecisionBadge.svelte';
import { categoriesStore, categoriesFilterStore, categoriesAimedStore, refreshCategories, setCategoriesPlan, REFERENCE_POLL_MS } from '../components/stats/stores/categoriesStore.js';
import { ComputeCategoryStats, CategoryPositionIDs } from '../../wailsjs/go/database/Database.js';
import { loadPositionsFromSelection } from '../services/positionLoader.js';

const exact = { Exact: true, Precision: 1, Doubtful: 0, Judged: 0 };
/** @param {any} over */
const group = (over) => ({ Decisions: 100, Errors: 9, PR: 6, Contribution: 0.4, CI: 0.1, BasePR: 7, Excess: 0.05, Precision: exact, Hidden: [], ...over });

const res = {
    NumDecisions: 1000,
    ThresholdMP: 50,
    MinErrors: 5,
    MinPrecision: 0.85,
    PR: 5.2,
    BasePR: 6.9,
    Ratio: 0.75,
    GameType: '',
    Groups: [
        group({ Key: 'fam:h1s0|checker:blots', Axis: 'fam', Structure: 'h1s0', Kind: 'checker', Theme: 'blots', Precision: { Exact: false, Precision: 1, Doubtful: 0.2, Judged: 15 } }),
        group({
            Key: 'fam:bar_self|checker:gammon',
            Axis: 'fam',
            Structure: 'bar_self',
            Kind: 'checker',
            Theme: 'gammon',
            Excess: -0.01,
            Precision: { Exact: false, Precision: 0.8, Doubtful: 0.2, Judged: 15 },
            Hidden: ['precision']
        }),
        group({ Key: 'cell:race|even', Axis: 'cell', Structure: 'race', PipBand: 'even' }),
        group({ Key: 'cell:race|behind20', Axis: 'cell', Structure: 'race', PipBand: 'behind20', Errors: 2, Hidden: ['errors'] })
    ],
    Plans: [{ GameType: 'holding', Errors: 30, Precision: { Exact: false, Precision: 0.93, Doubtful: 0.29, Judged: 24 } }],
    Matches: [
        { MatchID: 1, Date: '2025-01-01', Decisions: 50, SumErrorMP: 600, PR: 6, RollingPR: 6 },
        { MatchID: 2, Date: '2025-01-08', Decisions: 50, SumErrorMP: 400, PR: 4, RollingPR: 5 }
    ],
    Trend: { SlopePerWeek: -1, From: '2025-01-01', To: '2025-01-08', Matches: 2 }
};

afterEach(() => {
    cleanup();
    vi.clearAllMocks();
    categoriesStore.set(null);
    categoriesAimedStore.set(new Set());
});

describe('StatsCategories', () => {
    test('lists the visible families, hides the imprecise one until asked, and opens positions', async () => {
        categoriesStore.set(res);
        categoriesFilterStore.set({ PlayerName: 'A' });
        render(StatsCategories);
        expect(screen.getAllByTestId('cat-row')).toHaveLength(1);
        await fireEvent.click(screen.getByTestId('cat-hidden-toggle'));
        expect(screen.getAllByTestId('cat-row')).toHaveLength(2);
        await fireEvent.click(screen.getAllByTestId('cat-errors')[0]);
        await tick();
        expect(CategoryPositionIDs).toHaveBeenCalledWith({ PlayerName: 'A' }, '', 'fam:h1s0|checker:blots', true);
        await vi.waitFor(() => expect(loadPositionsFromSelection).toHaveBeenCalledWith([7, 8]));
    });

    test('a positive excess can be aimed at; a plan chip recomputes under that plan', async () => {
        categoriesStore.set(res);
        render(StatsCategories);
        await fireEvent.click(screen.getByTestId('cat-aim'));
        expect([...get(categoriesAimedStore)]).toEqual(['fam:h1s0|checker:blots']);
        await refreshCategories({ PlayerName: 'A' }, 1);
        setCategoriesPlan('holding');
        expect(ComputeCategoryStats).toHaveBeenLastCalledWith({ PlayerName: 'A' }, 'holding');
        setCategoriesPlan('');
    });

    test('while the reference is computed, the rows are shown with a progress bar until it is there', async () => {
        vi.useFakeTimers();
        try {
            const pending = { ...res, ReferencePending: true, ReferenceProgress: 0.4, BasePR: 0, Ratio: 0 };
            vi.mocked(ComputeCategoryStats)
                .mockResolvedValueOnce(/** @type {any} */ (pending))
                .mockResolvedValueOnce(/** @type {any} */ (res));
            render(StatsCategories);
            await refreshCategories({ PlayerName: 'B' }, 2);
            await tick();
            expect(screen.getAllByTestId('cat-row')).toHaveLength(1);
            expect(/** @type {HTMLProgressElement} */ (screen.getByTestId('cat-ref-progress')).value).toBeCloseTo(0.4);
            await vi.advanceTimersByTimeAsync(REFERENCE_POLL_MS);
            await tick();
            expect(ComputeCategoryStats).toHaveBeenCalledTimes(2);
            expect(screen.queryByTestId('cat-ref-progress')).toBeNull();
        } finally {
            vi.useRealTimers();
        }
    });
});

describe('StatsCategoryGoal', () => {
    test('shows the rolling PR and fills the gauge with the aimed excess', async () => {
        categoriesStore.set(res);
        categoriesAimedStore.set(new Set(['fam:h1s0|checker:blots']));
        render(StatsCategoryGoal);
        await vi.waitFor(() => expect(screen.getByTestId('cat-rolling').textContent).toBe('5.00'));
        expect(screen.getByTestId('cat-aimed').textContent).toContain('0.050');
    });
});

describe('StatsCategoryMatrix', () => {
    test('draws the cells and counts its hidden ones', async () => {
        categoriesStore.set(res);
        render(StatsCategoryMatrix);
        expect(screen.getAllByTestId('cat-cell-errors')).toHaveLength(1);
        expect(screen.getByText(/1/, { selector: 'button.more' })).toBeTruthy();
    });
});

describe('CategoryPrecisionBadge', () => {
    test('says exact, or the percentage with the doubtful share on hover', () => {
        render(CategoryPrecisionBadge, { precision: { Exact: false, Precision: 0.8, Doubtful: 0.2, Judged: 15 } });
        const b = screen.getByTestId('cat-prec');
        expect(b.textContent).toBe('80 %');
        expect(b.getAttribute('title')).toContain('3');
    });
});
