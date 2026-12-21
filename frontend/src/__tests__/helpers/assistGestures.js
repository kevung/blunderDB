/**
 * What the engine answers to the gestures a decoding meets, written by the Go test
 * TestAssist_GesturesAPanelMeets: a story is a draft, then each gesture and the draft it leaves.
 */
import { readFileSync } from 'node:fs';

/**
 * @typedef {{ gesture?: any, moved?: string, cursor: number, entry?: any, actions: any[] }} Said
 * @type {Record<string, any[]>}
 */
export const said = JSON.parse(readFileSync('src/__tests__/fixtures/assist-gestures.json', 'utf8'));
