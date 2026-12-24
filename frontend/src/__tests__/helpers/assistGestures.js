/** The recorded engine of assistExchange.js, played against a panel's gestures. */
import { expect } from 'vitest';
import { stateOf } from './assistExchange.js';

export { said, recalculations, stateOf } from './assistExchange.js';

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
        .filter((step) => !step.late && !step.comes)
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
