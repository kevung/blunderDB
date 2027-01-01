/**
 * TranscriptionPanel.assist.test.js — les Propositions de l'assistant dans le panneau (ADR-0126).
 *
 * Le panneau les dessine avec leur état, compte les douteuses, va de l'une à l'autre, accepte ou
 * retire une Proposition ou toutes, et avertit à Terminer. Sans Proposition, ou l'interrupteur
 * absent, il est celui d'avant : même DOM, mêmes frappes.
 */

import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import { get } from 'svelte/store';

vi.mock('../services/confirmService.js', () => ({ confirmAction: vi.fn(), confirmModalStore: { subscribe: (/** @type {Function} */ run) => (run(null), () => {}) } }));
vi.mock('../../wailsjs/go/database/Database.js', () => ({
    TranscriptionCandidates: vi.fn().mockResolvedValue({}),
    ListTranscriptions: vi.fn().mockResolvedValue([]),
    CreateTranscription: vi.fn(),
    OpenTranscription: vi.fn(),
    ApplyTranscriptionGesture: vi.fn(),
    FinishTranscription: vi.fn().mockResolvedValue({ match_id: 7 }),
    AbandonTranscription: vi.fn(),
    EditMatchTranscription: vi.fn(),
    MatchTranscriptionLosses: vi.fn(),
    SuggestTranscriptionMatFilename: vi.fn(),
    ExportTranscriptionMAT: vi.fn(),
    PendingTranscriptionAnalysis: vi.fn().mockResolvedValue([]),
    TranscriptionMAT: vi.fn().mockResolvedValue('')
}));
/** @type {Map<string, Set<Function>>} */
const listeners = vi.hoisted(() => new Map());
vi.mock('../../wailsjs/runtime/runtime.js', async (original) => ({
    .../** @type {any} */ (await original()),
    EventsOn: (/** @type {string} */ name, /** @type {Function} */ cb) => {
        if (!listeners.has(name)) listeners.set(name, new Set());
        listeners.get(name)?.add(cb);
        return () => listeners.get(name)?.delete(cb);
    }
}));
vi.mock('../../wailsjs/go/gui/App.js', () => ({
    StartTranscriptionAssist: vi.fn().mockResolvedValue(undefined),
    CancelTranscriptionAssist: vi.fn().mockResolvedValue(undefined),
    LegalMoves: vi.fn().mockResolvedValue([]),
    PickTranscriptionVideo: vi.fn().mockResolvedValue(''),
    OpenExportMatDialog: vi.fn(),
    StartEngineMatchesBatch: vi.fn()
}));
vi.mock('../../wailsjs/go/main/Config.js', () => ({}));

import { ApplyTranscriptionGesture, FinishTranscription, TranscriptionCandidates } from '../../wailsjs/go/database/Database.js';
import { StartTranscriptionAssist, CancelTranscriptionAssist } from '../../wailsjs/go/gui/App.js';
import { confirmAction } from '../services/confirmService.js';
import TranscriptionPanel from '../components/TranscriptionPanel.svelte';
import {
    transcriptionStore,
    transcriptionKeyStore,
    clearTranscription,
    transcriptionAssistStore,
    setAssistOn,
    setAssistAvailable,
    transcriptionPriorStore,
    setPriorOn,
    transcriptionDecodingStore,
    transcriptionHistoryActionStore,
    transcriptionAssistRestStore
} from '../stores/transcriptionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { activeTabStore, statusBarModeStore } from '../stores/uiStore.js';
import { registerKeys } from '../services/keyDispatch.js';
import { blankPosition as POSITION, gestures } from './helpers/transcriptionPanel.js';
import { doubtfulFrom, assistCounts, firstUnsure } from '../services/transcriptionAssist.js';

/** @param {number} i @param {any} [assist] */
const action = (i, assist) => ({ side: i % 2, kind: 'unrecorded', dice: [3, 1], ...(assist ? { assist } : {}) });

// 0 typed, 1 sure, 2 check, 3 typed, 4 uncertain, 5 check.
const MIXED = [
    action(0),
    action(1, { state: 'sure', reason: 'Pions lus nettement' }),
    action(2, { state: 'check', reason: 'Deux lectures proches' }),
    action(3),
    action(4, { state: 'uncertain', reason: 'Plateau caché' }),
    action(5, { state: 'check', reason: 'Pion hors cadre' })
];

