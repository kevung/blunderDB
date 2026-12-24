<!--
  The exchange bar of the « Autres bases » panel (ADR-0102): Quoi → Vers → Copier. What leaves —
  the position on screen, the list browsed, the lot, the whole base — into which open base, with
  the backend's preview of what the copy adds there and finds already there. Every count opens
  what it counts. The lot shows its rows while it is chosen, with the gestures that fill and
  empty it; adding a row to the lot chooses it (transferBasketStore.js). « + New base… » beside
  the destinations creates a blank base in a group of its own, the active one staying on screen,
  and makes it the destination: Copy fills it. A button, not an option: the arrows walk a closed
  select's options and fire its change under WebKitGTK, which must never open a file dialog.
  The families drawer narrows what the copy carries, preview included, with the families and
  defaults of the transfer command (transferFamilies.js). A file is the other end (ADR-0125):
  « From: File… » merges one into the base on screen, families chosen in the merge's own drawer;
  « File… » beside the destinations opens the export dialog with this bar's choice.
-->
<script>
    import { get } from 'svelte/store';
    import { positionStore, positionsStore, openLibrary } from '../stores/positionStore.js';
    import { databasePathStore } from '../stores/databaseStore.js';
    import { groupIdsStore, activeGroupId, groupName, groupColorIndex, tabGroupsStore } from '../stores/libraryGroupStore.js';
    import { transferBasketStore, lockedGroupsStore, exchangeWhatStore, exchangeToStore, exchangeWithoutStore } from '../stores/transferBasketStore.js';
    import { librariesWrittenStore } from '../stores/groupActivityStore.js';
    import { activeTabStore } from '../stores/uiStore.js';
    import { planExchange, copyExchange, openPlanned, openLotPositions } from '../services/exchangeService.js';
    import { toggleBasket, removeFromBasket, emptyBasket } from '../services/transferService.js';
    import { loadElsewhere } from '../services/elsewhereService.js';
    import { createBaseBeside } from '../services/databaseService.js';
    import { mergeFromFile, exportToFile } from '../services/exchangeFileService.js';
    import { openIdsPrint } from '../services/positionSheetService.js';
    import { offerPositions } from '../services/analysisLauncher.js';
    import { transferFamilies, rowLeaves } from '../services/transferFamilies.js';
    import { libraryDrag } from '../utils/libraryDrag.js';
    import FamilyDrawer from './FamilyDrawer.svelte';
    import { CountPositions } from '../../wailsjs/go/database/Database.js';
    import { logger } from '../utils/logger.js';
    import { t } from '../i18n';

    /** @type {Record<string, string>} The kinds of row a lot holds. */
    const KIND_KEYS = {
        position: 'transfer.kind.position',
        match: 'transfer.kind.match',
        tournament: 'transfer.kind.tournament',
        collection: 'transfer.kind.collection',
        lesson: 'transfer.kind.lesson',
        deck: 'transfer.kind.deck'
    };

    let others = $derived($groupIdsStore.filter((id) => id !== $activeGroupId));
    let dst = $derived(others.includes($exchangeToStore) ? $exchangeToStore : (others[0] ?? 0));
    let locked = $derived($lockedGroupsStore.has(dst));

    let positionId = $derived($positionStore?.id ?? 0);
    let listLength = $derived($databasePathStore ? ($positionsStore?.length ?? 0) : 0);
    let lotLength = $derived($transferBasketStore.length);
    let inLot = $derived(!!positionId && $transferBasketStore.some((i) => i.kind === 'position' && i.group === $activeGroupId && i.id === positionId));
    // A lot of matches or tournaments alone has no position for its count to open; the count
    // still drags the lot, so it is marked inert rather than disabled.
    let lotHasPosition = $derived($transferBasketStore.some((i) => i.kind === 'position'));
    // The lot's positions of the base on screen: the only ones its print can read.
    let lotHere = $derived($transferBasketStore.filter((i) => i.kind === 'position' && i.group === $activeGroupId).map((i) => i.id));

    // The whole base's count, read again when a copy or an import writes a library.
    let libraryCount = $state(0);
    $effect(() => {
        void $librariesWrittenStore;
        void $activeGroupId;
        if (!$databasePathStore) {
            libraryCount = 0;
            return;
        }
        Promise.resolve()
            .then(() => CountPositions())
            .then((n) => (libraryCount = n || 0))
            .catch((error) => logger.error('counting the base failed:', error));
    });

    /** @type {import('../services/transferFamilies.js').Family[]} */
    let families = $state([]);
    $effect(() => {
        const translate = $t;
        transferFamilies(translate)
            .then((list) => {
                // A family off by default starts left behind, once: null is a choice never made.
                if (get(exchangeWithoutStore) === null) exchangeWithoutStore.set(list.filter((f) => !f.default).map((f) => f.key));
                families = list;
            })
            .catch((error) => logger.error('listing the transfer families failed:', error));
    });

    let what = $derived($exchangeWhatStore);
    // A position or a list carries only the families that travel with positions named alone.
    let inert = $derived(what === 'position' || what === 'list' ? families.filter((f) => !f.withPositions).map((f) => f.key) : []);
    // What the copy leaves behind, of what the choice can carry.
    let without = $derived(($exchangeWithoutStore ?? []).filter((k) => !inert.includes(k)));
    /** @param {import('../services/transferFamilies.js').Family[]} list @param {string[]} w */
    const leavesUnder = (list, w) => (/** @type {{ kind: string }} */ item) => rowLeaves(item.kind, list, w);
    let leaves = $derived(leavesUnder(families, without));
    let lotLeaving = $derived($transferBasketStore.filter(leaves).length);
    let sendable = $derived(what === 'position' ? !!positionId : what === 'list' ? listLength > 0 : what === 'lot' ? lotLeaving > 0 : libraryCount > 0);

    /** @type {import('../../wailsjs/go/models').gui.TransferPlan | null} */
    let plan = $state(null);
    let planTicket = 0;
    // Planned again when the choice, the destination or what it names moves; a short wait so a
    // board browsed fast plans once it settles.
    $effect(() => {
        const choice = what;
        const into = dst;
        // Only what the choice names moves its plan: browsing the board re-plans the position alone.
        if (choice === 'position') void positionId;
        else if (choice === 'list') void listLength;
        else if (choice === 'lot') void $transferBasketStore;
        void $librariesWrittenStore;
        const leftBehind = without;
        const ticket = ++planTicket;
        if (!into || !sendable) {
            plan = null;
            return;
        }
        const timer = setTimeout(() => {
            planExchange(choice, into, leftBehind)
                .then((p) => {
                    if (ticket === planTicket) plan = p;
                })
                .catch((error) => {
                    if (ticket === planTicket) plan = null;
                    logger.error('previewing the copy failed:', error);
                });
        }, 150);
        return () => clearTimeout(timer);
    });

    let copying = $state(false);
    async function copy() {
        copying = true;
        try {
            await copyExchange(what, dst, without, leaves);
        } finally {
            copying = false;
        }
        loadElsewhere($positionStore, { force: true });
    }

    let creating = $state(false);
    async function newBase() {
        creating = true;
        try {
            const id = await createBaseBeside();
            if (id) exchangeToStore.set(id);
        } finally {
            creating = false;
        }
    }

    /** @param {number} id */
    const baseName = (id) => groupName($tabGroupsStore.find((g) => g.id === id)?.path ?? '') || $t('libraryGroups.unnamed');

    async function openWholeBase() {
        await openLibrary();
        activeTabStore.set('analysis');
    }

    const CHOICES = /** @type {const} */ (['position', 'list', 'lot', 'all']);
    /** @type {Record<string, string>} */
    const CHOICE_KEYS = { position: 'elsewhere.bar.position', list: 'elsewhere.bar.list', lot: 'elsewhere.bar.lot', all: 'elsewhere.bar.all' };
