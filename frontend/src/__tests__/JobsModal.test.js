/**
 * Le panneau Calculs et sa puce : trois groupes, les actions de chaque ligne, la puce unique
 * de la barre d'état. Monté pour de bon : un composant qui plante au montage échoue ici.
 */
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent, waitFor } from '@testing-library/svelte';
import { get } from 'svelte/store';

const mocks = vi.hoisted(() => ({
    handlers: /** @type {Record<string, (p: any) => void>} */ ({}),
    ListJobs: vi.fn(() => Promise.resolve([])),
    JobCores: vi.fn(() => Promise.resolve({ used: 0, total: 8 })),
    CancelJob: vi.fn(() => Promise.resolve()),
    PauseJob: vi.fn(() => Promise.resolve()),
    ResumeJob: vi.fn(() => Promise.resolve()),
    MoveJob: vi.fn(() => Promise.resolve()),
    RemoveJob: vi.fn(() => Promise.resolve()),
    AnalysisIDs: vi.fn(() => Promise.resolve([7, 9])),
    RestartAnalysis: vi.fn(() => Promise.resolve(12)),
    openPositionIDs: vi.fn()
}));

vi.mock('../services/positionLoader.js', () => ({ openPositionIDs: mocks.openPositionIDs }));
vi.mock('../../wailsjs/go/gui/App.js', () => ({
    ListJobs: mocks.ListJobs,
    JobCores: mocks.JobCores,
    CancelJob: mocks.CancelJob,
    PauseJob: mocks.PauseJob,
    ResumeJob: mocks.ResumeJob,
    MoveJob: mocks.MoveJob,
    RemoveJob: mocks.RemoveJob,
    AnalysisIDs: mocks.AnalysisIDs,
    RestartAnalysis: mocks.RestartAnalysis
}));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({
    EventsOn: vi.fn((name, cb) => {
        mocks.handlers[name] = cb;
        return () => {};
    })
}));

import { statusBarTextStore } from '../stores/uiStore.js';
import { jobsStore, unseenAnalysesStore, coresStore, yieldedJobs, startJobsFeed, runningJobs, waitingJobs, endedJobs, jobsProgress } from '../stores/jobsStore.js';
import JobsModal from '../components/JobsModal.svelte';

/** @param {Record<string, any>} [over] */
const job = (over) => ({
    id: 1,
    yielded: false,
    kind: 'rollout',
    label: 'Position 3',
    library: 1,
    priority: 'requested',
    state: 'running',
    done: 2,
    total: 8,
    position: 0,
    pausable: true,
    cancelable: true,
    ...over
});

const JOBS = [
    job({ id: 1 }),
    job({ id: 2, kind: 'gammonnet-missing', label: 'x', state: 'waiting', done: 0, total: 10, position: 1, pausable: false }),
    job({ id: 3, kind: 'gammonnet-missing', label: 'y', state: 'waiting', done: 0, total: 5, position: 2, pausable: false }),
    job({ id: 4, state: 'done', done: 8, total: 8, pausable: false, cancelable: false })
];

beforeEach(() => {
    vi.clearAllMocks();
    jobsStore.set(JOBS);
});
afterEach(() => {
    cleanup();
    jobsStore.set([]);
    coresStore.set(null);
});

describe('jobsStore', () => {
    test('les événements jobs:* alimentent le registre', async () => {
        jobsStore.set([]);
        /** @type {any} */ (mocks.ListJobs).mockResolvedValueOnce([job({ id: 9 })]);
        const stop = startJobsFeed();
        await waitFor(() => expect(get(jobsStore).map((j) => j.id)).toEqual([9]));
        mocks.handlers['jobs:changed'](job({ id: 9, done: 5 }));
        mocks.handlers['jobs:changed'](job({ id: 10 }));
        expect(get(jobsStore).find((j) => j.id === 9)?.done).toBe(5);
        mocks.handlers['jobs:removed']({ id: 9 });
        expect(get(jobsStore).map((j) => j.id)).toEqual([10]);
        stop();
    });

    test('les groupes et la progression globale', () => {
        expect(get(runningJobs).map((j) => j.id)).toEqual([1]);
        expect(get(waitingJobs).map((j) => j.id)).toEqual([2, 3]);
        expect(get(endedJobs).map((j) => j.id)).toEqual([4]);
        // Les tâches terminées ne comptent pas : (2 + 0 + 0) / (8 + 10 + 5).
        expect(get(jobsProgress)).toBeCloseTo(2 / 23);
    });
});

