import { describe, it, expect, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import { handleKeyDown } from '../services/keyboardService.js';
import FamilyDrawerFixture from './fixtures/FamilyDrawerFixture.svelte';

const FAMILIES = [
    { key: 'analysis', label: 'Analyses', default: true, mergeDefault: true, carriedBy: [], withPositions: true, rows: '' },
    { key: 'matches', label: 'Matchs', default: true, mergeDefault: true, carriedBy: ['tournaments'], withPositions: false, rows: 'match' },
    { key: 'tournaments', label: 'Tournois', default: true, mergeDefault: true, carriedBy: [], withPositions: false, rows: 'tournament' },
    { key: 'filters', label: 'Filtres', default: false, mergeDefault: false, carriedBy: [], withPositions: false, rows: '' }
];

describe('FamilyDrawer', () => {
    afterEach(() => {
        window.removeEventListener('keydown', handleKeyDown);
        cleanup();
    });

    it('opens on its toggle, shows what another family carries, leaves a family behind, brings the defaults back, and closes on Échap', async () => {
        window.addEventListener('keydown', handleKeyDown);
        const { getByTestId, queryByTestId } = render(FamilyDrawerFixture, { props: { families: FAMILIES, without: ['filters'] } });
        const without = () => getByTestId('without').textContent;
        const box = (/** @type {string} */ key) => /** @type {HTMLInputElement} */ (getByTestId(`family-drawer-${key}`));
        // Closed by default, at its defaults: three of four go, nothing to reset.
        expect(queryByTestId('family-drawer-matches')).toBeNull();
        expect(getByTestId('family-drawer-toggle').textContent).toContain('3/4');
        expect(queryByTestId('family-drawer-reset')).toBeNull();

        await fireEvent.click(getByTestId('family-drawer-toggle'));
        // The tournaments carry the matches: checked, inert, marked with their carrier.
        expect(box('matches').checked && box('matches').disabled).toBe(true);
        expect(getByTestId('family-drawer-matches-by').textContent).toBe('← Tournois');
        await fireEvent.click(box('tournaments'));
        expect(box('matches').disabled).toBe(false);
        expect(getByTestId('family-drawer-toggle').textContent).toContain('2/4');
        await fireEvent.click(box('matches'));
        expect(without()).toBe('filters,tournaments,matches');
        expect(getByTestId('family-drawer-toggle').textContent).toContain('1/4');
        await fireEvent.click(box('filters'));
        expect(without()).toBe('tournaments,matches');

        await fireEvent.click(getByTestId('family-drawer-reset'));
        expect(without()).toBe('filters');
        expect(queryByTestId('family-drawer-reset')).toBeNull();

        document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
        await tick();
        expect(queryByTestId('family-drawer-matches')).toBeNull();
    });
});
