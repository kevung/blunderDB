import { describe, test, expect, vi } from 'vitest';
import { GRADE_BANDS, gradeForPR, makeGradeBandPlugin } from '../components/stats/gradeBands.js';

describe('GRADE_BANDS', () => {
    test('first band starts at 0', () => {
        expect(GRADE_BANDS[0].min).toBe(0);
    });

    test('last band ends at Infinity', () => {
        expect(GRADE_BANDS[GRADE_BANDS.length - 1].max).toBe(Infinity);
    });

    test('bands are contiguous (each min === previous max)', () => {
        for (let i = 1; i < GRADE_BANDS.length; i++) {
            expect(GRADE_BANDS[i].min).toBe(GRADE_BANDS[i - 1].max);
        }
    });

    test('each band names a --grade-N token', () => {
        for (const band of GRADE_BANDS) {
            expect(band.token).toMatch(/^--grade-[1-6]$/);
        }
    });
});

describe('gradeForPR', () => {
    test.each([
        [0, 'World Class'],
        [1.9, 'World Class'],
        [2.0, 'Expert'],
        [3.5, 'Expert'],
        [4.0, 'Advanced'],
        [6.0, 'Intermediate'],
        [9.0, 'Casual'],
        [12.0, 'Beginner'],
        [20, 'Beginner']
    ])('PR %s → %s', (pr, grade) => {
        expect(gradeForPR(pr)).toBe(grade);
    });
});

describe('makeGradeBandPlugin', () => {
    test('returns a plugin object with id and beforeDraw', () => {
        const plugin = /** @type {{ id: string, beforeDraw: (chart: any) => void }} */ (makeGradeBandPlugin(GRADE_BANDS));
        expect(plugin.id).toBe('gradeBands');
        expect(typeof plugin.beforeDraw).toBe('function');
    });

    test('beforeDraw does not throw with a mock chart', () => {
        const plugin = /** @type {{ id: string, beforeDraw: (chart: any) => void }} */ (makeGradeBandPlugin(GRADE_BANDS));
        const mockChart = {
            ctx: {
                save: vi.fn(),
                restore: vi.fn(),
                beginPath: vi.fn(),
                rect: vi.fn(),
                clip: vi.fn(),
                fillRect: vi.fn(),
                fillStyle: ''
            },
            chartArea: { top: 0, bottom: 300, left: 0, right: 400 },
            scales: {
                y: { getPixelForValue: (/** @type {number} */ v) => 300 - v * 10 }
            }
        };
        expect(() => plugin.beforeDraw(mockChart)).not.toThrow();
    });

    test('beforeDraw skips rendering when y scale is missing', () => {
        const plugin = /** @type {{ id: string, beforeDraw: (chart: any) => void }} */ (makeGradeBandPlugin(GRADE_BANDS));
        const ctx = { save: vi.fn(), restore: vi.fn(), fillRect: vi.fn() };
        plugin.beforeDraw({ ctx, chartArea: {}, scales: {} });
        expect(ctx.fillRect).not.toHaveBeenCalled();
    });
});
