// The formatted rows of an analysis, built once for every surface that shows them: the two DOM
// tables (CubeVerdictTable, CandidateMovesTable) and the canvas of "copy board with analysis".
// This is the one place a number becomes a cell; consumers only lay out strings, so figures
// leave exactly as the backend supplied them, formatted, never converted (ADR-0019).
// Pure: no store, no DOM, no i18n import — `t` is a parameter, so the canvas (`translate`) and
// a component (`$t`) get identical labels.

import { engineAt, engineName } from './engineLabel.js';
import { depthRank, depthText } from './depthLabel.js';
import { CUBE_OPTIONS, DECISION_STATE } from './cubeDecision.js';

/** @typedef {import('../../wailsjs/go/models').domain.DoublingCubeAnalysis} CubeAnalysis */
/** @typedef {import('../../wailsjs/go/models').domain.CheckerMove} CheckerMove */
/** @typedef {(key: string, params?: Record<string, unknown>) => string} Translate */
/** @typedef {'no_double' | 'double_take' | 'double_pass'} CubeOptionKey */
/** @typedef {{ key: CubeOptionKey, equity: number | null, error: number | null }} CubeOption */
/**
 * A cube Decision (utils/cubeDecision.js): the one shape every regime's verdict takes.
 * @typedef {{ state: string, options: CubeOption[], verdict?: string | null, verdictText?: string, best: string | null, refusal?: { reason: string, engine: string } }} CubeDecision
 */
/** @typedef {{ label: string, cells: string[], title?: string }} TableRow */
/** @typedef {{ key: string, label: string, cells: string[], highlight: boolean, best: boolean }} CubeRow */
/** @typedef {{ label: string, text: string, unavailable: boolean }} CubeVerdict */
/** @typedef {{ header: string[], rows: TableRow[] }} FactRows */
/** @typedef {{ columns: string[], header: string[], headerTitles: string[], baseline: TableRow | null, rows: CheckerRow[] }} CheckerRowSet */
/** @typedef {{ key: string | number, move: CheckerMove, label: string, cells: (string | null)[], highlight: boolean, engineTitle?: string, shallow?: string }} CheckerRow */
/**
 * The pre-roll vector shown above a candidate list.
 * @typedef {{ cubelessEquity?: number, playerWinChance?: number, playerGammonChance?: number, playerBackgammonChance?: number, opponentWinChance?: number, opponentGammonChance?: number, opponentBackgammonChance?: number }} ChanceVector
 */

// An absent fact — PositionFactsTable's own mark, so a value that does not
// exist reads the same way in every table of the panel.
export const DASH = '—';
// Défi's placeholder (ADR-0020 rule 7): the value is replaced in place.
export const HIDDEN = '···';

// The single equity rule: three decimals, an explicit sign. Absent → null, so
// the caller decides what an absence means on its surface (see below).
/**
 * @param {number | null | undefined} value
 * @returns {string | null}
 */
export function formatEquity(value) {
    if (value == null || Number.isNaN(value)) return null;
    return (value >= 0 ? '+' : '') + value.toFixed(3);
}

// The equity column's header key (ADR-0016 point 6): money points at money play, normalised
// match equity at a score (ADR-0019), so the header says which. `isMoney` undefined (no position
// to read a referential from, e.g. the search filter naming a stored column) keeps the plain label.
/** @param {boolean | undefined} isMoney */
function equityHeaderKey(isMoney) {
    if (isMoney === true) return 'analysis.equityMoney';
    if (isMoney === false) return 'analysis.equityMatch';
    return 'analysis.equity';
}

// The single probability rule: two decimals, on the scale the value arrives in
// (the backend's percentages — no ×100 here, ADR-0019).
/**
 * @param {number | null | undefined} value
 * @returns {string | null}
 */
export function formatChance(value) {
    if (value == null || Number.isNaN(value)) return null;
    return value.toFixed(2);
}

