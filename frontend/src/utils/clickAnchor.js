// A first click may open a detail pane and reflow its list: the second click of
// a double-click then lands elsewhere, on another row or outside the list. The
// gesture belongs to the row the first click aimed at, so a follow-up click
// (`detail` >= 2: same spot, within the system delay) that misses that row is
// taken from whatever it hit and replayed on the row.

/** @type {(() => void) | null} */
let release = null;

/**
 * Call from a row's click handler. A click that is itself a follow-up is ignored.
 *
 * @param {MouseEvent} event the row's click
 * @param {{ click?: (event: MouseEvent) => void, dblclick: (event: MouseEvent) => void }} replay
 */
export function anchorClick(event, replay) {
    if (event.detail > 1) return;
    release?.();
    const row = /** @type {HTMLElement} */ (event.currentTarget);
    /** @param {Event} e */
    const redirect = (e) => {
        const mouse = /** @type {MouseEvent} */ (e);
        // Any new gesture ends this one.
        if (mouse.detail <= 1) {
            if (e.type === 'mousedown') release?.();
            return;
        }
        if (row.contains(/** @type {Node} */ (e.target))) return;
        e.stopPropagation();
        // On mousedown: keeps the focus on the list.
        e.preventDefault();
        if (e.type === 'click') replay.click?.(mouse);
        if (e.type === 'dblclick') replay.dblclick(mouse);
    };
    const types = ['mousedown', 'click', 'dblclick'];
    for (const type of types) window.addEventListener(type, redirect, true);
    release = () => {
        for (const type of types) window.removeEventListener(type, redirect, true);
        release = null;
    };
}
