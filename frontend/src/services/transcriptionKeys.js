/**
 * transcriptionKeys.js — la machine à états du clavier de la Transcription
 * (ux.md §3), en fonction PURE : `pressKey(state, event, contexte)` rend
 * l'état suivant et les gestes à envoyer au moteur Go ; le panneau ne porte
 * aucune règle.
 *
 * Pure parce que le budget d'ux.md §4.1 est un compte de touches, mesurable
 * seulement en appelant `pressKey` (`transcriptionKeys.turn.test.js`).
 *
 * Deux règles portent le budget :
 * - au second dé, les coups légaux sont classés en 0-ply et le premier est
 *   présélectionné, sans confirmation ;
 * - la touche chiffrée dépend du [MODE], affiché en permanence sur la barre
 *   (ADR-0092) : en Saisie elle VALIDE le candidat puis ouvre le jet suivant ;
 *   sur une décision existante elle RECOMMENCE le jet sur place et Entrée
 *   valide. Le dernier coup d'une partie se valide par Entrée.
 * La machine ne connaît pas le document (fonctionnel.md §1.2) : le panneau
 * lui donne le mode ([transcriptionMode]).
 *
 * Les candidats viennent du moteur : la machine pose `awaitingCandidates`,
 * le panneau répond par [applyCandidates]. Un jet sans coup légal crée
 * l'Action `dance`.
 *
 * Videau : `d`, `t`, `p` coûtent une touche car le moteur valide seul le
 * candidat en attente (`transcript.cubeGesture`, ux.md §4.2). `r` l'efface au
 * contraire : sans Entrée, c'est celui qui a lancé qui abandonne. Elle ouvre un
 * état qui attend un niveau et rend l'état d'avant sur `Échap`. La souris
 * passe par [cubeGesture], [beginResign], [resignWithLevel], même règle. Rien
 * n'est refusé : une offre illégale est marquée en Incohérence (ADR-0044,
 * fonctionnel.md §1.4). `t`/`p` exigent une offre en face, sinon la touche
 * remonte au répartiteur (`p` = pips).
 *
 * Gala : `f` demande au panneau un jet qui ne fait pas rentrer le joueur au
 * trait ([DANCE_ROLLS]) ; saisi comme deux chiffres, il devient la danse.
 *
 * Correction : `h`/`l`, `i`/`a`, `x`/`Suppr`, `s` partent de TOUT état (ux.md
 * §3, ligne « tout » ; §4.3). `Ctrl+Z`/`Ctrl+Maj+Z` sont liés par le
 * répartiteur (`isAlwaysGlobal`) mais nommés ici (COMMAND.UNDO/REDO).
 *
 * Clavier (utils/keys.js) : chiffres par `event.code` (AZERTY), lettres par
 * `event.key`.
 */

import { isBareLetter } from '../utils/keys.js';

/** Les cinq états d'ux.md §3. */
export const PHASE = Object.freeze({
    /** Dés attendus, aucun dé saisi. */
    DICE: 'dice',
    /** Dés attendus, un dé saisi. */
    DIE1: 'die1',
    /** Jet saisi, premier candidat présélectionné. */
    ROLL: 'roll',
    /**
     * Liste touchée par l'utilisateur, pour que le panneau ne réécrive pas la
     * sélection. Ne change pas le sens du chiffre (ADR-0048 décision 1).
     */
    CANDIDATE: 'candidate',
    /**
     * Résignation annoncée, niveau attendu (`1`/`2`/`3`, `Échap` annule). Seul
     * état qui détourne les chiffres des dés, d'où un état et non un drapeau.
     */
    RESIGN: 'resign'
});

/**
 * Les deux modes de la Transcription (ADR-0092). Saisie : le Cursor est en bout
 * de document (ou sur une insertion), un chiffre sur un jet saisi valide puis
 * ouvre le jet suivant. Correction : le Cursor est sur une décision existante,
 * un chiffre retape son jet sur place. Aucune touche n'est avalée dans l'un ni
 * dans l'autre ; l'indicateur de la barre dit l'effet d'Entrée et des chiffres.
 */
