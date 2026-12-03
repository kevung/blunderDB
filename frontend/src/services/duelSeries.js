// duelSeries.js — a Duel en série : le même Duel rejoué N fois (ou en boucle), chaque partie
// repartant des mêmes `duel.Settings`, donc de la même position de départ. La série n'est pas un
// objet de l'Arbitre : chaque partie est un Duel ordinaire, écrit ou jeté comme les autres, dont
// l'Arbitre dit le résultat (`duel.Ending` : gagnant, type, points) ; la série n'en garde que ce
// résultat et la feuille, pour la liste et le bilan. Ce module est pur : l'enchaînement vit dans
// duelService.js.

/** The repetitions offered; 0 is the endless series. */
export const REPEAT_CHOICES = Object.freeze([1, 5, 10, 25, 0]);
/** The select's value for a count typed by hand. */
export const CUSTOM_REPEAT = 'custom';
export const MAX_REPEAT = 999;
/** Seconds before the next game of a series starts on its own. */
export const NEXT_DELAY_S = 3;

/**
 * The repetition count a form holds: 1 (a single Duel), 2..MAX_REPEAT, or 0 (endless).
 * @param {any} v
 */
export function normalizeRepeat(v) {
    const n = Math.trunc(Number(v));
    if (!Number.isFinite(n) || n < 0) return 1;
    return Math.min(MAX_REPEAT, n);
}

/**
 * A money session never ends without a hand to stop it: it is repeated only one game at a time.
 * @param {{ money: boolean, singleGame: boolean }} form
 */
export function canRepeat(form) {
    return !form.money || form.singleGame;
}

/**
 * The repetitions the form will play: 1 when it cannot be repeated.
 * @param {{ money: boolean, singleGame: boolean, repeat?: number }} form
 */
export function repeatOf(form) {
    return canRepeat(form) ? normalizeRepeat(form.repeat ?? 1) : 1;
}

/**
 * @typedef {object} SeriesGame
 * @property {number} number      1-based, in the series
 * @property {number} winner      the winning Side (0 player 1, 1 player 2), -1 when nobody won
 * @property {string} result      'single', 'gammon', 'backgammon' or 'forfeit' ('' without a winner)
 * @property {number} points      the points the winner took in the Duel
 * @property {number} matchId     the Match written, 0 when nothing was
 * @property {any} sheet          the game's match sheet, to review it and name its worst play
 * @property {number|null} errors the human's errors, null until analysed
 * @property {number|null} blunders
 * @property {{ notation: string, loss: number } | null} worst  the human's worst decision
 * @property {number[] | null} losses every human decision's loss, null until analysed
 * @property {boolean} [unanalysed] its analysis was cancelled or failed: it will not come
 */

/**
 * A series just started.
 * @param {number} total the games to play, 0 for endless
 * @param {any} settings the `duel.Settings` every game is created with
 * @param {number} human the human Side (0 or 1)
 * @param {[string, string]} names the players, in player order
 */
export function newSeries(total, settings, human, names) {
    return {
        total,
        settings,
        human,
        names,
        games: /** @type {SeriesGame[]} */ ([]),
        countdown: 0,
        done: false,
        reviewing: false,
        /** The Duel of the series put in suspense, 0 none: resumed, it plays on in the series. */
        suspendedId: 0
    };
}

/**
 * What a finished Duel gives its series, as the Arbiter states it in `duel.Ending`.
 * @param {any} ended a `duel.Ending`
 * @returns {{ winner: number, result: string, points: number }}
 */
export function gameOutcome(ended) {
    const winner = ended?.winner === 0 || ended?.winner === 1 ? ended.winner : -1;
    return { winner, result: winner < 0 ? '' : (ended.result ?? ''), points: winner < 0 ? 0 : (ended.points ?? 0) };
}

/**
 * The series with one more game played.
 * @param {ReturnType<typeof newSeries>} series
 * @param {{ winner: number, result: string, points: number }} outcome
 * @param {number} matchId
 * @param {any} sheet the game's sheet
 */
