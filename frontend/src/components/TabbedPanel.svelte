<!--
  TabbedPanel démonte le panneau d'un onglet quitté ({#if}) : son $state repart
  à zéro à chaque visite, et ses $effect sont inactifs hors onglet. Ce qui doit
  survivre va dans un store (tasks/ui-reactivity/).
  Exception : les panneaux de KEEP_MOUNTED restent montés, cachés, une fois visités.
  Démonter puis remonter leur tableau coûte plus que la bascule elle-même ; ils
  tiennent leur ouverture et leur fermeture de `openPanels`, et chacun de leurs
  effets globaux (clavier, clic hors du panneau, chargement) s'y arrête.
-->
<script>
    import { onMount } from 'svelte';
    import { get } from 'svelte/store';
    import { SvelteSet } from 'svelte/reactivity';
    import { activeTabStore, dbMutationCounterStore } from '../stores/uiStore';
    import { databasePathStore } from '../stores/databaseStore';
    import { ankiDueStore, refreshAnkiDue } from '../stores/ankiDueStore.js';
    import { pendingProposalsStore } from '../stores/directionStore.js';
    import { t } from '../i18n';
    import { duelFoldedStore } from '../stores/duelStore.js';
    import { GetTabOrder, SaveTabOrder, GetHiddenTabs, SaveHiddenTabs } from '../../wailsjs/go/main/Config.js';
    import { logger } from '../utils/logger.js';
    import { applyTabOrder, normalizeTabId } from '../services/tabOrder.js';
    import { TABS } from '../services/tabCatalog.js';
    import ContextMenu from './ContextMenu.svelte';
    import ActiveLibraryMark from './ActiveLibraryMark.svelte';

    // Each panel is its own chunk, fetched when its tab is first shown (lazyComponents.js).
    import { panels } from './lazyComponents.js';

    const loadedPanels = panels.components;
    $effect(() => {
        panels.load($activeTabStore);
    });
    const failedPanels = panels.failed;
    const Panel = $derived($loadedPanels[$activeTabStore]);

    // Only a panel whose every global effect is gated on its `openPanels` entry may be kept:
    // hidden, it stays subscribed to its stores. The Stats panel recomputes on each
    // invalidation, Collections reloads on each position: neither qualifies.
    const KEEP_MOUNTED = new Set(['matches']);
    // Insertion order is render order: a kept panel is never moved in the DOM.
    const visitedKept = new SvelteSet();
    $effect(() => {
        const tab = $activeTabStore;
        if (KEEP_MOUNTED.has(tab) && $loadedPanels[tab]) visitedKept.add(tab);
    });

    // Props passed through to panels
    let { onLoadPositionsByFilters, onCloseAnalysis, onCloseComment, onOpenCollection, onAddToFilterLibrary } = $props();

    // Tabs are stated once in tabCatalog.js; `tabs` only ever reorders those
    // objects, and hidden tabs are filtered at render (visibleTabs).
    const DEFAULT_TABS = TABS;

    let tabs = $state([...DEFAULT_TABS]);
    // A SvelteSet, mutated in place.
    const hiddenIds = new SvelteSet();
    let visibleTabs = $derived(tabs.filter((tab) => !hiddenIds.has(tab.id)));

    // Le compte des cartes dues, rafraîchi à l'ouverture d'une base et après
    // chaque mutation — les mêmes moments que le compteur de bibliothèque.
    $effect(() => {
        void $databasePathStore;
        void $dbMutationCounterStore;
        refreshAnkiDue();
    });

    onMount(async () => {
        try {
            const [order, hidden] = await Promise.all([GetTabOrder(), GetHiddenTabs()]);
            tabs = applyTabOrder(DEFAULT_TABS, order);
            for (const saved of hidden || []) {
                const id = normalizeTabId(saved);
                if (DEFAULT_TABS.some((tab) => tab.id === id)) hiddenIds.add(id);
            }
            // A restored active tab may be hidden: fall back to the first visible one.
            if (hiddenIds.has(get(activeTabStore)) && visibleTabs.length > 0) {
                activeTabStore.set(visibleTabs[0].id);
            }
        } catch (err) {
            logger.error('Failed to load the persisted tab layout, using the default:', err);
        }
    });

    /** @type {number | null} */
    let draggedIndex = $state(null);
    /** @type {number | null} */
    let dragOverIndex = $state(null);
    let isDragging = $state(false);
    let dragStartX = 0;
    /** @type {HTMLElement | undefined} */
    let tabBarEl;
    /** @type {{ x: number, y: number, items: { label: string, onClick: () => void }[] } | null} */
    let tabMenu = $state(null);
    /** @type {{ x: number, y: number, items: { label: string, onClick: () => void }[] } | null} */
    let hiddenMenu = $state(null);

    // Roving tabindex, ARIA manual activation: arrows move focus without
    // remounting a panel; Enter/Space activates.
    let rovingIndex = $state(0);
    $effect(() => {
        const idx = visibleTabs.findIndex((tab) => tab.id === $activeTabStore);
        if (idx !== -1) rovingIndex = idx;
    });

    /** @param {string} tabId */
    function selectTab(tabId) {
        activeTabStore.set(tabId);
    }

    function focusTabAt(/** @type {number} */ index) {
        const buttons = tabBarEl?.children;
        if (!buttons || !buttons[index]) return;
        rovingIndex = index;
        /** @type {HTMLElement} */ (buttons[index]).focus();
    }

    function handleTabKeyDown(/** @type {KeyboardEvent} */ event, /** @type {number} */ index) {
        switch (event.key) {
            case 'Enter':
            case ' ':
                event.preventDefault();
                selectTab(visibleTabs[index].id);
                break;
            case 'ArrowRight':
                event.preventDefault();
                event.stopPropagation();
                focusTabAt((index + 1) % visibleTabs.length);
                break;
            case 'ArrowLeft':
                event.preventDefault();
                event.stopPropagation();
                focusTabAt((index - 1 + visibleTabs.length) % visibleTabs.length);
                break;
            case 'Home':
                event.preventDefault();
                event.stopPropagation();
                focusTabAt(0);
                break;
            case 'End':
                event.preventDefault();
                event.stopPropagation();
                focusTabAt(visibleTabs.length - 1);
                break;
        }
    }

    // Scrollbar hidden: vertical wheel scrolls the tabs horizontally.
    function handleTabBarWheel(/** @type {WheelEvent} */ e) {
        if (!tabBarEl) return;
        if (tabBarEl.scrollWidth <= tabBarEl.clientWidth) return;
        if (e.deltaY === 0) return;
        e.preventDefault();
        tabBarEl.scrollLeft += e.deltaY;
    }

    /** @param {number} clientX */
    function getTabIndexAtX(clientX) {
        if (!tabBarEl) return null;
        const buttons = tabBarEl.children;
        for (let i = 0; i < buttons.length; i++) {
            const rect = buttons[i].getBoundingClientRect();
            if (clientX >= rect.left && clientX <= rect.right) {
                return i;
            }
        }
        return null;
    }

    function handleMouseDown(/** @type {MouseEvent} */ e, /** @type {number} */ index) {
        e.preventDefault();
        draggedIndex = index;
        dragStartX = e.clientX;
        isDragging = false;

        function onMouseMove(/** @type {MouseEvent} */ ev) {
            ev.preventDefault();
            if (Math.abs(ev.clientX - dragStartX) > 4) {
                isDragging = true;
            }
            if (isDragging) {
                dragOverIndex = getTabIndexAtX(ev.clientX);
            }
        }

        function onMouseUp(/** @type {Event} */ _ev) {
            window.removeEventListener('mousemove', onMouseMove);
            window.removeEventListener('mouseup', onMouseUp);

            if (isDragging && draggedIndex !== null && dragOverIndex !== null && draggedIndex !== dragOverIndex) {
                // Indices are in visibleTabs; reorder the full `tabs` by id so a
                // hidden tab, once shown again, keeps its place.
                const draggedId = visibleTabs[draggedIndex]?.id;
                const overId = visibleTabs[dragOverIndex]?.id;
                if (draggedId && overId) {
                    const moved = tabs.find((tab) => tab.id === draggedId);
                    const reordered = tabs.filter((tab) => tab.id !== draggedId);
                    const insertAt = reordered.findIndex((tab) => tab.id === overId);
                    reordered.splice(insertAt === -1 ? reordered.length : insertAt, 0, /** @type {NonNullable<typeof moved>} */ (moved));
                    tabs = reordered;
                    SaveTabOrder(tabs.map((tab) => tab.id)).catch((err) => logger.error('Failed to save the tab order:', err));
                }
            } else if (!isDragging) {
                // Simple click - select the tab
                selectTab(visibleTabs[index].id);
            }
            draggedIndex = null;
            dragOverIndex = null;
            isDragging = false;
        }

        window.addEventListener('mousemove', onMouseMove);
        window.addEventListener('mouseup', onMouseUp);
    }

    // ── Hide / show tabs ────────────────────────────────────────────────────
    function handleTabContextMenu(/** @type {MouseEvent} */ event, /** @type {number} */ index) {
        event.preventDefault();
        const tab = visibleTabs[index];
        if (!tab) return;
        tabMenu = {
            x: event.clientX,
            y: event.clientY,
            items: [
                {
                    label: $t('tabbedPanel.hideTab'),
                    onClick: () => hideTab(tab.id)
                }
            ]
        };
    }

    /** @param {string} tabId */
    function hideTab(tabId) {
        const wasActive = get(activeTabStore) === tabId;
        hiddenIds.add(tabId);
        SaveHiddenTabs([...hiddenIds]).catch((err) => logger.error('Failed to save hidden tabs:', err));
        if (wasActive && visibleTabs.length > 0) activeTabStore.set(visibleTabs[0].id);
    }

    /** @param {string} tabId */
    function showTab(tabId) {
        hiddenIds.delete(tabId);
        SaveHiddenTabs([...hiddenIds]).catch((err) => logger.error('Failed to save hidden tabs:', err));
    }

    function openHiddenTabsMenu(/** @type {MouseEvent} */ event) {
        const hidden = tabs.filter((tab) => hiddenIds.has(tab.id));
        if (hidden.length === 0) return;
        hiddenMenu = {
            x: event.clientX,
            y: event.clientY,
            items: hidden.map((tab) => ({
                label: $t('tabbedPanel.showTab', { tab: $t(tab.labelKey) }),
                onClick: () => showTab(tab.id)
            }))
        };
    }
