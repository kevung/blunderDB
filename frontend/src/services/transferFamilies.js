// The families a copy between bases can leave behind, as the backend lists them
// (database.TransferFamilies: the transfer command's flags and their defaults, the families that
// carry another whatever its box says, those that travel with positions named alone, the kind of
// row each one names), with the labels the export dialog already gives them.
import { TransferFamilies } from '../../wailsjs/go/gui/App.js';

/** @typedef {{ key: string, label: string, default: boolean, mergeDefault: boolean, carriedBy: string[], withPositions: boolean, rows: string }} Family */

/** @type {Record<string, string>} */
export const FAMILY_LABEL_KEYS = {
    analysis: 'export.analysis',
    'played-moves': 'export.playedMoves',
    comments: 'export.comments',
    matches: 'export.rowMatches',
    transcriptions: 'export.transcriptions',
    aliases: 'export.aliases',
    tournaments: 'export.rowTournaments',
    collections: 'export.rowCollections',
    decks: 'export.rowDecks',
    lessons: 'export.rowLessons',
    filters: 'export.rowFilters'
};

/**
 * The transfer's families, labelled by translate; none when the backend cannot list them.
 * @param {(key: string) => string} translate
 * @returns {Promise<Family[]>}
 */
export async function transferFamilies(translate) {
    const families = (await TransferFamilies()) ?? [];
    return families.map((f) => ({
        key: f.key,
        default: f.default,
        mergeDefault: !!f.mergeDefault,
        carriedBy: f.carriedBy ?? [],
        withPositions: !!f.withPositions,
        rows: f.rows ?? '',
        label: FAMILY_LABEL_KEYS[f.key] ? translate(FAMILY_LABEL_KEYS[f.key]) : f.key
    }));
}

/**
 * The families as the merge of a file offers them: the same keys, each on by the merge's default
 * (database.WholeFileMerge), which the drawer reads as its default.
 * @param {Family[]} families
 * @returns {Family[]}
 */
export function mergeFamilies(families) {
    return families.map((f) => ({ ...f, default: f.mergeDefault }));
}

/**
 * What each family does under a choice: inert when the choice gives it nothing to carry, carried
 * when a family that goes takes it along whatever its box says (by: that family's key), going
 * when it leaves.
 * @param {Pick<Family, 'key' | 'carriedBy'>[]} families
 * @param {string[]} without the keys left behind
 * @param {string[]} inert the keys the choice gives nothing to carry
 * @returns {Map<string, { inert: boolean, by: string, goes: boolean }>}
 */
export function familyStates(families, without, inert) {
    const byKey = new Map(families.map((f) => [f.key, f]));
    /** @type {Map<string, { inert: boolean, by: string, goes: boolean }>} */
    const states = new Map();
    /** @param {string} key @param {Set<string>} seen @returns {{ inert: boolean, by: string, goes: boolean }} */
    const state = (key, seen) => {
        const known = states.get(key);
        if (known) return known;
        const f = byKey.get(key);
        if (!f || seen.has(key)) return { inert: true, by: '', goes: false };
        if (inert.includes(key)) {
            const s = { inert: true, by: '', goes: false };
            states.set(key, s);
            return s;
        }
        seen.add(key);
        const by = f.carriedBy.find((p) => state(p, seen).goes) ?? '';
        const s = { inert: false, by, goes: !!by || !without.includes(key) };
        states.set(key, s);
        return s;
    };
    for (const f of families) state(f.key, new Set());
    return states;
}

/**
 * Whether a row of the lot leaves under without: a row of a family left behind stays home.
 * @param {string} kind
 * @param {Pick<Family, 'key' | 'rows'>[]} families
 * @param {string[]} without
 */
export function rowLeaves(kind, families, without) {
    return !families.some((f) => f.rows === kind && without.includes(f.key));
}
