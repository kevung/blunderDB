<!--
  The drawer of families a copy carries: one box per family, closed by default. The families, what
  each carries by default and which family carries another are the caller's (the transfer
  command's for a copy between bases, transferFamilies.js), so another copy can offer more of them.
  `without` holds the keys left behind; `inert` the keys the copy gives nothing to carry. A family
  another one carries stays checked and inert, marked with that family. The toggle says how many
  families go, ↺ brings the defaults back once they have moved. Échap closes it.
-->
<script>
    import { closeOnEscape } from '../services/escapeService.js';
    import { familyStates } from '../services/transferFamilies.js';
    import { t } from '../i18n';

    /** @type {{ families: import('../services/transferFamilies.js').Family[], without?: string[], inert?: string[], testid?: string }} */
    let { families, without = $bindable([]), inert = [], testid = 'family-drawer' } = $props();

    let open = $state(false);
    $effect(() => {
        if (open) return closeOnEscape(() => (open = false));
    });

    let states = $derived(familyStates(families, without, inert));
    let live = $derived(families.filter((f) => !states.get(f.key)?.inert));
    let going = $derived(live.filter((f) => states.get(f.key)?.goes).length);
    let offByDefault = $derived(families.filter((f) => !f.default).map((f) => f.key));
    let moved = $derived(families.some((f) => without.includes(f.key) === f.default));

    /** @param {string} key */
    const labelOf = (key) => families.find((f) => f.key === key)?.label ?? key;

    /** @param {string} key @param {boolean} on */
    function set(key, on) {
        without = on ? without.filter((k) => k !== key) : [...without.filter((k) => k !== key), key];
    }
</script>

<span class="drawer" data-testid={testid}>
    <button type="button" class="toggle" data-testid="{testid}-toggle" aria-expanded={open} onclick={() => (open = !open)}>
        {$t('elsewhere.bar.families')} <span class:moved>{going}/{live.length}</span>
        {open ? '▾' : '▸'}
    </button>
    {#if moved}
        <button
            type="button"
            class="reset"
            data-testid="{testid}-reset"
            title={$t('elsewhere.bar.familiesDefault')}
            aria-label={$t('elsewhere.bar.familiesDefault')}
            onclick={() => (without = offByDefault)}
        >
            ↺
        </button>
    {/if}
    {#if open}
        <span class="boxes" role="group" aria-label={$t('elsewhere.bar.families')}>
            {#each families as f (f.key)}
                {@const s = states.get(f.key)}
                <label class:inert={s?.inert || !!s?.by}>
                    <input
                        type="checkbox"
                        data-testid="{testid}-{f.key}"
                        checked={s?.by ? true : !without.includes(f.key)}
                        disabled={s?.inert || !!s?.by}
                        onchange={(e) => set(f.key, e.currentTarget.checked)}
                    />{f.label}{#if s?.by}<span class="by" data-testid="{testid}-{f.key}-by">← {labelOf(s.by)}</span>{/if}
                </label>
            {/each}
        </span>
    {/if}
</span>

<style>
    .drawer {
        display: inline-flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 4px 8px;
    }
    .toggle,
    .reset {
        background: none;
        border: none;
        padding: 0 2px;
        cursor: pointer;
        color: var(--color-primary);
    }
    .moved {
        font-weight: 600;
    }
    .boxes {
        display: inline-flex;
        flex-wrap: wrap;
        gap: 2px 10px;
    }
    label {
        display: inline-flex;
        align-items: center;
        gap: 2px;
        white-space: nowrap;
    }
    label.inert {
        color: var(--color-text-muted);
    }
    .by {
        margin-left: 2px;
        font-size: var(--font-size-small);
    }
</style>
