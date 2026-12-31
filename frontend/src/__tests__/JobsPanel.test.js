/**
 * Le volet Calculs : analyses et tâches de service, leurs actions, ce qu'elles laissent, et ce
 * qu'une fermeture a interrompu. Monté pour de bon : un composant qui plante au montage échoue ici.
 */
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent, waitFor, within } from '@testing-library/svelte';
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
    InterruptedAnalyses: vi.fn(() => Promise.resolve(/** @type {any[]} */ ([]))),
    ResumeAnalysis: vi.fn(() => Promise.resolve(13)),
    ForgetAnalysis: vi.fn(() => Promise.resolve()),
    openPositionIDs: vi.fn()
}));

vi.mock('../services/positionLoader.js', () => ({ openPositionIDs: mocks.openPositionIDs }));
vi.mock('../../wailsjs/go/gui/App.js', async (original) => ({
    .../** @type {object} */ (await original()),
    InterruptedAnalyses: mocks.InterruptedAnalyses,
    ResumeAnalysis: mocks.ResumeAnalysis,
    ForgetAnalysis: mocks.ForgetAnalysis,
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
import { confirmModalStore, resolveConfirm } from '../services/confirmService.js';
import { jobsStore, unseenAnalysesStore, coresStore, yieldedJobs, startJobsFeed, runningJobs, waitingJobs, endedJobs, jobsProgress } from '../stores/jobsStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { interruptedStore, readInterrupted } from '../services/interruptedAnalyses.js';
import { registerKeys } from '../services/keyDispatch.js';
import JobsPanel from '../components/JobsPanel.svelte';

/** Answers the confirmation on screen. @param {boolean} yes */
async function answer(yes) {
    await waitFor(() => expect(get(confirmModalStore)).not.toBeNull());
    resolveConfirm(yes);
    await Promise.resolve();
}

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
    ended: 0,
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
    interruptedStore.set([]);
    confirmModalStore.set(null);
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

describe('JobsPanel', () => {
    test('cœurs utilisés en tête et marque de la tâche qui cède', async () => {
        coresStore.set({ used: 3, total: 8 });
        jobsStore.set([job({ id: 1, yielded: true }), job({ id: 5, yielded: false })]);
        const { findByTestId, getAllByTestId } = render(JobsPanel);
        expect((await findByTestId('jobs-cores')).textContent).toContain('3 / 8');
        expect(getAllByTestId('job-state').map((e) => e.textContent)).toEqual(['Running', 'Yielding']);
    });

    test.each([0, 1])('une tâche en pause le dit et se reprend, rang %i', async (position) => {
        jobsStore.set([job({ id: 2, state: 'paused', position, total: 0, done: 0 })]);
        const { getByTestId, container } = render(JobsPanel);
        expect(getByTestId('job-state').textContent).toBe('Paused');
        // Rien n'avance : pas de barre animée.
        expect(container.querySelector('progress')?.getAttribute('value')).toBe('0');
        await fireEvent.click(getByTestId('job-resume'));
        expect(mocks.ResumeJob).toHaveBeenCalledWith(2);
    });

    test('les analyses à part des tâches de service, les terminées repliées tant que quelque chose court', async () => {
        jobsStore.set([...JOBS, job({ id: 6, kind: 'export', label: 'a.db', state: 'done', ended: 9 })]);
        const { getByTestId } = render(JobsPanel);
        const analyses = within(getByTestId('jobs-analyses'));
        const services = within(getByTestId('jobs-services'));
        expect(analyses.getAllByTestId('job-row').map((r) => r.dataset.jobId)).toEqual(['1', '2', '3']);
        expect(services.getAllByTestId('job-row').map((r) => r.dataset.jobId)).toEqual(['6']);
        await fireEvent.click(analyses.getByTestId('jobs-ended-toggle'));
        expect(analyses.getAllByTestId('job-row')).toHaveLength(4);
    });

    test('sans rien en cours, les terminées sont ouvertes, la dernière finie en haut, et s’effacent ensemble', async () => {
        jobsStore.set([job({ id: 4, state: 'done', ended: 2 }), job({ id: 5, state: 'error', ended: 1 }), job({ id: 6, state: 'done', ended: 3 })]);
        const { findByTestId, getAllByTestId } = render(JobsPanel);
        expect((await findByTestId('jobs-ended-toggle')).getAttribute('aria-expanded')).toBe('true');
        expect(getAllByTestId('job-row').map((r) => r.dataset.jobId)).toEqual(['6', '4', '5']);
        await fireEvent.click(await findByTestId('jobs-clear-ended'));
        expect(mocks.RemoveJob.mock.calls.map((c) => /** @type {unknown[]} */ (c)[0])).toEqual([6, 4, 5]);
    });

    test('pastille de bibliothèque et compteur fait / total', async () => {
        const { findAllByTestId } = render(JobsPanel);
        const [chip] = await findAllByTestId('job-library');
        expect(chip.getAttribute('style')).toContain('--group-color-1');
        const [count] = await findAllByTestId('job-count');
        expect(count.textContent.trim()).toBe('2 / 8');
    });

    test('une tâche en cours se met en pause et s’annule', async () => {
        const { findByTestId } = render(JobsPanel);
        await fireEvent.click(await findByTestId('job-pause'));
        expect(mocks.PauseJob).toHaveBeenCalledWith(1);
        await fireEvent.click(await findByTestId('job-cancel'));
        expect(mocks.CancelJob).toHaveBeenCalledWith(1);
    });

    test('une tâche en attente monte, descend et se retire', async () => {
        const { findAllByTestId } = render(JobsPanel);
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
        const { findByTestId } = render(JobsPanel);
        await fireEvent.click(await findByTestId('jobs-pause-all'));
        await waitFor(() => expect(mocks.PauseJob).toHaveBeenCalledTimes(3));
    });

    test('Échap depuis le volet le ferme', async () => {
        const onClose = vi.fn();
        const { getByTestId } = render(JobsPanel, { props: { onClose } });
        await fireEvent.keyDown(getByTestId('jobs-close'), { key: 'Escape' });
        expect(onClose).toHaveBeenCalledTimes(1);
    });

    test('Échap le ferme où que soit le focus, avant le panneau de l’onglet, sauf une saisie en cours', async () => {
        const onClose = vi.fn();
        const docked = vi.fn();
        const off = registerKeys('matchPanel', docked);
        const { unmount } = render(JobsPanel, { props: { onClose } });
        const field = document.body.appendChild(document.createElement('input'));
        field.focus();
        await fireEvent.keyDown(field, { key: 'Escape' });
        expect(onClose).not.toHaveBeenCalled();
        expect(docked).toHaveBeenCalledTimes(1);
        field.remove(); // what « Retirer » does: the focused element goes, the focus falls on the page
        await fireEvent.keyDown(document.body, { key: 'Escape' });
        expect(onClose).toHaveBeenCalledTimes(1);
        expect(docked).toHaveBeenCalledTimes(1);
        unmount();
        off();
    });

    test('sans tâche, une ligne vide', async () => {
        jobsStore.set([]);
        const { findByTestId } = render(JobsPanel);
        await findByTestId('jobs-empty');
    });
});

describe("le résultat d'une analyse", () => {
    const detail = { engine: 'Grebe', level: 'Smart', cover: 'missing', evaluated: 120, errors: 14, refused: 2, refusedRange: 2, refusedMixed: 0, refusedOther: 0, failed: 0 };
    const analysis = (/** @type {Record<string, any>} */ over) =>
        job({ id: 5, kind: 'analysis', label: 'Ann – Bob', state: 'done', done: 123, total: 123, pausable: false, cancelable: false, detail, ...over });

    test('chaque compte ouvre ses positions, et le volet reste', async () => {
        jobsStore.set([analysis({ detail: { ...detail, noMove: 4 } })]);
        const onClose = vi.fn();
        const { getByTestId, queryByTestId } = render(JobsPanel, { props: { onClose } });
        expect(getByTestId('job-engine').textContent).toContain('Grebe');
        expect(getByTestId('job-part-refused-range').textContent).toBe('2');
        expect(getByTestId('job-part-no-move').textContent).toBe('4');
        expect(queryByTestId('job-part-refused-mixed')).toBeNull();
        expect(queryByTestId('job-part-failed')).toBeNull();
        await fireEvent.click(getByTestId('job-part-errors'));
        await waitFor(() => expect(mocks.openPositionIDs).toHaveBeenCalledWith([7, 9], { comeBack: true, fromGroup: undefined, label: 'Ann – Bob · Errors' }));
        expect(mocks.AnalysisIDs).toHaveBeenCalledWith(5, 'errors');
        expect(onClose).not.toHaveBeenCalled();
    });

    test('nommée dès le lancement : portée, moteur et niveau, vitesse et temps restant', () => {
        const live = { ...detail, evaluated: 40, reach: 'matches', reachCount: 3, perSecond: 8.24, secondsLeft: 610 };
        jobsStore.set([analysis({ label: '', state: 'running', done: 40, total: 5000, detail: live })]);
        const { getByTestId } = render(JobsPanel);
        expect(getByTestId('job-object').textContent).toContain('3');
        expect(getByTestId('job-engine').textContent).toBe('Grebe 2-ply (Smart)');
        expect(getByTestId('job-speed').textContent).toBe('8.2/s');
        expect(getByTestId('job-left').textContent).toContain('10 min');
    });

    test('ce qu’une fermeture a interrompu se reprend ou se retire', async () => {
        databasePathStore.set('/tmp/a.db');
        mocks.InterruptedAnalyses.mockResolvedValueOnce([{ id: 77, label: 'Ann – Bob', detail: { ...detail, evaluated: 0, errors: 0, refused: 0, refusedRange: 0 } }]);
        await readInterrupted('/tmp/a.db');
        const { getByTestId, queryByTestId } = render(JobsPanel);
        expect(getByTestId('job-interrupted').textContent).toContain('Ann – Bob');
        await fireEvent.click(getByTestId('interrupted-resume'));
        expect(mocks.ResumeAnalysis).toHaveBeenCalledWith(77);
        await waitFor(() => expect(queryByTestId('job-interrupted')).toBeNull());
        interruptedStore.set(/** @type {any} */ ([{ id: 78, label: '', detail: { ...detail, reach: 'library', reachCount: 1 } }]));
        await waitFor(() => getByTestId('interrupted-forget'));
        await fireEvent.click(getByTestId('interrupted-forget'));
        expect(mocks.ForgetAnalysis).not.toHaveBeenCalled();
        await answer(true);
        expect(mocks.ForgetAnalysis).toHaveBeenCalledWith(78);
    });

    test('retirer un résultat demande confirmation, effacer les terminés aussi', async () => {
        jobsStore.set([analysis({})]);
        const { getByTestId } = render(JobsPanel);
        await fireEvent.click(getByTestId('job-remove'));
        await answer(false);
        await fireEvent.click(getByTestId('jobs-clear-ended'));
        await answer(false);
        expect(mocks.RemoveJob).not.toHaveBeenCalled();
        await fireEvent.click(getByTestId('job-remove'));
        await answer(true);
        expect(mocks.RemoveJob).toHaveBeenCalledWith(5);
    });

    test('un lot rattrapé ne propose plus de relancer', () => {
        jobsStore.set([analysis({ state: 'cancelled', detail: { ...detail, caughtUp: true } })]);
        const { queryByTestId } = render(JobsPanel);
        expect(queryByTestId('job-restart')).toBeNull();
    });

    test('en pause, le temps restant reste dit ; une analyse interrompue dit ce qui reste', () => {
        jobsStore.set([analysis({ state: 'paused', done: 40, total: 5000, detail: { ...detail, perSecond: 8, secondsLeft: 610 } })]);
        interruptedStore.set(/** @type {any} */ ([{ id: 78, label: 'x', left: 678, detail: { ...detail, reach: 'library', reachCount: 1 } }]));
        const { getByTestId, queryByTestId } = render(JobsPanel);
        expect(getByTestId('job-left').textContent).toContain('10 min');
        expect(queryByTestId('job-speed')).toBeNull();
        expect(getByTestId('interrupted-left').textContent).toContain('678');
    });

    test('une bibliothèque fermée le dit', async () => {
        jobsStore.set([analysis({})]);
        mocks.AnalysisIDs.mockRejectedValueOnce(new Error('the library this analysis worked on is no longer open'));
        const onClose = vi.fn();
        const { getByTestId } = render(JobsPanel, { props: { onClose } });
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
        const { getByTestId, queryByTestId } = render(JobsPanel, {});
        expect(getByTestId('job-end').textContent).toBe(end);
        expect(getByTestId('job-restart')).toBeTruthy();
        if (over.failedReason) expect(getByTestId('job-failed-reason').textContent).toBe("another program is changing the library's files");
        else expect(queryByTestId('job-failed-reason')).toBeNull();
    });

    test("ce que la table intégrée a évalué s'ouvre, avec le remède", () => {
        jobsStore.set([analysis({ detail: { ...detail, builtInMet: 3 } })]);
        const { getByTestId } = render(JobsPanel, {});
        expect(getByTestId('job-part-built-in-met').textContent).toBe('3');
        expect(getByTestId('job-built-in-met').textContent).toContain('restore the built-in table');
    });

    test('un rollout nomme son préréglage et ouvre ses positions', async () => {
        jobsStore.set([job({ id: 5, kind: 'rollout-batch', label: 'Ann – Bob', state: 'done', done: 123, total: 123, detail: { ...detail, engine: 'Grebe', level: '', rollout: 'fast' } })]);
        const { getByTestId } = render(JobsPanel);
        await waitFor(() => expect(getByTestId('job-engine').textContent).toBe('Grebe Rollout (Fast)'));
        expect(getByTestId('job-part-evaluated').textContent).toBe(String(detail.evaluated));
    });

    test("la raison d'un échec se lit, et ce qui reste se relance", async () => {
        jobsStore.set([analysis({ state: 'error', error: 'disk full' })]);
        const { getByTestId } = render(JobsPanel, {});
        expect(getByTestId('job-error').textContent).toBe('disk full');
        await fireEvent.click(getByTestId('job-restart'));
        expect(mocks.RestartAnalysis).toHaveBeenCalledWith(5);
    });

    test('rien à relancer après une analyse finie sans échec', () => {
        jobsStore.set([analysis({})]);
        const { queryByTestId } = render(JobsPanel, {});
        expect(queryByTestId('job-restart')).toBeNull();
    });

    test("la fin d'une analyse attend d'être regardée", async () => {
        jobsStore.set([analysis({ state: 'running' })]);
        const stop = startJobsFeed();
        mocks.handlers['jobs:changed'](analysis({}));
        expect([...get(unseenAnalysesStore)]).toEqual([5]);
        render(JobsPanel, {});
        await waitFor(() => expect(get(unseenAnalysesStore).size).toBe(0));
        stop();
    });
});
