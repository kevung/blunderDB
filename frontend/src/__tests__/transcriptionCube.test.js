/**
 * transcriptionCube.test.js — la valeur du videau tapée sur une fin de partie : les touches
 * ne changent de sens que sur une fin proposée, les chiffres restent des dés ailleurs.
 */

import { describe, test, expect } from 'vitest';
import { COMMAND, MODE, initialKeyState, pressKey } from '../services/transcriptionKeys.js';
import { gameEndAt, nextCubeValue } from '../services/transcriptionCube.js';
import { key } from './helpers/transcriptionKeys.js';

/** @type {{ expects: string, mode: string, cubeEnd?: boolean, shown?: boolean }} */
const onEnd = { expects: 'checker', mode: MODE.EDIT, cubeEnd: true };
const press = (/** @type {KeyboardEvent} */ event, context = onEnd) => pressKey(initialKeyState(), event, context);

describe('les touches du videau', () => {
    test('1, 2, 4, 8 disent la valeur, au pavé numérique aussi', () => {
        for (const [code, value] of /** @type {[string, number][]} */ ([
            ['Digit1', 1],
            ['Digit2', 2],
            ['Digit4', 4],
            ['Digit8', 8],
            ['Numpad4', 4],
            ['Numpad8', 8]
        ])) {
            const result = press(key(code));
            expect(result.handled).toBe(true);
            expect(result.commands).toEqual([{ kind: COMMAND.CUBE_VALUE, value }]);
        }
    });

    test('+ double et − divise, quelle que soit la disposition', () => {
        // AZERTY : + est Maj+= ; − la touche 6. Seul le caractère produit compte.
        expect(press(key('Equal', { key: '+', shiftKey: true })).commands).toEqual([{ kind: COMMAND.CUBE_VALUE, step: 1 }]);
        expect(press(key('NumpadAdd', { key: '+' })).commands).toEqual([{ kind: COMMAND.CUBE_VALUE, step: 1 }]);
        expect(press(key('Digit6', { key: '-' })).commands).toEqual([{ kind: COMMAND.CUBE_VALUE, step: -1 }]);
        expect(press(key('NumpadSubtract', { key: '-' })).commands).toEqual([{ kind: COMMAND.CUBE_VALUE, step: -1 }]);
    });

    test('ailleurs, les chiffres restent des dés et + − ne sont pas pris', () => {
        const context = { expects: 'checker', mode: MODE.ENTRY };
        expect(press(key('Digit2'), context).commands).toEqual([{ kind: COMMAND.DIE, value: 2 }]);
        expect(press(key('Equal', { key: '+', shiftKey: true }), context).handled).toBe(false);
        expect(press(key('Minus', { key: '-' }), context).handled).toBe(false);
    });

    test('sur une fin que la vidéo ne fait que montrer, les chiffres vont aux dés', () => {
        const context = { ...onEnd, mode: MODE.ENTRY, shown: true };
        expect(press(key('Digit2'), context).commands).toEqual([{ kind: COMMAND.DIE, value: 2 }]);
        // AZERTY : la touche 6 sans Maj produit « - », qui ne doit pas diviser le videau.
        expect(press(key('Digit6', { key: '-' }), context).commands).toEqual([{ kind: COMMAND.DIE, value: 6 }]);
        expect(press(key('Equal', { key: '+', shiftKey: true }), context).handled).toBe(false);
    });

    test('sur une fin, 3 et Ctrl+− ne disent aucune valeur', () => {
        expect(press(key('Digit3')).commands.some((c) => c.kind === COMMAND.CUBE_VALUE)).toBe(false);
        expect(press(key('Minus', { key: '-', ctrlKey: true })).handled).toBe(false);
    });
});

describe('nextCubeValue', () => {
    test('une valeur tapée, ou la valeur doublée, divisée sans descendre sous 1', () => {
        expect(nextCubeValue({ value: 4 }, 1)).toBe(4);
        expect(nextCubeValue({ step: 1 }, 2)).toBe(4);
        expect(nextCubeValue({ step: -1 }, 2)).toBe(1);
        expect(nextCubeValue({ step: -1 }, 1)).toBe(null);
    });
});

/** Black plays twice, then doubles and White passes, the end proposed; a second game follows. */
function annotated(/** @type {any} */ reasons = {}) {
    const kinds = ['checker', 'checker', 'double', 'pass', 'checker'];
    return {
        cursor: 3,
        document: {
            actions: kinds.map((kind, i) => /** @type {any} */ ({ kind, side: i % 2, ...(reasons[i] ? { assist: { state: 'uncertain', reason: reasons[i] } } : {}) }))
        },
        actions: kinds.map((kind, i) => ({ index: i, kind, game_index: i < 4 ? 0 : 1 })),
        games: [
            { first: 0, last: 3, finished: true, points_won: 2 },
            { first: 4, last: 4, finished: false, points_won: 0 }
        ]
    };
}

describe('gameEndAt', () => {
    test('la passe et le double qu’elle refuse nomment la fin, sa valeur lue des points', () => {
        const a = annotated({ 2: 'gameEnd', 3: 'gameEnd' });
        expect(gameEndAt(a, 3)).toEqual({ end: 3, value: 2, proposed: true });
        expect(gameEndAt(a, 2)).toEqual({ end: 3, value: 2, proposed: true });
        expect(gameEndAt(a, 1)).toBe(null);
        expect(gameEndAt(a, 4)).toBe(null);
    });

    test('une fin de l’utilisateur n’est proposée que si la partie porte des doubles tapés par la valeur', () => {
        expect(gameEndAt(annotated(), 3)?.proposed).toBe(false);
        expect(gameEndAt(annotated({ 0: 'cubeValue' }), 3)?.proposed).toBe(true);
    });

    test('un abandon divise les points par son niveau', () => {
        const a = annotated();
        a.document.actions[3] = { kind: 'resign', side: 1, level: 2, assist: { state: 'uncertain', reason: 'gameEnd' } };
        a.games[0].points_won = 4;
        expect(gameEndAt(a, 3)).toEqual({ end: 3, value: 2, proposed: true });
        expect(gameEndAt(a, 2)).toBe(null);
    });
});
