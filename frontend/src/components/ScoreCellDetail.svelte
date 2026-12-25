<script>
    // The candidate plays of a checker-map cell, at that cell's score: the table of the Decision
    // view, filled by one evaluation of the panel's engine — an instant answer, then the panel's level.
    // Changing cell cancels the search; a cell already evaluated at this level answers from the evaluations' cache.
    import { onDestroy, untrack } from 'svelte';
    import { refinedEvaluation } from '../services/refinedEvaluation.js';
    import { selectedMoveStore } from '../stores/analysisStore';
    import { positionAtScore } from '../utils/scoreMap.js';
    import { baselineFromFacts } from '../utils/analysisRows.js';
    import { logger } from '../utils/logger.js';
    import { t } from '../i18n';
    import CandidateMovesTable from './CandidateMovesTable.svelte';

    let { cell, position, onSettled = () => {} } = $props();

    let moves = $state(/** @type {Array<any>} */ ([]));
    let preRoll = $state(/** @type {any} */ (null));
    let settled = $state(false);
    let failed = $state('');

    let target = $derived(positionAtScore(position, cell));

    const evaluation = refinedEvaluation({
        onAnswer: (answer) => {
            moves = answer.moves ?? [];
            preRoll = answer.preRoll ?? null;
        },
        onEnd: settle,
        // The search ended without an answer: the grid waiting for it goes on.
        onError: (message) => {
            logger.error('score cell evaluation failed:', message);
            failed = message;
            settle();
        }
    });

    $effect(() => {
        const pos = target;
        untrack(() => {
            settled = false;
            failed = '';
            moves = [];
            preRoll = null;
            evaluation.start(pos);
        });
        return () => {
            evaluation.stop();
            selectedMoveStore.set(null);
        };
    });
    onDestroy(evaluation.close);

    function settle() {
        settled = true;
        onSettled();
    }

    /** @param {any} move */
    const hover = (move) => selectedMoveStore.set(move?.move ?? null);
</script>

<div class="cell-detail">
    {#if failed}
        <div class="failed" role="alert">{$t('eval.failed', { error: failed })}</div>
    {:else}
        <div class="moves-scroll">
            <CandidateMovesTable {moves} selectedMove={$selectedMoveStore} {position} onRowHover={hover} showProvenance={false} baseline={baselineFromFacts(preRoll)} isMoney={false} />
            {#if moves.length === 0}
                <div class="pending">{settled ? $t('cube.refused') : $t('eval.pending')}</div>
            {/if}
        </div>
    {/if}
</div>

<style>
    .cell-detail {
        min-width: 0;
    }
    .moves-scroll {
        overflow-x: auto;
        max-width: 100%;
    }
    .pending,
    .failed {
        color: var(--color-text-muted);
        padding: var(--space-1) 0;
    }
</style>
