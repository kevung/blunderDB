import { describe, test, expect } from 'vitest';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { SQUARES, bestiaryEntry, bestiaryLanguage, splitArkID, arkTarget, pointLabel, arkLetterOfPoint, arkPointOfLetter } from '../utils/arkBestiary.js';

const DOC = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../doc/source');

/** The glossary's bestiary rows, "Letter", "Point", "Animal — hint". */
function glossaryRows() {
    const rst = fs.readFileSync(path.join(DOC, 'glossaire.rst'), 'utf8');
    return [...rst.matchAll(/^\s+"([A-Z])", "([^"]+)", "([^"]+)"$/gm)].map((m) => ({ letter: m[1], point: m[2], text: m[3] }));
}

/**
 * msgid → msgstr of a .po, continuation lines joined.
 * @param {string} file
 */
function poCatalog(file) {
    const po = fs.readFileSync(file, 'utf8');
    /** @type {Map<string, string>} */
    const out = new Map();
    for (const m of po.matchAll(/^msgid ((?:".*"\n)+)msgstr ((?:".*"\n?)+)/gm)) {
        const join = (/** @type {string} */ s) => [...s.matchAll(/"(.*)"/g)].map((x) => x[1]).join('');
        out.set(join(m[1]), join(m[2]));
    }
    return out;
}

describe('the bestiary agrees with the glossary', () => {
    const rows = glossaryRows();

    test('same letters, same points, in the same order', () => {
        expect(rows.map((r) => r.letter)).toEqual(SQUARES.map((s) => s.letter));
        for (const r of rows) expect(String(bestiaryEntry(r.letter, 'fr')?.point)).toBe(r.point === 'barre' ? '25' : r.point);
    });

    test('French: the table of glossaire.rst', () => {
        for (const r of rows) {
            const e = bestiaryEntry(r.letter, 'fr');
            expect(`${e?.name} — ${e?.hint}`).toBe(r.text);
        }
    });

    test('English: the translation of the table in glossaire.po', () => {
        const po = poCatalog(path.join(DOC, 'locale/en/LC_MESSAGES/glossaire.po'));
        for (const r of rows) {
            const e = bestiaryEntry(r.letter, 'en');
            expect(`${e?.name} — ${e?.hint}`).toBe(po.get(r.text));
        }
    });

    test('every other interface language reads the English bestiary', () => {
        expect(['fr', 'en', 'de', 'ja'].map(bestiaryLanguage)).toEqual(['fr', 'en', 'en', 'en']);
        expect(bestiaryEntry('d', 'de')?.name).toBe(bestiaryEntry('D', 'en')?.name);
        expect(bestiaryEntry('x', 'fr')).toMatchObject({ letter: 'X', point: 0, name: '' });
        expect(bestiaryEntry('1', 'fr')).toBeNull();
    });
});

describe('splitArkID', () => {
    const join = (/** @type {string} */ s) =>
        splitArkID(s)
            .map((p) => p.text)
            .join('');

    test('compact: score, dice, cube, gates, rest', () => {
        expect(splitArkID('[34]65:x2(ymhfYMHF)m3hf3M3HF3')).toEqual([
            { field: 'score', text: '[34]' },
            { field: 'dice', text: '65' },
            { field: 'cube', text: ':x2' },
            { field: 'gates', text: '(ymhfYMHF)' },
            { field: 'rest', text: 'm3hf3M3HF3' }
        ]);
    });

    test('developed: one group per side', () => {
        const s = '[34]65:x2(ymhf)m3hf3(YMHF)M3HF3';
        expect(splitArkID(s).map((p) => p.field)).toEqual(['score', 'dice', 'cube', 'gates', 'rest', 'gates', 'rest']);
        expect(join(s)).toBe(s);
    });

    test('cube decision, centred cube, no gates', () => {
        expect(splitArkID('[11-9c]:X2?az15')).toEqual([
            { field: 'score', text: '[11-9c]' },
            { field: 'cube', text: ':X2?' },
            { field: 'rest', text: 'az15' }
        ]);
        expect(splitArkID('[$]21:(a)').map((p) => p.field)).toEqual(['score', 'dice', 'cube', 'gates']);
        expect(splitArkID('not an arkid')).toEqual([]);
    });
});

describe('a letter designates the square it names on the board as drawn', () => {
    // The opening position, Black (player 0) moving 24→1 and White 1→24; the bar of Black is 25.
    const start = () => {
        const points = Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 }));
        for (const [i, n] of [
            [24, 2],
            [13, 5],
            [8, 3],
            [6, 5]
        ])
            points[i] = { checkers: n, color: 0 };
        for (const [i, n] of [
            [1, 2],
            [12, 5],
            [17, 3],
            [19, 5]
        ])
            points[i] = { checkers: n, color: 1 };
        return points;
    };
    // [34]65:x2(ymhfYMHF)m3hf3M3HF3 — what each letter holds, whoever is on roll.
    const HELD = { y: 2, m: 5, h: 3, f: 5, Y: 2, M: 5, H: 3, F: 5 };

    for (const onRoll of [0, 1]) {
        test(`player ${onRoll + 1} on roll`, () => {
            const points = start();
            const flipped = onRoll === 1;
            for (const [letter, n] of Object.entries(HELD)) {
                const target = /** @type {{ point: number }} */ (arkTarget(letter, flipped));
                const owner = letter === letter.toLowerCase() ? onRoll : 1 - onRoll;
                expect(points[target.point]).toEqual({ checkers: n, color: owner });
                // The label is the player on roll's letter: the opponent's point q is its 25-q.
                const own = letter === letter.toLowerCase() ? letter : arkLetterOfPoint(25 - Number(arkPointOfLetter(letter))).toLowerCase();
                expect(pointLabel(target.point, flipped, 'letters')).toBe(own);
            }
            // The on-roll bar is the one a checker of the player on roll enters from.
            expect(arkTarget('z', flipped)).toEqual({ point: onRoll === 0 ? 25 : 0 });
            expect(arkTarget('Z', flipped)).toEqual({ point: onRoll === 0 ? 0 : 25 });
            expect(arkTarget('X', flipped)).toEqual({ cube: true });
        });
    }

    test('labels: numbers by default, letters, both', () => {
        expect([1, 23, 24].map((p) => pointLabel(p, false, 'numbers'))).toEqual(['1', '23', '24']);
        expect([1, 23, 24].map((p) => pointLabel(p, false, 'letters'))).toEqual(['a', 'w', 'y']);
        expect([1, 24].map((p) => pointLabel(p, true, 'both'))).toEqual(['y24', 'a1']);
    });
});
