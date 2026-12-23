import { describe, test, expect, vi, beforeEach } from 'vitest';
import { importServiceMocks } from './helpers/importServiceMocks.js';
import { get } from 'svelte/store';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

// A position pasted from XG records the side of XG's screen where its player on roll was drawn —
// XG writes its XGID from the player at the bottom of its screen, field 3 = -1 puts the player on
// roll at the top — and the board reads it whenever that position is on screen. The setting only
// chooses how it is drawn, and changing it redraws at once, both ways; a side chosen by hand
// (CTRL-HAUT / CTRL-BAS) holds for the session until the setting changes. A bare XGID (as
// blunderDB copies one) and a paste onto a scratch board record nothing.

const SaveIndividualPosition = vi.fn();
const ClipboardGetText = vi.fn();
const ParsePositionText = vi.fn();
const LooksLikePositionID = vi.fn(() => Promise.resolve(true));
const SetSourceMoverSide = vi.fn(() => Promise.resolve());

const mocks = importServiceMocks({
    GetGammonNetAutoAnalyze: vi.fn(() => Promise.resolve(false)),
    GetAnalysisSettings: vi.fn(() => Promise.resolve({ engine: 'gammonNet', level: '2-ply', pruneK: 12, candidates: 10 })),
    CountPositionsWithoutAnalysis: vi.fn(() => Promise.resolve(0)),
    SaveIndividualPosition,
    SetSourceMoverSide,
    ParsePositionText,
    ClipboardGetText,
    LooksLikePositionID,
    setStatusBarMessage: vi.fn()
});
vi.mock('../../wailsjs/go/gui/App.js', () => mocks.app);
vi.mock('../../wailsjs/go/main/Config.js', () => mocks.config);
vi.mock('../../wailsjs/go/database/Database.js', () => mocks.database);
vi.mock('../../wailsjs/runtime/runtime.js', () => mocks.runtime);
vi.mock('../services/databaseService.js', () => mocks.databaseService);
vi.mock('../services/positionService.js', () => mocks.positionService);
const { pastePosition, importIdentifier } = await import('../services/importService.js');
const { positionStore, clipboardPositionStore } = await import('../stores/positionStore.js');
const { databasePathStore } = await import('../stores/databaseStore.js');
const { statusBarModeStore } = await import('../stores/uiStore.js');
const { moverSideStore, moverSideChosenStore, chooseMoverSide, sourceMoverSideStore } = await import('../stores/boardOrientationStore.js');
const { moverSideShownStore } = await import('../stores/onRollSideStore.js');
const { pasteOrientationStore, setPasteOrientation } = await import('../services/pasteOrientationSetting.js');

function makePosition(overrides = {}) {
    return {
        id: 0,
        board: {
            points: Array(26)
                .fill(null)
                .map(() => ({ checkers: 0, color: -1 })),
            bearoff: [0, 0]
        },
        cube: { owner: -1, value: 0 },
        dice: [0, 0],
        score: [-1, -1],
        player_on_roll: 0,
        decision_type: 0,
        has_jacoby: 0,
        has_beaver: 0,
        ...overrides
    };
}

const XG_SIGNATURE = '\n\neXtreme Gammon Version: 2.19';
const O_ON_ROLL = 'XGID=-ABBBCBA------b---bbBcbbb-:0:0:-1:00:0:0:0:7:6\n\nO on roll, cube action' + XG_SIGNATURE;
const X_ON_ROLL = 'XGID=-b----E-C---eE---c-e----B-:0:0:1:65:0:0:0:0:10' + XG_SIGNATURE;
const BARE_O_ON_ROLL = 'XGID=-ABBBCBA------b---bbBcbbb-:0:0:-1:00:0:0:0:7:6';

/** @param {number} playerOnRoll the side the parser reads (XG's O = 1) */
function parsedOnRoll(playerOnRoll) {
    ParsePositionText.mockResolvedValue({ position: makePosition({ player_on_roll: playerOnRoll }), analysis: {}, comment: '' });
}

