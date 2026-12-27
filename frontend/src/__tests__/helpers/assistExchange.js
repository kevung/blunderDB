/**
 * What the engine answers to the gestures a decoding meets, written by the Go tests of
 * pkg/blunderdb/transcription/assist_gestures_test.go: a story is a draft, then each gesture and the
 * draft it leaves. A panel's test plays the user; the engine is the recorded one, never a document
 * written by hand.
 */
import { readFileSync } from 'node:fs';
import { twoPlayDraft } from './transcript.js';

const read = (/** @type {string} */ name) => JSON.parse(readFileSync(`src/__tests__/fixtures/${name}`, 'utf8'));

/**
 * @typedef {{ gesture?: any, revision: number, moved?: string, cursor: number, entry?: any, expects: string, side: number, actions: any[] | null, plays: string[], inserts?: boolean }} Said
 * @type {Record<string, any[]>}
 */
export const said = read('assist-gestures.json');

/** Whole corrections: `at`, `batches` and `after` are a decoding asked from a slot; `late`, one the user overtakes, whose first batch comes at the step that says so. @type {Record<string, any[]>} */
export const recalculations = { ...read('assist-recalc.json'), ...read('assist-doubles.json'), ...read('assist-retyped.json') };

/** What the keys of an insertion ask of the engine. @type {Record<string, any[]>} */
export const insertions = read('insertion-keys.json');

/** The draft a step leaves, as the panel receives it. @param {Said} step @param {string} source */
export function stateOf(step, source) {
    const actions = step.actions ?? [];
    const annotated = twoPlayDraft(actions, step.cursor, source, step.entry ?? null);
    if (step.inserts) Object.assign(annotated, { inserts: true });
    Object.assign(annotated.next, { expects: step.expects, side: step.side });
    annotated.actions.forEach((/** @type {any} */ info, /** @type {number} */ i) => {
        Object.assign(info, { notation: step.plays?.[i], roll_tick_ms: actions[i].roll_tick_ms, tick_ms: actions[i].tick_ms, decision_ms: undefined });
    });
    return { id: 1, revision: step.revision, moved: step.moved ?? '', can_undo: true, can_redo: true, annotated };
}