// ---------------------------------------------------------------------------
// Cube decision block (ADR-0020)
// ---------------------------------------------------------------------------

// cubeValue is the log2 exponent everywhere in blunderDB (see the XGID
// contract), so >= 1 means the cube has already been turned at least once:
// the options are redoubles.
/** @type {Record<CubeOptionKey, [string, string]>} */
const OPTION_LABEL_KEYS = {
    no_double: ['analysis.noDouble', 'analysis.noRedouble'],
    double_take: ['analysis.doubleTake', 'analysis.redoubleTake'],
    double_pass: ['analysis.doublePass', 'analysis.redoublePass']
};

// playedCubeAction speaks the legacy vocabulary ("Double", "Take", …), so canonical keys are
// translated back here rather than changing a contract shared by two panels and the board.
/**
 * @param {string} key
 * @param {(action: string) => boolean} isPlayedCubeAction
 * @returns {boolean}
 */
export function isPlayedOption(key, isPlayedCubeAction) {
    if (key === 'no_double') return isPlayedCubeAction('No Double');
    if (key === 'double_take') return isPlayedCubeAction('Double') && isPlayedCubeAction('Take');
    return isPlayedCubeAction('Double') && isPlayedCubeAction('Pass');
}

/**
 * Why an engine declined the position: its own reason when it gives one (analyst.Reason), else the
 * score, the only thing an engine declines without saying.
 * @param {{ reason: string, engine: string } | null | undefined} refusal
 * @param {Translate} t
 */
export function refusalText(refusal, t) {
    switch (refusal?.reason) {
        case 'range':
            return t('cube.refusedRange', { engine: refusal.engine });
        default:
            return t('cube.refused');
    }
}

// The verdict cell's text (ADR-0020 rule 4): empty only while computing.
/**
 * @param {CubeDecision | null | undefined} decision
 * @param {string} state
 * @param {Translate} t
 * @returns {string}
 */
function verdictText(decision, state, t) {
    switch (state) {
        case DECISION_STATE.PENDING:
            return '';
        case DECISION_STATE.NO_DECISION:
            return t('cube.noDecision');
        case DECISION_STATE.REFUSED:
            return refusalText(decision?.refusal, t);
        case DECISION_STATE.CUBE_OPPONENT:
            return t('cube.cubeOpponent');
        case DECISION_STATE.CRAWFORD:
            return t('cube.crawford');
        default:
            // A live verdict is a key (translated, keeps "too good"). A stored record's string
            // is the engine's own wording: its declared best row names the decision in the
            // user's language; only an unparseable string is reported verbatim.
            if (decision?.verdict) return t('cube.verdicts.' + decision.verdict);
            if (decision?.best) return t('cube.verdicts.' + decision.best);
            return decision?.verdictText ?? '';
    }
}

/**
 * cubeRows lays out a cube Decision (utils/cubeDecision.js) as three option rows plus the
 * verdict. An absent equity or error is an EMPTY cell, not a dash: here emptiness is a state —
 * pending (rule 4), the best option's "nothing to lose" (rule 2), a dead cube (rule 5).
 *
 * @param {CubeDecision | null | undefined} decision
 * @param {{ t: Translate, cubeValue?: number, isPlayedCubeAction?: (action: string) => boolean, masked?: boolean, isMoney?: boolean }} opts
 * @returns {{ header: string[], rows: CubeRow[], verdict: CubeVerdict }}
 */