describe('jobsStore, courses', () => {
    test('une tâche retirée pendant ListJobs ne revient pas', async () => {
        jobsStore.set([]);
        /** @type {(v: any) => void} */
        let answer = () => {};
        mocks.ListJobs.mockReturnValueOnce(new Promise((resolve) => (answer = resolve)));
        const stop = startJobsFeed();
        mocks.handlers['jobs:removed']({ id: 9 });
        answer([job({ id: 9 }), job({ id: 10 })]);
        await waitFor(() => expect(get(jobsStore).map((j) => j.id)).toEqual([10]));
        stop();
    });
});

describe('jobsStore, cœurs et cession', () => {
    test('jobs:cores remplace la lecture initiale, plus ancienne', async () => {
        /** @type {(v: any) => void} */
        let resolve = () => {};
        mocks.JobCores.mockReturnValueOnce(new Promise((r) => (resolve = r)));
        const stop = startJobsFeed();
        mocks.handlers['jobs:cores']({ used: 5, total: 8 });
        resolve({ used: 0, total: 8 });
        await Promise.resolve();
        expect(get(coresStore)).toEqual({ used: 5, total: 8 });
        stop();
    });

    test('une tâche en cours qui cède est listée à part', () => {
        jobsStore.set([job({ id: 1, yielded: true }), job({ id: 2, state: 'paused', yielded: false })]);
        expect(get(yieldedJobs).map((j) => j.id)).toEqual([1]);
    });
});