function annotated(/** @type {any[]} */ actions, cursor = 0) {
    return {
        document: { header: { match_length: 7, player1: 'Kévin', player2: 'Alice' }, actions, cursor },
        actions: actions.map((a, index) => ({
            index,
            side: a.side,
            kind: a.kind,
            before: POSITION(a.dice),
            has_position: true,
            notation: '???',
            game_index: 0,
            game_number: 1,
            score: [0, 0],
            move_number: index,
            inconsistencies: []
        })),
        games: [{ number: 1, initial_score: [0, 0], winner: -1, points_won: 0, crawford: false, finished: false, first: 0, last: actions.length - 1 }],
        entry: null,
        next: { expects: 'checker', side: 0, position: POSITION([0, 0]), crawford: false },
        score: [0, 0],
        cursor,
        ...reviewOf(actions)
    };
}

/** What the engine stops on: here, the doubtful Propositions, absent when there is none. */
function reviewOf(/** @type {any[]} */ actions) {
    const review = actions.flatMap(
        (a, index) => /** @type {any[]} */ (a.assist && a.assist.state !== 'sure' ? [{ index, reasons: ['doubtful'] }] : a.accepted === 'one' ? [{ index, done: true }] : [])
    );
    return review.length ? { review } : {};
}

async function settle(times = 10) {
    for (let i = 0; i < times; i++) {
        await tick();
        await Promise.resolve();
    }
}

/** The engine's answer to a gesture: the cursor moves, the rest stays; undo is always possible. */
function engine(/** @type {any[]} */ actions, start = 0) {
    let at = start;
    /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation((/** @type {any} */ _id, /** @type {any} */ g) => {
        if (g.Kind === 'cursor_to') at = Math.max(0, Math.min(actions.length, g.At));
        return Promise.resolve({ id: 1, annotated: annotated(actions, at), can_undo: true, can_redo: false });
    });
}

async function openedPanel(/** @type {any[]} */ actions, cursor = 0) {
    engine(actions, cursor);
    transcriptionStore.set({ id: 1, annotated: annotated(actions, cursor) });
    const rendered = render(TranscriptionPanel);
    await settle();
    document.getElementById('transcriptionPanel')?.focus();
    return rendered;
}

/** @param {string} key */
async function press(key, init = {}) {
    await fireEvent.keyDown(document.activeElement ?? document, { key, code: 'Key' + key.toUpperCase(), bubbles: true, cancelable: true, ...init });
    await settle();
}

const globalKeys = vi.fn();
/** @type {(() => void) | null} */
let unregisterGlobal = null;
const byId = (/** @type {string} */ id) => /** @type {HTMLElement} */ (document.querySelector(`[data-testid="${id}"]`));
const cells = () => [...document.querySelectorAll('.cell[data-index]')];

beforeEach(() => {
    vi.clearAllMocks();
    setAssistAvailable(true);
    localStorage.clear();
    setAssistOn(false);
    setPriorOn(true);
    listeners.clear();
    unregisterGlobal = registerKeys('global', globalKeys);
    databasePathStore.set('/tmp/test.db');
    activeTabStore.set('transcription');
    statusBarModeStore.set('TRANSCRIBE');
    /** @type {any} */ (confirmAction).mockResolvedValue(true);
});

afterEach(() => {
    transcriptionAssistRestStore.set(null);
    unregisterGlobal?.();
    cleanup();
    clearTranscription();
    statusBarModeStore.set('NORMAL');
    activeTabStore.set('position');
});

