import { get } from 'svelte/store';
import { commentTextStore, currentPositionIndexStore, statusBarModeStore, statusBarTextStore, openModal, MODAL } from './stores/uiStore';
import { positionsStore, positionStore } from './stores/positionStore';
import { databaseLoadedStore } from './stores/databaseStore';
import { commandHistoryStore } from './stores/commandHistoryStore';
import { searchHistoryStore, MAX_SEARCH_HISTORY } from './stores/searchHistoryStore';
import { excludePositionHistoryJSON } from './stores/searchExcludePositionStore';
import { SaveComment, ClearCommandHistory } from '../wailsjs/go/database/Database.js';
import { SaveSearchHistory } from '../wailsjs/go/database/Database.js';
import { logger } from './utils/logger.js';
// NOTE: status messages are emitted as tMsg() descriptors so the status bar can
// re-translate them live when the language changes.
import { tMsg } from './i18n';
import { withDisplayedPositionIDs, searchQueryBoard, showReferencePanel, toggleReferencePanel } from './services/positionService.js';
import { openContactSheet } from './services/contactSheet.js';
import { offerBrowsed } from './services/analysisLauncher.js';
import { jobsPanelOpenStore } from './stores/jobsStore.js';
import { runRolloutCommand } from './services/rolloutService.js';
import { openEvalView } from './services/mapService.js';
import { EVAL_VIEW } from './stores/mapStore.js';
import { listLessons, openLesson, openLessonEditor } from './services/lessonService.js';
import { startStudyBacklog } from './services/studyQueueService.js';
// The search-token grammar lives in searchFilterService.js (shared with the "retour" replay);
// re-exported so existing importers keep their path.
import { parseSearchTokens, stripQuotedTokens } from './services/searchFilterService.js';
import { writingOnScreen } from './stores/groupActivityStore.js';
export { stripQuotedTokens };

// The App wires one handler per command family; any of them may be absent.
/** @typedef {Record<string, ((...args: any[]) => any) | undefined>} CommandCallbacks */
/** @type {CommandCallbacks} */
let callbacks = {};

/** @param {CommandCallbacks} cbs */
export function initCommandProcessor(cbs) {
    callbacks = cbs;
}

