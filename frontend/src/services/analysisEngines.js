// The analysis engines of this build and the one the user chose (ADR-0128). An engine and one of
// its levels are a pair of names, analyst.Settings on the Go side: nothing here knows what a level
// means, so an engine that gains one needs no change.

import { AnalysisEngines } from '../../wailsjs/go/gui/App.js';
import { GetAnalysisSettings } from '../../wailsjs/go/main/Config.js';

/**
 * gammonNet by name, for what is its alone: the instant tier, the maps, an entry without a label.
 * It says nothing of the default engine, which the backend picks (analyst.Default).
 */
export const GAMMONNET = 'gammonNet';

/** unchosen: the engine is the default, not anyone's choice; gammonNet then answers for what it declines.
 * @typedef {{ engine: string, level: string, unchosen?: boolean }} EngineChoice */
/** @typedef {{ name: string, version: string, levels: { name: string, instant: boolean }[], beavers: boolean, met: boolean, pruning: boolean }} AnalysisEngine */

/** No engine chosen as far as the screen knows: until the backend has answered. @type {EngineChoice} */
export const NO_CHOICE = { engine: '', level: '' };

/** The engines of this build, the default one first. @returns {Promise<AnalysisEngine[]>} */
export async function loadEngines() {
    return (await AnalysisEngines()) ?? [];
}

/** The settings of a batch: the engine and level of analysis, every play kept. */
export async function batchSettings() {
    return { .../** @type {any} */ (await GetAnalysisSettings()), candidates: 0 };
}

/**
 * The engine whose label an analysis entry carries ("Grebe 483a344b-…"), gammonNet when it carries none.
 * @param {string | null | undefined} label
 */
export function engineOf(label) {
    return (label ?? '').split(' ')[0] || GAMMONNET;
}
