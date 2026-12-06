/**
 * databaseService.test.js
 *
 * databaseService.js orchestrates opening/creating/closing a database: file
 * dialogs, the version check, the read-only fallback, the protected-copy
 * prompt, and the various stores it resets along the way. It had 0 test file
 * and 7.4% line coverage (D.13, #214) — every Wails binding it calls is
 * mocked here; the stores it reads and writes are the real Svelte stores.
 */

import { lessonOf } from './helpers/fixtures.js';
import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/gui/App.js', () => ({
    SaveDatabaseDialog: vi.fn(),
    OpenDatabaseDialog: vi.fn(),
    DeleteFile: vi.fn(),
    OpenLibrary: vi.fn(),
    CancelLibraryOpen: vi.fn(),
    LibraryGroupHolding: vi.fn(),
    CreateLibraryGroup: vi.fn()
}));

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    RecreateDatabase: vi.fn(),
    IsOpenDatabase: vi.fn(() => Promise.resolve(false)),
    CheckDatabaseVersion: vi.fn(),
    GetDatabaseVersion: vi.fn(),
    IsReadOnly: vi.fn(),
    IsProtectedCopyPath: vi.fn(),
    OpenProtectedCopyPath: vi.fn(),
    DeleteProtectedCopyPath: vi.fn()
}));

vi.mock('../../wailsjs/runtime/runtime.js', () => ({
    WindowSetTitle: vi.fn(),
    Quit: vi.fn(),
    EventsOn: vi.fn(() => () => {})
}));

vi.mock('../../wailsjs/go/main/Config.js', () => ({
    SaveLastDatabasePath: vi.fn()
}));

// Dynamically imported from within databaseService.js — mocked so the
// orchestration under test never pulls in the real (much heavier) modules.
vi.mock('../stores/libraryCountsStore.js', () => ({ refreshLibraryCounts: vi.fn() }));
vi.mock('../services/positionService.js', () => ({
    loadAllPositions: vi.fn().mockResolvedValue(undefined)
}));

vi.mock('../services/sessionService.js', () => ({
    restoreSessionState: vi.fn().mockResolvedValue(undefined),
    saveSessionState: vi.fn().mockResolvedValue(undefined)
}));

import { SaveDatabaseDialog, OpenDatabaseDialog, OpenLibrary, LibraryGroupHolding, CreateLibraryGroup } from '../../wailsjs/go/gui/App.js';
import { libraryMark, writingOnLibrary } from '../stores/groupActivityStore.js';
import { tMsg } from '../i18n';
import {
    RecreateDatabase,
    IsOpenDatabase,
    CheckDatabaseVersion,
    GetDatabaseVersion,
    IsReadOnly,
    IsProtectedCopyPath,
    OpenProtectedCopyPath,
    DeleteProtectedCopyPath
} from '../../wailsjs/go/database/Database.js';
import { WindowSetTitle, Quit } from '../../wailsjs/runtime/runtime.js';
import { SaveLastDatabasePath } from '../../wailsjs/go/main/Config.js';
import { refreshLibraryCounts } from '../stores/libraryCountsStore.js';
import { loadAllPositions } from '../services/positionService.js';
import { restoreSessionState, saveSessionState } from '../services/sessionService.js';
import { openDirectionIdStore } from '../stores/directionStore.js';

import {
    newDatabase,
    createBaseBeside,
    openDatabase,
    openDatabaseByPath,
    exitApp,
    closeWarningModal,
    unlockProtectedCopy,
    cancelProtectedCopy,
    warningMessageStore,
    protectedCopyPathStore,
    protectedCopyErrorStore,
    setStatusBarMessage
} from '../services/databaseService.js';