export const MODE = Object.freeze({
    ENTRY: 'entry',
    EDIT: 'edit'
});

/**
 * Le mode au Cursor : Correction sur une décision existante, Saisie ailleurs.
 *
 * @param {any} annotated
 * @returns {string}
 */
export function transcriptionMode(annotated) {
    return annotated?.entry?.replacing === true ? MODE.EDIT : MODE.ENTRY;
}

/** Les gestes que la machine demande ; le panneau les traduit en appels Go. */
export const COMMAND = Object.freeze({
    DIE: 'die',
    CLEAR: 'clear',
    VALIDATE: 'validate',
    SELECT: 'select',
    /**
     * Coup posé par ses pas plutôt que par un rang : joué au plateau, ou
     * illégal. Aucune touche ne le produit ; nommé ici pour que le panneau
     * traduise tous les gestes au même endroit.
     */
    ENTER_PLAY: 'enter_play',
    DANCE: 'dance',
    /**
     * `f` : le joueur au trait fait gala. Le jet dansant dépend des coups
     * légaux, que seul le générateur connaît : le panneau le cherche
     * ([DANCE_ROLLS], [onBar]) puis le saisit comme un jet tapé.
     */
    DANCE_ROLL: 'dance_roll',
    DOUBLE: 'double',
    TAKE: 'take',
    PASS: 'pass',
    RESIGN: 'resign',
    /** `r` puis `4` : le camp au trait abandonne le match entier, rien ne suit. */
    FORFEIT: 'forfeit',
    CURSOR_BACK: 'cursor_back',
    CURSOR_FORWARD: 'cursor_forward',
    /** Un clic, `Fin` : le Cursor posé d'un coup sur l'arrêt visé (`index`, `hole`). */
    CURSOR_TO: 'cursor_to',
    /** Le coup que la vidéo ne faisait que montrer devient choisi, sans rien écrire. */
    CHOOSE: 'choose',
    /** `Fin` : le Cursor rejoint le bout du document, donc la Saisie. */
    CURSOR_END: 'cursor_end',
    /** `e` : rouvrir la décision au Cursor, son coup tapé en texte (ADR-0052). */
    EDIT: 'edit',
    INSERT_BEFORE: 'insert_before',
    INSERT_AFTER: 'insert_after',
    DELETE: 'delete',
    /** Les décisions sélectionnées, `slots`, retirées d'un seul geste. */
    DELETE_MANY: 'delete_many',
    /** Le double et la prise que personne n'a notés, devant le jet `index`, d'un seul geste. */
    DOUBLE_TAKE_BEFORE: 'double_take_before',
    /**
     * Sur une fin de partie proposée : `1`/`2`/`4`/`8` disent la valeur du videau (`value`),
     * `+` la double et `−` la divise (`step`).
     */
    CUBE_VALUE: 'cube_value',
    /** Le jet `index` sans son coup, puis l'abandon de son joueur au niveau `level` : le reste de la partie part. */
    RESIGN_AFTER_ROLL: 'resign_after_roll',
    FLIP_SIDE: 'flip_side',
    /** Cette Action et les suivantes, jusqu'à la fin de la partie : un jet oublié ou tapé deux fois. */
    FLIP_ONWARD: 'flip_onward',
    UNDO: 'undo',
    REDO: 'redo'
});

/**
 * Les sortes d'Action saisies par deux dés. Exporté pour que le panneau n'en
 * tienne pas une seconde liste.
 */
export const DICE_KINDS = new Set(['checker', 'dance']);

/**
 * L'ordre fixe où `f` cherche un jet qui danse : les non-doubles d'abord, car
 * un double ne danse que si UN seul point d'entrée est fermé et dirait plus
 * que « ne rentre pas ». Chaque paire est [petit dé, gros dé].
 */
