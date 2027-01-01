/**
 * transcriptionTheatre.js — le mode théâtre de la Transcription.
 *
 * Pendant la transcription d'une vidéo, la vidéo prend toute la fenêtre (fenêtre Wails en
 * plein écran comprise, fullscreenMode.js) et un mini-plateau flottant montre la position et
 * les flèches du candidat sélectionné : on suit le match sans quitter le clavier de saisie,
 * qui reste celui du panneau.
 *
 * Le panneau dit quand le théâtre a de quoi s'afficher (`theatreAvailableStore` : onglet
 * Transcription, brouillon ouvert, vidéo attachée) ; la perte de l'une de ces conditions y met
 * fin. La couche du théâtre (TranscriptionTheatre.svelte) offre au lecteur une place
 * (`theatreTargetStore`) où le dock du panneau se déplace, comme il le fait à côté du plateau.
 */

import { get, writable } from 'svelte/store';
import { createFullscreenMode, isBareF11 } from './fullscreenMode.js';

/** Le théâtre peut-il s'ouvrir ? Tenu par le panneau de transcription. */
export const theatreAvailableStore = writable(false);

/** @type {import('svelte/store').Writable<HTMLElement | null>} La place offerte au lecteur. */
export const theatreTargetStore = writable(null);

/** @type {import('svelte/store').Writable<(() => void) | null>} Le geste de rotation que tient le panneau, offert à la barre du théâtre. */
export const theatreRotateStore = writable(null);

/** @type {import('svelte/store').Writable<(() => void) | null>} Le retour à la fin du document que tient le panneau, offert à l'indicateur du théâtre. */
export const theatreEndStore = writable(null);

/**
 * @typedef {{ canAct: boolean, canAnswer: boolean, canResign: boolean, resigning: boolean, onGesture: (kind: string) => void, onResign: () => void }} TheatreCube
 * @type {import('svelte/store').Writable<TheatreCube | null>} Les gestes de videau et d'abandon que le panneau
 * offre à la barre du théâtre, qui ne montre que ceux qui répondent à quelque chose.
 */
export const theatreCubeStore = writable(null);

/**
 * @typedef {{ at: number | null, held?: boolean, onShift: (deltaMs: number) => void, onStamp: () => void, onHold: () => void }} TheatreRepere
 * @type {import('svelte/store').Writable<TheatreRepere | null>} Le Repère de la décision sous le Curseur et
 * ses gestes, offerts à la barre du théâtre ; null sans vidéo ou sans décision sous le Curseur.
 */
export const theatreRepereStore = writable(null);

/**
 * @typedef {{ rank: number, total: number, pending: number, marks: string, why: string, move: string, rest: number, blocked?: boolean, onNext: () => void, onPrev: () => void, onAcceptRest: (() => void) | null }} TheatreReview
 * @type {import('svelte/store').Writable<TheatreReview | null>} Où en est la revue par exception, et ses
 * gestes, que le théâtre montre par-dessus la vidéo ; null hors d'elle.
 */
export const theatreReviewStore = writable(null);

/** How far `,`, `.` and the arrows of a Repère move it: a decision is rarely more than a few frames off. */
export const REPERE_STEP_MS = 250;

/**
 * @typedef {{ x: number, y: number, w: number, h: number }} WindowRect en pixels de la fenêtre
 * @typedef {{ done: number, homeRight: boolean, refused: boolean, pane: WindowRect, pointer: { x: number, y: number } | null, loupe: WindowRect | null, bar: WindowRect | null }} CalibrationGuide
 */

/**
 * @type {import('svelte/store').Writable<CalibrationGuide | null>} La calibration en cours dans le
 * théâtre, que le mini-plateau montre alors à la place de la position ; null hors d'elle.
 */
export const calibrationGuideStore = writable(null);

const mode = createFullscreenMode(theatreAvailableStore);

/** Le théâtre est-il ouvert ? */
export const theatreStore = mode.active;
export const enterTheatre = mode.enter;
export const exitTheatre = mode.exit;
export const toggleTheatre = mode.toggle;

/**
 * L'élément est-il dans la couche du théâtre ? Le panneau y garde ses touches comme chez lui.
 *
 * @param {Element | null} element
 */
export function theatreHolds(element) {
    return !!element && !!document.querySelector('[data-testid="transcription-theatre"]')?.contains(element);
}

/**
 * F11 nu bascule le théâtre quand il peut s'ouvrir, et en sort toujours. Une modale ou un menu
 * ouverts gardent leurs touches.
 *
 * @param {KeyboardEvent} event
 * @returns {boolean}
 */
export function theatreKey(event) {
    if (!isBareF11(event)) return false;
    if (document.querySelector('[aria-modal="true"], .context-menu')) return false;
    return get(theatreStore) || get(theatreAvailableStore);
}
