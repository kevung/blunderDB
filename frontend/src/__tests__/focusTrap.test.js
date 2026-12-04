/**
 * focusTrap.js is a plain Svelte action (no component): it focuses the first
 * focusable element inside the node on mount, wraps Tab/Shift+Tab at the
 * edges, and restores focus to whatever was focused before on destroy. These
 * tests exercise it directly against a jsdom DOM tree, no component render
 * needed.
 */
import { must } from './helpers/must.js';
import { describe, test, expect, afterEach } from 'vitest';
import { trapFocus } from '../utils/focusTrap.js';

function keydown(/** @type {HTMLElement} */ target, /** @type {string} */ key, opts = {}) {
    const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...opts });
    target.dispatchEvent(event);
    return event;
}

/** @type {HTMLElement | null} */
let container;

afterEach(() => {
    if (container) {
        container.remove();
        container = null;
    }
});

describe('trapFocus', () => {
    test('focuses the first focusable element on mount', () => {
        container = document.createElement('div');
        container.innerHTML = `
            <span>not focusable</span>
            <button id="first">First</button>
            <button id="second">Second</button>
        `;
        document.body.appendChild(container);

        trapFocus(container);

        expect(must(document.activeElement).id).toBe('first');
    });

    test('does nothing on mount when there is no focusable element', () => {
        container = document.createElement('div');
        container.innerHTML = `<span>nothing focusable here</span>`;
        document.body.appendChild(container);

        const previousActive = document.activeElement;
        trapFocus(container);

        expect(document.activeElement).toBe(previousActive);
    });

    test('focuses the node itself when it carries a tabindex and holds nothing focusable', () => {
        container = document.createElement('div');
        container.setAttribute('tabindex', '-1');
        container.innerHTML = `<table><tr><td>1.0</td></tr></table>`;
        document.body.appendChild(container);

        trapFocus(container);

        expect(document.activeElement).toBe(container);
    });

    test('Tab on the last element wraps focus to the first', () => {
        container = document.createElement('div');
        container.innerHTML = `
            <button id="first">First</button>
            <button id="middle">Middle</button>
            <button id="last">Last</button>
        `;
        document.body.appendChild(container);
        trapFocus(container);

        must(document.getElementById('last')).focus();
        const event = keydown(container, 'Tab');

        expect(must(document.activeElement).id).toBe('first');
        expect(event.defaultPrevented).toBe(true);
    });

    test('Shift+Tab on the first element wraps focus to the last', () => {
        container = document.createElement('div');
        container.innerHTML = `
            <button id="first">First</button>
            <button id="middle">Middle</button>
            <button id="last">Last</button>
        `;
        document.body.appendChild(container);
        trapFocus(container);

        must(document.getElementById('first')).focus();
        const event = keydown(container, 'Tab', { shiftKey: true });

        expect(must(document.activeElement).id).toBe('last');
        expect(event.defaultPrevented).toBe(true);
    });

    test('Tab in the middle of the trap is left alone (no wrap)', () => {
        container = document.createElement('div');
        container.innerHTML = `
            <button id="first">First</button>
            <button id="middle">Middle</button>
            <button id="last">Last</button>
        `;
        document.body.appendChild(container);
        trapFocus(container);

        must(document.getElementById('middle')).focus();
        const event = keydown(container, 'Tab');

        // Only the browser's native focus advancement would move focus here
        // (jsdom doesn't implement that); what matters is the handler does
        // NOT hijack this key.
        expect(event.defaultPrevented).toBe(false);
    });

    test('non-Tab keys are ignored', () => {
        container = document.createElement('div');
        container.innerHTML = `<button id="first">First</button><button id="last">Last</button>`;
        document.body.appendChild(container);
        trapFocus(container);

        must(document.getElementById('last')).focus();
        const event = keydown(container, 'Enter');

        expect(event.defaultPrevented).toBe(false);
        expect(must(document.activeElement).id).toBe('last');
    });

    test('disabled inputs and negative tabindex are excluded from the focusable set', () => {
        container = document.createElement('div');
        container.innerHTML = `
            <button id="first">First</button>
            <input id="disabled-input" disabled />
            <div id="not-focusable" tabindex="-1">skip me</div>
            <button id="last">Last</button>
        `;
        document.body.appendChild(container);
        trapFocus(container);

        must(document.getElementById('last')).focus();
        keydown(container, 'Tab');

        expect(must(document.activeElement).id).toBe('first');
    });

    test('destroy restores focus to the previously focused element', () => {
        const outsideButton = document.createElement('button');
        outsideButton.id = 'outside';
        document.body.appendChild(outsideButton);
        outsideButton.focus();
        expect(must(document.activeElement).id).toBe('outside');

        container = document.createElement('div');
        container.innerHTML = `<button id="inside">Inside</button>`;
        document.body.appendChild(container);

        const action = trapFocus(container);
        expect(must(document.activeElement).id).toBe('inside');

        action.destroy();
        expect(must(document.activeElement).id).toBe('outside');

        outsideButton.remove();
    });

    test('a hidden (display:none) match is excluded from the focusable set (#204)', () => {
        container = document.createElement('div');
        container.innerHTML = `
            <button id="first">First</button>
            <button id="hidden" style="display: none">Hidden</button>
            <button id="last">Last</button>
        `;
        document.body.appendChild(container);
        trapFocus(container);

        // Initial focus skips the hidden button.
        expect(must(document.activeElement).id).toBe('first');

        must(document.getElementById('last')).focus();
        keydown(container, 'Tab');
        expect(must(document.activeElement).id).toBe('first');

        must(document.getElementById('first')).focus();
        keydown(container, 'Tab', { shiftKey: true });
        expect(must(document.activeElement).id).toBe('last');
    });

    test("a match inside a display:none ancestor is excluded even though its own computed display is not 'none' (#204)", () => {
        container = document.createElement('div');
        container.innerHTML = `
            <button id="first">First</button>
            <div id="hidden-section" style="display: none"><button id="in-hidden">In hidden section</button></div>
            <button id="last">Last</button>
        `;
        document.body.appendChild(container);
        trapFocus(container);

        must(document.getElementById('last')).focus();
        keydown(container, 'Tab');
        expect(must(document.activeElement).id).toBe('first');
    });

    test('destroy removes the keydown listener', () => {
        container = document.createElement('div');
        container.innerHTML = `<button id="first">First</button><button id="last">Last</button>`;
        document.body.appendChild(container);

        const action = trapFocus(container);
        action.destroy();

        must(document.getElementById('last')).focus();
        const event = keydown(container, 'Tab');

        // After destroy, the trap must no longer intercept Tab.
        expect(event.defaultPrevented).toBe(false);
    });
});
