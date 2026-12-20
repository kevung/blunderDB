/**
 * TranscriptionPanel.directPlay.test.js — le coup joué directement (ADR-0052).
 *
 * Le réducteur est éprouvé à part (transcriptionPlay.test.js) et le glissé qui
 * le fait avancer aussi (boardInteractions.test.js). Ce qui ne se voit qu'ici
 * est la couture avec le panneau :
 *
 *  - le jet saisi arme le plateau des coups de CE jet, en bout de document
 *    comme sur une Action relue ;
 *  - chaque pas joué réduit la liste des candidats, et le premier restant est
 *    présélectionné, par son rang chez le générateur ;
 *  - un coup légal achevé part seul — et sur une Action relue, il la remplace ;
 *  - un glissé hors des règles vide la liste, le dit en une ligne, et c'est
 *    Entrée qui l'enregistre avec le plateau obtenu ;
 *  - le double-clic sur une cellule du Transcript y ouvre un champ : Entrée
 *    écrit le coup tapé, Échap n'écrit rien.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    TranscriptionCandidates: vi.fn(),
    ListTranscriptions: vi.fn().mockResolvedValue([]),
    CreateTranscription: vi.fn(),
    OpenTranscription: vi.fn(),
    ApplyTranscriptionGesture: vi.fn(),
    TranscriptionMAT: vi.fn().mockResolvedValue('')
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({
    LegalMoves: vi.fn()
}));
vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetGammonNetTranscriptionPly: vi.fn(),
    GetGammonNetDisplayPly: vi.fn().mockResolvedValue(2),
    GetGammonNetAnalysisPly: vi.fn().mockResolvedValue(2)
}));

import { ApplyTranscriptionGesture, ListTranscriptions, TranscriptionCandidates } from '../../wailsjs/go/database/Database.js';
import { GetGammonNetTranscriptionPly, GetGammonNetDisplayPly, GetGammonNetAnalysisPly } from '../../wailsjs/go/main/Config.js';
import { LegalMoves } from '../../wailsjs/go/gui/App.js';

import { candidatesAnswer } from './helpers/transcriptionCandidates.js';
import TranscriptionPanel from '../components/TranscriptionPanel.svelte';
import { transcriptionHistoryActionStore, transcriptionListStore, transcriptionStore, clearTranscription } from '../stores/transcriptionStore.js';
import { quizPlayStore, quizPlayValidateStore } from '../stores/quizPlayStore.js';
import { selectedMoveStore } from '../stores/analysisStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { dragStep } from '../services/transcriptionPlay.js';
import { gestures, settle, press } from './helpers/transcriptionPanel.js';

const BLACK = 0;
const WHITE = 1;

function positionWith(/** @type {any} */ stacks, mover = BLACK, dice = [0, 0]) {
    const points = Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 }));
    for (const [point, [checkers, color]] of Object.entries(stacks)) points[Number(point)] = { checkers, color };
    return {
        id: 0,
        board: { points, bearoff: [0, 0] },
        cube: { owner: -1, value: 0 },
        dice,
        score: [7, 7],
        player_on_roll: mover,
        decision_type: 0
    };
}

const POSITION = positionWith({ 13: [5, BLACK], 8: [3, BLACK], 6: [5, BLACK], 11: [2, WHITE], 1: [2, WHITE] });

const step = (/** @type {number} */ from, /** @type {number} */ to) => ({ from, to, hit: false });

// Les coups de 6-1, dans l'ordre du GÉNÉRATEUR ; le classement 0-ply les rend
// dans un autre ordre, exprès : le geste envoyé au moteur porte le rang du
// générateur, l'écran celui du classement.
const PLAYS_61 = [
    { notation: '13/7 8/7', steps: [step(13, 7), step(8, 7)] },
    { notation: '13/7 13/12', steps: [step(13, 7), step(13, 12)] },
    { notation: '8/2 6/5', steps: [step(8, 2), step(6, 5)] }
];
const RANKED_61 = [
    { index: 0, move: '8/2 6/5', equity: 0.12 },
    { index: 1, move: '13/7 13/12', equity: 0.04, equityError: 0.08 },
    { index: 2, move: '13/7 8/7', equity: -0.1, equityError: 0.22 }
];

