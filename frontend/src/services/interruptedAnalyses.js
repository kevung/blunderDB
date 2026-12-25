// The analyses a closing cut short (ADR-0131), offered again with the library they worked on.

import { get, writable } from 'svelte/store';
import { ForgetAnalysis, InterruptedAnalyses, ResumeAnalysis } from '../../wailsjs/go/gui/App.js';
import { say } from './analysisLauncher.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { logger } from '../utils/logger.js';

/** @typedef {import('../../wailsjs/go/models').gui.InterruptedAnalysis} InterruptedAnalysis */

/** Those of the library on screen. */
export const interruptedStore = writable(/** @type {InterruptedAnalysis[]} */ ([]));

let reads = 0;

/** @param {string} path the library on screen, empty when there is none */
export async function readInterrupted(path) {
    const read = ++reads;
    interruptedStore.set([]);
    if (!path) return;
    try {
        const list = (await InterruptedAnalyses()) ?? [];
        // The answer for a library since left is dropped.
        if (read === reads) interruptedStore.set(list);
    } catch (error) {
        logger.error('could not read the interrupted analyses:', error);
    }
}

/** @param {Promise<unknown>} call */
const after = async (call) => {
    await call.catch(say);
    await readInterrupted(get(databasePathStore));
};

/** @param {number} id */
export const resumeInterrupted = (id) => after(ResumeAnalysis(id));

/** @param {number} id */
export const forgetInterrupted = (id) => after(ForgetAnalysis(id));