beforeEach(() => {
    vi.clearAllMocks();
    databasePathStore.set('/tmp/test.db');
    clipboardPositionStore.set(null);
    positionStore.set(makePosition());
    moverSideStore.set('bottom');
    moverSideChosenStore.set(false);
    sourceMoverSideStore.set(null);
    pasteOrientationStore.set('source');
    SaveIndividualPosition.mockResolvedValue({ id: 42, existed: false });
});

/** The library loads the saved position: what showImportedPosition leads to. */
const showSaved = () => positionStore.set(makePosition({ id: 42 }));

describe('NORMAL: an XG paste keeps XG’s orientation, for the pasted position only', () => {
    beforeEach(() => statusBarModeStore.set('NORMAL'));

    test('O on roll: the player on roll is drawn at the top, the preference is untouched', async () => {
        ClipboardGetText.mockResolvedValue(O_ON_ROLL);
        parsedOnRoll(1);

        await pastePosition();
        showSaved();

        expect(get(moverSideShownStore)).toBe('top');
        expect(get(moverSideStore), 'the preference').toBe('bottom');
    });

    test('X on roll with the preference at the top: bottom for this position, then the preference again', async () => {
        moverSideStore.set('top');
        ClipboardGetText.mockResolvedValue(X_ON_ROLL);
        parsedOnRoll(0);

        await pastePosition();
        showSaved();
        expect(get(moverSideShownStore)).toBe('bottom');

        positionStore.set(makePosition({ id: 43 }));
        expect(get(moverSideShownStore), 'navigating away').toBe('top');
        positionStore.set(makePosition({ id: 42 }));
        expect(get(moverSideShownStore), 'coming back draws it as XG did').toBe('bottom');
    });

    test('the side is recorded in the library whatever the setting, the last paste winning', async () => {
        pasteOrientationStore.set('mover_bottom');
        ClipboardGetText.mockResolvedValue(O_ON_ROLL);
        parsedOnRoll(1);
        await pastePosition();
        expect(SetSourceMoverSide).toHaveBeenLastCalledWith(42, 'top');

        ClipboardGetText.mockResolvedValue(X_ON_ROLL);
        parsedOnRoll(0);
        await pastePosition();
        expect(SetSourceMoverSide).toHaveBeenLastCalledWith(42, 'bottom');
        showSaved();
        pasteOrientationStore.set('source');
        expect(get(moverSideShownStore)).toBe('bottom');
    });

    test('another library falls back to the preference', async () => {
        ClipboardGetText.mockResolvedValue(O_ON_ROLL);
        parsedOnRoll(1);

        await pastePosition();
        showSaved();
        databasePathStore.set('/tmp/other.db');

        expect(get(moverSideShownStore)).toBe('bottom');
    });

    test('a bare XGID, as blunderDB copies one, leaves the preference', async () => {
        ClipboardGetText.mockResolvedValue(BARE_O_ON_ROLL);
        parsedOnRoll(1);

        await pastePosition();
        showSaved();

        expect(SaveIndividualPosition).toHaveBeenCalled();
        expect(get(sourceMoverSideStore)).toBeNull();
        expect(get(moverSideShownStore)).toBe('bottom');
    });
});

// The real text of an XG export: X (lowercase in the XGID, field 3 = -1) on roll, drawn at the
// top by XG, O at the bottom.
const ISSUE_TEXT = readFileSync(join(__dirname, '../../../pkg/blunderdb/parser/testdata/xg_checker_x_on_roll_top.txt'), 'utf8');

