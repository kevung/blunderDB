/**
 * documentImport.refonte.test.js — ce que la vérification réécrite tient sans composant : chaque
 * état d'entrée joignable par un filtre, le contexte d'un XGID lu et corrigé champ par champ, et
 * le plateau en place qui compte pion par pion.
 */
import { describe, test, expect } from 'vitest';
import { SHEET_FILTERS, SHEET_GROUPS, groupOfFilters, sheetCategory, toTreat } from '../stores/documentImportStore.js';
import { parseContext, awayOf, scoreField, patchXgid, checkerTotals } from '../utils/xgidContext.js';
import { applyCheckerStep } from '../utils/boardInteractions.js';

describe('the filters', () => {
    test('every counter belongs to exactly one filter', () => {
        for (const f of SHEET_FILTERS) {
            const holders = Object.entries(SHEET_GROUPS).filter(([, fs]) => fs.includes(f));
            expect(
                holders.map(([g]) => g),
                f
            ).toHaveLength(1);
        }
        expect(groupOfFilters(['uncertain', 'to-verify'])).toBe('to-verify');
        expect(groupOfFilters(['sure'])).toBe('');
    });
    test('a complete entry is with the sure ones, not to treat', () => {
        const e = /** @type {any} */ ({ state: 'to-verify', complete: true, verified: false, fields: [] });
        expect(sheetCategory(e)).toBe('complete');
        expect(toTreat(e)).toBe(false);
        expect(SHEET_GROUPS.unseen).toContain('complete');
    });
});

describe('the context of an XGID', () => {
    const start = 'XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10';
    test('read field by field, the score as points away', () => {
        const c = parseContext('1:-1:-1:63:2:0:1:5:10');
        expect(c).toMatchObject({ cube: 1, owner: -1, turn: -1, dice: '63', length: 5 });
        expect(awayOf(/** @type {any} */ (c))).toEqual({ bottom: 3, top: 5 });
        expect(awayOf(/** @type {any} */ (parseContext(start)))).toBeNull();
    });
    test('a score away is a match at the longer distance, Crawford when one side is at 1', () => {
        expect(scoreField({ bottom: 3, top: 5 })).toBe('2:0:0:5');
        expect(scoreField({ bottom: 1, top: 4 })).toBe('3:0:1:4');
        expect(scoreField(null)).toBe('0:0:0:0');
    });
    test('patched where asked, kept elsewhere', () => {
        expect(patchXgid(start, { dice: '52', cube: '1:1' })).toBe('XGID=-b----E-C---eE---c-e----B-:1:1:1:52:0:0:0:0:10');
        expect(patchXgid('p2', { dice: '52' })).toBe('p2');
        expect(checkerTotals(start)).toEqual([15, 15]);
    });
});

describe('the board in place counts checker by checker', () => {
    const pos = () => {
        const points = Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 }));
        points[6] = { checkers: 5, color: 0 };
        points[19] = { checkers: 5, color: 1 };
        return /** @type {any} */ ({ board: { points, bearoff: [10, 10] } });
    };
    test('a click adds to the owner, Shift gives the point to the other side, a right click removes', () => {
        expect(applyCheckerStep(pos(), 6, 1, false).board.points[6]).toEqual({ checkers: 6, color: 0 });
        expect(applyCheckerStep(pos(), 19, 1, false).board.points[19]).toEqual({ checkers: 6, color: 1 });
        expect(applyCheckerStep(pos(), 6, 1, true).board.points[6]).toEqual({ checkers: 1, color: 1 });
        expect(applyCheckerStep(pos(), 3, 1, true).board.points[3]).toEqual({ checkers: 1, color: 1 });
        const less = applyCheckerStep(pos(), 6, -1, false);
        expect(less.board.points[6]).toEqual({ checkers: 4, color: 0 });
        expect(less.board.bearoff).toEqual([11, 10]);
    });
    test('never more than 15 of a colour', () => {
        const p = pos();
        p.board.points[6].checkers = 15;
        expect(applyCheckerStep(p, 8, 1, false).board.points[8].checkers).toBe(0);
    });
});
