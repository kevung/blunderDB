// What an analysis task left (ADR-0129): the positions behind its counts, and what is still to do.

import { get } from 'svelte/store';
import { AnalysisIDs, RestartAnalysis } from '../../wailsjs/go/gui/App.js';
import { say } from './analysisLauncher.js';
import { openPositionIDs } from './positionLoader.js';
import { activateGroup, activeGroupId } from '../stores/libraryGroupStore.js';

/**
 * Opens the positions behind one count of a task, in the library it worked on.
 * @param {{ id: number, library: number }} job @param {string} part batch.Part
 * @returns {Promise<boolean>} whether they are on screen
 */
export async function openAnalysisPart(job, part) {
    try {
        const ids = (await AnalysisIDs(job.id, part)) ?? [];
        if (job.library > 0 && job.library !== get(activeGroupId)) await activateGroup(job.library);
        openPositionIDs(ids);
        return true;
    } catch (error) {
        say(error);
        return false;
    }
}

/** @param {number} id */
export const restartAnalysis = (id) => RestartAnalysis(id).catch(say);
