import { describe, test, expect, vi, beforeEach } from 'vitest';
import { get } from 'svelte/store';

// Mock Wails bindings before importing commandProcessor
vi.mock('../../wailsjs/go/database/Database.js', () => ({
    SaveComment: vi.fn().mockResolvedValue(undefined),
    ClearCommandHistory: vi.fn().mockResolvedValue(undefined),
    SaveSearchHistory: vi.fn().mockResolvedValue(undefined)
}));

import { parseFilters, processCommand, initCommandProcessor, stripQuotedTokens } from '../commandProcessor.js';
import { SaveComment } from '../../wailsjs/go/database/Database.js';
import { translate, resolveStatusMessage } from '../i18n';

// The status store now holds a tMsg() descriptor ({ i18nKey, i18nParams }) so
// the status bar can re-translate live. Resolve it to the English string the
// way StatusBar does (via the translate function) for these assertions.
const statusText = () => resolveStatusMessage(get(statusBarTextStore), translate);
import { commentTextStore, currentPositionIndexStore, statusBarTextStore, activeModal, activeTabStore } from '../stores/uiStore.js';
import { referenceSectionStore } from '../stores/referenceStore.js';
import { duelStore, duelHoldsBoardStore } from '../stores/duelStore.js';
import { positionsStore } from '../stores/positionStore.js';
import { evalViewStore } from '../stores/mapStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { statusBarModeStore } from '../stores/uiStore.js';
import { commandHistoryStore } from '../stores/commandHistoryStore.js';

