import { LoadGoal, SaveGoal, ClearGoal } from '../../wailsjs/go/database/Database.js';
import { GRADE_BANDS, bandForPR } from '../components/stats/gradeBands.js';
import { logger } from '../utils/logger.js';

// Les objectifs de progression : « PR < 5 d'ici douze semaines », une cible,
// une échéance, une tendance — rien qui note ou rappelle.
//
// Stocké dans les métadonnées de la base (côté Go : Database.LoadGoal /
// SaveGoal) : l'objectif suit la bibliothèque, sans schéma nouveau.

/** @typedef {{target: number, weeks: number, setAt: string} | null} Goal */

/** Lit l'objectif de la base, ou null s'il n'y en a pas. */
export async function loadGoal() {
    try {
        return (await LoadGoal()) || null;
    } catch (err) {
        logger.error('could not read the progression goal:', err);
        return null;
    }
}

/**
 * Enregistre l'objectif ; l'erreur du serveur remonte à l'appelant, qui la
 * montre.
 * @param {number} target @param {number} weeks
 */
export async function saveGoal(target, weeks) {
    const g = await SaveGoal(target, weeks);
    return { target: g.target, weeks: g.weeks, setAt: g.setAt };
}

/** Efface l'objectif. */
export async function clearGoal() {
    await ClearGoal();
}

/**
 * Une cible proposée : la borne basse de la bande courante, soit l'entrée dans
 * la suivante — un palier que les joueurs se fixent. Depuis la meilleure
 * bande, un simple cran.
 * @param {number} currentPR
 */
export function suggestTarget(currentPR) {
    if (!Number.isFinite(currentPR) || currentPR <= 0) return null;
    const band = bandForPR(currentPR);
    if (band.min > 0) return band.min;
    // Déjà dans la meilleure bande : la seule cible honnête est un cran de
    // mieux que maintenant, arrondi au dixième.
    return Math.max(0.1, Math.round((currentPR - 0.5) * 10) / 10);
}

/**
 * La tendance d'une série chronologique de PR, par moindres carrés : pente par
 * point et valeur projetée à l'échéance. Moins de trois points : null.
 *
 * @param {number[]} series
 * @param {number} pointsAhead combien de points séparent le dernier de l'échéance
 * @returns {{slope: number, projected: number} | null}
 */
export function trend(series, pointsAhead) {
    const points = (series || []).filter((v) => Number.isFinite(v) && v > 0);
    if (points.length < 3) return null;

    const n = points.length;
    const meanX = (n - 1) / 2;
    const meanY = points.reduce((a, b) => a + b, 0) / n;
    let num = 0;
    let den = 0;
    for (let i = 0; i < n; i++) {
        num += (i - meanX) * (points[i] - meanY);
        den += (i - meanX) * (i - meanX);
    }
    if (den === 0) return null;
    const slope = num / den;
    const intercept = meanY - slope * meanX;
    const projected = slope * (n - 1 + pointsAhead) + intercept;
    return { slope, projected: Math.max(0, projected) };
}

/** Le nom de bande d'un PR, pour dire une cible en mots. */
/** @param {number} pr */
export function bandKeyForPR(pr) {
    return bandForPR(pr).key;
}

export { GRADE_BANDS };
