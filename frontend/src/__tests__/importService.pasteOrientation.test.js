import { describe, test, expect, vi, beforeEach } from 'vitest';
import { importServiceMocks } from './helpers/importServiceMocks.js';
import { get } from 'svelte/store';

// A pasted XG text is drawn as XG draws it: X at the bottom, O at the top. An O-on-roll paste
// puts its player on roll at the top, an X-on-roll paste at the bottom; a source with no
// orientation of its own (OGID, ArkID, GNUbg ID) leaves the one the user chose.

const SaveIndividualPosition = vi.fn();
const ClipboardGetText = vi.fn();
const ParsePositionText = vi.fn();
const LooksLikePositionID = vi.fn(() => Promise.resolve(true));

const mocks = importServiceMocks({
    GetGammonNetAutoAnalyze: vi.fn(() => Promise.resolve(false)),
    GetGammonNetAnalysisPly: vi.fn(() => Promise.resolve(2)),
    GetGammonNetPruneK: vi.fn(() => Promise.resolve(12)),
    CountPositionsWithoutAnalysis: vi.fn(() => Promise.resolve(0)),
    SaveIndividualPosition,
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
const { moverSideStore } = await import('../stores/boardOrientationStore.js');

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

const O_ON_ROLL = 'XGID=-ABBBCBA------b---bbBcbbb-:0:0:-1:00:0:0:0:7:6\n\nO on roll, cube action';
const X_ON_ROLL = 'XGID=-b----E-C---eE---c-e----B-:0:0:1:65:0:0:0:0:10';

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
    SaveIndividualPosition.mockResolvedValue({ id: 42, existed: false });
});

describe.each([['NORMAL'], ['EDIT'], ['EVAL']])('%s: an XG paste keeps XG’s orientation', (mode) => {
    beforeEach(() => statusBarModeStore.set(mode));

    test('O on roll: the player on roll is drawn at the top', async () => {
        ClipboardGetText.mockResolvedValue(O_ON_ROLL);
        parsedOnRoll(1);

        await pastePosition();

        expect(get(moverSideStore)).toBe('top');
    });

    test('X on roll after an O paste: back to the bottom', async () => {
        moverSideStore.set('top');
        ClipboardGetText.mockResolvedValue(X_ON_ROLL);
        parsedOnRoll(0);

        await pastePosition();

        expect(get(moverSideStore)).toBe('bottom');
    });
});

describe('a source without an orientation of its own', () => {
    test('an OGID pasted in NORMAL leaves the orientation the user chose', async () => {
        statusBarModeStore.set('NORMAL');
        moverSideStore.set('top');
        ClipboardGetText.mockResolvedValue('4HPwATDgc/ABMA');
        parsedOnRoll(0);

        await pastePosition();

        expect(SaveIndividualPosition).toHaveBeenCalled();
        expect(get(moverSideStore)).toBe('top');
    });
});

describe('a typed identifier follows the same rule', () => {
    test('import XGID=… with O on roll draws the player on roll at the top', async () => {
        statusBarModeStore.set('NORMAL');
        parsedOnRoll(1);

        await importIdentifier(O_ON_ROLL.split('\n')[0]);

        expect(get(moverSideStore)).toBe('top');
    });
});
