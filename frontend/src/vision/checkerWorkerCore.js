/**
 * Le cœur du Worker du lecteur de pions, sans `self` (`checkerWorker.js` le branche). Chaque demande
 * `{ id, image, … }` reçoit `{ id, result }` ou `{ id, error }` :
 *
 * - `{ kind: 'calibrate', corners, at }` — `image` est celle où les coins et un pion du joueur 1 ont été
 *   cliqués : rend la couleur de ce pion, null s'il n'y a pas de pion là, et le plateau n'est alors pas calibré
 * - `{ kind: 'board' }` — les log-probabilités des 24 bandes et de la barre, et la part vue de chaque
 *   bande ; null quand le plateau de la calibration n'est pas retrouvé dans l'image
 * - `{ kind: 'thumbnail' }` — garde la vignette de l'image (ou `thumbnail`, déjà faite) pour le choix du repos, rend le
 *   nombre de vignettes gardées
 * - `{ kind: 'choose' }` — rend `{ index, distance }` de l'image la plus proche de la médiane des vignettes gardées
 *   (null sans vignette) et les oublie : les vignettes d'une longue fenêtre restent hors du fil de la page
 *
 * `corners` et `at` sont en fractions de l'image.
 */

import { bandAt, checkerColor, chooseRest, cutBands, prepareRegistration, rectifyBoard, registerFrame, restThumbnail, tablesFromCorners } from './geometry/index.js';
import { CHECKER_MODELS } from './nets/models.js';

/** Issues par bande : 3 couleurs (vide, foncée, claire) × 16 nombres. */
const OUTPUTS = 48;

/**
 * @param {object} options
 * @param {(message: object) => void} options.post
 * @param {ReturnType<typeof import('./nets/models.js').createModelLoader>} options.loader
 */
export function createCheckerWorkerCore({ post, loader }) {
    /** @type {{ tables: import('./geometry/tables.js').Tables, reference: import('./geometry/registration.js').RegistrationReference } | null} */
    let calibration = null;

    /** @param {any} image @param {import('./geometry/tables.js').Tables | null} tables @param {number[]} [registration] */
    function cut(image, tables, registration) {
        const board = tables && rectifyBoard(image, tables, registration);
        if (!board) throw new Error('vision: the corners cannot be a board');
        return cutBands(board);
    }

    const readPoints = async (/** @type {ReturnType<typeof cutBands>} */ bands) => (await loader.load('checkers', CHECKER_MODELS.checkers)).read(bands.points);

    /** @param {any} msg */
    async function calibrate({ image, corners, at }) {
        // A board is never read on the corners these replace.
        calibration = null;
        const tables = tablesFromCorners(corners, image.width, image.height);
        const points = await readPoints(cut(image, tables));
        const band = bandAt(corners, at);
        // The colour of an empty point is a coin toss: the point must be read as holding checkers.
        const held = band !== null && Math.exp(points[band * OUTPUTS]) < 0.5;
        calibration = held && tables ? { tables, reference: prepareRegistration(image, tables) } : null;
        return held ? checkerColor(points, band) : null;
    }

    /** @param {any} msg */
    async function read({ image }) {
        if (!calibration) throw new Error('vision: a board was asked for before its calibration');
        const { homography } = registerFrame(calibration.reference, image);
        // Read where the board was, a frame it is not found in would give a position nobody sees.
        if (!homography) return null;
        const bands = cut(image, calibration.tables, homography);
        const points = await readPoints(bands);
        return { points, bar: (await loader.load('bar', CHECKER_MODELS.bar)).read(bands.bar), seen: Float32Array.from(bands.seen) };
    }

    /** @type {Uint8Array[]} */
    let thumbnails = [];

    function choose() {
        const chosen = chooseRest(thumbnails);
        thumbnails = [];
        return chosen;
    }

    /** @param {any} msg */
    async function answer(msg) {
        if (msg.kind === 'thumbnail') return thumbnails.push(msg.thumbnail ?? restThumbnail(msg.image));
        if (msg.kind === 'choose') return choose();
        if (msg.kind === 'calibrate') return calibrate(msg);
        if (msg.kind === 'board') return read(msg);
        throw new Error(`vision: unknown checker worker message ${msg.kind}`);
    }

    return {
        /** @param {any} msg */
        async handle(msg) {
            try {
                post({ id: msg.id, result: await answer(msg) });
            } catch (err) {
                post({ id: msg.id, error: err instanceof Error ? err.message : String(err) });
            }
        }
    };
}