/** @param {string} command */
export function processCommand(command) {
    const positions = get(positionsStore);
    const databaseLoaded = get(databaseLoadedStore);

    const percent = command.match(/^(\d+(?:[.,]\d+)?)\s*%$/);
    const match = command.match(/^(\d+)$/);
    if (percent) {
        // `:N%` — N percent of the way through the list (0% first, 100% last).
        // Same refusals as PageUp / PageDown (positionNavigation.pagePosition).
        if (get(statusBarModeStore) === 'EDIT') {
            statusBarTextStore.set(tMsg('status.cannotBrowseEdit'));
            return;
        }
        if (!databaseLoaded) {
            statusBarTextStore.set(tMsg('commands.noDatabaseOpened'));
            return;
        }
        if (positions.length === 0) return;
        const ratio = Math.min(100, parseFloat(percent[1].replace(',', '.'))) / 100;
        const index = Math.round(ratio * (positions.length - 1));
        currentPositionIndexStore.set(index);
        statusBarTextStore.set(tMsg('commands.goToPosition', { n: index + 1 }));
    } else if (match) {
        const positionNumber = parseInt(match[1], 10);
        let index;
        if (positionNumber < 1) {
            index = 0;
        } else if (positionNumber > positions.length) {
            index = positions.length - 1;
        } else {
            index = positionNumber - 1;
        }
        currentPositionIndexStore.set(index);
        statusBarTextStore.set(tMsg('commands.goToPosition', { n: index + 1 }));
    } else if (command.startsWith('#')) {
        // A tag is the `#word` itself: each word keeps (or gains) its `#`, which is
        // what the tag search and the stored comment both read.
        const tags = command
            .split(/\s+/)
            .filter(Boolean)
            .map((/** @type {string} */ w) => '#' + w.replace(/^#+/, ''))
            .map(trimTagPunctuation)
            .filter((/** @type {string} */ t) => t.length > 1);
        if (tags.length === 0) return;
        // ';' separates tags in the search grammar: a tag holding one could be
        // written but never found again.
        if (tags.some((/** @type {string} */ t) => t.includes(';'))) {
            statusBarTextStore.set(tMsg('commands.tagInvalid'));
            return;
        }
        const added = insertTags(tags);
        statusBarTextStore.set(added.length > 0 ? tMsg('commands.tagsAdded', { tags: added.join(' ') }) : tMsg('commands.tagsAlreadyPresent', { tags: tags.join(' ') }));
    } else if (command === 'new' || command === 'ne' || command === 'n') {
        callbacks.onNewDatabase?.();
    } else if (command === 'open' || command === 'op' || command === 'o') {
        callbacks.onOpenDatabase?.();
    } else if (command === 'open_group' || command === 'og') {
        // Another library beside this one, in its own group of tabs (ADR-0101).
        import('./services/databaseService.js').then((m) => m.openDatabaseInNewGroup());
    } else if (command === 'import_db' || command === 'idb') {
        callbacks.onImportDatabase?.();
    } else if (command === 'import_archive' || command === 'iar') {
        callbacks.onImportPaperArchive?.();
    } else if (command === 'import_document' || command === 'idoc') {
        callbacks.onImportDocument?.();
    } else if (command === 'export_db' || command === 'edb') {
        callbacks.onExportDatabase?.();
    } else if (command.startsWith('import ')) {
        // `import <identifiant>` : lit un identifiant venu d'ailleurs que du presse-papier.
        // Testé AVANT la forme exacte, qui ne peut pas le capter.
        callbacks.onImportIdentifier?.(command.slice('import '.length));
    } else if (command === 'import' || command === 'i') {
        callbacks.importPosition?.();
    } else if (command === 'write' || command === 'wr' || command === 'w') {
        callbacks.onSavePosition?.();
    } else if (command === 'write!' || command === 'wr!' || command === 'w!') {
        callbacks.onUpdatePosition?.();
    } else if (command === 'delete' || command === 'del' || command === 'd') {
        callbacks.onDeletePosition?.();
    } else if (command === 'list' || command === 'l') {
        callbacks.onToggleAnalysis?.();
    } else if (command === 'comment' || command === 'co') {
        callbacks.onToggleComment?.();
    } else if (command === 'quit' || command === 'q') {
        callbacks.exitApp?.();
    } else if (/^arkid\s*\?$/.test(command) || /^(help|he|h)\s+arkid$/.test(command)) {
        openModal(MODAL.ARKID);
    } else if (command === 'arkid') {
        callbacks.onCopyArkID?.();
    } else if (command === 'help' || command === 'he' || command === 'h') {
        callbacks.onToggleHelp?.();
    } else if (command === 'trash') {
        openModal(MODAL.TRASH);
    } else if (command === 'jobs' || command === 'calculs') {
        jobsPanelOpenStore.set(true);
    } else if (command === 'resume') {
        openModal(MODAL.RESUME_BATCH);
    } else if (command === 'e') {
        callbacks.onLoadAllPositions?.();
    } else if (command === 'stats' || command === 'st') {
        callbacks.onToggleStats?.();
    } else if (command === 'blunders' || command === 'bl' || command.startsWith('blunders ') || command.startsWith('bl ')) {
        // Optional count: `bl 50` loads the 50 worst; bare `bl` keeps the default.
        const n = parseInt(command.split(/\s+/)[1], 10);
        callbacks.onLoadBlunders?.(Number.isInteger(n) && n > 0 ? n : undefined);
    } else if (command === 'ss' || command.startsWith('ss ')) {
        handleSearchCommand(command, { isSubSearch: true });
    } else if (command === 's' || command.startsWith('s ')) {
        handleSearchCommand(command, { isSubSearch: false });
    } else if (command === 'history' || command === 'hi') {
        callbacks.focusSearchTab?.();
    } else if (command === 'match' || command === 'ma') {
        callbacks.toggleMatchPanel?.();
    } else if (command === 'lesson' || command === 'le' || command.startsWith('lesson ') || command.startsWith('le ')) {
        // `le` liste les leçons, `le N` ouvre la leçon N (ADR-0066), `le edit [N]` ouvre l'éditeur.
        const [, arg, extra] = command.split(/\s+/);
        if (!databaseLoaded) statusBarTextStore.set(tMsg('commands.noDatabaseLoaded'));
        else if (arg === 'edit') openLessonEditor(/^\d+$/.test(extra ?? '') ? Number(extra) : 0);
        else if (arg && /^\d+$/.test(arg)) openLesson(Number(arg));
        else listLessons();
    } else if (command === 'study' || command === 'sq') {
        // La file transversale : mes blunders que rien n'a encore traités.
        if (!databaseLoaded) statusBarTextStore.set(tMsg('commands.noDatabaseLoaded'));
        else startStudyBacklog();
    } else if (command === 'collection' || command === 'coll') {
        callbacks.toggleCollectionPanel?.();
    } else if (command === 'eval' || command === 'epc') {
        callbacks.toggleEvalMode?.();
    } else if (command === 'rollout' || command === 'ro' || command.startsWith('rollout ') || command.startsWith('ro ')) {
        // `ro [fast|standard]`, `ro search [fast|standard]`, `ro stop`.
        runRolloutCommand(command.split(/\s+/).slice(1).join(' '));
    } else if (command === 'transcribe' || command === 'tr') {
        callbacks.toggleTranscriptionPanel?.();
    } else if (command === 'direct') {
        // L'aller-retour entre la salle et le plateau (ADR-0047) : la vue tournoi occupe la
        // zone principale seulement quand cet onglet est actif ET qu'une Direction est ouverte.
        callbacks.toggleTournamentPanel?.();
    } else if (command === 'm') {
        callbacks.toggleMatchMode?.();
    } else if (command === 'reference' || command === 'ref') {
        toggleReferencePanel();
    } else if (command === 'met') {
        showReferencePanel('met');
    } else if (command === 'sm' || command === 'cm') {
        openEvalView(EVAL_VIEW.SCORES);
    } else if (command === 'jets') {
        openEvalView(EVAL_VIEW.ROLLS);
    } else if (command === 'tags') {
        openModal(MODAL.TAGS);
    } else if (command === 'log') {
        openModal(MODAL.LOG);
    } else if (command === 'grid' || command === 'gr') {
        openContactSheet();
    } else if (command === 'analyze' || command === 'an') {
        offerBrowsed();
    } else if (command.startsWith('train ')) {
        // `train <exercice>` : scores, pips, bearoff, decision et leurs alias
        // (`exerciseForCommand`). Testé AVANT la forme exacte, que la ligne
        // suivante capte pour ouvrir l'onglet.
        callbacks.onTraining?.(command.slice('train '.length).trim());
    } else if (command === 'train') {
        callbacks.onTraining?.('');
    } else if (command === 'duel') {
        callbacks.onDuel?.();
    } else if (command === 'tp2_last') {
        showReferencePanel('takePoints');
    } else if (command === 'tp2_live') {
        showReferencePanel('takePoints');
    } else if (command === 'tp4_last') {
        showReferencePanel('takePoints');
    } else if (command === 'tp4_live') {
        showReferencePanel('takePoints');
    } else if (command === 'gv1') {
        showReferencePanel('gammonValues');
    } else if (command === 'gv2') {
        showReferencePanel('gammonValues');
    } else if (command === 'gv4') {
        showReferencePanel('gammonValues');
    } else if (command === 'meta') {
        if (databaseLoaded) {
            callbacks.toggleMetadataPanel?.();
        } else {
            statusBarTextStore.set(tMsg('commands.noDatabaseLoaded'));
        }
    } else if (command === 'tp2') {
        showReferencePanel('takePoints');
    } else if (command === 'tp4') {
        showReferencePanel('takePoints');
    } else if (command === 'cl' || command === 'clear') {
        ClearCommandHistory()
            .then(() => {
                commandHistoryStore.set([]);
                statusBarTextStore.set(tMsg('commands.commandHistoryCleared'));
            })
            .catch((error) => {
                logger.error('Error clearing command history:', error);
                statusBarTextStore.set(tMsg('commands.errorClearingHistory'));
            });
    } else {
        statusBarTextStore.set(tMsg('commands.unknown', { command }));
    }
}

// Handles `s…` (search) and `ss…` (sub-search in the list on screen, displayedPositionIDs —
// never guessed). `s` is refused in a collection or a match: it would replace the list being
// studied, so the refusal names `ss`.
/**
 * @param {string} command
 * @param {{ isSubSearch: boolean }} opts
 */
function handleSearchCommand(command, { isSubSearch }) {
    const mode = get(statusBarModeStore);
    if (!isSubSearch && (mode === 'COLLECTION' || mode === 'MATCH')) {
        statusBarTextStore.set(tMsg(mode === 'MATCH' ? 'commands.searchWouldReplaceMatch' : 'commands.searchWouldReplaceCollection'));
        return;
    }
    const allowed = isSubSearch ? ['NORMAL', 'EDIT', 'COLLECTION', 'MATCH'] : ['NORMAL', 'EDIT'];
    if (!allowed.includes(mode)) {
        statusBarTextStore.set(tMsg(isSubSearch ? 'commands.subSearchModeUnavailable' : 'commands.searchRequiresMode'));
        return;
    }

    if (isSubSearch) withDisplayedPositionIDs((displayed) => sendSearchCommand(command, { isSubSearch, displayed }));
    else sendSearchCommand(command, { isSubSearch, displayed: null });
}

/**
 * The search `s`/`ss` asks for, once the list a sub-search searches within is known.
 * @param {string} command
 * @param {{ isSubSearch: boolean, displayed: number[] | null }} options
 */
function sendSearchCommand(command, { isSubSearch, displayed }) {
    let currentIDs = '';
    if (isSubSearch) {
        // null is the whole library: searching within it is a plain search.
        if (displayed !== null && displayed.length === 0) {
            statusBarTextStore.set(tMsg('commands.noResultsToSearchIn'));
            return;
        }
        currentIDs = displayed === null ? '' : displayed.join(',');
    }

    const bareCommand = isSubSearch ? 'ss' : 's';
    const prefixLength = isSubSearch ? 2 : 1;
    const filters =
        command === bareCommand
            ? []
            : stripQuotedTokens(command.slice(prefixLength).trim())
                  .split(' ')
                  .map((filter) => filter.trim());
    const parsedFilters = command === bareCommand ? null : parseFilters(filters, command);

    // The history entry records the board the search sends (no checkers outside EDIT), so a replay
    // asks the same question; a `like` keeps the on-screen board, its target.
    const historyBoard = JSON.stringify(/** @type {any} */ (parsedFilters)?.likeFilter ? get(positionStore) : searchQueryBoard());
    const searchHistoryEntry = {
        command: command,
        position: historyBoard,
        timestamp: Date.now()
    };
    searchHistoryStore.update((history) => {
        const newHistory = [searchHistoryEntry, ...history].slice(0, MAX_SEARCH_HISTORY);
        return newHistory;
    });
    SaveSearchHistory(command, historyBoard, excludePositionHistoryJSON()).catch((err) => {
        logger.error('Error saving search history:', err);
    });

    if (command === bareCommand) {
        callbacks.onLoadPositionsByFilters?.({
            searchCommand: command,
            ...(isSubSearch ? { restrictToPositionIDs: currentIDs } : {})
        });
    } else {
        callbacks.onLoadPositionsByFilters?.({
            filters,
            ...parsedFilters,
            searchCommand: command,
            restrictToPositionIDs: isSubSearch ? currentIDs : ''
        });
    }
}

/**
 * Parse the `s …`/`ss …` filter tokens typed on the command line: a thin wrapper over
 * {@link parseSearchTokens} (searchFilterService.js).
 *
 * @param {string[]} filters - filter tokens, already split and quote-stripped by the caller.
 * @param {string} command - the raw command, used to recover quoted values (`t"…"`, `m"…"`, `pl"…"`).
 * @returns the parsed filter values, under their long (backend) field names.
 */
export function parseFilters(filters, command) {
    return parseSearchTokens(filters, command);
}

/**
 * Same rule as `ExtractTags` (domain/tags.go): trailing punctuation is not part
 * of a tag, so `#blitz.` and `#blitz` are one.
 * @param {string} tag
 */
function trimTagPunctuation(tag) {
    return tag.replace(/[.,;:!?)\]}"']+$/, '');
}

/**
 * @param {string[]} tags
 * @returns {string[]} the tags actually written (those the comment lacked).
 */
function insertTags(tags) {
    /** @type {string[]} */
    let added = [];
    commentTextStore.update((text) => {
        // Tag search is case-insensitive, so `#Blunder` already holds `#blunder`.
        const seen = new Set((text.match(/#[^\s#]+/g) || []).map((t) => trimTagPunctuation(t).toLowerCase()));
        const newTags = tags.filter((/** @type {string} */ tag) => {
            const key = tag.toLowerCase();
            if (seen.has(key)) return false;
            seen.add(key);
            return true;
        });
        if (newTags.length === 0) return text;
        added = newTags;
        const updatedText = `${newTags.join(' ')}\n${text}`;
        setTimeout(() => {
            const textAreaEl = document.getElementById('commentTextArea');
            if (textAreaEl) {
                /** @type {HTMLTextAreaElement} */ (textAreaEl).setSelectionRange(updatedText.length, updatedText.length);
                textAreaEl.focus();
            }
        }, 0);
        // NOTE: SaveComment expects the position *id*, not the array index.
        const positionId = positionsStore.idAt(get(currentPositionIndexStore));
        if (positionId != null) {
            // Never sent while a switch rebinds the handle; a switch begun after waits for it.
            void writingOnScreen(() => SaveComment(positionId, updatedText));
        }
        return updatedText;
    });
    return added;
}