import refusal from '../../../testdata/reader_floor_refusal.json';
import { databasePathStore, databaseReadOnlyStore } from '../stores/databaseStore.js';
import { selectedMoveStore } from '../stores/analysisStore.js';
import { searchEmptyStore } from '../stores/searchParamsStore.js';
import { statusBarTextStore, statusBarModeStore, commentTextStore, activeModal, MODAL } from '../stores/uiStore.js';
import { ankiDecksStore, selectedAnkiDeckStore, ankiViewModeStore, ankiAnswerShownStore } from '../stores/ankiStore.js';
import { transcriptionStore } from '../stores/transcriptionStore.js';
import { lessonStore, lessonStepIndexStore } from '../stores/lessonStore.js';
import { transferHistoryStore } from '../stores/transferBasketStore.js';
import { activeGroupId } from '../stores/groupActivityStore.js';

// ── Helpers ───────────────────────────────────────────────────────────────────

function resetStores() {
    databasePathStore.set('');
    statusBarTextStore.set('');
    statusBarModeStore.set('NORMAL');
    commentTextStore.set('');
    selectedMoveStore.set(null);
    warningMessageStore.set('');
    protectedCopyPathStore.set('');
    protectedCopyErrorStore.set('');
    ankiDecksStore.set(['stale']);
    selectedAnkiDeckStore.set({ id: 1 });
    ankiViewModeStore.set('review');
    ankiAnswerShownStore.set(true);
    activeModal.set(null);
}

beforeEach(() => {
    vi.clearAllMocks();
    resetStores();
    // Default happy-path resolutions; individual tests override with
    // `.mockResolvedValueOnce` / `.mockRejectedValueOnce` as needed.
    vi.mocked(CheckDatabaseVersion).mockResolvedValue('2.18.0');
    vi.mocked(GetDatabaseVersion).mockResolvedValue('2.18.0');
    vi.mocked(IsReadOnly).mockResolvedValue(false);
    vi.mocked(IsProtectedCopyPath).mockResolvedValue(false);
    vi.mocked(OpenLibrary).mockResolvedValue(undefined);
});

// ── createBaseBeside ──────────────────────────────────────────────────────────

describe('createBaseBeside', () => {
    beforeEach(() => {
        databasePathStore.set('/tmp/mine.db');
        activeGroupId.set(1);
        vi.mocked(LibraryGroupHolding).mockResolvedValue(0);
    });

    test('creates the base in a new group, the library on screen staying', async () => {
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('/tmp/side.db');
        vi.mocked(CreateLibraryGroup).mockResolvedValue(/** @type {any} */ ({ id: 4, path: '/tmp/side.db', active: false }));
        expect(await createBaseBeside()).toBe(4);
        expect(get(databasePathStore)).toBe('/tmp/mine.db');
        expect(RecreateDatabase).not.toHaveBeenCalled();
        expect(get(statusBarTextStore)).toEqual(tMsg('libraryGroups.createdBeside', { name: 'side.db' }));
    });

    test('never erases an open file, held by another group or the active one: refused, saying where it is open', async () => {
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('/tmp/club.db');
        vi.mocked(LibraryGroupHolding).mockResolvedValue(3);
        expect(await createBaseBeside()).toBe(0);
        expect(get(statusBarTextStore)).toEqual(tMsg('libraryGroups.heldOtherGroup', { name: 'club.db' }));
        vi.mocked(LibraryGroupHolding).mockResolvedValue(1);
        expect(await createBaseBeside()).toBe(0);
        expect(get(statusBarTextStore)).toEqual(tMsg('libraryGroups.cannotRecreateActive', { name: 'club.db' }));
        expect(CreateLibraryGroup).not.toHaveBeenCalled();
    });

    test('a refusal before anything is erased says why: the suffixed name exists, another blunderDB holds the file', async () => {
        vi.mocked(SaveDatabaseDialog).mockRejectedValueOnce('new library file exists: "/tmp/club.db"');
        expect(await createBaseBeside()).toBe(0);
        expect(get(statusBarTextStore)).toEqual(tMsg('libraryGroups.newFileExists', { name: 'club.db' }));
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('/tmp/side.db');
        vi.mocked(CreateLibraryGroup).mockRejectedValueOnce('database "/tmp/side.db" is open in another instance; close it before creating/replacing it');
        expect(await createBaseBeside()).toBe(0);
        expect(get(statusBarTextStore)).toEqual(tMsg('libraryGroups.createHeldElsewhere', { name: 'side.db' }));
    });

    test('CTRL-N names the same refusal for a suffixed name that exists', async () => {
        databasePathStore.set('');
        vi.mocked(SaveDatabaseDialog).mockRejectedValueOnce('new library file exists: "/tmp/club.db"');
        await newDatabase();
        expect(RecreateDatabase).not.toHaveBeenCalled();
        expect(get(statusBarTextStore)).toEqual(tMsg('libraryGroups.newFileExists', { name: 'club.db' }));
    });

    test('a cancelled dialog creates nothing', async () => {
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('');
        expect(await createBaseBeside()).toBe(0);
        expect(CreateLibraryGroup).not.toHaveBeenCalled();
    });
});

