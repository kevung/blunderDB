// duelBoardSettings.js — how a Duel's board behaves (Settings > Board): the Bot's replay speed
// and the background-click validation. Board preferences, persisted with the app's, not with
// the Duel form: they say nothing about the match played.
import { GetDuelAnimation, SaveDuelAnimation, GetDuelClickValidate, SaveDuelClickValidate } from '../../wailsjs/go/main/Config.js';
import { duelAnimationStore, duelClickValidateStore } from '../stores/duelStore.js';
import { ANIMATION_SPEEDS } from './duelFlight.js';
import { logger } from '../utils/logger.js';

/** The system asks for no motion; absent outside a browser. */
function prefersReducedMotion() {
    return typeof globalThis.matchMedia === 'function' && globalThis.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

/**
 * An offered speed kept; never chosen (""), or unknown, no motion for whoever asked the system
 * for none, the normal pace otherwise.
 * @param {unknown} speed @returns {string}
 */
function sanitize(speed) {
    if (ANIMATION_SPEEDS.includes(/** @type {any} */ (speed))) return /** @type {string} */ (speed);
    return prefersReducedMotion() ? 'off' : 'normal';
}

/** Loads both persisted settings into their stores. */
export async function initDuelBoardSettings() {
    try {
        const [speed, click] = await Promise.all([GetDuelAnimation(), GetDuelClickValidate()]);
        duelAnimationStore.set(sanitize(speed));
        duelClickValidateStore.set(!!click);
    } catch (err) {
        logger.error('could not read the Duel board settings:', err);
    }
}

/** @param {string} speed one of ANIMATION_SPEEDS */
export function setDuelAnimation(speed) {
    const next = sanitize(speed);
    duelAnimationStore.set(next);
    SaveDuelAnimation(next).catch((err) => logger.error('could not save the Duel animation:', err));
}

/** @param {boolean} on */
export function setDuelClickValidate(on) {
    duelClickValidateStore.set(!!on);
    SaveDuelClickValidate(!!on).catch((err) => logger.error('could not save the Duel click validation:', err));
}