export const DANCE_ROLLS = Object.freeze([
    ...[1, 2, 3, 4, 5].flatMap((low) => [2, 3, 4, 5, 6].filter((high) => high > low).map((high) => Object.freeze([low, high]))),
    ...[1, 2, 3, 4, 5, 6].map((die) => Object.freeze([die, die]))
]);

/**
 * Le joueur au trait a-t-il un pion sur la barre ? Noir (0) a sa barre au
 * point 25, Blanc (1) au point 0 (domain.BlackBar / domain.WhiteBar).
 *
 * @param {any} position
 * @returns {boolean}
 */
export function onBar(position) {
    const side = position?.player_on_roll;
    if (side !== 0 && side !== 1) return false;
    const bar = position?.board?.points?.[side === 0 ? 25 : 0];
    return (bar?.checkers ?? 0) > 0 && bar.color === side;
}

/**
 * Le niveau d'une résignation : simple, gammon, backgammon ; au-delà, le
 * match entier ([FORFEIT_LEVEL]).
 */
const RESIGN_LEVELS = new Set([1, 2, 3]);

/**
 * Le « niveau » qui abandonne le match : il suit backgammon sur la rangée des
 * chiffres, et le moteur en fait un `forfeit`, non une résignation.
 */
export const FORFEIT_LEVEL = 4;

/**
 * @typedef {{phase: string, dice: number[], selected: number, candidateCount: number, awaitingCandidates: boolean, resume: KeyState|null}} KeyState
 */

/**
 * @typedef {{kind: string, value?: number, index?: number, step?: number}} KeyCommand
 */

/**
 * @typedef {{handled: boolean, state: KeyState, commands: KeyCommand[]}} KeyResult
 */

/**
 * L'état initial.
 *
 * @returns {KeyState}
 */
export function initialKeyState() {
    return {
        phase: PHASE.DICE,
        dice: [0, 0],
        selected: 0,
        candidateCount: 0,
        awaitingCandidates: false,
        // L'état à rendre si la résignation est abandonnée par Échap. Nul
        // partout ailleurs : seule la phase RESIGN en pose un.
        resume: null
    };
}

/**
 * Le dé qu'une touche désigne (positionnel : `Digit3` = `Numpad3` = 3), ou 0.
 *
 * @param {KeyboardEvent} event
 * @returns {number} 1 à 6, ou 0
 */
export function dieOf(event) {
    if (event.ctrlKey || event.metaKey || event.altKey) return 0;
    const m = /^(?:Digit|Numpad)([1-6])$/.exec(event.code ?? '');
    return m ? Number(m[1]) : 0;
}

/**
 * +1 / −1 / 0 : `h`/`l` et gauche/droite. Horizontal parce que les deux
 * colonnes du Transcript sont les deux camps ; `j`/`k` restent aux candidats.
 *
 * @param {KeyboardEvent} event
 * @returns {number}
 */
export function cursorDelta(event) {
    if (isBareLetter(event, 'h') || event.key === 'ArrowLeft') return -1;
    if (isBareLetter(event, 'l') || event.key === 'ArrowRight') return 1;
    return 0;
}

/**
 * Le geste qui pose le Cursor sur l'Action `index` (sur le trou devant elle si
 * `hole`), aucun s'il y est déjà. Un seul geste quelle que soit la distance :
 * un pas par Action ferait un aller-retour et un rendu du plateau chacun. Une
 * Action seulement montrée par la vidéo se choisit par le même geste, sur place.
 *
 * @param {any} annotated
 * @param {number} index
 * @param {boolean} [hole]
 * @returns {{kind: string, index?: number, hole?: boolean}[]}
 */
export function cursorCommands(annotated, index, hole = false) {
    if (!annotated?.shown && currentStop(annotated) === cursorStop(annotated, index, hole)) return [];
    return [{ kind: COMMAND.CURSOR_TO, index, hole }];
}

/**
 * L'Action `index` suit-elle un trou (l'Incohérence `double_turn`), case où le
 * Cursor s'arrête (ADR-0054) ?
 *
 * @param {any} annotated
 * @param {number} index
 */
