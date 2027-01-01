/**
 * transcriptionReview.js — la revue par exception lit les arrêts du moteur : le rang tient compte de ce
 * qui est déjà vu, le parcours saute ce qui l'est, le passage de vidéo va du jet au coup, et
 * l'acceptation du reste ne couvre rien que l'utilisateur n'avait pas sous les yeux.
 */

import { describe, test, expect } from 'vitest';
import { reviewProgress, pendingFrom, reviewStretch, acceptRestGesture, acceptRestCount, REVIEW_LEAD_MS, REVIEW_TAIL_MS } from '../services/transcriptionReview.js';

const REVIEW = [
    { index: 2, reasons: ['doubtful'] },
    { index: 4, done: true },
    { index: 6, reasons: ['silence'] },
    { index: 9, reasons: ['hole', 'score'] }
];
const ann = { review: REVIEW };

describe('reviewProgress', () => {
    test('what was looked at keeps its rank: the count does not shrink under the user', () => {
        expect(reviewProgress(ann, 6)).toMatchObject({ rank: 3, total: 4, pending: 3 });
        expect(reviewProgress(ann, 5)).toMatchObject({ rank: 0, total: 4, pending: 3 });
        expect(reviewProgress({}, 0)).toMatchObject({ rank: 0, total: 0, pending: 0 });
    });
});

describe('pendingFrom', () => {
    test('skips what was looked at, and wraps around', () => {
        expect(pendingFrom(ann, 2, 1)).toBe(6);
        expect(pendingFrom(ann, 9, 1)).toBe(2);
        expect(pendingFrom(ann, 6, -1)).toBe(2);
        expect(pendingFrom(ann, 2, -1)).toBe(9);
        expect(pendingFrom({ review: [{ index: 1, done: true }] }, 0, 1)).toBeNull();
    });
});

describe('reviewStretch', () => {
    test('from just before the roll to the play set down', () => {
        expect(reviewStretch({ roll_tick_ms: 10_000, tick_ms: 18_000 })).toEqual({ from: 10_000 - REVIEW_LEAD_MS, to: 18_000 + REVIEW_TAIL_MS });
    });
    test('without the play’s instant, up to the next roll; without any, only placed', () => {
        expect(reviewStretch({ roll_tick_ms: 10_000 }, { roll_tick_ms: 25_000 })).toEqual({ from: 9_000, to: 25_000 });
        expect(reviewStretch({ roll_tick_ms: 10_000 })).toEqual({ from: 9_000, to: null });
        expect(reviewStretch({})).toBeNull();
    });
});

describe('acceptRestGesture', () => {
    const actions = [{ kind: 'checker' }, { kind: 'checker', assist: { state: 'sure' } }, { kind: 'checker', assist: { state: 'sure' } }];
    const doc = (/** @type {any[]} */ as) => ({ document: { actions: as } });

    test('up to the end, marked as the end of the review', () => {
        expect(acceptRestGesture(doc(actions))).toEqual({ Kind: 'assist_accept', To: 3, Reviewed: true });
    });
    test('stops before what changed since the click, and before the stale suite', () => {
        const seen = [actions[0], actions[1], { kind: 'dance', assist: { state: 'sure' } }];
        expect(acceptRestGesture(doc(actions), seen)).toEqual({ Kind: 'assist_accept', To: 2, Reviewed: true });
        expect(acceptRestGesture(doc(actions), actions, 1)).toBeNull();
    });
    test('a decoding under way: the old suite no batch has reached is not taken as is, nor counted', () => {
        const stale = (/** @type {number} */ i) => i >= 2;
        expect(acceptRestGesture(doc(actions), actions, null, stale)).toEqual({ Kind: 'assist_accept', To: 2, Reviewed: true });
        expect(acceptRestCount(doc(actions), null, stale)).toBe(1);
        expect(acceptRestCount(doc(actions))).toBe(2);
    });
});
