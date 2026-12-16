<script>
    // L'assistant d'import de document : lit un PDF, un document rédigé, des images ou un Relevé,
    // fait confirmer une fois les défauts du document et le sens de jeu,
    // montre les entrées à vérifier avec leur note, puis importe — au même
    // niveau que `document import --accept-complete --fallback`.
    import { t } from '../i18n';
    import Modal from './Modal.svelte';
    import DocumentVerifySheet from './DocumentVerifySheet.svelte';
    import DocumentLiveSheet from './DocumentLiveSheet.svelte';
    import { dismissCarried } from '../services/documentLiveService.js';
    import DocumentCalibrate from './DocumentCalibrate.svelte';
    import DocumentAddDiagram from './DocumentAddDiagram.svelte';
    import DocumentImportStep from './DocumentImportStep.svelte';
    import { parseContext, awayOf } from '../utils/xgidContext.js';
    import HelpModal from './HelpModal.svelte';
    import { documentImportStore, lowYield, toTreat } from '../stores/documentImportStore.js';
    import {
        confirmDocument,
        runDocumentImport,
        openImportedCollection,
        closeDocumentImport,
        cancelDocumentImport,
        isWrittenDocument,
        setSheetFilters,
        setSheetSelection,
        setStep,
        startCalibration,
        cancelCalibration,
        cancelAdding
    } from '../services/documentImportService.js';

    let { visible = false } = $props();

    // « ? » ouvre l'aide de la planche par-dessus l'assistant, qui reste ouvert dessous.
    let helpOpen = $state(false);
    /** @param {KeyboardEvent} e */
    function modalKey(e) {
        if (s.calibration || s.adding) return;
        if (e.key === '?' && !e.ctrlKey && !e.metaKey && !(e.target instanceof HTMLInputElement)) {
            e.preventDefault();
            helpOpen = true;
            return;
        }
        if (s.phase === 'reading') liveSheet?.handleKey(e);
        else sheet?.handleKey(e);
    }
    function closeHelp() {
        helpOpen = false;
        queueMicrotask(() => sheet?.focus());
    }

    // The summary ends on Close: Enter dismisses it, as the window's other dialogs.
    /** @param {HTMLElement} node */
    function focusOnMount(node) {
        node.focus();
    }
    /** @type {any} */
    let sheet = $state();
    /** @type {any} */
    let liveSheet = $state();

    const s = $derived($documentImportStore);
    const summary = $derived(s.summary);
    const defaults = $derived(summary?.defaults ?? null);
    // La liste des refus et l'offre du repli viennent de Go (document.Review) ; ici, l'affichage seul.
    const refused = $derived(s.review.refused ?? []);
    const unconfirmed = $derived(!!defaults && (!defaults.confirmed || (!!defaults.direction && !defaults.direction.confirmed)));
    // The stage the reading is in, named: opening (nothing counted yet), examining (every page's
    // drawing searched for a board font, before a scanned book is read), reading, finishing (the
    // last page is done, the Relevé is being assembled; a scanned book counts its steps).
    const stage = $derived(
        !s.progress || s.progress.pages <= 0 ? 'opening' : s.progress.stage === 'examine' ? 'examining' : s.progress.stage === 'finish' || s.progress.page >= s.progress.pages ? 'finishing' : 'reading'
    );
    const stageKey = {
        opening: 'documentImport.stage.opening',
        examining: 'documentImport.stage.examining',
        reading: 'documentImport.stage.reading',
        finishing: 'documentImport.stage.finishing'
    };
    const busy = $derived(s.phase === 'reading' || s.phase === 'importing');
    const percent = $derived(s.progress && s.progress.pages > 0 ? Math.round((s.progress.page / s.progress.pages) * 100) : 0);
    // Le temps restant se tire de la vitesse moyenne depuis le début ; muet avant deux pages.
    const eta = $derived.by(() => {
        const p = s.progress;
        if (!p || p.page < 2 || p.page >= p.pages) return '';
        const secs = Math.round((((Date.now() - p.startedAt) / p.page) * (p.pages - p.page)) / 1000);
        return secs >= 60 ? `${Math.floor(secs / 60)} min ${String(secs % 60).padStart(2, '0')} s` : `${secs} s`;
    });
    // L'import prend les sûres, les vérifiées et les validées par échantillon (et ce que les cases
    // acceptent) ; le reste attend une autre séance, compté à côté.
    const importable = $derived(Math.max(0, (summary?.entries ?? 0) - (summary?.rejected ?? 0) - refused.length));
    const canImport = $derived(s.phase === 'review' && importable > 0);

    // Un bouton ou une case cliqués gardent le focus, ou le perdent en disparaissant : la planche
    // le reprend pour que V, E, N... continuent d'agir.
    /** @param {MouseEvent} e */
    function refocus(e) {
        if (!(e.target instanceof Element) || !e.target.closest('button, input[type="checkbox"]')) return;
        queueMicrotask(() => sheet?.focus());
    }

    // Chaque compte d'entrées montre ses entrées dans la planche.
    function showAll() {
        setSheetFilters([]);
        setSheetSelection([]);
        sheet?.focus();
    }
    /** @param {string} f a field code of a doubt, as document.ReviewItem names it */
    function fieldLabel(f) {
        switch (f) {
            case 'context':
                return $t('documentImport.field.context');
            case 'cube':
                return $t('documentImport.field.cube');
            case 'dice':
                return $t('documentImport.field.dice');
            case 'score':
                return $t('documentImport.field.score');
            case 'turn':
                return $t('documentImport.field.turn');
            case 'checkers':
                return $t('documentImport.field.checkers');
            case 'diagram':
                return $t('documentImport.field.diagram');
            case 'orientation':
                return $t('documentImport.field.orientation');
            case 'pips':
                return $t('documentImport.field.pips');
            default:
                return f;
        }
    }
    // Le contexte par défaut dit en mots, une pastille par champ que le document n'imprime pas.
    const directionConfirmed = $derived(!!defaults?.direction?.confirmed);
    // Once the document's defaults and direction are confirmed, their band folds into a button
    // of the sheet's toolbar.
    let defaultsOpen = $state(false);
    const defaultsShown = $derived(unconfirmed || defaultsOpen || s.sheet.length === 0);
    const contextPills = $derived.by(() => {
        const c = defaults ? parseContext(defaults.context) : null;
        /** @type {{label: string, assumed?: boolean}[]} */
        const out = [];
        if (!c) return out;
        const printed = new Set(defaults?.printed ?? []);
        if (!printed.has('cube'))
            out.push({
                label:
                    c.owner === 0
                        ? $t('documentImport.ctx.cubeCentred')
                        : $t('documentImport.ctx.cube', { value: 2 ** c.cube, owner: $t(`documentImport.sheet.owner.${c.owner === 1 ? 'bottom' : 'top'}`) })
            });
        if (!printed.has('dice')) {
            out.push({ label: c.dice === '00' ? $t('documentImport.ctx.noDice') : $t('documentImport.ctx.dice', { a: c.dice[0], b: c.dice[1] }) });
            out.push({ label: c.turn === -1 ? $t('documentImport.ctx.turnTop') : $t('documentImport.ctx.turnBottom') });
        }
        if (!printed.has('score')) {
            const away = awayOf(c);
            out.push({ label: away ? $t('documentImport.ctx.score', away) : $t('documentImport.ctx.money') });
        }
        if (defaults?.direction) out.push({ label: defaults.direction.home === 'left' ? $t('documentImport.ctx.homeLeft') : $t('documentImport.ctx.homeRight'), assumed: true });
        return out;
    });
    const pages = $derived.by(() => {
        try {
            return JSON.parse(s.releve || '{}').document?.pages ?? 0;
        } catch {
            return 0;
        }
    });
    const verifiedCount = $derived(s.sheet.filter((e) => e.verified || e.sampled).length);
    const leftCount = $derived(s.sheet.filter(toTreat).length);
    const reviewing = $derived(!!summary && (s.phase === 'review' || s.phase === 'importing') && !s.calibration && !s.adding);
    const step = $derived(s.phase === 'reading' || !summary ? 1 : s.step === 'import' ? 3 : 2);
    // « Modifier » le contexte : la vue Par champ, sa plage couvrant tout le document.
    function modifyDefaults() {
        sheet?.openRange();
    }
    // Le repli assisté n'est proposé que sur un rendement bas, et sur un document : un Relevé
    // ouvert seul n'a pas de pages à montrer.
    const offerCalibration = $derived(s.phase === 'review' && !s.calibration && !!s.path && !/\.json$/i.test(s.path) && lowYield(summary));
