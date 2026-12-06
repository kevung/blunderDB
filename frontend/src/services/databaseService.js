import { writable, get } from 'svelte/store';
import { SaveDatabaseDialog, OpenDatabaseDialog, LibraryGroupHolding, OpenLibrary } from '../../wailsjs/go/gui/App.js';
import { withMigrationProgress } from './migrationProgress.js';
import {
    IsOpenDatabase,
    RecreateDatabase,
    CheckDatabaseVersion,
    GetDatabaseVersion,
    IsReadOnly,
    IsProtectedCopyPath,
    OpenProtectedCopyPath,
    DeleteProtectedCopyPath
} from '../../wailsjs/go/database/Database.js';
import { WindowSetTitle, Quit } from '../../wailsjs/runtime/runtime.js';
import { SaveLastDatabasePath } from '../../wailsjs/go/main/Config.js';

import { databasePathStore, databaseReadOnlyStore, libraryChanged, libraryTitle } from '../stores/databaseStore.js';
import { refreshLibraryCounts } from '../stores/libraryCountsStore.js';
import { analysisStore, emptyAnalysis, selectedMoveStore } from '../stores/analysisStore.js';
import { statusBarTextStore, statusBarModeStore, commentTextStore, openModal, closeModal, MODAL, matchPanelRefreshTriggerStore } from '../stores/uiStore.js';
import { searchEmptyStore } from '../stores/searchParamsStore.js';
import { ankiDecksStore, selectedAnkiDeckStore, ankiReviewCardStore, ankiDeckStatsStore, ankiViewModeStore, hideAnkiAnswer } from '../stores/ankiStore.js';
import { clearTranscription, bumpTranscriptionLibrary } from '../stores/transcriptionStore.js';
import { forgetDuel } from './duelService.js';
import { resetLessonStores } from '../stores/lessonStore.js';
import { logger } from '../utils/logger.js';
import { forgetPaneCopyInto } from '../stores/transferBasketStore.js';
import { activeGroupId, groupSwitchingStore, holdingSwitch, libraryReplaced } from '../stores/groupActivityStore.js';
// NOTE: these UI messages are translated at emission time via the non-reactive
// `translate` helper; already-displayed messages do not retranslate on language change.
import { translate, tMsg } from '../i18n';
import { heldElsewhereMessage, tooNewMessage } from './readerFloor.js';

export const warningMessageStore = writable('');

function setStatusBarMessage(/** @type {string | import('../i18n').StatusMessage} */ message) {
    statusBarTextStore.set(message);
}

// A confirmation, not a state: left up, it would still read "opened" an hour later and
// hide every later message. It leaves only if nothing else has replaced it.
const OPEN_NOTICE_MS = 4000;
/** @type {ReturnType<typeof setTimeout> | undefined} */
let openNoticeTimer;
function setTransientStatusBarMessage(/** @type {string | import('../i18n').StatusMessage} */ message) {
    setStatusBarMessage(message);
    clearTimeout(openNoticeTimer);
    openNoticeTimer = setTimeout(() => {
        if (get(statusBarTextStore) === message) setStatusBarMessage('');
    }, OPEN_NOTICE_MS);
}

function getFilenameFromPath(/** @type {string} */ filePath) {
    return filePath.split('/').pop();
}

function resetAnkiStores() {
    ankiDecksStore.set([]);
    selectedAnkiDeckStore.set(null);
    ankiReviewCardStore.set(null);
    ankiDeckStatsStore.set(null);
    ankiViewModeStore.set('list');
    // Opening another database ends whatever review was in progress, so the
    // next card starts from a hidden answer (ADR-0025 rule 5).
    hideAnkiAnswer();
}

// A draft row id names a row of ONE library: kept across a change of file, the
// panel would send its gestures to the draft of the same id in the next one.
function resetTranscriptionStores() {
    bumpTranscriptionLibrary();
    clearTranscription();
    // The same goes for a Lesson being read: its step ids belong to one file.
    resetLessonStores();
    // And for a Duel: the backend has put it in suspense with the library it belongs to.
    forgetDuel();
}

