// The analysis engines of this build and the one the user chose (ADR-0128). An engine and one of
// its levels are a pair of names, analyst.Settings on the Go side: nothing here knows what a level
// means, so an engine that gains one needs no change.

import { AnalysisEngines } from '../../wailsjs/go/gui/App.js';
import { GetAnalysisSettings } from '../../wailsjs/go/main/Config.js';

export const DEFAULT_ENGINE = 'gammonNet';

/** @typedef {{ engine: string, level: string }} EngineChoice */
/** @typedef {{ name: string, version: string, levels: { name: string, instant: boolean }[], beavers: boolean, met: boolean, pruning: boolean }} AnalysisEngine */

/** Shown until the backend has answered: the default engine alone. @type {AnalysisEngine[]} */
export const FALLBACK_ENGINES = [{ name: DEFAULT_ENGINE, version: '', levels: [0, 1, 2, 3, 4].map((n) => ({ name: `${n}-ply`, instant: n === 0 })), beavers: true, met: true, pruning: true }];

/** @returns {Promise<AnalysisEngine[]>} */
export async function loadEngines() {
    return (await AnalysisEngines()) ?? FALLBACK_ENGINES;
}

/** The settings of a batch: the engine and level of analysis, every play kept. */
export async function batchSettings() {
    return { .../** @type {any} */ (await GetAnalysisSettings()), candidates: 0 };
}

/**
 * The engine whose label an analysis entry carries ("Grebe 483a344b-…"), the default one when it carries none.
 * @param {string | null | undefined} label
 */
export function engineOf(label) {
    return (label ?? '').split(' ')[0] || DEFAULT_ENGINE;
}