export function recordGame(series, outcome, matchId, sheet) {
    /** @type {SeriesGame} */
    const game = { number: series.games.length + 1, ...outcome, matchId, sheet, errors: null, blunders: null, worst: null, losses: null };
    const games = [...series.games, game];
    const done = series.total > 0 && games.length >= series.total;
    return { ...series, games, done, suspendedId: 0 };
}

/** @param {{ result: string }} game */
export function isGammon(game) {
    return game.result === 'gammon' || game.result === 'backgammon';
}

/**
 * The human's errors in one recorded game, once its analysis has run: the grades
 * (`storage.MoveGrade`) say error or blunder and by how much, the decision list
 * (`storage.DecisionLoss`) whose they are, the sheet how the play was written. A game without an
 * error — a money game included, whose decisions carry no match winning chances — is analysed
 * all the same: 0 error.
 * @param {any[]} grades
 * @param {any[]} decisions
 * @param {number} human
 * @param {any} sheet
 * @returns {{ errors: number, blunders: number, worst: { notation: string, loss: number } | null, losses: number[] }}
 */
export function gameErrors(grades, decisions, human, sheet) {
    /** @type {Map<number, any>} */
    const whose = new Map((decisions ?? []).map((d) => [d.move_id, d]));
    const mine = (grades ?? []).filter((g) => whose.get(g.move_id)?.player === human);
    let errors = 0;
    let blunders = 0;
    /** @type {any} */
    let worst = null;
    for (const g of mine) {
        if (g.grade === 'error') errors++;
        if (g.grade === 'blunder') blunders++;
        if (g.error_mp > 0 && (!worst || g.error_mp > worst.error_mp)) worst = g;
    }
    const losses = mine.map((g) => g.error_mp / 1000);
    if (!worst) return { errors, blunders, worst: null, losses };
    const d = whose.get(worst.move_id);
    const info = (sheet?.actions ?? []).find((/** @type {any} */ a) => a.game_number === d?.game_number && a.move_number === d?.move_number);
    return { errors, blunders, worst: { notation: info?.notation ?? '', loss: worst.error_mp / 1000 }, losses };
}

/**
 * @param {ReturnType<typeof newSeries>} series
 * @param {number} matchId
 * @param {ReturnType<typeof gameErrors>} found
 */
export function withErrors(series, matchId, found) {
    return { ...series, games: series.games.map((g) => (g.matchId === matchId ? { ...g, ...found } : g)) };
}

/**
 * The games whose analysis was cancelled or failed: they wait for it no more.
 * @param {ReturnType<typeof newSeries>} series
 * @param {number[]} matchIds
 */
export function withoutAnalysis(series, matchIds) {
    return { ...series, games: series.games.map((g) => (matchIds.includes(g.matchId) && g.errors === null ? { ...g, unanalysed: true } : g)) };
}

/**
 * The series' balance, from the human's side: games won and lost, points and gammons both ways,
 * and the mean loss of the human's decisions over the games analysed (null when none is).
 * @param {ReturnType<typeof newSeries>} series
 */
export function seriesTally(series) {
    const h = series.human;
    const won = [0, 0];
    const points = [0, 0];
    const gammons = [0, 0];
    let lossSum = 0;
    let decisions = 0;
    for (const g of series.games) {
        if (g.losses) {
            for (const l of g.losses) lossSum += l;
            decisions += g.losses.length;
        }
        if (g.winner < 0) continue;
        const who = g.winner === h ? 0 : 1;
        won[who]++;
        points[who] += g.points;
        if (isGammon(g)) gammons[who]++;
    }
    return { played: series.games.length, won, points, gammons, meanError: decisions > 0 ? lossSum / decisions : null };
}

/**
 * The cube's multiplier: a Position holds its exponent (0 is a cube of 1).
 * @param {any} position
 */
export function cubeMultiplier(position) {
    return 2 ** (position?.cube?.value || 0);
}

/**
 * A loss as the sheet shows it: negative, three decimals.
 * @param {number} loss
 */
export function formatLoss(loss) {
    return `−${Math.abs(loss).toFixed(3)}`;
}
