<script>
    // The precision of a criterion: « exact » when read on the board, otherwise the share of judged
    // positions it names rightly, the doubtful ones counted right and told on hover.
    import { t } from '../../i18n/index.js';

    /** @type {{ precision: any, min?: number }} */
    let { precision, min = 0.85 } = $props();

    let pct = $derived(Math.round(100 * (precision?.Precision ?? 1)));
    let title = $derived(
        precision?.Exact
            ? $t('stats.catExact')
            : $t('stats.catPrecisionHint', {
                  p: pct,
                  d: Math.round((precision?.Doubtful ?? 0) * (precision?.Judged ?? 0)),
                  n: precision?.Judged ?? 0
              })
    );
</script>

{#if precision?.Exact}
    <span class="prec exact" data-testid="cat-prec" {title}>{$t('stats.catExact')}</span>
{:else}
    <span class="prec" class:low={(precision?.Precision ?? 1) < min} data-testid="cat-prec" {title}>{pct} %</span>
{/if}

<style>
    .prec {
        font-size: var(--font-size-small);
        font-weight: 600;
        border-radius: 8px;
        padding: 0 5px;
        line-height: 14px;
        white-space: nowrap;
        background: var(--color-surface-alt);
        color: var(--color-success);
        border: 1px solid var(--color-border);
    }
    .prec.exact {
        color: var(--color-text-muted);
    }
    .prec.low {
        color: var(--color-danger);
    }
</style>
