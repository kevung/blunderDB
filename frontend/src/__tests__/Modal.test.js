/**
 * Modal.test.js
 *
 * Modal.svelte is the overlay + box every modal is built on. These tests pin the
 * behaviour the thirteen modals used to each implement for themselves: the focus
 * lands inside on open and goes back where it was on close, Tab is trapped,
 * Escape closes through one handler that stops the event dead (the global
 * dispatcher must never see it), a click on the backdrop closes only when asked,
 * and the dialog is named by its title.
 */
import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';

import { registerKeys } from '../services/keyDispatch.js';
import ModalFixture from './fixtures/ModalFixture.svelte';

/** @type {HTMLButtonElement} */
let outside;

beforeEach(() => {
    outside = document.createElement('button');
    outside.id = 'outside';
    document.body.appendChild(outside);
    outside.focus();
});

afterEach(() => {
    cleanup();
    outside.remove();
});

function tab(/** @type {Element | null} */ target, shiftKey = false) {
    const event = new KeyboardEvent('keydown', { key: 'Tab', shiftKey, bubbles: true, cancelable: true });
    must(target).dispatchEvent(event);
    return event;
}

describe('Modal — focus', () => {
    test('is a dialog named by its title, and takes the focus on its first control', async () => {
        const { container } = render(ModalFixture, { props: { open: true } });
        await tick();

        const dialog = container.querySelector('[role="dialog"]');
        expect(must(dialog).getAttribute('aria-modal')).toBe('true');
        const title = container.querySelector('.modal-title');
        expect(must(dialog).getAttribute('aria-labelledby')).toBe(must(title).id);
        expect(must(title).textContent).toBe('A title');
        expect(document.activeElement).toBe(container.querySelector('#first'));
    });

    test('falls back to aria-label when there is no title', () => {
        const { container } = render(ModalFixture, { props: { open: true, withTitle: false, label: 'Plain' } });
        const dialog = container.querySelector('[role="dialog"]');
        expect(must(dialog).getAttribute('aria-label')).toBe('Plain');
        expect(must(dialog).hasAttribute('aria-labelledby')).toBe(false);
    });

    test('Tab wraps inside the box, the close cross last', async () => {
        const { container } = render(ModalFixture, { props: { open: true } });
        await tick();
        const first = container.querySelector('#first');
        const cross = container.querySelector('.modal-close');

        /** @type {HTMLElement} */ (must(cross)).focus();
        expect(tab(cross).defaultPrevented).toBe(true);
        expect(document.activeElement).toBe(first);

        expect(tab(first, true).defaultPrevented).toBe(true);
        expect(document.activeElement).toBe(cross);
    });

    test('the dialog itself takes the focus when it holds no control', () => {
        const { container } = render(ModalFixture, { props: { open: true, withControls: false, closeButton: false } });
        expect(document.activeElement).toBe(container.querySelector('[role="dialog"]'));
    });

    test('closing gives the focus back to what had it before', async () => {
        const { rerender } = render(ModalFixture, { props: { open: true } });
        expect(document.activeElement).not.toBe(outside);
        await rerender({ open: false });
        expect(document.activeElement).toBe(outside);
    });
});

