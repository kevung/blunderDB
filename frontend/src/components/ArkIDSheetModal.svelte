<!--
  The ArkID sheet: the notation read on the position on the board (its fields, then its developed
  form), the bestiary from A to Z, and the three reading rules. Both spellings come from the
  domain's encoder; only the cut into fields, a lexical one, is made here (arkBestiary.splitArkID).
-->
<script>
    import Modal from './Modal.svelte';
    import { t, language } from '../i18n';
    import { positionStore } from '../stores/positionStore';
    import { ArkID } from '../../wailsjs/go/gui/App.js';
    import { SQUARES, CUBE_LETTER, bestiaryLanguage, splitArkID } from '../utils/arkBestiary.js';

    let { visible = false, onClose } = $props();

    let compact = $state('');
    let expanded = $state('');

    // Recomputed on open and on every position change while open.
    $effect(() => {
        if (!visible) return;
        const pos = /** @type {any} */ ($positionStore);
        let stale = false;
        Promise.all([ArkID(pos, false), ArkID(pos, true)])
            .then(([c, e]) => {
                if (!stale) [compact, expanded] = [c, e];
            })
            .catch(() => {
                if (!stale) [compact, expanded] = ['', ''];
            });
        return () => {
            stale = true;
        };
    });

    let fields = $derived(splitArkID(compact));
    // One explanation per field kind, in the order of the string; a developed form repeats none.
    let explained = $derived(fields.filter((f, i) => fields.findIndex((g) => g.field === f.field) === i));

    // A to Z, the cube's X in its alphabetical place.
    let bestiary = $derived.by(() => {
        const lang = bestiaryLanguage($language);
        const rows = SQUARES.map((s) => ({ letter: s.letter, square: s.letter === 'Z' ? $t('arkid.bar') : String(SQUARES.indexOf(s) + 1), name: s[lang][0] }));
        rows.splice(23, 0, { letter: CUBE_LETTER, square: $t('arkid.cube'), name: '' });
        return rows;
    });
</script>

<Modal open={visible} onclose={onClose} size="medium" closeOnOverlay>
    {#snippet title()}{$t('arkid.sheetTitle')}{/snippet}
    <div class="sheet" data-testid="arkid-sheet">
        {#if compact}
            <p class="arkid" data-testid="arkid-sheet-compact">
                {#each fields as f, i (i)}<span class="f-{f.field}">{f.text}</span>{/each}
            </p>
            <dl class="fields">
                {#each explained as f (f.field)}
                    <dt class="f-{f.field}">{$t(`arkid.fieldName.${f.field}`)}</dt>
                    <dd>{$t(`arkid.field.${f.field}`)}</dd>
                {/each}
            </dl>
            <p class="label">{$t('arkid.expanded')}</p>
            <p class="arkid" data-testid="arkid-sheet-expanded">
                {#each splitArkID(expanded) as f, i (i)}<span class="f-{f.field}">{f.text}</span>{/each}
            </p>
        {:else}
            <p class="label">{$t('arkid.unavailable')}</p>
        {/if}

        <p class="label">{$t('arkid.bestiary')}</p>
        <div class="bestiary">
            {#each bestiary as row (row.letter)}
                <span class="letter">{row.letter}</span><span class="square">{row.square}</span><span class="name">{row.name}</span>
            {/each}
        </div>

        <p class="label">{$t('arkid.rules')}</p>
        <ul class="rules">
            <li>{$t('arkid.rule1')}</li>
            <li>{$t('arkid.rule2')}</li>
            <li>{$t('arkid.rule3')}</li>
        </ul>
    </div>
</Modal>

<style>
    .sheet {
        display: flex;
        flex-direction: column;
        gap: 6px;
        font-size: var(--font-size-base);
    }
    .arkid {
        margin: 0;
        font-family: var(--font-family-mono);
        font-weight: 600;
        overflow-wrap: anywhere;
        user-select: text;
    }
    .label {
        margin: 6px 0 0;
        font-weight: 600;
    }
    .fields {
        display: grid;
        grid-template-columns: max-content 1fr;
        gap: 2px 10px;
        margin: 0;
    }
    .fields dt {
        font-weight: 600;
    }
    .fields dd {
        margin: 0;
        color: var(--color-text-muted);
    }
    .f-score {
        color: var(--color-primary);
    }
    .f-dice {
        color: var(--color-series-2);
    }
    .f-cube {
        color: var(--color-series-3);
    }
    .f-gates {
        color: var(--color-success);
    }
    .f-rest {
        color: var(--color-warning);
    }
    .bestiary {
        display: grid;
        grid-template-columns: repeat(3, max-content max-content 1fr);
        gap: 1px 8px;
        font-size: var(--font-size-small);
    }
    .letter {
        font-family: var(--font-family-mono);
        font-weight: 600;
    }
    .square {
        color: var(--color-text-muted);
        text-align: right;
    }
    .rules {
        margin: 0;
        padding-left: 18px;
    }
</style>
