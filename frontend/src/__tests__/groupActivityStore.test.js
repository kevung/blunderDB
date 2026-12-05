/**
 * groupActivityStore: what a library group reads and writes, and its library writes.
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { readOfLibrary, libraryReplaced, isLibraryLeft, holdingSwitch, writingOnScreen, groupSwitchingStore, libraryMark, writingOnLibrary } from '../stores/groupActivityStore.js';
import { get } from 'svelte/store';
import { HoldLibrary, ReleaseLibrary } from '../stores/libraryHold.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { statusBarTextStore } from '../stores/uiStore.js';
import { tMsg } from '../i18n';

describe('reads', () => {
    /** A promise and the function that settles it. */
    function deferred() {
        /** @type {(v?: unknown) => void} */
        let resolve = () => {};
        /** @type {(e?: unknown) => void} */
        let reject = () => {};
        const promise = new Promise((r, j) => ((resolve = r), (reject = j)));
        return { promise, resolve, reject };
    }

    describe('reads of the library on screen', () => {
        it('a read answers as usual while the library stays on screen', async () => {
            const answer = deferred();
            const read = readOfLibrary(() => answer.promise);
            answer.resolve(['T1']);
            expect(await read).toEqual(['T1']);
        });

        it('a read answered after another library came on screen is dropped, not shown in it', async () => {
            const answer = deferred();
            const read = readOfLibrary(() => answer.promise);
            libraryReplaced();
            answer.resolve(['of the library left']);
            // Rejected, not left pending: a caller waiting on it lowers its loading flag.
            await expect(read).rejects.toSatisfy(isLibraryLeft);
        });

        it('a failure of the library left is not reported in the one coming', async () => {
            const answer = deferred();
            const read = readOfLibrary(() => answer.promise);
            libraryReplaced();
            answer.reject(new Error('gone'));
            await expect(read).rejects.toSatisfy(isLibraryLeft);
        });
    });
});

describe('writes', () => {
    /** A promise and the function that settles it. */
    function deferred() {
        /** @type {(v?: unknown) => void} */
        let resolve = () => {};
        const promise = new Promise((r) => (resolve = r));
        return { promise, resolve };
    }

    describe('writes to the library on screen and switches', () => {
        it('a switch waits for the write sent before it', async () => {
            /** @type {string[]} */
            const order = [];
            const answer = deferred();
            const write = writingOnScreen(async () => {
                await answer.promise;
                order.push('write');
            });
            const sw = holdingSwitch(async () => {
                order.push('switch');
                return true;
            });
            await Promise.resolve();
            expect(order).toEqual([]);
            answer.resolve();
            await Promise.all([write, sw]);
            expect(order).toEqual(['write', 'switch']);
            expect(get(groupSwitchingStore)).toBe(false);
        });

        it('a write is refused while a switch is in flight', async () => {
            const answer = deferred();
            const sw = holdingSwitch(() => answer.promise);
            let ran = false;
            const result = await writingOnScreen(async () => {
                ran = true;
            });
            expect(result).toBeUndefined();
            expect(ran).toBe(false);
            answer.resolve();
            await sw;
        });

        it('a failed write does not hold the switch back', async () => {
            const write = writingOnScreen(() => Promise.reject(new Error('refused')));
            const sw = holdingSwitch(async () => true);
            await expect(write).rejects.toThrow('refused');
            expect(await sw).toBe(true);
        });
    });
});

describe('library writes', () => {
    /** A promise and the function that settles it. */
    function deferred() {
        /** @type {(v?: unknown) => void} */
        let resolve = () => {};
        const promise = new Promise((r) => (resolve = r));
        return { promise, resolve };
    }

    beforeEach(() => {
        vi.mocked(HoldLibrary).mockReset().mockResolvedValue(7);
        vi.mocked(ReleaseLibrary).mockReset().mockResolvedValue(undefined);
        databasePathStore.set('/libs/a.db');
        statusBarTextStore.set('');
    });

    describe('a write naming the rows of the library it read them in', () => {
        it('is held in that library by the backend, and let go once answered', async () => {
            const mark = libraryMark();
            const write = vi.fn().mockResolvedValue('written');
            expect(await writingOnLibrary(mark, write)).toBe('written');
            expect(HoldLibrary).toHaveBeenCalledWith('/libs/a.db');
            expect(write).toHaveBeenCalledOnce();
            expect(ReleaseLibrary).toHaveBeenCalledWith(7);
        });

        it('a switch begun after it waits for the backend to let go', async () => {
            const released = deferred();
            vi.mocked(ReleaseLibrary).mockImplementationOnce(() => released.promise.then(() => undefined));
            /** @type {string[]} */
            const order = [];
            const written = writingOnLibrary(libraryMark(), async () => (order.push('write'), true));
            await Promise.resolve();
            await Promise.resolve();
            const next = holdingSwitch(async () => (order.push('switch'), true));
            await new Promise((r) => setTimeout(r, 0));
            expect(order).toEqual(['write']);
            order.push('release');
            released.resolve();
            await Promise.all([written, next]);
            expect(order).toEqual(['write', 'release', 'switch']);
        });

        it('is let go even when it fails', async () => {
            await expect(writingOnLibrary(libraryMark(), () => Promise.reject(new Error('boom')))).rejects.toThrow('boom');
            expect(ReleaseLibrary).toHaveBeenCalledWith(7);
        });

        it('is not sent once another library came on screen, and the status bar says so', async () => {
            const mark = libraryMark();
            libraryReplaced();
            databasePathStore.set('/libs/b.db');
            const write = vi.fn().mockResolvedValue(true);
            expect(await writingOnLibrary(mark, write)).toBeUndefined();
            expect(write).not.toHaveBeenCalled();
            expect(HoldLibrary).not.toHaveBeenCalled();
            expect(get(statusBarTextStore)).toEqual(tMsg('libraryGroups.writeDropped'));
        });

        it('is not sent when the backend carries another library, and the status bar says so', async () => {
            vi.mocked(HoldLibrary).mockRejectedValue(new Error('the library these rows were read in is no longer the open one'));
            const write = vi.fn().mockResolvedValue(true);
            expect(await writingOnLibrary(libraryMark(), write)).toBeUndefined();
            expect(write).not.toHaveBeenCalled();
            expect(ReleaseLibrary).not.toHaveBeenCalled();
            expect(get(statusBarTextStore)).toEqual(tMsg('libraryGroups.writeDropped'));
        });

        it('is not sent during a switch; a switch begun after it waits for its answer', async () => {
            const during = deferred();
            const sw = holdingSwitch(() => during.promise);
            const write = vi.fn().mockResolvedValue(true);
            expect(await writingOnLibrary(libraryMark(), write)).toBeUndefined();
            expect(write).not.toHaveBeenCalled();
            expect(get(statusBarTextStore)).toEqual(tMsg('libraryGroups.switching'));
            during.resolve();
            await sw;

            /** @type {string[]} */
            const order = [];
            const answer = deferred();
            const written = writingOnLibrary(libraryMark(), async () => (await answer.promise, order.push('write'), true));
            await Promise.resolve();
            const next = holdingSwitch(async () => (order.push('switch'), true));
            answer.resolve();
            await Promise.all([written, next]);
            expect(order).toEqual(['write', 'switch']);
        });
    });
});
