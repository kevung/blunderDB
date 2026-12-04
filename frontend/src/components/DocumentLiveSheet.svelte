<script>
    // La vérification pendant la lecture : les entrées des pages déjà lues, chacune avec son
    // diagramme et le plateau redessiné ; un verdict posé ici suit chaque nouvelle livraison,
    // puis le Relevé final (documentLiveService.js). Une entrée provisoire peut encore changer
    // aux étapes de fin de lecture : elle est marquée.
    import { t } from '../i18n';
    import { documentImportStore, sheetCategory } from '../stores/documentImportStore.js';
    import { setLiveVerdicts, confirmLiveContext } from '../services/documentLiveService.js';
    import { isBareLetter } from '../utils/keys.js';
    import DocumentSheetCell from './DocumentSheetCell.svelte';

    /** @type {{ orientation?: 'left'|'right' }} */
    let { orientation = 'right' } = $props();

    const live = $derived($documentImportStore.live);
    const entries = $derived(live?.sheet ?? []);
    let rank = $state(0);
    const index = $derived(
        Math.max(
            0,
            entries.findIndex((e) => e.rank === rank)
        )
    );
    const entry = $derived(entries[index] ?? null);
    const judged = $derived(entries.filter((e) => e.verified || e.rejected).length);

    /** @param {string} c */
    const stateLabel = (c) => $t(`documentImport.sheet.filter.${c}`);

    /** @param {number} delta */
    function move(delta) {
        if (entries.length === 0) return;
        rank = entries[Math.min(entries.length - 1, Math.max(0, index + delta))].rank;
    }

    /** @param {''|'verified'|'rejected'} verdict */
    async function judge(verdict) {
        if (!entry) return;
        const from = entry.rank;
        const same = (verdict === 'verified' && entry.verified) || (verdict === 'rejected' && entry.rejected);
        await setLiveVerdicts([{ rank: from, verdict: same ? '' : verdict }]);
        if (!same && verdict && entry?.rank === from) move(1);
    }

    /**
     * Les touches de la planche, réduites à ce que la lecture permet : valider, rejeter,
     * retirer, avancer, reculer.
     * @param {KeyboardEvent} event
     */
    export function handleKey(event) {
        if (event.target instanceof HTMLInputElement || event.target instanceof HTMLSelectElement || event.target instanceof HTMLTextAreaElement) return;
        let done = true;
        if (isBareLetter(event, 'v') || event.key === ' ') judge('verified');
        else if (isBareLetter(event, 'r')) judge('rejected');
        else if (isBareLetter(event, 'u')) judge('');
        else if (isBareLetter(event, 'j') || event.key === 'ArrowRight' || event.key === 'ArrowDown') move(1);
        else if (isBareLetter(event, 'k') || event.key === 'ArrowLeft' || event.key === 'ArrowUp') move(-1);
        else done = false;
        if (done) {
            event.preventDefault();
            event.stopPropagation();
        }
    }
</script>

{#if live && entries.length > 0}
    <section class="live" data-testid="document-live" aria-label={$t('documentImport.live.title')}>
        <div class="live-bar">
            <strong>{$t('documentImport.live.title')}</strong>
            <span class="muted" data-testid="document-live-count">{$t('documentImport.live.count', { n: entries.length, pages: live.pages, judged })}</span>
            {#if live.defaults && !live.defaults.confirmed}
                <span class="grow"></span>
                <span class="muted">{live.defaults.description ?? ''}</span>
                <button type="button" data-testid="document-live-confirm" onclick={() => confirmLiveContext()}>{$t('documentImport.itsRight')}</button>
            {/if}
        </div>
        <div class="live-main">
            <ol class="live-list" data-testid="document-live-list">
                {#each entries as e (e.rank)}
                    <li>
                        <button type="button" class="live-item {sheetCategory(e)}" class:current={entry?.rank === e.rank} data-testid="document-live-item-{e.rank}" onclick={() => (rank = e.rank)}>
                            <span class="mark" aria-hidden="true">{e.verified ? '✓' : e.rejected ? '✗' : '·'}</span>{e.reference}
                            {#if e.provisional}<span class="provisional" data-testid="document-live-provisional-{e.rank}" title={$t('documentImport.live.provisionalTitle')}
                                    >{$t('documentImport.live.provisional')}</span
                                >{/if}
                        </button>
                    </li>
                {/each}
            </ol>
            {#if entry}
                <div class="live-entry">
                    {#key entry.rank}
                        <DocumentSheetCell {entry} board {orientation} current stateLabel={stateLabel(sheetCategory(entry))} onclick={() => judge('verified')} />
                    {/key}
                    <div class="live-bar">
                        <button type="button" class="primary" data-testid="document-live-verify" onclick={() => judge('verified')}
                            >{entry.verified ? $t('documentImport.sheet.unverify') : $t('documentImport.sheet.verify')} <kbd>V</kbd></button
                        >
                        <button type="button" data-testid="document-live-reject" onclick={() => judge('rejected')}
                            >{entry.rejected ? $t('documentImport.sheet.unreject') : $t('documentImport.sheet.reject')} <kbd>R</kbd></button
                        >
                        {#if entry.provisional}<span class="provisional">{$t('documentImport.live.provisionalTitle')}</span>{/if}
                    </div>
                </div>
            {/if}
        </div>
    </section>
{/if}

<style>
    .live {
        flex: 1;
        min-height: 0;
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
    }
    .live-bar {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: var(--space-2);
    }
    .live-main {
        flex: 1;
        min-height: 0;
        display: flex;
        gap: var(--space-2);
    }
    .live-list {
        width: 150px;
        flex: none;
        overflow-y: auto;
        list-style: none;
        margin: 0;
        padding: 0;
        font-size: var(--font-size-small);
    }
    .live-item {
        width: 100%;
        display: flex;
        align-items: center;
        gap: var(--space-1);
        text-align: left;
        background: none;
        border: none;
        padding: 2px var(--space-1);
    }
    .live-item.current {
        background: var(--color-surface-alt);
        font-weight: 600;
    }
    .mark {
        width: 1em;
        flex: none;
    }
    .live-entry {
        flex: 1;
        min-width: 0;
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
    }
    .provisional {
        font-size: var(--font-size-small);
        color: var(--color-warning);
        font-style: italic;
    }
    .muted {
        color: var(--color-text-muted);
    }
    .grow {
        flex: 1;
    }
</style>
