/**
 * Le cœur d'un Worker de la passe des dés, sans `self` (`diceWorker.js` le branche). Chaque
 * demande porte un `id` et reçoit une réponse `{ id, result }` ou `{ id, error }` :
 *
 * - `{ kind: 'sample', image }` — garde l'image et rend ses cartes, une par rayon essayé
 * - `{ kind: 'score', backgrounds }` — un fond par rayon ; rend, par rayon, les lectures des images gardées
 * - `{ kind: 'map', image, radius }` — rend la carte de l'image
 * - `{ kind: 'prepare', radius, backgrounds }` — fixe le rayon et les fonds, par tranche, et oublie l'échantillon
 * - `{ kind: 'read', image, slice, thumbnail }` — rend les pics et leurs lectures ; avec `thumbnail`, aussi la vignette
 *   de l'image pour la passe des repos, qui n'a alors pas à la reprendre
 */

import { createDiceChain, DICE_MODELS, RADII } from './nets/dice.js';
import { averageReaders } from './nets/models.js';
import { restThumbnail } from './geometry/index.js';

/**
 * @param {object} options
 * @param {(message: object) => void} options.post
 * @param {ReturnType<typeof import('./nets/models.js').createModelLoader>} options.loader un chargeur
 *   par Worker : un modèle réutilise ses tampons d'un appel à l'autre
 */
export function createDiceWorkerCore({ post, loader }) {
    /** @type {Promise<ReturnType<typeof createDiceChain>> | null} */
    let chain = null;
    /** @type {{ image: import('./pixels.js').Raster, maps: import('./nets/dice.js').DiceMap[] }[]} */
    let samples = [];
    let radius = 0;
    /** @type {Map<number, Float32Array>} */
    let backgrounds = new Map();

    async function load() {
        const [detector, a, b] = await Promise.all([
            loader.load('dice-detector', DICE_MODELS['dice-detector']),
            loader.load('dice-reader-a', DICE_MODELS['dice-reader-a']),
            loader.load('dice-reader-b', DICE_MODELS['dice-reader-b'])
        ]);
        return createDiceChain({ detector, reader: averageReaders([a, b]) });
    }

    /** @param {any} msg */
    async function answer(msg) {
        const dice = await (chain ??= load());
        switch (msg.kind) {
            case 'sample': {
                const maps = RADII.map((r) => dice.detect(dice.scale(msg.image, r)));
                samples.push({ image: msg.image, maps });
                return maps.map((m) => m.data);
            }
            case 'score':
                return RADII.map((r, i) => samples.map(({ image, maps }) => dice.read(dice.scale(image, r), maps[i], msg.backgrounds[i], r)));
            case 'map':
                return dice.detect(dice.scale(msg.image, msg.radius)).data;
            case 'prepare':
                samples = [];
                radius = msg.radius;
                backgrounds = new Map(msg.backgrounds);
                return null;
            case 'read': {
                const background = backgrounds.get(msg.slice);
                if (!background) throw new Error(`vision: no dice background for slice ${msg.slice}`);
                const thumbnail = msg.thumbnail ? restThumbnail(msg.image) : undefined;
                const luma = dice.scale(msg.image, radius);
                return { ...dice.read(luma, dice.detect(luma), background, radius), thumbnail };
            }
            default:
                throw new Error(`vision: unknown dice worker message ${msg.kind}`);
        }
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
