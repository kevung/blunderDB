/**
 * keyboardService.test.js — the global dispatcher, one describe per gesture.
 *
 * Every service the dispatcher calls into is a spy, so each test checks which action a key
 * reaches from where the focus sits, not what the action does.
 */
import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';

const fns = vi.hoisted(() => {
    const names = [
        'copyPosition',
        'copyBoardImage',
        'copyBoardWithAnalysisImage',
        'pastePosition',
        'importDatabase',
        'importPosition',
        'importFolder',
        'exportDatabase',
        'newDatabase',
        'openDatabase',
        'openDatabaseInNewGroup',
        'exitApp',
        'setStatusBarMessage',
        'pagePosition',
        'deletePosition',
        'firstPosition',
        'lastPosition',
        'loadRandomPosition',
        'nextPosition',
        'previousPosition',
        'reloadAllPositions',
        'saveCurrentPosition',
        'showDatesAndMetadata',
        'toggleAnalysisPanel',
        'toggleAnkiPanel',
        'toggleCollectionPanelAction',
        'toggleCommentPanel',
        'toggleEvalMode',
        'toggleMatchPanel',
        'toggleMetadataPanel',
        'togglePipcount',
        'toggleSearchPanel',
        'toggleStatsPanel',
        'toggleTournamentPanel',
        'toggleTranscriptionPanel',
        'updatePosition'
    ];
    return Object.fromEntries(names.map((name) => [name, vi.fn()]));
});
const pick = (/** @type {string[]} */ names) => Object.fromEntries(names.map((name) => [name, fns[name]]));

vi.mock('../services/clipboardService.js', () => pick(['copyPosition', 'copyBoardImage', 'copyBoardWithAnalysisImage']));
vi.mock('../services/importService.js', () => pick(['pastePosition', 'importDatabase', 'importPosition', 'importFolder']));
vi.mock('../services/exportService.js', () => pick(['exportDatabase']));
vi.mock('../services/databaseService.js', () => pick(['newDatabase', 'openDatabase', 'openDatabaseInNewGroup', 'exitApp', 'setStatusBarMessage']));
vi.mock('../services/positionNavigation.js', async (importOriginal) => ({
    ...must(await importOriginal()),
    pagePosition: fns.pagePosition
}));
vi.mock('../services/positionService.js', () =>
    pick([
        'deletePosition',
        'firstPosition',
        'lastPosition',
        'loadRandomPosition',
        'nextPosition',
        'previousPosition',
        'reloadAllPositions',
        'saveCurrentPosition',
        'showDatesAndMetadata',
        'toggleAnalysisPanel',
        'toggleAnkiPanel',
        'toggleCollectionPanelAction',
        'toggleCommentPanel',
        'toggleEvalMode',
        'toggleMatchPanel',
        'toggleMetadataPanel',
        'togglePipcount',
        'toggleSearchPanel',
        'toggleStatsPanel',
        'toggleTournamentPanel',
        'toggleTranscriptionPanel',
        'updatePosition'
    ])
);
const {
    copyPosition,
    copyBoardImage,
    pastePosition,
    deletePosition,
    firstPosition,
    lastPosition,
    nextPosition,
    previousPosition,
    pagePosition,
    saveCurrentPosition,
    updatePosition,
    loadRandomPosition,
    toggleMatchPanel,
    toggleStatsPanel,
    toggleTournamentPanel
} = fns;

const { handleKeyDown } = await import('../services/keyboardService.js');
const { MODAL, activeModal, activeTabStore, showCommandInputStore, statusBarModeStore } = await import('../stores/uiStore.js');
const { selectedMoveStore } = await import('../stores/analysisStore.js');
const { get } = await import('svelte/store');
const { ankiAnswerShownStore, ankiReviewActionStore, ankiViewModeStore } = await import('../stores/ankiStore.js');
const { analysisChallengeStore, toggleAnalysisChallenge } = await import('../stores/analysisChallengeStore.js');
const { transcriptionHistoryActionStore } = await import('../stores/transcriptionStore.js');