function resetAnalysisAndCommentStores() {
    analysisStore.set(emptyAnalysis());
    commentTextStore.set('');
    selectedMoveStore.set(null);
    // A "no match" banner describes the previous library's search.
    searchEmptyStore.set(false);
}

// What the screen holds of the library left: the analysis, the comment, Anki, the transcription,
// the Lesson, the Duel and the Direction. Forgotten once the backend no longer carries it.
async function forgetLibraryLeft() {
    resetAnalysisAndCommentStores();
    resetAnkiStores();
    resetTranscriptionStores();
    (await import('../stores/directionStore.js')).forgetDirection();
}

// The backend closes the open database before trying another and leaves none open when the
// attempt fails: nothing is open then, so the path, the title and the counter say so.
function showNoDatabaseOpen() {
    databasePathStore.set('');
    databaseReadOnlyStore.set(false);
    WindowSetTitle('blunderDB');
    refreshLibraryCounts();
}

/** The session save dropped before an open that left the library as it was still describes the screen. */
async function resumeSessionSave() {
    try {
        const { saveSessionState } = await import('./sessionService.js');
        await saveSessionState();
    } catch (error) {
        logger.error('Error saving the session after a failed open:', error);
    }
}

/**
 * After a failed Setup or Open: no library on screen only if the backend no longer carries the
 * one it had. A refusal before any change (the file open in another group, a path refused) keeps
 * it, and so does the screen.
 * @param {string} previous the path on screen before the attempt
 * @returns {Promise<boolean>} whether the library on screen is still carried by the backend
 */
async function showWhatFailedLeft(previous) {
    if (previous && (await IsOpenDatabase(previous).catch(() => false))) {
        // Reopened after the failure: its write lock may have changed hands meanwhile, either way.
        const readOnly = await IsReadOnly().catch(() => false);
        if (readOnly !== get(databaseReadOnlyStore)) {
            databaseReadOnlyStore.set(readOnly);
            WindowSetTitle(libraryTitle(previous, readOnly, translate('commands.readOnlySuffix')));
            if (readOnly) {
                // Keep the reason of the failure, the status bar holds a single message.
                const reason = get(statusBarTextStore);
                const said = typeof reason === 'string' ? reason : reason ? translate(reason.i18nKey, reason.i18nParams ?? undefined) : '';
                setStatusBarMessage(tMsg('libraryGroups.reopenedReadOnly', { reason: said, name: getFilenameFromPath(previous) }));
            }
        }
        return true;
    }
    // The backend let the library go: reads begun before belong to it, and so does the screen.
    libraryReplaced();
    await forgetLibraryLeft();
    showNoDatabaseOpen();
    return false;
}

/**
 * The library group holding filePath, 0 when none (or when the backend cannot say).
 * @param {string} filePath
 */
async function groupHolding(filePath) {
    try {
        return (await LibraryGroupHolding(filePath)) || 0;
    } catch {
        return 0;
    }
}

/** @param {string} filePath */
async function heldByAnotherGroup(filePath) {
    const holder = await groupHolding(filePath);
    if (!holder) return false;
    const { activeGroupId } = await import('../stores/libraryGroupStore.js');
    return holder !== get(activeGroupId);
}

// The jobs that refuse a switch, each with where it is stopped: a rollout and the tournament
// display follow the screen (App.libraryBusy); an import on the bound handle (one file at a
// time, a library merged) is short. The import, the watched folder and the batch analysis run
// in the background, attached to their library: they never refuse a switch.
/** @type {Record<string, string>} */
const BUSY_JOB_KEYS = {
    rollout: 'libraryGroups.busyRollout',
    import: 'libraryGroups.busyImport',
    'tournament-display': 'libraryGroups.busyDisplay',
    write: 'libraryGroups.busyWrite',
    open: 'libraryGroups.busyOpen'
};

/**
 * Whether the backend refused to change library because a job or a write holds it: then
 * nothing changed, the library on screen is still the one the backend carries.
 * @param {unknown} error
 */
function isBusyError(error) {
    return /database is busy/.test(String(error));
}

