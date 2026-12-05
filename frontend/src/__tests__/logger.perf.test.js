/**
 * Tests for logger.perf — instrumentation de performance.
 *
 * Vérifie que :
 * - perf() retourne la valeur de fn (sync et async)
 */
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { logger } from '../utils/logger.js';

describe('logger.perf', () => {
    beforeEach(() => {
        // Neutraliser l'API Performance pour des mesures prévisibles
        vi.spyOn(performance, 'mark').mockImplementation(() => /** @type {PerformanceMark} */ (/** @type {unknown} */ (undefined)));
        vi.spyOn(performance, 'measure').mockReturnValue(/** @type {PerformanceMeasure} */ (/** @type {unknown} */ ({ duration: 5 })));
        vi.spyOn(performance, 'clearMarks').mockImplementation(() => {});
        vi.spyOn(performance, 'clearMeasures').mockImplementation(() => {});
    });

    afterEach(() => {
        vi.restoreAllMocks();
        vi.unstubAllEnvs();
    });

    test('Test 1 — retourne la valeur de fn synchrone', () => {
        const result = logger.perf('test-sync', () => 42);
        expect(result).toBe(42);
    });

    test('Test 2 — retourne une promesse résolue pour fn async', async () => {
        const result = logger.perf('test-async', async () => 42);
        await expect(result).resolves.toBe(42);
    });
});
