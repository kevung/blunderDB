/**
 * ReviewStop.svelte — la revue par exception, au panneau comme par-dessus la vidéo du théâtre : le rang
 * parmi les arrêts se clique, et l'acceptation du reste n'existe que la revue finie.
 */

import { describe, test, expect, vi, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import ReviewStop from '../components/ReviewStop.svelte';
import TranscriptionTheatre from '../components/TranscriptionTheatre.svelte';
import { theatreAvailableStore, theatreReviewStore, enterTheatre, exitTheatre } from '../services/transcriptionTheatre.js';

const byId = (/** @type {string} */ id) => /** @type {HTMLElement} */ (document.querySelector(`[data-testid="${id}"]`));

afterEach(() => {
    exitTheatre();
    theatreReviewStore.set(null);
    theatreAvailableStore.set(false);
    cleanup();
});

describe('ReviewStop', () => {
    test('the rank and the count; each clickable; no bulk acceptance while a doubt is left', async () => {
        const onNext = vi.fn();
        const onPrev = vi.fn();
        const onAcceptRest = vi.fn();
        render(ReviewStop, { rank: 3, total: 17, pending: 14, blocked: true, marks: '◇', move: '62: 24/18 13/11', rest: 40, onNext, onPrev, onAcceptRest });
        expect(byId('review-progress').textContent?.trim()).toBe('3 / 17');
        expect(byId('review-move').textContent).toContain('62: 24/18 13/11');
        await fireEvent.click(byId('review-progress'));
        await fireEvent.click(byId('review-prev'));
        expect(onNext).toHaveBeenCalledOnce();
        expect(onPrev).toHaveBeenCalledOnce();
        expect(byId('review-accept-rest')).toBeNull();
    });

    test('the review over, the rest is offered with its count', async () => {
        const onAcceptRest = vi.fn();
        render(ReviewStop, { rank: 0, total: 17, pending: 0, rest: 40, onNext: vi.fn(), onPrev: vi.fn(), onAcceptRest });
        expect(byId('review-progress').textContent?.trim()).toBe('– / 17');
        await fireEvent.click(byId('review-accept-rest'));
        expect(byId('review-accept-rest').textContent).toMatch(/40/);
        expect(onAcceptRest).toHaveBeenCalledOnce();
    });

    test('the theatre shows it over the video while the panel offers it', async () => {
        render(TranscriptionTheatre);
        theatreAvailableStore.set(true);
        enterTheatre();
        await tick();
        expect(byId('theatre-review')).toBeNull();
        theatreReviewStore.set({ rank: 3, total: 17, pending: 14, marks: '◇', why: '', move: '62: 24/18 13/11', rest: 0, onNext: vi.fn(), onPrev: vi.fn(), onAcceptRest: null });
        await tick();
        expect(byId('theatre-review').textContent).toContain('3 / 17');
    });
});