export function holeBefore(annotated, index) {
    const info = (annotated?.actions ?? [])[index];
    return !!info?.inconsistencies?.some((/** @type {{kind: string}} */ f) => f.kind === 'double_turn');
}

/**
 * Le rang d'un arrêt du Cursor dans l'ordre de `h`/`l` : chaque Action,
 * précédée de son trou s'il y en a un, puis le bout du document. Un trou
 * traversé est un pas de plus (ADR-0054).
 *
 * @param {any} annotated
 * @param {number} index - l'Action visée, ou celle devant laquelle est le trou
 * @param {boolean} [hole] - le trou devant l'Action plutôt qu'elle
 */
export function cursorStop(annotated, index, hole = false) {
    let rank = index;
    for (let i = 0; i < index; i++) if (holeBefore(annotated, i)) rank++;
    if (!hole && holeBefore(annotated, index)) rank++;
    return rank;
}

/**
 * L'Action devant laquelle une insertion est ouverte, ou -1.
 *
 * @param {any} annotated
 */
export function insertingBefore(annotated) {
    const e = annotated?.entry;
    return e?.replacing === false && e.at < (annotated.actions?.length ?? 0) ? e.at : -1;
}

/**
 * Le rang où le Cursor est : sur le trou si une insertion y est ouverte, entre deux arrêts sur
 * une insertion ailleurs, qui n'est pas l'Action qu'elle repousse.
 *
 * @param {any} annotated
 */
export function currentStop(annotated) {
    const at = annotated?.cursor ?? 0;
    const slot = insertingBefore(annotated) === at;
    const onHole = slot && holeBefore(annotated, at);
    return cursorStop(annotated, at, onHole) - (slot && !onHole ? 0.5 : 0);
}

/**
 * +1 / −1 / 0 : `j`/`k` et bas/haut.
 *
 * @param {KeyboardEvent} event
 * @returns {number}
 */
export function selectionDelta(event) {
    if (isBareLetter(event, 'j') || event.key === 'ArrowDown') return 1;
    if (isBareLetter(event, 'k') || event.key === 'ArrowUp') return -1;
    return 0;
}

/**
 * La touche ne me concerne pas : elle remonte au répartiteur.
 *
 * @param {KeyState} state
 * @returns {KeyResult}
 */
const ignored = (state) => ({ handled: false, state, commands: [] });
/**
 * La touche est à moi, sans rien à faire.
 *
 * @param {KeyState} state
 * @returns {KeyResult}
 */
const swallowed = (state) => ({ handled: true, state, commands: [] });

/**
 * @param {number} n
 * @param {number} max
 */
const clamp = (n, max) => Math.min(Math.max(n, 0), max);

/**
 * @param {KeyState} state - l'état rendu par `initialKeyState` ou par un appel précédent
 * @param {KeyboardEvent} event
 * @param {{expects?: string, mode?: string, editing?: boolean, shown?: boolean, cubeEnd?: boolean}} context -
 *   `expects` : la sorte d'Action attendue au Cursor, vide après le match (`annotated.entry.kind`,
 *   à défaut `annotated.next.expects`) ; `mode` : [MODE] au Cursor
 *   ([transcriptionMode]) ; `editing` : le Cursor tient une cellule sans dé
 *   tapé ; `shown` : l'Action sous le Cursor est seulement montrée par la vidéo,
 *   le reste du contexte étant celui du bout du document, où va ce qui est tapé ;
 *   `cubeEnd` : le Cursor est sur une fin de partie proposée, les chiffres y disent le videau.
 * @returns {KeyResult}
 */
