<script>
    // Development only (`import.meta.env.DEV` is false in the published bundle, where vite drops
    // this branch): writes the vision events of the session for the bench.
    import { saveBenchEvents, saveBenchFrames, saveBenchJournal } from '../services/visionBenchExport.js';
    import { logger } from '../utils/logger.js';
    import { VISION_EVENTS_MAX } from '../stores/visionEventsStore.js';

    /** @type {{ events: readonly import('../vision/contract.js').VisionEvent[], calibration: string, source: string, draftId?: string | number | null, getVideo?: (() => HTMLVideoElement | null | undefined) | null }} */
    let { events, calibration, source, draftId = null, getVideo = null } = $props();

    /** @type {{ done: number, total: number } | null} */
    let progress = $state(null);
    /** @type {AbortController | null} */
    let abort = null;

    async function saveFrames() {
        const video = getVideo?.();
        if (!video) return;
        if (abort) {
            abort.abort();
            return;
        }
        abort = new AbortController();
        progress = { done: 0, total: 0 };
        try {
            await saveBenchFrames(video, { signal: abort.signal, onProgress: (done, total) => (progress = { done, total }) });
        } catch (err) {
            logger.error('could not save the bench frames:', err);
        } finally {
            abort = null;
            progress = null;
        }
    }

    async function save() {
        try {
            await saveBenchEvents(events, calibration, source);
        } catch (err) {
            logger.error('could not save the bench events:', err);
        }
    }

    async function saveJournal() {
        try {
            await saveBenchJournal(/** @type {string | number} */ (draftId));
        } catch (err) {
            logger.error('could not save the bench journal:', err);
        }
    }
</script>

{#if import.meta.env.DEV && events.length > 0}
    <button type="button" class="bench-export" onclick={save}>
        Enregistrer les événements (banc) — {events.length}{events.length >= VISION_EVENTS_MAX ? ' : plein, les plus anciens sont perdus' : ''}
    </button>
{/if}

{#if import.meta.env.DEV && source && getVideo}
    <button type="button" class="bench-export" onclick={saveFrames}>
        {progress ? `Arrêter l'export des images (banc) — ${progress.done}/${progress.total}` : 'Exporter les images de la webview (banc)'}
    </button>
{/if}

{#if import.meta.env.DEV && draftId != null}
    <button type="button" class="bench-export" onclick={saveJournal}>Enregistrer le journal (banc)</button>
{/if}
