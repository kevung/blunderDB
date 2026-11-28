import { SaveBoardImageDialog, OpenLocalPage } from '../../wailsjs/go/gui/App.js';
import { setStatusBarMessage } from './databaseService.js';
import { runLongOp } from './longOpService.js';
import { logger } from '../utils/logger.js';
import { tMsg } from '../i18n';

// Le dernier pas de toute impression : le moteur dessine la feuille en PDF A4
// (en Go pur, le même sur les trois systèmes, en CLI et sur le serveur),
// l'enregistre là où l'utilisateur le choisit, puis l'interface l'ouvre dans
// la visionneuse, d'où il s'imprime ; le PDF porte les codes de réimport.

/** @param {string} filename */
export function pdfName(filename) {
    return filename.replace(/\.html?$/i, '') + '.pdf';
}

/**
 * Imprime une feuille comme tâche du panneau Calculs : demande le fichier,
 * lance `start(path)` (un Start*Sheet du backend, qui construit la page puis
 * la rend en PDF), puis écrit l'issue dans la barre d'état et ouvre le
 * fichier. La boîte se ferme au lancement (`onLaunch`).
 * @param {string} filename le nom proposé (.html)
 * @param {{ saved: string, failed: string, cancelled: string }} keys les messages de la barre d'état
 * @param {(path: string) => Promise<number>} start
 * @param {{ onLaunch?: () => void }} [hooks]
 * @returns {Promise<string|null>} le chemin écrit, ou null.
 */
export async function printSheet(filename, keys, start, hooks = {}) {
    try {
        const path = await SaveBoardImageDialog('pdf', pdfName(filename));
        if (!path) return null;
        const outcome = await runLongOp('print-sheet', async () => {
            const id = await start(path);
            hooks.onLaunch?.();
            return id;
        });
        if (outcome.status === 'cancelled') {
            setStatusBarMessage(tMsg(keys.cancelled));
            return null;
        }
        if (outcome.status === 'error') throw outcome.message;
        setStatusBarMessage(tMsg(keys.saved, { path }));
        openPage(path);
        return path;
    } catch (err) {
        logger.error('could not print the sheet:', err);
        setStatusBarMessage(tMsg(keys.failed, { err }));
        return null;
    }
}

/** @param {string} path */
export async function openPage(path) {
    try {
        await OpenLocalPage(path);
    } catch (err) {
        logger.error('could not open the page:', err);
    }
}
