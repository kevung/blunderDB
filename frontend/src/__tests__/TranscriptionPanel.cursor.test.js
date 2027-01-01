/**
 * TranscriptionPanel.cursor.test.js — T1.6 : le Cursor se promène.
 *
 * Ce que le panneau doit à la vue et que la vue ne peut pas tenir seule : une
 * touche `h`/`l` ou un clic sur une cellule demande au moteur de déplacer le
 * Cursor (`cursor_back`/`cursor_forward`, `cursor_to` d'un clic, qui rechargent l'Action visée), puis
 * le panneau REMONTE le reste de l'écran — le plateau suit `annotated.cursor`
 * tout seul, mais les candidats sont une Évaluation, jamais stockée (ADR-0045
 * règle 8), et doivent être redemandés avec le coup joué présélectionné.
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

import { ApplyTranscriptionGesture, TranscriptionCandidates } from '../../wailsjs/go/database/Database.js';
import { LegalMoves } from '../../wailsjs/go/gui/App.js';

import { candidatesAnswer } from './helpers/transcriptionCandidates.js';
import TranscriptionPanel from '../components/TranscriptionPanel.svelte';
import { transcriptionStore, transcriptionKeyStore, clearTranscription } from '../stores/transcriptionStore.js';
import { selectedMoveStore } from '../stores/analysisStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { blankPosition as POSITION, gestures } from './helpers/transcriptionPanel.js';

const ACTIONS = [
    { side: 0, kind: 'opening', dice: [3, 1] },
    { side: 0, kind: 'checker', dice: [3, 1] },
    { side: 1, kind: 'checker', dice: [5, 2] }
];
const NOTATIONS = ['', '8/5 6/5', '13/8 13/11'];

/** L'annoté que le moteur rend, le Cursor où on le lui demande. */
function annotated(/** @type {number} */ cursor, actions = ACTIONS) {
    return {
        document: { header: { match_length: 7, player1: 'Kévin', player2: 'Alice' }, actions, cursor },
        actions: actions.map((a, index) => ({
            index,
            side: a.side,
            kind: a.kind,
            before: POSITION(a.dice),
            has_position: a.kind !== 'opening',
            notation: NOTATIONS[index] ?? '24/23 13/11',
            game_index: 0,
            game_number: 1,
            score: [0, 0],
            move_number: index,
            inconsistencies: []
        })),
        games: [{ number: 1, initial_score: [0, 0], winner: -1, points_won: 0, crawford: false, finished: false, first: 0, last: actions.length - 1 }],
        next: { expects: 'checker', side: 0, position: POSITION([0, 0]), crawford: false },
        score: [0, 0],
        cursor
    };
}

// Le générateur numérote, l'évaluation classe : le coup JOUÉ n'est pas le
// premier de la liste, ce qui est tout l'objet du test.
const PLAYS = [{ notation: '24/23 13/11' }, { notation: '8/5 6/5' }, { notation: '13/11 6/5' }];
const RANKED = [
    { index: 0, move: '13/11 6/5', equity: 0.12 },
    { index: 1, move: '8/5 6/5', equity: 0.04, equityError: 0.08 },
    { index: 2, move: '24/23 13/11', equity: -0.1, equityError: 0.22 }
];

async function openedPanel(cursor = 3) {
    transcriptionStore.set({ id: 1, annotated: annotated(cursor) });
    const rendered = render(TranscriptionPanel);
    await tick();
    document.getElementById('transcriptionPanel')?.focus();
    return rendered;
}

async function settle(times = 8) {
    for (let i = 0; i < times; i++) {
        await tick();
        await Promise.resolve();
    }
}

beforeEach(() => {
    vi.clearAllMocks();
    databasePathStore.set('/tmp/test.db');
    activeTabStore.set('transcription');
    statusBarModeStore.set('TRANSCRIBE');
    /** @type {any} */ (LegalMoves).mockResolvedValue(PLAYS);
    /** @type {any} */ (TranscriptionCandidates).mockResolvedValue(candidatesAnswer(PLAYS, RANKED));
    // Le moteur déplace le Cursor et rend le document entier, comme la liaison.
    let at = 3;
    /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation((/** @type {any} */ _id, /** @type {any} */ gesture) => {
        if (gesture.Kind === 'cursor_back') at = Math.max(0, at - 1);
        if (gesture.Kind === 'cursor_forward') at = Math.min(ACTIONS.length, at + 1);
        if (gesture.Kind === 'cursor_to') at = Math.max(0, Math.min(ACTIONS.length, gesture.At));
        return Promise.resolve({ id: 1, annotated: annotated(at) });
    });
});