export function pressKey(state, event, { expects = 'checker', mode = MODE.ENTRY, editing = false, shown = false, cubeEnd = false } = {}) {
    // PHASE.RESIGN capte tout jusqu'à son niveau : les chiffres y sont des
    // niveaux, pas des dés.
    if (state.phase === PHASE.RESIGN) return resignLevel(state, event);

    // Le Cursor se déplace depuis tout état (après RESIGN, modal) et réarme
    // la machine ; le panneau la recharge sur l'Action visée.
    const step = cursorDelta(event);
    if (step !== 0) {
        return {
            handled: true,
            state: initialKeyState(),
            commands: [{ kind: step < 0 ? COMMAND.CURSOR_BACK : COMMAND.CURSOR_FORWARD }]
        };
    }
    if (event.key === 'End' && !event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey) {
        return { handled: true, state: initialKeyState(), commands: [{ kind: COMMAND.CURSOR_END }] };
    }
    if (isBareLetter(event, 'e')) {
        return { handled: true, state, commands: [{ kind: COMMAND.EDIT }] };
    }

    // Les quatre gestes de correction, aussi depuis « tout état » (ux.md §3,
    // budgets §4.3). Lus avant les dés : ce ne sont pas des chiffres, et une
    // saisie de jet à moitié tapée n'empêche pas la relecture.
    const edit = editCommand(event);
    if (shown && (edit === COMMAND.DELETE || edit === COMMAND.FLIP_SIDE || event.key === 'Enter' || selectionDelta(event) !== 0)) {
        // Une touche qui agirait sur l'Action montrée la choisit d'abord ; la suivante agit.
        return { handled: true, state, commands: [{ kind: COMMAND.CHOOSE }] };
    }
    if (edit) {
        return { handled: true, state: initialKeyState(), commands: [{ kind: edit }] };
    }

    // Sur une fin de partie proposée, les chiffres du videau ne sont pas des dés : aucun jet
    // ne s'y tape. Lu avant la fin du match, qui suit souvent cette fin. Une fin que la vidéo
    // ne fait que montrer n'est pas choisie : les chiffres vont au jet tapé au bout.
    const cube = cubeEnd && !shown ? cubeCommand(event) : null;
    if (cube) return { handled: true, state: initialKeyState(), commands: [cube] };

    // Match gagné, Cursor au bout : plus rien n'est attendu, seule la relecture reste.
    if (!expects) return ignored(state);

    // `r` ouvre l'attente du niveau depuis tout état ; `Échap` rend l'état
    // d'avant intact (ux.md §3).
    if (isBareLetter(event, 'r')) {
        return { handled: true, ...beginResign(state) };
    }

    // `d` double depuis tout état (une touche : le moteur valide d'abord le
    // candidat en attente). Jamais avalée pour videau impossible — Incohérence
    // marquée, jamais refusée (ADR-0044, fonctionnel.md §1.4).
    if (isBareLetter(event, 'd')) {
        return { handled: true, ...cubeGesture(state, COMMAND.DOUBLE) };
    }

    // `t`/`p` répondent à une offre et CORRIGENT la cellule au Cursor (le
    // moteur écrit au rang de l'Entry, sans supprimer ni insérer). Hors de ces
    // cas la touche reste disponible au répartiteur global (`p` = pips).
    if (expects === 'take' || editing) {
        if (isBareLetter(event, 't')) return { handled: true, ...cubeGesture(state, COMMAND.TAKE) };
        if (isBareLetter(event, 'p')) return { handled: true, ...cubeGesture(state, COMMAND.PASS) };
    }

    // `f` : la danse se saisit comme un jet, donc seulement où des dés sont attendus.
    if (isBareLetter(event, 'f') && DICE_KINDS.has(expects)) {
        return { handled: true, state, commands: [{ kind: COMMAND.DANCE_ROLL }] };
    }

    // `j`/`k` sont à la liste des candidats, qu'elle existe ou non : sans
    // elle la touche reste prise, sinon elle remonterait au répartiteur
    // global et parcourrait la bibliothèque.
    const delta = selectionDelta(event);
    if (delta !== 0) return moveSelection(state, delta);

    // Une réponse à un double n'est pas une saisie de dés : ses touches sont
    // `t`/`p`, traitées juste au-dessus.
    if (!DICE_KINDS.has(expects)) return ignored(state);

    const die = dieOf(event);
    if (die > 0) return enterDie(shown ? initialKeyState() : state, die, mode);

    if (event.key === 'Enter') {
        // Entrée valide seule : le dernier coup d'une partie n'a pas de tour
        // suivant pour porter sa validation (ux.md §3).
        if (state.phase !== PHASE.ROLL && state.phase !== PHASE.CANDIDATE) return ignored(state);
        return { handled: true, state: initialKeyState(), commands: [{ kind: COMMAND.VALIDATE }] };
    }

    // Retour arrière efface les dés et reste prise même à vide (ailleurs elle
    // réinitialise le plateau). Échap n'est prise que s'il y a une saisie à
    // abandonner, sinon elle ferme le panneau.
    if (event.key === 'Backspace' || event.key === 'Escape') {
        if (shown || state.phase === PHASE.DICE) {
            return event.key === 'Backspace' ? swallowed(state) : ignored(state);
        }
        return {
            handled: true,
            state: initialKeyState(),
            commands: [{ kind: COMMAND.CLEAR }]
        };
    }

    return ignored(state);
}