/** Un brouillon en bout de document, rien de relu. */
function atEnd() {
    return {
        document: { header: { match_length: 7, player1: 'Kévin', player2: 'Alice' }, actions: [], cursor: 0 },
        actions: [],
        games: [],
        next: { expects: 'checker', side: BLACK, position: POSITION, crawford: false },
        score: [0, 0],
        cursor: 0
    };
}

// Un document d'une Action : 61: 13/7 8/7 par le joueur 1. Le Cursor en bout
// (`cursor: 1`, rien sous lui) ou sur elle (`cursor: 0`, l'Entry chargée de
// ses dés et de son coup, comme `loadEntry` la pose).
const RECORDED = { side: BLACK, kind: 'checker', dice: [6, 1] };
function withOneAction(/** @type {number} */ cursor, /** @type {any} */ entry = undefined) {
    return {
        document: { header: { match_length: 7, player1: 'Kévin', player2: 'Alice' }, actions: [RECORDED], cursor },
        actions: [
            {
                index: 0,
                side: BLACK,
                kind: 'checker',
                before: positionWith({ 13: [5, BLACK], 8: [3, BLACK], 6: [5, BLACK], 11: [2, WHITE], 1: [2, WHITE] }, BLACK, [6, 1]),
                has_position: true,
                notation: '13/7 8/7',
                game_index: 0,
                game_number: 1,
                score: [0, 0],
                move_number: 1,
                inconsistencies: []
            }
        ],
        games: [{ number: 1, initial_score: [0, 0], crawford: false, finished: false, first: 0, last: 0 }],
        next: { expects: 'checker', side: WHITE, position: POSITION, crawford: false },
        entry: entry !== undefined ? entry : cursor === 0 ? { at: 0, replacing: true, side: BLACK, dice: [6, 1], selected: true, review: false, kind: 'checker', notation: '13/7 8/7' } : null,
        score: [0, 0],
        cursor
    };
}

const state = (/** @type {any} */ ann) => ({ id: 1, annotated: ann });
const selects = () => gestures().filter((/** @type {any} */ g) => g.Kind === 'select_candidate');
const rows = () => [...document.querySelectorAll('.candidates tbody tr')].map((tr) => tr.textContent);

/** Le coup joué au plateau, un glissé par pas. */
function drag(/** @type {number} */ from, /** @type {number} */ to) {
    quizPlayStore.update((/** @type {any} */ s) => dragStep(s, from, to));
}

/** Le brouillon en bout de document, le jet 6-1 tapé (dans l'ordre donné). */
async function rolled(first = 'Digit6', second = 'Digit1') {
    transcriptionStore.set(state(atEnd()));
    render(TranscriptionPanel);
    await tick();
    document.getElementById('transcriptionPanel')?.focus();
    await press(first);
    await press(second);
    await vi.waitFor(() => expect(rows()).toHaveLength(3));
    await vi.waitFor(() => expect(/** @type {any} */ (get(quizPlayStore))?.rolled).toBeTruthy());
}

/** Les quatre gestes d'une Action posée par ses pas, ceux qui précèdent exclus. */
function recorded() {
    const sent = gestures();
    const at = sent.findIndex((/** @type {any} */ g) => g.Kind === 'enter_play');
    expect(at, 'aucun enter_play envoyé').toBeGreaterThanOrEqual(2);
    return sent.slice(at - 2, at + 2);
}

beforeEach(() => {
    vi.clearAllMocks();
    /** @type {any} */ (ListTranscriptions).mockResolvedValue([]);
    /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(() => Promise.resolve(state(atEnd())));
    /** @type {any} */ (LegalMoves).mockImplementation((/** @type {any} */ pos) => {
        const [a, b] = pos.dice;
        return Promise.resolve((a === 6 && b === 1) || (a === 1 && b === 6) ? PLAYS_61 : []);
    });
    /** @type {any} */ (TranscriptionCandidates).mockResolvedValue(candidatesAnswer(PLAYS_61, RANKED_61, { dice: [6, 1] }));
    /** @type {any} */ (GetGammonNetTranscriptionPly).mockResolvedValue(0);
    transcriptionListStore.set([]);
    clearTranscription();
    quizPlayStore.set(null);
    selectedMoveStore.set(null);
    databasePathStore.set('/tmp/library.db');
    activeTabStore.set('transcription');
    statusBarModeStore.set('TRANSCRIBE');
});