afterEach(() => {
    cleanup();
    clearTranscription();
    selectedMoveStore.set(null);
    statusBarModeStore.set('NORMAL');
    activeTabStore.set('position');
});

describe('le Cursor au clavier', () => {
    test('un coup laissé hors de la recherche porte sa profondeur et aucune erreur', async () => {
        const ranked = RANKED.map((m, i) => ({ ...m, equityError: undefined, analysisEngine: 'Grebe', analysisDepth: i === 0 ? 'Quick' : 'Instant' }));
        /** @type {any} */ (TranscriptionCandidates).mockResolvedValue(candidatesAnswer(PLAYS, ranked));
        const { container } = await openedPanel();
        await fireEvent.keyDown(document, { code: 'KeyH', key: 'h' });
        await settle();

        const rows = [...container.querySelectorAll('[data-testid="transcription-candidates"] tbody tr')];
        expect(rows.length).toBeGreaterThan(1);
        expect(rows.map((r) => r.querySelectorAll('td')[2].textContent)).toEqual(rows.map((_, i) => (i === 0 ? '+0.000' : '—')));
        expect(rows.map((r) => r.querySelector('[data-testid="row-shallow"]')?.textContent ?? '')).toEqual(rows.map((_, i) => (i === 0 ? '' : '0-ply')));
    });

    test('un classement interrompu est redemandé tant que son jet est attendu, sans message', async () => {
        /** @type {any} */ (TranscriptionCandidates).mockRejectedValueOnce('search canceled: context canceled');
        const { container } = await openedPanel();
        await fireEvent.keyDown(document, { code: 'KeyH', key: 'h' });
        await settle(20);

        expect(TranscriptionCandidates).toHaveBeenCalledTimes(2);
        expect(container.querySelector('[data-testid="transcription-candidates"]')).not.toBeNull();
        expect(container.textContent).not.toContain('search canceled');
    });

    test('`h` recule d’une Action et présélectionne le coup qui a été joué', async () => {
        await openedPanel();

        await fireEvent.keyDown(document, { code: 'KeyH', key: 'h' });
        await settle();

        expect(gestures()).toEqual([{ Kind: 'cursor_back' }]);
        expect(/** @type {any} */ (get(transcriptionStore)).annotated.cursor).toBe(2);
        // L'Action visée est le 52: 13/8 13/11 d'Alice... dont la notation
        // n'est pas dans la liste classée ici ; c'est le cas suivant qui tient
        // la présélection. Ce qui compte à cette ligne : les dés de l'Action
        // visée sont ceux que la machine porte de nouveau.
        expect(get(transcriptionKeyStore).dice).toEqual([5, 2]);
    });

    test('deux `h` amènent sur le coup 8/5 6/5, qui est celui que la liste montre choisi', async () => {
        await openedPanel();

        await fireEvent.keyDown(document, { code: 'KeyH', key: 'h' });
        await settle();
        await fireEvent.keyDown(document, { code: 'KeyH', key: 'h' });
        await settle();

        expect(/** @type {any} */ (get(transcriptionStore)).annotated.cursor).toBe(1);
        // Le coup joué est le SECOND de la liste classée : c'est lui qui est
        // sélectionné, pas le meilleur.
        expect(get(transcriptionKeyStore).selected).toBe(1);
        expect(get(selectedMoveStore)).toBe('8/5 6/5');
    });

    test('un coup écrit autrement que sa ligne est reconnu au plateau qu’il laisse', async () => {
        const board = (/** @type {number} */ n) => ({ points: Array.from({ length: 26 }, (_, i) => ({ checkers: i === n ? 2 : 0, color: i === n ? 0 : -1 })), bearoff: [0, 0] });
        /** @type {any} */ (TranscriptionCandidates).mockResolvedValue({
            side: 0,
            dice: [3, 1],
            unranked: false,
            candidates: RANKED.map((m, i) => ({ index: m.index, notation: m.move, steps: [], rank: i + 1, analysis: m, after: board(10 + i) }))
        });
        const split = (/** @type {number} */ at) => {
            const ann = annotated(at);
            const actions = ann.actions.map((a, i) => (i === 1 ? { ...a, notation: '8/7 7/5 6/5', after: board(11) } : a));
            // The entry the engine loads on an Action it walks to: its steps, written as they were.
            const entry =
                at < ACTIONS.length
                    ? { at, replacing: true, side: ACTIONS[at].side, dice: ACTIONS[at].dice, selected: true, review: false, kind: 'checker', notation: actions[at].notation }
                    : undefined;
            return { id: 1, annotated: { ...ann, actions, entry } };
        };
        /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation((/** @type {any} */ _id, /** @type {any} */ gesture) => Promise.resolve(split(gesture.At ?? 1)));
        transcriptionStore.set(split(3));
        render(TranscriptionPanel);
        await tick();
        document.getElementById('transcriptionPanel')?.focus();

        await fireEvent.keyDown(document, { code: 'KeyH', key: 'h' });
        await settle();
        await fireEvent.keyDown(document, { code: 'KeyH', key: 'h' });
        await settle();

        expect(/** @type {any} */ (get(transcriptionStore)).annotated.cursor).toBe(1);
        expect(get(transcriptionKeyStore).selected).toBe(1);
    });

    test('la liste relue est celle de la liaison, pour le brouillon ouvert', async () => {
        await openedPanel();
        const lowFirst = annotated(2);
        lowFirst.actions[2].before.dice = [2, 5];
        /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(() => Promise.resolve({ id: 1, annotated: lowFirst }));

        await fireEvent.keyDown(document, { code: 'KeyH', key: 'h' });
        await settle();

        // Le jet, son ordre et le classement sont l'affaire de la liaison : le panneau ne lui donne que le brouillon.
        expect(TranscriptionCandidates).toHaveBeenCalledWith(1, 0);
    });

    test('`l` avance', async () => {
        await openedPanel(1);
        // Le pilote du moteur part de la fin ; on le remet là où le panneau est.
        /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation(() => Promise.resolve({ id: 1, annotated: annotated(2) }));

        await fireEvent.keyDown(document, { code: 'KeyL', key: 'l' });
        await settle();

        expect(gestures()).toEqual([{ Kind: 'cursor_forward' }]);
        expect(/** @type {any} */ (get(transcriptionStore)).annotated.cursor).toBe(2);
    });
});

