<script>
    import { engineName } from '../utils/engineLabel.js';
    import { depthText, levelText } from '../utils/depthLabel.js';
    import { cubeVerdictText } from '../utils/cubeDecision.js';
    import { canonicalMove } from '../utils/moveNotation.js';
    // La comparaison inter-moteurs d'une Analyse : une ligne par moteur, qui dit
    // surtout leurs désaccords. Dans le panneau Analyse seulement (ADR-0017).
    import { t } from '../i18n';

    let { analysis = null, kind = 'checker' } = $props();

    /** Une ligne par moteur ayant jugé le videau. */
    let cubeRows = $derived.by(() => {
        if (!analysis) return [];
        const list = analysis.allCubeAnalyses?.length ? analysis.allCubeAnalyses : analysis.doublingCubeAnalysis ? [analysis.doublingCubeAnalysis] : [];
        return list
            .filter((/** @type {any} */ ca) => ca && ca.analysisEngine)
            .map((/** @type {any} */ ca) => ({
                engine: ca.analysisEngine,
                depth: ca.analysisDepth || '',
                verdict: cubeVerdictText(ca.bestCubeAction, $t)
            }));
    });

    /**
     * Une ligne par moteur, avec le meilleur coup de sa source la plus profonde : la première,
     * dans l'ordre où elles sont rangées. La liste fusionnée (checkerAnalysis) ne dit pas ce que
     * pense chacun : un coup vu par deux moteurs n'y porte que l'un d'eux. Sans sources, un seul
     * moteur a jugé, ou ce que chacun disait est perdu.
     */
    let checkerRows = $derived.by(() => {
        /** @type {Record<string, {engine: string, depth: string, move: string}>} */
        const best = {};
        for (const source of analysis?.allCheckerAnalyses ?? []) {
            const engine = source.analysisEngine;
            if (!engine || best[engine] || !source.moves?.length) continue;
            const top = source.moves.reduce((/** @type {any} */ a, /** @type {any} */ m) => (m.equity > a.equity ? m : a));
            best[engine] = { engine, depth: top.analysisDepth || source.analysisDepth || '', move: top.move };
        }
        return Object.values(best);
    });

    let rows = $derived(kind === 'cube' ? cubeRows : checkerRows);

    /** Les moteurs sont-ils d'accord ? Deux lignes suffisent à le dire. */
    let disagree = $derived.by(() => {
        if (rows.length < 2) return false;
        const answers = rows.map((/** @type {any} */ r) => (kind === 'cube' ? r.verdict : canonicalMove(r.move)));
        return answers.some((/** @type {any} */ a) => a !== answers[0]);
    });
</script>

<!-- Un seul moteur n'est pas une comparaison : la bande ne s'affiche pas. -->
{#if rows.length > 1}
    <div class="engine-comparison" class:disagree>
        <span class="label">{disagree ? $t('engines.disagree') : $t('engines.agree')}</span>
        {#each rows as row (row.engine)}
            <span class="engine-row">
                <span class="engine-name" title={row.engine}>{engineName(row.engine)}{row.depth ? ` ${engineName(row.engine) === 'Grebe' ? levelText(row.depth) : depthText(row.depth)}` : ''}</span>
                <span class="engine-answer">{kind === 'cube' ? row.verdict : row.move}</span>
            </span>
        {/each}
    </div>
{/if}

<style>
    .engine-comparison {
        display: flex;
        align-items: baseline;
        flex-wrap: wrap;
        gap: 0.2em 1em;
        padding: 0.2em 0.4em;
        font-size: var(--font-size-small);
        color: var(--color-text-muted);
    }

    /* L'accord est l'information la moins intéressante : il se lit, il ne
       s'annonce pas. Le désaccord, lui, est ce pour quoi la bande existe. */
    .engine-comparison.disagree .label {
        color: var(--color-danger);
        font-weight: 600;
    }

    .engine-row {
        display: inline-flex;
        gap: 0.4em;
    }

    .engine-answer {
        color: var(--color-text);
    }
</style>
