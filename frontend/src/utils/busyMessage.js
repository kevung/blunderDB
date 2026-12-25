// Go refuses a job that writes the library while another one does with
// "database is busy: <job>" (database.BusyError); the code names the job
// holding it, said here in the reader's language.
import { translate } from '../i18n';

const BUSY = /database is busy: (\w+)/;

/**
 * The refusal as the reader is told it, or null when message is not one.
 * @param {unknown} message
 * @returns {string | null}
 */
export function busyMessage(message) {
    const m = BUSY.exec(String(message ?? ''));
    if (!m) return null;
    return translate('jobs.busy', { job: translate(`jobs.${m[1]}`) });
}

// SQLite's own code for a page of the -shm file that is no longer there: it was truncated or
// written over by a program that is not SQLite (a copy, a sync, a restore over an open library).
const DISTURBED = /disk I\/O error.*\b8714\b/;

// Another program held the library's write lock for longer than SQLite waits.
const LOCKED = /SQLITE_BUSY|SQLITE_LOCKED|database (?:table )?is locked/;

/**
 * Why a job, or one of its positions, failed: in the reader's language when the cause is known,
 * as the backend says it otherwise.
 * @param {unknown} message
 * @returns {string}
 */
export function failureText(message) {
    if (DISTURBED.test(String(message ?? ''))) return translate('jobs.disturbed');
    if (LOCKED.test(String(message ?? ''))) return translate('jobs.locked');
    return busyMessage(message) ?? String(message ?? '');
}
