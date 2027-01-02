import { describe, expect, it } from 'vitest';
import { createTracker, ETA_MIN_MS, STEPS, stepOf, formatRemaining } from '../services/assistAvancement.js';

const at = (/** @type {number} */ now, paused = false, key = 'k') => ({ key, now, paused });
/** The view, its progress given loosely. @param {ReturnType<typeof createTracker>} tr @param {object} p @param {ReturnType<typeof at>} a @returns {any} */
const see = (tr, p, a) => tr.observe(/** @type {any} */ (p), a);

describe('stepOf', () => {
    it('counts the sub-steps of the dice pass in its own step, in order', () => {
        const scale = stepOf(/** @type {any} */ ({ stage: 'dice', part: 'scale', done: 10, total: 10 }));
        const background = stepOf(/** @type {any} */ ({ stage: 'dice', part: 'background', done: 1, total: 10 }));
        const read = stepOf(/** @type {any} */ ({ stage: 'dice', part: 'read', done: 1, total: 100 }));
        expect([scale.step, background.step, read.step]).toEqual([1, 1, 1]);
        expect(scale.fraction).toBeLessThanOrEqual(background.fraction);
        expect(background.fraction).toBeLessThanOrEqual(read.fraction);
    });

    it('the provisional reading of the start comes before the settings, and the step does not go back after it', () => {
        const provisional = stepOf(/** @type {any} */ ({ stage: 'dice', part: 'provisional', done: 10, total: 10 }));
        const scale = stepOf(/** @type {any} */ ({ stage: 'dice', part: 'scale', done: 0, total: 10 }));
        expect(provisional.step).toBe(1);
        expect(provisional.fraction).toBeLessThanOrEqual(scale.fraction);
    });

    it('places the decoding by the instant it has written up to', () => {
        expect(stepOf(/** @type {any} */ ({ stage: 'decoding', atMs: 30_000, durationMs: 60_000 }))).toEqual({ step: 3, fraction: 0.5 });
    });
});

describe('createTracker', () => {
    it('weights the global bar by the steps, and never moves it back', () => {
        const tr = createTracker();
        const a = see(tr, { stage: 'dice', part: 'read', done: 50, total: 100, durationMs: 60_000 }, at(0));
        const b = see(tr, { stage: 'dice', part: 'scale', done: 1, total: 10 }, at(1));
        expect(a.pct).toBeGreaterThan(STEPS[0].weight * 100);
        expect(b.pct).toBe(a.pct);
        expect(a.steps.map((/** @type {any} */ s) => s.state)).toEqual(['done', 'current', 'todo', 'todo']);
        expect(a.readMs).toBe(30_000);
    });

    it('waits for a measured rate before saying the time left, and freezes it in pause', () => {
        const tr = createTracker();
        const p = (/** @type {number} */ done) => ({ stage: 'dice', part: 'read', done, total: 100, durationMs: 60_000 });
        expect(see(tr, p(0), at(0)).remainingMs).toBeNull();
        expect(see(tr, p(1), at(ETA_MIN_MS / 2)).remainingMs).toBeNull();
        const v = see(tr, p(20), at(ETA_MIN_MS * 2));
        expect(v.remainingMs).toBeGreaterThan(0);
        const paused = see(tr, p(20), at(ETA_MIN_MS * 10, true));
        expect(paused.paused).toBe(true);
        expect(paused.remainingMs).toBe(v.remainingMs);
    });

    it('starts again with another key, and says done at the end', () => {
        const tr = createTracker();
        see(tr, { stage: 'rests', done: 9, total: 10 }, at(0));
        expect(see(tr, { stage: 'prepare' }, at(1, false, 'other')).pct).toBe(0);
        const done = see(tr, { stage: 'done' }, at(2, false, 'other'));
        expect(done.done).toBe(true);
        expect(done.pct).toBe(100);
        expect(done.remainingMs).toBe(0);
        expect(done.steps.every((/** @type {any} */ s) => s.state === 'done')).toBe(true);
    });
});

describe('formatRemaining', () => {
    it('says nothing without an estimate', () => {
        expect(formatRemaining(null)).toBe('');
        expect(formatRemaining(90_000)).toBe('2 min');
        expect(formatRemaining(30_000)).toBe('30 s');
    });
});