describe('NORMAL: the board loads the pasted position after the paste returns', () => {
    beforeEach(() => statusBarModeStore.set('NORMAL'));

    test('X on roll at the top in XG: drawn at the top once the board shows it, the position before keeps the preference', async () => {
        // The board keeps the store subscribed, as boardRedraw does.
        const seen = /** @type {string[]} */ ([]);
        const unsubscribe = moverSideShownStore.subscribe((side) => seen.push(side));
        ClipboardGetText.mockResolvedValue(ISSUE_TEXT);
        parsedOnRoll(1);

        await pastePosition();
        expect(get(moverSideShownStore), 'the previous position, still on screen').toBe('bottom');
        positionStore.set(makePosition({ id: 7 }));
        expect(get(moverSideShownStore), 'another position on the way').toBe('bottom');
        showSaved();
        expect(get(moverSideShownStore)).toBe('top');

        positionStore.set(makePosition({ id: 43 }));
        expect(get(moverSideShownStore), 'navigating away').toBe('bottom');
        expect(SetSourceMoverSide).toHaveBeenCalledWith(42, 'top');
        unsubscribe();
        expect(seen).toContain('top');
    });

    test('the setting "player on roll at the bottom" overrides the source, and a session preference at the top', async () => {
        pasteOrientationStore.set('mover_bottom');
        moverSideStore.set('top');
        ClipboardGetText.mockResolvedValue(ISSUE_TEXT);
        parsedOnRoll(1);

        await pastePosition();
        showSaved();

        expect(get(moverSideShownStore)).toBe('bottom');
        expect(get(moverSideStore), 'the preference').toBe('top');
    });
});

describe('the setting is a display choice, reversible on the position shown', () => {
    beforeEach(() => statusBarModeStore.set('NORMAL'));

    test('toggling the setting redraws the pasted position at once, both ways', async () => {
        ClipboardGetText.mockResolvedValue(O_ON_ROLL);
        parsedOnRoll(1);
        await pastePosition();
        showSaved();
        expect(get(moverSideShownStore)).toBe('top');

        setPasteOrientation('mover_bottom');
        expect(get(moverSideShownStore)).toBe('bottom');
        setPasteOrientation('source');
        expect(get(moverSideShownStore)).toBe('top');
    });

    test('a side chosen by hand holds for the session, until the setting changes', async () => {
        ClipboardGetText.mockResolvedValue(O_ON_ROLL);
        parsedOnRoll(1);
        await pastePosition();
        showSaved();

        chooseMoverSide('bottom');
        expect(get(moverSideShownStore), 'Ctrl+Down on the pasted position').toBe('bottom');
        positionStore.set(makePosition({ id: 43 }));
        positionStore.set(makePosition({ id: 42 }));
        expect(get(moverSideShownStore), 'still the choice on coming back').toBe('bottom');

        setPasteOrientation('source');
        expect(get(moverSideShownStore), 'the setting, chosen after, wins').toBe('top');
    });

    test('a position without a source orientation follows the preference whatever the setting', () => {
        positionStore.set(makePosition({ id: 43 }));
        moverSideStore.set('top');
        expect(get(moverSideShownStore)).toBe('top');
        setPasteOrientation('mover_bottom');
        expect(get(moverSideShownStore)).toBe('top');
    });
});

describe.each([['EDIT'], ['EVAL']])('%s: a paste onto the scratch board changes no hidden state', (mode) => {
    test('an O-on-roll XG text lands on the board, orientation stores untouched', async () => {
        statusBarModeStore.set(mode);
        ClipboardGetText.mockResolvedValue(O_ON_ROLL);
        parsedOnRoll(1);

        await pastePosition();

        expect(get(positionStore).player_on_roll, 'the board shows XG’s side on roll').toBe(1);
        expect(get(moverSideStore)).toBe('bottom');
        expect(get(sourceMoverSideStore)).toBeNull();
    });
});

describe('a source without an orientation of its own', () => {
    test('an OGID pasted in NORMAL leaves the orientation the user chose', async () => {
        statusBarModeStore.set('NORMAL');
        moverSideStore.set('top');
        ClipboardGetText.mockResolvedValue('4HPwATDgc/ABMA');
        parsedOnRoll(0);

        await pastePosition();
        showSaved();

        expect(SaveIndividualPosition).toHaveBeenCalled();
        expect(get(moverSideShownStore)).toBe('top');
    });

    test('a typed XGID (import XGID=…) leaves it too', async () => {
        statusBarModeStore.set('NORMAL');
        parsedOnRoll(1);

        await importIdentifier(BARE_O_ON_ROLL);
        showSaved();

        expect(get(moverSideShownStore)).toBe('bottom');
    });
});
