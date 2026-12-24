/**
 * What the engine answers to the gestures a decoding meets, written by the Go tests of
 * pkg/blunderdb/transcription/assist_gestures_test.go: a story is a draft, then each gesture and the
 * draft it leaves. A panel's test plays the user; the engine is the recorded one, never a document
 * written by hand.
 */
import { readFileSync } from 'node:fs';
import { expect } from 'vitest';
import { twoPlayDraft } from './transcriptionPanel.js';

const read = (/** @type {string} */ name) => JSON.parse(readFileSync(`src/__tests__/fixtures/${name}`, 'utf8'));

/**
 * @typedef {{ gesture?: any, revision: number, moved?: string, cursor: number, entry?: any, expects: string, side: number, actions: any[] | null, plays: string[] }} Said
 * @type {Record<string, any[]>}
 */
export const said = read('assist-gestures.json');

/** Whole corrections: `at`, `batches` and `after` are a decoding asked from a slot. @type {Record<string, any[]>} */
export const recalculations = read('assist-recalc.json');

/** The draft a step leaves, as the panel receives it. @param {Said} step @param {string} source */
export function stateOf(step, source) {
    const actions = step.actions ?? [];
    const annotated = twoPlayDraft(actions, step.cursor, source, step.entry ?? null);
    Object.assign(annotated.next, { expects: step.expects, side: step.side });
    annotated.actions.forEach((/** @type {any} */ info, /** @type {number} */ i) => {
        Object.assign(info, { notation: step.plays?.[i], roll_tick_ms: actions[i].roll_tick_ms, tick_ms: actions[i].tick_ms, decision_ms: undefined });
    });
    return { id: 1, revision: step.revision, moved: step.moved ?? '', can_undo: true, can_redo: true, annotated };
}

/**
 * The recorded engine: each gesture has to be the next one of the story, and gets its answer. A batch that
 * says again what the document holds changes nothing, as in `sameWhole`.
 *
 * @param {any[]} story @param {string} source
 */
export function recordedEngine(story, source) {
    let now = story[0];
    /** @type {any[]} */
    const script = story
        .slice(1)
        .flatMap((step) => (step.batches ? step.batches.map((/** @type {any} */ b, /** @type {number} */ i) => ({ ...step.after[i], gesture: { Kind: 'assist_propose', At: b.at } })) : [step]));
    return {
        state: () => stateOf(now, source),
        now: () => now,
        left: () => script.length,
        /** @param {any} gesture */
        apply(gesture) {
            const tail = (now.actions ?? []).slice(gesture.At);
            if (gesture.Kind === 'assist_propose' && script[0]?.gesture.Kind !== 'assist_propose' && JSON.stringify(tail) === JSON.stringify(gesture.Actions)) return stateOf(now, source);
            const next = script.shift();
            const { At, To, ...rest } = next?.gesture ?? {};
            const wanted = { ...rest, ...(At ? { At } : {}), ...(To ? { To } : {}) };
            expect(gesture, 'the gesture the engine was given').toMatchObject(wanted);
            now = next;
            return stateOf(now, source);
        }
    };
}
