// Where the recalage of a moving camera plugs in: every frame the checker reader takes goes
// through here, and only here.

import { IDENTITY } from './geometry/index.js';

/**
 * The homography from a frame to the one the board was calibrated on. The camera is taken as still:
 * a frame that moved reads as no legal play rather than as a wrong one.
 *
 * @param {import('./pixels.js').Raster} _frame
 * @returns {ReadonlyArray<number>}
 */
export function registrationOf(_frame) {
    return IDENTITY;
}
