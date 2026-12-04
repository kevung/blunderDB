import { partial } from './partial.js';

/**
 * Typed fixture builders: each takes the fields a test reads and returns the
 * binding's model, so the literal is checked against the model's field types.
 *
 * @typedef {import('../../../wailsjs/go/models').domain.AnkiReviewCard} AnkiReviewCard
 * @typedef {import('../../../wailsjs/go/models').domain.CheckerMove} CheckerMove
 * @typedef {import('../../../wailsjs/go/models').domain.MatchMovePosition} MatchMovePosition
 * @typedef {import('../../../wailsjs/go/models').duel.Origin} Origin
 * @typedef {import('../../stores/positionStore.js').PositionData} PositionData
 */

/** @type {(v: import('./partial.js').DeepPartial<AnkiReviewCard>) => AnkiReviewCard} */
export const reviewCardOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<CheckerMove>) => CheckerMove} */
export const checkerMoveOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<MatchMovePosition>) => MatchMovePosition} */
export const matchMoveOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<Origin>) => Origin} */
export const originOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<PositionData>) => PositionData} */
export const positionOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<import('../../../wailsjs/go/models').domain.Lesson>) => import('../../../wailsjs/go/models').domain.Lesson} */
export const lessonOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<import('../../stores/analysisStore.js').AnalysisRecord>) => import('../../stores/analysisStore.js').AnalysisRecord} */
export const analysisOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<import('../../../wailsjs/go/models').domain.Match>) => import('../../../wailsjs/go/models').domain.Match} */
export const matchOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<import('../../../wailsjs/go/models').domain.TrashRestore>) => import('../../../wailsjs/go/models').domain.TrashRestore} */
export const trashRestoreOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<import('../../../wailsjs/go/models').database.Collection>) => import('../../../wailsjs/go/models').database.Collection} */
export const collectionOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<import('../../../wailsjs/go/models').engine.Explanation>) => import('../../../wailsjs/go/models').engine.Explanation} */
export const explanationOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<import('../../../wailsjs/go/models').domain.AnkiDeck>) => import('../../../wailsjs/go/models').domain.AnkiDeck} */
export const ankiDeckOf = partial;

/** @typedef {import('../../../wailsjs/go/models').service.HistoryEntry} HistoryEntry */
/** @typedef {import('../../../wailsjs/go/models').service.StandingsView} StandingsView */
/** @typedef {import('../../../wailsjs/go/models').service.TableCell} TableCell */
/** @typedef {import('../../../wailsjs/go/models').service.DirectoryImport} DirectoryImport */

/** @type {(v: import('./partial.js').DeepPartial<HistoryEntry>) => HistoryEntry} */
export const historyEntryOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<StandingsView>) => StandingsView} */
export const standingsViewOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<TableCell>) => TableCell} */
export const tableCellOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<DirectoryImport>) => DirectoryImport} */
export const directoryImportOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<import('../../../wailsjs/go/models').storage.PileToggle>) => import('../../../wailsjs/go/models').storage.PileToggle} */
export const pileToggleOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<import('../../../wailsjs/go/models').database.PlayerRow>) => import('../../../wailsjs/go/models').database.PlayerRow} */
export const playerRowOf = partial;

/** @type {(v: import('./partial.js').DeepPartial<import('../../../wailsjs/go/models').database.StatsResult>) => import('../../../wailsjs/go/models').database.StatsResult} */
export const statsResultOf = partial;