// ── newDatabase ───────────────────────────────────────────────────────────────

describe('newDatabase', () => {
    test('creates the file, opens it and reloads the library', async () => {
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('/tmp/new.db');

        await newDatabase();

        expect(get(databasePathStore)).toBe('/tmp/new.db');
        expect(RecreateDatabase).toHaveBeenCalledWith('/tmp/new.db');
        expect(WindowSetTitle).toHaveBeenCalledWith('blunderDB - new.db');
        expect(loadAllPositions).toHaveBeenCalled();
        expect(get(statusBarTextStore)).not.toBe('');
        expect(get(statusBarModeStore)).toBe('NORMAL');
    });

    test('resets the analysis/comment/Anki stores before creating the file', async () => {
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('/tmp/new.db');

        await newDatabase();

        expect(get(commentTextStore)).toBe('');
        expect(get(selectedMoveStore)).toBeNull();
        expect(get(ankiDecksStore)).toEqual([]);
        expect(get(selectedAnkiDeckStore)).toBeNull();
        expect(get(ankiViewModeStore)).toBe('list');
        expect(get(ankiAnswerShownStore)).toBe(false);
    });

    test('a cancelled dialog is a no-op', async () => {
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('');

        await newDatabase();

        expect(RecreateDatabase).not.toHaveBeenCalled();
        expect(get(databasePathStore)).toBe('');
    });

    test('a write holding the library refuses the creation: nothing changes on screen, and it is said', async () => {
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('/tmp/old.db');
        databasePathStore.set('/tmp/old.db');
        commentTextStore.set('kept');
        vi.mocked(RecreateDatabase).mockRejectedValueOnce(new Error('database is busy: write'));

        await newDatabase();

        expect(get(databasePathStore)).toBe('/tmp/old.db');
        expect(get(commentTextStore)).toBe('kept');
        expect(get(statusBarTextStore)).toEqual(tMsg('libraryGroups.busyWrite'));
        expect(loadAllPositions).not.toHaveBeenCalled();
    });

    test('an open in progress refuses the creation with its own wording, not the raw job name', async () => {
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('/tmp/old.db');
        databasePathStore.set('/tmp/old.db');
        vi.mocked(RecreateDatabase).mockRejectedValueOnce(new Error('database is busy: open'));

        await newDatabase();

        expect(get(statusBarTextStore)).toEqual(tMsg('libraryGroups.busyOpen'));
    });

    test('the creation waits for a write still on its way: the write lands in the library it read', async () => {
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('/tmp/old.db');
        databasePathStore.set('/tmp/old.db');
        /** @type {string[]} */
        const order = [];
        /** @type {() => void} */
        let answer = () => {};
        const answered = new Promise((r) => (answer = () => r(undefined)));
        const write = writingOnLibrary(libraryMark(), async () => (await answered, order.push('write'), true));
        vi.mocked(RecreateDatabase).mockImplementationOnce(async () => void order.push('recreate'));
        const created = newDatabase();
        await new Promise((r) => setTimeout(r, 0));
        answer();
        await Promise.all([write, created]);
        expect(order).toEqual(['write', 'recreate']);
    });

    test('a failed creation reports the error and still resets the mode', async () => {
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('/tmp/new.db');
        databasePathStore.set('/tmp/old.db');
        vi.mocked(RecreateDatabase).mockRejectedValueOnce(new Error('disk full'));

        await newDatabase();

        expect(get(statusBarTextStore)).not.toBe('');
        expect(get(statusBarModeStore)).toBe('NORMAL');
        expect(loadAllPositions).not.toHaveBeenCalled();
        expect(get(databasePathStore)).toBe('');
    });

    test('a failed creation that lost the library forgets what the screen held of it', async () => {
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('/tmp/new.db');
        databasePathStore.set('/tmp/old.db');
        commentTextStore.set('of the old library');
        vi.mocked(RecreateDatabase).mockRejectedValueOnce(new Error('disk full'));

        await newDatabase();

        expect(get(commentTextStore)).toBe('');
    });

    test('a creation refused before any change leaves the library the backend kept on screen', async () => {
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('/tmp/new.db');
        databasePathStore.set('/tmp/old.db');
        vi.mocked(RecreateDatabase).mockRejectedValueOnce(new Error('already open in another group'));
        vi.mocked(IsOpenDatabase).mockResolvedValueOnce(true);

        await newDatabase();

        expect(IsOpenDatabase).toHaveBeenCalledWith('/tmp/old.db');
        expect(get(databasePathStore)).toBe('/tmp/old.db');
    });
});