afterEach(() => {
    cleanup();
    quizPlayStore.set(null);
});

describe('le jet saisi, le plateau joue ses coups', () => {
    test('le plateau est armé des coups de CE jet, et de lui seul', async () => {
        await rolled();
        const play = /** @type {any} */ (get(quizPlayStore));
        expect(play.rolled).toEqual([6, 1]);
        expect(play.plays).toHaveLength(3);
        expect(play.free).toBe(false);
    });

    test('chaque pas réduit la liste aux coups encore atteignables, dans l’ordre du classement', async () => {
        await rolled();
        drag(13, 7);
        await tick();
        const shown = rows();
        expect(shown).toHaveLength(2);
        expect(shown[0]).toContain('13/7 13/12');
        expect(shown[1]).toContain('13/7 8/7');
    });

    // La jointure : le premier de la liste réduite est le SECOND du générateur,
    // et c'est ce rang-là que le geste doit porter.
    test('le premier candidat restant est présélectionné, par son rang chez le générateur', async () => {
        await rolled();
        drag(13, 7);
        await vi.waitFor(() => expect(selects().at(-1)).toMatchObject({ Kind: 'select_candidate', Candidate: 1 }));
        expect(get(selectedMoveStore)).toBe('13/7 13/12');
    });

    test('j se déplace DANS la liste réduite', async () => {
        await rolled();
        drag(13, 7);
        await vi.waitFor(() => expect(selects().at(-1)).toMatchObject({ Kind: 'select_candidate', Candidate: 1 }));
        await press('KeyJ');
        await vi.waitFor(() => expect(selects().at(-1)).toMatchObject({ Kind: 'select_candidate', Candidate: 0 }));
    });

    test('un pas défait rend la liste entière', async () => {
        await rolled();
        drag(13, 7);
        await tick();
        expect(rows()).toHaveLength(2);
        await press('Backspace');
        await vi.waitFor(() => expect(rows()).toHaveLength(3));
    });

    describe('le pas joué n’est pas celui que le moteur écrit', () => {
        /** Le brouillon sur `stacks`, le jet 4-2 tapé , `plays` dans l’ordre du classement. */
        async function rolled42(/** @type {any} */ stacks, /** @type {any[]} */ plays) {
            const pos = positionWith(stacks);
            const ann = { ...atEnd(), next: { expects: 'checker', side: BLACK, position: pos, crawford: false } };
            /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(() => Promise.resolve(state(ann)));
            /** @type {any} */ (LegalMoves).mockImplementation(() => Promise.resolve(plays));
            const ranked = plays.map((p, index) => ({ index, move: p.notation, equity: -index / 10 }));
            /** @type {any} */ (TranscriptionCandidates).mockResolvedValue(candidatesAnswer(plays, ranked, { dice: [4, 2] }));
            transcriptionStore.set(state(ann));
            render(TranscriptionPanel);
            await tick();
            document.getElementById('transcriptionPanel')?.focus();
            await press('Digit4');
            await press('Digit2');
            await vi.waitFor(() => expect(rows()).toHaveLength(plays.length));
            await vi.waitFor(() => expect(/** @type {any} */ (get(quizPlayStore))?.rolled).toBeTruthy());
        }
        const play = (/** @type {string} */ notation) => ({
            notation,
            steps: notation.split(' ').map((hop) => {
                const [from, to] = hop.split('/').map(Number);
                return step(from, to);
            })
        });

        test('8/4 garde dans la liste le coup écrit 8/6 6/2', async () => {
            await rolled42({ 8: [1, BLACK], 6: [2, BLACK], 1: [2, WHITE] }, [play('8/4 6/4'), play('8/6 6/2'), play('6/2 6/4')]);
            drag(8, 4);
            await tick();
            expect(rows()).toHaveLength(2);
            // La liste écrit « 8/2 » le coup que le moteur rend « 8/6 6/2 ».
            expect(rows()[1]).toContain('8/2');
            drag(4, 2);
            await tick();
            expect(rows()).toHaveLength(1);
            expect(rows()[0]).toContain('8/2');
        });

        test('après 13/9, la liste n’est pas vide et un chiffre enregistre un coup que ce plateau atteint', async () => {
            await rolled42({ 24: [1, BLACK], 13: [1, BLACK], 1: [2, WHITE] }, [play('24/20 13/11'), play('13/11 11/7'), play('24/22 13/9'), play('24/22 22/18')]);
            drag(13, 9);
            await tick();
            expect(rows().map((/** @type {any} */ r) => /24\/22 13\/9|13\/7/.test(r))).toEqual([true, true]);
            await vi.waitFor(() => expect(selects().at(-1)).toEqual({ Kind: 'select_candidate', Candidate: 1, Steps: [step(13, 11), step(11, 7)] }));
            await press('Digit3');
            await vi.waitFor(() => expect(gestures().some((/** @type {any} */ g) => g.Kind === 'validate')).toBe(true));
            const sent = gestures();
            const before = sent.slice(
                0,
                sent.findIndex((/** @type {any} */ g) => g.Kind === 'validate')
            );
            expect(before.filter((/** @type {any} */ g) => g.Kind === 'select_candidate').at(-1)).toEqual({ Kind: 'select_candidate', Candidate: 1, Steps: [step(13, 11), step(11, 7)] });
        });
    });

    test('un coup légal achevé part à la validation, avec les dés dans l’ordre tapé', async () => {
        await rolled('Digit1', 'Digit6');
        drag(13, 7);
        drag(8, 7);
        await settle();
        expect(gestures().some((/** @type {any} */ g) => g.Kind === 'enter_play')).toBe(false);
        press('Enter');
        await vi.waitFor(() => expect(gestures().some((/** @type {any} */ g) => g.Kind === 'validate')).toBe(true));
        const [die1, die2, play, validate] = recorded();
        expect(die1).toEqual({ Kind: 'enter_die', Die: 1 });
        expect(die2).toEqual({ Kind: 'enter_die', Die: 6 });
        expect(play.Steps).toEqual([step(13, 7), step(8, 7)]);
        // Un coup LÉGAL ne porte pas de plateau : il n'a rien d'illégal à dire.
        expect(play.BoardAfter).toBeNull();
        expect(validate).toEqual({ Kind: 'validate' });
    });

    test('un coup à moitié joué n’enregistre rien', async () => {
        await rolled();
        drag(13, 7);
        await settle();
        expect(gestures().some((/** @type {any} */ g) => g.Kind === 'enter_play')).toBe(false);
    });
});