/**
 * La valeur du videau d'une touche, ou null : `1`/`2`/`4`/`8` par `event.code` (pavé compris),
 * `+`/`-` par le caractère produit, qui ne dépend pas de la disposition (le `-` d'AZERTY est
 * sur la touche `Digit6`, d'où le caractère lu avant le code).
 *
 * @param {KeyboardEvent} event
 * @returns {KeyCommand | null}
 */
function cubeCommand(event) {
    if (event.ctrlKey || event.metaKey || event.altKey) return null;
    if (event.key === '+' || event.code === 'NumpadAdd') return { kind: COMMAND.CUBE_VALUE, step: 1 };
    if (event.key === '-' || event.code === 'NumpadSubtract') return { kind: COMMAND.CUBE_VALUE, step: -1 };
    const m = /^(?:Digit|Numpad)([1248])$/.exec(event.code ?? '');
    return m ? { kind: COMMAND.CUBE_VALUE, value: Number(m[1]) } : null;
}

/**
 * Le geste de correction d'une touche, ou null : `i` insère devant, `a`
 * derrière, `x`/`Suppr` suppriment, `s` change le camp. Rien n'est refusé ni
 * réparé (ADR-0044) ; la suppression est annulable par `Ctrl+Z`, sans
 * confirmation.
 *
 * @param {KeyboardEvent} event
 * @returns {string|null}
 */
function editCommand(event) {
    if (isBareLetter(event, 'i')) return COMMAND.INSERT_BEFORE;
    if (isBareLetter(event, 'a')) return COMMAND.INSERT_AFTER;
    if (isBareLetter(event, 'x')) return COMMAND.DELETE;
    if (isBareLetter(event, 's')) return COMMAND.FLIP_SIDE;
    if (event.key === 'Delete' && !event.ctrlKey && !event.metaKey && !event.altKey) return COMMAND.DELETE;
    return null;
}

/**
 * Le niveau d'une résignation : `1`/`2`/`3` la crée, `Échap` rend l'état
 * d'avant, tout le reste est avalé. Le camp est celui au trait, que seul le
 * moteur connaît.
 *
 * @param {KeyState} state
 * @param {KeyboardEvent} event
 * @returns {KeyResult}
 */
function resignLevel(state, event) {
    if (event.key === 'Escape') return { handled: true, ...cancelResign(state) };
    // Enter takes the commonest level, a single game.
    const level = event.key === 'Enter' && !event.ctrlKey && !event.metaKey ? 1 : dieOf(event);
    if (!RESIGN_LEVELS.has(level) && level !== FORFEIT_LEVEL) return swallowed(state);
    return { handled: true, ...resignWithLevel(state, level) };
}