describe('the assistant off, or no Proposition: the panel as it always was', () => {
    const typed = [action(0), action(1), action(2)];

    /** The panel's DOM without the framework's anchors. */
    function dom(/** @type {HTMLElement} */ root) {
        const clone = /** @type {HTMLElement} */ (root.cloneNode(true));
        const walker = document.createTreeWalker(clone, NodeFilter.SHOW_COMMENT);
        /** @type {Node[]} */
        const comments = [];
        while (walker.nextNode()) comments.push(/** @type {Node} */ (walker.currentNode));
        comments.forEach((c) => c.parentNode?.removeChild(c));
        return clone.innerHTML.replace(/\s+/g, ' ');
    }

    test('the same DOM as with the vision cut, but for the switch itself', async () => {
        setAssistAvailable(false);
        const cut = await openedPanel(typed, 1);
        const cutDom = dom(cut.container);
        expect(cutDom).toContain('transcription-dice');
        cleanup();
        clearTranscription();

        setAssistAvailable(true);
        const on = await openedPanel(typed, 1);
        const toggle = byId('transcription-assist-toggle');
        expect(toggle).toBeTruthy();
        toggle.parentElement?.remove();
        expect(dom(on.container)).toBe(cutDom);
    });

    test('the same DOM, but for the status, with the switch on and no Proposition', async () => {
        const off = await openedPanel(typed, 1);
        const offDom = dom(off.container);
        cleanup();
        clearTranscription();
        setAssistOn(true);
        const on = await openedPanel(typed, 1);
        expect(byId('transcription-assist-toggle').getAttribute('aria-pressed')).toBe('true');
        byId('transcription-assist-toggle').setAttribute('aria-pressed', 'false');
        byId('transcription-assist-toggle').classList.remove('active');
        // The switch on says what reading a play needs, and nothing else changes.
        byId('assist-status').remove();
        expect(dom(on.container)).toBe(offDom);
    });

    test('no strip, no mark; the key u is not taken and goes on to the rest of the application', async () => {
        await openedPanel(typed, 1);
        expect(byId('assist-strip')).toBeNull();
        expect(document.querySelector('[data-assist]')).toBeNull();
        await press('u');
        await press('U', { shiftKey: true });
        expect(gestures()).toEqual([]);
        expect(globalKeys).toHaveBeenCalled();
    });
});

describe('the switch', () => {
    test('is on the bar, lights and goes out at any time, and is remembered', async () => {
        await openedPanel([action(0)]);
        const toggle = byId('transcription-assist-toggle');
        expect(toggle.getAttribute('aria-pressed')).toBe('false');
        await fireEvent.click(toggle);
        expect(get(transcriptionAssistStore)).toBe(true);
        expect(toggle.getAttribute('aria-pressed')).toBe('true');
        expect(localStorage.getItem('blunderdb.transcription.assistant')).toBe('on');
        await fireEvent.click(toggle);
        expect(get(transcriptionAssistStore)).toBe(false);
        expect(toggle.getAttribute('aria-pressed')).toBe('false');
    });

    test('does not exist when the vision is cut', async () => {
        setAssistAvailable(false);
        setAssistOn(true);
        await openedPanel([action(0)]);
        expect(byId('transcription-assist-toggle')).toBeNull();
    });

    test('on, the test injection proposes through assist_propose; off, it is not offered', async () => {
        await openedPanel([action(0)]);
        await fireEvent.click(byId('transcription-more-button'));
        expect(byId('transcription-more-menu').textContent).not.toMatch(/Propose|Proposer/);
        await press('Escape');
        setAssistOn(true);
        await settle();
        await fireEvent.click(byId('transcription-more-button'));
        const item = [...byId('transcription-more-menu').querySelectorAll('button, [role="menuitem"]')].find((e) => /Proposer|Propose/.test(e.textContent ?? ''));
        expect(item).toBeTruthy();
        await fireEvent.click(/** @type {Element} */ (item));
        await settle();
        const sent = gestures().find((g) => g.Kind === 'assist_propose');
        expect(sent.At).toBe(1);
        expect(sent.Actions).toHaveLength(5);
        expect(sent.Actions.every((/** @type {any} */ a) => a.assist && ['sure', 'check', 'uncertain'].includes(a.assist.state))).toBe(true);
    });
});