describe('le glissé hors des règles, puis Entrée', () => {
    test('la liste cède la place à une ligne, et rien ne part tout seul', async () => {
        await rolled();
        drag(13, 3);
        await tick();
        expect(/** @type {any} */ (get(quizPlayStore)).free).toBe(true);
        expect(rows()).toHaveLength(0);
        expect(document.querySelector('[data-testid="transcription-free-hint"]')?.textContent).toContain('Enter');
        await settle();
        expect(gestures().some((/** @type {any} */ g) => g.Kind === 'enter_play')).toBe(false);
    });

    test('Entrée enregistre les dés saisis, les pas et le plateau obtenu', async () => {
        await rolled();
        drag(13, 3);
        drag(6, 5);
        await tick();
        await press('Enter');
        await vi.waitFor(() => expect(gestures().some((/** @type {any} */ g) => g.Kind === 'validate')).toBe(true));
        const [die1, die2, play, validate] = recorded();
        expect(die1).toEqual({ Kind: 'enter_die', Die: 6 });
        expect(die2).toEqual({ Kind: 'enter_die', Die: 1 });
        expect(play.Steps).toEqual([step(13, 3), step(6, 5)]);
        // Le plateau part avec les pas : c'est lui qui dit ce qui s'est passé.
        expect(play.BoardAfter.points[3]).toEqual({ checkers: 1, color: BLACK });
        expect(play.BoardAfter.points[13].checkers).toBe(4);
        expect(validate).toEqual({ Kind: 'validate' });
    });

    // Le chiffre du jet suivant porte la validation du tour : il enregistre le
    // coup libre d'abord, puis commence le jet — jamais le candidat que le
    // moteur tenait sélectionné.
    test('le chiffre du jet suivant enregistre le coup libre, puis commence le jet', async () => {
        await rolled();
        drag(13, 3);
        await tick();
        await press('Digit4');
        await vi.waitFor(() => expect(gestures().filter((/** @type {any} */ g) => g.Kind === 'enter_die' && g.Die === 4)).toHaveLength(1));
        const kinds = gestures().map((/** @type {any} */ g) => g.Kind);
        const play = gestures().find((/** @type {any} */ g) => g.Kind === 'enter_play');
        expect(play.Steps).toEqual([step(13, 3)]);
        expect(play.BoardAfter).toBeTruthy();
        // Dans l'ordre : le coup libre validé, puis le dé du jet d'après.
        expect(kinds.lastIndexOf('validate')).toBeLessThan(kinds.lastIndexOf('enter_die'));
    });

    test('Retour arrière défait le pas hors des règles et rend la liste', async () => {
        await rolled();
        drag(13, 3);
        await tick();
        expect(rows()).toHaveLength(0);
        await press('Backspace');
        await vi.waitFor(() => expect(rows()).toHaveLength(3));
        expect(/** @type {any} */ (get(quizPlayStore)).free).toBe(false);
        expect(document.querySelector('[data-testid="transcription-free-hint"]')).toBeNull();
    });

    test('sans jet saisi, aucun coup n’est armé', async () => {
        transcriptionStore.set(state(atEnd()));
        render(TranscriptionPanel);
        await tick();
        await settle();
        expect(get(quizPlayStore)).toBeNull();
    });
});

