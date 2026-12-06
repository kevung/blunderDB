<!-- Holds the drawer's bound `without` as a parent does, and shows it. -->
<script>
    import { untrack } from 'svelte';
    import FamilyDrawer from '../../components/FamilyDrawer.svelte';

    /** @type {{ families: import('../../services/transferFamilies.js').Family[], without: string[] }} */
    let { families, without: initial } = $props();
    let without = $state(untrack(() => [...initial]));
</script>

<FamilyDrawer {families} bind:without />
<output data-testid="without">{without.join(',')}</output>
