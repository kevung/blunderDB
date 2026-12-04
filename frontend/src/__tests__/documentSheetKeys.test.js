import { describe, it, expect } from 'vitest';
import { initialKeyState, feedKey, digitOf, cycleCube, fixOf, causeQueue, nextInQueue, captionProposal } from '../utils/documentSheetKeys.js';

/**
 * Une suite de touches : les actions rendues, et l'état final.
 * @param {...(string|Record<string, any>)} keys
 */
function type(...keys) {
    let state = initialKeyState();
    const actions = [];
    for (const k of keys) {
        const ev = typeof k === 'string' ? (/^[0-9]$/.test(k) ? { key: k, code: `Digit${k}` } : { key: k }) : k;
        const r = feedKey(state, ev);
        actions.push(r ? r.action : null);
        if (r) state = r.state;
    }
    return { actions, state };
}

describe('documentSheetKeys : la saisie à la chaîne', () => {
    it('deux chiffres de 1 à 6 valident les dés, le premier seul attend', () => {
        const { actions, state } = type('6', '3');
        expect(actions).toEqual([{ type: 'pending' }, { type: 'dice', dice: '63' }]);
        expect(state).toEqual(initialKeyState());
    });

    it('les chiffres se lisent sur la touche : la rangée AZERTY sans Maj compte', () => {
        expect(digitOf({ key: '&', code: 'Digit1' })).toBe(1);
        expect(digitOf({ key: '5', code: 'Numpad5' })).toBe(5);
        expect(type({ key: '-', code: 'Digit6' }, { key: '&', code: 'Digit1' }).actions[1]).toEqual({ type: 'dice', dice: '61' });
    });

    it('0 seul valide sans dés ; 7 à 9 ne sont pas des dés', () => {
        expect(type('0').actions).toEqual([{ type: 'dice', dice: '00' }]);
        expect(type('7').actions).toEqual([null]);
        const second = type('4', '9');
        expect(second.actions[1]).toEqual({ type: 'pending' });
        expect(second.state.typed).toBe('4');
    });

    it('Retour arrière oublie le premier dé tapé', () => {
        expect(type('4', 'Backspace').state).toEqual(initialKeyState());
    });

    it('M puis deux chiffres : points restants en bas puis en haut ; M 0 : money', () => {
        const { actions, state } = type('m', '3', '5');
        expect(actions).toEqual([{ type: 'pending' }, { type: 'pending' }, { type: 'score', away: { bottom: 3, top: 5 } }]);
        expect(state.mode).toBe('dice');
        expect(type('M', '0').actions[1]).toEqual({ type: 'score', away: null });
    });

    it('en mode score, une lettre n’est pas prise et ne valide rien', () => {
        const { actions, state } = type('m', 't');
        expect(actions[1]).toBeNull();
        expect(state.mode).toBe('score');
    });

    it('P puis une page et Entrée : la page de fin ; P Entrée seul : la page courante (0)', () => {
        expect(type('p', '1', '2', 'Enter').actions[3]).toEqual({ type: 'page', page: 12 });
        expect(type('p', 'Enter').actions[1]).toEqual({ type: 'page', page: 0 });
    });

    it('T, C, Maj+C, point et Entrée', () => {
        expect(type('t').actions[0]).toEqual({ type: 'turn' });
        expect(type('c').actions[0]).toEqual({ type: 'cube', step: 1 });
        expect(type({ key: 'C', shiftKey: true }).actions[0]).toEqual({ type: 'cube', step: -1 });
        expect(type({ key: '.', shiftKey: true }).actions[0]).toEqual({ type: 'redo' });
        expect(type('Enter').actions[0]).toEqual({ type: 'accept' });
    });

    it('Ctrl, Alt, Méta et les autres lettres restent aux raccourcis de la planche', () => {
        expect(feedKey(initialKeyState(), { key: 'c', ctrlKey: true })).toBeNull();
        expect(feedKey(initialKeyState(), { key: '6', code: 'Digit6', altKey: true })).toBeNull();
        expect(feedKey(initialKeyState(), { key: 'v' })).toBeNull();
        expect(feedKey(initialKeyState(), { key: 'T', shiftKey: true })).toBeNull();
    });

    it('le videau tourne centré, 2 bas, 2 haut, 4 bas… et revient au centre', () => {
        expect(cycleCube('0:0', 1)).toBe('1:1');
        expect(cycleCube('1:1', 1)).toBe('1:-1');
        expect(cycleCube('1:-1', 1)).toBe('2:1');
        expect(cycleCube('6:-1', 1)).toBe('0:0');
        expect(cycleCube('0:0', -1)).toBe('6:-1');
    });

    it('la correction à refaire garde videau, trait et score, jamais les dés', () => {
        const before = { dice: '63', cube: '0:0', turn: '1', score: '0:0:0:0' };
        expect(fixOf(before, { ...before, dice: '52', cube: '1:-1' })).toEqual({ cube: '1:-1' });
        expect(fixOf(before, { ...before, dice: '52' })).toBeNull();
    });
});

describe('documentSheetKeys : la file par cause', () => {
    const entries = [
        { rank: 1, fields: ['checkers'] },
        { rank: 2, fields: ['dice'] },
        { rank: 3, fields: ['turn', 'dice'] },
        { rank: 4, fields: ['cube'] },
        { rank: 5, fields: ['dice'] }
    ];
    const order = ['dice', 'cube', 'turn', 'checkers'];

    it('groupe par première cause dans l’ordre donné, l’ordre du document dans un groupe', () => {
        const q = causeQueue(entries, (e) => e.fields, order);
        expect(q.entries.map((e) => e.rank)).toEqual([2, 3, 5, 4, 1]);
        expect(q.groups).toEqual([
            ['dice', 3],
            ['cube', 1],
            ['checkers', 1]
        ]);
    });

    it('la suivante dans la file reprend au début, null quand elle est seule', () => {
        const q = causeQueue(entries, (e) => e.fields, order).entries;
        expect(nextInQueue(q, 5)?.rank).toBe(4);
        expect(nextInQueue(q, 1)?.rank).toBe(2);
        expect(nextInQueue([q[0]], q[0].rank)).toBeNull();
    });
});

describe('documentSheetKeys : la légende', () => {
    it('lit le jet et le trait nommés à côté du diagramme', () => {
        const entry = {
            reasons: {
                dice: 'dice 6-3 named beside the diagram, none drawn: one source, not confirmed',
                turn: 'the player on roll named beside the diagram by colour only: one source, not confirmed'
            }
        };
        expect(captionProposal(entry)).toEqual({ dice: '63', turn: true });
        expect(captionProposal({ reasons: { dice: 'a roll is named beside the diagram and not read, none drawn' } })).toBeNull();
        expect(captionProposal({})).toBeNull();
    });
});