// The analysis panel focuses itself when it opens, so its focus branch in the
// global dispatcher is what the user hits first. That branch withheld every
// non-Ctrl key it did not recognise as navigation — including Space, which
// opens the command line, and '?', which opens help. Both are the app-wide
// escape hatches panelKeyGuard() guarantees from every other panel; the
// analysis panel is the one place they went missing.
describe('analysis panel focus', () => {
    function press(/** @type {KeyboardEventInit} */ init) {
        const event = new KeyboardEvent('keydown', { cancelable: true, bubbles: true, ...init });
        handleKeyDown(event);
        return event;
    }

    describe('global shortcuts with the analysis panel focused', () => {
        beforeEach(() => {
            vi.clearAllMocks();
            activeTabStore.set('matches');
            showCommandInputStore.set(false);
            activeModal.set(null);
            selectedMoveStore.set(null);
            document.body.innerHTML = '<section class="analysis-panel" id="analysisPanel" tabindex="-1"></section>';
            must(document.getElementById('analysisPanel')).focus();
        });

        afterEach(() => {
            showCommandInputStore.set(false);
            activeModal.set(null);
            selectedMoveStore.set(null);
            document.body.innerHTML = '';
        });

        test('Space opens the command line', () => {
            press({ key: ' ', code: 'Space' });
            expect(get(showCommandInputStore)).toBe(true);
        });

        test('Space still opens the command line while a move is selected', () => {
            selectedMoveStore.set('24/23 13/11');
            press({ key: ' ', code: 'Space' });
            expect(get(showCommandInputStore)).toBe(true);
        });

        test("'?' opens the help modal", () => {
            press({ key: '?' });
            expect(get(activeModal)).toBe(MODAL.HELP);
        });

        test("'r' loads a random position, Shift+R does not", async () => {
            press({ key: 'r' });
            expect(loadRandomPosition).toHaveBeenCalledTimes(1);
            press({ key: 'R', shiftKey: true });
            expect(loadRandomPosition).toHaveBeenCalledTimes(1);
        });
    });
});

/**
 * Space reveals a review card's answer.
 *
 * Space opens the command line everywhere else in the app; the review guard
 * returns before that branch, so inside a review it was dead and is now the
 * reveal (ADR-0025 rule 3). It deliberately gets no second meaning once the
 * answer is shown — real Anki grades "Good" on the second press, and a
 * mistaken grade durably pollutes the FSRS schedule.
 */
describe('Anki review', () => {
    function press(/** @type {KeyboardEventInit} */ init) {
        const event = new KeyboardEvent('keydown', { cancelable: true, bubbles: true, ...init });
        handleKeyDown(event);
        return event;
    }

    beforeEach(() => {
        activeModal.set(null);
        showCommandInputStore.set(false);
        ankiAnswerShownStore.set(false);
        ankiReviewActionStore.set(null);
    });

    describe('Space during an Anki review', () => {
        beforeEach(() => {
            activeTabStore.set('anki');
            ankiViewModeStore.set('review');
        });

        test('reveals the answer instead of opening the command line', () => {
            const event = press({ code: 'Space', key: ' ' });
            expect(get(ankiAnswerShownStore)).toBe(true);
            expect(get(showCommandInputStore)).toBe(false);
            expect(event.defaultPrevented).toBe(true);
        });

        test('pressing it again does not grade the card', () => {
            press({ code: 'Space', key: ' ' });
            press({ code: 'Space', key: ' ' });
            expect(get(ankiReviewActionStore)).toBeNull();
            expect(get(ankiAnswerShownStore)).toBe(true);
        });

        test('the grading keys still work with the answer hidden', () => {
            press({ code: 'Digit1', key: '1' });
            expect(get(ankiReviewActionStore)).toBe(1);
            expect(get(ankiAnswerShownStore)).toBe(false);
        });
    });

    describe('Space outside a review', () => {
        test('still opens the command line on the Anki tab, deck list showing', () => {
            activeTabStore.set('anki');
            ankiViewModeStore.set('list');
            press({ code: 'Space', key: ' ' });
            expect(get(ankiAnswerShownStore)).toBe(false);
            expect(get(showCommandInputStore)).toBe(true);
        });

        test('a review left open on another tab does not capture Space', () => {
            activeTabStore.set('analysis');
            ankiViewModeStore.set('review');
            press({ code: 'Space', key: ' ' });
            expect(get(ankiAnswerShownStore)).toBe(false);
            expect(get(showCommandInputStore)).toBe(true);
        });
    });
});