</script>

<div class="tabbed-panel">
    <div class="tab-row">
        <ActiveLibraryMark testid="panel-library" />
        <div class="tab-bar" bind:this={tabBarEl} onwheel={handleTabBarWheel} role="tablist">
            {#each visibleTabs as tab, i (tab.id)}
                <button
                    class="tab-button"
                    class:active={$activeTabStore === tab.id}
                    class:drag-over={dragOverIndex === i && draggedIndex !== i}
                    class:dragging={draggedIndex === i && isDragging}
                    title={tab.shortcut ? `${$t(tab.labelKey)} (${tab.shortcut})` : $t(tab.labelKey)}
                    data-testid="tab-{tab.id}"
                    role="tab"
                    aria-selected={$activeTabStore === tab.id}
                    tabindex={rovingIndex === i ? 0 : -1}
                    onmousedown={(e) => handleMouseDown(e, i)}
                    onkeydown={(e) => handleTabKeyDown(e, i)}
                    oncontextmenu={(e) => handleTabContextMenu(e, i)}
                >
                    <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" stroke-width="1.5" stroke="currentColor" class="tab-icon">
                        {#if tab.icon === 'analysis'}
                            <path
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                d="M8.242 5.992h12m-12 6.003H20.24m-12 5.999h12M4.117 7.495v-3.75H2.99m1.125 3.75H2.99m1.125 0H5.24m-1.92 2.577a1.125 1.125 0 1 1 1.591 1.59l-1.83 1.83h2.16M2.99 15.745h1.125a1.125 1.125 0 0 1 0 2.25H3.74m0-.002h.375a1.125 1.125 0 0 1 0 2.25H2.99"
                            />
                        {:else if tab.icon === 'comments'}
                            <path
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                d="M2.25 12.76c0 1.6 1.123 2.994 2.707 3.227 1.087.16 2.185.283 3.293.369V21l4.076-4.076a1.526 1.526 0 0 1 1.037-.443 48.282 48.282 0 0 0 5.68-.494c1.584-.233 2.707-1.626 2.707-3.228V6.741c0-1.602-1.123-2.995-2.707-3.228A48.394 48.394 0 0 0 12 3c-2.392 0-4.744.175-7.043.513C3.373 3.746 2.25 5.14 2.25 6.741v6.018Z"
                            />
                        {:else if tab.icon === 'search'}
                            <path stroke-linecap="round" stroke-linejoin="round" d="m21 21-5.197-5.197m0 0A7.5 7.5 0 1 0 5.196 5.196a7.5 7.5 0 0 0 10.607 10.607Z" />
                        {:else if tab.icon === 'collections'}
                            <path
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                d="M17.593 3.322c1.1.128 1.907 1.077 1.907 2.185V21L12 17.25 4.5 21V5.507c0-1.108.806-2.057 1.907-2.185a48.507 48.507 0 0 1 11.186 0Z"
                            />
                        {:else if tab.icon === 'matches'}
                            <path
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                d="M3.75 12h16.5m-16.5 3.75h16.5M3.75 19.5h16.5M5.625 4.5h12.75a1.875 1.875 0 0 1 0 3.75H5.625a1.875 1.875 0 0 1 0-3.75Z"
                            />
                        {:else if tab.icon === 'tournaments'}
                            <path
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                d="M16.5 18.75h-9m9 0a3 3 0 0 1 3 3h-15a3 3 0 0 1 3-3m9 0v-3.375c0-.621-.503-1.125-1.125-1.125h-.871M7.5 18.75v-3.375c0-.621.504-1.125 1.125-1.125h.872m5.007 0H9.497m5.007 0a7.454 7.454 0 0 1-.982-3.172M9.497 14.25a7.454 7.454 0 0 0 .981-3.172M5.25 4.236c-.982.143-1.954.317-2.916.52A6.003 6.003 0 0 0 7.73 9.728M5.25 4.236V4.5c0 2.108.966 3.99 2.48 5.228M5.25 4.236V2.721C7.456 2.41 9.71 2.25 12 2.25c2.291 0 4.545.16 6.75.47v1.516M7.73 9.728a6.726 6.726 0 0 0 2.748 1.35m8.272-6.842V4.5c0 2.108-.966 3.99-2.48 5.228m2.48-5.492a46.32 46.32 0 0 1 2.916.52 6.003 6.003 0 0 1-5.395 4.972m0 0a6.726 6.726 0 0 1-2.749 1.35m0 0a6.772 6.772 0 0 1-3.044 0"
                            />
                        {:else if tab.icon === 'stats'}
                            <path
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                d="M3 13.125C3 12.504 3.504 12 4.125 12h2.25c.621 0 1.125.504 1.125 1.125v6.75C7.5 20.496 6.996 21 6.375 21h-2.25A1.125 1.125 0 0 1 3 19.875v-6.75ZM9.75 8.625c0-.621.504-1.125 1.125-1.125h2.25c.621 0 1.125.504 1.125 1.125v11.25c0 .621-.504 1.125-1.125 1.125h-2.25a1.125 1.125 0 0 1-1.125-1.125V8.625ZM16.5 4.125c0-.621.504-1.125 1.125-1.125h2.25C20.496 3 21 3.504 21 4.125v15.75c0 .621-.504 1.125-1.125 1.125h-2.25a1.125 1.125 0 0 1-1.125-1.125V4.125Z"
                            />
                        {:else if tab.icon === 'eval'}
                            <path
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                d="M15.75 15.75V18m-7.5-6.75h.008v.008H8.25v-.008Zm0 2.25h.008v.008H8.25V13.5Zm0 2.25h.008v.008H8.25v-.008Zm0 2.25h.008v.008H8.25V18Zm2.498-6.75h.007v.008h-.007v-.008Zm0 2.25h.007v.008h-.007V13.5Zm0 2.25h.007v.008h-.007v-.008Zm0 2.25h.007v.008h-.007V18Zm2.504-6.75h.008v.008h-.008v-.008Zm0 2.25h.008v.008h-.008V13.5Zm0 2.25h.008v.008h-.008v-.008Zm0 2.25h.008v.008h-.008V18Zm2.498-6.75h.008v.008h-.008v-.008Zm0 2.25h.008v.008h-.008V13.5ZM8.25 6h7.5v2.25h-7.5V6ZM12 2.25c-1.892 0-3.758.11-5.593.322C5.307 2.7 4.5 3.65 4.5 4.757V19.5a2.25 2.25 0 0 0 2.25 2.25h10.5a2.25 2.25 0 0 0 2.25-2.25V4.757c0-1.108-.806-2.057-1.907-2.185A48.507 48.507 0 0 0 12 2.25Z"
                            />
                        {:else if tab.icon === 'training'}
                            <path stroke-linecap="round" stroke-linejoin="round" d="M12 6v6h4.5m4.5 0a9 9 0 1 1-18 0 9 9 0 0 1 18 0Z" />
                        {:else if tab.icon === 'duel'}
                            <path
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                d="M5.25 5.653c0-.856.917-1.398 1.667-.986l11.54 6.347a1.125 1.125 0 0 1 0 1.972l-11.54 6.347a1.125 1.125 0 0 1-1.667-.986V5.653Z"
                            />
                        {:else if tab.icon === 'anki'}
                            <path
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                d="M4.26 10.147a60.438 60.438 0 0 0-.491 6.347A48.62 48.62 0 0 1 12 20.904a48.62 48.62 0 0 1 8.232-4.41 60.46 60.46 0 0 0-.491-6.347m-15.482 0a50.636 50.636 0 0 0-2.658-.813A59.906 59.906 0 0 1 12 3.493a59.903 59.903 0 0 1 10.399 5.84c-.896.248-1.783.52-2.658.814m-15.482 0A50.717 50.717 0 0 1 12 13.489a50.702 50.702 0 0 1 7.74-3.342M6.75 15a.75.75 0 1 0 0-1.5.75.75 0 0 0 0 1.5Zm0 0v-3.675A55.378 55.378 0 0 1 12 8.443m-7.007 11.55A5.981 5.981 0 0 0 6.75 15.75v-1.5"
                            />
                        {:else if tab.icon === 'transcription'}
                            <path
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                d="M16.862 4.487l1.687-1.688a1.875 1.875 0 1 1 2.652 2.652L10.582 16.07a4.5 4.5 0 0 1-1.897 1.13L6 18l.8-2.685a4.5 4.5 0 0 1 1.13-1.897l8.932-8.931Zm0 0L19.5 7.125M18 14v4.75A2.25 2.25 0 0 1 15.75 21H5.25A2.25 2.25 0 0 1 3 18.75V8.25A2.25 2.25 0 0 1 5.25 6H10"
                            />
                        {:else if tab.icon === 'elsewhere'}
                            <path stroke-linecap="round" stroke-linejoin="round" d="M7.5 21 3 16.5m0 0L7.5 12M3 16.5h13.5m0-13.5L21 7.5m0 0L16.5 12M21 7.5H7.5" />
                        {:else if tab.icon === 'reference'}
                            <path
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                d="M3.375 19.5h17.25m-17.25 0a1.125 1.125 0 0 1-1.125-1.125M3.375 19.5h7.5c.621 0 1.125-.504 1.125-1.125m-9.75 0V5.625m0 12.75v-1.5c0-.621.504-1.125 1.125-1.125m18.375 2.625V5.625m0 12.75c0 .621-.504 1.125-1.125 1.125m1.125-1.125v-1.5c0-.621-.504-1.125-1.125-1.125m0 3.75h-7.5A1.125 1.125 0 0 1 12 18.375m9.75-12.75c0-.621-.504-1.125-1.125-1.125H3.375c-.621 0-1.125.504-1.125 1.125m19.5 0v1.5c0 .621-.504 1.125-1.125 1.125M2.25 5.625v1.5c0 .621.504 1.125 1.125 1.125m0 0h17.25m-17.25 0h7.5c.621 0 1.125.504 1.125 1.125M3.375 8.25c-.621 0-1.125.504-1.125 1.125v1.5c0 .621.504 1.125 1.125 1.125m17.25-3.75h-7.5c-.621 0-1.125.504-1.125 1.125m8.625-1.125c.621 0 1.125.504 1.125 1.125v1.5c0 .621-.504 1.125-1.125 1.125m-17.25 0h7.5m-7.5 0c-.621 0-1.125.504-1.125 1.125v1.5c0 .621.504 1.125 1.125 1.125M12 10.875v-1.5m0 1.5c0 .621-.504 1.125-1.125 1.125M12 10.875c0 .621.504 1.125 1.125 1.125m-2.25 0c.621 0 1.125.504 1.125 1.125M13.125 12h7.5m-7.5 0c-.621 0-1.125.504-1.125 1.125M20.625 12c.621 0 1.125.504 1.125 1.125v1.5c0 .621-.504 1.125-1.125 1.125m-17.25 0h7.5M12 14.625v-1.5m0 1.5c0 .621-.504 1.125-1.125 1.125M12 14.625c0 .621.504 1.125 1.125 1.125m-2.25 0c.621 0 1.125.504 1.125 1.125m0 1.5v-1.5m0 0c0-.621.504-1.125 1.125-1.125m0 0h7.5"
                            />
                        {:else if tab.icon === 'metadata'}
                            <path
                                stroke-linecap="round"
                                stroke-linejoin="round"
                                d="m11.25 11.25.041-.02a.75.75 0 0 1 1.063.852l-.708 2.836a.75.75 0 0 0 1.063.853l.041-.021M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0Zm-9-3.75h.008v.008H12V8.25Z"
                            />
                        {/if}
                    </svg>
                    <span class="tab-label">{$t(tab.labelKey)}</span>
                    <!-- Cartes dues, la raison d'ouvrir l'onglet ; rien à zéro. -->
                    {#if tab.id === 'anki' && $ankiDueStore > 0}
                        <span class="tab-badge" aria-label={$t('tabbedPanel.ankiDue', { n: $ankiDueStore })}>{$ankiDueStore}</span>
                    {/if}
                    <!-- Propositions en attente : la raison d'y revenir. -->
                    {#if tab.id === 'tournaments' && $pendingProposalsStore > 0}
                        <span class="tab-badge" aria-label={$t('direction.pending', { n: $pendingProposalsStore })}>{$pendingProposalsStore}</span>
                    {/if}
                </button>
            {/each}
            {#if hiddenIds.size > 0}
                <button class="hidden-tabs-button" onclick={openHiddenTabsMenu} title={$t('tabbedPanel.hiddenTabs')} aria-label={$t('tabbedPanel.hiddenTabs')}>
                    <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" stroke-width="1.5" stroke="currentColor" class="tab-icon">
                        <path stroke-linecap="round" stroke-linejoin="round" d="m19.5 8.25-7.5 7.5-7.5-7.5" />
                    </svg>
                </button>
            {/if}
        </div>
    </div>

    {#if tabMenu}
        <ContextMenu x={tabMenu.x} y={tabMenu.y} items={tabMenu.items} onClose={() => (tabMenu = null)} />
    {/if}
    {#if hiddenMenu}
        <ContextMenu x={hiddenMenu.x} y={hiddenMenu.y} items={hiddenMenu.items} onClose={() => (hiddenMenu = null)} />
    {/if}

    <div class="tab-content" class:folded={$duelFoldedStore} data-testid="tab-content" role="tabpanel">
        {#if !Panel}
            <!-- The tab's chunk is still on its way (a click before the idle preload reached it). -->
            {#if $failedPanels.has($activeTabStore)}
                <div class="panel-pending" role="alert" data-testid="panel-load-failed">
                    <span>{$t('tabbedPanel.loadFailed')}</span>
                    <button onclick={() => location.reload()}>{$t('tabbedPanel.reload')}</button>
                </div>
            {:else}
                <div class="panel-pending" role="status" data-testid="panel-loading">
                    <span class="panel-spinner" aria-hidden="true"></span>
                    <span>{$t('common.loading')}…</span>
                </div>
            {/if}
        {:else if KEEP_MOUNTED.has($activeTabStore)}
            <!-- Rendered by the kept panels below. -->
        {:else if $activeTabStore === 'analysis'}
            <Panel onClose={onCloseAnalysis} />
        {:else if $activeTabStore === 'comments'}
            <Panel visible={true} onClose={onCloseComment} />
        {:else if $activeTabStore === 'search'}
            <Panel {onLoadPositionsByFilters} {onAddToFilterLibrary} />
        {:else if $activeTabStore === 'collections'}
            <Panel {onOpenCollection} />
        {:else}
            <Panel />
        {/if}
        {#each [...visitedKept] as id (id)}
            {@const KeptPanel = $loadedPanels[id]}
            <div class="kept-panel" hidden={$activeTabStore !== id} data-testid="kept-panel-{id}">
                <KeptPanel />
            </div>
        {/each}
    </div>
</div>

<style>
    /* Le badge : petit, discret, sur l'accent unique de la palette
       (ADR-0031). Il compte, il n'alerte pas. */
    .tab-badge {
        margin-left: 0.25em;
        padding: 0 0.35em;
        border-radius: 999px;
        background: var(--color-primary);
        color: var(--color-surface);
        font-size: var(--font-size-small);
        font-variant-numeric: tabular-nums;
        line-height: 1.4;
    }

    .tabbed-panel {
        display: flex;
        flex-direction: column;
        height: 100%;
        min-height: 0;
        border-top: 1px solid var(--color-border);
        background: var(--color-surface);
    }

    /* The tab bar, and before it, split, the library the panels speak for. */
    .tab-row {
        display: flex;
        align-items: center;
        flex-shrink: 0;
        min-width: 0;
        background: var(--color-surface-alt);
        border-bottom: 1px solid var(--color-border);
    }
    .tab-row .tab-bar {
        flex: 1;
        min-width: 0;
        border-bottom: none;
    }

    .tab-bar {
        display: flex;
        align-items: center;
        background: var(--color-surface-alt);
        border-bottom: 1px solid var(--color-border);
        overflow-x: auto;
        flex-shrink: 0;
        height: 28px;
        user-select: none;
        -webkit-user-select: none;
        /* No native scrollbar over the 28px tabs; wheel and drag still scroll. */
        scrollbar-width: none; /* Firefox */
        -ms-overflow-style: none; /* legacy Edge/IE */
    }

    .tab-bar::-webkit-scrollbar {
        display: none; /* WebKit2GTK (Linux), WebView2/Chromium (Windows), WKWebView (macOS) */
    }

    .tab-button {
        display: flex;
        align-items: center;
        gap: 4px;
        padding: 4px 10px;
        border: none;
        border-bottom: 2px solid transparent;
        background: transparent;
        cursor: pointer;
        font-size: var(--font-size-base);
        color: var(--color-text-muted);
        white-space: nowrap;
        height: 100%;
        transition:
            background-color 0.15s,
            border-color 0.15s;
        user-select: none;
        -webkit-user-select: none;
    }

    .tab-button.drag-over {
        border-left: 2px solid var(--color-primary);
    }

    .tab-button.dragging {
        opacity: 0.5;
    }

    .tab-button:hover {
        background: color-mix(in srgb, var(--color-text) 10%, var(--color-surface-alt));
    }

    .tab-button.active {
        color: var(--color-primary);
        border-bottom-color: var(--color-primary);
        background: var(--color-surface);
    }

    .tab-icon {
        width: 14px;
        height: 14px;
        flex-shrink: 0;
    }

    .hidden-tabs-button {
        display: flex;
        align-items: center;
        justify-content: center;
        flex-shrink: 0;
        padding: 4px 8px;
        border: none;
        background: transparent;
        cursor: pointer;
        color: var(--color-text-muted);
        height: 100%;
    }

    .hidden-tabs-button:hover {
        background: color-mix(in srgb, var(--color-text) 10%, var(--color-surface-alt));
        color: var(--color-text);
    }

    .tab-label {
        font-size: var(--font-size-small);
    }

    .panel-pending {
        display: flex;
        align-items: center;
        justify-content: center;
        gap: 10px;
        height: 100%;
        min-height: 120px;
        color: var(--color-text-muted);
    }

    .panel-spinner {
        width: 16px;
        height: 16px;
        border: 2px solid currentColor;
        border-right-color: transparent;
        border-radius: 50%;
        animation: panel-spin 0.8s linear infinite;
    }

    @keyframes panel-spin {
        to {
            transform: rotate(360deg);
        }
    }

    /* The wrapper adds no box: the panel lays out as a direct child of .tab-content. */
    .kept-panel {
        display: contents;
    }

    .kept-panel[hidden] {
        display: none;
    }

    .tab-content.folded {
        display: none;
    }

    .tab-content {
        flex: 1;
        min-height: 0;
        overflow-y: auto;
        overflow-x: hidden;
    }
</style>
