import { describe, test, expect } from 'vitest';
import { stepRate, rateKeyDirection } from '../utils/videoRate.js';

// The panels cover [ and ] through the component; these cases reach no panel test.
describe('videoRate', () => {
    test('a sparse list of speeds steps to the next one it holds', () => {
        expect(stepRate(1, 1, [0.5, 1, 2])).toBe(2);
    });

    test('Ctrl+Alt (AltGr) still steps, Meta never does', () => {
        const key = (/** @type {string} */ k, extra = {}) => /** @type {KeyboardEvent} */ (/** @type {any} */ ({ key: k, metaKey: false, ...extra }));
        expect(rateKeyDirection(key('[', { altKey: true, ctrlKey: true }))).toBe(-1);
        expect(rateKeyDirection(key('[', { metaKey: true }))).toBe(0);
    });
});