// ── openDatabase (dialog wrapper) ────────────────────────

describe('openDatabase', () => {
    test('delegates to openDatabaseByPath with the chosen file', async () => {
        vi.mocked(OpenDatabaseDialog).mockResolvedValue('/tmp/existing.db');

        await openDatabase();

        expect(get(databasePathStore)).toBe('/tmp/existing.db');
        expect(OpenLibrary).toHaveBeenCalledWith('/tmp/existing.db');
    });

    test('a cancelled dialog never touches the database', async () => {
        vi.mocked(OpenDatabaseDialog).mockResolvedValue('');

        await openDatabase();

        expect(OpenLibrary).not.toHaveBeenCalled();
        expect(get(databasePathStore)).toBe('');
    });

    test('a dialog error reports it without throwing', async () => {
        vi.mocked(OpenDatabaseDialog).mockRejectedValue(new Error('dialog crashed'));

        await expect(openDatabase()).resolves.toBeUndefined();
        expect(get(statusBarTextStore)).not.toBe('');
    });
});

// ── openDatabaseByPath ────────────────────────────────────────────────────────

describe('a Lesson being read', () => {
    const lesson = lessonOf({ id: 1, name: 'L', steps: [{ id: 1 }, { id: 2 }] });

    test('is dropped when another database is opened', async () => {
        lessonStore.set(lesson);
        lessonStepIndexStore.set(1);

        await openDatabaseByPath('/tmp/other.db');

        expect(get(lessonStore)).toBeNull();
        expect(get(lessonStepIndexStore)).toBe(0);
    });

    test('is dropped when a database is created', async () => {
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('/tmp/new.db');
        lessonStore.set(lesson);
        lessonStepIndexStore.set(1);

        await newDatabase();

        expect(get(lessonStore)).toBeNull();
        expect(get(lessonStepIndexStore)).toBe(0);
    });
});

