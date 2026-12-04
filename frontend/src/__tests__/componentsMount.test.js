/**
 * componentsMount.test.js
 *
 * Mounts every component no other test reaches (directly or through a parent) with its minimal
 * props and the Wails bindings mocked. A component that throws at mount (a prop renamed, a store
 * read before init, a binding called without a mock) fails here instead of at the first user click.
 */

import { describe, test, expect, vi, afterEach } from 'vitest';
import { render, cleanup } from '@testing-library/svelte';
import { createRawSnippet } from 'svelte';

vi.mock('../../wailsjs/go/database/Database.js', async () => {
    const { createDatabaseMock } = await import('../__mocks__/wails.js');
    return createDatabaseMock();
});
// The other bindings are stubbed name by name from the real module (an App mount calls the runtime).
const stubAll = vi.hoisted(
    () => async (/** @type {() => Promise<object>} */ orig) =>
        Object.fromEntries(Object.keys(await orig()).map((k) => [k, k.startsWith('Events') ? vi.fn(() => () => {}) : vi.fn().mockResolvedValue(undefined)]))
);

vi.mock('../../wailsjs/go/gui/App.js', (orig) => stubAll(orig));
vi.mock('../../wailsjs/go/main/Config.js', (orig) => stubAll(orig));
vi.mock('../../wailsjs/runtime/runtime.js', (orig) => stubAll(orig));

// Evaluated first so the factory above, not a component, is what pulls wails.js in (it imports the
// module being mocked).
import '../../wailsjs/go/database/Database.js';
import BoardSituationBanner from '../components/BoardSituationBanner.svelte';
import ElsewherePanel from '../components/ElsewherePanel.svelte';
import GoToPositionModal from '../components/GoToPositionModal.svelte';
import LogModal from '../components/LogModal.svelte';
import MetadataPanel from '../components/MetadataPanel.svelte';
import SplitArea from '../components/SplitArea.svelte';
import SplitPaneHeader from '../components/SplitPaneHeader.svelte';
import SplitViewer from '../components/SplitViewer.svelte';
import StudyQueueBar from '../components/StudyQueueBar.svelte';
import TagsModal from '../components/TagsModal.svelte';
import DirectionFullscreenToggle from '../components/direction/DirectionFullscreenToggle.svelte';
import WebApp from '../web/WebApp.svelte';
import App from '../App.svelte';

const noop = () => {};

// jsdom has no ResizeObserver; the split panes measure themselves with one.
vi.stubGlobal(
    'ResizeObserver',
    class {
        observe() {}
        unobserve() {}
        disconnect() {}
    }
);

// Shown only once the app state calls for them: an idle mount draws nothing, and must not throw.
const IDLE_EMPTY = new Set(['BoardSituationBanner', 'StudyQueueBar', 'DirectionFullscreenToggle']);

/** @type {[string, any, Record<string, any>][]} */
const TABLE = [
    ['BoardSituationBanner', BoardSituationBanner, {}],
    ['ElsewherePanel', ElsewherePanel, {}],
    ['GoToPositionModal', GoToPositionModal, { visible: true, onClose: noop }],
    ['LogModal', LogModal, { visible: true, onClose: noop }],
    ['MetadataPanel', MetadataPanel, {}],
    ['SplitArea', SplitArea, { children: createRawSnippet(() => ({ render: () => '<p>content</p>' })) }],
    ['SplitPaneHeader', SplitPaneHeader, { name: 'A', count: 3 }],
    ['SplitViewer', SplitViewer, { group: 1, side: 'left', name: 'A' }],
    ['StudyQueueBar', StudyQueueBar, {}],
    ['TagsModal', TagsModal, { visible: true, onClose: noop }],
    ['DirectionFullscreenToggle', DirectionFullscreenToggle, {}],
    ['WebApp', WebApp, {}],
    ['App', App, {}]
];

describe('components no other test mounts', () => {
    afterEach(cleanup);

    test.each(TABLE)('%s mounts and renders', async (name, Component, props) => {
        const { container } = render(Component, { props });
        await Promise.resolve();
        // Modals render into the body, outside the container: count what sits under the body.
        if (!IDLE_EMPTY.has(name)) expect(document.body.querySelectorAll('*').length).toBeGreaterThan(1);
        expect(container.isConnected).toBe(true);
    });
});
