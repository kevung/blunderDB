// What a canvas needs from the theme tokens: it cannot read `var(--…)`, so the value is read
// from `:root` at paint time.
import { THEMES } from './themes.js';

/**
 * The current value of a colour token, or the Référence theme's before any theme is applied
 * (a test, the page before its first script).
 * @param {string} name
 * @returns {string}
 */
export function tokenValue(name) {
    const live = typeof document !== 'undefined' ? getComputedStyle(document.documentElement).getPropertyValue(name).trim() : '';
    return live || THEMES.light.ui[name];
}

/**
 * A colour token as `rgba()`, for a fill that must let what is behind it show through.
 * @param {string} name
 * @param {number} alpha
 * @returns {string}
 */
export function tokenAlpha(name, alpha) {
    const hex = tokenValue(name);
    if (!/^#[0-9a-f]{6}$/i.test(hex)) return hex;
    const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
    return `rgba(${r}, ${g}, ${b}, ${alpha})`;
}
