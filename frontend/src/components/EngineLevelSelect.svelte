<script>
    import { t } from '../i18n';
    import { levelText } from '../utils/depthLabel.js';

    /**
     * One select for an engine and its level: every level of every engine, grouped by engine, then,
     * with rollouts, the rollouts by preset (rollout.Preset).
     * @type {{ engines: import('../services/analysisEngines.js').AnalysisEngine[], engine: string, level: string,
     *          named?: boolean, batch?: boolean, rollouts?: boolean, rollout?: string,
     *          onchange: (choice: { engine: string, level: string, rollout?: string }) => void, [attr: string]: any }}
     */
    let { engines, engine, level, named = false, batch = false, rollouts = false, rollout = '', onchange, ...rest } = $props();

    // The level a batch takes by default comes first: the strongest.
    /** @param {import('../services/analysisEngines.js').AnalysisEngine} e */
    const levelsOf = (e) => (batch ? [...e.levels].reverse() : e.levels);

    /** @param {string} e @param {string} l */
    const valueOf = (e, l) => `${e}|${l}`;

    /** @param {Event & { currentTarget: HTMLSelectElement }} event */
    function pick(event) {
        const [e, l, r] = event.currentTarget.value.split('|');
        onchange(r ? { engine, level, rollout: r } : { engine: e, level: l });
    }
</script>

<select {...rest} value={rollout ? `||${rollout}` : valueOf(engine, level)} onchange={pick}>
    {#each engines as e (e.name)}
        <optgroup label={e.name}>
            {#each levelsOf(e) as l (l.name)}
                <option value={valueOf(e.name, l.name)}>{named ? `${e.name} ` : ''}{levelText(l.name)}</option>
            {/each}
        </optgroup>
    {/each}
    {#if rollouts}
        <optgroup label={$t('rollout.title')}>
            <option value="||fast">{$t('rollout.menuStart', { preset: $t('rollout.fast') })}</option>
            <option value="||standard">{$t('rollout.menuStart', { preset: $t('rollout.standard') })}</option>
        </optgroup>
    {/if}
</select>
