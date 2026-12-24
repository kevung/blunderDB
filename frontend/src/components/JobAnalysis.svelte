<script>
    // What an analysis task did: its engine, and its counts, each opening its positions.
    import { t } from '../i18n';
    import CountLink from './panels/CountLink.svelte';
    import { levelText } from '../utils/depthLabel.js';
    import { formatNumber } from '../utils/format.js';
    import { openAnalysisPart } from '../services/analysisLauncher.js';

    /** @type {{ job: import('../stores/jobsStore.js').JobInfo, onopened?: () => void }} */
    let { job, onopened = () => {} } = $props();

    const detail = $derived(/** @type {import('../services/analysisLauncher.js').AnalysisDetail} */ (job.detail));

    /** The parts of the record (batch.Part), the reasons after the refusals they add up to. */
    const parts = $derived(
        [
            { part: 'evaluated', label: 'calculs.evaluated', n: detail.evaluated },
            { part: 'errors', label: 'calculs.errors', n: detail.errors },
            { part: 'refused', label: 'calculs.refused', n: detail.refused },
            { part: 'refused-beaver', label: 'calculs.refusedBeaver', n: detail.refusedBeaver, reason: true },
            { part: 'refused-met', label: 'calculs.refusedTable', n: detail.refusedTable, reason: true },
            { part: 'refused-range', label: 'calculs.refusedRange', n: detail.refusedRange, reason: true },
            { part: 'refused-other', label: 'calculs.refusedOther', n: detail.refusedOther, reason: true },
            { part: 'failed', label: 'calculs.failed', n: detail.failed }
        ].filter((p) => p.n > 0)
    );

    /** @param {string} part */
    async function open(part) {
        if (await openAnalysisPart(job, part)) onopened();
    }
</script>

<span class="detail" data-testid="job-analysis">
    <span class="engine" data-testid="job-engine">{detail.engine} {levelText(detail.level)}</span>
    {#each parts as p (p.part)}
        <span class="part" class:reason={p.reason}>
            {$t(p.label)}
            <CountLink label={formatNumber(p.n)} testid="job-part-{p.part}" onclick={() => open(p.part)} />
        </span>
    {/each}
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
