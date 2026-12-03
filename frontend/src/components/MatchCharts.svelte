<script>
    // The time chart, the two loss charts and player 1's winning chances of a
    // match, with the one setting the player charts share: which players are
    // shown. It starts with both and is remembered per match, in the interface's own storage.
    import { untrack } from 'svelte';
    import { viewPrefs } from '../utils/viewPrefs.js';
    import { togglePlayer } from '../utils/chartAxis.js';
    import MatchLosses from './MatchLosses.svelte';
    import MatchTimes from './MatchTimes.svelte';
    import MatchWinTrace from './MatchWinTrace.svelte';

    /** @type {{ matchId: number | string, times: any, losses: any[] | null, trace?: any, movePositions: any[], player1: string, player2: string, hovered?: number | null, onhover?: (moveId: number | null) => void, onselect?: (index: number) => void }} */
    let { matchId, times, losses, trace = null, movePositions, player1, player2, hovered = null, onhover = () => {}, onselect = () => {} } = $props();

    const legendPrefs = viewPrefs('matchLegend');
    /** @param {number | string} id @returns {[boolean, boolean]} */
    const remembered = (id) => {
        const kept = legendPrefs.get(id);
        return Array.isArray(kept) && kept.length === 2 && kept.some(Boolean) ? [!!kept[0], !!kept[1]] : [true, true];
    };

    /** @type {[boolean, boolean]} */
    let shown = $state(remembered(untrack(() => matchId)));
    let current = untrack(() => matchId);
    $effect.pre(() => {
        if (matchId !== current) {
            current = matchId;
            shown = remembered(matchId);
        }
    });
    /** @param {0 | 1} p */
    const toggle = (p) => {
        shown = togglePlayer(shown, p);
        legendPrefs.set(matchId, shown);
    };
</script>

{#if times}
    <MatchTimes summary={times} {movePositions} {player1} {player2} {hovered} {onhover} {onselect} {shown} ontoggle={toggle} />
{/if}
<MatchLosses {losses} {movePositions} {player1} {player2} {hovered} {onhover} {onselect} {shown} ontoggle={toggle} />
<MatchWinTrace {trace} {movePositions} {player1} {player2} {hovered} {onhover} {onselect} />
