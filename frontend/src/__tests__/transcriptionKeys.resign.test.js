/**
 * transcriptionKeys.resign.test.js — la ligne « tout | r puis 1/2/3 » d'ux.md §3.
 *
 * Deux touches, un niveau, et une sortie : `Échap` entre les deux rend la main
 * à l'état d'avant sans avoir rien créé. C'est le seul état de la machine qui
 * détourne les chiffres des dés, et c'est ce que ce fichier tient — un `5`
 * entre `r` et son niveau ne doit surtout pas retomber sur un dé.
 */

import { describe, test, expect } from 'vitest';
import { PHASE, COMMAND, initialKeyState } from '../services/transcriptionKeys.js';
import { driver } from './helpers/transcriptionKeys.js';

describe('la résignation', () => {
    test('r ouvre l’attente du niveau et ne crée rien', () => {
        const d = driver();
        const result = d.press('KeyR');
        expect(result.handled).toBe(true);
        expect(d.state.phase).toBe(PHASE.RESIGN);
        expect(d.commands).toEqual([]);
    });

    test('r puis 1, 2, 3 ou Entrée crée la résignation du niveau correspondant', () => {
        for (const [code, level] of /** @type {[string, number][]} */ ([
            ['Digit1', 1],
            ['Digit2', 2],
            ['Digit3', 3],
            ['Enter', 1]
        ])) {
            const d = driver();
            d.press('KeyR');
            d.press(code);
            expect(d.commands).toEqual([{ kind: COMMAND.RESIGN, value: level }]);
            expect(d.state.phase).toBe(PHASE.DICE);
        }
    });

    // ux.md §4.2 : « résignation gammon | r 2 | 2 K ».
    test('budget : résignation gammon = 2 touches', () => {
        const d = driver();
        d.press('KeyR');
        d.press('Digit2');
        expect(d.presses).toBe(2);
        expect(d.commands).toEqual([{ kind: COMMAND.RESIGN, value: 2 }]);
    });

    test('Échap annule sans effet et rend l’état d’avant', () => {
        const d = driver({ candidates: 5 });
        d.press('Digit3');
        d.press('Digit1');
        d.press('KeyJ');
        const before = d.state;
        d.press('KeyR');
        expect(d.state.phase).toBe(PHASE.RESIGN);
        d.press('Escape');
        // Le même état, à l'identique : les dés, le rang choisi, la phase.
        expect(d.state).toEqual(before);
        expect(d.kinds()).not.toContain(COMMAND.RESIGN);
    });

    test('Échap depuis un état vierge rend un état vierge', () => {
        const d = driver();
        d.press('KeyR');
        d.press('Escape');
        expect(d.state).toEqual(initialKeyState());
        expect(d.commands).toEqual([]);
    });

    // `4` suit backgammon : le match entier, un forfait et non une résignation
    // de quatre points — la partie et le match vont à l'adversaire.
    test('r puis 4 abandonne le match', () => {
        const d = driver();
        d.press('KeyR');
        const result = d.press('Digit4');
        expect(result.handled).toBe(true);
        expect(d.commands).toEqual([{ kind: COMMAND.FORFEIT }]);
        expect(d.state).toEqual(initialKeyState());
    });

    // Le piège que la phase existe pour éviter : 4 à 6 sont des dés partout
    // ailleurs ; 5 et 6 ne sont pas des niveaux.
    test('entre r et son niveau, rien ne retombe sur les dés', () => {
        for (const code of ['Digit5', 'Digit6']) {
            const d = driver();
            d.press('KeyR');
            const result = d.press(code);
            expect(result.handled).toBe(true);
            expect(d.state.phase).toBe(PHASE.RESIGN);
            expect(d.commands).toEqual([]);
        }
        const d = driver();
        d.press('KeyR');
        d.press('KeyJ');
        d.press('KeyD');
        expect(d.commands).toEqual([]);
        expect(d.state.phase).toBe(PHASE.RESIGN);
    });

    test('r se presse dans tous les états, y compris devant une offre de videau', () => {
        for (const expects of ['checker', 'opening', 'dance', 'take']) {
            const d = driver({ expects });
            d.press('KeyR');
            d.press('Digit1');
            expect(d.commands).toEqual([{ kind: COMMAND.RESIGN, value: 1 }]);
        }
    });

    test('R majuscule, Ctrl-R et Alt-R ne sont pas la touche de la résignation', () => {
        for (const extra of [{ shiftKey: true }, { ctrlKey: true }, { altKey: true }, { metaKey: true }]) {
            const d = driver();
            expect(d.press('KeyR', extra).handled).toBe(false);
            expect(d.state.phase).toBe(PHASE.DICE);
        }
    });
});