describe('JobsModal', () => {
    test('cœurs utilisés en tête et marque de la tâche qui cède', async () => {
        coresStore.set({ used: 3, total: 8 });
        jobsStore.set([job({ id: 1, yielded: true }), job({ id: 5, yielded: false })]);
        const { findByTestId, getAllByTestId } = render(JobsModal, { props: { visible: true, onClose: vi.fn() } });
        expect((await findByTestId('jobs-cores')).textContent).toContain('3 / 8');
        const marks = getAllByTestId('job-yielded');
        expect(marks).toHaveLength(1);
        expect(/** @type {HTMLElement} */ (marks[0].closest('[data-testid="job-row"]')).dataset.jobId).toBe('1');
    });

    test('une tâche en attente mise en pause se reprend', async () => {
        jobsStore.set([job({ id: 2, state: 'paused', position: 1, pausable: false })]);
        const { findByTestId } = render(JobsModal, { props: { visible: true, onClose: vi.fn() } });
        await findByTestId('job-paused');
        await fireEvent.click(await findByTestId('job-resume'));
        expect(mocks.ResumeJob).toHaveBeenCalledWith(2);
    });

    test('monte les trois groupes, les terminés repliés tant que quelque chose court', async () => {
        const { findByTestId, getAllByTestId } = render(JobsModal, { props: { visible: true, onClose: vi.fn() } });
        await findByTestId('jobs-running');
        await findByTestId('jobs-waiting');
        await findByTestId('jobs-ended');
        expect(getAllByTestId('job-row')).toHaveLength(3);
        const toggle = await findByTestId('jobs-ended-toggle');
        expect(toggle.getAttribute('aria-expanded')).toBe('false');
        await fireEvent.click(toggle);
        expect(getAllByTestId('job-row')).toHaveLength(4);
    });

    test('sans rien en cours, les terminés sont ouverts et s’effacent ensemble', async () => {
        jobsStore.set([job({ id: 4, state: 'done' }), job({ id: 5, state: 'error' })]);
        const { findByTestId, getAllByTestId } = render(JobsModal, { props: { visible: true, onClose: vi.fn() } });
        expect((await findByTestId('jobs-ended-toggle')).getAttribute('aria-expanded')).toBe('true');
        expect(getAllByTestId('job-row')).toHaveLength(2);
        await fireEvent.click(await findByTestId('jobs-clear-ended'));
        expect(mocks.RemoveJob.mock.calls.map((c) => /** @type {unknown[]} */ (c)[0])).toEqual([4, 5]);
    });

    test('pastille de bibliothèque et compteur fait / total', async () => {
        const { findAllByTestId } = render(JobsModal, { props: { visible: true, onClose: vi.fn() } });
        const [chip] = await findAllByTestId('job-library');
        expect(chip.getAttribute('style')).toContain('--group-color-1');
        const [count] = await findAllByTestId('job-count');
        expect(count.textContent.trim()).toBe('2 / 8');
    });

    test('une tâche en cours se met en pause et s’annule', async () => {
        const { findByTestId } = render(JobsModal, { props: { visible: true, onClose: vi.fn() } });
        await fireEvent.click(await findByTestId('job-pause'));
        expect(mocks.PauseJob).toHaveBeenCalledWith(1);
        await fireEvent.click(await findByTestId('job-cancel'));
        expect(mocks.CancelJob).toHaveBeenCalledWith(1);
    });

    test('une tâche en attente monte, descend et se retire', async () => {
        const { findAllByTestId } = render(JobsModal, { props: { visible: true, onClose: vi.fn() } });
        const ups = await findAllByTestId('job-up');
        const downs = await findAllByTestId('job-down');
        expect(/** @type {HTMLButtonElement} */ (ups[0]).disabled).toBe(true);
        expect(/** @type {HTMLButtonElement} */ (downs[1]).disabled).toBe(true);
        await fireEvent.click(ups[1]);
        expect(mocks.MoveJob).toHaveBeenCalledWith(3, 0);
        await fireEvent.click(downs[0]);
        expect(mocks.MoveJob).toHaveBeenCalledWith(2, 1);
        const removes = await findAllByTestId('job-remove');
        await fireEvent.click(removes[0]);
        expect(mocks.RemoveJob).toHaveBeenCalledWith(2);
    });

    test('Tout en pause arrête ce qui court et ce qui attend', async () => {
        const { findByTestId } = render(JobsModal, { props: { visible: true, onClose: vi.fn() } });
        await fireEvent.click(await findByTestId('jobs-pause-all'));
        await waitFor(() => expect(mocks.PauseJob).toHaveBeenCalledTimes(3));
    });

    test('le compteur ouvre la bibliothèque de la tâche et ferme le panneau', async () => {
        const onClose = vi.fn();
        const { findAllByTestId } = render(JobsModal, { props: { visible: true, onClose } });
        await fireEvent.click((await findAllByTestId('job-count'))[0]);
        await waitFor(() => expect(onClose).toHaveBeenCalled());
    });

    test('sans tâche, une ligne vide', async () => {
        jobsStore.set([]);
        const { findByTestId } = render(JobsModal, { props: { visible: true, onClose: vi.fn() } });
        await findByTestId('jobs-empty');
    });
});

