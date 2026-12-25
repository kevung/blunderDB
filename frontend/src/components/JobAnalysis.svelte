<script>
    // What an analysis task did: its engine, and its counts, each opening its positions.
    import { t } from '../i18n';
    import CountLink from './panels/CountLink.svelte';
    import { levelText } from '../utils/depthLabel.js';
    import { failureText } from '../utils/busyMessage.js';
    import { formatNumber } from '../utils/format.js';
    import { openAnalysisPart } from '../services/analysisResult.js';

    /** @type {{ job: any, label?: string }} a task (JobInfo), or the detail alone of one that is not running */
    let { job, label = '' } = $props();

    const detail = $derived(/** @type {import('../services/analysisLauncher.js').AnalysisDetail} */ (job.detail));

    const suppliedAll = $derived(detail.recourse > 0 && detail.recourse === detail.evaluated);

    /** The parts of the record (batch.Part), the reasons after the refusals they add up to. */
    const parts = $derived(
        [
            { part: 'evaluated', label: 'calculs.evaluated', n: detail.evaluated },
            // The default engine declined them all: the engine named already is gammonNet.
            { part: 'recourse', label: 'calculs.recourse', n: suppliedAll ? 0 : detail.recourse, reason: true },
            { part: 'built-in-met', label: 'calculs.builtInMet', n: detail.builtInMet ?? 0, reason: true },
            { part: 'errors', label: 'calculs.errors', n: detail.errors },
            { part: 'refused', label: 'calculs.refused', n: detail.refused },
            { part: 'refused-beaver', label: 'calculs.refusedBeaver', n: detail.refusedBeaver, reason: true },
            { part: 'refused-met', label: 'calculs.refusedTable', n: detail.refusedTable, reason: true },
            { part: 'refused-range', label: 'calculs.refusedRange', n: detail.refusedRange, reason: true },
            { part: 'refused-mixed', label: 'calculs.refusedMixed', n: detail.refusedMixed, reason: true },
            { part: 'refused-other', label: 'calculs.refusedOther', n: detail.refusedOther, reason: true },
            { part: 'no-move', label: 'calculs.noMove', n: detail.noMove },
            { part: 'failed', label: 'calculs.failed', n: detail.failed }
        ].filter((p) => p.n > 0)
    );
</script>

<span class="detail" data-testid="job-analysis">
    <span class="engine" data-testid="job-engine">{suppliedAll ? 'gammonNet' : `${detail.engine} ${levelText(detail.level)}`}</span>
    {#each parts as p (p.part)}
        <span class="part" class:reason={p.reason}>
            {$t(p.label)}
            <CountLink label={formatNumber(p.n)} testid="job-part-{p.part}" onclick={() => openAnalysisPart(job, p.part, [label, $t(p.label)].filter(Boolean).join(' · '))} />
        </span>
    {/each}
    {#if (detail.builtInMet ?? 0) > 0}
        <span class="reason" data-testid="job-built-in-met">{$t('calculs.builtInMetNotice')}</span>
    {/if}
    {#if detail.failed > 0 && detail.failedReason}
        <span class="reason" data-testid="job-failed-reason">{failureText(detail.failedReason)}</span>
    {/if}
</span>

<style>
    .detail {
        display: flex;
        flex-wrap: wrap;
        column-gap: var(--space-3);
        font-size: var(--font-size-small);
    }
    .engine,
    .reason {
        color: var(--color-text-muted);
    }
    .part {
        white-space: nowrap;
    }
</style>