describe('sur une Action relue', () => {
    /** Le brouillon, le Cursor mené sur la cellule par un clic : le plateau s'arme sans autre geste (ADR-0092). */
    async function onRecorded() {
        let cursor = 1;
        /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation((/** @type {any} */ _id, /** @type {any} */ gesture) => {
            if (gesture.Kind === 'cursor_back' || gesture.Kind === 'cursor_to') cursor = 0;
            return Promise.resolve(state(withOneAction(cursor)));
        });
        transcriptionStore.set(state(withOneAction(1)));
        render(TranscriptionPanel);
        await tick();
        document.getElementById('transcriptionPanel')?.focus();
        const cell = /** @type {HTMLElement} */ (document.querySelector('.transcript-view .cell[data-index="0"]'));
        await fireEvent.click(cell);
        await vi.waitFor(() => expect(document.querySelector('[data-testid="transcription-mode"]')?.getAttribute('data-mode')).toBe('edit'));
        await vi.waitFor(() => expect(/** @type {any} */ (get(quizPlayStore))?.rolled).toEqual([6, 1]));
        return cell;
    }

    test('ses dés arment le plateau, et un coup légal joué la REMPLACE', async () => {
        await onRecorded();
        await settle(30);
        drag(13, 7);
        drag(13, 12);
        await settle();
        get(quizPlayValidateStore)?.();
        await vi.waitFor(() => expect(gestures().some((/** @type {any} */ g) => g.Kind === 'validate')).toBe(true));
        const sent = gestures();
        // Le Cursor sur la cellule, puis l'Action retapée à sa place.
        expect(sent[0]).toEqual({ Kind: 'cursor_to', At: 0, Hole: false });
        const [die1, die2, play, validate] = recorded();
        expect(die1).toEqual({ Kind: 'enter_die', Die: 6 });
        expect(die2).toEqual({ Kind: 'enter_die', Die: 1 });
        expect(play.Steps).toEqual([step(13, 7), step(13, 12)]);
        expect(validate).toEqual({ Kind: 'validate' });
    });
});

