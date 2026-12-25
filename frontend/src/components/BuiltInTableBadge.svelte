<script>
    // The scores on screen are valued with Kazaross-XG2 while the library's table is another: the
    // badge says so, and leads to the setting of that table.
    import { t } from '../i18n';
    import { MODAL, configInitialTabStore, openModal } from '../stores/uiStore';

    function openTables() {
        configInitialTabStore.set('gammonnet');
        openModal(MODAL.CONFIG);
    }
</script>

<button type="button" class="built-in-table" data-testid="built-in-table" title={$t('eval.builtInMetHint')} onclick={openTables}>{$t('eval.builtInMet')}</button>

<style>
    .built-in-table {
        padding: 0 8px;
        border: 1px solid color-mix(in srgb, var(--color-warning) 40%, var(--color-surface));
        border-radius: 9px;
        background: color-mix(in srgb, var(--color-warning) 12%, var(--color-surface));
        color: var(--color-text);
        font-size: var(--font-size-small);
        white-space: nowrap;
        cursor: pointer;
    }
</style>