/**
 * Un geste de videau au clic, même corps que `d`/`t`/`p` : pas de `validate`,
 * le moteur valide seul, rien n'est jugé (ADR-0044). C'est le panneau qui
 * éteint un bouton sans objet.
 *
 * @param {KeyState} state
 * @param {string} kind - COMMAND.DOUBLE, COMMAND.TAKE ou COMMAND.PASS
 * @returns {{state: KeyState, commands: KeyCommand[]}}
 */
export function cubeGesture(state, kind) {
    return { state: initialKeyState(), commands: [{ kind }] };
}

/**
 * La résignation annoncée (`r` ou `[R]`) : l'état d'avant est mis de côté
 * pour `Échap`.
 *
 * @param {KeyState} state
 * @returns {{state: KeyState, commands: KeyCommand[]}}
 */
export function beginResign(state) {
    return { state: { ...initialKeyState(), phase: PHASE.RESIGN, resume: state }, commands: [] };
}

/**
 * @param {KeyState} state
 * @param {number} level
 * @returns {{state: KeyState, commands: KeyCommand[]}}
 */
export function resignWithLevel(state, level) {
    if (level === FORFEIT_LEVEL) return { state: initialKeyState(), commands: [{ kind: COMMAND.FORFEIT }] };
    if (!RESIGN_LEVELS.has(level)) return { state, commands: [] };
    return { state: initialKeyState(), commands: [{ kind: COMMAND.RESIGN, value: level }] };
}

/**
 * @param {KeyState} state
 * @returns {{state: KeyState, commands: KeyCommand[]}}
 */
export function cancelResign(state) {
    return { state: state.resume ?? initialKeyState(), commands: [] };
}

/**
 * Une entrée du menu contextuel : mener le Cursor à la cellule cliquée, puis
 * la correction (qui agit sur l'Action au Cursor).
 *
 * @param {any} annotated - le document, son Cursor actuel compris
 * @param {number} index - la cellule cliquée
 * @param {string} kind - COMMAND.INSERT_BEFORE, INSERT_AFTER, DELETE, FLIP_SIDE ou FLIP_ONWARD
 */
export function menuCommands(annotated, index, kind) {
    return [...cursorCommands(annotated, index), { kind }];
}

/**
 * Un chiffre : premier dé, puis second ; sur une ouverture le second valide.
 *
 * Sur un jet déjà saisi : en Saisie il valide puis ouvre le jet suivant ; sur
 * une décision existante il recommence son jet sur place, Entrée validant
 * (ADR-0092).
 *
 * @param {KeyState} state
 * @param {number} die
 * @param {string} [mode]
 * @returns {KeyResult}
 */
function enterDie(state, die, mode = MODE.ENTRY) {
    switch (state.phase) {
        case PHASE.DICE:
            return {
                handled: true,
                state: { ...state, phase: PHASE.DIE1, dice: [die, 0] },
                commands: [{ kind: COMMAND.DIE, value: die }]
            };

        case PHASE.DIE1: {
            const dice = [state.dice[0], die];
            return {
                handled: true,
                state: { ...initialKeyState(), phase: PHASE.ROLL, dice, awaitingCandidates: true },
                commands: [{ kind: COMMAND.DIE, value: die }]
            };
        }

        case PHASE.ROLL:
        case PHASE.CANDIDATE: {
            // Décision existante : recommencer sur place (le moteur repart de zéro, rien
            // n'est validé, Entrée seule valide). Saisie : valider d'abord.
            const commands = mode === MODE.EDIT ? [{ kind: COMMAND.DIE, value: die }] : [{ kind: COMMAND.VALIDATE }, { kind: COMMAND.DIE, value: die }];
            return {
                handled: true,
                state: { ...initialKeyState(), phase: PHASE.DIE1, dice: [die, 0] },
                commands
            };
        }

        default:
            return ignored(state);
    }
}

/**
 * `j`/`k`, bas/haut et la molette déplacent la sélection, bornée, sans
 * boucler. La phase passe à CANDIDATE.
 *
 * @param {KeyState} state
 * @param {number} delta
 * @returns {KeyResult}
 */