// ---------------------------------------------------------------------------
// parseFilters — pure function, no mocks needed
// ---------------------------------------------------------------------------
describe('parseFilters', () => {
    test('returns all fields with empty filters', () => {
        const result = parseFilters([], 's');
        expect(result).toHaveProperty('includeCube', false);
        expect(result).toHaveProperty('includeScore', false);
        expect(result).toHaveProperty('noContactFilter', false);
        expect(result).toHaveProperty('individuallyImportedFilter', false);
        expect(result).toHaveProperty('decisionTypeFilter', false);
        expect(result).toHaveProperty('diceRollFilter', false);
        expect(result).toHaveProperty('mirrorPositionFilter', false);
        expect(result.pipCountFilter).toBeUndefined();
        expect(result.winRateFilter).toBeUndefined();
        expect(result.matchIDsFilter).toBe('');
        expect(result.tournamentIDsFilter).toBe('');
        expect(result.playerFilter).toBe('');
    });

    // -- boolean flags -------------------------------------------------------

    test('includeCube with "cu" shorthand', () => {
        expect(parseFilters(['cu'], 's cu').includeCube).toBe(true);
    });

    test('includeCube with "c" shorthand', () => {
        expect(parseFilters(['c'], 's c').includeCube).toBe(true);
    });

    test('includeScore with "sc" shorthand', () => {
        expect(parseFilters(['sc'], 's sc').includeScore).toBe(true);
    });

    // 'i' is matched exactly so it cannot swallow the id<ids> token.
    test('individuallyImportedFilter stays off for the id<ids> token', () => {
        const r = parseFilters(['id5,10'], 's id5,10');
        expect(r.individuallyImportedFilter).toBe(false);
        expect(r.positionIDsFilter).toBe('5,10');
    });

    test('exceptDiceFilter rejects out-of-range / malformed tokens', () => {
        expect(parseFilters(['xD70', 'xD6', 'xD655'], 's xD70 xD6 xD655').exceptDiceFilter).toBe('');
    });

    // -- text / move pattern -------------------------------------------------

    test('search text with single quotes', () => {
        const result = parseFilters(["t'hello'"], "s t'hello'");
        expect(result.searchText).toBe("t'hello'");
    });

    // -- source-tool study mark ----------------------------------------------
    test('fl selects positions flagged in the source tool', () => {
        expect(parseFilters(['fl'], 's fl').flaggedFilter).toBe(true);
    });

    test('no fl token leaves the filter off', () => {
        expect(parseFilters(['p>30'], 's p>30').flaggedFilter).toBe(false);
    });

    test('the fl token is exact, so it does not swallow other f-words', () => {
        expect(parseFilters(['flop'], 's flop').flaggedFilter).toBe(false);
    });

    // -- comment presence ----------------------------------------------------
    test('co asks for positions carrying a comment', () => {
        expect(parseFilters(['co'], 's co').commentFilter).toBe('has');
    });

    test('xco asks for positions carrying none', () => {
        expect(parseFilters(['xco'], 's xco').commentFilter).toBe('none');
    });

    test('no comment token leaves the filter off', () => {
        expect(parseFilters(['p>30'], 's p>30').commentFilter).toBe('');
    });

    test('the comment tokens are exact, so `coll` or `x` do not trigger them', () => {
        expect(parseFilters(['coll'], 's coll').commentFilter).toBe('');
        expect(parseFilters(['x'], 's x').commentFilter).toBe('');
    });

    // Presence and content are independent AND clauses: the command line can
    // express a contradiction, and it comes back empty rather than rejected.
    test('presence and content tokens coexist', () => {
        const r = parseFilters(['co', 't"blot"'], 's co t"blot"');
        expect(r.commentFilter).toBe('has');
        expect(r.searchText).toBe('t"blot"');
    });

    test('move pattern with single quotes', () => {
        const result = parseFilters(["m'24/23'"], "s m'24/23'");
        expect(result.movePatternFilter).toBe("m'24/23'");
    });

    // -- multi-word quoted values must not leak into range filters (bug 3) -----
    // Mirror the real command flow: strip the quoted region, then split.
    const tokenize = (/** @type {string} */ cmd) =>
        stripQuotedTokens(cmd.slice(1).trim())
            .split(' ')
            .map((f) => f.trim());

    test('stripQuotedTokens removes the whole quoted region', () => {
        expect(stripQuotedTokens('t"big win" p>30').trim()).toBe('p>30');
        expect(stripQuotedTokens('pl"Kévin Unger" m"24/23 13/10"').trim()).toBe('');
    });

    test('multi-word comment search does not leak a trailing word as a range filter', () => {
        const cmd = 's t"big win"';
        const r = parseFilters(tokenize(cmd), cmd);
        expect(r.searchText).toBe('t"big win"');
        expect(r.winRateFilter).toBeUndefined();
    });

    test('three-word comment search leaks no interior word', () => {
        const cmd = 's t"a b c"';
        const r = parseFilters(tokenize(cmd), cmd);
        expect(r.searchText).toBe('t"a b c"');
        // the bare middle word "b" must not become a backgammon-rate filter
        expect(r.backgammonRateFilter).toBeUndefined();
        expect(r.gammonRateFilter).toBeUndefined();
    });

    test('quoted value alongside a real range filter keeps both intact', () => {
        const cmd = 's t"big win" w>50';
        const r = parseFilters(tokenize(cmd), cmd);
        expect(r.searchText).toBe('t"big win"');
        expect(r.winRateFilter).toBe('w>50');
    });

    // -- combined filters ----------------------------------------------------
    test('multiple filters combined', () => {
        const filters = ['cube', 'p>30', 'w>50', 'E>0.05', 'nc'];
        const result = parseFilters(filters, 's cube p>30 w>50 E>0.05 nc');
        expect(result.includeCube).toBe(true);
        expect(result.pipCountFilter).toBe('p>30');
        expect(result.winRateFilter).toBe('w>50');
        expect(result.moveErrorFilter).toBe('E>0.05');
        expect(result.noContactFilter).toBe(true);
    });
});