export function cubeRows(decision, { t, cubeValue = 0, isPlayedCubeAction = () => false, masked = false, isMoney }) {
    /** @type {CubeOption[]} */
    const options = decision?.options ?? CUBE_OPTIONS.map((key) => ({ key: /** @type {CubeOptionKey} */ (key), equity: null, error: null }));
    const state = decision?.state ?? DECISION_STATE.PENDING;
    // No best-row emphasis under the mask: the verdict's only other carrier (ADR-0020 rule 7).
    const best = masked ? null : decision?.best;
    const cell = (/** @type {number | null | undefined} */ v) => (masked ? HIDDEN : (formatEquity(v) ?? ''));
    return {
        header: [t('analysis.decision'), t(equityHeaderKey(isMoney)), t('analysis.error')],
        rows: options.map((option) => ({
            key: option.key,
            label: t(OPTION_LABEL_KEYS[option.key][cubeValue >= 1 ? 1 : 0]),
            cells: [cell(option.equity), cell(option.error)],
            highlight: !masked && isPlayedOption(option.key, isPlayedCubeAction),
            best: option.key === best
        })),
        verdict: {
            label: t('analysis.bestAction'),
            text: masked ? HIDDEN : verdictText(decision, state, t),
            unavailable: state !== DECISION_STATE.VERDICT && state !== DECISION_STATE.PENDING
        }
    };
}

// The provenance footer of a stored record: depth and engine, the engine
// falling back to the record-wide version when the cube analysis has none.
/**
 * @param {CubeAnalysis | null | undefined} cubeAnalysis
 * @param {{ t: Translate, engineFallback?: string }} opts
 * @returns {TableRow[]}
 */
export function cubeInfoRows(cubeAnalysis, { t, engineFallback = '' }) {
    const version = cubeAnalysis?.analysisEngine || engineFallback || '';
    const engine = engineAt(version, cubeAnalysis?.analysisDepth);
    return [
        { label: t('analysis.analysisDepth'), cells: [depthText(cubeAnalysis?.analysisDepth)] },
        // The build stays within reach, in the tooltip.
        { label: t('analysis.engine'), cells: [engine], ...(engine === version ? {} : { title: version }) }
    ];
}

// The position facts of a stored cube record, in the compact P/O grid the copied image paints
// beside the decision (the DOM uses PositionFactsTable, ADR-0018), through the same two rules.
/**
 * @param {Partial<CubeAnalysis> | null | undefined} cube
 * @returns {FactRows}
 */
export function cubeFactRows(cube) {
    const chance = (/** @type {number | undefined} */ v) => formatChance(v) ?? DASH;
    const eq = (/** @type {number | undefined} */ v) => formatEquity(v) ?? DASH;
    return {
        header: ['', 'P', 'O'],
        rows: [
            { label: 'W', cells: [chance(cube?.playerWinChances), chance(cube?.opponentWinChances)] },
            { label: 'G', cells: [chance(cube?.playerGammonChances), chance(cube?.opponentGammonChances)] },
            { label: 'B', cells: [chance(cube?.playerBackgammonChances), chance(cube?.opponentBackgammonChances)] },
            { label: 'ND Eq', cells: [eq(cube?.cubelessNoDoubleEquity)] },
            { label: 'D Eq', cells: [eq(cube?.cubelessDoubleEquity)] }
        ]
    };
}

// ---------------------------------------------------------------------------
// Checker candidate list (ADR-0018)
// ---------------------------------------------------------------------------

// Column ids, in display order; the two provenance columns come last so a
// caller that hides them (EvalPanel, ADR-0018 rule 4) just truncates.
export const CHECKER_COLUMNS = ['move', 'equity', 'error', 'pw', 'pg', 'pb', 'ow', 'og', 'ob', 'depth', 'engine'];

/**
 * The two named projections of a candidate list (ADR-0048 decision 4). `judge` weighs a play:
 * the six probability columns are the matter of it (Eval and Analysis panels). `identify`
 * recognises a play already made (transcription): the probabilities cost 290 px, which breaks
 * the three-column layout at 1024 px; `error` stays, to flag a blunder at validation.
 * Named rather than a free `columns` list, so a third caller has to justify itself here.
 */
export const CHECKER_PROJECTIONS = Object.freeze({
    judge: CHECKER_COLUMNS,
    identify: ['move', 'equity', 'error']
});