// j/k browse positions from anywhere but a panel that walks its own rows. The challenge hides
// the Analysis panel's rows, so a move selected there must not keep them for an invisible list.
describe('challenge navigation', () => {
    /** @param {string} key */
    function press(key) {
        const event = new KeyboardEvent('keydown', { key, cancelable: true, bubbles: true });
        handleKeyDown(event);
        return event;
    }

    describe.each([
        ['challenge off', false],
        ['challenge on', true]
    ])('j/k browse positions, %s', (_label, challenge) => {
        beforeEach(() => {
            vi.clearAllMocks();
            activeTabStore.set('analysis');
            activeModal.set(null);
            selectedMoveStore.set(null);
            analysisChallengeStore.set(false);
            document.body.innerHTML = '<section class="analysis-panel" id="analysisPanel" tabindex="-1"></section><div id="elsewhere" tabindex="-1"></div>';
        });

        afterEach(() => {
            selectedMoveStore.set(null);
            analysisChallengeStore.set(false);
            document.body.innerHTML = '';
        });

        test.each([
            ['focused', 'analysisPanel'],
            ['not focused', 'elsewhere']
        ])('Analysis panel %s', (_f, focusId) => {
            if (challenge) toggleAnalysisChallenge();
            document.getElementById(focusId)?.focus();
            press('j');
            press('k');
            expect(nextPosition).toHaveBeenCalledTimes(1);
            expect(previousPosition).toHaveBeenCalledTimes(1);
        });

        test.each([
            ['focused', 'analysisPanel'],
            ['not focused', 'elsewhere']
        ])('a move selected before, Analysis panel %s', (_f, focusId) => {
            selectedMoveStore.set('24/23 13/11');
            if (challenge) toggleAnalysisChallenge();
            document.getElementById(focusId)?.focus();
            press('j');
            press('k');
            // Unmasked, the selection walks the visible list; masked, there is no list to walk.
            expect(nextPosition).toHaveBeenCalledTimes(challenge ? 1 : 0);
            expect(previousPosition).toHaveBeenCalledTimes(challenge ? 1 : 0);
        });
    });

    describe('m with the Analysis panel focused', () => {
        afterEach(() => {
            analysisChallengeStore.set(false);
            document.body.innerHTML = '';
        });

        test('toggles the challenge', () => {
            analysisChallengeStore.set(false);
            activeModal.set(null);
            document.body.innerHTML = '<section class="analysis-panel" id="analysisPanel" tabindex="-1"></section>';
            document.getElementById('analysisPanel')?.focus();
            press('m');
            expect(get(analysisChallengeStore)).toBe(true);
            press('m');
            expect(get(analysisChallengeStore)).toBe(false);
        });
    });
});

// Un menu contextuel ouvert garde les flèches : elles passent d'une entrée à l'autre, jamais
// à la position du plateau cachée derrière.
describe('arrows and the context menu', () => {
    describe('flèches et menu contextuel', () => {
        beforeEach(() => {
            vi.clearAllMocks();
            activeTabStore.set('matches');
            document.body.innerHTML = '';
        });
        afterEach(() => {
            document.body.innerHTML = '';
        });

        const press = (/** @type {string} */ key) => handleKeyDown(new KeyboardEvent('keydown', { key, code: key, cancelable: true, bubbles: true }));

        test('sans menu, la flèche droite parcourt le plateau', () => {
            press('ArrowRight');
            expect(nextPosition).toHaveBeenCalled();
        });

        test('avec un menu ouvert, elle ne le parcourt pas', () => {
            document.body.innerHTML = '<div class="context-menu" role="menu"><button>x</button></div>';
            press('ArrowRight');
            expect(nextPosition).not.toHaveBeenCalled();
        });
    });
});

