// La vérification d'un document en plusieurs fois. Son avancement vit dans le relevé gardé
// à côté du document (ADR-0117) ; cette machine ne retient que le dernier document ouvert
// et l'entrée regardée, pour le proposer à nouveau sans repasser par la boîte de fichiers.
// Le stockage du navigateur n'est qu'une commodité : vide ou refusé, rouvrir le document
// reprend toujours son relevé.

import { writable, get } from 'svelte/store';
import { LoadDocumentReleve, DocumentSheet } from '../../wailsjs/go/database/Database.js';
import { toTreat } from '../stores/documentImportStore.js';
import { logger } from '../utils/logger.js';

const KEY = 'blunderdb.documentImport.resume';

/**
 * La vérification inachevée proposée par la barre d'état, null sans elle.
 * @type {import('svelte/store').Writable<{path: string, title: string, toTreat: number} | null>}
 */
export const documentResumeStore = writable(null);

/** @returns {{path: string, title: string, rank: number} | null} */
export function loadDocumentResume() {
    try {
        const raw = localStorage.getItem(KEY);
        const kept = raw ? JSON.parse(raw) : null;
        if (!kept || typeof kept.path !== 'string' || !kept.path) return null;
        return { path: kept.path, title: typeof kept.title === 'string' ? kept.title : '', rank: Number.isInteger(kept.rank) ? kept.rank : 0 };
    } catch (_e) {
        return null;
    }
}

/**
 * Retient le document en cours de vérification et l'entrée regardée. Un relevé .json ouvert
 * tel quel n'a pas de relevé gardé à côté de lui : il n'est pas retenu.
 * @param {string} path
 * @param {string} title
 * @param {number} rank
 */
export function rememberDocument(path, title, rank) {
    if (!path || /\.json$/i.test(path)) return;
    const kept = loadDocumentResume();
    if (kept && kept.path === path && kept.title === title && kept.rank === rank) return;
    try {
        localStorage.setItem(KEY, JSON.stringify({ path, title, rank }));
    } catch (_e) {
        /* stockage refusé : rouvrir le document reprend quand même son relevé */
    }
}

/** Oublie la proposition : le relevé reste à côté du document. */
export function forgetDocument() {
    try {
        localStorage.removeItem(KEY);
    } catch (_e) {
        /* rien à oublier */
    }
    documentResumeStore.set(null);
}

/** @param {string} path */
function baseName(path) {
    return path.split(/[\\/]/).pop() || path;
}

/**
 * Relit le relevé du document retenu et compte ce qui reste à traiter. Un document disparu,
 * changé depuis ou sans relevé gardé n'a plus rien à reprendre : il est oublié.
 */
export async function refreshDocumentResume() {
    const kept = loadDocumentResume();
    if (!kept) {
        documentResumeStore.set(null);
        return;
    }
    try {
        const releve = await LoadDocumentReleve(kept.path);
        if (!releve) {
            forgetDocument();
            return;
        }
        /** @type {import('../stores/documentImportStore.js').SheetEntry[]} */
        const sheet = /** @type {any} */ ((await DocumentSheet(releve)) || []);
        documentResumeStore.set({ path: kept.path, title: kept.title || baseName(kept.path), toTreat: sheet.filter(toTreat).length });
    } catch (err) {
        logger.warn('the document left unfinished could not be read again:', err);
        forgetDocument();
    }
}

/** Rouvre la planche du document retenu sur l'entrée où elle était restée. */
export async function resumeDocument() {
    const pending = get(documentResumeStore);
    const kept = loadDocumentResume();
    if (!pending || !kept) return;
    documentResumeStore.set(null);
    const { startDocumentImport } = await import('./documentImportService.js');
    await startDocumentImport(kept.path, kept.rank);
}
