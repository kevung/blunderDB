import { describe, it, expect, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import { handleKeyDown } from '../services/keyboardService.js';
import FamilyDrawerFixture from './fixtures/FamilyDrawerFixture.svelte';

const FAMILIES = [
    { key: 'analysis', label: 'Analyses', default: true },
    { key: 'matches', label: 'Matchs', default: true },
    { key: 'filters', label: 'Filtres', default: false }
];

describe('FamilyDrawer', () => {
    afterEach(() => {
        window.removeEventListener('keydown', handleKeyDown);
        cleanup();
    });

    it('opens on its toggle, leaves a family behind, brings the defaults back, and closes on Échap', async () => {
        window.addEventListener('keydown', handleKeyDown);
        const { getByTestId, queryByTestId } = render(FamilyDrawerFixture, { props: { families: FAMILIES, without: ['filters'] } });
        const without = () => getByTestId('without').textContent;
        // Closed by default, at its defaults: two of three go, nothing to reset.
        expect(queryByTestId('family-drawer-matches')).toBeNull();
        expect(getByTestId('family-drawer-toggle').textContent).toContain('2/3');
        expect(queryByTestId('family-drawer-reset')).toBeNull();

        await fireEvent.click(getByTestId('family-drawer-toggle'));
        await fireEvent.click(getByTestId('family-drawer-matches'));
        expect(without()).toBe('filters,matches');
        expect(getByTestId('family-drawer-toggle').textContent).toContain('1/3');
        await fireEvent.click(getByTestId('family-drawer-filters'));
        expect(without()).toBe('matches');

        await fireEvent.click(getByTestId('family-drawer-reset'));
        expect(without()).toBe('filters');
        expect(queryByTestId('family-drawer-reset')).toBeNull();

        document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
        await tick();
        expect(queryByTestId('family-drawer-matches')).toBeNull();
    });
});