// #443 a retiré CTRL-MAJ-D (doublon de CTRL-Y) ; la branche CTRL-D, qui n'exclut pas MAJ,
// l'a alors reçu et ouvrait Stats. CTRL-MAJ-D ne fait plus rien.
describe('CTRL-D and CTRL-SHIFT-D', () => {
    function ctrl(/** @type {string} */ key, extra = {}) {
        const event = new KeyboardEvent('keydown', { key, code: `Key${key.toUpperCase()}`, ctrlKey: true, cancelable: true, bubbles: true, ...extra });
        handleKeyDown(event);
        return event;
    }

    describe('CTRL-D et CTRL-MAJ-D', () => {
        beforeEach(() => {
            vi.clearAllMocks();
            document.body.innerHTML = '';
        });

        test('CTRL-D ouvre Stats', () => {
            ctrl('d');
            expect(toggleStatsPanel).toHaveBeenCalledTimes(1);
        });

        test('CTRL-MAJ-D n’ouvre pas Stats', () => {
            ctrl('D', { shiftKey: true });
            expect(toggleStatsPanel).not.toHaveBeenCalled();
            expect(toggleTournamentPanel).not.toHaveBeenCalled();
        });
    });
});

// #399: CTRL-S saves the Eval panel's board as it saves the Search panel's.
// The save is decided by saveScratchBoard() on the mode; what must not happen
// here is a key scope withholding the combo while focus is inside the Eval
// panel — on its own add button, for instance, right after a click.
describe('CTRL-S on the Eval tab', () => {
    function ctrl(/** @type {string} */ key) {
        const event = new KeyboardEvent('keydown', { key, code: `Key${key.toUpperCase()}`, ctrlKey: true, cancelable: true, bubbles: true });
        handleKeyDown(event);
        return event;
    }

    describe('CTRL-S on the Eval tab (#399)', () => {
        beforeEach(() => {
            vi.clearAllMocks();
            activeTabStore.set('eval');
            statusBarModeStore.set('EVAL');
            document.body.innerHTML = '<section class="eval-panel" tabindex="-1"><div class="badges-strip"><button class="add-position">+</button></div></section>';
        });
        afterEach(() => {
            document.body.innerHTML = '';
            activeTabStore.set('matches');
            statusBarModeStore.set('NORMAL');
        });

        test('reaches the save with focus on the board', () => {
            ctrl('s');
            expect(saveCurrentPosition).toHaveBeenCalledTimes(1);
        });

        test('reaches the save with focus inside the Eval panel', () => {
            /** @type {HTMLElement} */ (document.querySelector('.add-position')).focus();
            ctrl('s');
            expect(saveCurrentPosition).toHaveBeenCalledTimes(1);
            expect(updatePosition).not.toHaveBeenCalled();
        });
    });
});

// Home / End go to the first / last position; PageUp / PageDown jump a page
// (positionNavigation.pagePosition) instead of going to the ends.
describe('Home, End, PageUp, PageDown', () => {
    function press(/** @type {string} */ key) {
        const event = new KeyboardEvent('keydown', { key, code: key, cancelable: true, bubbles: true });
        handleKeyDown(event);
        return event;
    }

    describe('position-list keys', () => {
        beforeEach(() => {
            vi.clearAllMocks();
            document.body.innerHTML = '';
        });

        test('Home and End reach the ends', () => {
            press('Home');
            expect(firstPosition).toHaveBeenCalledTimes(1);
            press('End');
            expect(lastPosition).toHaveBeenCalledTimes(1);
            expect(pagePosition).not.toHaveBeenCalled();
        });

        test('PageUp and PageDown page through the list', () => {
            press('PageUp');
            press('PageDown');
            expect(pagePosition.mock.calls).toEqual([[-1], [1]]);
            expect(firstPosition).not.toHaveBeenCalled();
            expect(lastPosition).not.toHaveBeenCalled();
        });

        test('in a text field Home/End stay the field’s', () => {
            const input = document.createElement('input');
            document.body.appendChild(input);
            input.focus();
            press('Home');
            expect(firstPosition).not.toHaveBeenCalled();
        });
    });
});