describe('the doubt is visible', () => {
    test('each Proposition shows its state by a mark and its reason in the tooltip; the user’s cells show none', async () => {
        await openedPanel(MIXED);
        const states = cells().map((c) => c.getAttribute('data-assist'));
        expect(states).toEqual([null, 'sure', 'check', null, 'uncertain', 'check']);
        const check = cells()[2];
        expect(check.querySelector('.assist-mark')?.textContent).toBe('◇');
        expect(check.getAttribute('title')).toMatch(/Deux lectures proches/);
        expect(cells()[1].querySelector('.assist-mark')?.textContent).toBe('○');
        expect(cells()[4].querySelector('.assist-mark')?.textContent).toBe('△');
        expect(cells()[0].querySelector('.assist-mark')).toBeNull();
    });

    test('a doubtful Proposition is graded by its chance of error, a sure one and one without a chance are not', async () => {
        await openedPanel([
            action(0, { state: 'sure', wrong: 0.03 }),
            action(1, { state: 'check', wrong: 0.1 }),
            action(2, { state: 'check', wrong: 0.3 }),
            action(3, { state: 'uncertain', wrong: 0.76 }),
            action(4, { state: 'uncertain', reason: 'gameEnd' }),
            action(5, { state: 'check', wrong: 0.003 })
        ]);
        expect(cells().map((c) => c.getAttribute('data-doubt'))).toEqual([null, '1', '2', '3', null, '1']);
        expect(cells().map((c) => c.querySelector('.assist-mark')?.textContent?.trim())).toEqual(['○', '◇', '◇', '▲', '△', '◇']);
        expect(cells()[3].getAttribute('title')).toMatch(/76\s?%/);
        expect(cells()[5].getAttribute('title')).toMatch(/<1\s?%/);
        expect(cells()[0].getAttribute('title')).not.toMatch(/%/);
    });

    test('the strip counts the Propositions and the doubtful ones', async () => {
        await openedPanel(MIXED);
        expect(byId('assist-proposals').textContent).toMatch(/4/);
        expect(byId('assist-doubtful').textContent).toMatch(/3/);
    });

    test('the doubtful count is clickable: it goes to the next doubtful, from the Cursor', async () => {
        await openedPanel(MIXED, 0);
        await fireEvent.click(byId('assist-doubtful'));
        await settle();
        expect(gestures()).toContainEqual({ Kind: 'cursor_to', At: 2, Hole: false });
    });

    test('two keys go to the next and the previous doubtful, wrapping around', async () => {
        await openedPanel(MIXED, 2);
        await press('u');
        expect(gestures().at(-1)).toMatchObject({ Kind: 'cursor_to', At: 4 });
        await press('U', { shiftKey: true });
        expect(gestures().at(-1)).toMatchObject({ Kind: 'cursor_to', At: 2 });
    });

    test('the Cursor on a Proposition says so in the mode badge', async () => {
        await openedPanel(MIXED, 2);
        expect(byId('transcription-mode').getAttribute('data-proposal')).toBe('check');
        cleanup();
        clearTranscription();
        await openedPanel(MIXED, 0);
        expect(byId('transcription-mode').hasAttribute('data-proposal')).toBe(false);
    });

    test('the keys are in the shortcut map of the vision', async () => {
        const { SHORTCUTS } = await import('../services/shortcutMap.js');
        expect(SHORTCUTS.transcription.keys).toEqual(expect.arrayContaining(['u', 'Shift+U']));
    });
});

describe('the plays the engine’s prior changed', () => {
    const prior = { state: 'check', reason: 'prior', seen: '13/10 6/5' };
    // 1 and 4 changed by the prior, 2 and 5 doubtful for another reason.
    const CHANGED = [action(0), action(1, prior), action(2, { state: 'check', reason: 'Deux lectures proches' }), action(3), action(4, prior), action(5, { state: 'uncertain', reason: 'gameEnd' })];

    test('each says both plays in the tooltip, a key of the engine is worded', async () => {
        await openedPanel(CHANGED);
        expect(cells()[1].getAttribute('data-assist')).toBe('check');
        expect(cells()[1].getAttribute('title')).toMatch(/\?\?\?.*13\/10 6\/5/);
        expect(cells()[5].getAttribute('title')).not.toMatch(/gameEnd/);
        expect(cells()[2].getAttribute('title')).toMatch(/Deux lectures proches/);
    });

    test('a roll the prior changed is told with the play that was seen', async () => {
        await openedPanel([action(0), action(1, { ...prior, seen: '22: 13/11 6/4(3)' })]);
        expect(cells()[1].getAttribute('title')).toMatch(/22: 13\/11 6\/4\(3\)/);
    });

    test('their count, clicked, keeps the walk to them; the doubtful count gives it back all', async () => {
        await openedPanel(CHANGED, 0);
        expect(byId('assist-doubtful').textContent).toMatch(/4/);
        expect(byId('assist-prior').textContent).toMatch(/2/);
        expect(byId('assist-prior').getAttribute('aria-pressed')).toBe('false');
        const at = async (/** @type {() => Promise<any>} */ go) => {
            await go();
            await settle();
            return gestures().at(-1).At;
        };
        expect(await at(() => fireEvent.click(byId('assist-prior')))).toBe(1);
        expect(byId('assist-prior').getAttribute('aria-pressed')).toBe('true');
        expect(await at(() => press('u'))).toBe(4);
        expect(await at(() => press('u'))).toBe(1);
        expect(await at(() => press('U', { shiftKey: true }))).toBe(4);
        expect(await at(() => fireEvent.click(byId('assist-next')))).toBe(1);
        expect(await at(() => fireEvent.click(byId('assist-doubtful')))).toBe(2);
        expect(byId('assist-prior').getAttribute('aria-pressed')).toBe('false');
        expect(await at(() => press('u'))).toBe(4);
        expect(await at(() => press('u'))).toBe(5);
    });

    test('the last one settled, the walk is that of all the doubtful again', async () => {
        await openedPanel(CHANGED, 0);
        await fireEvent.click(byId('assist-prior'));
        await settle();
        const left = CHANGED.map((a) => (a.assist?.reason === 'prior' ? { ...a, assist: undefined } : a));
        engine(left, 1);
        transcriptionStore.set({ id: 1, annotated: annotated(left, 1) });
        await settle();
        expect(byId('assist-prior')).toBeNull();
        await press('u');
        expect(gestures().at(-1).At).toBe(2);
    });

    test('another draft opened, its walk is that of all the doubtful', async () => {
        await openedPanel(CHANGED, 0);
        await fireEvent.click(byId('assist-prior'));
        await settle();
        transcriptionStore.set({ id: 2, annotated: annotated(CHANGED, 1) });
        engine(CHANGED, 1);
        await settle();
        expect(byId('assist-prior').getAttribute('aria-pressed')).toBe('false');
        await press('u');
        expect(gestures().at(-1).At).toBe(2);
    });

    test('no such play, no count of them', async () => {
        await openedPanel(MIXED);
        expect(byId('assist-prior')).toBeNull();
    });
});

