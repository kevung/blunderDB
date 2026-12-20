/**
 * keyOrder.js — l'ordre des frappes d'un brouillon (ADR-0092). Une réponse du moteur en route (les
 * coups d'un jet, le Cursor relu après une annulation) récrit l'état du clavier : une touche lue
 * avant elle serait jugée sur un état périmé, et le clavier ne dirait plus ce que tient le moteur.
 * Elle attend son tour. Un ordre par brouillon ouvert : ce qui attendait dans l'un n'est jamais servi
 * dans un autre.
 */

import { logger } from '../utils/logger.js';

/** Combien de temps une sortie attend une réponse qui n'écrit rien, un classement par exemple. */
export const EXIT_PATIENCE_MS = 10_000;

/**
 * Ce qu'une touche attend avant d'être lue : rien ; les gestes déjà envoyés, quand elle lit le
 * document et non la liste des coups ; ce qui récrit encore le clavier ; les deux.
 *
 * @typedef {'nothing' | 'gestures' | 'keyboard' | 'all'} Need
 */

/**
 * @param {object} options
 * @param {() => boolean} options.ours le brouillon est-il encore celui de cet ordre
 * @param {() => Promise<unknown>} options.sent la file des gestes envoyés au moteur
 * @param {() => number} options.inFlight combien n'ont pas leur réponse
 */
export function createKeyOrder({ ours, sent, inFlight }) {
    /** @type {Map<object, {done: Promise<unknown>, firm: boolean}>} */
    const answers = new Map();
    /** @type {Promise<unknown>} */
    let line = Promise.resolve();
    let waiting = 0;

    const firm = () => [...answers.values()].filter((a) => a.firm);

    /** Ce qui retient encore, ou null. @param {Need} need @returns {Promise<unknown> | null} */
    function holding(need) {
        if (need === 'nothing') return null;
        const held = need === 'gestures' ? firm() : [...answers.values()];
        if (held.length) return /** @type {{done: Promise<unknown>}} */ (held.at(-1)).done;
        return need !== 'keyboard' && inFlight() > 0 ? sent() : null;
    }

    const live = () => waiting > 0 || answers.size > 0;

    return {
        ours,
        /** Quelque chose attend ou est en route. */
        live,
        /** Des touches attendent leur tour. */
        queued: () => waiting > 0,

        /**
         * `then`, une fois `before` passé, récrit le clavier. Une réponse `firm` écrit aussi dans le
         * document : une touche plus récente l'attend au lieu de la remplacer.
         *
         * @param {Promise<unknown>} before
         * @param {() => unknown} then
         * @param {boolean} [isFirm]
         */
        settle(before, then, isFirm = false) {
            const own = {};
            const done = before
                .then(() => (ours() && answers.has(own) ? then() : undefined))
                .catch((err) => logger.error('Reading the keyboard back from the engine failed:', err))
                .finally(() => answers.delete(own));
            answers.set(own, { done, firm: isFirm });
            return done;
        },

        /** Une touche rend sans objet les réponses en route, sauf celles qui écrivent. */
        supersede() {
            for (const [own, answer] of answers) if (!answer.firm) answers.delete(own);
        },

        /** `step` peut-il être servi sans attendre ? @param {() => Need} need */
        ready: (need) => waiting === 0 && holding(need()) === null,

        /**
         * Sert `step` à son tour, tout de suite si rien ne le retient. `need` est relu à chaque
         * attente : ce qu'une touche attend dépend de ce que les précédentes ont laissé.
         *
         * @param {() => Need} need
         * @param {() => void} step
         */
        turn(need, step) {
            if (this.ready(need)) {
                step();
                return;
            }
            waiting++;
            line = line.then(async () => {
                try {
                    for (let held; ours() && (held = holding(need()));) await held;
                    if (ours()) step();
                } catch (err) {
                    logger.error('A waiting key failed:', err);
                } finally {
                    waiting--;
                }
            });
        },

        /**
         * Plus rien n'attend ni n'est en route. Passé `patience`, une réponse qui ne vient pas ne
         * retient plus personne : ce qui est déjà envoyé au moteur reste attendu par l'appelant.
         *
         * @param {number} [patience]
         */
        async drained(patience = EXIT_PATIENCE_MS) {
            /** @type {ReturnType<typeof setTimeout> | undefined} */
            let timer;
            let over = false;
            const limit = new Promise((r) => (timer = setTimeout(r, patience))).then(() => (over = true));
            while (!over && ours() && (live() || inFlight() > 0)) await Promise.race([limit, waiting > 0 ? line : (holding('keyboard') ?? sent())]);
            clearTimeout(timer);
        }
    };
}