/** Whether error is an open or a migration the user cancelled (Escape). */
function isCancelled(/** @type {unknown} */ error) {
    return /context canceled/.test(String(error));
}

/**
 * What the status bar says when a library group cannot open or take over: a job writing the
 * active library holds it (named, with where to stop it), or the open or the switch failed.
 * @param {unknown} error
 * @param {{ switching?: string }} [context] the name of the library a switch was to show
 */
export function libraryGroupError(error, context = {}) {
    // A refusal the group store worded itself (a Duel, a training session).
    if (error instanceof Error && error.name === 'LibraryGroupRefused') return /** @type {any} */ (error).status;
    const busy = /database is busy(?::\s*([\w-]+))?/.exec(String(error));
    if (busy) {
        const job = busy[1] ?? '';
        return BUSY_JOB_KEYS[job] ? tMsg(BUSY_JOB_KEYS[job]) : tMsg('libraryGroups.busy', { job: job || '?' });
    }
    if (isCancelled(error)) return tMsg('libraryGroups.migrationCancelled');
    const refused = tooNewMessage(error) ?? heldElsewhereMessage(error);
    if (refused) return refused;
    if (context.switching !== undefined) return tMsg('libraryGroups.switchFailed', { name: context.switching });
    return tMsg('commands.errorOpeningDb');
}

/**
 * Why a new library was refused before anything was erased, as a status-bar message; null for
 * any other failure. The name the dialog gave, completed by its .db suffix, may name an existing
 * file the dialog never asked to replace; another blunderDB may hold the file chosen.
 * @param {unknown} error
 */
export function creationRefusal(error) {
    const text = String(error);
    const exists = /new library file exists: "(.+)"/.exec(text);
    if (exists) return tMsg('libraryGroups.newFileExists', { name: getFilenameFromPath(exists[1]) });
    const elsewhere = /database "(.+)" is open in another instance/.exec(text);
    if (elsewhere) return tMsg('libraryGroups.createHeldElsewhere', { name: getFilenameFromPath(elsewhere[1]) });
    return null;
}

function getMajorVersion(/** @type {string} */ version) {
    return version.split('.')[0];
}

export async function newDatabase() {
    logger.log('newDatabase');
    const previous = get(databasePathStore);
    let setupFailed = false;
    try {
        const filePath = await SaveDatabaseDialog();
        if (filePath && (await heldByAnotherGroup(filePath))) {
            // Creating would erase a library a group holds open.
            setStatusBarMessage(tMsg('libraryGroups.alreadyOpen', { name: getFilenameFromPath(filePath) }));
        } else if (filePath) {
            // A session save still waiting describes the screen of the library left.
            (await import('../stores/directionStore.js')).dropPendingSessionSave();
            let created;
            try {
                // The handle changes library, perhaps under the same path: like an open, under the
                // switch lock, so that a write still on its way lands in the library it read. The
                // backend erases the file only once no write holds it.
                created = await holdingSwitch(async () => (await RecreateDatabase(filePath), libraryReplaced(), true));
            } catch (error) {
                if (isBusyError(error)) {
                    setStatusBarMessage(libraryGroupError(error));
                    return;
                }
                setupFailed = true;
                throw error;
            }
            if (!created) {
                setStatusBarMessage(tMsg('libraryGroups.switching'));
                return;
            }
            await forgetLibraryLeft();
            databasePathStore.set(filePath);
            databaseReadOnlyStore.set(false);
            forgetPaneCopyInto(get(activeGroupId));
            libraryChanged();
            logger.log('databasePathStore:', filePath);
            refreshLibraryCounts();
            setStatusBarMessage(tMsg('commands.dbCreated'));
            WindowSetTitle(libraryTitle(filePath, false, translate('commands.readOnlySuffix')));
            logger.log(`New database created at ${filePath}`);

            // The Matches panel may already be visible (default tab): bump its
            // refresh trigger so it reloads against the new DB.
            matchPanelRefreshTriggerStore.update((n) => n + 1);

            const { loadAllPositions } = await import('./positionService.js');
            await loadAllPositions();
        } else {
            logger.log('No file selected');
        }
    } catch (error) {
        logger.error('Error opening file dialog:', error);
        setStatusBarMessage(creationRefusal(error) ?? tMsg('commands.errorCreatingDb'));
        if (setupFailed) await showWhatFailedLeft(previous);
    } finally {
        statusBarModeStore.set('NORMAL');
    }
}

