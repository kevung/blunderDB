/**
 * ModalHost.svelte owns the application-level modals App.svelte used to list
 * inline. Each modal keeps its own Escape / focus-trap handling; this test
 * mounts the host alone and, for every modal id, checks that opening it shows
 * one dialog and that Escape closes it — the wiring the move could have
 * broken (a lost onClose, a table id not matching its MODAL key).
 */
import { must } from './helpers/must.js';
import { describe, test, expect, beforeEach, afterEach, vi } from 'vitest';
import { render, cleanup, fireEvent, waitFor } from '@testing-library/svelte';
import { get } from 'svelte/store';
import { tick } from 'svelte';

// ConfigModal subscribes to a Wails event at init and the other modals call
// bound Go methods on mount; the generated bindings resolve `window.go` /
// `window.runtime` at call time, so stub both rather than each module.
vi.mock('../../wailsjs/runtime/runtime.js', () => ({
    EventsOn: () => () => {},
    EventsOff: () => {},
    WindowSetTitle: () => {},
    Quit: () => {},
    ClipboardGetText: () => Promise.resolve('')
}));
// window.go.<ns>.<struct>.<Method>() → Promise<null>, whatever the depth.
function goStub() {
    return new Proxy(() => Promise.resolve(null), { get: (_t, key) => (key === 'then' ? undefined : goStub()) });
}

import ModalHost from '../components/ModalHost.svelte';
import { activeModal, MODAL, openModal } from '../stores/uiStore.js';
import { confirmModalStore, confirmAction } from '../services/confirmService.js';
import { fileImportModeStore, fileImportReportStore, showFileImportModalStore } from '../stores/importModalStore.js';
import { domain } from '../../wailsjs/go/models.js';

beforeEach(() => {
    window.go = goStub();
    // HelpModal fades in; jsdom has no Web Animations API.
    if (typeof Element.prototype.animate !== 'function') {
        Object.defineProperty(Element.prototype, 'animate', {
            configurable: true,
            value: () => {
                const anim = { cancel() {}, finished: Promise.resolve(), onfinish: /** @type {(() => void) | null} */ (null) };
                setTimeout(() => anim.onfinish?.(), 0);
                return anim;
            }
        });
    }
    activeModal.set(null);
});

afterEach(() => {
    cleanup();
    activeModal.set(null);
    confirmModalStore.set(null);
});

function dialogs(/** @type {Element} */ container) {
    return container.querySelectorAll('[role="dialog"]');
}

/** Send Escape where the modal listens: a focused field, else the overlay (bubbles to window). */
async function pressEscape(/** @type {Element} */ container) {
    const overlay = must(container.querySelector('[role="dialog"]'));
    const focused = document.activeElement;
    const target = focused && overlay.contains(focused) ? focused : overlay.querySelector('input, button') || overlay;
    await fireEvent.keyDown(target, { key: 'Escape' });
    await tick();
}

// COMMAND is the status-bar command line, not a dialog; every other id opens
// one modal of the host.
const DIALOG_MODALS = Object.values(MODAL).filter((id) => id !== MODAL.COMMAND);

describe('ModalHost', () => {
    test('nothing is shown while no modal is active', () => {
        const { container } = render(ModalHost);
        expect(dialogs(container).length).toBe(0);
    });

    test.each(DIALOG_MODALS)('%s opens one dialog and Escape closes it', async (id) => {
        const { container } = render(ModalHost);
        openModal(id);
        // Opening is what fetches a modal's chunk (lazyComponents.js): it shows once loaded.
        await waitFor(() => expect(dialogs(container).length, `${id} should show exactly one dialog`).toBe(1), { timeout: 5000 });

        await pressEscape(container);
        expect(get(activeModal), `${id} should close on Escape`).toBeNull();
        // HelpModal fades out, so the element may outlive the state by a frame.
        await waitFor(() => expect(dialogs(container).length).toBe(0));
    });

    test('the confirm dialog is driven by confirmModalStore, not activeModal', async () => {
        const { container } = render(ModalHost);
        const answer = confirmAction('Sure?', { confirmLabel: 'Yes', cancelLabel: 'No' });
        await tick();
        expect(get(activeModal)).toBeNull();
        expect(dialogs(container).length).toBe(1);
        await pressEscape(container);
        expect(dialogs(container).length).toBe(0);
        await expect(answer).resolves.toBe(false);
    });

    // ImportReport answers with the batch, its counts one level down: the class generated from
    // the Go struct, not a hand-written object, so the shape here is the one the binding gives.
    test('the end of an import shows the counts of the batch', async () => {
        fileImportReportStore.set(
            domain.ImportBatch.createFrom({ id: 7, source: '/c/a.xg', format: 'xg', report: { matchesImported: 1, positionsSaved: 42, positionsWithoutAnalysis: 5, decisions: 30, pr: 6.5 } })
        );
        fileImportModeStore.set('completed');
        showFileImportModalStore.set(true);
        const { container } = render(ModalHost);
        try {
            const report = await waitFor(() => must(container.querySelector('.report')));
            expect(must(report.querySelector('.report-value')).textContent).toBe('42');
            expect(report.textContent).toContain('6.50');
            const actions = [...report.querySelectorAll('.report-action')].map((b) => b.textContent);
            expect(actions).toContain('Analyse now');
        } finally {
            showFileImportModalStore.set(false);
            fileImportModeStore.set('idle');
            fileImportReportStore.set(null);
        }
    });
});
