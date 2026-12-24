/**
 * transcriptionAssist.js — le parcours dans l'ordre : jamais d'acceptation au-delà de la première
 * Proposition qui n'est pas sûre, et la raison d'un coup que personne n'a vu.
 */

import { describe, test, expect } from 'vitest';
import { acceptUpToPlan, afterUserActions, firstUnsure, reasonText } from '../services/transcriptionAssist.js';

const doc = (/** @type {any[]} */ states) => ({ document: { actions: states.map((s) => (s ? { kind: 'checker', assist: { state: s } } : { kind: 'checker' })) } });

describe('acceptUpToPlan', () => {
    test('all sure up to the cursor: one gesture, the cursor’s cell included', () => {
        expect(acceptUpToPlan(doc([null, 'sure', 'sure', 'check']), 2)).toEqual({ gesture: { Kind: 'assist_accept', To: 3 }, goTo: null });
    });

    test('a first check before the cursor: accepted up to it, not it, and the cursor leads there', () => {
        const ann = doc([null, 'sure', 'check', 'sure', 'sure']);
        expect(firstUnsure(ann)).toBe(2);
        expect(acceptUpToPlan(ann, 4)).toEqual({ gesture: { Kind: 'assist_accept', To: 2 }, goTo: 2 });
    });

    test('the first Proposition is the unsure one: nothing to accept, the cursor goes to it', () => {
        expect(acceptUpToPlan(doc([null, 'uncertain', 'sure']), 2)).toEqual({ gesture: null, goTo: 1 });
    });

    test('nothing greyed, changed or less sure than when it was clicked', () => {
        const ann = doc(['sure', 'sure', 'sure', 'sure']);
        const { actions } = ann.document;
        expect(acceptUpToPlan(ann, 3, actions, 2).gesture).toEqual({ Kind: 'assist_accept', To: 2 });
        expect(acceptUpToPlan(ann, 3, actions, 0)).toEqual({ gesture: null, goTo: null });
        const other = actions.with(1, { ...actions[1], kind: 'unrecorded' });
        expect(acceptUpToPlan(ann, 3, other).gesture).toEqual({ Kind: 'assist_accept', To: 1 });
        expect(acceptUpToPlan(ann, 3, doc(['sure', 'check', 'sure', 'sure']).document.actions).gesture).toEqual({ Kind: 'assist_accept', To: 1 });
    });

    test('an unsure one past the cursor does not matter', () => {
        expect(acceptUpToPlan(doc(['sure', 'sure', 'check']), 1)).toEqual({ gesture: { Kind: 'assist_accept', To: 2 }, goTo: null });
    });
});

test('the rank that follows the last action of the user, a play only proposed being his', () => {
    expect(afterUserActions([{ kind: 'checker' }, { kind: 'checker', assist: { state: 'check' } }])).toBe(1);
    expect(afterUserActions([{ kind: 'checker' }, { kind: 'checker', assist: { state: 'check', play_only: true } }])).toBe(2);
    expect(afterUserActions([])).toBe(0);
});

describe('reasonText', () => {
    const t = (/** @type {string} */ key) => key;

    test('an uncertain play with no reason is a play never seen; a sure or doubtful one with none says nothing', () => {
        expect(reasonText({ state: 'uncertain' }, '', t)).toBe('transcription.assist.reason.unseen');
        expect(reasonText({ state: 'check' }, '', t)).toBe('');
        expect(reasonText({ state: 'uncertain', reason: 'gameEnd' }, '', t)).toBe('transcription.assist.reason.gameEnd');
    });
});
