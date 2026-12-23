<script>
    import { levelText } from '../utils/depthLabel.js';
    import { DEFAULT_ENGINE } from '../services/analysisEngines.js';

    /**
     * One select for an engine and its level: every level of every engine, grouped by engine.
     * @type {{ engines: import('../services/analysisEngines.js').AnalysisEngine[], engine: string, level: string,
     *          named?: boolean, batch?: boolean, onchange: (choice: { engine: string, level: string }) => void, [attr: string]: any }}
     */
    let { engines, engine, level, named = false, batch = false, onchange, ...rest } = $props();

    // From three plies a position costs seconds to minutes on one core, against a fraction of a second at two.
    const SLOW_LEVELS = ['3-ply', '4-ply'];

    // The level a batch takes by default comes first: the strongest of an engine other than gammonNet.
    /** @param {import('../services/analysisEngines.js').AnalysisEngine} e */
    const levelsOf = (e) => (batch && e.name !== DEFAULT_ENGINE ? [...e.levels].reverse() : e.levels);

    /** @param {string} e @param {string} l */
    const valueOf = (e, l) => `${e}|${l}`;

    /** @param {Event & { currentTarget: HTMLSelectElement }} event */
    function pick(event) {
        const [e, l] = event.currentTarget.value.split('|');
        onchange({ engine: e, level: l });
    }
</script>

<select {...rest} value={valueOf(engine, level)} onchange={pick}>
    {#each engines as e (e.name)}
        <optgroup label={e.name}>
            {#each levelsOf(e) as l (l.name)}
                <option value={valueOf(e.name, l.name)}>{named ? `${e.name} ` : ''}{levelText(l.name)}{SLOW_LEVELS.includes(l.name) ? ' ⚠' : ''}</option>
            {/each}
        </optgroup>
    {/each}
</select>