describe('the setting of the engine’s prior', () => {
    const start = vi.mocked(StartTranscriptionAssist);
    const asked = () => start.mock.calls.map(([, body]) => JSON.parse(body)).map((r) => [r.at, r.noPrior]);
    const emit = (/** @type {any} */ batch) => listeners.get('transcription-assist:batch')?.forEach((cb) => cb({ tag: start.mock.calls.at(-1)?.[2], ...batch }));
    const typed = [action(0), action(1)];

    test('is on by default and kept on this machine', () => {
        expect(get(transcriptionPriorStore)).toBe(true);
        setPriorOn(false);
        expect(localStorage.getItem('blunderdb.transcription.enginePrior')).toBe('off');
    });

    test('changed, it stops the decoding under way and does it over from the anchor', async () => {
        setAssistOn(true);
        transcriptionDecodingStore.set({ id: 1, trace: {}, at: 2 });
        await openedPanel(typed, 2);
        expect(asked()).toEqual([[2, false]]);
        expect(CancelTranscriptionAssist).not.toHaveBeenCalled();
        setPriorOn(false);
        await settle();
        expect(CancelTranscriptionAssist).toHaveBeenCalledTimes(1);
        expect(asked()).toEqual([
            [2, false],
            [2, true]
        ]);
        emit({ at: 2, actions: [], done: true });
        await settle();
        expect(gestures()).toEqual([{ Kind: 'assist_propose', At: 2, Actions: [] }]);
        // Decoded whole: what is proposed stands until the setting changes again.
        setAssistOn(false);
        setAssistOn(true);
        await settle();
        expect(start).toHaveBeenCalledTimes(2);
        setPriorOn(true);
        await settle();
        expect(asked().at(-1)).toEqual([2, false]);
    });

    test('given back before the new decoding is done, it decodes again', async () => {
        setAssistOn(true);
        transcriptionDecodingStore.set({ id: 1, trace: {}, at: 2 });
        await openedPanel(typed, 2);
        emit({ at: 2, actions: [], done: true });
        await settle();
        // Done, the assistant turns itself off: the prior only matters once it is on again.
        setAssistOn(true);
        await settle();
        setPriorOn(false);
        await settle();
        setPriorOn(true);
        await settle();
        expect(asked().map(([, noPrior]) => noPrior)).toEqual([false, true, false]);
    });

    /** An engine whose document changes, a revision later, with each batch and each withdrawal. */
    function liveEngine(/** @type {any[]} */ actions) {
        let now = { id: 1, revision: 1, moved: '', annotated: annotated(actions, 0), can_undo: true, can_redo: false };
        /** @type {any[]} */
        const past = [];
        vi.mocked(ApplyTranscriptionGesture).mockImplementation(async (_id, /** @type {any} */ g) => {
            const held = now.annotated.document.actions;
            let next = held;
            if (g.Kind === 'assist_propose') next = [...held.slice(0, g.At), ...g.Actions];
            if (g.Kind === 'assist_withdraw') next = held.filter((a, i) => !(i >= g.At && i < g.To && a.assist));
            if (g.Kind === 'undo') next = past.pop() ?? held;
            else if (next !== held) past.push(held);
            if (next !== held) now = { ...now, moved: g.Kind === 'undo' ? 'assist_propose' : '', revision: now.revision + 1, annotated: annotated(next, 2) };
            return /** @type {any} */ (now);
        });
        transcriptionStore.set(now);
        return () => now.annotated.document.actions;
    }
    const check = (/** @type {number} */ i) => action(i, { state: 'check' });

    test('a batch come under the question of an exit is recorded once it is cancelled', async () => {
        setAssistOn(true);
        transcriptionDecodingStore.set({ id: 1, trace: {}, at: 2 });
        const held = liveEngine(typed);
        render(TranscriptionPanel);
        await settle();
        /** @type {(yes: boolean) => void} */
        let reply = () => {};
        vi.mocked(confirmAction).mockImplementationOnce(() => new Promise((r) => (reply = r)));
        const abandon = [...document.querySelectorAll('.danger-btn')].at(-1);
        await fireEvent.click(/** @type {Element} */ (abandon));
        await settle();
        expect(confirmAction).toHaveBeenCalledTimes(1);
        emit({ at: 2, actions: [check(2)], done: false });
        emit({ at: 3, actions: [check(3)], done: false });
        await settle();
        expect(held()).toHaveLength(2);
        reply(false);
        await settle(30);
        emit({ at: 4, actions: [], done: true });
        await settle(30);
        expect(held()).toHaveLength(4);
        expect(get(transcriptionDecodingStore)?.decoded).toBe(false);
        expect(start).toHaveBeenCalledTimes(1);
    });

    test.each([
        ['withdrawn', async () => void (await fireEvent.click(byId('assist-withdraw-all')))],
        ['undone', async () => transcriptionHistoryActionStore.set('undo')]
    ])('a batch %s under way, the decoding stops until a new request', async (_how, gesture) => {
        setAssistOn(true);
        transcriptionDecodingStore.set({ id: 1, trace: {}, at: 2 });
        const held = liveEngine(typed);
        render(TranscriptionPanel);
        await settle();
        emit({ at: 2, actions: [check(2), check(3)], done: false });
        await settle(30);
        expect(held()).toHaveLength(4);
        await gesture();
        await settle();
        expect(held()).toHaveLength(2);
        expect(get(transcriptionDecodingStore)?.stopped).toBe(true);
        // What the decoder still sends is not recorded, and nothing starts over of itself.
        emit({ at: 4, actions: [check(4)], done: false });
        await settle(30);
        await new Promise((resolve) => setTimeout(resolve, 1500));
        expect(held()).toHaveLength(2);
        expect(start).toHaveBeenCalledTimes(1);
        expect(get(transcriptionDecodingStore)?.decoded).toBeUndefined();
    });

    test('decodes nothing with the assistant off, for another draft, or the vision cut', async () => {
        transcriptionDecodingStore.set({ id: 1, trace: {}, at: 2 });
        await openedPanel(typed, 2);
        setPriorOn(false);
        await settle();
        setAssistOn(true);
        transcriptionDecodingStore.set({ id: 9, trace: {}, at: 2 });
        await settle();
        start.mockClear();
        setPriorOn(true);
        await settle();
        expect(start).not.toHaveBeenCalled();
        cleanup();
        setAssistAvailable(false);
        transcriptionDecodingStore.set({ id: 1, trace: {}, at: 2 });
        await openedPanel(typed, 2);
        expect(start).not.toHaveBeenCalled();
    });

    test('closing the draft stops the decoding', async () => {
        setAssistOn(true);
        transcriptionDecodingStore.set({ id: 1, trace: {}, at: 2 });
        await openedPanel(typed, 2);
        clearTranscription();
        await settle();
        expect(CancelTranscriptionAssist).toHaveBeenCalledTimes(1);
        expect(get(transcriptionDecodingStore)).toBeNull();
    });
});

