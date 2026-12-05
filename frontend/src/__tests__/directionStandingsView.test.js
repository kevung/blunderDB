/**
 * The standings view: each row's record, the name leading to the player's history, and the
 * in-place confirmation of reopening.
 */
import { describe, test, expect, vi, afterEach } from 'vitest';
import { render, cleanup, fireEvent, screen } from '@testing-library/svelte';

import StandingsView from '../components/direction/StandingsView.svelte';
import { standingsViewOf } from './helpers/fixtures.js';

afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
});

const VIEW = standingsViewOf({ finished: false, pool: 0, retained: 0, payable: 0, entrants: 4, sections: [] });

describe('rouvrir le tournoi', () => {
    test('la confirmation est sur place, sans dialogue natif', async () => {
        const native = vi.spyOn(window, 'confirm');
        const onReopen = vi.fn();
        render(StandingsView, { props: { view: standingsViewOf({ ...VIEW, finished: true }), onReopen } });
        await fireEvent.click(screen.getByTestId('direction-standings-reopen'));
        expect(onReopen).not.toHaveBeenCalled();
        await fireEvent.click(screen.getByTestId('direction-standings-confirm-go'));
        expect(onReopen).toHaveBeenCalledTimes(1);
        expect(native).not.toHaveBeenCalled();
    });
});

describe('le nom mène à l’historique', () => {
    const view = /** @type {any} */ ({ sections: [{ name: '', rows: [{ id: 'p1', rank: 1, name: 'Alice', wins: 1, losses: 0 }] }] });

    test('un clic sur le nom ouvre l’historique de ce joueur', () => {
        const onHistory = vi.fn();
        render(StandingsView, { props: { view, onHistory } });
        screen.getByTestId('direction-standings-history').click();
        expect(onHistory).toHaveBeenCalledWith('Alice');
    });

    test('sans destination, le nom reste un simple texte', () => {
        render(StandingsView, { props: { view } });
        expect(screen.queryByTestId('direction-standings-history')).toBeNull();
        expect(screen.getByText('Alice')).toBeTruthy();
    });
});

// A withdrawn player keeps his record.
test('chaque ligne porte victoires–défaites', () => {
    const view = standingsViewOf({
        finished: false,
        pool: 0,
        retained: 0,
        payable: 0,
        entrants: 2,
        sections: [
            {
                name: '',
                rows: [
                    { rank: 1, id: 'a', name: 'Alice', note: { kind: 'alive', lives: 2 }, wins: 4, losses: 1 },
                    { rank: 2, id: 'b', name: 'Bob', note: { kind: 'withdrawn', wins: 3, losses: 0 }, wins: 3, losses: 0 }
                ]
            }
        ]
    });
    const { container } = render(StandingsView, { props: { view, running: 0 } });
    const cells = [...container.querySelectorAll('tbody td.record')].map((td) => td.textContent?.trim());
    expect(cells).toEqual(['4–1', '3–0']);
});
