<script generics="T">
    import { toCssPx } from '../utils/uiZoom.js';
    // A text field with a filtered dropdown, mouse and keyboard (arrows, Enter).
    // position:fixed from the input's rect to escape overflow:auto containers;
    // flips above when short of room (`auto`) or always (`above`).

    import { tick } from 'svelte';

    // The listbox's id, which the combobox names in aria-controls.
    const listId = $props.id();

    /**
     * @type {{
     *   value?: string, items?: T[], label?: (item: T) => string, key?: (item: T) => string | number,
     *   filter?: (item: T, query: string) => boolean, onSelect?: (item: T) => void,
     *   onSubmit?: (text: string) => void, onCancel?: () => void, onDismiss?: () => void, onFocus?: () => void,
     *   fillOnSelect?: boolean, placement?: string, maxHeight?: number, blurDelay?: number,
     *   autofocus?: boolean, placeholder?: string, id?: string, variant?: string, item?: import('svelte').Snippet<[T]>
     * }}
     */
    let {
        /** The typed text (bindable). */
        value = $bindable(''),
        /** Entities to choose from. */
        items = [],
        /** Text shown for an item; also what `value` becomes on selection. */
        label = (item) => /** @type {{name?: string} | null | undefined} */ (item)?.name ?? String(item),
        /** Keeps the list keyed; defaults to the label. */
        key = (item) => label(item),
        /** Which items match the typed text. Empty text matches everything. */
        filter = (item, query) => label(item).toLowerCase().includes(query.toLowerCase()),
        /** An item was picked (mouse or Enter on a highlighted row). */
        onSelect = undefined,
        /** Enter with nothing highlighted: the typed text itself is the answer. */
        onSubmit = undefined,
        /** Escape. The input is blurred first. */
        onCancel = undefined,
        /** Focus left the field (after `blurDelay`, so a click on an option lands first). */
        onDismiss = undefined,
        /** Focus entered the field — a chance to (re)load `items`. */
        onFocus = undefined,
        /** Picking writes the label and closes the list; `false` keeps both, to add several in a row. */
        fillOnSelect = true,
        placement = 'auto',
        maxHeight = 120,
        blurDelay = 150,
        autofocus = false,
        placeholder = '',
        /** The input's id, for a `<label for>` outside. */
        id = undefined,
        /** 'inline' = the blue-bordered look of an edited cell; 'field' = a plain form field. */
        variant = 'inline',
        /** Custom rendering of one option; receives the item. */
        item = undefined
    } = $props();

    /** @type {HTMLInputElement | null} */
    let inputEl = $state(null);
    let open = $state(false);
    let active = $state(-1);
    let dropdownStyle = $state('');

    const filtered = $derived(items.filter((entry) => filter(entry, value)));
    const showList = $derived(open && filtered.length > 0);

    $effect(() => {
        // Keep the highlight inside the list as the filter narrows it.
        if (active >= filtered.length) active = filtered.length - 1;
    });

    $effect(() => {
        if (autofocus && inputEl) inputEl.focus();
    });

    function computePosition() {
        if (!inputEl) return;
        const rect = inputEl.getBoundingClientRect();
        const spaceBelow = window.innerHeight - rect.bottom;
        const spaceAbove = rect.top;
        const above = placement === 'above' || (spaceBelow < maxHeight && spaceAbove > spaceBelow);
        // Measured in window pixels, written as CSS pixels of the zoomed UI.
        const common = `position:fixed; left:${toCssPx(rect.left)}px; width:${toCssPx(rect.width)}px;`;
        dropdownStyle = above
            ? `${common} bottom:${toCssPx(window.innerHeight - rect.top)}px; max-height:${toCssPx(Math.min(maxHeight, spaceAbove))}px;`
            : `${common} top:${toCssPx(rect.bottom)}px; max-height:${toCssPx(Math.min(maxHeight, spaceBelow))}px;`;
    }

    function show() {
        computePosition();
        open = true;
    }

    /** @param {T} entry */
    function pick(entry) {
        onSelect?.(entry);
        if (fillOnSelect) {
            value = label(entry);
            open = false;
            active = -1;
        }
    }

    function handleFocus() {
        onFocus?.();
        show();
    }

    function handleInput() {
        active = -1;
        show();
    }

    function handleBlur() {
        setTimeout(() => {
            open = false;
            active = -1;
            onDismiss?.();
        }, blurDelay);
    }

    /** @param {number} delta */
    async function moveActive(delta) {
        if (!open) show();
        await tick();
        if (filtered.length === 0) return;
        active = (active + delta + filtered.length) % filtered.length;
    }

    function handleKeyDown(/** @type {KeyboardEvent} */ event) {
        switch (event.key) {
            case 'ArrowDown':
            case 'ArrowUp':
                event.stopPropagation();
                event.preventDefault();
                moveActive(event.key === 'ArrowDown' ? 1 : -1);
                break;
            case 'Enter':
                event.stopPropagation();
                event.preventDefault();
                if (showList && active >= 0) pick(filtered[active]);
                else onSubmit?.(value);
                break;
            case 'Escape':
                event.stopPropagation();
                event.preventDefault();
                open = false;
                active = -1;
                inputEl?.blur();
                onCancel?.();
                break;
            default:
                break;
        }
    }
</script>

<div class="entity-autocomplete">
    <input
        bind:this={inputEl}
        {id}
        type="text"
        class="input {variant}"
        bind:value
        {placeholder}
        role="combobox"
        aria-controls={listId}
        aria-expanded={showList}
        aria-autocomplete="list"
        onfocus={handleFocus}
        oninput={handleInput}
        onblur={handleBlur}
        onkeydown={handleKeyDown}
    />
    {#if showList}
        <div class="dropdown" id={listId} style={dropdownStyle} role="listbox">
            {#each filtered as entry, i (key(entry))}
                <!-- mousedown, not click: keeps the focus (and so the list) on the input -->
                <div
                    class="option"
                    class:active={i === active}
                    role="option"
                    aria-selected={i === active}
                    tabindex="-1"
                    onmousedown={(e) => {
                        e.preventDefault();
                        pick(entry);
                    }}
                >
                    {#if item}{@render item(entry)}{:else}{label(entry)}{/if}
                </div>
            {/each}
        </div>
    {/if}
</div>

<style>
    .entity-autocomplete {
        position: relative;
        width: 100%;
    }

    .input {
        width: 100%;
        font-size: var(--font-size-small);
        box-sizing: border-box;
        outline: none;
    }

    .input.inline {
        padding: 2px 4px;
        border: 1px solid var(--color-primary);
        border-radius: 2px;
    }

    .input.field {
        padding: 2px 6px;
        border: 1px solid var(--color-border);
        border-radius: 3px;
    }

    .input.field:focus {
        border-color: var(--color-focus);
    }

    .dropdown {
        overflow-y: auto;
        background: var(--color-surface);
        color: var(--color-text);
        border: 1px solid var(--color-border);
        border-radius: 3px;
        box-shadow: var(--shadow-elevated);
        z-index: 9999;
    }

    .option {
        padding: 3px 8px;
        font-size: var(--font-size-small);
        cursor: pointer;
    }

    .option:hover,
    .option.active {
        background: color-mix(in srgb, var(--color-primary) 12%, var(--color-surface));
    }
</style>