export async function openDatabase() {
    logger.log('openDatabase');
    try {
        const filePath = await OpenDatabaseDialog();
        if (!filePath) {
            logger.log('No Database selected');
            return;
        }

        await openDatabaseByPath(filePath);
    } catch (error) {
        logger.error('Error opening file dialog:', error);
        setStatusBarMessage(tMsg('commands.errorOpeningDb'));
    }
}

// Open a library in a group of its own: the library active until then stays open in its group.
export async function openDatabaseInNewGroup() {
    try {
        const filePath = await OpenDatabaseDialog();
        if (!filePath) return;
        const { openInNewGroup } = await import('../stores/libraryGroupStore.js');
        await openDatabaseByPath(filePath, { inNewGroup: openInNewGroup });
    } catch (error) {
        logger.error('Error opening a library in a new group:', error);
        setStatusBarMessage(tMsg('commands.errorOpeningDb'));
    }
}

/**
 * Create a blank library beside the one on screen, in a group of its own, the active library
 * staying on screen (the « Autres bases » panel: an exchange fills it next). A file a group holds
 * is never erased: the creation is refused, and says where the file is open. With no library open, this is the ordinary new library (CTRL-N).
 * @returns {Promise<number>} the new group's id, 0 when nothing was created
 */
export async function createBaseBeside() {
    if (!get(databasePathStore)) {
        await newDatabase();
        return 0;
    }
    try {
        const filePath = await SaveDatabaseDialog();
        if (!filePath) return 0;
        const { createInNewGroup, activeGroupId } = await import('../stores/libraryGroupStore.js');
        // An open file is never erased.
        const holder = await groupHolding(filePath);
        if (holder) {
            const name = getFilenameFromPath(filePath);
            setStatusBarMessage(holder === get(activeGroupId) ? tMsg('libraryGroups.cannotRecreateActive', { name }) : tMsg('libraryGroups.heldOtherGroup', { name }));
            return 0;
        }
        const id = await createInNewGroup(filePath);
        setStatusBarMessage(tMsg('libraryGroups.createdBeside', { name: getFilenameFromPath(filePath) }));
        return id;
    } catch (error) {
        logger.error('Error creating a library in a new group:', error);
        setStatusBarMessage(creationRefusal(error) ?? libraryGroupError(error));
        return 0;
    }
}

// A protected copy is not a database yet. The recipient is asked for its password once,
// here; the result is an ordinary file they work with from then on — nothing about the
// opening is recorded anywhere. These stores drive the prompt in App.svelte.
export const protectedCopyPathStore = writable('');
export const protectedCopyErrorStore = writable('');
/** True while the password asked for opens a protected copy for a merge, which leaves no ordinary file beside it. */
export const protectedCopyForMergeStore = writable(false);

/**
 * Open filePath in the active library group, replacing its library. A file another group holds
 * is not opened twice: that group is brought forward instead.
 * @param {string} filePath
 * @param {{ inNewGroup?: (path: string) => Promise<unknown> }} [options] inNewGroup opens the file
 *        in a group of its own (libraryGroupStore), the active library waiting open in its group
 */
