/**
 * assistReading.js — la lecture de la vidéo par l'assistant appartient à l'application, non au panneau :
 * changer d'onglet ne l'arrête pas, et le panneau retrouve sa trace en revenant. Une lecture à la fois.
 *
 * Elle s'arrête quand le panneau le demande (assistant éteint, pause, autre brouillon), quand le brouillon
 * est fermé, ou quand la bibliothèque change.
 */

import { get, writable } from 'svelte/store';
import { computeTrace, CalibrationColorError, IntervalOutsideVideoError } from './assistTrace.js';
import { isVideoFailure } from '../vision/frameCapture.js';
import { transcriptionAssistProgressStore, transcriptionStore } from '../stores/transcriptionStore.js';
import { databasePathStore } from '../stores/databaseStore.js';
import { logger } from '../utils/logger.js';

/** L'adresse de la vidéo est attendue ce nombre de fois, à cet intervalle, avant de dire qu'elle manque. */
const SRC_TRIES = 20;
const SRC_WAIT_MS = 250;

/**
 * @typedef {{ id: number, key: string, trace?: import('../vision/trace.js').Trace, partial?: import('./assistTrace.js').PartialTrace }} Reading
 *   `partial` : la dernière trace provisoire, tant que la vidéo n'est pas lue en entier
 */

/** @type {{ key: string, control: AbortController, failed: boolean } | null} */
let current = null;

const inner = writable(/** @type {Reading | null} */ (null));

/**
 * La lecture faite ou en cours, `null` sans rien. La remettre à `null` arrête celle en cours.
 *
 * @type {import('svelte/store').Writable<Reading | null>}
 */
export const assistReadingStore = {
    subscribe: inner.subscribe,
    set(value) {
        if (value === null) stopReading();
        inner.set(value);
    },
    update(fn) {
        let next = /** @type {Reading | null} */ (null);
        inner.update((v) => (next = fn(v)));
        if (next === null) stopReading();
    }
};

/** Arrête la lecture en cours ; les passes gardent ce qu'elles ont lu et la suivante repart de là. */
export function stopReading() {
    current?.control.abort();
    current = null;
}

/**
 * Lit la vidéo d'un brouillon, sauf si la même lecture est en route ou faite ; une autre est arrêtée.
 *
 * @param {object} options
 * @param {number} options.id le brouillon
 * @param {string} options.key la lecture : base, brouillon, vidéo et calibration
 * @param {string} options.passKey ce à quoi les passes rattachent ce qu'elles gardent
 * @param {any} options.calibration
 * @param {() => string | undefined} options.src l'adresse que lit le lecteur du panneau, quand il l'a
 * @param {() => 'mux' | 'muxRepairing' | null} [options.videoProblem] ce que le lecteur sait déjà du
 *   fichier quand la lecture échoue : un fichier mal multiplexé se nomme, pas une panne de vidéo
 * @param {import('../utils/videoBounds.js').VideoBounds} [options.interval] le match dans la vidéo : seul lu
 */
export function startReading({ id, key, passKey, calibration, src, videoProblem, interval }) {
    if (current?.key === key && !current.failed) return;
    stopReading();
    const control = new AbortController();
    const reading = (current = { key, control, failed: /** @type {boolean} */ (false) });
    inner.set({ id, key });
    /** @param {import('../stores/transcriptionStore.js').AssistProgress} p */
    const setProgress = (p) => {
        if (!control.signal.aborted) transcriptionAssistProgressStore.set({ ...p, id, key });
    };
    /** @param {'color' | 'video' | 'mux' | 'muxRepairing' | 'outside' | 'failed'} problem */
    const fail = (problem) => {
        reading.failed = true;
        setProgress({ stage: 'prepare', problem });
    };
    setProgress({ stage: 'prepare' });
    let tries = 0;
    const begin = () => {
        if (control.signal.aborted) return;
        const url = src();
        if (!url) {
            if (++tries < SRC_TRIES) setTimeout(begin, SRC_WAIT_MS);
            else fail('video');
            return;
        }
        const onpartial = (/** @type {import('./assistTrace.js').PartialTrace} */ partial) => {
            if (!control.signal.aborted) inner.set({ id, key, partial });
        };
        computeTrace({ src: url, key: passKey, calibration, interval, signal: control.signal, onprogress: setProgress, onpartial }).then(
            ({ trace, timings }) => {
                if (control.signal.aborted) return;
                logger.log('assistant passes (ms):', JSON.stringify(timings));
                inner.set({ id, key, trace });
                // Decoding needs the panel: until it is back, the reading waits there, with no time left to tell.
                transcriptionAssistProgressStore.update((p) => (p?.key === key && p.stage !== 'decoding' && p.stage !== 'done' ? { stage: 'read', id, key, durationMs: p.durationMs } : p));
            },
            (err) => {
                if (control.signal.aborted) return;
                logger.error('reading the video for the assistant failed:', err);
                fail(err instanceof CalibrationColorError ? 'color' : err instanceof IntervalOutsideVideoError ? 'outside' : isVideoFailure(err) ? (videoProblem?.() ?? 'video') : 'failed');
            }
        );
    };
    begin();
}

// A draft closed, or another library, takes the reading with it.
transcriptionStore.subscribe((draft) => {
    if (draft === null && get(inner) !== null) assistReadingStore.set(null);
});
databasePathStore.subscribe(() => {
    if (get(inner) !== null) assistReadingStore.set(null);
});
