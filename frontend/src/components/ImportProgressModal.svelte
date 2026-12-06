<!--
  The merge of a file into the active base (ADR-0125): preview, the families it carries — those of
  the transfer command, the merge's defaults — then the account. A count of positions the base
  holds opens them; a count of rows opens the panel that lists them (onOpen).
-->
<script>
    import Modal from './Modal.svelte';
    import FamilyDrawer from './FamilyDrawer.svelte';
    import CountLink from './panels/CountLink.svelte';
    import { transferFamilies, mergeFamilies } from '../services/transferFamilies.js';
    import { logger } from '../utils/logger.js';
    import { t } from '../i18n';
    import { emptyImportAnalysis, emptyImportResult } from '../stores/importModalStore.js';

    /**
     * @type {{
     *   visible?: boolean,
     *   mode?: string,
     *   analysis?: import('../stores/importModalStore.js').ImportAnalysis,
     *   result?: import('../stores/importModalStore.js').ImportResult,
     *   without?: string[] | null,
     *   onCancel?: () => void,
     *   onCommit?: () => void,
     *   onClose?: () => void,
     *   onOpenPositions?: (ids: number[]) => void,
     *   onOpen?: (panel: string) => void
     * }}
     */
    let {
        visible = false,
        mode = 'analyzing',
        analysis = emptyImportAnalysis(),
        result = emptyImportResult(),
        // The families left in the file, null until the merge's defaults are read.
        without = $bindable(null),
        onCancel,
        onCommit,
        onClose,
        // Opens positions of the active base by id, or the panel listing a family's rows.
        onOpenPositions = undefined,
        onOpen = undefined
    } = $props();

    /** @type {import('../services/transferFamilies.js').Family[]} */
    let families = $state([]);
    $effect(() => {
        if (!visible) return;
        const translate = $t;
        transferFamilies(translate)
            .then((list) => {
                families = mergeFamilies(list);
                if (without === null) without = families.filter((f) => !f.default).map((f) => f.key);
            })
            .catch((error) => logger.error('listing the merge families failed:', error));
    });

    /** The account's rows, each with the panel that lists them. */
    const ROWS = /** @type {const} */ ([
        ['tournaments', 'import.rowTournaments', 'tournaments'],
        ['collections', 'import.rowCollections', 'collections'],
        ['lessons', 'import.rowLessons', 'collections'],
        ['decks', 'import.rowDecks', 'anki'],
        ['filters', 'import.rowFilters', 'search']
    ]);

    // Escape only closes once a terminal state with a visible "Fermer" button is
    // reached: mode 'completed', or the 'preview' branch that has nothing to
    // import (its own "Fermer" button, no commit/cancel choice to make). While
    // analyzing/committing, Escape must not silently abandon the import.
    let nothingToImport = $derived(analysis.toAdd === 0 && analysis.toMerge === 0 && !analysis.matches);
    const notes = $derived(
        /** @type {[string, string[]][]} */ ([
            ['import.livingFrozen', result.livingCollectionsFrozen],
            ['import.livingOnManual', result.livingCollectionsOnManual],
            ['import.unreadable', result.unreadable]
        ]).filter(([, names]) => names && names.length > 0)
    );
    let closable = $derived(mode === 'completed' || (mode === 'preview' && nothingToImport));
</script>

