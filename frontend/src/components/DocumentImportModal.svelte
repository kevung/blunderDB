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
    import { documentImportStore, lowYield } from '../stores/documentImportStore.js';
    import {
        confirmDocument,
        setChoice,
        runDocumentImport,
        closeDocumentImport,
        cancelDocumentImport,
        isWrittenDocument,
        setSheetFilters,
        moveToTreat,
        startCalibration,
        cancelCalibration,
        cancelAdding
    } from '../services/documentImportService.js';
    import { TO_TREAT } from '../stores/documentImportStore.js';

    let { visible = false } = $props();
    /** @type {any} */
    let sheet = $state();

    const s = $derived($documentImportStore);
    const summary = $derived(s.summary);
    const defaults = $derived(summary?.defaults ?? null);
    // La liste des refus et l'offre du repli viennent de Go (document.Review) ; ici, l'affichage seul.
    const refused = $derived(s.review.refused ?? []);
    const unconfirmed = $derived(!!defaults && (!defaults.confirmed || (!!defaults.direction && !defaults.direction.confirmed)));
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
    size="wide"
    label={$t('documentImport.title')}
    onkeydown={(/** @type {KeyboardEvent} */ e) => (s.calibration || s.adding ? undefined : sheet?.handleKey(e))}
>
    <h2 class="doc-title">{$t('documentImport.title')}</h2>
    {#if s.phase === 'reading'}
        <p data-testid="document-import-reading">{$t('documentImport.reading')}</p>
        {#if s.progress && s.progress.pages > 0}
            <div class="progress-bar-container"><div class="progress-bar" style="width: {percent}%"></div></div>
            <p class="doc-progress" data-testid="document-import-progress">
                {$t(isWrittenDocument(s.path) ? 'documentImport.progressPictures' : 'documentImport.progress', { page: s.progress.page, pages: s.progress.pages, diagrams: s.progress.diagrams })}{eta
                    ? ` · ${$t('documentImport.eta', { eta })}`
                    : ''}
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
            {$t('documentImport.summary', { title: summary.title, entries: summary.entries, sure: summary.sure, toVerify: summary.toVerify, uncertain: summary.uncertain })}
            {#if offerCalibration}
                <button type="button" class="doc-calibrate" data-testid="document-import-calibrate" title={$t('documentImport.calibrate.offer')} onclick={() => startCalibration()}
                    >⌖ {$t('documentImport.calibrate.start')}</button
                >
            {/if}
        </p>
        {#if defaults}
            <section class="doc-block" data-testid="document-import-defaults">
                <h3>{$t('documentImport.defaults')}</h3>
                <p>{defaults.description} ({defaults.context})</p>
                {#if defaults.confirmed}
                    <p>{$t('documentImport.defaultsConfirmed')}</p>
                {:else}
                    <p>{$t('documentImport.defaultsAsk')}</p>
                {/if}
                {#if defaults.direction}
                    <p data-testid="document-import-direction">
                        {$t('documentImport.direction', { description: defaults.direction.description })}
                        {defaults.direction.confirmed ? $t('documentImport.directionConfirmed') : $t('documentImport.directionAsk')}
                    </p>
                {/if}
                {#if unconfirmed}
                    <button type="button" data-testid="document-import-confirm" disabled={busy} onclick={() => confirmDocument()}>{$t('documentImport.confirm')}</button>
                {/if}
            </section>
        {/if}
        <fieldset class="doc-choices">
            <label>
                <input type="checkbox" data-testid="document-import-complete" checked={s.acceptComplete} onchange={(e) => setChoice('acceptComplete', e.currentTarget.checked)} />
                {$t('documentImport.acceptComplete', { n: summary.complete })}
            </label>
            <label>
                <input
                    type="checkbox"
                    data-testid="document-import-fallback"
                    checked={s.fallback}
                    disabled={fallbackRanks.length === 0}
                    onchange={(e) => setChoice('fallback', e.currentTarget.checked)}
                />
                {$t('documentImport.fallback', { n: fallbackRanks.length })}
            </label>
            <label class="doc-collection">
                {$t('documentImport.collection')}
                <input type="text" value={s.collection} placeholder={summary.title} oninput={(e) => setChoice('collection', e.currentTarget.value)} />
            </label>
        </fieldset>
        <section class="doc-block">
            {#if s.sheet.length > 0}
                <DocumentVerifySheet bind:this={sheet} {fieldLabel} {busy} />
            {/if}
            {#if refused.length > 0}
                <button type="button" class="doc-refused" data-testid="document-import-refused" title={refused.join(', ')} onclick={showLeft}>{$t('documentImport.left', { n: refused.length })}</button
                >
            {/if}
        </section>
    {/if}
    {#if s.phase === 'done' && s.result}
        <p data-testid="document-import-done">
            {$t('documentImport.imported', { collection: s.result.collection, added: s.result.added, repeated: s.result.repeated })}
        </p>
        {#if s.result.left > 0 || s.result.rejected > 0}
            <p data-testid="document-import-left">{$t('documentImport.importedLeft', { left: s.result.left ?? 0, rejected: s.result.rejected ?? 0 })}</p>
        {/if}
        <p>
            {$t('documentImport.importedDetail', { entries: s.result.entries, positions: s.result.positions, fresh: s.result.newPositions, complete: s.result.complete, fallback: s.result.fallback })}
        </p>
    {/if}
    {#snippet footer()}
        {#if s.phase === 'done'}
            <button type="button" class="primary" data-testid="document-import-close" onclick={closeDocumentImport}>{$t('common.close')}</button>
        {:else}
            <button type="button" data-testid="document-import-cancel" onclick={cancelDocumentImport}>{$t('common.cancel')}</button>
            <button type="button" class="primary" data-testid="document-import-run" disabled={!canImport} onclick={runDocumentImport}>{$t('documentImport.runCount', { n: importable })}</button>
        {/if}
    {/snippet}
</Modal>

<style>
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
    .doc-block h3 {
        margin: var(--space-2) 0 var(--space-1);
        font-size: var(--font-size-base);
    }
    .doc-choices {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
        border: none;
        padding: 0;
        margin: var(--space-2) 0;
    }
    .doc-error,
    .doc-refused {
        color: var(--color-danger, inherit);
    }
</style>