// #204: bare Tab used to be hijacked into "open the search panel"
// unconditionally, everywhere in the app — standard keyboard focus
// navigation (moving between buttons, links, form fields) did not exist.
// It must now only do that while focus sits on the board itself (nothing
// inside `.scrollable-content` is a real focus target, so in practice this
// means focus is on <body> — the default state — or, if ever given one, on
// something inside the board container). Once focus has moved to any other
// real element, Tab must be left alone so the browser's native focus
// advancement can run.
//
// Ctrl-Tab is a separate case: not a focus-navigation combo, so it stays a
// global toggle regardless of focus — and #202's "show/hide" fix (toggling
// back when the tab is already open) had missed it, since it isn't dispatched
// through the letter() helper the other seven Ctrl+letter toggles share.
describe('Tab and Ctrl-Tab', () => {
    function tab(extra = {}) {
        const event = new KeyboardEvent('keydown', { key: 'Tab', code: 'Tab', cancelable: true, bubbles: true, ...extra });
        handleKeyDown(event);
        return event;
    }

    describe('bare Tab only opens the search panel while focus is on the board (#204)', () => {
        beforeEach(() => {
            vi.clearAllMocks();
            activeTabStore.set('matches');
            document.body.innerHTML = '';
        });
        afterEach(() => {
            document.body.innerHTML = '';
        });

        test('nothing focused (document.body, the default state) — Tab opens the search panel', () => {
            expect(document.activeElement).toBe(document.body);
            const event = tab();
            expect(get(activeTabStore)).toBe('search');
            expect(event.defaultPrevented).toBe(true);
        });

        test('focus inside .scrollable-content — Tab still opens the search panel', () => {
            document.body.innerHTML = '<div class="scrollable-content"><div id="in-board" tabindex="0"></div></div>';
            must(document.getElementById('in-board')).focus();
            const event = tab();
            expect(get(activeTabStore)).toBe('search');
            expect(event.defaultPrevented).toBe(true);
        });

        // #435 : la page Direction remplace le plateau DANS .scrollable-content ; Tab y passait
        // du score A au score B en ouvrant la Recherche, et la page disparaissait.
        test('focus in a field of the Direction page — Tab moves focus normally', () => {
            activeTabStore.set('tournaments');
            document.body.innerHTML = '<div class="scrollable-content"><div class="direction-view"><input id="score-a" /><input id="score-b" /></div></div>';
            must(document.getElementById('score-a')).focus();
            const event = tab();
            expect(get(activeTabStore)).toBe('tournaments');
            expect(event.defaultPrevented).toBe(false);
        });

        test('focus on an unrelated button — Tab is left alone for native focus navigation', () => {
            document.body.innerHTML = '<button id="toolbar-btn">Toolbar</button>';
            must(document.getElementById('toolbar-btn')).focus();
            const event = tab();
            expect(get(activeTabStore)).toBe('matches');
            expect(event.defaultPrevented).toBe(false);
        });

        test('focus inside the comment panel textarea — Tab moves focus normally, not to the search tab', () => {
            activeTabStore.set('comments');
            document.body.innerHTML = '<div class="comment-panel"><textarea id="commentTextArea"></textarea><button id="next-field"></button></div>';
            must(document.getElementById('commentTextArea')).focus();
            const event = tab();
            expect(get(activeTabStore)).toBe('comments');
            expect(event.defaultPrevented).toBe(false);
        });
    });

    describe('Ctrl-Tab toggles the matches panel like the other seven Ctrl+letter toggles', () => {
        beforeEach(() => {
            vi.clearAllMocks();
            activeTabStore.set('matches');
            document.body.innerHTML = '';
        });

        test('calls toggleMatchPanel() — not the pre-#202 plain activeTabStore.set()', () => {
            const event = tab({ ctrlKey: true });
            expect(toggleMatchPanel).toHaveBeenCalledTimes(1);
            expect(event.defaultPrevented).toBe(true);
        });

        test('fires regardless of where focus is (unlike bare Tab)', () => {
            document.body.innerHTML = '<button id="toolbar-btn">Toolbar</button>';
            must(document.getElementById('toolbar-btn')).focus();
            const event = tab({ ctrlKey: true });
            expect(toggleMatchPanel).toHaveBeenCalledTimes(1);
            expect(event.defaultPrevented).toBe(true);
        });
    });
});

