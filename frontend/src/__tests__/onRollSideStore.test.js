import { describe, test, expect, beforeEach } from 'vitest';
import { get } from 'svelte/store';
import { onRollSideStore, boardMirroredStore } from '../stores/onRollSideStore.js';
import { moverSideStore } from '../stores/boardOrientationStore.js';
import { positionStore, matchContextStore } from '../stores/positionStore.js';
import { statusBarModeStore } from '../stores/uiStore.js';

// The facts tables put the player on roll on the side the board draws it: the store reads the
// same decision as the board, from the same stores.

beforeEach(() => {
    statusBarModeStore.set('NORMAL');
    matchContextStore.update((c) => ({ ...c, isMatchMode: false, movePositions: [], currentIndex: 0 }));
    positionStore.update((p) => ({ ...p, player_on_roll: 0 }));
    moverSideStore.set('bottom');
});

describe('onRollSideStore', () => {
    test('a library position: the player on roll follows CTRL-HAUT / CTRL-BAS', () => {
        expect(get(onRollSideStore)).toBe(0);
        moverSideStore.set('top');
        expect(get(boardMirroredStore)).toBe(true);
        expect(get(onRollSideStore)).toBe(1);
    });

    test('a match move of player 2: on top, as the board draws it, whatever the preference', () => {
        matchContextStore.update((c) => ({ ...c, isMatchMode: true, movePositions: [/** @type {any} */ ({ player_on_roll: 1 })], currentIndex: 0 }));
        for (const side of ['bottom', 'top']) {
            moverSideStore.set(/** @type {'bottom' | 'top'} */ (side));
            expect(get(onRollSideStore)).toBe(1);
        }
    });
});
