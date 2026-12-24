import { writable } from 'svelte/store';

/** A fresh, empty analysis record (the shape every consumer expects), new on each call. */
export function emptyAnalysis() {
    return {
        positionId: /** @type {number | null} */ (null),
        xgid: '',
        player1: '',
        player2: '',
        analysisType: '',
        analysisEngineVersion: '',
        checkerAnalysis: {
            moves: /** @type {import('../../wailsjs/go/models').domain.CheckerMove[]} */ ([])
        },
        doublingCubeAnalysis: /** @type {import('../../wailsjs/go/models').domain.DoublingCubeAnalysis | null} */ ({
            analysisDepth: '',
            playerWinChances: 0,
            playerGammonChances: 0,
            playerBackgammonChances: 0,
            opponentWinChances: 0,
            opponentGammonChances: 0,
            opponentBackgammonChances: 0,
            cubelessNoDoubleEquity: 0,
            cubelessDoubleEquity: 0,
            cubefulNoDoubleEquity: 0,
            cubefulNoDoubleError: 0,
            cubefulDoubleTakeEquity: 0,
            cubefulDoubleTakeError: 0,
            cubefulDoublePassEquity: 0,
            cubefulDoublePassError: 0,
            bestCubeAction: '',
            wrongPassPercentage: 0,
            wrongTakePercentage: 0
        }),
        allCubeAnalyses: /** @type {import('../../wailsjs/go/models').domain.DoublingCubeAnalysis[]} */ ([]),
        // Every source's evaluation of the moves; checkerAnalysis merges them.
        allCheckerAnalyses: /** @type {import('../../wailsjs/go/models').domain.CheckerSourceAnalysis[]} */ ([]),
        playedMove: '', // Deprecated: for backward compatibility
        playedCubeAction: '', // Deprecated: for backward compatibility
        playedMoves: /** @type {string[]} */ ([]), // All moves played in this position across different matches
        playedCubeActions: /** @type {string[]} */ ([]), // All cube actions taken in this position across different matches
        creationDate: '',
        lastModifiedDate: ''
    };
}

/** @typedef {ReturnType<typeof emptyAnalysis>} AnalysisRecord */

/**
 * A loaded analysis as the store holds it: every field present, the absent ones empty. The one
 * copy field by field, so that a field added to the record reaches every reader that shows one.
 *
 * @param {any} analysis what a binding gave back, null when the position has none
 * @returns {AnalysisRecord}
 */
export function analysisRecord(analysis) {
    const record = /** @type {any} */ (emptyAnalysis());
    for (const key of Object.keys(record)) record[key] = analysis?.[key] || record[key];
    return record;
}

export const analysisStore = writable(emptyAnalysis());

// Store for tracking the selected move in the analysis panel
/** @type {import('svelte/store').Writable<string | null>} */
export const selectedMoveStore = writable(null);

// The Eval panel's live gammonNet result, in analysisStore's shape plus the panel's
// own cube `decision`, for the image copy: in EVAL mode analysisStore describes
// another position. Null when the panel shows nothing to copy.
export const evalAnalysisStore = writable(/** @type {any} */ (null));

// The Eval panel's gammonNet verdict, as the engine returned it and the batch
// stores it (the moves with dice set, the cube otherwise), with the signature
// of the board it was computed for and the id of the match equity table that
// valued it: CTRL-S writes it only onto that very board, under that table.
// Null while the engine has not answered, has declined, or off the Eval tab.
/** @type {import('svelte/store').Writable<{ signature: string, metId: number, analysis: { analysisType: string, checkerAnalysis?: { moves: any[] }, doublingCubeAnalysis?: any } } | null>} */
export const evalVerdictStore = writable(null);
