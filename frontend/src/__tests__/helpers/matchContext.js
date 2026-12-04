import { matchContextStore } from '../../stores/positionStore.js';

/** @typedef {Parameters<typeof matchContextStore.set>[0]} MatchContext */

/**
 * Sets the match context a test cares about; the fields it leaves out take
 * the idle values the store starts with.
 *
 * @param {Partial<MatchContext>} overrides
 */
export function setMatchContext(overrides) {
    matchContextStore.set({ isMatchMode: false, matchID: null, movePositions: [], currentIndex: 0, player1Name: '', player2Name: '', ...overrides });
}