{#snippet count(/** @type {number} */ n, /** @type {number[] | undefined} */ ids, /** @type {string} */ testid)}
    {#if onOpenPositions && n > 0 && ids && ids.length > 0}
        <CountLink {testid} label={n} onclick={() => onOpenPositions(ids)} />
    {:else}
        <span data-testid={testid}>{n}</span>
    {/if}
{/snippet}

<Modal open={visible} onclose={onClose} size="large" layer="top" closeButton={false} closeOnEscape={closable} label={$t('import.progressTitle')}>
    {#if mode === 'analyzing'}
        <h2 class="modal-title">{$t('import.analyzing')} <span class="spinner"></span></h2>
        <p class="status-text">{$t('import.analyzingWait')}</p>
    {:else if mode === 'preview'}
        <h2 class="modal-title">{$t('import.previewTitle')}</h2>

        <div class="summary">
            <p><strong>{$t('import.databaseToImport')}</strong> {$t('import.positionCount', { count: analysis.total })}</p>
            <p>{$t('import.willMakeChanges')}</p>
        </div>

        <div class="stats">
            <div class="stat-item">
                <div class="stat-label">{$t('import.willAdd')}</div>
                <div class="stat-value">{analysis.toAdd}</div>
            </div>
            <div class="stat-item">
                <div class="stat-label">{$t('import.willMerge')}</div>
                <div class="stat-value">{@render count(analysis.toMerge, analysis.mergeIDs, 'import-merge-count')}</div>
            </div>
            <div class="stat-item">
                <div class="stat-label">{$t('import.willSkip')}</div>
                <div class="stat-value">{@render count(analysis.toSkip, analysis.skipIDs, 'import-skip-count')}</div>
            </div>
        </div>

        {#if families.length > 0 && without !== null}
            <div class="families"><FamilyDrawer {families} bind:without testid="merge-families" /></div>
        {/if}

        {#if analysis.matches > 0 || analysis.matchesKnown > 0}
            <div class="stats">
                <div class="stat-item" data-testid="import-matches">
                    <div class="stat-label">{$t('import.matchesToAdd')}</div>
                    <div class="stat-value">{analysis.matches}</div>
                </div>
                <div class="stat-item" data-testid="import-matches-known">
                    <div class="stat-label">{$t('import.matchesToSkip')}</div>
                    <div class="stat-value">{analysis.matchesKnown}</div>
                </div>
            </div>
        {/if}

        {#if analysis.toMerge > 0}
            <div class="summary warning">
                <p><strong>{$t('import.note')}</strong> {$t('import.mergeNote', { count: analysis.toMerge })}</p>
            </div>
        {/if}

        {#if nothingToImport}
            <div class="summary warning">
                <p><strong>{$t('import.nothingToImport')}</strong> {$t('import.nothingToImportDetail')}</p>
            </div>
        {/if}
    {:else if mode === 'committing'}
        <h2 class="modal-title">{$t('import.committing')} <span class="spinner"></span></h2>
        <p class="status-text">{$t('import.committingWait')}</p>
        <p class="status-text">{$t('import.committingAtomic')}</p>
    {:else if mode === 'completed'}
        <h2 class="modal-title">{$t('import.completedTitle')}</h2>

        <div class="summary">
            <p><strong>{$t('import.successful')}</strong> {$t('import.databaseUpdated')}</p>
        </div>

        <div class="stats">
            <div class="stat-item">
                <div class="stat-label">{$t('import.added')}</div>
                <div class="stat-value">{@render count(result.added, result.createdPositionIDs, 'result-added-count')}</div>
            </div>
            <div class="stat-item">
                <div class="stat-label">{$t('import.merged')}</div>
                <div class="stat-value">{result.merged}</div>
            </div>
            <div class="stat-item">
                <div class="stat-label">{$t('import.skipped')}</div>
                <div class="stat-value">{result.skipped}</div>
            </div>
        </div>

        {#if result.matches > 0 || result.matchesKnown > 0}
            <div class="stats">
                <div class="stat-item" data-testid="result-matches">
                    <div class="stat-label">{$t('import.matchesAdded')}</div>
                    <div class="stat-value">
                        {#if onOpen && result.matches > 0}<CountLink testid="result-matches-count" label={result.matches} onclick={() => onOpen('matches')} />{:else}{result.matches}{/if}
                    </div>
                </div>
                <div class="stat-item" data-testid="result-matches-known">
                    <div class="stat-label">{$t('import.matchesKnown')}</div>
                    <div class="stat-value">{result.matchesKnown}</div>
                </div>
            </div>
        {/if}

        {#if ROWS.some(([key]) => (result[key] ?? 0) > 0)}
            <div class="stats">
                {#each ROWS.filter(([key]) => (result[key] ?? 0) > 0) as [key, label, tab] (key)}
                    <div class="stat-item" data-testid="result-{key}">
                        <div class="stat-label">{$t(label)}</div>
                        <div class="stat-value">
                            {#if onOpen}<CountLink testid="result-{key}-count" label={result[key]} onclick={() => onOpen(tab)} />{:else}{result[key]}{/if}
                        </div>
                    </div>
                {/each}
            </div>
        {/if}

        {#if result.directions > 0 || result.rencontres > 0}
            <div class="stats">
                <div class="stat-item" data-testid="result-directions">
                    <div class="stat-label">{$t('import.directionsRead')}</div>
                    <div class="stat-value">{result.directions}</div>
                </div>
                <div class="stat-item" data-testid="result-rencontres">
                    <div class="stat-label">{$t('import.rencontresCreated')}</div>
                    <div class="stat-value">{result.rencontres}</div>
                </div>
            </div>
        {/if}

        {#if result.analysesSkipped > 0}
            <div class="summary warning" data-testid="import.analysesSkipped">
                <p>{$t('import.analysesSkipped', { count: result.analysesSkipped })}</p>
            </div>
        {/if}

        {#if result.filtersLeftInFile > 0}
            <div class="summary warning" data-testid="import.filtersLeftInFile">
                <p>{$t('import.filtersLeftInFile', { count: result.filtersLeftInFile })}</p>
            </div>
        {/if}

        {#each notes as [key, names] (key)}
            <div class="summary warning" data-testid={key}>
                <p>{$t(key, { names: names.join(', ') })}</p>
            </div>
        {/each}
    {/if}
    {#snippet footer()}
        {#if mode === 'analyzing'}
            <button onclick={onCancel}>{$t('common.cancel')}</button>
        {:else if mode === 'preview' && nothingToImport}
            <button onclick={onClose}>{$t('common.close')}</button>
        {:else if mode === 'preview'}
            <button onclick={onCancel}>{$t('common.cancel')}</button>
            <button class="primary" onclick={onCommit}>{$t('import.commitImport')}</button>
        {:else if mode === 'committing'}
            <button onclick={onCancel}>{$t('import.abortImport')}</button>
        {:else if mode === 'completed'}
            <button onclick={onClose}>{$t('common.close')}</button>
        {/if}
    {/snippet}
</Modal>

<style>
    .stats {
        display: grid;
        grid-template-columns: repeat(3, 1fr);
        gap: 15px;
        margin-top: 10px;
    }

    .stat-item {
        text-align: center;
        padding: 15px;
        background-color: var(--color-surface-alt);
        border-radius: 4px;
        border: 1px solid var(--color-border);
    }

    .stat-label {
        font-size: var(--font-size-base);
        color: var(--color-text-muted);
        text-transform: uppercase;
        margin-bottom: 5px;
    }

    .stat-value {
        font-size: var(--font-size-stat-figure);
        font-weight: bold;
        color: var(--color-text);
    }
    .families {
        margin: 8px 0;
    }
</style>
