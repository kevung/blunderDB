/**
 * assistRecalc.js — ce qu'un geste fait au décodage : recaler, arrêter, ou ne rien faire. Les documents
 * sont ceux du moteur (`assist-gestures.json`, écrit par le test Go TestAssist_GesturesAPanelMeets).
 */

import { describe, test, expect } from 'vitest';
import { changeOf, follow, requestFrom } from '../services/assistRecalc.js';
import { anchorSlot } from '../services/assistDecoding.js';
import { said } from './helpers/assistGestures.js';

/** @param {string} story @param {number} [step] the gesture, the last one by default */
function changeIn(story, step = said[story].length - 1) {
    const { gesture, moved, actions } = said[story][step];
    return changeOf(gesture.Kind, moved, said[story][step - 1].actions, actions);
}

describe('changeOf', () => {
    test.each([
        ['another play, the dice kept', 'otherPlay', 4],
        ['another roll', 'otherRoll', 4],
        ['a play of the user corrected', 'correctUser', 2],
        ['an insertion', 'insert', 4],
        ['a roll typed at the end', 'typedAtTheEnd', 9]
    ])('%s: the rest is decoded again after it', (_, story, at) => {
        expect(changeIn(story)).toEqual({ kind: 'edit', at });
    });

    test('a double and its take inserted together are one correction, undone and given again', () => {
        const { actions } = said.doubledBefore[1];
        const change = changeIn('doubledBefore', 1);
        expect(change).toEqual({ kind: 'edit', at: 5 });
        // Decoded again after the take: nothing is asked between a double and its answer.
        expect(anchorSlot(requestFrom({ id: 1, key: 'k', trace: { v: 1 }, at: 0 }, 5, actions), actions)).toBe(6);
        expect(changeIn('doubledBefore', 2)).toEqual({ kind: 'edit', at: 4, moved: 'undo' });
        expect(changeIn('doubledBefore', 3)).toEqual({ kind: 'edit', at: 5, moved: 'redo' });
    });

    test('a Repère moved, on a Proposition or before them, holds and what follows is decoded again', () => {
        expect(changeIn('proposedTime')).toMatchObject({ kind: 'edit', at: 4 });
        expect(changeIn('userTime')).toMatchObject({ kind: 'edit', at: 2 });
    });

    test.each([
        ['one of the user, and undone', 'deleteUser', 2],
        ['that deletion undone', 'deleteUser', 3],
        ['a group of the user', 'deleteTyped', 1],
        ['the group redone', 'deleteTyped', 3],
        ['a Proposition corrected first', 'deleteCorrected', 3],
        ['behind the line looked at', 'deleteBehind', 3],
        ['a roll of the user with a proposed play', 'deletePlayOnly', 2],
        ['one accepted', 'deleteAccepted', 5],
        ['the next accepted', 'deleteAccepted', 6]
    ])('a deletion stops, whoever wrote what is deleted: %s', (_, story, step) => {
        expect(changeIn(story, step)).toEqual({ kind: 'stop' });
    });

    test('a roll then a resignation takes the rest of the game away: it stops, undone and redone', () => {
        for (const step of [1, 2, 3]) expect(changeIn('resignedOnRoll', step), `step ${step}`).toEqual({ kind: 'stop' });
    });

    test('confirming, one at a time or in bulk, undone and redone: nothing', () => {
        for (const [story, step] of /** @type {[string, number][]} */ ([
            ['confirm', 2],
            ['confirm', 3],
            ['confirm', 4],
            ['bulk', 1],
            ['bulk', 2],
            ['bulk', 3],
            ['playOnlyConfirm', 2]
        ]))
            expect(changeIn(story, step), `${story} ${step}`).toEqual({ kind: 'none' });
    });

    test('what the user does without writing is nothing', () => {
        for (const step of [1, 2, 3, 4, 5]) expect(changeIn('otherRoll', step)).toEqual({ kind: 'none' });
    });

    test.each([
        ['one taken back', 'withdrawOne', 1],
        ['taken back again', 'withdrawOne', 3],
        ['all of them', 'withdrawAll', 1],
        ['the play proposed on a roll typed', 'playOnly', 1],
        ['one deleted', 'deleteProposed', 2],
        ['deleted again', 'deleteProposed', 4],
        ['in a group with an action of the user', 'deleteMixed', 1]
    ])('a Proposition removed stops: %s', (_, story, step) => {
        expect(changeIn(story, step)).toEqual({ kind: 'stop' });
    });

    test('a batch is never a correction: shorter than the old suite, the same start, or other plays', () => {
        for (const [story, step] of /** @type {[string, number][]} */ ([
            ['firstLot', 1],
            ['firstLot', 2],
            ['sameStart', 1],
            ['sameStart', 2],
            ['otherLot', 1],
            ['dieUnderLot', 3],
            ['doubled', 7],
            ['restated', 1]
        ]))
            expect(changeIn(story, step), `${story} ${step}`).toEqual({ kind: 'none', lot: 1 });
        expect(changeIn('sameWhole')).toEqual({ kind: 'none' });
    });

    test('a batch that writes the line looked at on its way starts over from it', () => {
        expect(changeIn('pickedUnderLot', 3)).toEqual({ kind: 'edit', at: 4, restart: true });
        expect(changeIn('pickedUnderLot', 4)).toEqual({ kind: 'stop', lot: -1 });
    });

    test('a batch undone stops, whatever it left the document looking like', () => {
        for (const [story, step] of /** @type {[string, number][]} */ ([
            ['firstLot', 3],
            ['firstLot', 4],
            ['sameStart', 3],
            ['sameStart', 4],
            ['otherLot', 2],
            ['restated', 2]
        ]))
            expect(changeIn(story, step), `${story} ${step}`).toEqual({ kind: 'stop', lot: -1 });
        expect(changeIn('firstLot', 5)).toEqual({ kind: 'none', lot: 1 });
    });
});