function moveSelection(state, delta) {
    if (state.phase !== PHASE.ROLL && state.phase !== PHASE.CANDIDATE) return swallowed(state);
    // La liste n'est pas encore revenue du moteur : la touche est à nous, mais
    // il n'y a rien à déplacer.
    if (state.awaitingCandidates || state.candidateCount <= 0) return swallowed(state);

    const selected = clamp(state.selected + delta, state.candidateCount - 1);
    // In ROLL the highlighted line is the one the panel loaded, not one the user picked: the
    // first key always picks, even when it lands on that line.
    const commands = selected === state.selected && state.phase === PHASE.CANDIDATE ? [] : [{ kind: COMMAND.SELECT, index: selected }];
    return { handled: true, state: { ...state, phase: PHASE.CANDIDATE, selected }, commands };
}

/**
 * Choisir un candidat au clic. Le simple clic sélectionne ; le double-clic
 * valide (ADR-0048 décision 11), seul chemin souris pour le dernier coup.
 *
 * @param {KeyState} state
 * @param {number} index
 * @returns {{state: KeyState, commands: KeyCommand[]}}
 */
export function selectCandidate(state, index) {
    if (state.candidateCount <= 0) return { state, commands: [] };
    const selected = clamp(index, state.candidateCount - 1);
    return {
        state: { ...state, phase: PHASE.CANDIDATE, selected },
        commands: [{ kind: COMMAND.SELECT, index: selected }]
    };
}

/**
 * La réponse du moteur : combien de coups légaux. Aucun → danse créée sans
 * touche de plus ; sinon le premier est présélectionné.
 *
 * @param {KeyState} state
 * @param {number} count
 * @returns {{state: KeyState, commands: KeyCommand[]}}
 */
export function applyCandidates(state, count) {
    if (!state.awaitingCandidates) {
        return { state: { ...state, candidateCount: count }, commands: [] };
    }
    if (count === 0) {
        return { state: initialKeyState(), commands: [{ kind: COMMAND.DANCE }] };
    }
    return {
        state: { ...state, awaitingCandidates: false, candidateCount: count, selected: 0, phase: PHASE.ROLL },
        commands: [{ kind: COMMAND.SELECT, index: 0 }]
    };
}

/**
 * Le jet d'un seul clic sur une case du triangle : les deux dés passent par
 * `enterDie`, exactement comme au clavier. Le clic reste plus lent qu'une
 * frappe (ux.md §4.1) : ADR-0048 R3 demande que tout soit atteignable à la
 * souris, pas au même prix.
 *
 * @param {KeyState} state
 * @param {number} d1 - le dé fort, celui que porte l'étiquette de la case
 * @param {number} d2
 * @param {{expects?: string, mode?: string, shown?: boolean}} context - `expects` est lu par `pressKey` ; un clic ne s’en sert pas
 * @returns {{state: KeyState, commands: KeyCommand[]}}
 */
export function enterDicePair(state, d1, d2, { mode = MODE.ENTRY, shown = false } = {}) {
    const first = enterDie(shown ? initialKeyState() : state, d1, mode);
    const second = enterDie(first.state, d2, mode);
    return { state: second.state, commands: [...first.commands, ...second.commands] };
}

/**
 * Un seul dé au clic (rangée du premier coup d'une partie, où chaque camp
 * donne le dé de son jet d'ouverture).
 *
 * @param {KeyState} state
 * @param {number} die
 * @param {{expects?: string, mode?: string, shown?: boolean}} context - `expects` est lu par `pressKey` ; un clic ne s’en sert pas
 * @returns {{state: KeyState, commands: KeyCommand[]}}
 */
export function enterSingleDie(state, die, { mode = MODE.ENTRY, shown = false } = {}) {
    const result = enterDie(shown ? initialKeyState() : state, die, mode);
    return { state: result.state, commands: result.commands };
}