/** @type {Record<string, string>} */
const CHECKER_HINT_KEYS = {
    pw: 'analysis.hintPlayerWin',
    pg: 'analysis.hintPlayerGammon',
    pb: 'analysis.hintPlayerBackgammon',
    ow: 'analysis.hintOpponentWin',
    og: 'analysis.hintOpponentGammon',
    ob: 'analysis.hintOpponentBackgammon'
};

/** @type {Record<string, string>} */
const CHECKER_HEADER_KEYS = {
    move: 'analysis.move',
    equity: 'analysis.equity',
    error: 'analysis.error',
    pw: 'analysis.playerWin',
    pg: 'analysis.playerGammon',
    pb: 'analysis.playerBackgammon',
    ow: 'analysis.opponentWin',
    og: 'analysis.opponentGammon',
    ob: 'analysis.opponentBackgammon',
    depth: 'analysis.depth',
    engine: 'analysis.engine'
};

// The reading order of a play: the least advanced checker moves first ("24/18 18/14", never
// "18/14 24/18"), since producers emit any order (gammonNet sorts as strings, imports keep XG's
// or gnubg's). Rank = ORIGIN point, mover-relative, bar = 25. The sort is stable, so ties keep
// the producer's order. A token that does not parse ("Cannot move") is returned untouched.
/**
 * @param {string} token
 * @returns {number | null}
 */
function tokenOrigin(token) {
    const from = token.split('/')[0];
    if (from.toLowerCase() === 'bar') return 25;
    const point = Number.parseInt(from, 10);
    return Number.isNaN(point) || point < 1 || point > 24 ? null : point;
}

/**
 * @param {string | null | undefined} move
 * @returns {string}
 */
export function orderMoveTokens(move) {
    if (!move) return '';
    const tokens = move.trim().split(/\s+/).filter(Boolean);
    const ranked = tokens.map((token) => ({ token, origin: tokenOrigin(token) }));
    if (ranked.some((r) => r.origin === null)) return move;
    return ranked
        .sort((a, b) => /** @type {number} */ (b.origin) - /** @type {number} */ (a.origin))
        .map((r) => r.token)
        .join(' ');
}

// One checker, one displacement: "24/18 18/14" reads "24/14". A staging point survives only
// when the checker HIT there ("24/18* 18/14" keeps the pickup on 18); a hit on the final point
// travels with the condensed token ("24/14*"). The rewrite only removes staging points; the
// survivors keep their producer's separator ("24/18*/14" stays chained). Tokens join only with
// equal multiplicity: "24/18(2) 18/14" is two checkers whose paths diverged.

/** @typedef {{ points: string[], hits: boolean[], count: number }} Play */

const POINT = /^(?:bar|off|[1-9]|1\d|2[0-4])$/i;

// A token: a chain of points ("24/18/14"), each landing optionally starred, optional
// multiplicity ("13/7*(2)"). Anything else → null, and the play is left as it arrived.
/**
 * @param {string} token
 * @returns {Play | null}
 */
function parseToken(token) {
    let body = token;
    let count = 1;
    const times = /\((\d+)\)$/.exec(body);
    if (times) {
        count = Number.parseInt(times[1], 10);
        body = body.slice(0, times.index);
    }
    const parts = body.split('/');
    if (parts.length < 2) return null;
    /** @type {string[]} */
    const points = [];
    /** @type {boolean[]} */
    const hits = [];
    for (const [i, part] of parts.entries()) {
        const hit = part.endsWith('*');
        const point = hit ? part.slice(0, -1) : part;
        // A starting point is never hit — only a landing is.
        if (!POINT.test(point) || (i === 0 && hit)) return null;
        points.push(point);
        if (i > 0) hits.push(hit);
    }
    return { points, hits, count };
}

/**
 * @param {Play} play
 * @returns {string}
 */
function renderToken({ points, hits, count }) {
    let text = points[0];
    for (let i = 1; i < points.length; i++) text += '/' + points[i] + (hits[i - 1] ? '*' : '');
    return count > 1 ? `${text}(${count})` : text;
}