describe('follow', () => {
    const trace = { v: 1 };
    const decoded = { request: { id: 1, key: 'k', trace, at: 2, decoded: false }, stale: false, lots: 2 };
    const doc = said.recalculation[0].actions;
    const underway = () => ({ request: requestFrom({ id: 1, key: 'k', trace, at: 0 }, 2, doc), stale: false, lots: 1 });

    /** Plays a story from `decoding` on. @param {string} story @param {any} decoding */
    const through = (story, decoding, from = 1, to = said[story].length) => {
        for (let i = from; i < to; i++) decoding = follow(decoding, changeIn(story, i), said[story][i].actions);
        return decoding;
    };

    test('after a finished decoding, a correction asks again from it, the trace and its key kept', () => {
        const next = through('otherPlay', decoded);
        expect(next).toMatchObject({ request: { id: 1, key: 'k', trace, at: 4 }, stale: true, lots: 0 });
        expect(next.request.decoded).toBeUndefined();
    });

    test('asked again, a provisional trace stays open', () => {
        expect(requestFrom({ id: 1, key: 'k', trace, at: 0, open: true }, 2, doc).open).toBe(true);
        expect('open' in requestFrom({ id: 1, key: 'k', trace, at: 0 }, 2, doc)).toBe(false);
    });

    test('a confirmation leaves the very same request', () => {
        expect(through('confirm', decoded).request).toBe(decoded.request);
        expect(through('bulk', decoded)).toEqual(decoded);
    });

    test('a correction before the anchor takes the older of the two, one after it lets the decoding find out', () => {
        const at4 = { ...underway(), request: requestFrom({ id: 1, key: 'k', trace, at: 0 }, 4, doc) };
        expect(through('correctUser', at4).request).toMatchObject({ at: 2 });
        const at2 = underway();
        expect(through('otherPlay', at2)).toEqual({ request: at2.request, stale: true, lots: 0 });
    });

    test('a decoding that failed is asked again by any correction', () => {
        const failed = { ...underway(), request: { ...underway().request, failed: true } };
        const next = through('proposedTime', failed);
        expect(next.request).not.toBe(failed.request);
        expect(next.request).toMatchObject({ at: 2 });
        expect(next.request.failed).toBeUndefined();
    });

    test('a Repère moved past every Proposition of a finished decoding asks nothing', () => {
        expect(through('lateTime', decoded)).toEqual(decoded);
    });

    test('a group with a Proposition removed again after an undo leaves the decoding stopped', () => {
        const gone = follow(decoded, changeIn('deleteMixed', 1), said.deleteMixed[1].actions);
        expect(gone.request.stopped).toBe(true);
        expect(through('deleteMixed', gone, 2).request.stopped).toBe(true);
    });

    test('two corrections close together: the older one is where it starts', () => {
        const first = follow(decoded, changeIn('otherPlay'), said.otherPlay.at(-1).actions);
        expect(through('correctUser', first).request).toMatchObject({ at: 2 });
    });

    test('a recalculation undone stops and what it had replaced is out of date again; the correction undone, it holds', () => {
        let d = through('recalculation', decoded, 1, 4);
        expect(d).toMatchObject({ request: { at: 2 }, stale: true, lots: 0 });
        d = through('recalculation', d, 4, 5);
        expect(d).toMatchObject({ stale: false, lots: 1 });
        expect(d.request.stopped).toBeFalsy();
        d = through('recalculation', d, 5, 6);
        expect(d).toMatchObject({ request: { stopped: true }, stale: true });
        const { request } = d;
        d = through('recalculation', d, 6, 7);
        expect(d).toMatchObject({ stale: false });
        d = through('recalculation', d, 7, 8);
        expect(d).toMatchObject({ stale: true });
        d = through('recalculation', d, 8, 9);
        expect(d).toMatchObject({ stale: false, lots: 1 });
        // Ctrl+Z and Ctrl+Y are never a request.
        expect(d.request).toBe(request);
    });

    test('stopped, a new correction is a request, from the hole the decoding had left', () => {
        const stopped = { ...underway(), request: { ...underway().request, stopped: true } };
        const next = through('otherPlay', stopped);
        expect(next.request).toMatchObject({ at: 2 });
        expect(next.request.stopped).toBeUndefined();
    });
});
