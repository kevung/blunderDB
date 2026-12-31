import { writable, derived, get } from 'svelte/store';
import { ListJobs, JobCores, CancelJob, PauseJob, ResumeJob, MoveJob, RemoveJob } from '../../wailsjs/go/gui/App.js';
import { EventsOn } from '../../wailsjs/runtime/runtime.js';
import { logger } from '../utils/logger.js';

/** @typedef {import('../../wailsjs/go/models').jobs.Info} JobInfo */

// The registry of durable tasks, followed on jobs:changed / jobs:removed: the one source the
// Calculs chip and panel read.
export const jobsStore = writable(/** @type {JobInfo[]} */ ([]));

// The engine's cores in use of its process budget, followed on jobs:cores.
export const coresStore = writable(/** @type {{used: number, total: number} | null} */ (null));

const ENDED = new Set(['done', 'cancelled', 'error']);

/** @param {JobInfo} job */
export const isEnded = (job) => ENDED.has(job.state);

/** A paused task still holding a place in a queue belongs with the waiting ones. */
/** @param {JobInfo} job */
export const isWaiting = (job) => job.state === 'waiting' || (job.state === 'paused' && job.position > 0);

/** @param {JobInfo} job */
export const isRunning = (job) => job.state === 'running' || (job.state === 'paused' && !(job.position > 0));

/** @param {JobInfo} job */
export const isNotPaused = (job) => job.state !== 'paused';

/** Paused, holding a place in a queue or not: counted apart from those at work or waiting. */
export const pausedJobs = derived(jobsStore, ($jobs) => $jobs.filter((j) => j.state === 'paused'));

/** The last one asked for first. */
export const runningJobs = derived(jobsStore, ($jobs) => $jobs.filter(isRunning).sort((a, b) => b.id - a.id));
export const waitingJobs = derived(jobsStore, ($jobs) => $jobs.filter(isWaiting).sort((a, b) => a.library - b.library || a.position - b.position));
/** The last one ended first. */
export const endedJobs = derived(jobsStore, ($jobs) => $jobs.filter(isEnded).sort((a, b) => b.ended - a.ended || b.id - a.id));

/** The drawer of the tasks, beside the board. */
export const jobsPanelOpenStore = writable(false);

const ANALYSES = new Set(['gammonnet-missing', 'gammonnet-stale', 'gammonnet-match', 'analysis', 'rollout', 'rollout-batch']);

/** What an engine works out, apart from what serves the library (import, export, print, sync). @param {JobInfo} job */
export const isAnalysis = (job) => ANALYSES.has(job.kind);

/** The analyses that ended since the panel was last looked at: their results wait to be opened. */
export const unseenAnalysesStore = writable(/** @type {Set<number>} */ (new Set()));

export const markJobsSeen = () => unseenAnalysesStore.set(new Set());

/** @param {JobInfo | undefined} before @param {JobInfo} job */
function noteEnd(before, job) {
    if (!before || isEnded(before) || !isEnded(job) || !job.detail) return;
    const { evaluated = 0, refused = 0, failed = 0 } = job.detail;
    if (job.state === 'error' || evaluated + refused + failed > 0) unseenAnalysesStore.update((ids) => new Set(ids).add(job.id));
}

/** @param {number} id */
const forgetEnd = (id) =>
    unseenAnalysesStore.update((ids) => {
        const left = new Set(ids);
        left.delete(id);
        return left;
    });

/** Running tasks held at their checkpoint by a more urgent computation. */
export const yieldedJobs = derived(jobsStore, ($jobs) => $jobs.filter((j) => j.state === 'running' && j.yielded));

/** Overall progress of the tasks not ended, 0..1, or null when no one knows its total. */
export const jobsProgress = derived(jobsStore, ($jobs) => {
    let done = 0;
    let total = 0;
    for (const job of $jobs) {
        if (isEnded(job) || !(job.total > 0)) continue;
        done += Math.min(job.done, job.total);
        total += job.total;
    }
    return total > 0 ? done / total : null;
});

/** @param {JobInfo} job */
function upsert(job) {
    noteEnd(
        get(jobsStore).find((j) => j.id === job.id),
        job
    );
    jobsStore.update(($jobs) => {
        const i = $jobs.findIndex((j) => j.id === job.id);
        if (i < 0) return [...$jobs, job];
        const next = $jobs.slice();
        next[i] = job;
        return next;
    });
}

/** Loads the registry, then follows its events. Returns the function that stops following. */
export function startJobsFeed() {
    /** @type {Set<number>} */
    const removed = new Set();
    let coresSeen = false;
    const offs = [
        EventsOn('jobs:changed', (/** @type {JobInfo} */ job) => job && upsert(job)),
        EventsOn('jobs:cores', (/** @type {{used: number, total: number}} */ c) => c && ((coresSeen = true), coresStore.set(c))),
        EventsOn('jobs:removed', (/** @type {{id: number}} */ e) => e && (removed.add(e.id), forgetEnd(e.id), jobsStore.update(($jobs) => $jobs.filter((j) => j.id !== e.id))))
    ];
    ListJobs().then(
        // An event received before the list is newer than the list: a change stays, a removal holds.
        (list) => (list || []).forEach((job) => removed.has(job.id) || get(jobsStore).some((j) => j.id === job.id) || upsert(job)),
        (error) => logger.error('could not list the tasks:', error)
    );
    JobCores().then(
        // A jobs:cores received first is newer.
        (c) => coresSeen || coresStore.set(c),
        (error) => logger.error('could not read the cores in use:', error)
    );
    return () => offs.forEach((off) => off && off());
}

/** @param {Promise<unknown>} call */
const settle = (call) => call.catch((error) => logger.error('task action failed:', error));

export const pauseJob = (/** @type {number} */ id) => settle(PauseJob(id));
export const resumeJob = (/** @type {number} */ id) => settle(ResumeJob(id));
export const cancelJob = (/** @type {number} */ id) => settle(CancelJob(id));
export const removeJob = (/** @type {number} */ id) => settle(RemoveJob(id));
export const moveJob = (/** @type {number} */ id, /** @type {number} */ index) => settle(MoveJob(id, index));

/** Everything running or waiting stops at its next checkpoint, or, when all is already paused, goes on. */
export function toggleAllPaused() {
    const live = get(jobsStore).filter((j) => !isEnded(j));
    const pausing = live.some((j) => j.state !== 'paused' && (j.pausable || j.state === 'waiting'));
    return Promise.all(live.filter((j) => (pausing ? j.state !== 'paused' && (j.pausable || j.state === 'waiting') : j.state === 'paused')).map((j) => (pausing ? pauseJob(j.id) : resumeJob(j.id))));
}

/** True when every task not ended is paused. */
export const allPaused = derived(jobsStore, ($jobs) => {
    const live = $jobs.filter((j) => !isEnded(j));
    return live.length > 0 && live.every((j) => j.state === 'paused' || !(j.pausable || j.state === 'waiting'));
});