describe('accepting and withdrawing', () => {
    test('accept up to here stops before the first Proposition not sure and leads to it', async () => {
        await openedPanel(MIXED, 2);
        await fireEvent.click(byId('assist-accept-upto'));
        await settle();
        const unsure = firstUnsure(get(transcriptionStore)?.annotated);
        expect(gestures()).toContainEqual({ Kind: 'assist_accept', To: unsure });
        expect(gestures()).not.toContainEqual({ Kind: 'assist_accept', To: 3 });
        expect(get(transcriptionStore)?.annotated?.cursor).toBe(unsure);
    });

    test('withdraw all: one gesture over the whole document, nothing else sent', async () => {
        await openedPanel(MIXED, 0);
        await fireEvent.click(byId('assist-withdraw-all'));
        await settle();
        expect(gestures()).toEqual([{ Kind: 'assist_withdraw', At: 0, To: MIXED.length }]);
    });

    test('one Proposition: Accept validates it as it stands, Withdraw removes that one alone', async () => {
        await openedPanel(MIXED, 2);
        await fireEvent.click(byId('assist-withdraw-one'));
        await settle();
        expect(gestures()).toContainEqual({ Kind: 'assist_withdraw', At: 2, To: 3 });
        await fireEvent.click(byId('assist-accept-one'));
        await settle();
        expect(gestures().at(-1)).toEqual({ Kind: 'validate' });
    });

    test.each(['assist-withdraw-one', 'assist-withdraw-all'])('%s: the keyboard goes to what the Cursor is on now', async (button) => {
        await openedPanel(MIXED, 2);
        const typed = annotated([action(0), { side: 1, kind: 'checker', dice: [5, 2] }], 1);
        /** @type {any} */ (ApplyTranscriptionGesture).mockResolvedValueOnce({ id: 1, annotated: typed });
        /** @type {any} */ (TranscriptionCandidates).mockResolvedValueOnce({ candidates: [{ index: 0, notation: '???', steps: [] }] });
        await fireEvent.click(byId(button));
        await settle(20);
        expect(get(transcriptionKeyStore)).toMatchObject({ phase: 'roll', dice: [5, 2], selected: 0 });
    });

    test('the buttons on one Proposition are absent when the Cursor is on a typed action', async () => {
        await openedPanel(MIXED, 0);
        expect(byId('assist-accept-one')).toBeNull();
        expect(byId('assist-withdraw-one')).toBeNull();
    });

    test('Ctrl+Z after a batch asks the engine to undo, like any gesture', async () => {
        await openedPanel(MIXED, 0);
        await fireEvent.click(byId('assist-withdraw-all'));
        await settle();
        transcriptionHistoryActionStore.set('undo');
        await settle();
        expect(gestures().at(-1)).toEqual({ Kind: 'undo' });
    });
});