export async function openDatabaseByPath(filePath, { inNewGroup } = {}) {
    // Side by side, and the group store only when a group holds the file: the panels may load
    // against the library as soon as the opening is under way, so the resets below must not
    // wait one more round trip.
    const [holder, isProtected] = await Promise.all([groupHolding(filePath), IsProtectedCopyPath(filePath).catch(() => false)]);
    if (holder) {
        const groups = await import('../stores/libraryGroupStore.js');
        if (inNewGroup || holder !== get(groups.activeGroupId)) {
            // A refused switch has already said why (a Duel, a training session, a job): keep it.
            if (await groups.activateGroup(holder)) {
                setStatusBarMessage(tMsg('libraryGroups.alreadyOpen', { name: getFilenameFromPath(filePath) }));
            }
            return;
        }
    }
    if (isProtected) {
        protectedCopyErrorStore.set('');
        protectedCopyPathStore.set(filePath);
        openModal(MODAL.PROTECTED_COPY);
        return;
    }

    if (!inNewGroup && get(groupSwitchingStore)) {
        setStatusBarMessage(tMsg('libraryGroups.switching'));
        return;
    }
    if (inNewGroup) {
        // Before any reset: a refused open leaves the active library and its screen as they were.
        try {
            await inNewGroup(filePath);
        } catch (error) {
            logger.error('Error opening a library in a new group:', error);
            setStatusBarMessage(libraryGroupError(error));
            return;
        }
    }

    // Reset the mode synchronously before any await: a finally block would run
    // after restoreSessionState's microtasks and overwrite the EVAL/EDIT mode
    // it re-enters.
    statusBarModeStore.set('NORMAL');
    const previous = get(databasePathStore);
    let openFailed = false;
    try {
        // A session save still waiting describes the screen of the library left.
        (await import('../stores/directionStore.js')).dropPendingSessionSave();
        let opened = true;
        try {
            // In place, the group's handle changes library: a switch would photograph the wrong
            // one, and a write still on its way would land in the library coming. The screen
            // forgets the library left once the backend carries the one coming, never before: a
            // refused open leaves it on the library it kept.
            if (!inNewGroup) opened = (await holdingSwitch(async () => (await withMigrationProgress(() => OpenLibrary(filePath)), libraryReplaced(), await forgetLibraryLeft(), true))) === true;
            else await forgetLibraryLeft();
        } catch (error) {
            // Refused (a job or a write holds the library): the backend kept it, so does the screen.
            if (isBusyError(error)) {
                setStatusBarMessage(libraryGroupError(error));
                return;
            }
            // Escape stopped the migration: say so, and show what the open left behind.
            if (isCancelled(error)) {
                setStatusBarMessage(libraryGroupError(error));
                statusBarModeStore.set('NORMAL');
                if (await showWhatFailedLeft(previous)) await resumeSessionSave();
                return;
            }
            openFailed = true;
            throw error;
        }
        if (!opened) {
            setStatusBarMessage(tMsg('libraryGroups.switching'));
            return;
        }
        // The group's library is another one now: its ids name other rows.
        if (!inNewGroup) forgetPaneCopyInto(get(activeGroupId));
        await SaveLastDatabasePath(filePath);
        databasePathStore.set(filePath);
        // A new group was announced by openInNewGroup; an open in place is announced here.
        if (!inNewGroup) libraryChanged();
        logger.log('databasePathStore:', filePath);
        refreshLibraryCounts();

        const dbVersion = await CheckDatabaseVersion();
        const modelVersion = await GetDatabaseVersion();
        logger.log(`Database version: ${dbVersion}`);
        logger.log(`Model version: ${modelVersion}`);
        setStatusBarMessage(tMsg('commands.dbVersion', { version: dbVersion }));

        if (getMajorVersion(dbVersion) !== getMajorVersion(modelVersion)) {
            warningMessageStore.set(translate('commands.dbVersionMismatch', { dbVersion, modelVersion }));
            openModal(MODAL.WARNING);
        }

        // Another instance holds the write lock, so the database opened
        // read-only: say so non-blockingly (title suffix + status message).
        const readOnly = await IsReadOnly().catch(() => false);
        databaseReadOnlyStore.set(readOnly);
        WindowSetTitle(libraryTitle(filePath, readOnly, translate('commands.readOnlySuffix')));
        if (readOnly) {
            setStatusBarMessage(tMsg('commands.dbReadOnly'));
        } else {
            setTransientStatusBarMessage(tMsg('commands.dbOpened'));
        }

        // Bump the Matches panel's refresh trigger (it may have mounted before
        // the DB opened), before the slower restoreSessionState, so the match
        // list loads in parallel.
        matchPanelRefreshTriggerStore.update((n) => n + 1);

        const { restoreSessionState } = await import('./sessionService.js');
        await restoreSessionState();
    } catch (error) {
        logger.error('Error opening database:', error);
        setStatusBarMessage(tooNewMessage(error) ?? heldElsewhereMessage(error) ?? tMsg('commands.errorOpeningDb'));
        statusBarModeStore.set('NORMAL');
        // A failure after a successful open leaves the database open, and its path displayed.
        if (openFailed && (await showWhatFailedLeft(previous))) await resumeSessionSave();
    }
}

