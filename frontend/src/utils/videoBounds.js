/**
 * videoBounds.js — where a match begins and ends within its video (ADR-0082 rule 4): the instants
 * as the user types and reads them, and what the player and the assistant keep to.
 */

/**
 * @typedef {{ startMs: number | null, endMs: number | null }} VideoBounds null for the media's start, its end
 */

/**
 * The bounds a transcription header or a match carries.
 * @param {{ video_start_ms?: number | null, video_end_ms?: number | null } | null | undefined} of
 * @returns {VideoBounds}
 */
export function boundsOf(of) {
    return { startMs: of?.video_start_ms ?? null, endMs: of?.video_end_ms ?? null };
}

/**
 * An instant as h:mm:ss, or m:ss under an hour; '' for none.
 * @param {number | null | undefined} ms
 */
export function formatVideoTime(ms) {
    if (ms == null || !Number.isFinite(ms)) return '';
    const total = Math.floor(Math.max(0, ms) / 1000);
    const h = Math.floor(total / 3600);
    const m = Math.floor((total % 3600) / 60);
    const s = String(total % 60).padStart(2, '0');
    return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${s}` : `${m}:${s}`;
}

/**
 * What the user typed as an instant: seconds, m:ss or h:mm:ss. '' is none (null); anything else
 * unreadable is undefined.
 * @param {string} text
 * @returns {number | null | undefined}
 */
export function parseVideoTime(text) {
    const t = String(text ?? '').trim();
    if (t === '') return null;
    if (!/^\d+(:\d{1,2}){0,2}$/.test(t)) return undefined;
    const parts = t.split(':').map(Number);
    if (parts.slice(1).some((p) => p >= 60)) return undefined;
    return parts.reduce((acc, p) => acc * 60 + p, 0) * 1000;
}

/**
 * Whether the bounds hold an instant: no end at or before the start.
 * @param {VideoBounds} b
 */
export function boundsValid(b) {
    return b.startMs == null || b.endMs == null || b.endMs > b.startMs;
}

/**
 * An instant brought inside the bounds.
 * @param {number} ms
 * @param {VideoBounds} b
 */
export function clampToBounds(ms, b) {
    let at = ms;
    if (b.startMs != null && at < b.startMs) at = b.startMs;
    if (b.endMs != null && at > b.endMs) at = b.endMs;
    return at;
}
