<script>
    // The drawer of the tasks: beside the board, which stays in use. What the engines work out
    // (analyses, rollouts) comes first, what serves the libraries after (task registry, ADR-0115).
    import { t } from '../i18n';
    import JobAnalysis from './JobAnalysis.svelte';
    import { restartAnalysis } from '../services/analysisResult.js';
    import { confirmAction } from '../services/confirmService.js';
    import { roughDuration } from '../services/analysisLauncher.js';
    import { forgetInterrupted, interruptedStore, resumeInterrupted } from '../services/interruptedAnalyses.js';
    import { registerKeys } from '../services/keyDispatch.js';
    import { canLeaveSubSearchResults } from '../services/positionService.js';
    import { failureText } from '../utils/busyMessage.js';
    import { formatNumber } from '../utils/format.js';
    import {
        markJobsSeen,
        jobsStore,
        coresStore,
        runningJobs,
        waitingJobs,
        endedJobs,
        allPaused,
        isAnalysis,
        isEnded,
        pauseJob,
        resumeJob,
        cancelJob,
        removeJob,
        moveJob,
        toggleAllPaused
    } from '../stores/jobsStore.js';
    import { fileImportMinimizedStore, showFileImportModalStore } from '../stores/importModalStore.js';
    import { tabGroupsStore, groupColorIndex, activateGroup, activeGroupId } from '../stores/libraryGroupStore.js';

    /** @typedef {import('../stores/jobsStore.js').JobInfo} JobInfo */

    /** @type {{ onClose?: () => void }} */
    let { onClose } = $props();

    // Libellé court de chaque genre de tâche ; le registre envoie le code.
    /** @type {Record<string, string>} */
    const KIND_KEYS = {
        'gammonnet-missing': 'calculs.kind.gammonnet',
        'gammonnet-stale': 'calculs.kind.gammonnet',
        'gammonnet-match': 'calculs.kind.gammonnet',
        analysis: 'calculs.kind.gammonnet',
        rollout: 'calculs.kind.rollout',
        'rollout-batch': 'calculs.kind.rolloutBatch',
        maintenance: 'calculs.kind.maintenance',
        'match-stats-fill': 'calculs.kind.maintenance',
        import: 'calculs.kind.import',
        repair: 'calculs.kind.repair',
        transfer: 'calculs.kind.transfer',
        bearoff: 'calculs.kind.bearoff',
        sync: 'calculs.kind.sync',
        export: 'calculs.kind.export',
        'paper-archive': 'calculs.kind.paperArchive',
        print: 'calculs.kind.print'
    };

    /** @param {JobInfo} job */
    const kindLabel = (job) => $t(KIND_KEYS[job.kind] ?? 'calculs.kind.other');

    /** What an analysis nobody named works on. @param {{ reach: string, reachCount: number, cover: string }} detail */
    function reachLabel({ reach, reachCount, cover }) {
        if (reach === 'matches') return $t('analyze.matches', { n: reachCount });
        if (reach === 'positions') return $t('calculs.positions', { n: reachCount });
        return cover === 'stale' ? $t('maintenance.line_analysis_stale') : $t('positionSheet.library');
    }

    // La maintenance nomme sa ligne par son code (`stats.matches`) ; le reste porte déjà son objet.
    /** @param {JobInfo} job */
    function objectLabel(job) {
        if (job.kind === 'maintenance' || job.kind === 'match-stats-fill') return $t(`maintenance.line_${String(job.label).replace('.', '_')}`);
        return job.label || (job.detail?.reach ? reachLabel(job.detail) : '');
    }

    /** @param {number} id */
    const libraryName = (id) => $tabGroupsStore.find((g) => g.id === id)?.name || $t('libraryGroups.unnamed');

    // A bar moves on its own only for a task at work whose length is not known.
    /** @param {JobInfo} job */
    const percent = (job) => (job.total > 0 ? Math.min(100, Math.round((job.done / job.total) * 100)) : job.state === 'running' ? undefined : 0);

    // Dernière position de la file d'une bibliothèque : on ne descend pas plus bas.
    /** @param {JobInfo} job */
    const isLast = (job) => !$waitingJobs.some((j) => j.library === job.library && j.position > job.position);

    /** The speed, per second or, when slow, per minute. @param {number} perSecond */
    const speedText = (perSecond) =>
        perSecond >= 1 ? `${formatNumber(perSecond, { maximumFractionDigits: perSecond < 10 ? 1 : 0 })}/s` : `${formatNumber(perSecond * 60, { maximumFractionDigits: 1 })}/min`;

    /** @type {{ id: string, title: string, live: JobInfo[], ended: JobInfo[] }[]} */
    const families = $derived.by(() => {
        const live = [...$runningJobs, ...$waitingJobs];
        return [
            { id: 'analyses', title: $t('calculs.analyses'), live: live.filter(isAnalysis), ended: $endedJobs.filter(isAnalysis) },
            { id: 'services', title: $t('calculs.services'), live: live.filter((j) => !isAnalysis(j)), ended: $endedJobs.filter((j) => !isAnalysis(j)) }
        ].filter((f) => f.live.length + f.ended.length > 0);
    });

    // Les terminés d'une famille restent repliés tant que quelque chose y court ou attend, ouverts
    // sinon ; un clic de l'utilisateur l'emporte.
    /** @type {Record<string, boolean>} */
    let endedChoice = $state({});
    /** @param {{ id: string, live: JobInfo[] }} family */
    const endedOpen = (family) => endedChoice[family.id] ?? family.live.length === 0;
    $effect(() => {
        void $jobsStore;
        markJobsSeen();
    });

    // How a task ended. One that ran to its end may still have written nothing, or not everything.
    /** @param {JobInfo} job */
    function endOf(job) {
        const { evaluated = 0, refused = 0, failed = 0 } = job.detail ?? {};
        if (job.state !== 'done') return job.state;
        if (evaluated === 0 && refused + failed > 0) return 'nothing';
        return failed > 0 ? 'failures' : 'done';
    }

    /** @param {JobInfo} job */
    function stateText(job) {
        if (isEnded(job)) return $t(`calculs.end_${endOf(job)}`);
        if (job.state === 'paused') return $t('calculs.paused');
        if (job.state === 'waiting') return $t('calculs.waiting');
        return $t(job.yielded ? 'calculs.yielded' : 'calculs.running');
    }

    // An analysis run again takes what is left: nothing is, once it has ended well.
    /** @param {JobInfo} job */
    const restartable = (job) => !!job.detail && !job.detail.caughtUp && endOf(job) !== 'done';

    // Its counts are the only way back to the positions behind them: taking such a row off asks.
    /** @param {JobInfo} job */
    const hasResult = (job) => !!job.detail && ['evaluated', 'refused', 'failed', 'noMove'].some((part) => job.detail[part] > 0);

    /** @param {string} message */
    const confirmed = (message) => confirmAction(message, { confirmLabel: $t('calculs.remove') });

    /** @param {JobInfo} job */
    async function removeEnded(job) {
        if (!hasResult(job) || (await confirmed($t('calculs.removeConfirm')))) removeJob(job.id);
    }

    /** @param {JobInfo[]} jobs */
    async function clearEnded(jobs) {
        const ids = jobs.map((job) => job.id);
        if (jobs.some(hasResult) && !(await confirmed($t('calculs.clearConfirm')))) return;
        for (const id of ids) removeJob(id);
    }

    /** @param {number} id */
    async function forget(id) {
        if (await confirmed($t('calculs.forgetConfirm'))) await forgetInterrupted(id);
    }

    // Le compteur mène à la bibliothèque qui porte la tâche.
    /** @param {number} library */
    async function showLibrary(library) {
        if (library > 0 && library !== $activeGroupId) await activateGroup(library);
    }

    // Escape closes the drawer wherever the focus is: a button that removed its own row leaves it
    // on the page. A field being typed in and the results the drawer opened come first.
    /** @param {KeyboardEvent} event */
    function closeOnEscapeKey(event) {
        if (event.key !== 'Escape' || event.defaultPrevented || canLeaveSubSearchResults()) return;
        if (document.activeElement?.matches('input, textarea, select, [contenteditable]')) return;
        event.preventDefault();
        event.stopPropagation();
        onClose?.();
    }
    $effect(() => registerKeys('jobsPanel', closeOnEscapeKey));
