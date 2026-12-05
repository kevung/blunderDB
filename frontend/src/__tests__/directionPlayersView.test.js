/**
 * La vue des joueurs : inscrire une paire (ADR-0056 §4), deux personnes avec club et cote, la
 * cote d'entrée proposée étant leur moyenne ; réinscrire un retiré par un geste nommé, sur sa
 * seule ligne.
 */

import { describe, test, expect, vi, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';

import PlayersView from '../components/direction/PlayersView.svelte';

afterEach(cleanup);

/** @param {Element} el @param {string} v */
async function type(el, v) {
    await fireEvent.input(el, { target: { value: v } });
}

test('une paire part en deux personnes, cote moyenne par défaut', async () => {
    const onAddPair = vi.fn();
    const onAdd = vi.fn();
    const { container } = render(PlayersView, { props: { rows: [], onAddPair, onAdd } });
    await fireEvent.click(/** @type {Element} */ (container.querySelector('[data-testid="direction-player-pair"]')));
    const inputs = container.querySelectorAll('[data-testid="direction-player-entry"] input[type="text"]');
    await type(inputs[0], 'Ana Roux');
    await type(inputs[1], 'BC Ourcq');
    await type(inputs[2], '4');
    await type(/** @type {Element} */ (container.querySelector('[data-testid="direction-player-name2"]')), 'Bea Sol');
    await type(inputs[5], '6');
    const pairRating = /** @type {HTMLInputElement} */ (container.querySelector('[data-testid="direction-player-pair-rating"]'));
    expect(pairRating.placeholder).toBe('5.00');
    await fireEvent.submit(/** @type {Element} */ (container.querySelector('[data-testid="direction-player-entry"]')));
    expect(onAdd).not.toHaveBeenCalled();
    expect(onAddPair).toHaveBeenCalledWith(
        [
            { name: 'Ana Roux', club: 'BC Ourcq', rating: 4 },
            { name: 'Bea Sol', club: '', rating: 6 }
        ],
        0
    );
});

const ROWS = [
    { id: 'ha', name: 'Hugo Andrieu', club: 'Lyon', rating: 5, state: 'withdrawn', wins: 1, losses: 1, lives: 1, byes: 0, opponents: [] },
    { id: 'lb', name: 'Léa Bonnet', club: 'Lyon', rating: 4, state: 'free', wins: 0, losses: 0, lives: 2, byes: 0, opponents: [] }
];

describe('réinscrire un retiré', () => {
    test('le bouton est sur la ligne du retiré, et sur elle seule', () => {
        const { container } = render(PlayersView, { props: { rows: ROWS, started: true } });
        const buttons = container.querySelectorAll('[data-testid="direction-player-reinstate"]');
        expect(buttons).toHaveLength(1);
        expect(buttons[0].closest('tr')?.textContent).toContain('Hugo Andrieu');
        // Il dit ce que le joueur récupère avant qu'on clique.
        expect(buttons[0].getAttribute('title')).toBeTruthy();
    });

    test('un clic réinscrit CE joueur', async () => {
        const onReinstate = vi.fn();
        const { container } = render(PlayersView, { props: { rows: ROWS, started: true, onReinstate } });
        await fireEvent.click(/** @type {Element} */ (container.querySelector('[data-testid="direction-player-reinstate"]')));
        expect(onReinstate).toHaveBeenCalledWith('ha');
    });
});
