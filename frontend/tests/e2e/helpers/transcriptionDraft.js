/**
 * helpers/transcriptionDraft.js — un brouillon de transcription ouvert, pour
 * les specs de budget (ux.md §4).
 *
 * Le panneau est un client du moteur Go (ADR-0045 règle 9) ; le réécrire en JS
 * en ferait une seconde version qui dériverait. Ce mock **fige** donc un
 * document annoté (sept points, dix Actions, une position de contact) et le
 * rend tel quel à chaque geste, après l'avoir noté. Trois faits seulement sont
 * dérivés, faute de quoi les budgets seraient injouables : la position du
 * Cursor (§4.3 se compte en pas de Cursor), l'Action attendue après un double
 * (`t`/`p` n'y répondent que devant une offre), et `entry.replacing` (lu du
 * Cursor, il donne son sens à la touche chiffrée, ADR-0048). Le reste
 * appartient aux tests Go du paquet `transcript`.
 *
 * Les specs mesurent donc le nombre de gestes pour que la suite qui consigne
 * le coup parte au moteur, pas la justesse du document.
 *
 * Le jet est 3-1 : son douzième coup, `8/5 8/7`, est le « coup loin dans la
 * liste » d'ux.md §4.1 (ADR-0052). La liste garde les doublons d'ordre que le
 * vrai générateur déduplique ; le coup joué au plateau s'en accommode.
 */

/** Un tableau de 26 points vides. */
function emptyPoints() {
    return Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 }));
}

/** Une position de contact : les deux camps se sont dépassés, rien n'est forcé. */
export function contactPosition(dice = [0, 0]) {
    return positionOf(
        {
            24: [2, 0],
            13: [4, 0],
            11: [2, 0],
            8: [3, 0],
            6: [3, 0],
            4: [1, 0],
            1: [2, 1],
            12: [4, 1],
            14: [2, 1],
            17: [3, 1],
            19: [3, 1],
            21: [1, 1]
        },
        dice
    );
}

/**
 * Une position, le joueur 1 au trait.
 *
 * @param {Record<number, [number, number]>} stacks point → [pions, couleur]
 * @param {number[]} [dice]
 */
function positionOf(stacks, dice = [0, 0]) {
    const pts = emptyPoints();
    for (const [point, [checkers, color]] of Object.entries(stacks)) pts[Number(point)] = { checkers, color };
    return {
        id: 0,
        board: { points: pts, bearoff: [0, 0] },
        cube: { owner: -1, value: 0 },
        dice,
        score: [0, 0],
        player_on_roll: 0,
        decision_type: 0,
        has_jacoby: 0,
        has_beaver: 0
    };
}

/**
 * Les dix-sept coups du 3-1, ordre du classement 0-ply. `PLAYS[11]` est le
 * rang douze d'ux.md §4.1.
 */
const PLAYS = [
    ['8/5 6/5', [8, 6]],
    ['13/10 24/23', [13, 24]],
    ['24/21 6/5', [24, 6]],
    ['13/10 6/5', [13, 6]],
    ['8/5 24/23', [8, 24]],
    ['13/10 13/12', [13, 13]],
    ['24/21 24/23', [24, 24]],
    ['8/7 8/5', [8, 8]],
    ['13/12 13/10', [13, 13]],
    ['6/3 6/5', [6, 6]],
    ['24/23 13/10', [24, 13]],
    ['8/5 8/7', [8, 8]],
    ['6/3 8/7', [6, 8]],
    ['13/10 8/7', [13, 8]],
    ['24/21 13/12', [24, 13]],
    ['6/5 13/10', [6, 13]],
    ['8/7 13/10', [8, 13]]
];

/**
 * Ce que `LegalMoves` rend : les pas et la notation, dans l'ordre du générateur.
 * @param {string[]} notations
 */
const legalOf = (notations) =>
    notations.map((notation) => ({
        notation,
        steps: notation.split(' ').map((hop) => {
            const [from, to] = hop.split('/').map((p) => (p === 'off' ? -1 : Number(p)));
            return { from, to, hit: false };
        })
    }));

/**
 * Ce que `EvaluatePositionImmediate` rend : le même ordre, avec une équité.
 * @param {string[]} notations
 */
const rankedOf = (notations) =>
    notations.map((notation, index) => ({
        index,
        move: notation,
        equity: 0.2 - index * 0.03,
        analysisDepth: '0-ply',
        analysisEngine: 'gammonNet'
    }));

/** Le nombre d'Actions du document figé — la distance maximale du Cursor. */
export const ACTION_COUNT = 10;

