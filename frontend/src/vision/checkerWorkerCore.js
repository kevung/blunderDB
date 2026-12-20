/**
 * Le cœur du Worker du lecteur de pions, sans `self` (`checkerWorker.js` le branche). Chaque demande
 * `{ id, image, corners }` reçoit `{ id, result }` ou `{ id, error }` :
 *
 * - `{ kind: 'board' }` — les log-probabilités des 24 bandes et de la barre, et la part vue de chaque bande
 * - `{ kind: 'mark', at }` — la couleur du pion cliqué en `at`, null s'il n'y a pas de pion là
 *
 * `corners` et `at` sont en fractions de l'image.
 */

import { bandAt, checkerColor, cutBands, rectifyBoard, tablesFromCorners } from './geometry/index.js';
import { CHECKER_MODELS } from './nets/models.js';
import { registrationOf } from './registration.js';

/** Issues par bande : 3 couleurs (vide, foncée, claire) × 16 nombres. */
const OUTPUTS = 48;

/**
 * @param {object} options
 * @param {(message: object) => void} options.post
 * @param {ReturnType<typeof import('./nets/models.js').createModelLoader>} options.loader
 * @param {typeof registrationOf} [options.registration]
 */
export function createCheckerWorkerCore({ post, loader, registration = registrationOf }) {
    /** @param {any} msg */
    async function answer({ kind, image, corners, at }) {
        if (kind !== 'board' && kind !== 'mark') throw new Error(`vision: unknown checker worker message ${kind}`);
        const tables = tablesFromCorners(corners, image.width, image.height);
        const board = tables && rectifyBoard(image, tables, registration(image));
        if (!board) throw new Error('vision: the corners cannot be a board');
        const bands = cutBands(board);
        const points = (await loader.load('checkers', CHECKER_MODELS.checkers)).read(bands.points);
        if (kind === 'board') return { points, bar: (await loader.load('bar', CHECKER_MODELS.bar)).read(bands.bar), seen: Float32Array.from(bands.seen) };
        const band = bandAt(corners, at);
        // The colour of an empty point is a coin toss: the point must be read as holding checkers.
        if (band === null || Math.exp(points[band * OUTPUTS]) >= 0.5) return null;
        return checkerColor(points, band);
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