describe('openDatabaseByPath', () => {
    test('a failed open leaves nothing open: empty path, neutral title, counts re-read', async () => {
        databasePathStore.set('/tmp/old.db');
        vi.mocked(OpenLibrary).mockRejectedValue(new Error('corrupt'));
        vi.mocked(refreshLibraryCounts).mockClear();
        vi.mocked(WindowSetTitle).mockClear();

        await openDatabaseByPath('/tmp/bad.db');

        expect(get(databasePathStore)).toBe('');
        expect(WindowSetTitle).toHaveBeenLastCalledWith('blunderDB');
        expect(refreshLibraryCounts).toHaveBeenCalledTimes(1);
        expect(SaveLastDatabasePath).not.toHaveBeenCalled();
    });

    test('a migration cancelled by Escape says so and leaves nothing open', async () => {
        databasePathStore.set('/tmp/old.db');
        vi.mocked(OpenLibrary).mockRejectedValueOnce(new Error('context canceled'));
        vi.mocked(SaveLastDatabasePath).mockClear();

        await openDatabaseByPath('/tmp/stale.db');

        expect(get(statusBarTextStore)).toMatchObject({ i18nKey: 'libraryGroups.migrationCancelled' });
        expect(get(databasePathStore)).toBe('');
        expect(SaveLastDatabasePath).not.toHaveBeenCalled();
    });

    test('a cancelled open whose previous library was reopened keeps it on screen', async () => {
        databasePathStore.set('/tmp/old.db');
        vi.mocked(OpenLibrary).mockRejectedValueOnce(new Error('context canceled'));
        vi.mocked(IsOpenDatabase).mockResolvedValueOnce(true);

        await openDatabaseByPath('/tmp/stale.db');

        expect(get(databasePathStore)).toBe('/tmp/old.db');
        expect(get(statusBarTextStore)).toMatchObject({ i18nKey: 'libraryGroups.migrationCancelled' });
    });

    test('a previous library reopened read-only is flagged', async () => {
        databasePathStore.set('/tmp/old.db');
        databaseReadOnlyStore.set(false);
        vi.mocked(OpenLibrary).mockRejectedValueOnce(new Error('corrupt'));
        vi.mocked(IsOpenDatabase).mockResolvedValueOnce(true);
        vi.mocked(IsReadOnly).mockResolvedValueOnce(true);

        await openDatabaseByPath('/tmp/bad.db');

        expect(get(databaseReadOnlyStore)).toBe(true);
        expect(get(databasePathStore)).toBe('/tmp/old.db');
        expect(get(statusBarTextStore)).toMatchObject({ i18nKey: 'libraryGroups.reopenedReadOnly' });
    });

    test('a previous library reopened read-only keeps the reason of the failure', async () => {
        databasePathStore.set('/tmp/old.db');
        databaseReadOnlyStore.set(false);
        vi.mocked(OpenLibrary).mockRejectedValueOnce(new Error('context canceled'));
        vi.mocked(IsOpenDatabase).mockResolvedValueOnce(true);
        vi.mocked(IsReadOnly).mockResolvedValueOnce(true);

        await openDatabaseByPath('/tmp/stale.db');

        expect(get(statusBarTextStore)).toMatchObject({ i18nKey: 'libraryGroups.reopenedReadOnly', i18nParams: { reason: expect.stringMatching(/ancel/i) } });
    });

    test('a previous library reopened for writing drops the read-only flag', async () => {
        databasePathStore.set('/tmp/old.db');
        databaseReadOnlyStore.set(true);
        vi.mocked(OpenLibrary).mockRejectedValueOnce(new Error('corrupt'));
        vi.mocked(IsOpenDatabase).mockResolvedValueOnce(true);
        vi.mocked(IsReadOnly).mockResolvedValueOnce(false);

        await openDatabaseByPath('/tmp/bad.db');

        expect(get(databaseReadOnlyStore)).toBe(false);
    });

    test('a database that needs a newer blunderDB is refused with the required version', async () => {
        databasePathStore.set('/tmp/old.db');
        vi.mocked(OpenLibrary).mockRejectedValueOnce(new Error(refusal.message.replace('{schema}', '2.50.0')));

        await openDatabaseByPath('/tmp/new.db');

        expect(get(statusBarTextStore)).toMatchObject({ i18nKey: 'commands.databaseTooNew', i18nParams: { version: refusal.floor } });
    });

    test('a stale database another blunderDB holds is refused with its cause', async () => {
        databasePathStore.set('/tmp/old.db');
        vi.mocked(OpenLibrary).mockRejectedValueOnce(
            new Error('another blunderDB instance holds this database for writing and its schema is 2.57.0, this blunderDB reads 2.60.0; close the other blunderDB so this one can open and migrate it')
        );

        await openDatabaseByPath('/tmp/held.db');

        expect(get(statusBarTextStore)).toMatchObject({ i18nKey: 'commands.databaseHeldElsewhere', i18nParams: { schema: '2.57.0', reads: '2.60.0' } });
    });

    test('a failed open that lost the library forgets what the screen held of it', async () => {
        databasePathStore.set('/tmp/old.db');
        commentTextStore.set('of the old library');
        ankiDecksStore.set(/** @type {any} */ ([{ id: 1 }]));
        vi.mocked(OpenLibrary).mockRejectedValueOnce(new Error('corrupt'));

        await openDatabaseByPath('/tmp/bad.db');

        expect(get(commentTextStore)).toBe('');
        expect(get(ankiDecksStore)).toEqual([]);
    });

    test('an open refused by a write holding the library keeps the library on screen, and says so', async () => {
        databasePathStore.set('/tmp/old.db');
        vi.mocked(OpenLibrary).mockRejectedValueOnce(new Error('database is busy: write'));

        await openDatabaseByPath('/tmp/other.db');

        expect(get(databasePathStore)).toBe('/tmp/old.db');
        expect(get(statusBarTextStore)).toEqual(tMsg('libraryGroups.busyWrite'));
        expect(SaveLastDatabasePath).not.toHaveBeenCalled();
    });

    test('a failure after a successful open keeps the opened path', async () => {
        vi.mocked(CheckDatabaseVersion).mockRejectedValue(new Error('version unreadable'));
        vi.mocked(refreshLibraryCounts).mockClear();

        await openDatabaseByPath('/tmp/opened.db');

        expect(get(databasePathStore)).toBe('/tmp/opened.db');
        expect(SaveLastDatabasePath).toHaveBeenCalledWith('/tmp/opened.db');
        expect(refreshLibraryCounts).toHaveBeenCalledTimes(1);
    });

    test('the library counts are refreshed once the database is open, not before', async () => {
        /** @type {string[]} */
        const order = [];
        vi.mocked(OpenLibrary).mockImplementation(async () => void order.push('open'));
        vi.mocked(refreshLibraryCounts).mockImplementation(async () => void order.push('counts'));

        await openDatabaseByPath('/tmp/counts.db');

        expect(order).toEqual(['open', 'counts']);
        vi.mocked(refreshLibraryCounts).mockReset();
    });

    test('the session (and the Direction in it) is restored only once the database is open', async () => {
        /** @type {string[]} */
        const order = [];
        vi.mocked(OpenLibrary).mockImplementation(async () => void order.push('open'));
        vi.mocked(restoreSessionState).mockImplementation(async () => void order.push('restore'));

        await openDatabaseByPath('/tmp/ordered.db');

        expect(order).toEqual(['open', 'restore']);
        vi.mocked(restoreSessionState).mockResolvedValue(undefined);
    });

    test('opening another database closes the Direction of the previous one', async () => {
        openDirectionIdStore.set(4);
        await openDatabaseByPath('/tmp/next.db');
        expect(get(openDirectionIdStore)).toBeNull();
    });

    test('protected copy: prompts for a password instead of opening', async () => {
        vi.mocked(IsProtectedCopyPath).mockResolvedValue(true);

        await openDatabaseByPath('/tmp/protected.blunderdb');

        expect(get(protectedCopyPathStore)).toBe('/tmp/protected.blunderdb');
        expect(get(protectedCopyErrorStore)).toBe('');
        expect(get(activeModal)).toBe(MODAL.PROTECTED_COPY);
        expect(OpenLibrary).not.toHaveBeenCalled();
        // Nothing is persisted as "the" database path until it is unlocked.
        expect(get(databasePathStore)).toBe('');
    });

    test('a mismatched major version opens a warning modal', async () => {
        vi.mocked(CheckDatabaseVersion).mockResolvedValue('1.0.0');
        vi.mocked(GetDatabaseVersion).mockResolvedValue('2.18.0');

        await openDatabaseByPath('/tmp/old.db');

        expect(get(warningMessageStore)).not.toBe('');
        expect(get(activeModal)).toBe(MODAL.WARNING);
    });

    test('matching major versions do not open the warning modal', async () => {
        vi.mocked(CheckDatabaseVersion).mockResolvedValue('2.0.0');
        vi.mocked(GetDatabaseVersion).mockResolvedValue('2.18.0');

        await openDatabaseByPath('/tmp/ok.db');

        expect(get(activeModal)).toBeNull();
    });

    test('opening a library drops the previous search\'s "no match" banner', async () => {
        searchEmptyStore.set(true);
        await openDatabaseByPath('/tmp/normal.db');
        expect(get(searchEmptyStore)).toBe(false);
    });

    test('the "opened" confirmation leaves the status bar, unless another message replaced it', async () => {
        vi.useFakeTimers();
        try {
            await openDatabaseByPath('/tmp/normal.db');
            expect(get(statusBarTextStore)).not.toBe('');
            vi.advanceTimersByTime(5000);
            expect(get(statusBarTextStore)).toBe('');

            await openDatabaseByPath('/tmp/normal.db');
            statusBarTextStore.set('autre message');
            vi.advanceTimersByTime(5000);
            expect(get(statusBarTextStore)).toBe('autre message');
        } finally {
            vi.useRealTimers();
        }
    });

    test('read-only fallback: title and status reflect it, session is still restored', async () => {
        vi.mocked(IsReadOnly).mockResolvedValue(true);

        await openDatabaseByPath('/tmp/locked.db');

        expect(WindowSetTitle).toHaveBeenCalledWith(expect.stringContaining('locked.db'));
        expect(restoreSessionState).toHaveBeenCalled();
    });

    test('IsReadOnly failing is treated as read-write (fails open)', async () => {
        vi.mocked(IsReadOnly).mockRejectedValue(new Error('bridge error'));

        await openDatabaseByPath('/tmp/x.db');

        expect(WindowSetTitle).toHaveBeenCalledWith('blunderDB - x.db');
    });

    test('happy path resets stores, persists the path and restores the session', async () => {
        await openDatabaseByPath('/tmp/normal.db');

        expect(get(databasePathStore)).toBe('/tmp/normal.db');
        expect(SaveLastDatabasePath).toHaveBeenCalledWith('/tmp/normal.db');
        expect(OpenLibrary).toHaveBeenCalledWith('/tmp/normal.db');
        expect(restoreSessionState).toHaveBeenCalled();
        expect(get(statusBarModeStore)).toBe('NORMAL');
    });

    test('OpenLibrary failing reports the error and resets the mode without restoring a session', async () => {
        vi.mocked(OpenLibrary).mockRejectedValue(new Error('corrupt file'));

        await openDatabaseByPath('/tmp/broken.db');

        expect(get(statusBarTextStore)).not.toBe('');
        expect(get(statusBarModeStore)).toBe('NORMAL');
        expect(restoreSessionState).not.toHaveBeenCalled();
    });
});