// ---------------------------------------------------------------------------
// processCommand — needs store + callback mocking
// ---------------------------------------------------------------------------
describe('processCommand', () => {
    /** @type {Record<string, import('vitest').Mock<(opts: Record<string, unknown>) => unknown>>} */
    let callbacks;

    beforeEach(() => {
        callbacks = {
            onNewDatabase: vi.fn(),
            onOpenDatabase: vi.fn(),
            onImportDatabase: vi.fn(),
            onExportDatabase: vi.fn(),
            importPosition: vi.fn(),
            onImportIdentifier: vi.fn(),
            onSavePosition: vi.fn(),
            onUpdatePosition: vi.fn(),
            onDeletePosition: vi.fn(),
            onToggleAnalysis: vi.fn(),
            onToggleComment: vi.fn(),
            exitApp: vi.fn(),
            onToggleHelp: vi.fn(),
            onLoadAllPositions: vi.fn(),
            onLoadPositionsByFilters: vi.fn(),
            toggleMetadataPanel: vi.fn(),
            focusSearchTab: vi.fn(),
            toggleMatchPanel: vi.fn(),
            toggleCollectionPanel: vi.fn(),
            toggleEvalMode: vi.fn(),
            toggleMatchMode: vi.fn(),
            onToggleStats: vi.fn(),
            onLoadBlunders: vi.fn()
        };
        initCommandProcessor(callbacks);

        // Reset stores to defaults
        currentPositionIndexStore.set(0);
        statusBarTextStore.set('');
        activeModal.set(null);
        positionsStore.set([]);
        databasePathStore.set('');
        statusBarModeStore.set('NORMAL');
        commandHistoryStore.set([]);
    });

    // -- direct (#443) -------------------------------------------------------
    // Un geste, un nom : `direct` et CTRL-Y ouvrent le même panneau Tournois ; le raccourci
    // CTRL-MAJ-D, qui faisait exactement la même chose, a été retiré.
    test('direct bascule le panneau Tournois', () => {
        callbacks.toggleTournamentPanel = vi.fn();
        initCommandProcessor(callbacks);
        processCommand('direct');
        expect(callbacks.toggleTournamentPanel).toHaveBeenCalledTimes(1);
    });

    // -- numeric navigation --------------------------------------------------
    test('numeric input navigates to position', () => {
        positionsStore.set([{ id: 1 }, { id: 2 }, { id: 3 }]);
        processCommand('2');
        expect(get(currentPositionIndexStore)).toBe(1);
    });

    test('numeric input clamps to first position', () => {
        positionsStore.set([{ id: 1 }, { id: 2 }]);
        processCommand('0');
        expect(get(currentPositionIndexStore)).toBe(0);
    });

    test('numeric input clamps to last position', () => {
        positionsStore.set([{ id: 1 }, { id: 2 }]);
        processCommand('99');
        expect(get(currentPositionIndexStore)).toBe(1);
    });

    test('N% refuses like PageUp: no database, empty list, edit mode', () => {
        positionsStore.set([{ id: 1 }, { id: 2 }, { id: 3 }]);
        currentPositionIndexStore.set(1);
        databasePathStore.set('');
        processCommand('100%');
        expect(get(currentPositionIndexStore)).toBe(1);
        databasePathStore.set('/tmp/a.db');
        statusBarModeStore.set('EDIT');
        processCommand('100%');
        expect(get(currentPositionIndexStore)).toBe(1);
        statusBarModeStore.set('NORMAL');
        positionsStore.set([]);
        const before = get(statusBarTextStore);
        processCommand('100%');
        expect(get(statusBarTextStore)).toEqual(before);
    });

    test('N% goes N percent of the way through the list', () => {
        databasePathStore.set('/tmp/a.db');
        positionsStore.set(Array.from({ length: 101 }, (_, i) => ({ id: i + 1 })));
        processCommand('50%');
        expect(get(currentPositionIndexStore)).toBe(50);
        processCommand('0%');
        expect(get(currentPositionIndexStore)).toBe(0);
        processCommand('100%');
        expect(get(currentPositionIndexStore)).toBe(100);
        processCommand('250%');
        expect(get(currentPositionIndexStore)).toBe(100);
    });

    // -- tag insertion -------------------------------------------------------
    test('# command reports the added tags in the status bar', () => {
        processCommand('#blunder');
        expect(statusText()).toContain('Tags added');
    });

    test('# command saves the comment to the current position id (not the array index)', () => {
        // Regression: SaveComment expects a position *id*, not the array index.
        vi.mocked(SaveComment).mockClear();
        commentTextStore.set('');
        positionsStore.set([{ id: 10 }, { id: 20 }, { id: 30 }]);
        currentPositionIndexStore.set(1); // index 1 -> position id 20
        processCommand('#blunder');
        expect(SaveComment).toHaveBeenCalledTimes(1);
        expect(vi.mocked(SaveComment).mock.calls[0][0]).toBe(20);
    });

    describe('# command, end to end', () => {
        const stored = () => String(vi.mocked(SaveComment).mock.calls.at(-1)?.[1] ?? '');
        const searchTags = (/** @type {string} */ q) => parseFilters([q], q).tagFilter;
        const holdsTag = (/** @type {string} */ comment, /** @type {string} */ q) => {
            const wanted = searchTags(q);
            return (comment.match(/#[^\s#]+/g) || []).some((/** @type {string} */ t) => t.toLowerCase() === wanted);
        };

        beforeEach(() => {
            vi.mocked(SaveComment).mockClear();
            positionsStore.set([{ id: 7 }]);
            currentPositionIndexStore.set(0);
            commentTextStore.set('');
        });

        test('writes #x with its #, and the search #x finds the comment', () => {
            processCommand('#blunder');
            expect(stored()).toContain('#blunder');
            expect(holdsTag(stored(), '#blunder')).toBe(true);
        });

        test('does not add a tag the comment already holds', () => {
            commentTextStore.set('see #blunder here');
            processCommand('#blunder');
            expect(SaveComment).not.toHaveBeenCalled();
            expect(get(commentTextStore)).toBe('see #blunder here');
        });

        test('says so when every tag was already present', () => {
            commentTextStore.set('see #blunder here');
            processCommand('#blunder');
            expect(statusText()).toContain('already present');
        });

        test('trailing punctuation does not defeat deduplication', () => {
            commentTextStore.set('a #blitz. game');
            processCommand('#blitz');
            expect(SaveComment).not.toHaveBeenCalled();
        });

        test('refuses a tag holding ;', () => {
            processCommand('#a;b');
            expect(SaveComment).not.toHaveBeenCalled();
            expect(statusText()).toContain("cannot contain ';'");
        });

        test('several words each become a tag, once', () => {
            processCommand('#a b #a');
            expect(stored().split('\n')[0]).toBe('#a #b');
        });
    });

    // -- simple callback commands --------------------------------------------
    const callbackCommands = [
        ['new', 'onNewDatabase'],
        ['ne', 'onNewDatabase'],
        ['n', 'onNewDatabase'],
        ['open', 'onOpenDatabase'],
        ['op', 'onOpenDatabase'],
        ['o', 'onOpenDatabase'],
        ['import_db', 'onImportDatabase'],
        ['idb', 'onImportDatabase'],
        ['export_db', 'onExportDatabase'],
        ['edb', 'onExportDatabase'],
        ['import', 'importPosition'],
        ['i', 'importPosition'],
        ['write', 'onSavePosition'],
        ['wr', 'onSavePosition'],
        ['w', 'onSavePosition'],
        ['write!', 'onUpdatePosition'],
        ['wr!', 'onUpdatePosition'],
        ['w!', 'onUpdatePosition'],
        ['delete', 'onDeletePosition'],
        ['del', 'onDeletePosition'],
        ['d', 'onDeletePosition'],
        ['list', 'onToggleAnalysis'],
        ['l', 'onToggleAnalysis'],
        ['comment', 'onToggleComment'],
        ['co', 'onToggleComment'],
        ['quit', 'exitApp'],
        ['q', 'exitApp'],
        ['help', 'onToggleHelp'],
        ['he', 'onToggleHelp'],
        ['h', 'onToggleHelp'],
        ['e', 'onLoadAllPositions'],
        ['history', 'focusSearchTab'],
        ['hi', 'focusSearchTab'],
        ['match', 'toggleMatchPanel'],
        ['ma', 'toggleMatchPanel'],
        ['collection', 'toggleCollectionPanel'],
        ['coll', 'toggleCollectionPanel'],
        ['stats', 'onToggleStats'],
        ['st', 'onToggleStats'],
        ['blunders', 'onLoadBlunders'],
        ['bl', 'onLoadBlunders'],
        ['eval', 'toggleEvalMode'],
        ['epc', 'toggleEvalMode'],
        ['m', 'toggleMatchMode']
    ];

    test.each(callbackCommands)('"%s" calls %s', (cmd, cb) => {
        processCommand(cmd);
        expect(callbacks[cb]).toHaveBeenCalledOnce();
    });

    // -- blunders command count argument -------------------------------------
    test('"bl" with no argument calls onLoadBlunders with undefined', () => {
        processCommand('bl');
        expect(callbacks.onLoadBlunders).toHaveBeenCalledWith(undefined);
    });

    test('"bl 50" passes the count to onLoadBlunders', () => {
        processCommand('bl 50');
        expect(callbacks.onLoadBlunders).toHaveBeenCalledWith(50);
    });

    test('"blunders 25" passes the count to onLoadBlunders', () => {
        processCommand('blunders 25');
        expect(callbacks.onLoadBlunders).toHaveBeenCalledWith(25);
    });

    test('"bl abc" (non-numeric) falls back to undefined', () => {
        processCommand('bl abc');
        expect(callbacks.onLoadBlunders).toHaveBeenCalledWith(undefined);
    });

    // -- reference tables: the panel, on the tab of the table asked for ------
    test.each([
        ['met', 'met'],
        ['tp2', 'takePoints'],
        ['tp2_live', 'takePoints'],
        ['tp2_last', 'takePoints'],
        ['tp4', 'takePoints'],
        ['tp4_live', 'takePoints'],
        ['tp4_last', 'takePoints'],
        ['gv1', 'gammonValues'],
        ['gv2', 'gammonValues'],
        ['gv4', 'gammonValues']
    ])('%s opens the reference panel on %s, without a database', (command, section) => {
        activeTabStore.set('matches');
        referenceSectionStore.set('neil');
        processCommand(command);
        expect(get(activeTabStore)).toBe('reference');
        expect(get(referenceSectionStore)).toBe(section);
        expect(get(activeModal)).toBeNull();
    });

    test('a second table command keeps the panel open and only changes its tab', () => {
        processCommand('met');
        processCommand('gv2');
        expect(get(activeTabStore)).toBe('reference');
        expect(get(referenceSectionStore)).toBe('gammonValues');
    });

    test('during a duel, met opens the reference panel and the duel stays on', () => {
        duelStore.set(/** @type {any} */ ({ state: { ended: false } }));
        try {
            activeTabStore.set('duel');
            processCommand('met');
            expect(get(activeTabStore)).toBe('reference');
            expect(get(referenceSectionStore)).toBe('met');
            expect(get(duelHoldsBoardStore)).toBe(true);
            // Leaving the panel goes back to the duel, not to the library.
            processCommand('ref');
            expect(get(activeTabStore)).toBe('duel');
        } finally {
            duelStore.set(null);
        }
    });

    test('ref toggles the reference panel', () => {
        activeTabStore.set('matches');
        processCommand('ref');
        expect(get(activeTabStore)).toBe('reference');
        processCommand('ref');
        expect(get(activeTabStore)).toBe('matches');
    });

    // `import` sans argument choisit un fichier ; avec un argument il lit
    // l'identifiant (#262). Deux formes du même verbe, et la seconde ne doit
    // pas être avalée par la première.
    test('import without an argument opens the file picker', () => {
        processCommand('import');
        expect(callbacks.importPosition).toHaveBeenCalled();
        expect(callbacks.onImportIdentifier).not.toHaveBeenCalled();
    });

    test('import with an argument reads the identifier', () => {
        processCommand('import XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:7:10');
        expect(callbacks.onImportIdentifier).toHaveBeenCalledWith('XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:7:10');
        expect(callbacks.importPosition).not.toHaveBeenCalled();
    });

    test('sm and its alias cm open the score view of the Eval panel', () => {
        for (const command of ['sm', 'cm']) {
            evalViewStore.set('decision');
            processCommand(command);
            expect(get(evalViewStore)).toBe('scores');
        }
    });

    test('jets opens the roll view of the Eval panel', () => {
        processCommand('jets');
        expect(get(evalViewStore)).toBe('rolls');
    });

    // -- meta command --------------------------------------------------------
    test('meta opens the Metadata tab when database loaded', () => {
        databasePathStore.set('/some/path.db');
        processCommand('meta');
        expect(callbacks.toggleMetadataPanel).toHaveBeenCalled();
    });

    test('meta shows error when no database loaded', () => {
        databasePathStore.set('');
        processCommand('meta');
        expect(get(activeModal)).toBeNull();
        expect(statusText()).toBe('No database loaded.');
    });

    // -- search commands -----------------------------------------------------
    test('s command calls onLoadPositionsByFilters in NORMAL mode', () => {
        statusBarModeStore.set('NORMAL');
        processCommand('s');
        expect(callbacks.onLoadPositionsByFilters).toHaveBeenCalled();
    });

    test('s with filters calls onLoadPositionsByFilters', () => {
        statusBarModeStore.set('NORMAL');
        processCommand('s p>30 w>50');
        expect(callbacks.onLoadPositionsByFilters).toHaveBeenCalled();
        const [opts] = callbacks.onLoadPositionsByFilters.mock.calls[0];
        expect(opts.filters).toEqual(['p>30', 'w>50']);
        // Named, not positional: each parsed filter reaches the loader under its
        // own name, so adding one cannot silently shift the others.
        expect(opts.pipCountFilter).toBe('p>30');
        expect(opts.winRateFilter).toBe('w>50');
        expect(opts.searchCommand).toBe('s p>30 w>50');
    });

    test('s command blocked outside NORMAL/EDIT mode', () => {
        statusBarModeStore.set('EVAL');
        processCommand('s p>30');
        expect(callbacks.onLoadPositionsByFilters).not.toHaveBeenCalled();
        expect(statusText()).toBe('Search requires NORMAL or EDIT mode.');
    });

    test('s in MATCH mode is refused and names ss (#410)', () => {
        statusBarModeStore.set('MATCH');
        processCommand('s p>30');
        expect(callbacks.onLoadPositionsByFilters).not.toHaveBeenCalled();
        expect(statusText()).toBe('s searches the whole library and would replace the match on screen: use ss to search within the match.');
    });

    test('s in EDIT mode is allowed', () => {
        statusBarModeStore.set('EDIT');
        processCommand('s');
        expect(callbacks.onLoadPositionsByFilters).toHaveBeenCalled();
    });

    test('a command merely starting with "s" is not treated as a search (#202)', () => {
        statusBarModeStore.set('NORMAL');
        processCommand('sve');
        expect(callbacks.onLoadPositionsByFilters).not.toHaveBeenCalled();
        expect(statusText()).toBe('Unknown command: sve');
    });

    test('a command merely starting with "ss" is not treated as a sub-search (#202)', () => {
        statusBarModeStore.set('NORMAL');
        positionsStore.set([{ id: 1 }]);
        processCommand('sstat');
        expect(callbacks.onLoadPositionsByFilters).not.toHaveBeenCalled();
        expect(statusText()).toBe('Unknown command: sstat');
    });

    // -- sub-search commands -------------------------------------------------
    test('ss command calls onLoadPositionsByFilters with current IDs', () => {
        statusBarModeStore.set('NORMAL');
        positionsStore.set([{ id: 10 }, { id: 20 }, { id: 30 }]);
        processCommand('ss');
        expect(callbacks.onLoadPositionsByFilters).toHaveBeenCalled();
    });

    test('ss with filters passes parsed filters', () => {
        statusBarModeStore.set('NORMAL');
        positionsStore.set([{ id: 1 }, { id: 2 }]);
        processCommand('ss p>30');
        expect(callbacks.onLoadPositionsByFilters).toHaveBeenCalled();
    });

    test('ss with no positions shows error', () => {
        statusBarModeStore.set('NORMAL');
        positionsStore.set([]);
        processCommand('ss');
        expect(statusText()).toBe('No current results to search in.');
    });

    test('ss blocked in a scratch mode other than EDIT', () => {
        statusBarModeStore.set('EVAL');
        positionsStore.set([{ id: 1 }]);
        processCommand('ss p>30');
        expect(callbacks.onLoadPositionsByFilters).not.toHaveBeenCalled();
        expect(statusText()).toBe('Search in results is not available in current mode.');
    });
});

describe('arkid', () => {
    test.each([['arkid ?'], ['arkid?'], ['help arkid'], ['h arkid']])('`%s` opens the ArkID sheet', async (form) => {
        const { activeModal, MODAL } = await import('../stores/uiStore.js');
        activeModal.set(null);
        processCommand(form);
        expect(get(activeModal)).toBe(MODAL.ARKID);
    });

    test('`arkid` copies the ArkID', () => {
        const onCopyArkID = vi.fn();
        initCommandProcessor(/** @type {any} */ ({ onCopyArkID }));
        processCommand('arkid');
        expect(onCopyArkID).toHaveBeenCalledOnce();
    });
});
