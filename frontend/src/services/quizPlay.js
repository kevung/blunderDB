// Jouer le coup du quiz SUR LE PLATEAU : un réducteur pur (ni DOM, ni stores,
// ni moteur), auquel `boardInteractions.js` passe le point cliqué.
//
// Aucune règle du backgammon ici : les coups légaux viennent de
// `App.LegalMoves` ; ce module garde ceux compatibles avec ce qui est joué.
//
// `LegalMoves` déduplique par position résultante et ne rend qu'UNE suite de pas
// par plateau : « 8/6 6/2 » y tient lieu de « 8/4 4/2 », autres pas et autre
// ordre compris. Comparer les pas joués à ceux du moteur refuserait donc des
// chemins légaux. Un pas est accepté quand une suite jouable des dés restants
// mène encore au PLATEAU d'un coup du moteur, en autant de pas que lui : deux
// chemins ne se valent que s'ils laissent le même plateau, frappes comprises.
// Le chemin suit les règles du dé (barre d'abord, point tenu, sortie) ; le
// « jouer le plus possible » et le plus grand dé viennent du moteur, dont les
// plateaux bornent toute suite : aucune séquence acceptée n'est illégale.

/** Destination d'un pion sorti. Même sentinelle que `domain.Off`. */
export const OFF = -1;

const NONE = -1;
const BLACK = 0;
const WHITE = 1;
const BLACK_BAR = 25;
const WHITE_BAR = 0;

/**
 * La barre du joueur `color`.
 * @param {number} color
 */
export function barOf(color) {
    return color === BLACK ? BLACK_BAR : WHITE_BAR;
}

/**
 * Une clé comparable pour un pas, la frappe exclue : elle est une conséquence.
 * @param {Step} step
 */
function stepKey(step) {
    return `${step.from}>${step.to}`;
}

/**
 * Le multi-ensemble des pas d'un coup, en table de comptage.
 * @param {Step[]} steps
 * @returns {Map<string, number>}
 */
function tally(steps) {
    const counts = new Map();
    for (const s of steps) counts.set(stepKey(s), (counts.get(stepKey(s)) ?? 0) + 1);
    return counts;
}

/**
 * `sub` est-il contenu dans `sup`, multiplicités comprises ?
 * @param {Map<string, number>} sup
 * @param {Map<string, number>} sub
 */
function contains(sup, sub) {
    for (const [k, n] of sub) {
        if ((sup.get(k) ?? 0) < n) return false;
    }
    return true;
}

/**
 * `plays` : les coups légaux du moteur ; `board` : le plateau APRÈS les pas
 * joués ; `steps` : les pas dans l'ordre de l'utilisateur ; `selected` : le
 * point du prochain pas, s'il est choisi.
 *
 * @typedef {{from: number, to: number, hit?: boolean, die?: number}} Step
 * @typedef {{steps: Step[], notation: string, result: any}} Play
 * `start` : le plateau avant tout pas ; `dice` : le jet de la position (le
 * `rolled` d'une transcription le remplace), qui borne les sorties.
 *
 * @typedef {{plays: Play[], mover: number, board: any, steps: Step[], selected: number|null, start?: any, dice?: number[]|null, rolled?: number[]|null}} PlayState
 */

/**
 * L'état de départ : la position telle qu'elle est posée, rien de joué.
 *
 * @param {any} position la position de la question
 * @param {Play[]} plays les coups légaux rendus par `App.LegalMoves`
 * @returns {PlayState}
 */
export function newPlay(position, plays) {
    return {
        plays: plays ?? [],
        mover: position?.player_on_roll ?? BLACK,
        board: cloneBoard(position?.board),
        start: cloneBoard(position?.board),
        dice: position?.dice ? [position.dice[0], position.dice[1]] : null,
        steps: [],
        selected: null
    };
}

/**
 * Les coups encore atteignables depuis ce qui a été joué.
 * @param {PlayState} state
 * @returns {Play[]}
 */
export function alivePlays(state) {
    const alive = new Set();
    for (const goal of goalsOf(state)) {
        walk(state, goal, state.steps, (key) => {
            for (const play of goal.finals.get(key) ?? []) alive.add(play);
            return false;
        });
    }
    return state.plays.filter((p) => alive.has(p));
}

