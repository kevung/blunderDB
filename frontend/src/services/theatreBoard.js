/**
 * theatreBoard.js — ce que le mini-plateau du théâtre dessine : la position du plateau
 * principal en transcription, telle que Board.svelte la dessine (coup en cours au plateau,
 * plateau retourné), avec les mêmes flèches : le coup écrit, ou la ligne de l'analyse désignée.
 */

import { boardMetrics, checkerPointAndCountAt, mirrorPosition } from '../utils/boardGeometry.js';
import { defaultBoardConfig } from '../utils/boardConfig.js';
import { hitTestBearoffTray, hitTestSideControls } from '../utils/boardInteractions.js';
import { OFF } from './quizPlay.js';
import { boardIsMirrored, labelsFlipped } from './boardOrientation.js';
import { diceShade, orderedDice } from './boardMove.js';
import { arrowsHiddenBy } from './boardMoveInput.js';
import { screenMoves } from './transcribedArrows.js';
import { stackSlotCenter } from '../utils/boardScene.js';
import { OPENING } from './videoCalibration.js';

/**
 * `armed` : le coup au plateau suit la grammaire d'ADR-0086 ; ses dés se dessinent alors dans
 * l'ordre choisi et se grisent à mesure, comme sur le plateau principal. `mirrored` dit au clic
 * de rendre le point du modèle (25 - p).
 * @param {{ position: any, play?: any, swap?: boolean, arrows?: import('./transcribedArrows.js').TranscriptionArrows | null, armed?: boolean }} params
 * @returns {{ position: any, onRoll: number, flip: boolean, mirrored: boolean, moves: import('../utils/boardGeometry.js').StepMove[], tone: 'record' | 'engine', diceUsed: any } | null}
 */
export function theatreScene({ position, play = null, swap = false, arrows = null, armed = false }) {
    if (!position?.board) return null;
    // Seul le damier suit le coup en cours ; le reste vient de la position.
    let shown = play?.board ? { ...position, board: play.board } : position;
    const grammar = armed && !!play;
    if (grammar) shown = { ...shown, dice: orderedDice(play.rolled ?? position.dice, !!play.swapped) };
    const diceUsed = grammar ? diceShade(play, shown.dice) : null;
    const mirrored = boardIsMirrored({ mode: 'TRANSCRIBE', position: shown, transcriptionSwap: swap });
    if (mirrored) shown = mirrorPosition(shown);
    // La notation est numérotée depuis le camp au trait : `flip`, pas le miroir.
    const flip = labelsFlipped(shown);
    // Le coup qu'on saisit retire les flèches, comme sur le plateau principal.
    const moves = arrowsHiddenBy(play) ? [] : screenMoves(arrows?.moves ?? [], flip);
    return { position: shown, onRoll: position.player_on_roll, flip, mirrored, moves, tone: arrows?.tone ?? 'record', diceUsed };
}

/**
 * Ce que vise un point du dessin du mini-plateau, par les tests de touche du plateau principal
 * (utils/boardInteractions.js) sur la même géométrie que le dessin (diagramService.js) :
 * un dé, un point du MODÈLE (25 - p quand le plateau est retourné), le plateau de sortie du camp
 * au trait (cible d'un glissé), ou rien.
 * @param {number} x
 * @param {number} y
 * @param {{ position: any, onRoll: number, mirrored: boolean }} scene
 * @param {{ width: number, height: number, orientation: 'left' | 'right' }} drawing
 * @returns {{ kind: 'die' } | { kind: 'point', point: number } | { kind: 'off' } | { kind: 'none' }}
 */
export function theatreHit(x, y, scene, { width, height, orientation }) {
    const cfg = { ...defaultBoardConfig(), orientation };
    const geom = boardMetrics(width, height, cfg.widthFactor);
    const roller = scene.position.player_on_roll;
    if (hitTestSideControls(x, y, geom, cfg, roller).die !== null) return { kind: 'die' };
    if (hitTestBearoffTray(x, y, geom, cfg, scene.onRoll, roller)) return { kind: 'off' };
    const { checkerPoint } = checkerPointAndCountAt(x, y, width, height, cfg.widthFactor, orientation);
    if (checkerPoint < 0 || checkerPoint > 25) return { kind: 'none' };
    return { kind: 'point', point: scene.mirrored ? 25 - checkerPoint : checkerPoint };
}

/**
 * Le point du modèle où un glissé se termine : un point, le plateau de sortie (OFF), sinon null.
 * @param {ReturnType<typeof theatreHit>} hit
 */
export function dropTarget(hit) {
    if (hit.kind === 'point') return hit.point;
    return hit.kind === 'off' ? OFF : null;
}

/** La position de départ, vue du joueur du bas : ce que le mini-plateau montre pendant la calibration. */
export const OPENING_POSITION = Object.freeze({
    board: {
        points: Array.from({ length: 26 }, (_, n) => (OPENING[n] ? { checkers: OPENING[n][1], color: OPENING[n][0] === 'near' ? 0 : 1 } : { checkers: 0, color: -1 })),
        bearoff: [0, 0]
    }
});

/** Repères du même trait que le schéma, sur un dessin plus grand : leur échelle dans celui-ci. */
export const MARKS_SCALE = 1.7;

/**
 * Où les repères de calibration (CalibrationMarks.svelte) se posent sur le mini-plateau, dans
 * leurs unités : MARKS_SCALE les ramène à celles du dessin.
 * @param {{ width: number, height: number, orientation: 'left' | 'right' }} drawing
 */
export function calibrationMarks({ width, height, orientation }) {
    const cfg = { ...defaultBoardConfig(), orientation };
    const geom = boardMetrics(width, height, cfg.widthFactor);
    const k = MARKS_SCALE;
    return {
        box: { x: (geom.originX - geom.boardWidth / 2) / k, y: (geom.originY - geom.boardHeight / 2) / k, w: geom.boardWidth / k, h: geom.boardHeight / k },
        checkers: Object.entries(OPENING).map(([n, [, count]]) => {
            const { x, y } = /** @type {{ x: number, y: number }} */ (stackSlotCenter(geom, cfg, Number(n), count - 1));
            return { x: x / k, y: y / k };
        }),
        radius: (cfg.checker.sizeFactor * geom.checkerSize) / 2 / k
    };
}