describe('Modal — closing', () => {
    test('Escape calls onclose once and stops the event before window', async () => {
        const onclose = vi.fn();
        const seenByWindow = vi.fn();
        window.addEventListener('keydown', seenByWindow);
        const { container } = render(ModalFixture, { props: { open: true, onclose } });

        await fireEvent.keyDown(must(container.querySelector('#first')), { key: 'Escape' });
        expect(onclose).toHaveBeenCalledTimes(1);
        expect(seenByWindow).not.toHaveBeenCalled();
        window.removeEventListener('keydown', seenByWindow);
    });

    test('Escape does nothing when closeOnEscape is off', async () => {
        const onclose = vi.fn();
        const { container } = render(ModalFixture, { props: { open: true, onclose, closeOnEscape: false } });
        await fireEvent.keyDown(must(container.querySelector('[role="dialog"]')), { key: 'Escape' });
        expect(onclose).not.toHaveBeenCalled();
    });

    test('other keys reach the modal through onkeydown', async () => {
        const onkeydown = vi.fn();
        const { container } = render(ModalFixture, { props: { open: true, onkeydown } });
        await fireEvent.keyDown(must(container.querySelector('#first')), { key: 'Enter' });
        expect(onkeydown).toHaveBeenCalledTimes(1);
        expect(onkeydown.mock.calls[0][0].key).toBe('Enter');
    });

    test('the close cross calls onclose', async () => {
        const onclose = vi.fn();
        const { container } = render(ModalFixture, { props: { open: true, onclose } });
        await fireEvent.click(must(container.querySelector('.modal-close')));
        expect(onclose).toHaveBeenCalledTimes(1);
    });

    test('a click on the backdrop closes only with closeOnOverlay, never a click in the box', async () => {
        const onclose = vi.fn();
        const { container, rerender } = render(ModalFixture, { props: { open: true, onclose } });

        const click = async (/** @type {Element} */ el) => {
            await fireEvent.mouseDown(el);
            await fireEvent.mouseUp(el);
            await fireEvent.click(el);
        };
        await click(must(container.querySelector('.modal-scroll')));
        expect(onclose).not.toHaveBeenCalled();

        await rerender({ open: true, onclose, closeOnOverlay: true });
        await click(must(container.querySelector('.modal-box')));
        await click(must(container.querySelector('#first')));
        expect(onclose).not.toHaveBeenCalled();
        await click(must(container.querySelector('.modal-scroll')));
        expect(onclose).toHaveBeenCalledTimes(1);
    });

    test('a drag that starts in the box and ends on the backdrop does not close', async () => {
        const onclose = vi.fn();
        const { container } = render(ModalFixture, { props: { open: true, onclose, closeOnOverlay: true } });
        const scroll = container.querySelector('.modal-scroll');

        await fireEvent.mouseDown(must(container.querySelector('#first')));
        await fireEvent.mouseUp(must(scroll));
        await fireEvent.click(must(scroll));
        expect(onclose).not.toHaveBeenCalled();

        await fireEvent.mouseDown(must(scroll));
        await fireEvent.mouseUp(must(scroll));
        await fireEvent.click(must(scroll));
        expect(onclose).toHaveBeenCalledTimes(1);
    });

    test('renders nothing while closed', () => {
        const { container } = render(ModalFixture, { props: { open: false } });
        expect(container.querySelector('[role="dialog"]')).toBeNull();
    });
});

/**
 * WebKitGTK leaves the focus on <body> once the focused button is disabled or removed; jsdom
 * does so for a removed one only, hence the explicit blur for the disabled one.
 */
describe('Modal — the focus lost by a clicked button', () => {
    /** @type {(() => void)[]} */
    let cleanups = [];
    afterEach(() => {
        for (const c of cleanups) c();
        cleanups = [];
    });

    function openWithShortcuts(/** @type {Record<string, unknown>} */ props = {}) {
        const shortcuts = vi.fn();
        cleanups.push(registerKeys('global', shortcuts));
        const onclose = vi.fn();
        const view = render(ModalFixture, { props: { open: true, onclose, ...props } });
        const button = /** @type {HTMLButtonElement} */ (must(view.container.querySelector('#last')));
        button.focus();
        return { ...view, shortcuts, onclose, button };
    }
    const pressWhereFocusIs = (/** @type {string} */ key) => fireEvent.keyDown(must(document.activeElement), { key });

    test.each([
        ['removed', (/** @type {HTMLButtonElement} */ b) => b.remove()],
        [
            'disabled',
            (/** @type {HTMLButtonElement} */ b) => {
                b.blur();
                b.disabled = true;
            }
        ]
    ])('a button %s: Escape still closes, and nothing behind sees the key', async (_how, lose) => {
        const { shortcuts, onclose, button } = openWithShortcuts();
        lose(button);
        expect(document.activeElement).toBe(document.body);
        await pressWhereFocusIs('Escape');
        expect(onclose).toHaveBeenCalledTimes(1);
        expect(shortcuts).not.toHaveBeenCalled();
    });

    test('another key goes to the modal, which takes the focus back', async () => {
        const onkeydown = vi.fn();
        const { shortcuts, container, button } = openWithShortcuts({ onkeydown });
        button.remove();
        await pressWhereFocusIs('j');
        expect(onkeydown).toHaveBeenCalledTimes(1);
        expect(shortcuts).not.toHaveBeenCalled();
        expect(document.activeElement).toBe(container.querySelector('[role="dialog"]'));
    });

    test('a key pressed inside the modal does not act behind it either', async () => {
        const { shortcuts } = openWithShortcuts();
        await pressWhereFocusIs('j');
        expect(shortcuts).not.toHaveBeenCalled();
    });

    test('of two open modals, the last opened closes; once closed, the shortcuts are back', async () => {
        const first = openWithShortcuts();
        const second = openWithShortcuts();
        second.button.remove();
        await pressWhereFocusIs('Escape');
        expect(second.onclose).toHaveBeenCalledTimes(1);
        expect(first.onclose).not.toHaveBeenCalled();
        await first.rerender({ open: false });
        await second.rerender({ open: false });
        await fireEvent.keyDown(document.body, { key: 'j' });
        expect(second.shortcuts).toHaveBeenCalledTimes(1);
    });
});