</script>

<section class="exchange-bar" data-testid="exchange-bar" aria-label={$t('elsewhere.bar.label')}>
    <div class="row">
        <span class="label">{$t('elsewhere.bar.from')}</span>
        <button type="button" class="link" data-testid="exchange-from-file" disabled={!$databasePathStore} title={$t('elsewhere.bar.fromFileTip')} onclick={() => mergeFromFile()}>
            {$t('elsewhere.bar.file')}
        </button>
    </div>
    <div class="row">
        <span class="label">{$t('elsewhere.bar.what')}</span>
        <div class="choices" role="radiogroup" aria-label={$t('elsewhere.bar.what')}>
            {#each CHOICES as choice (choice)}
                <span class="choice" class:chosen={what === choice} data-library-drop={choice === 'lot' ? 'basket' : undefined}>
                    <button type="button" role="radio" aria-checked={what === choice} data-testid="exchange-what-{choice}" onclick={() => exchangeWhatStore.set(choice)}>
                        {$t(CHOICE_KEYS[choice])}
                    </button>
                    {#if choice === 'position' && positionId}
                        <span class="muted">#{positionId}</span>
                    {:else if choice === 'list'}
                        <button
                            type="button"
                            class="count"
                            data-testid="exchange-count-list"
                            title={$t('elsewhere.bar.openList')}
                            disabled={listLength === 0}
                            onclick={() => activeTabStore.set('analysis')}
                        >
                            {listLength}
                        </button>
                    {:else if choice === 'lot'}
                        <button
                            type="button"
                            class="count"
                            data-testid="exchange-count-lot"
                            title={$t('elsewhere.bar.openPlanned')}
                            aria-disabled={!lotHasPosition}
                            onclick={() => lotHasPosition && openLotPositions($transferBasketStore)}
                            use:libraryDrag={() => (lotLength > 0 ? { kind: 'basket', label: $t('transfer.basketTitle', { n: lotLength }) } : null)}
                        >
                            {lotLength}
                        </button>
                    {:else if choice === 'all'}
                        <button type="button" class="count" data-testid="exchange-count-all" title={$t('elsewhere.bar.openAll')} disabled={libraryCount === 0} onclick={openWholeBase}>
                            {libraryCount}
                        </button>
                    {/if}
                </span>
            {/each}
        </div>
        {#if families.length > 0 && $exchangeWithoutStore}
            <FamilyDrawer {families} {inert} bind:without={$exchangeWithoutStore} testid="exchange-families" />
        {/if}
    </div>
    <div class="row">
        <label class="label" for="exchange-dst">{$t('elsewhere.bar.to')}</label>
        <select id="exchange-dst" data-testid="exchange-dst" value={String(dst)} onchange={(e) => exchangeToStore.set(Number(e.currentTarget.value))}>
            {#if others.length === 0}
                <option value="0" disabled>—</option>
            {/if}
            {#each others as id (id)}
                <option value={String(id)} style="--group-color: var(--group-color-{groupColorIndex(id)})">{baseName(id)}</option>
            {/each}
        </select>
        <button type="button" class="link" data-testid="exchange-new-base" disabled={creating} onclick={newBase}>{$t('elsewhere.newBaseBeside')}</button>
        <button type="button" class="link" data-testid="exchange-to-file" disabled={!$databasePathStore} title={$t('elsewhere.bar.toFileTip')} onclick={() => exportToFile(without)}>
            {$t('elsewhere.bar.file')}
        </button>
        <span class="plan" data-testid="exchange-plan">
            {#if plan && plan.added >= 0}
                {$t('elsewhere.bar.adds')}
                <button type="button" class="count" data-testid="exchange-plan-added" title={$t('elsewhere.bar.openPlanned')} disabled={plan.added === 0} onclick={() => openPlanned(plan, 'added')}>
                    {plan.added}
                </button>
                · {$t('elsewhere.bar.held')}
                <button type="button" class="count" data-testid="exchange-plan-held" title={$t('elsewhere.bar.openPlanned')} disabled={plan.held === 0} onclick={() => openPlanned(plan, 'held')}>
                    {plan.held}
                </button>
            {:else if plan}
                {plan.atMost ? '≤ ' : ''}{$t('elsewhere.bar.positions', { n: plan.positions })}
            {/if}
        </span>
        <button
            type="button"
            class="action"
            data-testid="exchange-copy"
            disabled={!dst || locked || !sendable || copying}
            title={locked ? $t('transfer.locked') : what === 'position' && !positionId ? $t('transfer.basketDraft') : ''}
            onclick={copy}
        >
            {$t('elsewhere.bar.copy')}
        </button>
    </div>

    {#if what === 'lot'}
        <!-- The lot: rows of any base; a row dragged here joins it. -->
        <div class="lot" data-testid="transfer-lot" data-library-drop="basket" title={$t('transfer.basketHint')}>
            <div class="lot-gestures">
                <button
                    type="button"
                    class="link"
                    data-testid="transfer-lot-toggle"
                    aria-pressed={inLot}
                    disabled={!positionId}
                    title={positionId ? '' : $t('transfer.basketDraft')}
                    onclick={() => toggleBasket()}
                >
                    {inLot ? '−' : '+'}
                    {$t('transfer.kind.position')}{positionId ? ` #${positionId}` : ''} <kbd>{$t('elsewhere.bar.lotKey')}</kbd>
                </button>
                {#if lotLength > 0}
                    <button type="button" class="link" data-testid="transfer-lot-empty" onclick={() => emptyBasket()}>{$t('transfer.emptyBasket')}</button>
                {/if}
                {#if lotHere.length > 0}
                    <button type="button" class="link" data-testid="transfer-lot-print" title={$t('positionSheet.basketTip')} onclick={() => openIdsPrint(lotHere, $t('positionSheet.basketTitle'))}>
                        {$t('positionSheet.basket')}
                    </button>
                    <button type="button" class="link" data-testid="transfer-lot-analyze" onclick={() => offerPositions(lotHere, $t('positionSheet.basketTitle'))}>{$t('analyze.menu')}</button>
                {/if}
            </div>
            {#if lotLength > 0}
                <ul class="lot-items">
                    {#each $transferBasketStore as item (`${item.group}:${item.kind}:${item.id}`)}
                        <li data-testid="transfer-lot-item">
                            <span class="dot" style="--group-color: var(--group-color-{groupColorIndex(item.group)})" aria-hidden="true"></span>
                            {#if item.kind === 'position'}
                                <button type="button" class="what link" data-testid="transfer-lot-open" title={$t('elsewhere.bar.openPlanned')} onclick={() => openLotPositions([item])}>
                                    {$t(KIND_KEYS[item.kind])}
                                    {item.label}
                                </button>
                            {:else}
                                <span class="what">{$t(KIND_KEYS[item.kind])} {item.label}</span>
                            {/if}
                            <span class="muted">{baseName(item.group)}</span>
                            <button
                                type="button"
                                class="link"
                                data-testid="transfer-lot-remove"
                                title={$t('transfer.removeFromLot')}
                                aria-label={$t('transfer.removeFromLot')}
                                onclick={() => removeFromBasket(item)}
                            >
                                ×
                            </button>
                        </li>
                    {/each}
                </ul>
            {:else}
                <div class="drop" aria-hidden="true">⤓</div>
            {/if}
        </div>
    {/if}
</section>

<style>
    .exchange-bar {
        display: flex;
        flex-direction: column;
        gap: 4px;
        padding: 6px 8px;
        border: 1px solid var(--color-border);
        border-radius: 4px;
    }
    .row {
        display: flex;
        align-items: center;
        flex-wrap: wrap;
        gap: 6px;
    }
    .label {
        font-weight: 600;
        min-width: 3em;
    }
    .choices {
        display: flex;
        flex-wrap: wrap;
        gap: 4px;
    }
    .choice {
        display: inline-flex;
        align-items: center;
        gap: 2px;
        padding: 1px 4px;
        border: 1px solid var(--color-border);
        border-radius: 4px;
    }
    .choice.chosen {
        border-color: var(--color-primary);
        background: var(--color-surface-alt);
    }
    .choice > button[role='radio'] {
        background: none;
        border: none;
        padding: 0 2px;
        cursor: pointer;
        color: inherit;
    }
    .count {
        background: none;
        border: none;
        padding: 0 2px;
        cursor: pointer;
        color: var(--color-primary);
        text-decoration: underline;
    }
    .count:disabled,
    .count[aria-disabled='true'] {
        color: inherit;
        text-decoration: none;
        cursor: default;
    }
    .plan {
        flex: 1;
        color: var(--color-text-muted);
    }
    .muted {
        color: var(--color-text-muted);
    }
    .link {
        background: none;
        border: none;
        padding: 0;
        cursor: pointer;
        color: var(--color-primary);
    }
    .link:disabled {
        color: var(--color-text-muted);
        cursor: default;
    }
    .action {
        padding: 2px 8px;
        font-size: var(--font-size-small);
        cursor: pointer;
    }
    .action:disabled {
        cursor: default;
        opacity: 0.5;
    }
    .lot {
        border-top: 1px dashed var(--color-border);
        padding-top: 4px;
    }
    .lot-gestures {
        display: flex;
        gap: 10px;
        flex-wrap: wrap;
    }
    kbd {
        font-size: var(--font-size-small);
        border: 1px solid var(--color-border);
        border-radius: 3px;
        padding: 0 3px;
    }
    .lot-items {
        list-style: none;
        margin: 4px 0 0;
        padding: 0;
    }
    .lot-items li {
        display: flex;
        align-items: center;
        gap: 6px;
    }
    .dot {
        width: 8px;
        height: 8px;
        border-radius: 50%;
        background: var(--group-color);
        flex: none;
    }
    .what {
        flex: 1;
        text-align: left;
    }
    .drop {
        border: 1px dashed var(--color-border);
        border-radius: 4px;
        text-align: center;
        padding: 6px;
        margin-top: 4px;
        color: var(--color-text-muted);
    }
</style>
