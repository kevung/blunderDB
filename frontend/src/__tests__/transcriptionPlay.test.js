/**
 * transcriptionPlay.test.js — T2.3 : le coup joué au plateau et ses dés déduits.
 *
 * Ce qui se mesure ici est PUR, donc mesurable sans plateau ni composant : les
 * jets encore compatibles après chaque pas, la déduction quand il n'en reste
 * qu'un, le refus de deviner quand il en reste deux, et le budget de gestes
 * d'ux.md §4.1 — quatre pas à la souris sous six secondes.
 *
 * Les coups légaux ne sont pas calculés ici : ils sont DONNÉS, comme le moteur
 * les rend. C'est tout l'intérêt du réducteur, qui ne connaît aucune règle du
 * backgammon et n'a donc rien à simuler pour être éprouvé.
 */

import { describe, test, expect } from 'vitest';
import { playHop, completedPlay } from '../services/quizPlay.js';
import { newBoardPlay, dragStep, canPlayFree, resetBoardPlay, undoBoardStep, stepsFromNotation, boardAfterSteps } from '../services/transcriptionPlay.js';

const BLACK = 0;
const WHITE = 1;

/** Une position : les piles données, le reste vide. */
function positionWith(/** @type {any} */ stacks, mover = BLACK) {
    const points = Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 }));
    for (const [point, [checkers, color]] of Object.entries(stacks)) {
        points[Number(point)] = { checkers, color };
    }
    return {
        id: 0,
        board: { points, bearoff: [0, 0] },
        cube: { owner: -1, value: 0 },
        dice: [0, 0],
        score: [7, 7],
        player_on_roll: mover,
        decision_type: 0
    };
}

const step = (/** @type {number} */ from, /** @type {number} */ to) => ({ from, to, hit: false });
const play = (/** @type {any[]} */ ...steps) => ({ steps, notation: steps.map((s) => `${s.from}/${s.to}`).join(' '), result: {} });

// Un milieu de partie ordinaire : cinq pions en 13, trois en 8, cinq en 6.
const POSITION = positionWith({ 13: [5, BLACK], 8: [3, BLACK], 6: [5, BLACK], 24: [2, BLACK] });

// Les coups légaux tels que le moteur les rendrait, jet par jet. Seuls les jets
// qui comptent pour ces tests sont posés : un jet absent est un jet sans coup,
// et il s'écarte de lui-même.
const BY_ROLL = [
    { dice: [6, 1], plays: [play(step(13, 7), step(8, 7)), play(step(13, 7), step(13, 12))] },
    { dice: [6, 2], plays: [play(step(13, 7), step(13, 11))] },
    { dice: [6, 6], plays: [play(step(13, 7), step(13, 7), step(8, 2), step(8, 2))] },
    { dice: [2, 1], plays: [play(step(13, 11), step(13, 12))] }
];

/** Un glissé : la source est choisie, le pion est lâché sur la destination. */
function drag(/** @type {any} */ state, /** @type {number} */ from, /** @type {number} */ to) {
    return playHop(state, from, to);
}

const done = (/** @type {any} */ state) => completedPlay(state) !== null;

describe('le coup d’un jet se joue pas à pas', () => {
    const rolled = () => newBoardPlay(POSITION, [BY_ROLL[0]], { rolled: [6, 1] });

    test('un pas ne laisse que les coups légaux qui le contiennent', () => {
        const state = drag(rolled(), 13, 7);
        expect(state.steps).toEqual([{ from: 13, to: 7 }]);
        expect(done(state)).toBe(false);
    });

    test('le second pas achève le coup', () => {
        const state = drag(drag(rolled(), 13, 7), 8, 7);
        expect(done(state)).toBe(true);
    });

    test('les quatre pas d’un double achèvent le coup', () => {
        let state = /** @type {any} */ (newBoardPlay(POSITION, [BY_ROLL[2]], { rolled: [6, 6] }));
        for (const [from, to] of [
            [13, 7],
            [13, 7],
            [8, 2],
            [8, 2]
        ]) {
            state = drag(state, from, to);
        }
        expect(done(state)).toBe(true);
        expect(state.steps).toHaveLength(4);
    });

    test('l’ordre des pas est libre', () => {
        expect(done(drag(drag(rolled(), 8, 7), 13, 7))).toBe(true);
    });

    test('un pas qu’aucun coup n’offre ne fait rien contraint', () => {
        const state = drag(rolled(), 13, 7);
        expect(drag(state, 6, 5).steps).toEqual([{ from: 13, to: 7 }]);
    });

    test('le dernier pas se défait sans reprendre le coup au début', () => {
        const back = undoBoardStep(drag(drag(rolled(), 13, 7), 8, 7));
        expect(back.steps).toEqual([{ from: 13, to: 7 }]);
        expect(back.board.points[7].checkers).toBe(1);
        expect(back.free).toBe(false);
    });
});

