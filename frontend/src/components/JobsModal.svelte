<script>
    // Le panneau Calculs : les tâches durables de toutes les bibliothèques, en cours, en
    // attente et terminées (registre de tâches, ADR-0115).
    import Modal from './Modal.svelte';
    import { trackWidth } from '../utils/trackWidth.js';
    import { t } from '../i18n';
    import JobAnalysis from './JobAnalysis.svelte';
    import { restartAnalysis } from '../services/analysisResult.js';
    import { failureText } from '../utils/busyMessage.js';
    import { markJobsSeen, jobsStore, coresStore, runningJobs, waitingJobs, endedJobs, allPaused, pauseJob, resumeJob, cancelJob, removeJob, moveJob, toggleAllPaused } from '../stores/jobsStore.js';
    import { fileImportMinimizedStore, showFileImportModalStore } from '../stores/importModalStore.js';
    import { tabGroupsStore, groupColorIndex, activateGroup, activeGroupId } from '../stores/libraryGroupStore.js';

    let { visible = false, onClose } = $props();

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

    /** @param {import('../stores/jobsStore.js').JobInfo} job */
    const kindLabel = (job) => $t(KIND_KEYS[job.kind] ?? 'calculs.kind.other');

    // La maintenance nomme sa ligne par son code (`stats.matches`) ; le reste porte déjà son objet.
    /** @param {import('../stores/jobsStore.js').JobInfo} job */
    const objectLabel = (job) => (job.kind === 'maintenance' || job.kind === 'match-stats-fill' ? $t(`maintenance.line_${String(job.label).replace('.', '_')}`) : job.label);

    /** @param {number} id */
    const libraryName = (id) => $tabGroupsStore.find((g) => g.id === id)?.name || $t('libraryGroups.unnamed');

    /** @param {import('../stores/jobsStore.js').JobInfo} job */
    const percent = (job) => (job.total > 0 ? Math.min(100, Math.round((job.done / job.total) * 100)) : null);

    // Dernière position de la file d'une bibliothèque : on ne descend pas plus bas.
    /** @param {import('../stores/jobsStore.js').JobInfo} job */
    const isLast = (job) => !$waitingJobs.some((j) => j.library === job.library && j.position > job.position);

    // Les terminés restent repliés tant que quelque chose court ou attend, ouverts sinon ;
    // un clic de l'utilisateur l'emporte jusqu'à la fermeture du panneau.
    /** @type {boolean | null} */
    let endedChoice = $state(null);
    const endedOpen = $derived(endedChoice ?? $runningJobs.length + $waitingJobs.length === 0);
    $effect(() => {
        if (!visible) endedChoice = null;
        else {
            void $jobsStore;
            markJobsSeen();
        }
    });

    // How a task ended. One that ran to its end may still have written nothing, or not everything.
    /** @param {import('../stores/jobsStore.js').JobInfo} job */
    function endOf(job) {
        const { evaluated = 0, refused = 0, failed = 0 } = job.detail ?? {};
        if (job.state !== 'done') return job.state;
        if (evaluated === 0 && refused + failed > 0) return 'nothing';
        return failed > 0 ? 'failures' : 'done';
    }

    // An analysis run again takes what is left: nothing is, once it has ended well.
    /** @param {import('../stores/jobsStore.js').JobInfo} job */
    const restartable = (job) => !!job.detail && endOf(job) !== 'done';

    // Below this width, in ems of the panel's text, the columns no longer hold a row on one line.
    const NARROW_EM = 60;
    let narrow = $state(false);
    /** @param {HTMLElement} node */
    const narrowBelow = (node) => trackWidth(node, (width) => (narrow = width < NARROW_EM * parseFloat(getComputedStyle(node).fontSize)));

    function clearEnded() {
        for (const job of $endedJobs) removeJob(job.id);
    }

    // Le compteur mène à la bibliothèque qui porte la tâche.
    /** @param {number} library */
    async function showLibrary(library) {
        if (library > 0 && library !== $activeGroupId) await activateGroup(library);
        onClose?.();
    }
</script>