/**
 * Le coup `steps` d'une liste tenue à part (les candidats d'une transcription,
 * ADR-0052) est-il encore atteignable ? Jugé sur le plateau qu'il laisse, comme
 * les coups du moteur.
 * @param {PlayState} state
 * @param {Step[]} steps
 */
export function stillReaches(state, steps) {
    return goalsOf({ ...state, plays: [{ steps: steps ?? [], notation: '', result: null }] }).some((goal) => walk(state, goal, state.steps, (key) => goal.finals.has(key)));
}

/**
 * Les pas joués sont-ils parmi ceux de `steps`, dans un ordre quelconque ? Pour
 * qui n'a pas le plateau ; avec lui, [stillReaches] accepte aussi les chemins
 * équivalents.
 *
 * @param {Step[]} steps
 * @param {Step[]} played
 */
export function containsSteps(steps, played) {
    return contains(tally(steps ?? []), tally(played ?? []));
}

/**
 * Le coup achevé, s'il y en a un. Rend le coup du moteur, dont la position
 * résultante part au juge, jamais le plateau reconstruit ici.
 * @param {PlayState} state
 * @returns {Play|null}
 */
export function completedPlay(state) {
    const key = boardKey(state.board);
    for (const goal of goalsOf(state)) {
        const play = goal.count === state.steps.length ? goal.finals.get(key)?.[0] : undefined;
        if (play) return play;
    }
    return null;
}

// ── Les chemins ──────────────────────────────────────────────────────────────

/**
 * Where a checker on `point` lands with `die`: past the home board is off.
 * @param {number} point
 * @param {number} die
 * @param {number} mover
 */
export function landing(point, die, mover) {
    const to = mover === BLACK ? point - die : point + die;
    return to <= 0 || to >= 25 ? OFF : to;
}

/**
 * The pips a step covers, a bear-off counting from its point.
 * @param {{from: number, to: number}} step
 * @param {number} mover
 */
export function stepDistance(step, mover) {
    if (step.to === OFF) return mover === BLACK ? step.from : 25 - step.from;
    return mover === BLACK ? step.from - step.to : step.to - step.from;
}

/**
 * Les dés du jet, quatre pour un double ; null quand le jet est inconnu.
 * @param {PlayState} state
 * @returns {number[]|null}
 */
function rollDice(state) {
    const d = state.rolled ?? state.dice;
    if (!d || !(d[0] >= 1) || !(d[1] >= 1)) return null;
    return d[0] === d[1] ? [d[0], d[0], d[0], d[0]] : [d[0], d[1]];
}

/**
 * L'identité d'un plateau, comme `domain.boardKey` : un point vide n'a pas de couleur.
 * @param {any} board
 */
function boardKey(board) {
    let key = '';
    for (const p of board?.points ?? []) key += p.checkers > 0 ? `${p.checkers}${p.color === BLACK ? 'b' : 'w'}` : '.';
    return `${key}|${(board?.bearoff ?? []).join()}`;
}

/**
 * Les plateaux que les coups du moteur laissent, par dés à dépenser et nombre de pas.
 * @typedef {{ dice: number[], count: number, finals: Map<string, Play[]> }} Goal
 */

/** @type {WeakMap<Play[], { start: any, roll: string, goals: Goal[] }>} */
const goalCache = new WeakMap();

/**
 * Les buts du coup en cours. Jet inconnu : chaque coup porte les siens, lus de
 * la distance de ses pas.
 * @param {PlayState} state
 * @returns {Goal[]}
 */
function goalsOf(state) {
    const start = state.start ?? state.board;
    const roll = rollDice(state);
    const cached = goalCache.get(state.plays);
    if (cached && cached.start === start && cached.roll === String(roll)) return cached.goals;

    /** @type {Map<string, Goal>} */
    const goals = new Map();
    for (const play of state.plays) {
        const dice = roll ?? play.steps.map((s) => stepDistance(s, state.mover)).sort((a, b) => a - b);
        const id = `${dice}/${play.steps.length}`;
        const goal = goals.get(id) ?? { dice, count: play.steps.length, finals: new Map() };
        goals.set(id, goal);
        const key = boardKey(play.steps.reduce((b, s) => applyStep(b, s, state.mover), start));
        goal.finals.set(key, [...(goal.finals.get(key) ?? []), play]);
    }
    const entry = { start, roll: String(roll), goals: [...goals.values()] };
    goalCache.set(state.plays, entry);
    return entry.goals;
}

