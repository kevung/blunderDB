/* eslint-disable no-console */
/**
 * Logger utility for blunderDB.
 *
 * Perf instrumentation — activation :
 *   VITE_PERF_THRESHOLD_MS=0  npm run dev   → logge tous les appels (même < 1 ms)
 *   VITE_PERF_THRESHOLD_MS=50 npm run dev   → logge uniquement les appels > 50 ms
 *   VITE_PERF_THRESHOLD_MS=-1               → désactive même en dev (défaut prod)
 * Inactif en prod (import.meta.env.DEV = false) et si seuil négatif.
 */
const isDev = import.meta.env.DEV;

export const logger = {
    /** @param {...unknown} args */
    log: (...args) => isDev && console.log(...args),
    /** @param {...unknown} args */
    warn: (...args) => isDev && console.warn(...args),
    /** @param {...unknown} args */
    error: (...args) => console.error(...args),
    /** @param {...unknown} args */
    debug: (...args) => isDev && console.debug(...args),
    perf
};

/**
 * Mesure la durée de `fn` (`performance.measure`), loggée au-delà de VITE_PERF_THRESHOLD_MS
 * (16 ms par défaut). Sans effet en prod ou seuil négatif.
 *
 * @template T
 * @param {string} label
 * @param {() => T} fn
 * @returns {T}
 */
function perf(label, fn) {
    const threshold = Number(import.meta.env.VITE_PERF_THRESHOLD_MS ?? 16);
    if (!import.meta.env.DEV || threshold < 0) return fn();
    const mark = `perf-${label}-${Math.random().toString(36).slice(2, 7)}`;
    performance.mark(`${mark}-start`);
    const result = fn();
    const finish = () => {
        performance.mark(`${mark}-end`);
        const measure = performance.measure(label, `${mark}-start`, `${mark}-end`);
        if (measure.duration >= threshold) {
            console.log(`[perf] ${label} ${measure.duration.toFixed(2)}ms`);
        }
        performance.clearMarks(`${mark}-start`);
        performance.clearMarks(`${mark}-end`);
        performance.clearMeasures(label);
    };
    if (result instanceof Promise) {
        return /** @type {T} */ (/** @type {unknown} */ (result.finally(finish)));
    }
    finish();
    return result;
}
