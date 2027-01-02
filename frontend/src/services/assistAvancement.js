/**
 * assistAvancement.js — où en est le travail de l'assistant, dit d'une seule façon pour le panneau, le
 * mode théâtre et la barre d'état de l'application : la frise des étapes, l'avancement global, le
 * temps restant et les minutes de vidéo lues.
 *
 * Les étapes viennent de la seule liste `STEPS` : la frise, la barre et le pourcentage en dérivent.
 * La barre globale est pondérée par la durée habituelle des étapes, pas par leur nombre, et elle ne
 * recule jamais ; le temps restant vient du débit mesuré sur cette vidéo, hors pauses.
 */

import { derived, writable } from 'svelte/store';
import { transcriptionAssistProgressStore, transcriptionAssistPauseStore } from '../stores/transcriptionStore.js';

/**
 * Les étapes, dans l'ordre, avec leur part de la durée totale : la passe des dés domine, celle du
 * plateau ne lit qu'une image par jet, le décodage est rapide.
 */
export const STEPS = Object.freeze([
    { id: 'prepare', weight: 0.02 },
    { id: 'dice', weight: 0.6 },
    { id: 'board', weight: 0.3 },
    { id: 'moves', weight: 0.08 }
]);

/**
 * Les sous-étapes de la passe des dés comptent dans la sienne : la barre ne repart pas de zéro. La lecture
 * provisoire du début précède les réglages de toute la vidéo, qui la relisent.
 */
const DICE_PARTS = Object.freeze({ provisional: [0, 0.03], scale: [0.03, 0.07], background: [0.07, 0.12], read: [0.12, 1] });
/** La recherche des jets ouvre l'étape du plateau. */
const EVENTS_PART = 0.05;

/** Le débit n'est cru qu'après ce temps actif et cette part du travail. */
export const ETA_MIN_MS = 20_000;
export const ETA_MIN_FRACTION = 0.01;

/**
 * @typedef {import('../stores/transcriptionStore.js').AssistProgress} AssistProgress
 * @typedef {{ id: string, state: 'done' | 'current' | 'todo', pct: number }} StepView
 * @typedef {{
 *   step: number,
 *   steps: StepView[],
 *   pct: number,
 *   remainingMs: number | null,
 *   readMs: number,
 *   durationMs: number,
 *   paused: boolean,
 *   done: boolean,
 *   problem: string | null,
 *   phase: string | null
 * }} AvancementView
 */

const clamp01 = (/** @type {number} */ x) => (Number.isFinite(x) ? Math.min(1, Math.max(0, x)) : 0);
const ratio = (/** @type {AssistProgress} */ p) => (p.total ? clamp01((p.done ?? 0) / p.total) : 0);

/**
 * L'étape d'un avancement brut et sa part faite.
 *
 * @param {AssistProgress} progress
 * @returns {{ step: number, fraction: number }}
 */
export function stepOf(progress) {
    switch (progress.stage) {
        case 'done':
            return { step: STEPS.length, fraction: 0 };
        case 'dice': {
            const [a, b] = DICE_PARTS[/** @type {keyof typeof DICE_PARTS} */ (progress.part ?? 'read')] ?? DICE_PARTS.read;
            return { step: 1, fraction: a + (b - a) * ratio(progress) };
        }
        case 'events':
            return { step: 2, fraction: 0 };
        case 'rests':
            return { step: 2, fraction: EVENTS_PART + (1 - EVENTS_PART) * ratio(progress) };
        case 'read':
            return { step: 3, fraction: 0 };
        case 'decoding':
            return { step: 3, fraction: progress.atMs != null && progress.durationMs ? clamp01(progress.atMs / progress.durationMs) : 0 };
        default:
            return { step: 0, fraction: 0 };
    }
}

/** @param {number} step @param {number} fraction */
function globalOf(step, fraction) {
    let sum = 0;
    for (let i = 0; i < STEPS.length; i++) sum += i < step ? STEPS[i].weight : i === step ? STEPS[i].weight * fraction : 0;
    return clamp01(sum);
}

