/**
 * The key machine driven as the panel drives it: a key as the keyboard gives it, and a driver
 * that counts the presses and answers the candidates the machine waits for.
 */
import { MODE, initialKeyState, pressKey, applyCandidates } from '../../services/transcriptionKeys.js';

/** A keydown by its code, with the character a layout without dead keys produces for it. */
export function key(/** @type {string} */ code, extra = {}) {
    const digit = /^(?:Digit|Numpad)([0-9])$/.exec(code);
    const letter = /^Key([A-Z])$/.exec(code);
    const produced = digit ? digit[1] : letter ? letter[1].toLowerCase() : code;
    return new KeyboardEvent('keydown', { code, key: produced, ...extra });
}

/**
 * Presses keys and counts them; whenever the machine waits for candidates, `candidates` of them
 * arrive at once. `replacing` drives the machine in correction mode.
 */
export function driver({ expects = 'checker', candidates = 5, replacing = false } = {}) {
    let state = initialKeyState();
    /** @type {import('../../services/transcriptionKeys.js').KeyCommand[]} */
    const commands = [];
    let presses = 0;

    const settle = () => {
        if (!state.awaitingCandidates) return;
        const result = applyCandidates(state, candidates);
        state = result.state;
        commands.push(...result.commands);
    };

    return {
        /**
         * @param {string} code
         * @param {object} [extra]
         */
        press(code, extra) {
            presses += 1;
            const result = pressKey(state, key(code, extra), { expects, mode: replacing ? MODE.EDIT : MODE.ENTRY });
            state = result.state;
            commands.push(...result.commands);
            settle();
            return result;
        },
        expects(/** @type {any} */ next) {
            expects = next;
        },
        answer(/** @type {any} */ count) {
            candidates = count;
            settle();
        },
        get state() {
            return state;
        },
        get commands() {
            return commands;
        },
        get presses() {
            return presses;
        },
        kinds() {
            return commands.map((c) => c.kind);
        }
    };
}