describe('Terminer', () => {
    const finish = () => /** @type {HTMLElement} */ (document.querySelector('.bar-exit .primary-btn'));

    test('warns of the Propositions nobody has reviewed, with their count, and leaves the choice', async () => {
        await openedPanel(MIXED, 0);
        /** @type {any} */ (confirmAction).mockResolvedValueOnce(false);
        await fireEvent.click(finish());
        await settle();
        const message = /** @type {any} */ (confirmAction).mock.calls[0][0];
        expect(message).toMatch(/4/);
        expect(message).toMatch(/3/);
        expect(FinishTranscription).not.toHaveBeenCalled();

        await fireEvent.click(finish());
        await settle();
        expect(FinishTranscription).toHaveBeenCalledWith(1);
    });

    test('says nothing without a Proposition', async () => {
        await openedPanel([action(0), action(1)], 0);
        await fireEvent.click(finish());
        await settle();
        expect(confirmAction).not.toHaveBeenCalled();
        expect(FinishTranscription).toHaveBeenCalled();
    });
});

describe('the pure helpers', () => {
    test('counts and the walk between doubtful Propositions', () => {
        const ann = annotated(MIXED);
        expect(assistCounts(ann)).toEqual({ proposals: 4, doubtful: 3, prior: 0 });
        expect(doubtfulFrom(ann, 0, 1)).toBe(2);
        expect(doubtfulFrom(ann, 5, 1)).toBe(2);
        expect(doubtfulFrom(ann, 2, -1)).toBe(5);
        expect(doubtfulFrom(annotated([action(0)]), 0, 1)).toBeNull();
    });
});

