// The live evaluation of a board, shared by every view that shows one: an instant answer at each
// gesture, then the level asked once the board has rested, over the backend's one search slot
// (App.StartRefinedEvaluation, ADR-0132). This module holds what each view would otherwise redo:
// which answer still belongs to the board on screen, the rest before a search, its cancellation,
// and the answers already computed (evalCache).

import { EvaluateInstantly, StartRefinedEvaluation, StartEngineEvaluation, StartEnginePlaysEvaluation, CancelEvaluationAtRest } from '../../wailsjs/go/gui/App.js';
import { GetDisplaySettings } from '../../wailsjs/go/main/Config.js';
import { EventsOn } from '../../wailsjs/runtime/runtime.js';
import { evalCache, evalCacheKey } from './evalCache.js';
import { plyOf } from '../utils/depthLabel.js';

/** How long a board rests before the search: a gesture sooner costs an instant answer only. */
export const REST_DELAY_MS = 500;

/**
 * @typedef {{ engine: string, level: string, candidates?: number, unchosen?: boolean }} EvalSettings
 * @typedef {{ provisional: boolean }} AnswerInfo a deeper answer follows: never to be saved
 * @typedef {{ delay?: number, settings?: EvalSettings, rerun?: boolean, plays?: string[] }} EvalRequest
 *   settings are the configured ones when absent; delay asks for the instant answer first, then for
 *   that rest; rerun gives the asked level alone, whatever was computed before, for plays only when named
 */

// One counter for every view: an answer to a request any of them superseded matches nothing.
let last = 0;

/** A cache entry as an answer. @param {any} entry @param {any} from the answer that says the table */
const answerOf = (entry, from) => ({
    metId: from?.metId ?? 0,
    builtInMet: from?.builtInMet,
    moves: entry.moves,
    cube: entry.cube,
    cubeVerdict: entry.cubeVerdict,
    race: entry.race,
    preRoll: entry.preRoll
});

/**
 * The instant answer on position, or the deeper one already computed. It takes no search slot.
 * @param {any} position @param {EvalSettings} settings
 */
export async function instantAnswer(position, settings) {
    const now = await EvaluateInstantly(position, settings.candidates ?? 0);
    const entry = now?.refused ? null : evalCache.put(evalCacheKey(position, settings), now);
    return entry ? { ...answerOf(entry, now), ply: entry.ply } : { ...now, ply: -1 };
}

/**
 * One view's evaluations, one at a time.
 * @param {{ onAnswer: (answer: any, info: AnswerInfo) => void, onEnd?: () => void, onError: (message: string) => void,
 *           onSettings?: (settings: EvalSettings) => void }} view
 *   onEnd closes a request, answered or cancelled; onError one that failed
 */
export function refinedEvaluation({ onAnswer, onEnd = () => {}, onError, onSettings = () => {} }) {
    let tag = 0; // of the request heard, 0 for none
    let key = '';
    let rerunning = false;
    /** @type {ReturnType<typeof setTimeout> | undefined} */
    let timer;

    /** @param {string} name @param {(e: any) => void} fn */
    const on = (name, fn) => EventsOn(`gammonnet-eval:${name}`, (e) => tag && e?.tag === tag && fn(e));
    const offs = [
        on('step', (answer) => settle(answer, true)),
        on('done', (answer) => {
            settle(answer, false);
            onEnd();
        }),
        on('cancelled', onEnd),
        on('error', (e) => onError(String(e.message ?? '')))
    ];

    /** @param {any} answer @param {boolean} provisional */
    function settle(answer, provisional) {
        const entry = answer.refused ? null : evalCache.put(key, answer);
        onAnswer(entry && !rerunning ? answerOf(entry, answer) : answer, { provisional });
    }

    /** @param {any} position @param {EvalRequest} [request] */
    async function start(position, { delay = 0, settings: asked, rerun = false, plays = [] } = {}) {
        clearTimeout(timer);
        const mine = (tag = ++last);
        CancelEvaluationAtRest().catch(() => {});
        rerunning = rerun;
        try {
            const settings = asked ?? (await GetDisplaySettings());
            if (mine !== tag) return;
            onSettings(settings);
            key = evalCacheKey(position, settings);
            const deep = plyOf(settings.level);
            const search = () => {
                if (rerun && plays.length) return StartEnginePlaysEvaluation(position, /** @type {any} */ (settings), plays, mine);
                return (rerun ? StartEngineEvaluation : StartRefinedEvaluation)(position, /** @type {any} */ (settings), mine);
            };
            if (!rerun) {
                // An engine of its own table answers under 0, whatever the library's is.
                const known = delay ? await instantAnswer(position, settings) : evalCache.get(key, 0);
                if (mine !== tag) return;
                const final = !!known && ('refused' in known ? !!known.refused : known.ply >= deep);
                if (known) onAnswer(delay ? known : answerOf(known, null), { provisional: !final });
                if (final) return onEnd();
            }
            if (!delay) return await search();
            timer = setTimeout(() => search().catch(failed), delay);
        } catch (error) {
            failed(error);
        }
        /** @param {any} error */
        function failed(error) {
            if (mine === tag) onError(String(error?.message ?? error));
        }
    }

    /** Drops the request: nothing it still answers is heard. */
    function stop() {
        clearTimeout(timer);
        // Another view's search may have the slot by now: it is not ours to cancel.
        if (tag && tag === last) CancelEvaluationAtRest().catch(() => {});
        tag = 0;
    }

    function close() {
        stop();
        offs.forEach((off) => off?.());
    }

    return { start, stop, close };
}