/** Les minutes lues : la passe des dés parcourt la vidéo ; après elle, toute la vidéo l'est. */
function readOf(/** @type {AssistProgress} */ progress, /** @type {number} */ step, /** @type {number} */ durationMs) {
    if (step > 1) return durationMs;
    if (step === 1 && (progress.part ?? 'read') === 'read') return durationMs * ratio(progress);
    return 0;
}

/**
 * Suit un travail : garde le maximum atteint et le débit mesuré, hors pauses. `observe` est appelé à
 * chaque avancement et à chaque tic d'horloge ; `key` change avec le travail suivi, et tout repart.
 */
export function createTracker() {
    /** @type {unknown} */
    let key;
    let best = 0;
    let active = 0;
    /** @type {number | null} */
    let last = null;
    /** @type {{ at: number, g: number } | null} */
    let origin = null;
    let durationMs = 0;
    let wasPaused = false;

    /**
     * @param {AssistProgress | null} progress
     * @param {{ key: unknown, now: number, paused: boolean }} at
     * @returns {AvancementView | null}
     */
    function observe(progress, { key: k, now, paused }) {
        if (k !== key) {
            key = k;
            best = 0;
            active = 0;
            last = null;
            origin = null;
            durationMs = 0;
        }
        if (!progress) {
            last = null;
            return null;
        }
        if (last !== null && !paused && !wasPaused) active += Math.max(0, now - last);
        last = now;
        // Back from a pause the passes skip what they had read: the rate is measured again.
        if (wasPaused && !paused) origin = null;
        wasPaused = paused;
        if (progress.durationMs) durationMs = progress.durationMs;
        const { step, fraction } = stepOf(progress.stage === 'decoding' ? { ...progress, durationMs: progress.durationMs ?? durationMs } : progress);
        const done = progress.stage === 'done';
        best = done ? 1 : Math.max(best, globalOf(step, fraction));
        if (origin === null || best < origin.g) origin = { at: active, g: best };
        const spent = active - origin.at;
        const gained = best - origin.g;
        const remainingMs = done ? 0 : progress.stage === 'read' ? null : spent >= ETA_MIN_MS && gained >= ETA_MIN_FRACTION ? ((1 - best) * spent) / gained : null;
        /** @type {StepView[]} */
        const steps = STEPS.map((s, i) => ({
            id: s.id,
            state: i < step ? 'done' : i === step ? 'current' : 'todo',
            pct: i < step ? 100 : i === step ? Math.floor(fraction * 100) : 0
        }));
        return {
            step: Math.min(step, STEPS.length - 1),
            steps,
            pct: Math.floor(best * 100),
            remainingMs,
            readMs: done ? durationMs : readOf(progress, step, durationMs),
            durationMs,
            paused,
            done,
            problem: progress.problem ?? null,
            phase: progress.phase ?? null
        };
    }
    return { observe };
}

/** Le tic qui fait avancer le temps restant entre deux avancements. */
const clock = writable(0, (set) => {
    const timer = setInterval(() => set(Date.now()), 1000);
    return () => clearInterval(timer);
});

const tracker = createTracker();

/**
 * L'avancement du brouillon dont l'assistant travaille, le même pour tous ceux qui l'affichent.
 *
 * @type {import('svelte/store').Readable<AvancementView | null>}
 */
export const assistAvancementStore = derived([transcriptionAssistProgressStore, transcriptionAssistPauseStore, clock], ([progress, pause]) =>
    tracker.observe(progress, { key: progress?.key ?? null, now: Date.now(), paused: progress != null && pause != null && pause === progress.id })
);

/** @param {number | null} ms @returns {string} « 12 min », « 45 s », ou '' sans estimation */
export function formatRemaining(ms) {
    if (ms == null) return '';
    const s = Math.max(0, Math.round(ms / 1000));
    return s >= 60 ? `${Math.ceil(s / 60)} min` : `${s} s`;
}

/** @param {number} ms @returns {string} minutes de vidéo, « 12:34 » */
export function formatMinutes(ms) {
    const s = Math.max(0, Math.floor(ms / 1000));
    return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}
