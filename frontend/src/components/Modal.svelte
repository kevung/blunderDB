<!--
  The one overlay + dialog box every modal of the application is built on. It owns
  what the thirteen modals used to each carry a copy of: the backdrop, the box and
  its sizes, the close cross, the focus trap, and the Escape key. A modal only
  brings its content (`title` / `children` / `footer` snippets) and its own keys
  through `onkeydown`.

  Keyboard handling sits on the dialog element, not on window. The focus trap keeps
  the focus inside the box (the overlay itself carries tabindex="-1", so a click on
  plain text lands on it rather than on <body>), which means every key pressed while
  the modal is open bubbles through here. A control that is disabled or removed while it
  has the focus loses it to <body>: keyDispatch hands the next key back (holdKeys). Escape is stopped with
  stopImmediatePropagation, as HelpModal did: the global dispatcher is another
  window-level listener, and closing a modal on a key it also handles would let it
  re-process the same event and re-open the dialog (a load-order race).

  Layout: the overlay scrolls, the box never does — WebKitGTK failed to repaint a
  box that was its own scroll container when its height changed sharply between
  branches (the export dialog's form vs its completion screen). `.modal-scroll`
  centres the box; auto margins do not centre inside a scrolling container.
-->
<script>
    import { trapFocus } from '../utils/focusTrap.js';
    import { holdKeys } from '../services/keyDispatch.js';
    import { t } from '../i18n';

    /**
     * @type {{
     *   open?: boolean, onclose?: () => void, size?: string, layer?: string,
     *   closeOnOverlay?: boolean, closeOnEscape?: boolean, closeButton?: boolean,
     *   label?: string, compactTitle?: boolean, align?: string,
     *   onkeydown?: (event: KeyboardEvent) => void,
     *   title?: import('svelte').Snippet, children: import('svelte').Snippet, footer?: import('svelte').Snippet
     * }}
     */
    let {
        open = false,
        onclose = () => {},
        // small | medium | large | wide | tall | panel | sheet | auto
        size = 'medium',
        // base (1000) | raised (1100, above another modal) | top (2000, above everything)
        layer = 'base',
        closeOnOverlay = false,
        closeOnEscape = true,
        closeButton = true,
        // Accessible name when there is no `title` snippet (tables, plain messages).
        label = '',
        // ADR-0008: two compact utility dialogs keep the panel-size title.
        compactTitle = false,
        // left | center — the box's text alignment, inherited by title and footer.
        align = 'left',
        // Extra keys of the modal, called for every key Escape did not consume.
        onkeydown = undefined,
        title = undefined,
        children,
        footer = undefined
    } = $props();

    const titleId = $props.id();
    let box = $state();
    /** @type {HTMLElement | undefined} */
    let overlay = $state();

    function handleKeydown(/** @type {KeyboardEvent} */ event) {
        if (event.key === 'Escape') {
            if (!closeOnEscape) return;
            event.preventDefault();
            event.stopImmediatePropagation();
            onclose();
            return;
        }
        onkeydown?.(event);
    }

    $effect(() => {
        if (open && overlay) return holdKeys(overlay, handleKeydown);
    });

    // A drag that starts in the box (selecting text) and ends on the backdrop makes the
    // browser fire `click` on their common ancestor: only a press that began outside
    // the box may close.
    let pressedOutside = false;

    function handleMouseDown(/** @type {MouseEvent} */ event) {
        pressedOutside = !!box && !box.contains(/** @type {Node} */ (event.target));
    }

    function handleClick(/** @type {MouseEvent} */ event) {
        const pressed = pressedOutside;
        pressedOutside = false;
        if (closeOnOverlay && pressed && box && !box.contains(/** @type {Node} */ (event.target))) onclose();
    }
</script>

{#if open}
    <div
        class="modal-overlay layer-{layer}"
        role="dialog"
        aria-modal="true"
        aria-labelledby={title ? titleId : undefined}
        aria-label={title ? undefined : label}
        tabindex="-1"
        onkeydown={handleKeydown}
        onmousedown={handleMouseDown}
        onclick={handleClick}
        bind:this={overlay}
        use:trapFocus
    >
        <div class="modal-scroll" class:fill={size === 'tall' || size === 'frame'}>
            <div class="modal-box size-{size} align-{align}" bind:this={box}>
                {#if title}
                    <h2 class="modal-title" class:compact={compactTitle} id={titleId}>{@render title()}</h2>
                {/if}
                {@render children?.()}
                {#if footer}
                    <div class="modal-footer">{@render footer()}</div>
                {/if}
                {#if closeButton}
                    <!-- Last in the DOM so the first control of the dialog takes the focus on
                         open, and the cross closes the Tab cycle rather than opening it. -->
                    <button type="button" class="modal-close" aria-label={$t('common.close')} title={$t('common.close')} onclick={onclose}>×</button>
                {/if}
            </div>
        </div>
    </div>
{/if}

<style>
    .modal-overlay {
        position: fixed;
        inset: 0;
        background-color: var(--color-overlay);
        overflow-y: auto;
        z-index: 1000;
        outline: none;
    }

    .layer-raised {
        z-index: 1100;
    }

    .layer-top {
        z-index: 2000;
    }

    /* min-height rather than height: it fills the window when the box is short, so the
       box is centred, and grows past it when the box is tall, so the top stays reachable
       instead of being clipped. */
    .modal-scroll {
        min-height: 100%;
        display: flex;
        align-items: center;
        justify-content: center;
        padding: 20px;
        box-sizing: border-box;
    }

    /* A box that takes the window's height needs a definite height to take: the overlay's,
       through percentages rather than viewport units, which WebKitGTK scales twice under
       the --ui-scale zoom. */
    .modal-scroll.fill {
        height: 100%;
    }

    .modal-box {
        position: relative;
        display: flex;
        flex-direction: column;
        gap: 12px;
        flex: none;
        box-sizing: border-box;
        padding: 20px;
        /* The surface and ink of the theme: a literal white box kept its light
           face under the dark theme while the text around it went light (issue 359). */
        background-color: var(--color-surface);
        color: var(--color-text);
        border-radius: 6px;
        box-shadow: var(--shadow-elevated);
        font-size: var(--font-size-base);
        text-align: left;
    }

    .align-center {
        text-align: center;
    }

    .size-small {
        width: min(320px, 100%);
    }

    .size-medium {
        width: min(460px, 100%);
    }

    .size-large {
        width: min(520px, 100%);
    }

    .size-wide {
        width: min(900px, 100%);
    }

    /* A list as tall as the window: the box never grows past it, one element of the
       content scrolls (it carries min-height: 0 and overflow-y: auto). */
    .size-tall {
        width: min(900px, 100%);
        height: 100%;
    }

    /* A fixed frame the content fills (tabbed help): no padding, the content lays itself out. */
    .size-panel {
        width: calc(80vw / var(--ui-scale, 1));
        height: calc(70vh / var(--ui-scale, 1));
        padding: 0;
        gap: 0;
    }

    /* A work surface that takes the whole window: the content lays itself out in the height
       left, so the overlay never scrolls (the document import's sheet). Its height is the
       overlay's, through a percentage: viewport units minus the padding do not survive the
       --ui-scale zoom in WebKitGTK. */
    .size-frame {
        width: calc(96vw / var(--ui-scale, 1));
        max-width: calc(100% - 40px);
        height: 100%;
    }

    .size-auto {
        width: auto;
        max-width: 100%;
    }

    /* The dialog's vocabulary — title, busy spinner, status line, note box — is styled
       here once; the progress and export dialogs write their own headings and notes in
       their templates (a title that changes with the step, a spinner beside it), hence
       :global under the box. */
    .modal-box :global(.modal-title) {
        margin: 0;
        font-size: var(--font-size-dialog-title);
        color: var(--color-text);
    }

    .modal-box :global(.modal-title.compact) {
        font-size: var(--font-size-title);
    }

    .modal-box :global(.spinner) {
        display: inline-block;
        width: 16px;
        height: 16px;
        border: 3px solid var(--color-border);
        border-top: 3px solid var(--color-text-muted);
        border-radius: 50%;
        animation: modal-spin 1s linear infinite;
        margin-left: 10px;
        vertical-align: middle;
    }

    @keyframes -global-modal-spin {
        to {
            transform: rotate(360deg);
        }
    }

    .modal-box :global(.status-text) {
        color: var(--color-text-muted);
        margin: 0;
    }

    .modal-box :global(.summary) {
        background-color: var(--color-surface-alt);
        padding: 15px;
        border-radius: 4px;
        border-left: 4px solid var(--color-text-muted);
    }

    .modal-box :global(.summary.warning) {
        background-color: var(--color-surface-alt);
        border-left-color: var(--color-text-muted);
    }

    .modal-box :global(.summary p) {
        margin: 5px 0;
        color: var(--color-text-muted);
    }

    .modal-box :global(.summary strong) {
        color: var(--color-text);
    }

    .modal-footer {
        display: flex;
        flex-wrap: wrap;
        gap: 10px;
        justify-content: flex-end;
    }

    .align-center .modal-footer {
        justify-content: center;
    }

    /* One palette for every dialog's footer buttons: neutral, `.primary` for the
       dialog's action, `.danger` for a destructive one. :global since the buttons
       belong to each modal's template. */
    .modal-footer :global(button) {
        padding: 8px 16px;
        border: 1px solid var(--color-control-border);
        border-radius: 4px;
        background-color: var(--color-surface);
        color: var(--color-text);
        font-weight: 500;
        cursor: pointer;
        transition:
            background-color 0.2s ease,
            border-color 0.2s ease;
    }

    .modal-footer :global(button:hover:not(:disabled)) {
        background-color: var(--color-surface-alt);
        border-color: var(--color-text-muted);
    }

    .modal-footer :global(button:disabled) {
        opacity: 0.5;
        cursor: not-allowed;
    }

    /* The action buttons are washes, not fills: the accent mixed into the surface, so the
       row of buttons stays in a narrow range of tones and the accent shows in the border
       and the ink. Hover adds points of accent; the ink holds 4.5:1 in every state, which
       themes.test.js computes and primary-button-theme.spec.js measures per theme. */
    .modal-footer :global(button.primary) {
        background-color: color-mix(in srgb, var(--color-primary) 14%, var(--color-surface));
        border-color: var(--color-primary);
        color: var(--color-text);
    }

    .modal-footer :global(button.primary:hover:not(:disabled)) {
        background-color: color-mix(in srgb, var(--color-primary) 22%, var(--color-surface));
        border-color: var(--color-primary);
    }

    .modal-footer :global(button.primary:active:not(:disabled)) {
        background-color: color-mix(in srgb, var(--color-primary) 30%, var(--color-surface));
    }

    :global(:root[data-scheme='dark']) .modal-footer :global(button.primary) {
        background-color: color-mix(in srgb, var(--color-primary) 26%, var(--color-surface));
    }

    :global(:root[data-scheme='dark']) .modal-footer :global(button.primary:hover:not(:disabled)) {
        background-color: color-mix(in srgb, var(--color-primary) 34%, var(--color-surface));
    }

    :global(:root[data-scheme='dark']) .modal-footer :global(button.primary:active:not(:disabled)) {
        background-color: color-mix(in srgb, var(--color-primary) 42%, var(--color-surface));
    }

    /* Red belongs to what destroys (delete, forfeit, discard a match), never to Cancel, which
       stays the neutral button. Same wash as the primary, in the danger colour. Pressing keeps
       the hover wash and adds an inset ring, so it reads apart from hover without a darker
       wash that would take the ink under 4.5:1. On a dark scheme the ink is the danger
       colour pulled towards the text colour, for the same reason. */
    .modal-footer :global(button.danger) {
        background-color: color-mix(in srgb, var(--color-danger) 12%, var(--color-surface));
        border-color: var(--color-danger);
        color: var(--color-danger);
        font-weight: 600;
    }

    .modal-footer :global(button.danger:hover:not(:disabled)),
    .modal-footer :global(button.danger:active:not(:disabled)) {
        background-color: color-mix(in srgb, var(--color-danger) 20%, var(--color-surface));
    }

    .modal-footer :global(button.danger:active:not(:disabled)) {
        box-shadow: inset 0 0 0 1px var(--color-danger);
    }

    :global(:root[data-scheme='dark']) .modal-footer :global(button.danger) {
        background-color: color-mix(in srgb, var(--color-danger) 24%, var(--color-surface));
        color: color-mix(in srgb, var(--color-danger) 50%, var(--color-text));
    }

    :global(:root[data-scheme='dark']) .modal-footer :global(button.danger:hover:not(:disabled)),
    :global(:root[data-scheme='dark']) .modal-footer :global(button.danger:active:not(:disabled)) {
        background-color: color-mix(in srgb, var(--color-danger) 32%, var(--color-surface));
    }

    /* Imprimable is black and white: washes would barely show on paper, so the destructive
       action is drawn in outline, bold and underlined instead. */
    :global(:root[data-theme='print']) .modal-footer :global(button.danger),
    :global(:root[data-theme='print']) .modal-footer :global(button.danger:hover:not(:disabled)),
    :global(:root[data-theme='print']) .modal-footer :global(button.danger:active:not(:disabled)) {
        background-color: var(--color-surface);
        color: var(--color-danger);
        box-shadow: none;
        border-width: 2px;
        font-weight: 700;
        text-decoration: underline;
    }

    .modal-close {
        position: absolute;
        top: 2px;
        right: 8px;
        padding: 0 4px;
        border: none;
        background: none;
        font-size: var(--font-size-dialog-close);
        font-weight: bold;
        line-height: 1;
        color: var(--color-text-muted);
        cursor: pointer;
        z-index: 10;
    }

    .modal-close:hover {
        color: var(--color-text);
    }
</style>
