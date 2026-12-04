<script>
    // L'assistant d'import de document : lit un PDF, un document rédigé, des images ou un Relevé,
    // fait confirmer une fois les défauts du document et le sens de jeu,
    // montre les entrées à vérifier avec leur note, puis importe — au même
    // niveau que `document import --accept-complete --fallback`.
    import { t } from '../i18n';
    import Modal from './Modal.svelte';
    import DocumentVerifySheet from './DocumentVerifySheet.svelte';
    import DocumentCalibrate from './DocumentCalibrate.svelte';
    import DocumentAddDiagram from './DocumentAddDiagram.svelte';
    import HelpModal from './HelpModal.svelte';
    import { collectionsStore } from '../stores/collectionStore.js';
    import { documentImportStore, lowYield } from '../stores/documentImportStore.js';
    import {
        confirmDocument,
        setChoice,
        runDocumentImport,
        openImportedCollection,
        closeDocumentImport,
        cancelDocumentImport,
        isWrittenDocument,
        setSheetFilters,
        toggleSheetFilter,
        setSheetSelection,
        showSheetEntry,
        moveToTreat,
        startCalibration,
        cancelCalibration,
        cancelAdding
    } from '../services/documentImportService.js';
    import { TO_TREAT } from '../stores/documentImportStore.js';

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
        sheet?.handleKey(e);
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
    function showComplete() {
        toggleSheetFilter('complete', true);
        moveToTreat();
        sheet?.focus();
    }
    function showFallback() {
        setSheetFilters([]);
        setSheetSelection([...fallbackRanks]);
        showSheetEntry(fallbackRanks[0]);
        sheet?.focus();
    }

    function showLeft() {
        setSheetFilters([...TO_TREAT]);
        moveToTreat();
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
    const fallbackRanks = $derived(s.review.fallbackRanks ?? []);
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
    <h2 class="doc-title">{$t('documentImport.title')}</h2>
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
        {/if}
        {#if s.error}
            <p class="doc-error" role="alert" data-testid="document-import-error">{s.error}</p>
        {/if}
        {#if s.calibration}
            <!-- Échap et la croix quittent l'étape, pas l'assistant (onclose ci-dessus). -->
            <DocumentCalibrate {busy} />
        {:else if s.adding}
            <DocumentAddDiagram {busy} />
        {:else if summary && (s.phase === 'review' || s.phase === 'importing')}
            <p class="doc-counts" data-testid="document-import-summary">
                <button type="button" class="doc-link" data-testid="document-import-show-all" disabled={s.sheet.length === 0} onclick={showAll}
                    >{$t('documentImport.summary', { title: summary.title, entries: summary.entries })}</button
                >
                {#if summary.partial}
                    <span class="doc-partial" data-testid="document-import-partial" title={$t('documentImport.partialTitle')}
                        >⏸ {$t('documentImport.partial', { pages: summary.partial.pages, of: summary.partial.of })}</span
                    >
                {/if}
                {#if offerCalibration}
                    <button type="button" class="doc-calibrate" data-testid="document-import-calibrate" title={$t('documentImport.calibrate.offer')} onclick={() => startCalibration()}
                        >⌖ {$t('documentImport.calibrate.start')}</button
                    >
                {/if}
            </p>
            {#if defaults}
                <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
                <section class="doc-block doc-defaults" data-testid="document-import-defaults" onclick={refocus}>
                    <p>
                        <strong>{$t('documentImport.defaults')}</strong>
                        {defaults.description} ({defaults.context})
                        {#if defaults.direction}
                            <span data-testid="document-import-direction">
                                · {$t('documentImport.direction', { description: defaults.direction.description })}
                            </span>
                        {/if}
                        {#if unconfirmed}
                            <button type="button" data-testid="document-import-confirm" disabled={busy} onclick={() => confirmDocument()}>{$t('documentImport.confirm')}</button>
                        {/if}
                    </p>
                </section>
            {/if}
            <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
            <fieldset class="doc-choices" onclick={refocus}>
                <span class="doc-choice">
                    <label>
                        <input type="checkbox" data-testid="document-import-complete" checked={s.acceptComplete} onchange={(e) => setChoice('acceptComplete', e.currentTarget.checked)} />
                        {$t('documentImport.acceptComplete')}
                    </label>
                    <button type="button" class="doc-link doc-count" data-testid="document-import-show-complete" disabled={!summary.complete || s.sheet.length === 0} onclick={showComplete}
                        >{summary.complete}</button
                    >
                </span>
                <span class="doc-choice">
                    <label>
                        <input
                            type="checkbox"
                            data-testid="document-import-fallback"
                            checked={s.fallback}
                            disabled={fallbackRanks.length === 0}
                            onchange={(e) => setChoice('fallback', e.currentTarget.checked)}
                        />
                        {$t('documentImport.fallback')}
                    </label>
                    <button type="button" class="doc-link doc-count" data-testid="document-import-show-fallback" disabled={fallbackRanks.length === 0 || s.sheet.length === 0} onclick={showFallback}
                        >{fallbackRanks.length}</button
                    >
                </span>
                <label class="doc-collection" title={$t('documentImport.collectionTitle')}>
                    {$t('documentImport.collection')}
                    <input
                        type="text"
                        list="document-import-collections"
                        data-testid="document-import-collection"
                        value={s.collection}
                        placeholder={summary.title}
                        oninput={(e) => setChoice('collection', e.currentTarget.value)}
                    />
                    <datalist id="document-import-collections">
                        {#each $collectionsStore ?? [] as c (c.id)}<option value={c.name}></option>{/each}
                    </datalist>
                </label>
            </fieldset>
            <section class="doc-block">
                {#if s.sheet.length > 0}
                    <DocumentVerifySheet bind:this={sheet} {fieldLabel} {busy} />
                {/if}
                {#if refused.length > 0}
                    <button type="button" class="doc-refused" data-testid="document-import-refused" title={refused.join(', ')} onclick={showLeft}
                        >{$t('documentImport.left', { n: refused.length })}</button
                    >
                {/if}
            </section>
        {/if}
        {#if s.phase === 'done' && s.result}
            <p data-testid="document-import-done">
                <button type="button" class="doc-link" data-testid="document-import-open-collection" title={$t('documentImport.openCollection')} onclick={openImportedCollection}
                    >{$t('documentImport.imported', { collection: s.result.collection, added: s.result.added, repeated: s.result.repeated })}</button
                >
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
            <button type="button" data-testid="document-import-cancel" onclick={cancelDocumentImport}>{$t('common.cancel')}</button>
            <button type="button" class="primary" data-testid="document-import-run" disabled={!canImport} onclick={runDocumentImport}>{$t('documentImport.runCount', { n: importable })}</button>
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
    .doc-frame > p,
    .doc-frame > .doc-defaults p,
    .doc-frame > .doc-choices {
        margin: 0;
    }
    .doc-frame > .doc-block:last-child {
        flex: 1;
        min-height: 0;
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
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
    .doc-progress {
        margin: var(--space-2) 0;
        color: var(--color-text-muted);
    }
    .doc-title {
        margin: 0 0 var(--space-2);
        font-size: var(--font-size-dialog-title);
    }
    .doc-choices {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
        border: none;
        padding: 0;
        margin: var(--space-2) 0;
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
    .doc-choice {
        display: flex;
        align-items: baseline;
        gap: var(--space-1);
    }
    .doc-link:disabled {
        color: inherit;
        text-decoration: none;
        cursor: default;
    }
    .doc-error,
    .doc-refused {
        color: var(--color-danger, inherit);
    }
</style>