// While focus is in an editable field, the clipboard/selection/undo combos
// belong to the field, not to the board. The trap this locks: the comment panel
// binds nothing itself, so Ctrl-C in the comment textarea reached the global
// dispatcher, copied the *position* instead of the selected text, and the panel
// guard preventDefault()-ed every Ctrl combo on top — leaving the user unable to
// copy, cut, select all or undo anything they had just typed. Worse, Ctrl-Delete
// (delete word) fell through to deletePosition().
describe('Ctrl shortcuts and text fields', () => {
    /** Dispatch a Ctrl-combo and report whether the WebView default survived. */
    function ctrl(/** @type {string} */ key, extra = {}) {
        const event = new KeyboardEvent('keydown', { key, ctrlKey: true, cancelable: true, bubbles: true, ...extra });
        handleKeyDown(event);
        return { defaultPrevented: event.defaultPrevented };
    }

    describe('keyboard shortcuts while editing text', () => {
        let textarea;

        beforeEach(() => {
            vi.clearAllMocks();
            // The comment panel is open, which is what used to arm the blanket
            // preventDefault() on every Ctrl combo.
            activeTabStore.set('comments');
            document.body.innerHTML = '<div class="comment-panel"><textarea id="commentTextArea"></textarea></div>';
            textarea = document.getElementById('commentTextArea');
            must(textarea).focus();
        });

        afterEach(() => {
            activeTabStore.set('matches');
            document.body.innerHTML = '';
        });

        test('Ctrl-C copies the selected text, not the position', () => {
            const { defaultPrevented } = ctrl('c');
            expect(copyPosition).not.toHaveBeenCalled();
            expect(defaultPrevented).toBe(false);
        });

        test('Ctrl-V pastes into the field, not a position into the database', () => {
            const { defaultPrevented } = ctrl('v');
            expect(pastePosition).not.toHaveBeenCalled();
            expect(defaultPrevented).toBe(false);
        });

        test('Ctrl-X cuts the selection instead of copying the board image', () => {
            const { defaultPrevented } = ctrl('x');
            expect(copyBoardImage).not.toHaveBeenCalled();
            expect(defaultPrevented).toBe(false);
        });

        test('Ctrl-A and Ctrl-Z reach the field', () => {
            expect(ctrl('a').defaultPrevented).toBe(false);
            expect(ctrl('z').defaultPrevented).toBe(false);
        });

        test('Ctrl-Delete deletes a word, never the position', () => {
            ctrl('Delete', { code: 'Delete' });
            expect(deletePosition).not.toHaveBeenCalled();
        });

        test('AZERTY and QWERTZ get the same rule — the character decides', () => {
            // On AZERTY the physical KeyW slot produces "z"; matching on event.code
            // would have missed the undo combo entirely.
            expect(ctrl('z', { code: 'KeyW' }).defaultPrevented).toBe(false);
        });

        test('non-editing Ctrl combos still act on the position', () => {
            ctrl('s');
            expect(saveCurrentPosition).toHaveBeenCalledTimes(1);
        });
    });

    describe('keyboard shortcuts with the board focused', () => {
        beforeEach(() => {
            vi.clearAllMocks();
            activeTabStore.set('matches');
            document.body.innerHTML = '<div id="board" tabindex="-1"></div>';
            must(document.getElementById('board')).focus();
        });

        afterEach(() => {
            document.body.innerHTML = '';
        });

        test('Ctrl-C still copies the position, and only the position', () => {
            const { defaultPrevented } = ctrl('c');
            expect(copyPosition).toHaveBeenCalledTimes(1);
            // The WebView's native copy would race the backend write for the clipboard.
            expect(defaultPrevented).toBe(true);
        });

        test('Ctrl-V still pastes a position', () => {
            ctrl('v');
            expect(pastePosition).toHaveBeenCalledTimes(1);
        });
    });
});