describe('the review by exception', () => {
    /** The engine: Enter on a Proposition accepts it on its own and moves on, as transcript.validate does. */
    function reviewingEngine(/** @type {any[]} */ start, cursor = 0) {
        let actions = start.map((a) => ({ ...a }));
        let at = cursor;
        /** @type {any} */ (ApplyTranscriptionGesture).mockImplementation((/** @type {any} */ _id, /** @type {any} */ g) => {
            if (g.Kind === 'cursor_to') at = Math.max(0, Math.min(actions.length, g.At));
            if (g.Kind === 'validate' && actions[at]?.assist) {
                actions = actions.map((a, i) => (i === at ? { ...a, assist: undefined, accepted: 'one' } : a));
                at++;
            }
            if (g.Kind === 'assist_accept') actions = actions.map((a, i) => (i < g.To && a.assist ? { ...a, assist: undefined, accepted: 'bulk' } : a));
            return Promise.resolve({ id: 1, annotated: onEntry(annotated(actions, at)), can_undo: true, can_redo: false });
        });
    }

    /** The engine loads the Action under the Cursor to retype it in place. @param {any} ann */
    function onEntry(ann) {
        const a = ann.document.actions[ann.cursor];
        return a ? { ...ann, entry: { at: ann.cursor, replacing: true, side: a.side, dice: a.dice, ...(a.assist ? { assist: a.assist } : {}) } } : ann;
    }

    test('the strip says where the Cursor is among the stops; the count, clicked, goes to the next', async () => {
        await openedPanel(MIXED, 0);
        expect(byId('review-progress').textContent?.trim()).toBe('– / 3');
        await fireEvent.click(byId('review-progress'));
        await settle();
        expect(gestures().at(-1)).toMatchObject({ Kind: 'cursor_to', At: 2 });
        expect(byId('review-progress').textContent?.trim()).toBe('1 / 3');
        expect(byId('review-move').textContent).toContain('◇');
    });

    test('Enter confirms the stop and goes on to the next one to check; the one confirmed keeps its rank', async () => {
        reviewingEngine(MIXED, 0);
        /** @type {any} */ (TranscriptionCandidates).mockResolvedValue({ candidates: [{ index: 0, notation: '???', steps: [] }] });
        transcriptionStore.set({ id: 1, annotated: onEntry(annotated(MIXED, 0)) });
        render(TranscriptionPanel);
        await settle();
        document.getElementById('transcriptionPanel')?.focus();
        await press('u');
        await settle(20);
        expect(get(transcriptionStore)?.annotated?.cursor).toBe(2);
        await press('Enter');
        await settle(20);
        const sent = gestures();
        const validated = sent.findIndex((g) => g.Kind === 'validate');
        expect(validated).toBeGreaterThanOrEqual(0);
        expect(sent.slice(validated)).toContainEqual({ Kind: 'cursor_to', At: 4, Hole: false });
        expect(get(transcriptionStore)?.annotated?.cursor).toBe(4);
        expect(byId('review-progress').textContent?.trim()).toBe('2 / 3');
    });

    test('nothing left to check: the rest is offered in bulk, marked as the end of the review', async () => {
        const reviewed = MIXED.map((a) => (a.assist && a.assist.state !== 'sure' ? { ...a, assist: undefined, accepted: 'one' } : a));
        reviewingEngine(reviewed, 0);
        transcriptionStore.set({ id: 1, annotated: annotated(reviewed, 0) });
        render(TranscriptionPanel);
        await settle();
        await fireEvent.click(byId('review-accept-rest'));
        await settle();
        expect(gestures()).toContainEqual({ Kind: 'assist_accept', To: MIXED.length, Reviewed: true });
    });

    test('a decoding under way: no bulk acceptance is offered', async () => {
        const reviewed = MIXED.map((a) => (a.assist && a.assist.state !== 'sure' ? { ...a, assist: undefined, accepted: 'one' } : a));
        reviewingEngine(reviewed, 0);
        transcriptionStore.set({ id: 1, annotated: annotated(reviewed, 0) });
        transcriptionDecodingStore.set(/** @type {any} */ ({ id: 1, at: 0 }));
        render(TranscriptionPanel);
        await settle();
        expect(byId('review-accept-rest')).toBeNull();
        transcriptionDecodingStore.set(null);
    });

    test('a doubt left, no bulk acceptance is offered', async () => {
        await openedPanel(MIXED, 0);
        expect(byId('review-accept-rest')).toBeNull();
    });
});