describe('le jet saisi : ses coups, et le glissé hors des règles (ADR-0052)', () => {
    // Le jet 6-1 tapé : la liste de départ n'est plus l'union des 21 jets.
    const rolled = () => newBoardPlay(POSITION, [BY_ROLL[0]], { rolled: [1, 6] });

    test('le jet saisi est porté tel qu’il a été tapé, et ouvre le glissé libre', () => {
        const state = rolled();
        expect(state.rolled).toEqual([1, 6]);
        expect(canPlayFree(state)).toBe(true);
        // Sans jet saisi, rien ne sort des règles : il n'y a pas de dés à écrire.
        expect(canPlayFree(newBoardPlay(POSITION, BY_ROLL))).toBe(false);
    });

    test('un glissé légal reste un pas légal, et le coup achevé se déduit', () => {
        let state = dragStep(rolled(), 13, 7);
        expect(state.free).toBe(false);
        state = dragStep(state, 8, 7);
        expect(state.free).toBe(false);
        expect(done(state)).toBe(true);
    });

    test('un glissé qu’aucun coup n’offre pose le pion, et le coup devient libre', () => {
        // 13/3 n'est un coup d'aucun jet : il se transcrit tout de même.
        const state = dragStep(rolled(), 13, 3);
        expect(state.free).toBe(true);
        expect(state.steps).toEqual([{ from: 13, to: 3 }]);
        expect(state.board.points[3]).toEqual({ checkers: 1, color: BLACK });
        expect(state.board.points[13].checkers).toBe(4);
    });

    test('depuis un point qui n’est pas une source légale, pourvu qu’il porte un pion du camp', () => {
        // Aucun coup de 6-1 ne part de 6.
        const state = dragStep(rolled(), 6, 2);
        expect(state.free).toBe(true);
        expect(state.board.points[2]).toEqual({ checkers: 1, color: BLACK });
        // Un point sans pion du camp au trait n'a rien à donner.
        expect(dragStep(rolled(), 5, 2).steps).toEqual([]);
    });

    test('sans jet saisi, un glissé hors des règles ne fait rien', () => {
        const state = dragStep(newBoardPlay(POSITION, BY_ROLL), 13, 3);
        expect(state.steps).toEqual([]);
        expect(state.free).toBe(false);
    });

    test('défaire le pas hors des règles rend un coup contraint', () => {
        let state = dragStep(rolled(), 13, 7);
        state = dragStep(state, 6, 2);
        expect(state.free).toBe(true);
        const back = undoBoardStep(state);
        expect(back.free).toBe(false);
        expect(back.steps).toEqual([{ from: 13, to: 7 }]);
        expect(back.rolled).toEqual([1, 6]);
    });

    test('le rejeu est libre dès le premier pas qui l’était', () => {
        let state = dragStep(rolled(), 6, 2);
        state = dragStep(state, 13, 7);
        state = dragStep(state, 8, 7);
        const back = undoBoardStep(state);
        expect(back.free).toBe(true);
        expect(back.steps).toEqual([
            { from: 6, to: 2 },
            { from: 13, to: 7 }
        ]);
    });

    test('remettre le plateau rend le coup contraint, jet gardé', () => {
        const state = resetBoardPlay(dragStep(rolled(), 13, 3), null);
        expect(state.free).toBe(false);
        expect(state.steps).toEqual([]);
        expect(state.rolled).toEqual([1, 6]);
    });
});