/**
 * CTRL-Z / CTRL-MAJ-Z sur le
 * brouillon de transcription.
 *
 * C'est la seule ligne d'ux.md §3 qui porte un CTRL, et elle est donc liée ICI
 * et pas dans le panneau : une combinaison CTRL est toujours globale
 * (`isAlwaysGlobal`), et ce fichier tient les deux moitiés de cette décision —
 * que le répartiteur pose bien le geste, et qu'un champ de saisie garde CTRL-Z
 * pour lui, où c'est l'annulation du WebView et pas celle du brouillon.
 */
describe('CTRL-Z and the transcription draft', () => {
    /**
     * @param {KeyboardEventInit} init
     * @param {EventTarget} [target]
     */
    function press(init, target) {
        const event = new KeyboardEvent('keydown', { cancelable: true, bubbles: true, ...init });
        if (target) target.dispatchEvent(event);
        else handleKeyDown(event);
        return event;
    }

    beforeEach(() => {
        activeModal.set(null);
        transcriptionHistoryActionStore.set(null);
    });

    describe('CTRL-Z et CTRL-MAJ-Z', () => {
        test('CTRL-Z demande une annulation', () => {
            const event = press({ key: 'z', code: 'KeyZ', ctrlKey: true });
            expect(get(transcriptionHistoryActionStore)).toBe('undo');
            expect(event.defaultPrevented).toBe(true);
        });

        test('CTRL-MAJ-Z demande un rétablissement — et passe AVANT la branche CTRL-Z', () => {
            press({ key: 'z', code: 'KeyZ', ctrlKey: true, shiftKey: true });
            expect(get(transcriptionHistoryActionStore)).toBe('redo');
        });

        test('sans brouillon ouvert le geste est simplement posé : c’est le panneau qui décide', () => {
            // Rien ici ne connaît le brouillon, et c'est voulu — le répartiteur ne
            // touche pas à la base, il pose une demande que le panneau sert ou non.
            press({ key: 'z', code: 'KeyZ', ctrlKey: true });
            expect(get(transcriptionHistoryActionStore)).toBe('undo');
        });
    });

    describe('un champ de saisie garde CTRL-Z', () => {
        /** @type {HTMLInputElement} */
        let field;

        beforeEach(() => {
            field = document.createElement('input');
            document.body.appendChild(field);
            field.focus();
        });

        afterEach(() => {
            field.remove();
        });

        test('l’annulation du champ n’est pas celle du brouillon', () => {
            const event = new KeyboardEvent('keydown', { key: 'z', code: 'KeyZ', ctrlKey: true, cancelable: true });
            Object.defineProperty(event, 'target', { value: field });
            handleKeyDown(event);
            expect(get(transcriptionHistoryActionStore)).toBeNull();
            // Rien n'est empêché : le WebView fait son propre défaire.
            expect(event.defaultPrevented).toBe(false);
        });
    });
});

beforeEach(() => vi.clearAllMocks());

describe('Escape in a text field', () => {
    test('blurs the field and keeps its value: the only keyboard way out of a form', () => {
        const field = document.createElement('input');
        field.value = '10';
        document.body.appendChild(field);
        field.focus();
        const event = new KeyboardEvent('keydown', { key: 'Escape', code: 'Escape', bubbles: true, cancelable: true });
        handleKeyDown(event);
        expect(document.activeElement).not.toBe(field);
        expect(field.value).toBe('10');
        field.remove();
    });
});