export async function exitApp() {
    const { saveSessionState } = await import('./sessionService.js');
    await saveSessionState();
    Quit();
}

export function closeWarningModal() {
    closeModal();
}

export { setStatusBarMessage };

// unlockProtectedCopy turns the protected copy into an ordinary database and
// opens it; a wrong password errors on the prompt so the recipient can retry.
// Errors cross the bridge as strings and are matched on this project's own
// constants (issuance.ErrWrongPassphrase, ErrPassphraseRequired); anything
// else is shown as-is.
function protectedCopyMessage(/** @type {unknown} */ error) {
    const text = String(error);
    if (text.includes('wrong passphrase')) return translate('issuance.wrongPassword');
    if (text.includes('protected by a passphrase')) return translate('issuance.passwordRequiredToOpen');
    return text;
}

/** @type {((password: string) => Promise<void>) | null} What a password asked for a merge goes on to. */
let afterPassword = null;

/**
 * Asks for the password of a protected copy and hands it to then (the merge of a file), which
 * decrypts the copy where it works: nothing is written beside the container. then throws on a
 * wrong password, which asks again.
 * @param {string} path
 * @param {(password: string) => Promise<void>} then
 */
export function askProtectedCopyPassword(path, then) {
    afterPassword = then;
    protectedCopyForMergeStore.set(true);
    protectedCopyErrorStore.set('');
    protectedCopyPathStore.set(path);
    openModal(MODAL.PROTECTED_COPY);
}

/** @param {unknown} error */
export function isProtectedCopyPasswordError(error) {
    const text = String(error);
    return text.includes('wrong passphrase') || text.includes('protected by a passphrase');
}

export async function unlockProtectedCopy(/** @type {string} */ password, removeContainer = false) {
    const source = get(protectedCopyPathStore);
    if (!source) return;
    const then = afterPassword;
    if (then) {
        afterPassword = null;
        protectedCopyForMergeStore.set(false);
        closeModal();
        protectedCopyPathStore.set('');
        protectedCopyErrorStore.set('');
        try {
            await then(password);
        } catch (error) {
            if (!isProtectedCopyPasswordError(error)) throw error;
            afterPassword = then;
            protectedCopyForMergeStore.set(true);
            protectedCopyErrorStore.set(protectedCopyMessage(error));
            protectedCopyPathStore.set(source);
            openModal(MODAL.PROTECTED_COPY);
        }
        return;
    }
    try {
        const opened = await OpenProtectedCopyPath(source, password);
        // Only once the database is out: a failure here must never cost the container, which
        // may be the only copy the recipient has.
        if (removeContainer) {
            await DeleteProtectedCopyPath(source).catch((error) => logger.error('Error removing the protected file:', error));
        }
        closeModal();
        protectedCopyPathStore.set('');
        protectedCopyErrorStore.set('');
        await openDatabaseByPath(opened);
        // openDatabaseByPath reports the ordinary "database opened" message; say explicitly
        // that the password was accepted, since that is what the user was just asked for.
        setStatusBarMessage(tMsg('issuance.protectedOpened', { name: getFilenameFromPath(opened) }));
    } catch (error) {
        logger.error('Error opening protected copy:', error);
        protectedCopyErrorStore.set(protectedCopyMessage(error));
    }
}

export function cancelProtectedCopy() {
    afterPassword = null;
    protectedCopyForMergeStore.set(false);
    closeModal();
    protectedCopyPathStore.set('');
    protectedCopyErrorStore.set('');
    setStatusBarMessage(tMsg('commands.errorOpeningDb'));
}