/** Le document annoté figé, Cursor compris. */
function annotatedAt(cursor, next = contactPosition()) {
    const actions = [];
    for (let i = 0; i < ACTION_COUNT; i += 1) {
        actions.push({
            index: i,
            side: i % 2,
            kind: 'checker',
            before: contactPosition([3, 1]),
            has_position: true,
            after: contactPosition().board,
            notation: PLAYS[i][0],
            game_index: 0,
            game_number: 1,
            score: [0, 0],
            move_number: i
        });
    }
    return {
        document: {
            format_version: '1',
            header: { match_length: 7, player1: 'Kévin', player2: 'Alice', jacoby: false, beaver: false },
            // Les dés vivent sur l'Action du document : la cellule et son champ les lisent là.
            actions: actions.map((a) => ({ side: a.side, kind: 'checker', dice: [3, 1] })),
            cursor
        },
        actions,
        games: [{ number: 1, initial_score: [0, 0], winner: -1, points_won: 0, crawford: false, finished: false, first: 0, last: ACTION_COUNT - 1 }],
        next: { expects: 'checker', side: 0, position: next, game_number: 1, crawford: false, match_over: false },
        finished: false,
        winner: -1,
        score: [0, 0],
        cursor
    };
}

/** La ligne que `ListTranscriptions` rend pour ce brouillon. */
export const draftRow = {
    id: 42,
    created_at: '2026-09-07T10:00:00Z',
    updated_at: '2026-09-07T10:30:00Z',
    format_version: '1',
    match_id: 0,
    label: 'Kévin – Alice',
    player1: 'Kévin',
    player2: 'Alice',
    match_length: 7,
    action_count: ACTION_COUNT
};

/**
 * Installe le faux moteur. À appeler après `installWailsMock` (il complète
 * `window.go`), avant `page.goto`. `expects` pose l'Action attendue (`'take'`,
 * `'checker'`) ; `cursor` où le Cursor commence (fin du document par défaut) ; `video` la
 * source attachée au brouillon, servie à `/__e2e/video` (la spec la route ou la laisse
 * introuvable).
 *
 * @param {import('@playwright/test').Page} page
 * `notations` réécrit le coup écrit de certaines Actions (index → notation), pour une décision
 * qu'aucun coup légal ne joue.
 *
 * `assist` pose des Propositions (index → `{state, reason, seen}`) : un brouillon importé avec elles.
 *
 * `decoded` fait répondre le décodage de la vidéo : les `assist` qu'il propose depuis l'ancre, l'a
 * priori du moteur allumé (`on`) et éteint (`off`). Sans lui, une demande reste sans réponse.
 *
 * `board` remplace la position au bout du document (point → [pions, couleur]) et `plays` les coups
 * légaux et classés, en notation.
 *
 * `ticks` pose le Repère de chaque Action, en millisecondes : la vidéo déplace alors le Cursor.
 *
 * @param {{ticks?: number[], board?: Record<number, [number, number]>, plays?: string[], expects?: string, cursor?: number, video?: string, notations?: Record<number, string>, assist?: Record<number, {state: string, reason?: string, seen?: string}>, decoded?: {on: any[], off: any[]}}} [opts]
 */