// ── exitApp / closeWarningModal ──────────────────────────────────────────────

describe('exitApp', () => {
    test('saves the session then quits', async () => {
        await exitApp();
        expect(saveSessionState).toHaveBeenCalled();
        expect(Quit).toHaveBeenCalled();
    });
});

describe('closeWarningModal', () => {
    test('clears the active modal', () => {
        activeModal.set(MODAL.WARNING);
        closeWarningModal();
        expect(get(activeModal)).toBeNull();
    });
});

// ── Protected-copy unlock flow ────────────────────────────────────────────────

describe('unlockProtectedCopy', () => {
    beforeEach(() => {
        protectedCopyPathStore.set('/tmp/container.blunderdb');
    });

    test('a correct password opens the recovered database and clears the prompt', async () => {
        vi.mocked(OpenProtectedCopyPath).mockResolvedValue('/tmp/recovered.db');

        await unlockProtectedCopy('right-pass');

        expect(OpenProtectedCopyPath).toHaveBeenCalledWith('/tmp/container.blunderdb', 'right-pass');
        expect(get(protectedCopyPathStore)).toBe('');
        expect(get(activeModal)).toBeNull();
        expect(get(databasePathStore)).toBe('/tmp/recovered.db');
        expect(DeleteProtectedCopyPath).not.toHaveBeenCalled();
    });

    test('removeContainer=true deletes the container after a successful unlock', async () => {
        vi.mocked(OpenProtectedCopyPath).mockResolvedValue('/tmp/recovered.db');

        await unlockProtectedCopy('right-pass', true);

        expect(DeleteProtectedCopyPath).toHaveBeenCalledWith('/tmp/container.blunderdb');
    });

    test('the container survives even if deleting it fails', async () => {
        vi.mocked(OpenProtectedCopyPath).mockResolvedValue('/tmp/recovered.db');
        vi.mocked(DeleteProtectedCopyPath).mockRejectedValue(new Error('permission denied'));

        await expect(unlockProtectedCopy('right-pass', true)).resolves.toBeUndefined();
        expect(get(databasePathStore)).toBe('/tmp/recovered.db');
    });

    test('a wrong password keeps the prompt open with an error, never touching the container', async () => {
        vi.mocked(OpenProtectedCopyPath).mockRejectedValue(new Error('wrong passphrase'));

        await unlockProtectedCopy('bad-pass');

        expect(get(protectedCopyPathStore)).toBe('/tmp/container.blunderdb');
        expect(get(protectedCopyErrorStore)).not.toBe('');
        expect(DeleteProtectedCopyPath).not.toHaveBeenCalled();
        expect(get(databasePathStore)).toBe('');
    });

    test('no path pending is a no-op', async () => {
        protectedCopyPathStore.set('');
        await unlockProtectedCopy('whatever');
        expect(OpenProtectedCopyPath).not.toHaveBeenCalled();
    });
});