// hits[i - 1] is the landing on points[i]: keep that point when the checker hit
// there, and always keep the point the play ends on.
/**
 * @param {Play} play
 * @returns {Play}
 */
function dropIdleStages({ points, hits, count }) {
    const kept = [points[0]];
    /** @type {boolean[]} */
    const keptHits = [];
    for (let i = 1; i < points.length; i++) {
        if (hits[i - 1] || i === points.length - 1) {
            kept.push(points[i]);
            keptHits.push(hits[i - 1]);
        }
    }
    return { points: kept, hits: keptHits, count };
}

const landsOn = (/** @type {Play} */ play) => play.points[play.points.length - 1];
const hitOnLanding = (/** @type {Play} */ play) => play.hits[play.hits.length - 1];

// The second play continues the first when it starts where the first ended,
// the same number of checkers made both, and no blot was picked up in between.
/**
 * @param {Play} first
 * @param {Play} second
 * @returns {boolean}
 */
function continues(first, second) {
    return first.count === second.count && !hitOnLanding(first) && landsOn(first) === second.points[0];
}

/**
 * @param {Play} first
 * @param {Play} second
 * @returns {Play}
 */
function chain(first, second) {
    return {
        points: [...first.points.slice(0, -1), ...second.points.slice(1)],
        hits: [...first.hits.slice(0, -1), ...second.hits],
        count: first.count
    };
}

/**
 * @param {string | null | undefined} move
 * @returns {string}
 */
export function condenseMoveTokens(move) {
    if (!move) return '';
    const parsed = move.trim().split(/\s+/).filter(Boolean).map(parseToken);
    if (parsed.length === 0 || parsed.some((play) => play === null)) return move;
    const plays = /** @type {Play[]} */ (parsed).map(dropIdleStages);
    // The halves of one checker's journey need not be neighbours ("13/11 12/10 11/9"), so every
    // pair is a candidate, and a join may continue further, hence the restart (≤ 4 steps).
    for (let i = 0; i < plays.length; i++) {
        const next = plays.findIndex((play, j) => j !== i && continues(plays[i], play));
        if (next === -1) continue;
        plays[i] = chain(plays[i], plays[next]);
        plays.splice(next, 1);
        i = -1;
    }
    return plays.map(renderToken).join(' ');
}

// The move cell of a candidate list: condensed first, then read from the back.
/**
 * @param {string | null | undefined} move
 * @returns {string}
 */
export function moveLabel(move) {
    return orderMoveTokens(condenseMoveTokens(move));
}

/**
 * @param {ChanceVector | null | undefined} vector
 * @returns {string[]}
 */
function chanceCells(vector) {
    return [vector?.playerWinChance, vector?.playerGammonChance, vector?.playerBackgammonChance, vector?.opponentWinChance, vector?.opponentGammonChance, vector?.opponentBackgammonChance].map(
        (v) => formatChance(v) ?? DASH
    );
}

/**
 * The engine's position facts, whose chances are fractions, as a move row writes them: in percent.
 *
 * @param {ChanceVector | null | undefined} facts
 * @returns {ChanceVector | null}
 */
export function baselineFromFacts(facts) {
    if (!facts) return null;
    const percent = (/** @type {number | undefined} */ v) => (v == null ? undefined : 100 * v);
    return {
        cubelessEquity: facts.cubelessEquity,
        playerWinChance: percent(facts.playerWinChance),
        playerGammonChance: percent(facts.playerGammonChance),
        playerBackgammonChance: percent(facts.playerBackgammonChance),
        opponentWinChance: percent(facts.opponentWinChance),
        opponentGammonChance: percent(facts.opponentGammonChance),
        opponentBackgammonChance: percent(facts.opponentBackgammonChance)
    };
}