/**
 * Le joueur a-t-il un pion sur l'un des points de `where` ?
 * @param {any} board
 * @param {number} mover
 * @param {(p: number) => boolean} where
 */
function anyChecker(board, mover, where) {
    const pts = board?.points ?? [];
    for (let i = 0; i < pts.length; i++) {
        if (where(i) && pts[i]?.checkers > 0 && pts[i].color === mover) return true;
    }
    return false;
}

/**
 * Les dés (valeurs) qui jouent `step` sur `board` parmi `left` ; un pas qui
 * porte son dé (`die`) ne se joue que de celui-là.
 * @param {any} board
 * @param {number} mover
 * @param {Step} step
 * @param {number[]} left
 * @returns {number[]}
 */
function diceFor(board, mover, step, left) {
    const p = board?.points?.[step.from];
    if (!p || p.checkers <= 0 || p.color !== mover) return [];
    const bar = barOf(mover);
    if (step.from !== bar && anyChecker(board, mover, (i) => i === bar)) return [];
    const dice = [...new Set(left)].filter((die) => !step.die || die === step.die);
    const d = stepDistance(step, mover);
    if (step.to !== OFF) {
        const to = board.points[step.to];
        if (!to || (to.checkers >= 2 && to.color !== mover)) return [];
        return dice.filter((die) => die === d);
    }
    // Sortie : tous les pions dans le jan, celui-ci compris.
    const outside = mover === BLACK ? (/** @type {number} */ i) => i > 6 : (/** @type {number} */ i) => i < 19;
    if (anyChecker(board, mover, outside)) return [];
    const farther = anyChecker(board, mover, mover === BLACK ? (i) => i > step.from : (i) => i < step.from);
    return dice.filter((die) => die === d || (die > d && !farther));
}

/**
 * Joue `seq`, puis toute suite jouable des dés restants, jusqu'au nombre de pas
 * de `goal` ; `visit` reçoit chaque plateau final et arrête tout en rendant vrai.
 * @param {PlayState} state
 * @param {Goal} goal
 * @param {Step[]} seq
 * @param {(key: string) => boolean} visit
 * @returns {boolean}
 */
function walk(state, goal, seq, visit) {
    const { mover } = state;
    const seen = new Set();
    /**
     * @param {any} board
     * @param {number[]} left
     * @param {number} depth
     * @returns {boolean}
     */
    const from = (board, left, depth) => {
        const key = boardKey(board);
        if (seen.has(`${depth}/${left}/${key}`)) return false;
        seen.add(`${depth}/${left}/${key}`);
        if (depth === goal.count) return visit(key);
        const next = depth < seq.length ? [seq[depth]] : openSteps(board, mover, left);
        for (const step of next) {
            for (const die of diceFor(board, mover, step, left)) {
                const i = left.indexOf(die);
                if (from(applyStep(board, step, mover), [...left.slice(0, i), ...left.slice(i + 1)], depth + 1)) return true;
            }
        }
        return false;
    };
    return seq.length <= goal.count && from(state.start ?? state.board, goal.dice, 0);
}

/**
 * Les pas d'un dé à essayer sur `board` ; [diceFor] dit ceux qui se jouent.
 * @param {any} board
 * @param {number} mover
 * @param {number[]} left
 * @returns {Step[]}
 */
function openSteps(board, mover, left) {
    /** @type {Step[]} */
    const out = [];
    for (let from = 0; from < board.points.length; from++) {
        const p = board.points[from];
        if (!(p.checkers > 0) || p.color !== mover) continue;
        for (const die of new Set(left)) out.push({ from, to: landing(from, die, mover), die });
    }
    return out;
}

/**
 * @param {PlayState} state
 * @param {number} point
 */