</script>

{#snippet row(/** @type {JobInfo} */ job)}
    {@const ended = isEnded(job)}
    <li class="row" data-testid="job-row" data-job-id={job.id} data-state={job.state}>
        <div class="line">
            <span class="object" title={objectLabel(job)} data-testid="job-object">{objectLabel(job) || kindLabel(job)}</span>
            <span class="state" data-testid={ended ? 'job-end' : 'job-state'}>{stateText(job)}</span>
        </div>
        <div class="line sub">
            {#if objectLabel(job)}<span class="kind">{kindLabel(job)}</span>{/if}
            {#if job.library > 0}
                <span class="library" style="--group-color: var(--group-color-{groupColorIndex(job.library)})" title={libraryName(job.library)} data-testid="job-library">
                    <span class="chip"></span><span class="name">{libraryName(job.library)}</span>
                </span>
            {/if}
        </div>
        {#if job.detail}<JobAnalysis {job} label={objectLabel(job)} />{/if}
        {#if !ended}
            <div class="line">
                <progress class="bar" value={percent(job)} max="100" aria-label={$t('calculs.progress')}></progress>
                {#if job.total > 0}
                    <button type="button" class="count" data-testid="job-count" onclick={() => showLibrary(job.library)}>{formatNumber(job.done)} / {formatNumber(job.total)}</button>
                {:else if job.done > 0}
                    <span class="count">{formatNumber(job.done)}</span>
                {/if}
            </div>
            {#if (job.state === 'running' || job.state === 'paused') && job.detail?.perSecond > 0}
                <div class="line sub">
                    {#if job.state === 'running'}<span data-testid="job-speed">{speedText(job.detail.perSecond)}</span>{/if}
                    <span data-testid="job-left">≈ {roughDuration(job.detail.secondsLeft)}</span>
                </div>
            {/if}
        {:else if job.total > 0 && !job.detail}
            <div class="line sub">
                <button type="button" class="count" data-testid="job-count" onclick={() => showLibrary(job.library)}>{formatNumber(job.done)} / {formatNumber(job.total)}</button>
            </div>
        {/if}
        {#if job.error}<span class="error" data-testid="job-error">{failureText(job.error)}</span>{/if}
        <div class="actions">
            {#if ended}
                {#if restartable(job)}
                    <button type="button" data-testid="job-restart" onclick={() => restartAnalysis(job.id)}>{$t('calculs.restart')}</button>
                {/if}
                <button type="button" data-testid="job-remove" onclick={() => removeEnded(job)}>{$t('calculs.remove')}</button>
            {:else}
                {#if job.state === 'paused'}
                    <button type="button" data-testid="job-resume" onclick={() => resumeJob(job.id)}>{$t('calculs.resume')}</button>
                {:else if job.pausable && job.state === 'running'}
                    <button type="button" data-testid="job-pause" onclick={() => pauseJob(job.id)}>{$t('calculs.pause')}</button>
                {/if}
                {#if job.position > 0}
                    <button type="button" data-testid="job-up" disabled={job.position <= 1} onclick={() => moveJob(job.id, job.position - 2)}>{$t('calculs.moveUp')}</button>
                    <button type="button" data-testid="job-down" disabled={isLast(job)} onclick={() => moveJob(job.id, job.position)}>{$t('calculs.moveDown')}</button>
                    <!-- One that has begun leaves its result: it is cancelled, not taken off the list. -->
                    {#if job.done > 0}
                        <button type="button" data-testid="job-cancel" onclick={() => cancelJob(job.id)}>{$t('calculs.cancel')}</button>
                    {:else}
                        <button type="button" data-testid="job-remove" onclick={() => removeJob(job.id)}>{$t('calculs.remove')}</button>
                    {/if}
                {:else}
                    {#if job.kind === 'import' && $fileImportMinimizedStore}
                        <button
                            type="button"
                            data-testid="job-show"
                            onclick={() => {
                                fileImportMinimizedStore.set(false);
                                showFileImportModalStore.set(true);
                            }}
                        >
                            {$t('calculs.show')}
                        </button>
                    {/if}
                    {#if job.cancelable}
                        <button type="button" data-testid="job-cancel" onclick={() => cancelJob(job.id)}>{$t('calculs.cancel')}</button>
                    {/if}
                {/if}
            {/if}
        </div>
    </li>
{/snippet}

<aside class="jobs-panel" aria-label={$t('calculs.title')} data-testid="jobs-panel">
    <div class="head" data-testid="jobs-head">
        <h2>{$t('calculs.title')}</h2>
        {#if $coresStore}
            <span class="cores" data-testid="jobs-cores"><span class="n">{$t('calculs.cores')}</span> {$coresStore.used} / {$coresStore.total}</span>
        {/if}
        <button type="button" class="close" data-testid="jobs-close" aria-label={$t('common.close')} title={$t('common.close')} onclick={() => onClose?.()}>✕</button>
    </div>
    {#if $runningJobs.length + $waitingJobs.length > 0}
        <button type="button" class="pause-all" data-testid="jobs-pause-all" onclick={() => toggleAllPaused()}>{$allPaused ? $t('calculs.resumeAll') : $t('calculs.pauseAll')}</button>
    {/if}

    <div class="scroll" data-testid="jobs-scroll">
        {#if families.length + $interruptedStore.length === 0}
            <p class="empty" data-testid="jobs-empty">{$t('calculs.empty')}</p>
        {/if}
        {#if $interruptedStore.length > 0}
            <section data-testid="jobs-interrupted">
                <h3>{$t('calculs.interrupted')} <span class="n">{$interruptedStore.length}</span></h3>
                <ul class="list">
                    {#each $interruptedStore as left (left.id)}
                        <li class="row" data-testid="job-interrupted">
                            <span class="object" title={left.label}>{left.label || reachLabel(left.detail)}</span>
                            <JobAnalysis job={{ detail: left.detail }} />
                            {#if left.left > 0}<span class="sub" data-testid="interrupted-left">{$t('calculs.positionsLeft', { n: formatNumber(left.left) })}</span>{/if}
                            <div class="actions">
                                <button type="button" data-testid="interrupted-resume" onclick={() => resumeInterrupted(left.id)}>{$t('calculs.resume')}</button>
                                <button type="button" data-testid="interrupted-forget" onclick={() => forget(left.id)}>{$t('calculs.remove')}</button>
                            </div>
                        </li>
                    {/each}
                </ul>
            </section>
        {/if}
        {#each families as family (family.id)}
            <section data-testid="jobs-{family.id}">
                <h3>{family.title}</h3>
                {#if family.live.length > 0}
                    <ul class="list" data-testid="jobs-live">
                        {#each family.live as job (job.id)}{@render row(job)}{/each}
                    </ul>
                {/if}
                {#if family.ended.length > 0}
                    <div class="ended-head">
                        <button type="button" class="toggle" data-testid="jobs-ended-toggle" aria-expanded={endedOpen(family)} onclick={() => (endedChoice[family.id] = !endedOpen(family))}>
                            <span class="caret" class:open={endedOpen(family)} aria-hidden="true">▸</span>
                            {$t('calculs.ended')} <span class="n">{family.ended.length}</span>
                        </button>
                        <button type="button" data-testid="jobs-clear-ended" onclick={() => clearEnded(family.ended)}>{$t('calculs.clearEnded')}</button>
                    </div>
                    {#if endedOpen(family)}
                        <ul class="list" data-testid="jobs-ended">
                            {#each family.ended as job (job.id)}{@render row(job)}{/each}
                        </ul>
                    {/if}
                {/if}
            </section>
        {/each}
    </div>
</aside>

<style>
    .jobs-panel {
        flex: none;
        width: min(24em, 50%);
        min-height: 0;
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
        box-sizing: border-box;
        padding: var(--space-2);
        border-left: 1px solid var(--color-border);
        background: var(--color-surface);
        color: var(--color-text);
    }
    .head,
    .line,
    .ended-head {
        display: flex;
        align-items: center;
        gap: var(--space-2);
        min-width: 0;
    }
    h2,
    h3 {
        margin: 0;
        font-size: var(--font-size-base);
        font-weight: 600;
    }
    h2 {
        flex: 1;
    }
    .cores,
    .count {
        font-variant-numeric: tabular-nums;
        white-space: nowrap;
    }
    .close,
    .toggle,
    button.count {
        background: none;
        border: none;
        padding: 0;
        color: inherit;
        cursor: pointer;
    }
    button.count {
        text-decoration: underline dotted;
    }
    .pause-all {
        align-self: flex-start;
    }
    /* The one scrolling element: the head stays put. */
    .scroll {
        flex: 1 1 0;
        min-height: 0;
        overflow-y: auto;
        overflow-x: hidden;
        scrollbar-gutter: stable;
        display: flex;
        flex-direction: column;
        gap: var(--space-3);
    }
    .ended-head {
        justify-content: space-between;
        padding-top: var(--space-1);
    }
    .caret {
        display: inline-block;
        width: 1em;
        transition: transform 0.1s;
    }
    .caret.open {
        transform: rotate(90deg);
    }
    .n,
    .empty,
    .state,
    .sub {
        color: var(--color-text-muted);
    }
    .sub {
        font-size: var(--font-size-small);
    }
    .list {
        list-style: none;
        margin: 0;
        padding: 0;
    }
    .row {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
        padding: var(--space-2) 0;
        border-bottom: 1px solid var(--color-border);
    }
    .object,
    .name {
        min-width: 0;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }
    .object {
        flex: 1;
    }
    .state {
        flex: none;
    }
    .library {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        min-width: 0;
    }
    .chip {
        width: 9px;
        height: 9px;
        border-radius: 50%;
        background: var(--group-color);
        flex-shrink: 0;
    }
    .bar {
        flex: 1;
        min-width: 4em;
    }
    .error {
        color: var(--color-danger);
        overflow-wrap: anywhere;
        user-select: text;
    }
    .actions {
        display: flex;
        flex-wrap: wrap;
        gap: var(--space-1);
    }
</style>