{#snippet rows(/** @type {string} */ id, /** @type {import('../stores/jobsStore.js').JobInfo[]} */ list)}
    <ul class="list">
        {#each list as job (job.id)}
            {@const pct = percent(job)}
            <li class="row" data-testid="job-row" data-job-id={job.id} data-state={job.state}>
                <span class="ident">
                    <span class="kind">
                        {kindLabel(job)}{#if job.state === 'running' && job.yielded}
                            <span class="yielded" data-testid="job-yielded">{$t('calculs.yielded')}</span>{/if}
                    </span>
                    <span class="object" title={objectLabel(job)}>{objectLabel(job)}</span>
                    {#if job.library > 0}
                        <span class="library" style="--group-color: var(--group-color-{groupColorIndex(job.library)})" title={libraryName(job.library)} data-testid="job-library">
                            <span class="chip"></span><span class="name">{libraryName(job.library)}</span>
                        </span>
                    {:else}
                        <span class="library"></span>
                    {/if}
                </span>
                <span class="meter">
                    <progress class="bar" value={pct ?? undefined} max="100" aria-label={$t('calculs.progress')}></progress>
                    {#if job.total > 0}
                        <button type="button" class="count" data-testid="job-count" onclick={() => showLibrary(job.library)}>{job.done} / {job.total}</button>
                    {:else}
                        <span class="count">{job.done > 0 ? job.done : ''}</span>
                    {/if}
                    <span class="actions">
                        {#if id === 'running'}
                            {#if job.state === 'paused'}
                                <button type="button" data-testid="job-resume" onclick={() => resumeJob(job.id)}>{$t('calculs.resume')}</button>
                            {:else if job.pausable}
                                <button type="button" data-testid="job-pause" onclick={() => pauseJob(job.id)}>{$t('calculs.pause')}</button>
                            {/if}
                            {#if job.kind === 'import' && $fileImportMinimizedStore}
                                <button
                                    type="button"
                                    data-testid="job-show"
                                    onclick={() => {
                                        fileImportMinimizedStore.set(false);
                                        showFileImportModalStore.set(true);
                                        onClose?.();
                                    }}
                                >
                                    {$t('calculs.show')}
                                </button>
                            {/if}
                            {#if job.cancelable}
                                <button type="button" data-testid="job-cancel" onclick={() => cancelJob(job.id)}>{$t('calculs.cancel')}</button>
                            {/if}
                        {:else if id === 'waiting'}
                            {#if job.state === 'paused'}
                                <span class="end" data-testid="job-paused">{$t('calculs.pause')}</span>
                                <button type="button" data-testid="job-resume" onclick={() => resumeJob(job.id)}>{$t('calculs.resume')}</button>
                            {/if}
                            <button type="button" data-testid="job-up" disabled={job.position <= 1} onclick={() => moveJob(job.id, job.position - 2)}>{$t('calculs.moveUp')}</button>
                            <button type="button" data-testid="job-down" disabled={isLast(job)} onclick={() => moveJob(job.id, job.position)}>{$t('calculs.moveDown')}</button>
                            <button type="button" data-testid="job-remove" onclick={() => removeJob(job.id)}>{$t('calculs.remove')}</button>
                        {:else}
                            <span class="end" data-testid="job-end">{$t(`calculs.end_${endOf(job)}`)}</span>
                            {#if restartable(job)}
                                <button type="button" data-testid="job-restart" onclick={() => restartAnalysis(job.id)}>{$t('calculs.restart')}</button>
                            {/if}
                            <button type="button" data-testid="job-remove" onclick={() => removeJob(job.id)}>{$t('calculs.remove')}</button>
                        {/if}
                    </span>
                </span>
                {#if job.detail || job.error}
                    <span class="result">
                        {#if job.error}<span class="error" data-testid="job-error">{failureText(job.error)}</span>{/if}
                        {#if job.detail}<JobAnalysis {job} onopened={() => onClose?.()} />{/if}
                    </span>
                {/if}
            </li>
        {/each}
    </ul>
{/snippet}

{#snippet group(/** @type {string} */ id, /** @type {string} */ title, /** @type {import('../stores/jobsStore.js').JobInfo[]} */ list)}
    {#if list.length > 0}
        <section data-testid="jobs-{id}">
            <h3>{title} <span class="n">{list.length}</span></h3>
            {@render rows(id, list)}
        </section>
    {/if}
{/snippet}

<Modal open={visible} onclose={onClose} size="tall" label={$t('calculs.title')}>
    <h2 class="modal-title">{$t('calculs.title')}</h2>
    <div class="head" data-testid="jobs-head">
        {#if $coresStore}
            <span class="cores" data-testid="jobs-cores"><span class="n">{$t('calculs.cores')}</span> {$coresStore.used} / {$coresStore.total}</span>
        {/if}
        <button type="button" data-testid="jobs-pause-all" disabled={$runningJobs.length + $waitingJobs.length === 0} onclick={() => toggleAllPaused()}>
            {$allPaused ? $t('calculs.resumeAll') : $t('calculs.pauseAll')}
        </button>
    </div>

    <div class="scroll" class:narrow data-testid="jobs-scroll" use:narrowBelow>
        {#if $jobsStore.length === 0}
            <p class="empty" data-testid="jobs-empty">{$t('calculs.empty')}</p>
        {/if}
        {@render group('running', $t('calculs.running'), $runningJobs)}
        {@render group('waiting', $t('calculs.waiting'), $waitingJobs)}
        {#if $endedJobs.length > 0}
            <section data-testid="jobs-ended">
                <h3 class="ended-head">
                    <button type="button" class="toggle" data-testid="jobs-ended-toggle" aria-expanded={endedOpen} onclick={() => (endedChoice = !endedOpen)}>
                        <span class="caret" class:open={endedOpen} aria-hidden="true">▸</span>
                        {$t('calculs.ended')} <span class="n">{$endedJobs.length}</span>
                    </button>
                    <button type="button" data-testid="jobs-clear-ended" onclick={clearEnded}>{$t('calculs.clearEnded')}</button>
                </h3>
                {#if endedOpen}
                    {@render rows('ended', $endedJobs)}
                {/if}
            </section>
        {/if}
    </div>
</Modal>

<style>
    .head {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-2);
    }
    .cores {
        font-variant-numeric: tabular-nums;
    }
    /* The one scrolling element: the box is as tall as the window, the head stays put. */
    .scroll {
        flex: 1 1 0;
        min-height: 0;
        overflow-y: auto;
        overflow-x: hidden;
        scrollbar-gutter: stable;
        margin: 0 calc(-1 * var(--space-2));
        padding: 0 var(--space-2);
        display: grid;
        grid-template-columns: auto minmax(0, 1fr) auto 8em auto auto;
        align-content: start;
        column-gap: var(--space-3);
    }
    /* One grid for the three groups: sections, lists and rows pass its columns down, so a
       column sits at the same place in every group. */
    .scroll > * {
        grid-column: 1 / -1;
    }
    section {
        display: grid;
        grid-template-columns: subgrid;
    }
    section > * {
        grid-column: 1 / -1;
    }
    .narrow,
    .narrow section {
        display: block;
    }
    .yielded {
        display: block;
        font-size: var(--font-size-small);
        font-style: italic;
    }
    h3 {
        margin: var(--space-2) 0 var(--space-1);
        font-weight: 600;
    }
    section:first-of-type h3 {
        margin-top: 0;
    }
    .ended-head {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: var(--space-2);
        font-weight: normal;
    }
    .toggle {
        background: none;
        border: none;
        padding: 0;
        color: inherit;
        font-weight: 600;
        cursor: pointer;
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
    .end,
    .kind {
        color: var(--color-text-muted);
    }
    /* Wide: rows aligned on the panel's shared columns (subgrid). Narrow: each
       row on two lines, what the task is above, where it stands and what to do below. */
    .list {
        list-style: none;
        margin: 0;
        padding: 0;
        display: grid;
        grid-template-columns: subgrid;
    }
    .row {
        grid-column: 1 / -1;
        display: grid;
        grid-template-columns: subgrid;
        align-items: center;
        padding: var(--space-1) 0;
        border-bottom: 1px solid var(--color-border);
    }
    .ident,
    .meter {
        display: contents;
    }
    .result {
        grid-column: 1 / -1;
        min-width: 0;
    }
    .error {
        display: block;
        color: var(--color-danger);
        overflow-wrap: anywhere;
        user-select: text;
    }
    .narrow .list {
        display: block;
    }
    .narrow .row {
        display: flex;
        flex-direction: column;
        align-items: stretch;
        gap: var(--space-1);
    }
    .narrow .ident,
    .narrow .meter {
        display: flex;
        align-items: center;
        gap: var(--space-2);
        min-width: 0;
    }
    .narrow .meter {
        flex-wrap: wrap;
        justify-content: flex-end;
    }
    .narrow .object {
        flex: 1 1 0;
    }
    .narrow .bar {
        flex: 1 1 6em;
        min-width: 4em;
    }
    .narrow .library:empty {
        display: none;
    }
    .object,
    .name {
        min-width: 0;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }
    .library {
        max-width: 12em;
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
        width: 100%;
    }
    .narrow .bar {
        width: auto;
    }
    .count {
        justify-self: end;
        text-align: right;
        white-space: nowrap;
        font-variant-numeric: tabular-nums;
    }
    button.count {
        background: none;
        border: none;
        padding: 0;
        color: inherit;
        cursor: pointer;
        text-decoration: underline dotted;
    }
    .actions {
        display: inline-flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-1);
        justify-content: flex-end;
    }
</style>
