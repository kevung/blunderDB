<script>
    // Les champs de contexte d'une entrée lue (dés, trait, videau, score), dans l'écriture d'un
    // patch (document.ContextPatch). Sur une entrée, ils montrent sa lecture et la changent ;
    // sur une sélection ou une plage, chacun part « inchangé ». Un champ douteux est entouré.
    import { t } from '../i18n';
    import { parseContext, awayOf, scoreField } from '../utils/xgidContext.js';

    /** @typedef {{dice?: string, cube?: string, turn?: string, score?: string}} Patch */
    /** @type {{ patch: Patch, onchange: (p: Patch) => void, unchanged?: boolean, doubts?: string[], only?: string, reasons?: Record<string, string>, disabled?: boolean, testid?: string }}
     */
    let { patch, onchange, unchanged = false, doubts = [], only = '', reasons = {}, disabled = false, testid = 'document-fields' } = $props();

    const FACES = [1, 2, 3, 4, 5, 6];
    const CUBES = [1, 2, 3, 4, 5, 6];

    // Un dé choisi seul attend l'autre : le patch ne part qu'avec deux dés, ou aucun.
    let d1 = $state('');
    let d2 = $state('');
    $effect(() => {
        const d = patch.dice ?? '';
        d1 = d === '00' ? (unchanged ? '0' : '') : d ? d[0] : '';
        d2 = d && d !== '00' ? d[1] : '';
    });
    /** @param {string} a @param {string} b */
    function setDice(a, b) {
        d1 = a;
        d2 = b;
        if (a === '0') onchange({ ...patch, dice: '00' });
        else if (a && b) onchange({ ...patch, dice: a + b });
        else if (!a && !b) onchange({ ...patch, dice: unchanged ? undefined : '00' });
    }

    const score = $derived.by(() => {
        if (!patch.score) return null;
        const c = parseContext(`0:0:1:00:${patch.score}:10`);
        return c ? awayOf(c) : null;
    });
    const scoreKind = $derived(patch.score === undefined || patch.score === '' ? '' : score ? 'match' : 'money');
    /** @param {string} kind */
    function setScoreKind(kind) {
        onchange({ ...patch, score: kind === '' ? undefined : kind === 'money' ? scoreField(null) : scoreField(score ?? { bottom: 5, top: 5 }) });
    }
    /** @param {'bottom'|'top'} side @param {string} v */
    function setAway(side, v) {
        const n = Number.parseInt(v, 10);
        if (!Number.isInteger(n) || n < 1 || n > 99) return;
        const away = { ...(score ?? { bottom: 5, top: 5 }), [side]: n };
        onchange({ ...patch, score: scoreField(away) });
    }
    /** @param {'cube'|'turn'} field @param {string} v */
    function set(field, v) {
        onchange({ ...patch, [field]: v === '' ? undefined : v });
    }
    const doubt = (/** @type {string} */ f) => doubts.includes(f);
    const shows = (/** @type {string} */ f) => !only || only === f;
</script>

<span class="fields" data-testid={testid}>
    {#if shows('dice')}
        <label class:doubt={doubt('dice')} title={reasons['dice'] || undefined} data-testid="{testid}-label-dice">
            {$t('documentImport.field.dice')}
            <select aria-label={$t('documentImport.sheet.firstDie')} data-testid="{testid}-die1" {disabled} value={d1} onchange={(e) => setDice(e.currentTarget.value, d2)}>
                {#if unchanged}
                    <option value="">{$t('documentImport.sheet.unchanged')}</option>
                    <option value="0">{$t('documentImport.ctx.noDice')}</option>
                {:else}
                    <option value="">–</option>
                {/if}
                {#each FACES as f (f)}<option value={String(f)}>{f}</option>{/each}
            </select>
            <select aria-label={$t('documentImport.sheet.secondDie')} data-testid="{testid}-die2" {disabled} value={d2} onchange={(e) => setDice(d1, e.currentTarget.value)}>
                <option value="">–</option>
                {#each FACES as f (f)}<option value={String(f)}>{f}</option>{/each}
            </select>
        </label>
    {/if}
    {#if shows('turn')}
        <label class:doubt={doubt('turn')} title={reasons['turn'] || undefined} data-testid="{testid}-label-turn">
            {$t('documentImport.field.turn')}
            <select data-testid="{testid}-turn" {disabled} value={patch.turn ?? ''} onchange={(e) => set('turn', e.currentTarget.value)}>
                {#if unchanged}<option value="">{$t('documentImport.sheet.unchanged')}</option>{/if}
                <option value="1">{$t('documentImport.sheet.turnBottom')}</option>
                <option value="-1">{$t('documentImport.sheet.turnTop')}</option>
            </select>
        </label>
    {/if}
    {#if shows('cube')}
        <label class:doubt={doubt('cube')} title={reasons['cube'] || undefined} data-testid="{testid}-label-cube">
            {$t('documentImport.field.cube')}
            <select data-testid="{testid}-cube" {disabled} value={patch.cube ?? ''} onchange={(e) => set('cube', e.currentTarget.value)}>
                {#if unchanged}<option value="">{$t('documentImport.sheet.unchanged')}</option>{/if}
                <option value="0:0">{$t('documentImport.sheet.owner.centre')} · 1</option>
                {#each CUBES as v (v)}
                    <option value="{v}:1">{2 ** v} · {$t('documentImport.sheet.owner.bottom')}</option>
                    <option value="{v}:-1">{2 ** v} · {$t('documentImport.sheet.owner.top')}</option>
                {/each}
            </select>
        </label>
    {/if}
    {#if shows('score')}
        <label class:doubt={doubt('score')} title={reasons['score'] || undefined} data-testid="{testid}-label-score">
            {$t('documentImport.field.score')}
            <select data-testid="{testid}-score" {disabled} value={scoreKind} onchange={(e) => setScoreKind(e.currentTarget.value)}>
                {#if unchanged}<option value="">{$t('documentImport.sheet.unchanged')}</option>{/if}
                <option value="money">{$t('documentImport.ctx.money')}</option>
                <option value="match">{$t('documentImport.ctx.score', { bottom: 'n', top: 'm' })}</option>
            </select>
            {#if score}
                <input
                    type="number"
                    min="1"
                    max="99"
                    class="away"
                    aria-label={$t('documentImport.sheet.awayBottom')}
                    data-testid="{testid}-away-bottom"
                    {disabled}
                    value={score.bottom}
                    onchange={(e) => setAway('bottom', e.currentTarget.value)}
                />/<input
                    type="number"
                    min="1"
                    max="99"
                    class="away"
                    aria-label={$t('documentImport.sheet.awayTop')}
                    data-testid="{testid}-away-top"
                    {disabled}
                    value={score.top}
                    onchange={(e) => setAway('top', e.currentTarget.value)}
                />
            {/if}
        </label>
    {/if}
</span>

<style>
    .fields {
        display: contents;
    }
    label {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        white-space: nowrap;
    }
    select,
    input {
        font: inherit;
    }
    .away {
        width: 3.2em;
    }
    .doubt select,
    .doubt input {
        outline: 2px dashed var(--color-warning, var(--color-danger));
        outline-offset: 1px;
    }
</style>
