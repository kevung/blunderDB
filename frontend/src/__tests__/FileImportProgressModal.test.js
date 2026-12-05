import { describe, test, expect, vi, afterEach } from 'vitest';
import FileImportProgressModal from '../components/FileImportProgressModal.svelte';
import { must } from './helpers/must.js';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { latestJournalEntries } from '../services/importJournal.js';
import { tick } from 'svelte';

/**
 * The end-of-import panel lists the batch's journal (file, outcome, error) and
 * offers to resume an import the user stopped; a line that gave a match opens it.
 */
describe('a', () => {
    afterEach(cleanup);

    const journal = [
        { path: '/c/a.xg', size: 10, outcome: 'new', matchId: 7 },
        { path: '/c/b.xg', size: 10, outcome: 'duplicate', matchId: 7 },
        { path: '/c/c.xg', size: 3, outcome: 'enriched', matchId: 8 },
        { path: '/c/d.xg', size: 3, outcome: 'error', error: 'not a match' }
    ];

    function mount(extra = {}) {
        return render(FileImportProgressModal, {
            props: { visible: true, mode: 'completed', totalFiles: 4, results: { succeeded: 1, failed: 1, skipped: 1, errors: [] }, journal, onClose: vi.fn(), ...extra }
        });
    }

    describe('FileImportProgressModal journal', () => {
        test('lists each file with its outcome and error message', () => {
            const { getByTestId } = mount();
            const box = getByTestId('import-journal');
            expect(box.querySelectorAll('.journal-item')).toHaveLength(4);
            expect(must(box.querySelector('[data-outcome="error"]')).textContent).toContain('not a match');
            expect(box.textContent).toContain('d.xg');
        });

        test('a line with a match opens it; an error line offers nothing to open', async () => {
            const onOpenMatch = vi.fn();
            const { getByTestId } = mount({ onOpenMatch });
            const buttons = getByTestId('import-journal').querySelectorAll('button');
            expect(buttons).toHaveLength(3);
            await fireEvent.click(buttons[2]);
            expect(onOpenMatch).toHaveBeenCalledWith(8);
        });

        test('Resume shows only for an interrupted import and calls back', async () => {
            const first = mount({ interrupted: false, onResume: vi.fn() });
            expect(first.queryByTestId('import-resume')).toBeNull();
            cleanup();
            const onResume = vi.fn();
            const { getByTestId } = mount({ interrupted: true, onResume });
            await fireEvent.click(getByTestId('import-resume'));
            expect(onResume).toHaveBeenCalled();
        });

        test('the journal is windowed', () => {
            const many = Array.from({ length: 250 }, (_, i) => ({ path: `/c/${i}.xg`, outcome: 'new', matchId: i + 1 }));
            const { getByTestId } = mount({ journal: many });
            expect(getByTestId('import-journal').querySelectorAll('.journal-item')).toHaveLength(101);
            expect(getByTestId('more-journal')).toBeTruthy();
        });
    });

    describe('latestJournalEntries', () => {
        test('a file tried again shows its last outcome', () => {
            const out = latestJournalEntries([
                { path: '/a', outcome: 'error', error: 'x' },
                { path: '/b', outcome: 'new', matchId: 1 },
                { path: '/a', outcome: 'new', matchId: 2 }
            ]);
            expect(out.map((e) => [e.path, e.outcome])).toEqual([
                ['/b', 'new'],
                ['/a', 'new']
            ]);
        });
    });
});

/**
 * A night-long import sends thousands of progress events and may collect
 * thousands of errors: the modal must keep up and render a bounded list.
 */
describe('b', () => {
    afterEach(cleanup);

    function progress(/** @type {number} */ i, /** @type {number} */ total) {
        return {
            filesDone: i,
            filesTotal: total,
            imported: i,
            duplicates: 0,
            failed: 0,
            positions: i * 500,
            bytesRead: i * 1000,
            bytesTotal: total * 1000,
            positionsPerSec: 6000,
            etaSeconds: total - i,
            currentFile: `/corpus/${i}.xg`,
            done: false
        };
    }

    describe('FileImportProgressModal at scale', () => {
        test('10 000 progress events render under budget, with rate and ETA', async () => {
            const total = 10000;
            const { rerender, getByTestId } = render(FileImportProgressModal, {
                props: { visible: true, mode: 'importing', totalFiles: total, progress: progress(0, total), onCancel: vi.fn(), onMinimize: vi.fn() }
            });
            const start = performance.now();
            for (let i = 1; i <= total; i++) {
                await rerender({ progress: progress(i, total), currentIndex: i });
            }
            await tick();
            expect(performance.now() - start).toBeLessThan(10000);
            expect(getByTestId('import-rate').textContent).toContain('6000');
        });

        test('10 000 errors render a bounded window and say how many are left', () => {
            const errors = Array.from({ length: 10000 }, (_, i) => ({ file: `/corpus/${i}.xg`, message: 'broken' }));
            const { container, getByTestId } = render(FileImportProgressModal, {
                props: { visible: true, mode: 'completed', totalFiles: 10000, results: { succeeded: 0, failed: 10000, skipped: 0, errors }, onClose: vi.fn() }
            });
            expect(container.querySelectorAll('.error-item').length).toBe(101);
            expect(getByTestId('more-errors').textContent).toContain('9900');
        });

        test('Minimize hands the import to the status bar', async () => {
            const onMinimize = vi.fn();
            const { getByText } = render(FileImportProgressModal, {
                props: { visible: true, mode: 'importing', totalFiles: 3, onCancel: vi.fn(), onMinimize }
            });
            await fireEvent.click(getByText(/^(Réduire|Minimize)$/));
            expect(onMinimize).toHaveBeenCalledOnce();
        });
    });
});
