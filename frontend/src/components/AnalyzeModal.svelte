<script>
    // The launch of an analysis: the engine and its level, the cover, how many positions and how
    // long. What it works on comes with the offer (analysisOfferStore).
    import { t } from '../i18n';
    import Modal from './Modal.svelte';
    import CountLink from './panels/CountLink.svelte';
    import EngineLevelSelect from './EngineLevelSelect.svelte';
    import { batchSettings, loadEngines } from '../services/analysisEngines.js';
    import { analysisOfferStore, choose, launchAnalysis, positionsToAnalyze, roughDuration, say, secondsFor } from '../services/analysisLauncher.js';
    import { openPositionIDs } from '../services/positionLoader.js';
    import { formatNumber } from '../utils/format.js';
    import { IsReadOnly } from '../../wailsjs/go/database/Database.js';

    const offered = $derived($analysisOfferStore);

    let engines = $state(/** @type {import('../services/analysisEngines.js').AnalysisEngine[]} */ ([]));
    let settings = $state.raw(/** @type {any} */ (null));
    let others = $state(false);
    let readOnly = $state(false);
    let busy = $state(false);
    /** The positions to evaluate, null while they are read. @type {number[] | null} */
    let ids = $state.raw(null);
    let seconds = $state(/** @type {number | null} */ (null));

    $effect(() => {
        if (!offered) return;
        others = false;
        busy = false;
        settings = null;
        let current = true;
        Promise.all([loadEngines(), batchSettings(), IsReadOnly()]).then(
            ([e, s, ro]) => {
                if (current) [engines, settings, readOnly] = [e, s, !!ro];
            },
            (error) => current && say(error)
        );
        return () => (current = false);
    });

    $effect(() => {
        ids = null;
        seconds = null;
        const asked = settings;
        if (!offered || !asked) return;
        let current = true;
        positionsToAnalyze(offered.reach, others, asked)
            .then(async (list) => {
                const time = list.length > 0 ? await secondsFor(list.length, asked) : null;
                if (current) [ids, seconds] = [list, time];
            })
            .catch((error) => current && say(error));
        return () => (current = false);
    });

    const close = () => analysisOfferStore.set(null);

    function open() {
        const list = ids;
        close();
        if (list) openPositionIDs(list);
    }

    async function launch() {
        if (!offered) return;
        busy = true;
        try {
            await launchAnalysis(offered, others, settings);
            close();
        } catch (error) {
            say(error);
        } finally {
            busy = false;
        }
    }
</script>

<Modal open={!!offered} onclose={close} size="small" label={$t('analyze.title')}>
    <h2 class="title">{$t('analyze.title')}</h2>
    <div class="form" data-testid="analyze-form">
        <p class="object" title={offered?.label} data-testid="analyze-object">{offered?.label ?? ''}</p>
        <label class="line">
            {$t('analyze.engine')}
            <EngineLevelSelect
                {engines}
                named
                batch
                engine={settings?.engine ?? ''}
                level={settings?.level ?? ''}
                data-testid="analyze-engine"
                onchange={(choice) => (settings = choose(settings, choice))}
            />
        </label>
        <label class="line">
            <input type="checkbox" bind:checked={others} data-testid="analyze-others" />
            {$t('analyze.others')}
        </label>
        <p class="line" aria-live="polite">
            {$t('analyze.positions')}
            {#if ids === null}
                <span data-testid="analyze-count">…</span>
            {:else if ids.length === 0}
                <span data-testid="analyze-count">0</span>
            {:else}
                <CountLink label={formatNumber(ids.length)} testid="analyze-count" onclick={open} />
            {/if}
            {#if seconds !== null}<span class="time" data-testid="analyze-time">≈ {roughDuration(seconds)}</span>{/if}
        </p>
    </div>
    {#snippet footer()}
        <button type="button" onclick={close}>{$t('common.cancel')}</button>
        <button type="button" class="primary" data-testid="analyze-go" disabled={busy || readOnly || !ids?.length} title={readOnly ? $t('maintenance.readOnly') : undefined} onclick={launch}>
            {$t('analyze.go')}
        </button>
    {/snippet}
</Modal>

<style>
    .title {
        margin: 0 0 var(--space-2);
        font-size: var(--font-size-dialog-title);
    }
    .form {
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
    }
    .object {
        margin: 0;
        font-weight: 600;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }
    .object:empty {
        display: none;
    }
    .line {
        margin: 0;
        display: flex;
        align-items: center;
        gap: var(--space-2);
    }
    .time {
        color: var(--color-text-muted);
        font-variant-numeric: tabular-nums;
    }
</style>
