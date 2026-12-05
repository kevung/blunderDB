/**
 * The harness every TranscriptionPanel test mounts on: an empty position, the gestures sent to
 * the engine, a key pressed as the keyboard gives it, and the microtasks a store write sets off.
 * The Wails modules stay mocked by each test file: `vi.mock` is hoisted per file.
 */
import { tick } from 'svelte';
import { fireEvent, render } from '@testing-library/svelte';
import { ApplyTranscriptionGesture } from '../../../wailsjs/go/database/Database.js';
import TranscriptionPanel from '../../components/TranscriptionPanel.svelte';
import { transcriptionStore } from '../../stores/transcriptionStore.js';

/** A position with no checker, the cube centred, `dice` rolled, at 7-away all. */
export function blankPosition(/** @type {number[]} */ dice = [0, 0]) {
    return {
        board: { points: Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 })), bearoff: [0, 0] },
        cube: { owner: -1, value: 0 },
        dice,
        score: [7, 7],
        player_on_roll: 0,
        decision_type: 0
    };
}

/**
 * A draft with nothing transcribed, as the engine renders it: everything the panel shows comes
 * from it. `resigns` stands for actions already in the document, `flags` (`kind` or `kind:rule`)
 * for the inconsistencies the engine reports on its first action.
 *
 * @param {{expects?: string, side?: number, cube?: {owner: number, value: number}, decision?: number, crawford?: boolean, score?: number[], finished?: boolean, winner?: number, game?: number, gameStart?: boolean, resigns?: number, flags?: string[]}} [options]
 */
export function emptyDraft({ expects = 'checker', side = 0, cube, decision = 0, crawford = false, score = [0, 0], finished = false, winner = -1, game = 1, gameStart, resigns = 0, flags = [] } = {}) {
    const position = { ...blankPosition(), decision_type: decision, ...(cube ? { cube } : {}) };
    return {
        document: { header: { match_length: 7, player1: 'Kévin', player2: 'Alice' }, actions: Array.from({ length: resigns }, () => ({ kind: 'resign' })), cursor: resigns },
        actions: flags.length ? [{ index: 0, inconsistencies: flags.map((flag) => ({ kind: flag.split(':')[0], rule: flag.split(':')[1], detail: 'engine prose' })) }] : [],
        games: [],
        next: { expects, side, game_start: gameStart, position, crawford, game_number: game },
        score,
        finished,
        winner,
        cursor: resigns
    };
}

/**
 * A draft of `actions` (`{side, kind, dice, roll?, tick?, estimate?}`) timed on a video, the Cursor at
 * `cursor`: the Action under it is loaded for correction, the times derived as the engine derives them.
 */
export function timedDraft(/** @type {any[]} */ actions, /** @type {number} */ cursor, /** @type {string} */ source) {
    return {
        document: { header: { match_length: 7, player1: 'Kévin', player2: 'Alice', video_source: source || undefined }, actions: actions, cursor },
        actions: actions.map((a, index) => ({
            index,
            side: a.side,
            kind: a.kind,
            before: blankPosition(a.dice),
            has_position: true,
            notation: '8/5 6/5',
            game_index: 0,
            game_number: 1,
            score: [0, 0],
            move_number: index,
            inconsistencies: [],
            roll_tick_ms: a.roll,
            tick_ms: a.tick,
            decision_ms: a.roll != null && a.tick != null ? a.tick - a.roll : a.estimate,
            decision_estimated: a.estimate != null ? true : undefined,
            cube_decision_ms: index > 0 && a.roll != null && actions[index - 1].tick != null ? a.roll - /** @type {number} */ (actions[index - 1].tick) : undefined
        })),
        games: [{ number: 1, initial_score: [0, 0], winner: -1, points_won: 0, crawford: false, finished: false, first: 0, last: actions.length - 1 }],
        entry: cursor < actions.length ? { at: cursor, replacing: true, side: actions[cursor].side, dice: actions[cursor].dice, selected: true, kind: 'checker', notation: '8/5 6/5' } : null,
        next: { expects: 'checker', side: 0, position: blankPosition([0, 0]), crawford: false },
        score: [0, 0],
        cursor
    };
}

/** A draft of two plays on a video, the first timed in full, the second by its tick alone. */
export function twoPlayDraft(/** @type {any[]} */ actions, /** @type {number} */ cursor, /** @type {string} */ source, /** @type {any} */ entry) {
    return {
        document: { header: { match_length: 7, player1: 'Kévin', player2: 'Alice', video_source: source || undefined }, actions: actions, cursor },
        actions: actions.map((a, index) => ({
            index,
            side: a.side,
            kind: a.kind,
            before: blankPosition(a.dice),
            has_position: true,
            notation: index === 0 ? '8/5 6/5' : '13/8 13/11',
            game_index: 0,
            game_number: 1,
            score: [0, 0],
            move_number: index,
            inconsistencies: [],
            roll_tick_ms: index === 0 ? 70000 : undefined,
            tick_ms: index === 0 ? 76000 : 90000,
            decision_ms: index === 0 ? 6500 : undefined
        })),
        games: [{ number: 1, initial_score: [0, 0], winner: -1, points_won: 0, crawford: false, finished: false, first: 0, last: 1 }],
        entry,
        next: { expects: 'checker', side: 0, position: blankPosition([0, 0]), crawford: false },
        score: [0, 0],
        cursor
    };
}

/** The panel mounted over `annotated`, the focus on it as a click on the tab leaves it. */
export async function openDraft(/** @type {any} */ annotated = emptyDraft()) {
    transcriptionStore.set({ id: 1, annotated });
    render(TranscriptionPanel);
    await tick();
    document.getElementById('transcriptionPanel')?.focus();
}

/** The gestures sent to the engine, in order. @returns {any[]} */
export const gestures = () => /** @type {any} */ (ApplyTranscriptionGesture).mock.calls.map((/** @type {any} */ call) => call[1]);

/** A key by its code, with the character a layout without dead keys produces for it. */
export function press(/** @type {string} */ code, /** @type {any} */ target = document, init = {}) {
    const digit = /^Digit([1-9])$/.exec(code);
    const letter = /^Key([A-Z])$/.exec(code);
    return fireEvent.keyDown(target, { code, key: digit ? digit[1] : letter ? letter[1].toLowerCase() : code, ...init });
}

/** Lets the store writes and the engine's mocked answers run out. */
export async function settle(times = 10) {
    for (let i = 0; i < times; i++) {
        await tick();
        await Promise.resolve();
    }
}
