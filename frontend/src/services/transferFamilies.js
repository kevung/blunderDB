// The families a copy between bases can leave behind, as the backend lists them
// (database.TransferFamilies: the transfer command's flags and their defaults), with the labels
// the export dialog already gives them.
import { TransferFamilies } from '../../wailsjs/go/gui/App.js';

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
    lessons: 'export.rowLessons'
};

/**
 * The transfer's families, labelled by translate; none when the backend cannot list them.
 * @param {(key: string) => string} translate
 * @returns {Promise<{ key: string, label: string, default: boolean }[]>}
 */
export async function transferFamilies(translate) {
    const families = (await TransferFamilies()) ?? [];
    return families.map((f) => ({ key: f.key, default: f.default, label: FAMILY_LABEL_KEYS[f.key] ? translate(FAMILY_LABEL_KEYS[f.key]) : f.key }));
}
