<script>
    // L'étape Import : ce que l'import prendra, compte par compte, chaque compte ramenant à la
    // vérification filtrée sur ses entrées ; puis la collection et le grand total. Les refus et
    // l'offre du repli viennent de Go (document.Review), le total aussi.
    import { t } from '../i18n';
    import { collectionsStore } from '../stores/collectionStore.js';
    import { documentImportStore, sheetCategory, SHEET_GROUPS } from '../stores/documentImportStore.js';
    import { setChoice, setStep } from '../services/documentImportService.js';

    /** @type {{ contextPills: {label: string, assumed?: boolean}[], directionConfirmed: boolean, importable: number }} */
    let { contextPills, directionConfirmed, importable } = $props();

    const s = $derived($documentImportStore);
    const counts = $derived.by(() => {
        /** @type {Record<string, number>} */
        const c = {};
        for (const e of s.sheet) c[sheetCategory(e)] = (c[sheetCategory(e)] ?? 0) + 1;
        return c;
    });
    const verified = $derived((counts.verified ?? 0) + (counts.sampled ?? 0));
    const unseen = $derived((counts.sure ?? 0) + (counts.complete ?? 0));
    const fallbackRanks = $derived(s.review.fallbackRanks ?? []);
    // Ce qui reste à vérifier, sans les entrées que la case du repli prendrait : elles ont leur ligne.
    const left = $derived.by(() => {
        const fb = new Set(fallbackRanks);
        return (s.review.refused ?? []).filter((r) => !fb.has(r)).length;
    });
    const name = $derived(s.collection || s.summary?.title || '');
    const existing = $derived(($collectionsStore ?? []).some((c) => c.name === name));
</script>

<div class="step" data-testid="document-import-step">
    <section class="step-what">
        <h3>{$t('documentImport.step.title')}</h3>
        <div class="row">
            <input type="checkbox" checked disabled aria-label={$t('documentImport.step.verified')} />
            <div><strong>{$t('documentImport.step.verified')}</strong><span>{$t('documentImport.step.verifiedNote')}</span></div>
            <button type="button" class="count" data-testid="document-import-count-verified" onclick={() => setStep('verify', { filters: SHEET_GROUPS.verified })}>{verified}</button>
        </div>
        <label class="row">
            <input type="checkbox" data-testid="document-import-complete" checked={s.acceptComplete} onchange={(e) => setChoice('acceptComplete', e.currentTarget.checked)} />
            <div><strong>{$t('documentImport.step.unseen')}</strong><span>{$t('documentImport.step.unseenNote')}</span></div>
            <button type="button" class="count" data-testid="document-import-show-complete" onclick={() => setStep('verify', { filters: SHEET_GROUPS.unseen })}>{unseen}</button>
        </label>
        <label class="row">
            <input type="checkbox" data-testid="document-import-fallback" checked={s.fallback} disabled={fallbackRanks.length === 0} onchange={(e) => setChoice('fallback', e.currentTarget.checked)} />
            <div><strong>{$t('documentImport.step.fallback')}</strong><span>{$t('documentImport.step.fallbackNote')}</span></div>
            <button
                type="button"
                class="count"
                data-testid="document-import-show-fallback"
                disabled={fallbackRanks.length === 0}
                onclick={() => setStep('verify', { filters: [], selection: [...fallbackRanks] })}>{fallbackRanks.length}</button
            >
        </label>
        <div class="row warn">
            <span class="mark" aria-hidden="true">!</span>
            <div><strong>{$t('documentImport.step.left')}</strong><span>{$t('documentImport.step.leftNote')}</span></div>
            <button type="button" class="count" data-testid="document-import-refused" onclick={() => setStep('verify', { filters: SHEET_GROUPS['to-verify'] })}
                >{$t('documentImport.step.leftLink', { n: left })}</button
            >
        </div>
        <div class="row muted">
            <span class="mark" aria-hidden="true">×</span>
            <div><strong>{$t('documentImport.group.rejected')}</strong></div>
            <button type="button" class="count" data-testid="document-import-count-rejected" onclick={() => setStep('verify', { filters: SHEET_GROUPS.rejected })}>{counts.rejected ?? 0}</button>
        </div>
    </section>
    <section class="step-where">
        <h3>{$t('documentImport.step.where')}</h3>
        <label class="field" title={$t('documentImport.collectionTitle')}>
            <span>{$t('documentImport.collection')}</span>
            <input
                type="text"
                list="document-import-collections"
                data-testid="document-import-collection"
                value={s.collection}
                placeholder={s.summary?.title ?? ''}
                oninput={(e) => setChoice('collection', e.currentTarget.value)}
            />
            <datalist id="document-import-collections">
                {#each $collectionsStore ?? [] as c (c.id)}<option value={c.name}></option>{/each}
            </datalist>
            <small>{existing ? $t('documentImport.step.collectionKept') : $t('documentImport.step.collectionNew')}</small>
        </label>
        {#if contextPills.length > 0}
            <div class="field">
                <span>{$t('documentImport.step.defaults')}</span>
                <span>
                    {#each contextPills as p, i (p.label)}{i > 0 ? ' · ' : ''}{p.assumed ? `${p.label} · ` : p.label}{#if p.assumed}<strong
                                >{directionConfirmed ? $t('documentImport.ctx.confirmed') : $t('documentImport.ctx.assumed')}</strong
                            >{/if}{/each}
                </span>
            </div>
        {/if}
        <div class="total" data-testid="document-import-total">
            <strong>{importable}</strong>
            <span>{$t('documentImport.step.total', { name })}</span>
            <small
                >{$t('documentImport.step.breakdown', { verified, unseen: s.acceptComplete ? unseen : (counts.sure ?? 0) })}{s.fallback && fallbackRanks.length > 0
                    ? ` ${$t('documentImport.step.breakdownFallback', { n: fallbackRanks.length })}`
                    : ''}</small
            >
        </div>
    </section>
</div>

<style>
    .step {
        flex: 1;
        min-height: 0;
        overflow-y: auto;
        display: grid;
        grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
        gap: var(--space-4, 24px);
        align-content: start;
    }
    h3 {
        margin: 0 0 var(--space-2);
        font-size: var(--font-size-base);
    }
    .row {
        display: grid;
        grid-template-columns: 1.5em 1fr auto;
        align-items: center;
        gap: var(--space-2);
        padding: var(--space-2);
        border: 1px solid var(--color-border);
        border-radius: 6px;
        margin-bottom: var(--space-1);
    }
    .row div {
        display: flex;
        flex-direction: column;
    }
    .row span,
    .field small,
    .total small {
        color: var(--color-text-muted);
        font-size: var(--font-size-small);
    }
    .row.warn .mark {
        color: var(--color-danger);
        font-weight: 600;
        text-align: center;
    }
    .row.muted {
        opacity: 0.75;
    }
    .mark {
        text-align: center;
    }
    .count {
        background: none;
        border: none;
        padding: 0;
        color: var(--color-primary);
        text-decoration: underline;
        cursor: pointer;
        font-weight: 600;
    }
    .count:disabled {
        color: inherit;
        text-decoration: none;
        cursor: default;
    }
    .field {
        display: flex;
        flex-direction: column;
        gap: 2px;
        margin-bottom: var(--space-3, 12px);
    }
    .field input {
        font: inherit;
    }
    .total {
        display: flex;
        flex-direction: column;
        padding: var(--space-2);
        border-radius: 6px;
        background: var(--color-surface-alt);
    }
    .total strong {
        font-size: var(--font-size-title);
    }
</style>