describe('le coup tapé dans sa cellule (double-clic)', () => {
    const field = () => /** @type {HTMLInputElement | null} */ (document.querySelector('.transcript-view input.move-field'));

    async function openedOn(/** @type {any} */ ann) {
        transcriptionStore.set(state(ann));
        render(TranscriptionPanel);
        await tick();
        document.getElementById('transcriptionPanel')?.focus();
    }

    /** Le double-clic tel que le navigateur le livre : deux clics, puis dblclick. */
    async function doubleClick(/** @type {Element} */ cell) {
        await fireEvent.click(cell);
        await fireEvent.click(cell);
        await fireEvent.dblClick(cell);
        await tick();
    }

    beforeEach(() => {
        let cursor = 1;
        /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation((/** @type {any} */ _id, /** @type {any} */ gesture) => {
            if (gesture.Kind === 'cursor_back' || gesture.Kind === 'cursor_to') cursor = 0;
            return Promise.resolve(state(withOneAction(cursor)));
        });
    });

    test('la cellule devient un champ, pré-rempli de ses dés et de sa notation', async () => {
        await openedOn(withOneAction(1));
        await doubleClick(/** @type {Element} */ (document.querySelector('.transcript-view .cell[data-index="0"]')));
        await vi.waitFor(() => expect(field()).not.toBeNull());
        expect(field()?.value).toBe('61: 13/7 8/7');
        expect(document.activeElement).toBe(field());
    });

    test('Entrée écrit le coup tapé sur cette Action, dés de la cellule, même illégal', async () => {
        await openedOn(withOneAction(1));
        await doubleClick(/** @type {Element} */ (document.querySelector('.transcript-view .cell[data-index="0"]')));
        await vi.waitFor(() => expect(field()).not.toBeNull());
        await settle();
        const input = /** @type {HTMLInputElement} */ (field());
        await fireEvent.input(input, { target: { value: '13/3' } });
        await press('Enter', input);

        await vi.waitFor(() => expect(gestures().some((/** @type {any} */ g) => g.Kind === 'validate')).toBe(true));
        const sent = gestures();
        // Le Cursor y est allé une fois, pas deux : le second clic ne relance
        // pas le chemin.
        expect(sent.filter((/** @type {any} */ g) => g.Kind === 'cursor_to')).toHaveLength(1);
        const [die1, die2, play, validate] = recorded();
        expect(die1).toEqual({ Kind: 'enter_die', Die: 6 });
        expect(die2).toEqual({ Kind: 'enter_die', Die: 1 });
        expect(play.Steps).toEqual([step(13, 3)]);
        expect(play.BoardAfter.points[3]).toEqual({ checkers: 1, color: BLACK });
        expect(validate).toEqual({ Kind: 'validate' });
        expect(field()).toBeNull();
    });

    /** Ouvre le champ de la cellule 0, y tape `text` et valide. */
    async function typeInCell(/** @type {string} */ text) {
        await openedOn(withOneAction(1));
        await doubleClick(/** @type {Element} */ (document.querySelector('.transcript-view .cell[data-index="0"]')));
        await vi.waitFor(() => expect(field()).not.toBeNull());
        await settle();
        const input = /** @type {HTMLInputElement} */ (field());
        await fireEvent.input(input, { target: { value: text } });
        await press('Enter', input);
        await settle();
    }

    test('dés et coup se corrigent ensemble : une seule correction, validée', async () => {
        await typeInCell('42: 13/9 13/11');
        const [die1, die2, play, validate] = recorded();
        expect(die1).toEqual({ Kind: 'enter_die', Die: 4 });
        expect(die2).toEqual({ Kind: 'enter_die', Die: 2 });
        expect(play.Steps).toEqual([step(13, 9), step(13, 11)]);
        expect(validate).toEqual({ Kind: 'validate' });
        expect(gestures().filter((/** @type {any} */ g) => g.Kind === 'validate')).toHaveLength(1);
        expect(field()).toBeNull();
    });

    test('un double se tape avec son multiplicateur', async () => {
        await typeInCell('66: 13/7(2) 8/2(2)');
        const [die1, die2, play] = recorded();
        expect([die1.Die, die2.Die]).toEqual([6, 6]);
        expect(play.Steps).toEqual([step(13, 7), step(13, 7), step(8, 2), step(8, 2)]);
    });

    test('bar et off se lisent', async () => {
        await typeInCell('61: bar/24 6/off');
        const [, , play] = recorded();
        expect(play.Steps).toEqual([step(25, 24), step(6, -1)]);
    });

    test('le même jet dans l’autre ordre garde l’ordre de la cellule', async () => {
        await typeInCell('16: 13/7 8/7');
        const [die1, die2] = recorded();
        expect([die1.Die, die2.Die]).toEqual([6, 1]);
    });

    test('un texte sans « dés: » garde les dés de la cellule', async () => {
        await typeInCell('13/7 13/12');
        const [die1, die2, play] = recorded();
        expect([die1.Die, die2.Die]).toEqual([6, 1]);
        expect(play.Steps).toEqual([step(13, 7), step(13, 12)]);
    });

    test.each(['72: 13/7 8/7', '6: 13/7', '623: 13/7', 'ab: 13/7', ': 13/7'])('des dés illisibles (%s) laissent le champ ouvert, rien n’est deviné', async (text) => {
        await typeInCell(text);
        expect(field()).not.toBeNull();
        expect(gestures().some((/** @type {any} */ g) => g.Kind === 'enter_play' || g.Kind === 'enter_die')).toBe(false);
    });

    test('Échap ferme le champ et n’écrit rien', async () => {
        await openedOn(withOneAction(1));
        await doubleClick(/** @type {Element} */ (document.querySelector('.transcript-view .cell[data-index="0"]')));
        await vi.waitFor(() => expect(field()).not.toBeNull());
        await settle();
        const before = gestures().length;
        await press('Escape', /** @type {HTMLInputElement} */ (field()));
        await tick();
        expect(field()).toBeNull();
        await settle();
        expect(gestures()).toHaveLength(before);
    });

    test('un texte qui ne dit aucun coup laisse le champ ouvert', async () => {
        await openedOn(withOneAction(1));
        await doubleClick(/** @type {Element} */ (document.querySelector('.transcript-view .cell[data-index="0"]')));
        await vi.waitFor(() => expect(field()).not.toBeNull());
        await settle();
        const input = /** @type {HTMLInputElement} */ (field());
        await fireEvent.input(input, { target: { value: 'n’importe quoi' } });
        await press('Enter', input);
        await settle();
        expect(field()).not.toBeNull();
        expect(gestures().some((/** @type {any} */ g) => g.Kind === 'enter_play')).toBe(false);
    });

    test('les lettres tapées dans le champ n’atteignent pas la machine à touches', async () => {
        await openedOn(withOneAction(1));
        await doubleClick(/** @type {Element} */ (document.querySelector('.transcript-view .cell[data-index="0"]')));
        await vi.waitFor(() => expect(field()).not.toBeNull());
        await settle();
        const before = gestures().length;
        // `x` supprimerait l'Action, un chiffre recommencerait le jet.
        await press('KeyX', /** @type {HTMLInputElement} */ (field()));
        await press('Digit3', /** @type {HTMLInputElement} */ (field()));
        await settle();
        expect(gestures()).toHaveLength(before);
    });

    // La saisie en cours, dés tapés : la cellule en pointillés se tape de même.
    // C'est ce qui remplace le champ de notation du volet ✎.
    test('la cellule en pointillés d’une Action neuve se tape aussi, dés saisis', async () => {
        const pending = withOneAction(1, { at: 1, replacing: false, side: WHITE, dice: [5, 2], selected: false, review: false, kind: 'checker', notation: '' });
        /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(() => Promise.resolve(state(pending)));
        await openedOn(pending);
        const cell = /** @type {Element} */ (document.querySelector('.transcript-view .cell[data-pending="true"]'));
        expect(cell).not.toBeNull();
        await fireEvent.dblClick(cell);
        await vi.waitFor(() => expect(field()).not.toBeNull());
        expect(field()?.value).toBe('52: ');
        const input = /** @type {HTMLInputElement} */ (field());
        await fireEvent.input(input, { target: { value: '13/8 13/11' } });
        await press('Enter', input);

        await vi.waitFor(() => expect(gestures().some((/** @type {any} */ g) => g.Kind === 'enter_play')).toBe(true));
        const sent = gestures();
        expect(sent.some((/** @type {any} */ g) => g.Kind === 'cursor_back' || g.Kind === 'cursor_forward')).toBe(false);
        const [die1, die2, play] = recorded();
        expect(die1).toEqual({ Kind: 'enter_die', Die: 5 });
        expect(die2).toEqual({ Kind: 'enter_die', Die: 2 });
        // Le joueur 2 : sa notation se lit dans son repère, 25 − p.
        expect(play.Steps).toEqual([step(12, 17), step(12, 14)]);
    });

    test('sans ses deux dés, la cellule en pointillés ne s’ouvre pas', async () => {
        const pending = withOneAction(1, { at: 1, replacing: false, side: WHITE, dice: [5, 0], selected: false, review: false, kind: 'checker', notation: '' });
        await openedOn(pending);
        const cell = /** @type {Element} */ (document.querySelector('.transcript-view .cell[data-pending="true"]'));
        await fireEvent.dblClick(cell);
        await tick();
        expect(field()).toBeNull();
    });
});