</script>

<Modal
    open={visible}
    onclose={() => (s.calibration ? cancelCalibration() : s.adding ? cancelAdding() : cancelDocumentImport())}
    size={s.sheet.length > 0 || s.adding || s.calibration ? 'frame' : 'wide'}
    label={$t('documentImport.title')}
    onkeydown={modalKey}
>
    <header class="doc-head">
        <div class="doc-head-title">
            <h2 class="doc-title">{$t('documentImport.title')}</h2>
            {#if summary}
                <span class="doc-subtitle" data-testid="document-import-summary">
                    <button type="button" class="doc-link" data-testid="document-import-show-all" disabled={s.sheet.length === 0} onclick={showAll}>
                        {pages > 0
                            ? $t('documentImport.subtitle', { title: summary.title, entries: summary.entries, pages })
                            : $t('documentImport.summary', { title: summary.title, entries: summary.entries })}
                    </button>
                    {#if summary.partial}
                        <span class="doc-partial" data-testid="document-import-partial" title={$t('documentImport.partialTitle')}>
                            ⏸ {$t('documentImport.partial', { pages: summary.partial.pages, of: summary.partial.of })}
                        </span>
                    {/if}
                    {#if offerCalibration}
                        <button type="button" class="doc-calibrate" data-testid="document-import-calibrate" title={$t('documentImport.calibrate.offer')} onclick={() => startCalibration()}>
                            ⌖ {$t('documentImport.calibrate.start')}
                        </button>
                    {/if}
                </span>
            {/if}
        </div>
        <ol class="doc-steps" data-testid="document-import-steps">
            {#each [1, 2, 3] as n (n)}
                <li class:done={n < step} class:current={n === step} aria-current={n === step ? 'step' : undefined} data-testid="document-import-step-{n}">
                    {n < step ? '✓ ' : ''}{n}
                    {$t(n === 1 ? 'documentImport.steps.reading' : n === 2 ? 'documentImport.steps.verify' : 'documentImport.steps.import')}
                </li>
            {/each}
        </ol>
    </header>
    <div class="doc-frame">
        {#if s.phase === 'reading'}
            <p data-testid="document-import-reading" data-stage={stage}>{$t(stageKey[stage])}</p>
            {#if s.progress && s.progress.pages > 0}
                <div class="progress-bar-container"><div class="progress-bar" style="width: {percent}%"></div></div>
                <p class="doc-progress" data-testid="document-import-progress">
                    {$t(
                        s.progress.stage === 'finish'
                            ? 'documentImport.progressFinish'
                            : stage === 'examining'
                              ? 'documentImport.progressExamined'
                              : isWrittenDocument(s.path)
                                ? 'documentImport.progressPictures'
                                : 'documentImport.progress',
                        {
                            page: s.progress.page,
                            pages: s.progress.pages,
                            diagrams: s.progress.diagrams,
                            percent
                        }
                    )}{eta ? ` · ${$t('documentImport.eta', { eta })}` : ''}
                </p>
            {/if}
            {#if s.liveWarning}
                <p class="doc-error" role="alert" data-testid="document-import-live-stale">{$t('documentImport.live.stale', { err: s.liveWarning })}</p>
            {/if}
            <DocumentLiveSheet bind:this={liveSheet} orientation={s.live?.defaults?.direction?.home === 'left' ? 'left' : 'right'} />
        {/if}
        {#if s.error}
            <p class="doc-error" role="alert" data-testid="document-import-error">{s.error}</p>
        {/if}
        {#if s.calibration}
            <!-- Échap et la croix quittent l'étape, pas l'assistant (onclose ci-dessus). -->
            <DocumentCalibrate {busy} />
        {:else if s.adding}
            <DocumentAddDiagram {busy} />
        {:else if reviewing && s.step === 'import'}
            <DocumentImportStep {contextPills} {directionConfirmed} {importable} />
        {:else if reviewing}
            {#if defaults && defaultsShown}
                <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
                <section class="doc-defaults" data-testid="document-import-defaults" onclick={refocus}>
                    <strong>{$t('documentImport.whenUnprinted')}</strong>
                    {#each contextPills as p (p.label)}
                        <span class="doc-pill" class:assumed={p.assumed && !directionConfirmed} data-testid={p.assumed ? 'document-import-direction' : undefined}>
                            {p.label}{#if p.assumed}
                                · {directionConfirmed ? $t('documentImport.ctx.confirmed') : $t('documentImport.ctx.assumed')}{/if}
                        </span>
                    {/each}
                    <span class="doc-spacer"></span>
                    <button type="button" data-testid="document-import-modify" disabled={busy || s.sheet.length === 0} onclick={modifyDefaults}>{$t('documentImport.modify')}</button>
                    {#if unconfirmed}
                        <button type="button" class="primary" data-testid="document-import-confirm" disabled={busy} onclick={() => confirmDocument()}>{$t('documentImport.itsRight')}</button>
                    {:else}
                        <button type="button" data-testid="document-import-defaults-fold" aria-label={$t('common.close')} title={$t('common.close')} onclick={() => (defaultsOpen = false)}>▴</button>
                    {/if}
                </section>
            {/if}
            {#if s.carried && s.phase === 'review'}
                <p class="doc-carried" role={s.carried.warning ? 'alert' : 'status'} data-testid="document-import-carried">
                    {#if s.carried.warning}
                        <span data-testid="document-import-carried-failed">{$t('documentImport.live.carryFailed', { err: s.carried.warning })}</span>
                    {:else}
                        {$t('documentImport.live.carried', { n: s.carried.entries })}
                    {/if}
                    {#if s.carried.reread}
                        <span data-testid="document-import-carried-reread">· {$t('documentImport.live.reread', { n: s.carried.reread })}</span>
                    {/if}
                    {#if s.carried.lost?.length}
                        <span data-testid="document-import-carried-lost">· {$t('documentImport.live.lost', { n: s.carried.lost.length, ranks: s.carried.lost.join(', ') })}</span>
                    {/if}
                    {#if s.carried.defaultsChanged || s.carried.directionChanged}
                        <span data-testid="document-import-carried-changed">· {$t('documentImport.live.changed')}</span>
                    {/if}
                    <button type="button" class="doc-link" data-testid="document-import-carried-close" onclick={dismissCarried}>{$t('common.close')}</button>
                </p>
            {/if}
            {#if s.sheet.length > 0}
                <DocumentVerifySheet bind:this={sheet} {fieldLabel} {busy}>
                    {#snippet toolbarEnd()}
                        {#if defaults && !defaultsShown}
                            <button
                                type="button"
                                data-testid="document-import-defaults-open"
                                title="{$t('documentImport.whenUnprinted')} {contextPills.map((p) => p.label).join(' · ')}"
                                onclick={() => (defaultsOpen = true)}
                            >
                                {$t('documentImport.defaultsShort')} ▾
                            </button>
                        {/if}
                    {/snippet}
                </DocumentVerifySheet>
            {/if}
        {/if}
        {#if s.phase === 'done' && s.result}
            <p data-testid="document-import-done">
                <button type="button" class="doc-link" data-testid="document-import-open-collection" title={$t('documentImport.openCollection')} onclick={openImportedCollection}>
                    {$t('documentImport.imported', { collection: s.result.collection, added: s.result.added, repeated: s.result.repeated })}
                </button>
            </p>
            {#if s.result.left > 0 || s.result.rejected > 0}
                <p data-testid="document-import-left">{$t('documentImport.importedLeft', { left: s.result.left ?? 0, rejected: s.result.rejected ?? 0 })}</p>
            {/if}
            <p>
                {$t('documentImport.importedDetail', {
                    entries: s.result.entries,
                    positions: s.result.positions,
                    fresh: s.result.newPositions,
                    complete: s.result.complete,
                    fallback: s.result.fallback
                })}
            </p>
        {/if}
    </div>
    {#snippet footer()}
        {#if s.phase === 'done'}
            <button type="button" class="primary" data-testid="document-import-close" use:focusOnMount onclick={closeDocumentImport}>{$t('common.close')}</button>
        {:else if !s.adding && !s.calibration}
            {#if reviewing}
                <div class="doc-footer-progress" data-testid="document-import-progress-footer">
                    <div class="progress-bar-container"><div class="progress-bar" style="width: {s.sheet.length ? Math.round((verifiedCount / s.sheet.length) * 100) : 0}%"></div></div>
                    <span>{$t('documentImport.footer', { verified: verifiedCount, entries: s.sheet.length, left: leftCount })}</span>
                </div>
            {/if}
            {#if reviewing && s.step === 'import'}
                <button type="button" data-testid="document-import-back" onclick={() => setStep('verify')}>{$t('documentImport.toVerify')}</button>
            {/if}
            <button type="button" data-testid="document-import-cancel" onclick={cancelDocumentImport}>{$t('common.cancel')}</button>
            {#if reviewing && s.step === 'import'}
                <button type="button" class="primary" data-testid="document-import-run" disabled={!canImport} onclick={runDocumentImport}>
                    {$t('documentImport.runPositions', { n: importable })}
                </button>
            {:else}
                <button type="button" class="primary" data-testid="document-import-next" disabled={!reviewing} onclick={() => setStep('import')}>{$t('documentImport.toImport')}</button>
            {/if}
        {/if}
    {/snippet}
</Modal>
{#if helpOpen}
    <HelpModal visible={helpOpen} onClose={closeHelp} tab="shortcuts" heading={$t('documentImport.sheet.helpHeading')} layer="raised" />
{/if}

<style>
    /* The work area takes the height the title and the footer leave; what does not fit
       scrolls in its own column, never the window. */
    .doc-frame {
        flex: 1;
        min-height: 0;
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
    }
    .doc-frame > p {
        margin: 0;
    }
    .doc-head {
        display: flex;
        align-items: center;
        gap: var(--space-3, 12px);
        margin-bottom: var(--space-1);
    }
    .doc-head-title {
        flex: 1;
        min-width: 0;
        display: flex;
        flex-direction: column;
    }
    .doc-subtitle {
        color: var(--color-text-muted);
        font-size: var(--font-size-small);
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
        display: flex;
        gap: var(--space-2);
    }
    .doc-subtitle .doc-link {
        color: inherit;
    }
    .doc-steps {
        display: flex;
        gap: var(--space-1);
        list-style: none;
        margin: 0;
        padding: 0;
        font-size: var(--font-size-small);
        white-space: nowrap;
    }
    .doc-steps li {
        padding: 2px 10px;
        border-radius: 999px;
        background: var(--color-surface-alt);
        color: var(--color-text-muted);
    }
    .doc-steps li.done {
        color: var(--color-primary);
    }
    .doc-steps li.current {
        background: var(--color-primary);
        color: var(--color-on-primary);
        font-weight: 600;
    }
    .doc-defaults {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-1) var(--space-2);
        padding: var(--space-1) var(--space-2);
        border: 1px solid var(--color-border);
        border-radius: 6px;
        background: var(--color-surface-alt);
    }
    .doc-defaults strong {
        font-size: var(--font-size-small);
    }
    .doc-pill {
        padding: 1px 8px;
        border: 1px solid var(--color-border);
        border-radius: 6px;
        background: var(--color-surface);
    }
    .doc-pill.assumed {
        border-color: var(--color-warning, var(--color-danger));
        color: var(--color-warning, var(--color-danger));
    }
    .doc-spacer {
        flex: 1;
    }
    .doc-footer-progress {
        flex: 1;
        display: flex;
        align-items: center;
        gap: var(--space-2);
        color: var(--color-text-muted);
    }
    .doc-footer-progress .progress-bar-container {
        width: 160px;
        height: 6px;
    }
    .doc-partial {
        color: var(--color-danger);
        font-weight: 600;
        white-space: nowrap;
    }
    .progress-bar-container {
        width: 100%;
        background-color: var(--color-border);
        border-radius: 4px;
        overflow: hidden;
        height: 8px;
    }
    .progress-bar {
        height: 100%;
        background-color: var(--color-text);
        transition: width 0.2s ease;
    }
    .doc-carried {
        margin: 0;
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-1);
    }
    .doc-progress {
        margin: var(--space-2) 0;
        color: var(--color-text-muted);
    }
    .doc-title {
        margin: 0;
        font-size: var(--font-size-dialog-title);
    }
    .doc-link {
        background: none;
        border: none;
        padding: 0;
        color: var(--color-primary);
        text-decoration: underline;
        cursor: pointer;
        text-align: left;
    }
    .doc-link:disabled {
        color: inherit;
        text-decoration: none;
        cursor: default;
    }
    .doc-error {
        color: var(--color-danger, inherit);
    }
</style>