describe('cancelProtectedCopy', () => {
    test('closes the prompt and clears the pending path/error', () => {
        protectedCopyPathStore.set('/tmp/container.blunderdb');
        protectedCopyErrorStore.set('wrong password');
        activeModal.set(MODAL.PROTECTED_COPY);

        cancelProtectedCopy();

        expect(get(protectedCopyPathStore)).toBe('');
        expect(get(protectedCopyErrorStore)).toBe('');
        expect(get(activeModal)).toBeNull();
        expect(get(statusBarTextStore)).not.toBe('');
    });
});

describe('setStatusBarMessage', () => {
    test('writes straight through to statusBarTextStore', () => {
        setStatusBarMessage('hello');
        expect(get(statusBarTextStore)).toBe('hello');
    });
});

// A draft row id belongs to one library: left open across a change of file,
// its gestures would land on the draft of the same id in the next one.
describe('changing library lets go of the open transcription draft', () => {
    function openDraft() {
        transcriptionStore.set({ id: 1, annotated: { document: { header: {}, actions: [] } } });
    }

    test('opening another database', async () => {
        openDraft();
        await openDatabaseByPath('/tmp/other.db');
        expect(get(transcriptionStore)).toBeNull();
    });

    test('creating a new database', async () => {
        openDraft();
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('/tmp/new.db');
        await newDatabase();
        expect(get(transcriptionStore)).toBeNull();
    });
});

// ── a copy between split panes to take back ──────────────────────────────────

describe('a copy into a group that opens or creates another library', () => {
    test('opening another library in place forgets the copy into that group, not into another', async () => {
        activeGroupId.set(2);
        transferHistoryStore.set([{ dst: 2, receipt: 5, name: 'club' }]);
        await openDatabaseByPath('/tmp/other.db');
        expect(get(transferHistoryStore)).toEqual([]);

        transferHistoryStore.set([{ dst: 1, receipt: 6, name: 'mine' }]);
        await openDatabaseByPath('/tmp/third.db');
        expect(get(transferHistoryStore)).toEqual([{ dst: 1, receipt: 6, name: 'mine' }]);
    });

    test('creating a library in place forgets the copy into that group', async () => {
        activeGroupId.set(2);
        transferHistoryStore.set([{ dst: 2, receipt: 7, name: 'club' }]);
        vi.mocked(SaveDatabaseDialog).mockResolvedValue('/tmp/fresh.db');
        vi.mocked(RecreateDatabase).mockResolvedValue(undefined);
        await newDatabase();
        expect(get(transferHistoryStore)).toEqual([]);
    });
});