/**
 * The plays without an error that are not the one the errors are measured from: for each engine
 * that one is its deepest play without an error, the best of them. The others were left out of
 * the search, and their equity does not compare with the best's.
 *
 * @template {{ equity?: number, equityError?: number | null, analysisDepth?: string, analysisEngine?: string }} M
 * @param {M[] | null | undefined} moves
 * @returns {Set<M>}
 */
export function unsearchedMoves(moves) {
    const bare = (moves ?? []).filter((m) => m.equityError == null);
    /** @type {Map<string, M>} */
    const reference = new Map();
    for (const m of bare) {
        const engine = m.analysisEngine ?? '';
        const best = reference.get(engine);
        const deeper = best ? depthRank(m.analysisDepth) - depthRank(best.analysisDepth) : 1;
        if (deeper > 0 || (deeper === 0 && (m.equity ?? -Infinity) > (best?.equity ?? -Infinity))) reference.set(engine, m);
    }
    return new Set(bare.filter((m) => reference.get(m.analysisEngine ?? '') !== m));
}

/**
 * checkerRows lays out a ranked candidate list, in the order given (sorting, truncation and
 * selection stay with the caller); move cells go through moveLabel. An absent value is a dash
 * (never measured, never a zero) — except the error column: the best move of a stored record
 * has no error by construction (it IS the reference), written +0.000. A play its engine left
 * out of the search has none either, and says its depth in `shallow` when no column does.
 *
 * @param {CheckerMove[] | null | undefined} moves
 * @param {{ t: Translate, isPlayedMove?: (move: CheckerMove) => boolean, showProvenance?: boolean, baseline?: ChanceVector | null, isMoney?: boolean, projection?: 'judge' | 'identify' }} opts
 * @returns {CheckerRowSet}
 */
export function checkerRows(moves, { t, isPlayedMove = () => false, showProvenance = true, baseline = null, isMoney, projection = 'judge' }) {
    // `judge` keeps the truncation by showProvenance (ADR-0018 rule 4), not a projection.
    const identifying = projection === 'identify';
    const columns = identifying ? CHECKER_PROJECTIONS.identify : showProvenance ? CHECKER_COLUMNS : CHECKER_COLUMNS.slice(0, 9);
    const provenance = (/** @type {string[]} */ cells) => (showProvenance && !identifying ? cells : []);
    const chances = (/** @type {ChanceVector} */ row) => (identifying ? [] : chanceCells(row));
    const unsearched = unsearchedMoves(moves);
    const depthShown = columns.includes('depth');
    return {
        columns,
        header: columns.map((c) => (c === 'equity' ? t(equityHeaderKey(isMoney)) : t(CHECKER_HEADER_KEYS[c]))),
        // A column's longer name, for the opaque abbreviations (P W, O G…); '' where the header says it all.
        headerTitles: columns.map((c) => (CHECKER_HINT_KEYS[c] ? t(CHECKER_HINT_KEYS[c]) : '')),
        // The pre-roll vector (ADR-0018 rule 2): no error figure — the gap to
        // it is the luck of the roll, never the merit of a play (rule 3).
        baseline: baseline
            ? {
                  label: t('eval.baseline'),
                  cells: [formatEquity(baseline.cubelessEquity) ?? DASH, '', ...chances(baseline), ...provenance(['', ''])]
              }
            : null,
        rows: (moves ?? []).map((move) => ({
            key: move.index ?? move.move,
            move,
            label: moveLabel(move.move),
            cells: [
                formatEquity(move.equity) ?? DASH,
                unsearched.has(move) ? DASH : formatEquity(move.equityError ?? 0),
                ...chances(move),
                ...provenance([depthText(move.analysisDepth), engineName(move.analysisEngine)])
            ],
            engineTitle: engineName(move.analysisEngine) === (move.analysisEngine ?? '') ? undefined : move.analysisEngine,
            shallow: unsearched.has(move) && !depthShown ? depthText(move.analysisDepth) : undefined,
            highlight: isPlayedMove(move)
        }))
    };
}

// "Was this played?" lives once in utils/playedMarks.js, shared by every surface that highlights.
