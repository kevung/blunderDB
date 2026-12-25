<script>
    // The launch of an analysis: the engine and its level, the cover, how many positions and how
    // long. What it works on comes with the offer (analysisOfferStore).
    import { untrack } from 'svelte';
    import { t } from '../i18n';
    import Modal from './Modal.svelte';
    import CountLink from './panels/CountLink.svelte';
    import EngineLevelSelect from './EngineLevelSelect.svelte';
    import { batchSettings, loadEngines } from '../services/analysisEngines.js';
    import { analysisOfferStore, choose, confirmRollout, isLibrary, launchAnalysis, positionsToAnalyze, roughDuration, say, secondsFor, stopCounting } from '../services/analysisLauncher.js';
    import { openPositionIDs } from '../services/positionLoader.js';
    import { formatNumber } from '../utils/format.js';
    import { IsReadOnly } from '../../wailsjs/go/database/Database.js';

    const offered = $derived($analysisOfferStore);

    let engines = $state(/** @type {import('../services/analysisEngines.js').AnalysisEngine[]} */ ([]));
    let settings = $state.raw(/** @type {any} */ (null));
    let others = $state(false);
    let readOnly = $state(false);
    let busy = $state(false);
    /** The positions without any analysis, or without the rollout asked for, null while they are read. */
    let missing = $state.raw(/** @type {number[] | null} */ (null));
    /** Those only another source analysed, null until they are read. */
    let beside = $state.raw(/** @type {number[] | null} */ (null));
    let seconds = $state(/** @type {number | null} */ (null));
    /** The user has acted in the dialog: nothing moves under their hand any more. */
    let touched = false;
    let goButton = $state(/** @type {HTMLButtonElement | undefined} */ (undefined));

    const rollout = $derived(settings?.rollout ?? '');
    const ids = $derived(missing && (!others || rollout ? missing : beside && [...missing, ...beside]));
    const ready = $derived(!!ids?.length && !busy && !readOnly);
    // The counts depend on the engine or on the rollout, never on a level.
    const engine = $derived(settings?.engine ?? '');

    $effect(() => {
        if (!offered) return;
        others = false;
        busy = false;
        settings = null;
        touched = false;
        let current = true;
        Promise.all([loadEngines(), batchSettings(), IsReadOnly()]).then(
            ([e, s, ro]) => {
                if (current) [engines, settings, readOnly] = [e, s, !!ro];
            },
            (error) => current && say(error)
        );
        return () => {
            current = false;
            stopCounting();
        };
    });

    /**
     * Reads one list for what is on screen; the answer to a choice since changed is dropped.
     * @param {boolean} besideToo @param {(ids: number[]) => void} keep
     */
    function read(besideToo, keep) {
        const reach = offered?.reach;
        if (!reach) return;
        let current = true;
        positionsToAnalyze(
            reach,
            besideToo,
            untrack(() => settings)
        ).then(
            (list) => current && keep(list),
            (error) => current && say(error)
        );
        return () => {
            current = false;
        };
    }

    const known = $derived(!!engine);
    $effect(() => {
        missing = null;
        void rollout;
        if (known) return read(false, (list) => (missing = list));
    });

    const wantBeside = $derived(!!offered && !rollout && (others || !isLibrary(offered.reach)));
    $effect(() => {
        beside = null;
        if (!engine || !missing || !wantBeside) return;
        const already = new Set(missing);
        return read(true, (list) => {
            beside = list.filter((id) => !already.has(id));
            // Everything has an analysis: a second opinion is all there is to ask.
            if (!touched && already.size === 0 && beside.length > 0) others = true;
        });
    });

    $effect(() => {
        const list = ids;
        const asked = settings;
        seconds = null;
        if (!list?.length) return;
        let current = true;
        secondsFor(list, asked).then(
            (time) => current && (seconds = time),
            (error) => current && say(error)
        );
        return () => (current = false);
    });

    // The launch takes the focus once it can be pressed, unless the user has taken it elsewhere.
    $effect(() => {
        if (ready && !touched) goButton?.focus();
    });

    const close = () => analysisOfferStore.set(null);

    /** @param {number[]} list */
    function open(list) {
        const label = offered?.label ?? '';
        close();
        openPositionIDs(list, { comeBack: true, label });
    }

    /** @param {KeyboardEvent} event */
    function onkeydown(event) {
        touched ||= !event.repeat;
        if (event.key !== 'Enter') return;
        // Held down since the command that opened the dialog: nobody has read it yet.
        if (event.repeat) event.preventDefault();
        else if (ready && event.target instanceof HTMLInputElement) launch();
    }

    async function launch() {
        if (!offered) return;
        const [offer, asked] = [offered, settings];
        busy = true;
        try {
            if (rollout && !(await confirmRollout(ids?.length ?? 0, rollout))) return;
            await launchAnalysis(offer, others, asked);
            close();
        } catch (error) {
            say(error);
        } finally {
            busy = false;
        }
    }
</script>

{#snippet count(/** @type {number[] | null} */ list, /** @type {string} */ testid)}
    {#if list === null}
        <span data-testid={testid}>…</span>
    {:else if list.length === 0}
        <span data-testid={testid}>0</span>
    {:else}
        <CountLink label={formatNumber(list.length)} {testid} onclick={() => open(list)} />
    {/if}
{/snippet}

<Modal open={!!offered} onclose={close} size="small" label={$t('analyze.title')} {onkeydown}>
    <h2 class="title">{$t('analyze.title')}</h2>
    <div class="form" role="presentation" data-testid="analyze-form" onpointerdown={() => (touched = true)}>
        <p class="object" title={offered?.label} data-testid="analyze-object">{offered?.label ?? ''}</p>
        <label class="line">
            {$t('analyze.engine')}
            <EngineLevelSelect
                {engines}
                named
                batch
                rollouts
                {rollout}
                engine={settings?.engine ?? ''}
                level={settings?.level ?? ''}
                data-testid="analyze-engine"
                onchange={(choice) => (settings = choose(settings, choice))}
            />
        </label>
        <p class="line" aria-live="polite">{$t(rollout ? 'analyze.unrolled' : 'analyze.missing')} {@render count(missing, 'analyze-count')}</p>
        {#if !rollout}
            <div class="line">
                <label class="line">
                    <input type="checkbox" bind:checked={others} data-testid="analyze-others" />
                    {$t('analyze.others')}
                </label>
                {#if wantBeside}{@render count(beside, 'analyze-beside')}{/if}
            </div>
        {/if}
        {#if seconds !== null}<p class="line time" data-testid="analyze-time">≈ {roughDuration(seconds)}</p>{/if}
    </div>
    {#snippet footer()}
        <button type="button" onclick={close}>{$t('common.cancel')}</button>
        <button type="button" class="primary" data-testid="analyze-go" bind:this={goButton} disabled={!ready} title={readOnly ? $t('maintenance.readOnly') : undefined} onclick={launch}>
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