describe('la notation (ADR-0052)', () => {
    test('la notation se lit dans le repère du camp qui joue', () => {
        // Noir : la notation EST le numéro du modèle.
        expect(stepsFromNotation('13/7 8/7*', BLACK)).toEqual([
            { from: 13, to: 7 },
            { from: 8, to: 7 }
        ]);
        // Blanc : mover-relative, donc 25 − p ; la barre est le point 0.
        expect(stepsFromNotation('bar/22 6/off', WHITE)).toEqual([
            { from: 0, to: 3 },
            { from: 19, to: -1 }
        ]);
    });

    test('les pas d’une notation posent le plateau, frappe comprise', () => {
        const position = positionWith({ 13: [2, BLACK], 8: [2, BLACK], 7: [1, WHITE] });
        const board = boardAfterSteps(position.board, stepsFromNotation('13/7 8/7', BLACK), BLACK);
        expect(board.points[7]).toEqual({ checkers: 2, color: BLACK });
        // Le blot frappé est sur la barre de l'adversaire (le point 0 pour blanc).
        expect(board.points[0]).toEqual({ checkers: 1, color: WHITE });
    });
});

/** Les pions d'un camp : plateau, barre et sortis. */
function countOf(/** @type {any} */ board, /** @type {number} */ side) {
    return board.bearoff[side] + board.points.reduce((/** @type {number} */ n, /** @type {any} */ p) => n + (p.color === side ? p.checkers : 0), 0);
}

describe('un coup écrit contre une autre position ne crée ni ne perd de pion', () => {
    const position = positionWith({ 13: [2, BLACK], 8: [1, BLACK], 7: [2, WHITE], 1: [1, WHITE] });

    test('un pas depuis un point vide, ou la barre vide, ne pose rien', () => {
        const board = boardAfterSteps(position.board, stepsFromNotation('6/4 bar/20', BLACK), BLACK);
        expect(countOf(board, BLACK)).toBe(3);
        expect(countOf(board, WHITE)).toBe(3);
        expect(board.points[4].checkers).toBe(0);
        expect(board.points[20].checkers).toBe(0);
    });

    test('un pas sur un point tenu par l’adversaire ne le retourne pas', () => {
        const board = boardAfterSteps(position.board, stepsFromNotation('13/7', BLACK), BLACK);
        expect(board.points[7]).toEqual({ checkers: 2, color: WHITE });
        expect(countOf(board, BLACK)).toBe(3);
        expect(countOf(board, WHITE)).toBe(3);
    });

    test('les pas se jouent dans l’ordre où ils sont jouables, comme au moteur', () => {
        const board = boardAfterSteps(position.board, stepsFromNotation('6/2 13/6', BLACK), BLACK);
        expect(board.points[2]).toEqual({ checkers: 1, color: BLACK });
        expect(countOf(board, BLACK)).toBe(3);
    });

    test('un glissé libre sur un point adverse ne pose pas le pion', () => {
        const state = newBoardPlay(position, [], { rolled: [6, 5] });
        const next = dragStep(state, 13, 7);
        expect(next.board.points[7]).toEqual({ checkers: 2, color: WHITE });
        expect(countOf(next.board, WHITE)).toBe(3);
    });
});

describe('la barre ne se vise pas', () => {
    test.each([
        ['adverse', 0],
        ['la sienne', 25]
    ])('un pion lâché sur %s reste où il était', (_name, bar) => {
        const pos = positionWith({ 6: [2, BLACK], 3: [1, WHITE] });
        const state = newBoardPlay(pos, [{ dice: [2, 1], plays: [play(step(6, 4))] }], { rolled: [2, 1] });
        expect(dragStep(state, 6, bar)).toBe(state);
    });

    test('une frappe y envoie toujours le pion adverse', () => {
        const pos = positionWith({ 6: [2, BLACK], 3: [1, WHITE] });
        const state = dragStep(newBoardPlay(pos, [{ dice: [2, 1], plays: [play(step(6, 4))] }], { rolled: [2, 1] }), 6, 3);
        expect(state.board.points[0]).toMatchObject({ checkers: 1, color: WHITE });
        expect(state.free).toBe(true);
    });
});