describe('la profondeur du classement des coups', () => {
    test('le jet saisi demande la profondeur de transcription, jamais celle d’affichage ni d’analyse', async () => {
        /** @type {any} */ (GetGammonNetTranscriptionPly).mockResolvedValue(1);
        await rolled();
        const calls = /** @type {any} */ (TranscriptionCandidates).mock.calls;
        expect(calls.length).toBeGreaterThan(0);
        for (const [, ply] of calls) expect(ply).toBe(1);
        expect(GetGammonNetDisplayPly).not.toHaveBeenCalled();
        expect(GetGammonNetAnalysisPly).not.toHaveBeenCalled();
    });

    test('sans réglage lisible, le classement reste en 0-ply', async () => {
        /** @type {any} */ (GetGammonNetTranscriptionPly).mockRejectedValue(new Error('absent'));
        await rolled();
        for (const [, ply] of /** @type {any} */ (TranscriptionCandidates).mock.calls) expect(ply).toBe(0);
    });
});

describe('un coup joué à moitié survit à un abandon repris', () => {
    const steps = () => /** @type {any} */ (get(quizPlayStore))?.steps;

    test('r puis Échap le rend', async () => {
        await rolled();
        drag(13, 7);
        await press('KeyR');
        await settle();
        await press('Escape');
        await settle();
        expect(steps()).toMatchObject([{ from: 13, to: 7 }]);
    });

    test('un abandon annulé le rend, sans geste de plus', async () => {
        const resigned = withOneAction(1);
        /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation((/** @type {any} */ _id, /** @type {any} */ g) => {
            const typed = { ...atEnd(), entry: { at: 0, replacing: false, side: BLACK, dice: [6, 1], selected: true, kind: 'checker', notation: PLAYS_61[0].notation } };
            return Promise.resolve({ ...state(g.Kind === 'resign' ? resigned : typed), can_undo: true, can_redo: true });
        });
        await rolled();
        drag(13, 7);
        await press('KeyR');
        await press('Digit1');
        await vi.waitFor(() => expect(gestures().at(-1)?.Kind).toBe('resign'));
        await settle(30);
        expect(steps() ?? []).toEqual([]);
        transcriptionHistoryActionStore.set('undo');
        await vi.waitFor(() => expect(steps()).toMatchObject([{ from: 13, to: 7 }]));
        expect(rows()).toHaveLength(2);
        expect(gestures().at(-1)).toEqual({ Kind: 'undo' });
    });
});
