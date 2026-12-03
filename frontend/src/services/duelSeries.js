// duelSeries.js — a Duel en série : le même Duel rejoué N fois (ou en boucle), chaque partie
// repartant des mêmes `duel.Settings`, donc de la même position de départ. La série n'est pas un
// objet de l'Arbitre : chaque partie est un Duel ordinaire, écrit ou jeté comme les autres ; la
// série n'en garde que le résultat, pour la liste et le bilan. Ce module est pur : l'enchaînement
// vit dans duelService.js.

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
 * A series just started.
 * @param {number} total the games to play, 0 for endless
 * @param {any} settings the `duel.Settings` every game is created with
 * @param {number} human the human Side (0 or 1)
 * @param {[string, string]} names the players, in player order
 */
export function newSeries(total, settings, human, names) {
    return { total, settings, human, names, games: /** @type {SeriesGame[]} */ ([]), countdown: 0, done: false, lastSheet: /** @type {any} */ (null) };
}

/**
 * @typedef {object} SeriesGame
 * @property {number} number      1-based, in the series
 * @property {number} winner      the winning Side (0 or 1), -1 when nobody won
 * @property {number} kind        1 single, 2 gammon, 3 backgammon (of the Duel's last game)
 * @property {number} points      the points the winner took in the Duel
 * @property {number} matchId     the Match written, 0 when nothing was
 * @property {number|null} errors the human's errors and blunders, null until analysed
 * @property {number|null} blunders
 * @property {{ notation: string, loss: number } | null} worst  the human's worst decision
 * @property {number[] | null} losses every human decision's loss, null until analysed
 */

/**
 * What a finished Duel gives its series: who won, how, for how many points. A Duel of several
 * games (a match) is won by the Side ahead at its end, its kind that of its last game.
 * @param {any} state a `duel.State` that has ended
 * @param {any} sheet its match sheet (`transcript.Annotated`)
 * @returns {{ winner: number, kind: number, points: number }}
 */
export function gameOutcome(state, sheet) {
    /** @type {any[]} */
    const games = (state?.games ?? []).filter((/** @type {any} */ g) => g.finished && g.winner !== 0);
    if (games.length === 0) return { winner: -1, kind: 0, points: 0 };
    const won = [0, 0];
    for (const g of games) won[g.winner === 1 ? 0 : 1] += g.points_won;
    const last = games[games.length - 1];
    const winner = won[0] === won[1] ? (last.winner === 1 ? 0 : 1) : won[0] > won[1] ? 0 : 1;
    return { winner, kind: lastGameKind(last, sheet), points: won[winner] };
}

/**
 * Single, gammon or backgammon: the resignation's level, a pass or a forfeit a single, otherwise the
 * points over the cube the game ended on.
 * @param {any} game a `transcript.GameInfo`
 * @param {any} sheet
 */
function lastGameKind(game, sheet) {
    const actions = sheet?.document?.actions ?? [];
    const infos = sheet?.actions ?? [];
    const lastIndex = game.last >= 0 ? game.last : -1;
    const action = actions[lastIndex];
    if (action?.kind === 'resign') return clampKind(action.level || 1);
    if (action?.kind === 'pass' || action?.kind === 'forfeit') return 1;
    for (let i = lastIndex; i >= 0 && i >= game.first; i--) {
        const info = infos[i];
        if (!info?.has_position) continue;
        const cube = info.before?.cube?.value || 1;
        return clampKind(Math.round(game.points_won / cube));
    }
    return 1;
}

/** @param {number} k */
function clampKind(k) {
    return Math.min(3, Math.max(1, k || 1));
}

/**
 * The series with one more game played.
 * @param {ReturnType<typeof newSeries>} series
 * @param {{ winner: number, kind: number, points: number }} outcome
 * @param {number} matchId
 * @param {any} sheet the game's sheet, kept to review it and name its worst play
 */
export function recordGame(series, outcome, matchId, sheet) {
    /** @type {SeriesGame} */
    const game = { number: series.games.length + 1, ...outcome, matchId, errors: null, blunders: null, worst: null, losses: null };
    const games = [...series.games, game];
    const done = series.total > 0 && games.length >= series.total;
    return { ...series, games, done, lastSheet: sheet };
}

/**
 * The human's errors in one recorded game, from its analysis: the grades (`storage.MoveGrade`)
 * say error or blunder and by how much, the decision list (`storage.DecisionLoss`) whose they
 * are, the sheet how the play was written.
 * @param {any[]} grades
 * @param {any[]} decisions
 * @param {number} human
 * @param {any} sheet
 * @returns {{ errors: number, blunders: number, worst: { notation: string, loss: number } | null, losses: number[] } | null} null while unanalysed
 */
export function gameErrors(grades, decisions, human, sheet) {
    /** @type {Map<number, any>} */
    const whose = new Map((decisions ?? []).map((d) => [d.move_id, d]));
    const mine = (grades ?? []).filter((g) => whose.get(g.move_id)?.player === human);
    const analysed = (decisions ?? []).some((d) => d.player === human && d.mwc_loss != null) || mine.some((g) => g.error_mp > 0);
    if (!analysed) return null;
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
    if (!found) return series;
    return { ...series, games: series.games.map((g) => (g.matchId === matchId ? { ...g, ...found } : g)) };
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
        if (g.winner < 0) continue;
        const who = g.winner === h ? 0 : 1;
        won[who]++;
        points[who] += g.points;
        if (g.kind >= 2) gammons[who]++;
        if (g.losses) {
            for (const l of g.losses) lossSum += l;
            decisions += g.losses.length;
        }
    }
    return { played: series.games.length, won, points, gammons, meanError: decisions > 0 ? lossSum / decisions : null };
}

/**
 * A loss as the sheet shows it: negative, three decimals.
 * @param {number} loss
 */
export function formatLoss(loss) {
    return `−${Math.abs(loss).toFixed(3)}`;
}
