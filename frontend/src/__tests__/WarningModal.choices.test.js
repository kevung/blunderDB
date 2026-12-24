/**
 * WarningModal.choices.test.js
 *
 * A confirmation with several answers: Enter answers with the focused button,
 * and the primary one holds the focus on open.
 */
import { must } from './helpers/must.js';
import { describe, test, expect, vi, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import WarningModal from '../components/WarningModal.svelte';

const CHOICES = [
    { value: 'open', label: 'Open' },
    { value: 'merge', label: 'Merge', primary: true }
];

function mount() {
    const onChoose = vi.fn();
    const onClose = vi.fn();
    const { container } = render(WarningModal, { visible: true, mode: 'confirm', message: 'Drop', choices: CHOICES, onChoose, onClose });
    return { container, onChoose, onClose };
}

describe('WarningModal with choices — Enter', () => {
    afterEach(() => cleanup());

    test('answers with the primary choice, focused on open', async () => {
        const { container, onChoose } = mount();
        const primary = container.querySelector('[data-testid="choice-merge"]');
        await vi.waitFor(() => expect(document.activeElement).toBe(primary));
        await fireEvent.keyDown(must(document.activeElement), { key: 'Enter' });
        expect(onChoose).toHaveBeenCalledExactlyOnceWith('merge');
    });

    test('on Cancel, cancels', async () => {
        const { container, onChoose, onClose } = mount();
        const cancel = [...container.querySelectorAll('.modal-footer button')].find((b) => !(/** @type {HTMLElement} */ (b).dataset.testid));
        /** @type {HTMLElement} */ (must(cancel)).focus();
        await fireEvent.keyDown(must(cancel), { key: 'Enter' });
        expect(onClose).toHaveBeenCalledOnce();
        expect(onChoose).not.toHaveBeenCalled();
    });

    test('on another choice, answers with it', async () => {
        const { container, onChoose } = mount();
        const open = container.querySelector('[data-testid="choice-open"]');
        /** @type {HTMLElement} */ (must(open)).focus();
        await fireEvent.keyDown(must(open), { key: 'Enter' });
        expect(onChoose).toHaveBeenCalledExactlyOnceWith('open');
    });
});

describe('WarningModal — a destructive confirmation nobody aimed at', () => {
    afterEach(() => cleanup());

    function mountDelete() {
        const behind = document.createElement('button');
        document.body.appendChild(behind);
        const onConfirm = vi.fn();
        const { container } = render(WarningModal, { visible: true, mode: 'confirm', message: 'Delete?', onConfirm, onClose: vi.fn() });
        return { container, onConfirm, behind };
    }

    test.each(['body', 'a control behind'])('Enter with the focus on %s only brings the focus back', async (where) => {
        const { container, onConfirm, behind } = mountDelete();
        if (where === 'body') /** @type {HTMLElement} */ (must(document.activeElement)).blur();
        else behind.focus();
        // false: prevented, so the control behind is not activated either.
        expect(await fireEvent.keyDown(must(document.activeElement), { key: 'Enter' })).toBe(false);
        expect(onConfirm).not.toHaveBeenCalled();
        expect(document.activeElement).toBe(container.querySelector('[role="dialog"]'));
        behind.remove();
    });

    test('Enter held down since the button that opened it does not confirm; a new press does', async () => {
        const { onConfirm, behind } = mountDelete();
        await fireEvent.keyDown(must(document.activeElement), { key: 'Enter', repeat: true });
        expect(onConfirm).not.toHaveBeenCalled();
        await fireEvent.keyDown(must(document.activeElement), { key: 'Enter' });
        expect(onConfirm).toHaveBeenCalledOnce();
        behind.remove();
    });
});
