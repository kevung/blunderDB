import { describe, test, expect, beforeEach } from 'vitest';
import { initLanguage, LOCALES } from '../i18n/index.js';
import { formatDate, formatDateTime, formatNumber, formatPercent, pluralCategory } from '../utils/format.js';

/**
 * Guards formatDate/formatDateTime/formatNumber/formatPercent/pluralCategory
 * (#213): every one of them must follow the active UI language, not a
 * hardcoded locale or the browser's own — that mismatch is exactly the bug
 * this utility replaces (see format.js's header comment).
 */
describe('formatDate / formatDateTime', () => {
    beforeEach(async () => {
        await initLanguage('en');
    });

    test.each(LOCALES)('%s formats a known date without throwing, and it is not empty', async (locale) => {
        await initLanguage(locale);
        const out = formatDate('2026-09-03T12:00:00Z');
        expect(out).not.toBe('');
        expect(out).toMatch(/2026/);
    });

    test('date order changes with the active language (en vs ja)', async () => {
        await initLanguage('en');
        const en = formatDate('2026-09-03T12:00:00Z');
        await initLanguage('ja');
        const ja = formatDate('2026-09-03T12:00:00Z');
        expect(en).not.toBe(ja);
        // en-US: month first; ja: year first (both ISO-adjacent orders differ).
        expect(en.indexOf('09')).toBeLessThan(en.indexOf('2026'));
        expect(ja.indexOf('2026')).toBeLessThan(ja.indexOf('09'));
    });

    test('formatDateTime appends a time component', async () => {
        await initLanguage('en');
        const dateOnly = formatDate('2026-09-03T14:30:00Z');
        const withTime = formatDateTime('2026-09-03T14:30:00Z');
        expect(withTime.length).toBeGreaterThan(dateOnly.length);
    });

    test('empty/invalid input returns the empty string', () => {
        expect(formatDate('')).toBe('');
        expect(formatDate(null)).toBe('');
        expect(formatDate('not-a-date')).toBe('');
        expect(formatDateTime(undefined)).toBe('');
    });
});

describe('formatNumber / formatPercent', () => {
    beforeEach(async () => {
        await initLanguage('en');
    });

    test('grouping separator changes with the active language (en vs de)', async () => {
        await initLanguage('en');
        const en = formatNumber(1234.5);
        await initLanguage('de');
        const de = formatNumber(1234.5);
        expect(en).not.toBe(de);
        expect(en).toContain(','); // en-US groups with a comma
        expect(de).toContain('.'); // de groups with a period
    });

    test('formatPercent renders a ratio as a percentage', async () => {
        await initLanguage('en');
        expect(formatPercent(0.1234, { minimumFractionDigits: 2 })).toBe('12.34%');
    });

    test('non-numeric input returns the empty string', () => {
        expect(formatNumber(null)).toBe('');
        expect(formatNumber(NaN)).toBe('');
        expect(formatPercent(undefined)).toBe('');
    });
});

describe('pluralCategory', () => {
    test('English only has one/other', async () => {
        await initLanguage('en');
        expect(pluralCategory(1)).toBe('one');
        expect(pluralCategory(0)).toBe('other');
        expect(pluralCategory(5)).toBe('other');
    });

    test('Russian has one/few/many categories English lacks (n===1 is not enough)', async () => {
        await initLanguage('ru');
        expect(pluralCategory(1)).toBe('one');
        expect(pluralCategory(2)).toBe('few');
        expect(pluralCategory(5)).toBe('many');
    });
});

describe('formatIsoDay', () => {
    test('reads the calendar day, whatever the time suffix, without a timezone slide', async () => {
        const { formatIsoDay, formatDate } = await import('../utils/format.js');
        expect(formatIsoDay('2025-03-02T00:00:00Z')).toBe(formatDate(new Date(2025, 2, 2)));
        expect(formatIsoDay('2025-03-02')).toBe(formatDate(new Date(2025, 2, 2)));
        expect(formatIsoDay('')).toBe('');
        expect(formatIsoDay('n/a')).toBe('n/a');
    });
});

describe('parseIsoDayUtc', () => {
    test('reads the UTC day a backend date text starts with, null without one', async () => {
        const { parseIsoDayUtc } = await import('../utils/format.js');
        const day = Date.UTC(2025, 4, 17);
        // Go's time.String text, which WebKitGTK's Date refuses whole.
        expect(parseIsoDayUtc('2025-05-17 00:00:00 +0000 UTC')).toBe(day);
        expect(parseIsoDayUtc('2025-05-17T23:30:00-05:00')).toBe(day);
        expect(parseIsoDayUtc('2025-05-17')).toBe(day);
        expect(parseIsoDayUtc('')).toBeNull();
        expect(parseIsoDayUtc(null)).toBeNull();
        expect(parseIsoDayUtc('n/a')).toBeNull();
    });
});

/**
 * Formatters are cached per language: the cached text must equal a direct Intl call, and a
 * language change must reach the next call instead of reusing the previous locale's formatter.
 */
describe('b', () => {
    const WHEN = new Date(2026, 8, 3, 14, 5);

    describe('cached Intl formatters', () => {
        beforeEach(async () => {
            await initLanguage('en');
        });

        test('a repeated call gives the same text as a direct Intl call', () => {
            for (let i = 0; i < 2; i++) {
                expect(formatDate(WHEN)).toBe(new Intl.DateTimeFormat('en', { year: 'numeric', month: '2-digit', day: '2-digit' }).format(WHEN));
                expect(formatDateTime(WHEN)).toBe(new Intl.DateTimeFormat('en', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }).format(WHEN));
                expect(formatNumber(1234567.891, { maximumFractionDigits: 1 })).toBe(new Intl.NumberFormat('en', { maximumFractionDigits: 1 }).format(1234567.891));
                expect(formatPercent(0.256)).toBe(new Intl.NumberFormat('en', { style: 'percent' }).format(0.256));
            }
        });

        test('different options are not served by the same formatter', () => {
            expect(formatNumber(1.5, { minimumFractionDigits: 3 })).toBe('1.500');
            expect(formatNumber(1.5, { maximumFractionDigits: 0 })).toBe('2');
            expect(formatNumber(1.5)).toBe('1.5');
        });

        test('a language change reaches the next call', async () => {
            const enNumber = formatNumber(1234567.5);
            const enDate = formatDateTime(WHEN);
            await initLanguage('de');
            expect(formatNumber(1234567.5)).toBe(new Intl.NumberFormat('de').format(1234567.5));
            expect(formatNumber(1234567.5)).not.toBe(enNumber);
            expect(formatDateTime(WHEN)).toBe(new Intl.DateTimeFormat('de', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }).format(WHEN));
            expect(formatDateTime(WHEN)).not.toBe(enDate);
            await initLanguage('en');
            expect(formatNumber(1234567.5)).toBe(enNumber);
        });

        test('plural rules follow the language', async () => {
            await initLanguage('ru');
            expect(pluralCategory(3)).toBe('few');
            await initLanguage('en');
            expect(pluralCategory(3)).toBe('other');
        });
    });
});