export async function installTranscriptionEngine(page, opts = {}) {
    const notations = opts.plays ?? PLAYS.map(([notation]) => notation);
    await page.addInitScript(
        ({ doc, row, plays, moves, expects, cursor, video, notations, assist, decoded, ticks }) => {
            const db = window.go.database.Database;
            for (const [index, notation] of Object.entries(notations)) doc.actions[Number(index)].notation = notation;
            for (const [index, mark] of Object.entries(assist)) doc.document.actions[Number(index)].assist = mark;
            ticks.forEach((ms, i) => (doc.actions[i].tick_ms = doc.document.actions[i].tick_ms = ms));
            const app = window.go.gui.App;

            if (video) {
                doc.document.header.video_source = video;
                app.VideoSourceKind = () => Promise.resolve('file');
                app.MediaURL = () => Promise.resolve('/__e2e/video');
                app.ReleaseMedia = () => Promise.resolve();
            }

            let at = cursor;
            let waiting = expects;
            // Une insertion ouverte : la saisie ajoute devant l'Action du Cursor.
            let inserting = false;
            // Le coup que l'assistant a choisi pour l'Action ajoutée, gardé par la saisie.
            let picked = null;
            // Le Cursor posé par la vidéo : l'Action est montrée, la saisie va au bout (ADR-0092).
            let shown = false;
            // Le Camp qu'un abandon désigne : celui qui a lancé, tant que rien n'est validé.
            let resigner = 0;
            const AT_END = ['enter_die', 'dance', 'double', 'take', 'pass', 'resign', 'forfeit'];
            const state = () => {
                const annotated = JSON.parse(JSON.stringify(doc));
                annotated.cursor = at;
                annotated.document.cursor = at;
                annotated.next.expects = waiting;
                annotated.resign_side = resigner;
                if (shown) annotated.shown = true;
                // Sur une Action existante la saisie remplace, au bout elle
                // ajoute (ADR-0048 décision 1).
                const info = annotated.actions[at];
                annotated.entry =
                    info && !inserting
                        ? { at, side: info.side, replacing: true, review: false, selected: true, dice: [3, 1], notation: info.notation }
                        : { at, side: annotated.next.side, replacing: false, review: false, selected: !!picked, dice: [0, 0], ...picked };
                return { id: row.id, annotated, can_undo: true, can_redo: true };
            };

            db.ListTranscriptions = () => Promise.resolve([row]);
            db.OpenTranscription = () => Promise.resolve(state());
            db.CreateTranscription = () => Promise.resolve(state());
            db.TranscriptionMAT = () => Promise.resolve('');
            db.ApplyTranscriptionGesture = (_id, gesture) => {
                // Dérivés : le Cursor (budgets §4.3) et l'Action attendue
                // après un double (`t`/`p`, §4.2). Le reste reste figé.
                const kind = gesture ? gesture.Kind : '';
                if (kind === 'cursor_back' || kind === 'cursor_forward' || kind === 'cursor_to') inserting = false;
                if (shown && AT_END.includes(kind)) at = doc.actions.length;
                shown = kind === 'seek_cursor' ? at !== gesture.At && gesture.Shown === true && gesture.At < doc.actions.length : false;
                if (kind === 'seek_cursor') at = gesture.At;
                if (kind === 'validate' && at === doc.actions.length) resigner = 1 - resigner;
                if (kind === 'cursor_back') at = Math.max(0, at - 1);
                if (kind === 'cursor_forward') at = Math.min(doc.actions.length, at + 1);
                if (kind === 'cursor_to') at = Math.max(0, Math.min(doc.actions.length, gesture.At));
                if (kind === 'insert_before') inserting = true;
                picked = kind === 'select_candidate' && gesture.Assist?.state ? { notation: plays[gesture.Candidate].notation, assist: gesture.Assist } : null;
                // Une validation place le Cursor sur la décision qui suit (transcript.record).
                if (kind === 'validate' && (inserting || at < doc.actions.length)) {
                    inserting = false;
                    at = Math.min(doc.actions.length, at + 1);
                }
                if (kind === 'assist_propose') {
                    doc.document.actions.forEach((a, i) => i >= gesture.At && delete a.assist);
                    // The decoder may close the game past the end of this frozen draft: those slots have no row here.
                    gesture.Actions.forEach((a, i) => {
                        const row = doc.document.actions[gesture.At + i];
                        if (row) row.assist = a.assist;
                    });
                }
                if (kind === 'double') waiting = 'take';
                if (kind === 'take' || kind === 'pass') waiting = 'checker';
                return Promise.resolve(state());
            };

            app.StartTranscriptionAssist = (_id, body, tag) => {
                const { at, noPrior } = JSON.parse(body);
                const actions = decoded?.[noPrior ? 'off' : 'on'].map((mark, i) => ({ ...doc.document.actions[at + i], assist: mark }));
                const batch = window.__wailsEvents['transcription-assist:batch'];
                if (actions) setTimeout(() => (batch({ tag, at, actions, done: false }), batch({ tag, at: at + actions.length, actions: [], done: true })));
                return Promise.resolve();
            };

            // transcription.Candidates: the plays joined to the ranking by notation, the
            // unranked ones after (rank 0); none recognised is the unranked answer.
            const candidatesOf = (plays, ranked) => {
                const index = new Map();
                plays.forEach((p, i) => index.has(p.notation) || index.set(p.notation, i));
                const list = [];
                for (const m of ranked) {
                    const i = index.get(m.move);
                    if (i !== undefined) list.push({ index: i, notation: plays[i].notation, steps: plays[i].steps, rank: list.length + 1, analysis: m });
                }
                const base = { side: 0, dice: [0, 0] };
                const rest = (taken) => plays.flatMap((p, i) => (taken.has(i) ? [] : [{ index: i, notation: p.notation, steps: p.steps, rank: 0 }]));
                if (list.length === 0) return { ...base, unranked: true, candidates: rest(new Set()) };
                return { ...base, unranked: false, candidates: [...list, ...rest(new Set(list.map((c) => c.index)))] };
            };

            db.TranscriptionCandidates = () => Promise.resolve(candidatesOf(plays, moves));
            app.LegalMoves = () => Promise.resolve(plays);
        },
        {
            doc: annotatedAt(opts.cursor ?? ACTION_COUNT, opts.board && positionOf(opts.board)),
            row: draftRow,
            plays: legalOf(notations),
            moves: rankedOf(notations),
            expects: opts.expects ?? 'checker',
            cursor: opts.cursor ?? ACTION_COUNT,
            video: opts.video ?? '',
            notations: opts.notations ?? {},
            assist: opts.assist ?? {},
            decoded: opts.decoded ?? null,
            ticks: opts.ticks ?? []
        }
    );
}

/**
 * Les gestes reçus par le moteur depuis le chargement de la page, dans l'ordre.
 *
 * @param {import('@playwright/test').Page} page
 * @returns {Promise<Array<{Kind: string, [k: string]: any}>>}
 */
export async function sentGestures(page) {
    return page.evaluate(() => (window.__wailsCalls || []).filter((c) => c.method === 'ApplyTranscriptionGesture').map((c) => c.args[1]));
}

/** Les seuls `Kind` des gestes reçus — la forme qu'une spec lit le plus souvent. */
export async function sentKinds(page) {
    return (await sentGestures(page)).map((g) => g.Kind);
}

/** Vide le journal des appels : le compte d'une spec commence à zéro. */
export async function resetGestures(page) {
    await page.evaluate(() => (window.__wailsCalls = []));
}
