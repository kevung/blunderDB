import { get } from 'svelte/store';
import { CarryDocumentVerdicts, ConfirmDocumentReleve, DocumentSheet, SetDocumentVerdicts } from '../../wailsjs/go/database/Database.js';
import { EventsOn } from '../../wailsjs/runtime/runtime.js';
import { documentImportStore } from '../stores/documentImportStore.js';
import { logger } from '../utils/logger.js';

// La vérification pendant la lecture : Go livre le Relevé des pages lues
// (`document-analyze:live`) ; les verdicts posés sur lui le suivent d'une
// livraison à l'autre, puis dans le Relevé final (CarryDocumentVerdicts), le
// seul qu'on importe.

/** @param {Partial<import('../stores/documentImportStore.js').DocumentImportState>} p */
function patch(p) {
    documentImportStore.update((s) => ({ ...s, ...p }));
}

// Une seule opération à la fois sur le Relevé en cours : une livraison qui
// arrive pendant un verdict ne l'écrase pas.
let chain = Promise.resolve();

/**
 * @template T
 * @param {() => Promise<T>} job
 * @returns {Promise<T>}
 */
function serial(job) {
    const run = chain.then(job);
    chain = run.then(
        () => undefined,
        () => undefined
    );
    return run;
}

/**
 * Vrai quand la personne a décidé quelque chose sur le Relevé en cours : un verdict, une
 * correction rejouée ou le contexte confirmé.
 * @param {import('../stores/documentImportStore.js').LiveReading|null} live
 */
export function liveDecided(live) {
    if (!live) return false;
    return !!live.defaults?.confirmed || live.sheet.some((e) => e.verified || e.sampled || e.rejected || (e.replayed?.length ?? 0) > 0);
}

/**
 * Le Relevé en cours, tel que la planche le lit.
 * @param {string} releve
 * @returns {Promise<import('../stores/documentImportStore.js').LiveReading>}
 */
async function liveOf(releve) {
    const r = JSON.parse(releve);
    const sheet = await DocumentSheet(releve);
    const p = r.document?.partial ?? {};
    return {
        releve,
        sheet: /** @type {any} */ (sheet),
        pages: p.pages ?? 0,
        of: p.of ?? 0,
        provisional: p.provisional ?? [],
        defaults: r.document?.defaults ?? null
    };
}

/**
 * Reçoit un Relevé livré pendant la lecture, avec les décisions déjà prises sur le précédent.
 * @param {string} incoming
 */
export function receiveLive(incoming) {
    return serial(async () => {
        try {
            const cur = get(documentImportStore).live;
            let releve = incoming;
            if (liveDecided(cur)) {
                const res = await CarryDocumentVerdicts('', incoming, /** @type {any} */ (cur).releve);
                // Sans ses décisions, le Relevé livré les perdrait : la planche garde le précédent et le dit.
                if (res.warning) throw new Error(res.warning);
                releve = res.releve;
            }
            patch({ live: await liveOf(releve), liveWarning: null });
        } catch (err) {
            logger.warn('a live relevé could not be received:', err);
            patch({ liveWarning: messageOf(err) });
        }
    });
}

/** Suit les Relevés livrés pendant la lecture jusqu'à l'appel de la fonction rendue. */
export function followLive() {
    patch({ live: null, carried: null, liveWarning: null });
    return EventsOn('document-analyze:live', (/** @type {string} */ releve) => {
        receiveLive(releve);
    });
}

/**
 * Pose des verdicts sur le Relevé en cours (SetDocumentVerdicts, sans rien écrire sur disque).
 * @param {import('../stores/documentImportStore.js').EntryVerdict[]} verdicts
 */
export function setLiveVerdicts(verdicts) {
    return serial(async () => {
        const cur = get(documentImportStore).live;
        if (!cur) return;
        patch({ live: await liveOf(await SetDocumentVerdicts('', cur.releve, /** @type {any} */ (verdicts))) });
    });
}

/** Confirme pendant la lecture le contexte par défaut et le sens de jeu proposés. */
export function confirmLiveContext() {
    return serial(async () => {
        const cur = get(documentImportStore).live;
        if (!cur?.defaults) return;
        patch({ live: await liveOf(await ConfirmDocumentReleve(cur.releve)) });
    });
}

/**
 * Porte dans le Relevé que la lecture a rendu les décisions prises pendant elle, une fois
 * reçues toutes les livraisons, et range ce qui a été porté dans `carried`.
 * @param {string} releve
 * @returns {Promise<string>}
 */
export function carryLive(releve) {
    return serial(async () => {
        const cur = get(documentImportStore).live;
        if (!liveDecided(cur)) {
            patch({ live: null });
            return releve;
        }
        // Un report qui échoue ne coûte jamais la lecture : le Relevé final passe sans les décisions, et le dit.
        try {
            const res = await CarryDocumentVerdicts('', releve, /** @type {any} */ (cur).releve);
            patch({ live: null, liveWarning: null, carried: /** @type {any} */ ({ ...res.carried, warning: res.warning ?? '' }) });
            return res.releve;
        } catch (err) {
            logger.warn('the verdicts given during the reading could not be carried:', err);
            patch({
                live: null,
                liveWarning: null,
                carried: { entries: 0, reread: 0, lost: null, defaults: false, direction: false, defaultsChanged: false, directionChanged: false, warning: messageOf(err) }
            });
            return releve;
        }
    });
}

/** Le report des décisions prises pendant la lecture, une fois lu, s'efface. */
export function dismissCarried() {
    patch({ carried: null });
}

/** @param {unknown} err */
function messageOf(err) {
    return err instanceof Error ? err.message : String(err);
}
