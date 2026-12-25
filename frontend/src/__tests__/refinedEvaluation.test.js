import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';

const heard = vi.hoisted(() => /** @type {[string, (e: any) => void][]} */ ([]));
const app = vi.hoisted(() => ({ EvaluateInstantly: vi.fn(), StartRefinedEvaluation: vi.fn(), StartEngineEvaluation: vi.fn(), StartEnginePlaysEvaluation: vi.fn(), CancelEvaluationAtRest: vi.fn() }));
const config = vi.hoisted(() => ({ GetDisplaySettings: vi.fn() }));
vi.mock('../../wailsjs/go/gui/App.js', () => app);
vi.mock('../../wailsjs/go/main/Config.js', () => config);
vi.mock('../../wailsjs/runtime/runtime.js', () => ({
    EventsOn: (/** @type {string} */ name, /** @type {(e: any) => void} */ fn) => {
        const entry = /** @type {[string, (e: any) => void]} */ ([name, fn]);
        heard.push(entry);
        return () => heard.splice(heard.indexOf(entry), 1);
    }
}));

import { evalCache } from '../services/evalCache.js';
import { refinedEvaluation, REST_DELAY_MS } from '../services/refinedEvaluation.js';

const at = (/** @type {string} */ depth, equity = 0) => ({ metId: 0, moves: [{ move: '8/5', equity, analysisDepth: depth }] });
/** The backend's events, heard by every view. @param {string} name @param {any} e */
const emit = (name, e) => [...heard].forEach(([n, fn]) => n === `gammonnet-eval:${name}` && fn(e));
const tagOf = (/** @type {import('vitest').Mock} */ start) => start.mock.lastCall?.at(-1);

function view() {
    const calls = { onAnswer: vi.fn(), onEnd: vi.fn(), onError: vi.fn() };
    return { ...calls, ...refinedEvaluation(calls) };
}

beforeEach(() => {
    vi.useFakeTimers();
    vi.clearAllMocks();
    evalCache.clear();
    heard.length = 0;
    config.GetDisplaySettings.mockResolvedValue({ engine: 'Grebe', level: 'Smart', candidates: 10 });
    app.EvaluateInstantly.mockResolvedValue(at('Instant'));
    for (const start of [app.StartRefinedEvaluation, app.StartEngineEvaluation, app.StartEnginePlaysEvaluation, app.CancelEvaluationAtRest]) start.mockResolvedValue(undefined);
});
afterEach(() => vi.useRealTimers());

describe('refinedEvaluation', () => {
    test('answers at once, provisionally, then at the level asked once at rest', async () => {
        const v = view();
        v.start({ id: 1 }, { delay: REST_DELAY_MS });
        await vi.advanceTimersByTimeAsync(REST_DELAY_MS - 1);
        expect(v.onAnswer).toHaveBeenCalledTimes(1);
        expect(v.onAnswer.mock.lastCall?.[1]).toEqual({ provisional: true });
        expect(app.StartRefinedEvaluation).not.toHaveBeenCalled();
        await vi.advanceTimersByTimeAsync(1);
        emit('step', { ...at('Instant'), provisional: true, tag: tagOf(app.StartRefinedEvaluation) });
        expect(v.onAnswer.mock.lastCall?.[1]).toEqual({ provisional: true });
        expect(v.onEnd).not.toHaveBeenCalled();
        emit('done', { ...at('Smart', 0.2), tag: tagOf(app.StartRefinedEvaluation) });
        expect(v.onAnswer.mock.lastCall).toEqual([expect.objectContaining({ moves: at('Smart', 0.2).moves }), { provisional: false }]);
        expect(v.onEnd).toHaveBeenCalledTimes(1);
    });

    test('a board that moves on hears nothing of the one it left, whenever that one answers', async () => {
        const v = view();
        /** @type {(r: any) => void} */
        let late = () => {};
        app.EvaluateInstantly.mockReturnValueOnce(new Promise((resolve) => (late = resolve)));
        v.start({ dice: [1, 2] }, { delay: REST_DELAY_MS });
        await vi.advanceTimersByTimeAsync(0);
        v.start({ dice: [3, 4] }, { delay: REST_DELAY_MS });
        await vi.advanceTimersByTimeAsync(0);
        late(at('Instant', 9));
        await vi.advanceTimersByTimeAsync(REST_DELAY_MS);
        expect(v.onAnswer).toHaveBeenCalledTimes(1);
        expect(app.StartRefinedEvaluation).toHaveBeenCalledTimes(1);
        const left = tagOf(app.StartRefinedEvaluation);
        v.stop();
        emit('done', { ...at('Smart'), tag: left });
        expect(v.onAnswer).toHaveBeenCalledTimes(1);
    });

    test('a board already computed at the level asked costs no search, a shallower one shows meanwhile', async () => {
        const v = view();
        const board = { dice: [3, 1] };
        v.start(board);
        await vi.advanceTimersByTimeAsync(0);
        emit('done', { ...at('Smart', 0.2), tag: tagOf(app.StartRefinedEvaluation) });
        for (const delay of [0, REST_DELAY_MS]) {
            v.onAnswer.mockClear();
            v.start(board, { delay });
            await vi.advanceTimersByTimeAsync(REST_DELAY_MS);
            expect(v.onAnswer.mock.calls).toEqual([[expect.objectContaining({ moves: at('Smart', 0.2).moves }), { provisional: false }]]);
        }
        expect(app.StartRefinedEvaluation).toHaveBeenCalledTimes(1);
    });

    test('what one view starts neither reaches the other nor is cancelled by it', async () => {
        const first = view();
        const second = view();
        first.start({ dice: [1, 1] });
        await vi.advanceTimersByTimeAsync(0);
        const firstTag = tagOf(app.StartRefinedEvaluation);
        second.start({ dice: [2, 2] });
        await vi.advanceTimersByTimeAsync(0);
        app.CancelEvaluationAtRest.mockClear();
        emit('cancelled', { tag: firstTag });
        expect(first.onEnd).toHaveBeenCalledTimes(1);
        first.close();
        expect(app.CancelEvaluationAtRest).not.toHaveBeenCalled();
        emit('done', { ...at('Smart'), tag: tagOf(app.StartRefinedEvaluation) });
        expect(second.onAnswer).toHaveBeenCalledTimes(1);
        expect(first.onAnswer).not.toHaveBeenCalled();
        second.close();
        expect(app.CancelEvaluationAtRest).toHaveBeenCalledTimes(1);
        expect(heard).toHaveLength(0);
    });

    test('a refusal ends the evaluation, a failure is said once', async () => {
        const v = view();
        app.EvaluateInstantly.mockResolvedValueOnce({ refused: true, refusalReason: 'range' });
        v.start({}, { delay: REST_DELAY_MS });
        await vi.advanceTimersByTimeAsync(REST_DELAY_MS);
        expect(v.onAnswer.mock.calls).toEqual([[expect.objectContaining({ refused: true }), { provisional: false }]]);
        expect(app.StartRefinedEvaluation).not.toHaveBeenCalled();
        app.EvaluateInstantly.mockRejectedValueOnce(new Error('no'));
        v.start({}, { delay: REST_DELAY_MS });
        await vi.advanceTimersByTimeAsync(REST_DELAY_MS);
        expect(v.onError.mock.calls).toEqual([['no']]);
    });
});