describe('le Cursor à la souris', () => {
    test('un clic sur une cellule du Transcript y pose le Cursor d’un seul geste', async () => {
        const { container } = await openedPanel();
        await settle();

        const cell = /** @type {Element} */ (container.querySelector('.cell[data-index="1"]'));
        expect(cell).not.toBeNull();
        await fireEvent.click(cell);
        await settle();

        expect(gestures()).toEqual([{ Kind: 'cursor_to', At: 1, Hole: false }]);
        expect(/** @type {any} */ (get(transcriptionStore)).annotated.cursor).toBe(1);
    });

    test('un clic lointain coûte un aller-retour et un document rendu, pas un par Action franchie', async () => {
        // Une partie de tournoi : le Cursor au bout de 325 Actions, le clic sur la deuxième.
        const long = Array.from({ length: 325 }, (_, i) => (i === 0 ? ACTIONS[0] : { side: i % 2, kind: 'checker', dice: [3, 1] }));
        let at = long.length;
        /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation((/** @type {any} */ _id, /** @type {any} */ gesture) => {
            if (gesture.Kind === 'cursor_back') at = Math.max(0, at - 1);
            if (gesture.Kind === 'cursor_to') at = gesture.At;
            return Promise.resolve({ id: 1, annotated: annotated(at, long) });
        });
        transcriptionStore.set({ id: 1, annotated: annotated(at, long) });
        const { container } = render(TranscriptionPanel);
        await settle();
        let documents = 0;
        const unsubscribe = transcriptionStore.subscribe(() => documents++);
        documents = 0;

        await fireEvent.click(/** @type {Element} */ (container.querySelector('.cell[data-index="1"]')));
        await settle(20);
        unsubscribe();

        expect(gestures()).toEqual([{ Kind: 'cursor_to', At: 1, Hole: false }]);
        expect(documents).toBe(1);
        expect(/** @type {any} */ (get(transcriptionStore)).annotated.cursor).toBe(1);
    });

    test('la cellule du Cursor est encadrée dans le Transcript du panneau', async () => {
        const { container } = await openedPanel(1);
        await settle();
        expect(/** @type {HTMLElement | null} */ (container.querySelector('.cell.cursor'))?.dataset.index).toBe('1');
    });
});