describe("le résultat d'une analyse", () => {
    const detail = { engine: 'Grebe', level: 'Smart', cover: 'missing', evaluated: 120, errors: 14, refused: 3, refusedBeaver: 2, refusedTable: 1, refusedRange: 0, refusedOther: 0, failed: 0 };
    const analysis = (/** @type {Record<string, any>} */ over) =>
        job({ id: 5, kind: 'analysis', label: 'Ann – Bob', state: 'done', done: 123, total: 123, pausable: false, cancelable: false, detail, ...over });

    test('chaque compte ouvre ses positions et ferme le panneau', async () => {
        jobsStore.set([analysis({})]);
        const onClose = vi.fn();
        const { getByTestId, queryByTestId } = render(JobsModal, { props: { visible: true, onClose } });
        expect(getByTestId('job-engine').textContent).toContain('Grebe');
        expect(getByTestId('job-part-refused-beaver').textContent).toBe('2');
        expect(queryByTestId('job-part-refused-range')).toBeNull();
        expect(queryByTestId('job-part-failed')).toBeNull();
        await fireEvent.click(getByTestId('job-part-errors'));
        await waitFor(() => expect(onClose).toHaveBeenCalled());
        expect(mocks.AnalysisIDs).toHaveBeenCalledWith(5, 'errors');
        expect(mocks.openPositionIDs).toHaveBeenCalledWith([7, 9]);
    });

    test('une bibliothèque fermée le dit et laisse le panneau ouvert', async () => {
        jobsStore.set([analysis({})]);
        mocks.AnalysisIDs.mockRejectedValueOnce(new Error('the library this analysis worked on is no longer open'));
        const onClose = vi.fn();
        const { getByTestId } = render(JobsModal, { props: { visible: true, onClose } });
        await fireEvent.click(getByTestId('job-part-evaluated'));
        await waitFor(() => expect(get(statusBarTextStore)).toBeTruthy());
        expect(onClose).not.toHaveBeenCalled();
        expect(mocks.openPositionIDs).not.toHaveBeenCalled();
    });

    test.each([
        ['tout refusé', { evaluated: 0, refused: 3, failed: 0, failedReason: '' }, 'Nothing analyzed'],
        ['des échecs', { evaluated: 120, failed: 185, failedReason: 'sqlite: disk I/O error (8714)' }, 'Done, with failures']
    ])('%s : la fin le dit, et Relancer est proposé', (_name, over, end) => {
        jobsStore.set([job({ id: 5, kind: 'analysis', label: 'Ann – Bob', state: 'done', done: 305, total: 305, detail: { ...detail, ...over } })]);
        const { getByTestId, queryByTestId } = render(JobsModal, { props: { visible: true, onClose: () => {} } });
        expect(getByTestId('job-end').textContent).toBe(end);
        expect(getByTestId('job-restart')).toBeTruthy();
        if (over.failedReason) expect(getByTestId('job-failed-reason').textContent).toBe("another program is changing the library's files");
        else expect(queryByTestId('job-failed-reason')).toBeNull();
    });

    test('ce que gammonNet a suppléé porte son nom et ouvre ses positions', async () => {
        jobsStore.set([job({ id: 5, kind: 'analysis', label: 'Ann – Bob', state: 'done', done: 123, total: 123, detail: { ...detail, recourse: 7 } })]);
        const { getByTestId, queryByTestId } = render(JobsModal, { props: { visible: true, onClose: () => {} } });
        expect(getByTestId('job-engine').textContent).toContain('Grebe');
        expect(getByTestId('job-part-recourse').textContent).toBe('7');
        jobsStore.set([job({ id: 5, kind: 'analysis', label: 'Ann – Bob', state: 'done', done: 123, total: 123, detail: { ...detail, recourse: 120 } })]);
        await waitFor(() => expect(getByTestId('job-engine').textContent).toBe('gammonNet'));
        expect(queryByTestId('job-part-recourse')).toBeNull();
    });

    test("la raison d'un échec se lit, et ce qui reste se relance", async () => {
        jobsStore.set([analysis({ state: 'error', error: 'disk full' })]);
        const { getByTestId } = render(JobsModal, { props: { visible: true, onClose: () => {} } });
        expect(getByTestId('job-error').textContent).toBe('disk full');
        await fireEvent.click(getByTestId('job-restart'));
        expect(mocks.RestartAnalysis).toHaveBeenCalledWith(5);
    });

    test('rien à relancer après une analyse finie sans échec', () => {
        jobsStore.set([analysis({})]);
        const { queryByTestId } = render(JobsModal, { props: { visible: true, onClose: () => {} } });
        expect(queryByTestId('job-restart')).toBeNull();
    });

    test("la fin d'une analyse attend d'être regardée", async () => {
        jobsStore.set([analysis({ state: 'running' })]);
        const stop = startJobsFeed();
        mocks.handlers['jobs:changed'](analysis({}));
        expect([...get(unseenAnalysesStore)]).toEqual([5]);
        render(JobsModal, { props: { visible: true, onClose: () => {} } });
        await waitFor(() => expect(get(unseenAnalysesStore).size).toBe(0));
        stop();
    });
});
