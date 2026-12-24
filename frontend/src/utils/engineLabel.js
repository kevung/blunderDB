// An engine is stored under the name of its exact build ("Grebe 483a344b-d6bd25f1"), which tells two
// builds apart and tells the reader nothing: shown, it is its name, the build in the tooltip.
import { levelText } from './depthLabel.js';

const GREBE_BUILD = /^Grebe [0-9a-f]{6,}(-[0-9a-f]+)?$/;

/** @param {string | null | undefined} version the engine as stored */
export const engineName = (version) => (GREBE_BUILD.test(version ?? '') ? 'Grebe' : (version ?? ''));

/**
 * The engine and its level: "Grebe 2-ply (Smart)". An engine whose stored name speaks keeps it alone.
 * @param {string | null | undefined} version @param {string | null | undefined} depth
 */
export const engineAt = (version, depth) => (GREBE_BUILD.test(version ?? '') && depth ? `Grebe ${levelText(depth)}` : engineName(version));