function hasMoverChecker(state, point) {
    const p = state.board?.points?.[point];
    return !!p && p.checkers > 0 && p.color === state.mover;
}

/**
 * Joue un pas de `from` vers `to`, ou rend l'état inchangé si aucun coup du
 * moteur n'est plus atteignable ensuite. `die` : le dé que le geste dépense,
 * gardé sur le pas ; sans lui (un glissé), tout dé qui joue le pas convient.
 * @param {PlayState} state
 * @param {number} from
 * @param {number} to
 * @param {number} [die]
 * @returns {PlayState}
 */
export function playHop(state, from, to, die) {
    if (!hasMoverChecker(state, from)) return state;
    /** @type {Step} */
    const step = die ? { from, to, die } : { from, to };
    const steps = [...state.steps, step];
    if (!goalsOf(state).some((goal) => walk(state, goal, steps, (key) => goal.finals.has(key)))) return state;
    return { ...state, board: applyStep(state.board, step, state.mover), steps, selected: null };
}

/**
 * Joue des pas écrits (une notation tapée) dans un ordre légal, s'il en existe
 * un : l'ordre d'écriture ne compte pas, seul celui des gestes au plateau est
 * imposé. L'ordre écrit est essayé d'abord ; sans ordre qui les joue tous,
 * rend l'état qui en joue le plus.
 * @param {PlayState} state
 * @param {{from: number, to: number}[]} steps
 * @returns {{ state: PlayState, all: boolean }}
 */
export function playStepsInAnyOrder(state, steps) {
    let best = state;
    /**
     * @param {PlayState} at
     * @param {{from: number, to: number}[]} left
     * @returns {boolean}
     */
    const walk = (at, left) => {
        if (at.steps.length > best.steps.length) best = at;
        if (left.length === 0) return true;
        const tried = new Set();
        for (let i = 0; i < left.length; i++) {
            const key = `${left[i].from}>${left[i].to}`;
            if (tried.has(key)) continue;
            tried.add(key);
            const next = playHop(at, left[i].from, left[i].to);
            if (next !== at && walk(next, [...left.slice(0, i), ...left.slice(i + 1)])) return true;
        }
        return false;
    };
    const all = walk(state, steps);
    return { state: best, all };
}

/**
 * Annule le dernier pas joué, en rejouant les autres depuis le début.
 * @param {PlayState} state
 * @param {any} position
 * @returns {PlayState}
 */
export function undoLast(state, position) {
    if (state.steps.length === 0) return state;
    const kept = state.steps.slice(0, -1);
    let next = newPlay(position, state.plays);
    for (const s of kept) next = playHop(next, s.from, s.to, s.die);
    return next;
}

/**
 * Remet le plateau tel que la question le pose.
 * @param {PlayState} state
 * @param {any} position
 * @returns {PlayState}
 */
export function resetPlay(state, position) {
    return newPlay(position, state.plays);
}

// ── Le plateau affiché ───────────────────────────────────────────────────────
// Reconstruit pour l'affichage seulement ; le juge reçoit la position du moteur.

/** @param {any} board */
function cloneBoard(board) {
    return {
        points: (board?.points ?? []).map((/** @type {any} */ p) => ({ ...p })),
        bearoff: [...(board?.bearoff ?? [0, 0])]
    };
}

/**
 * Le plateau après `step`, frappe comprise. N'altère pas celui qu'on lui donne.
 * @param {any} board
 * @param {Step} step
 * @param {number} mover
 */
export function applyStep(board, step, mover) {
    const next = cloneBoard(board);
    const from = next.points[step.from];
    from.checkers -= 1;
    if (from.checkers <= 0) {
        from.checkers = 0;
        from.color = NONE;
    }

    if (step.to === OFF) {
        next.bearoff[mover] += 1;
        return next;
    }

    const to = next.points[step.to];
    const opponent = mover === BLACK ? WHITE : BLACK;
    if (to.color === opponent && to.checkers === 1) {
        const bar = next.points[barOf(opponent)];
        bar.checkers += 1;
        bar.color = opponent;
        to.checkers = 0;
        to.color = NONE;
    }
    to.checkers += 1;
    to.color = mover;
    return next;
}
