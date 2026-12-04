/**
 * HelpModal.escaping.test.js
 *
 * D.15: the About tab splices `applicationVersion` (metaStore) and `databaseVersion`
 * (GetDatabaseVersion()) into the help corpus's raw HTML before rendering it via
 * {@html}. Both are trusted today, but the interpolation itself must not become an
 * XSS hole if either value is ever attacker-influenced (e.g. a corrupted .db file
 * feeding databaseVersion). This guards that the values are HTML-escaped: a version
 * string containing markup renders as inert text, never as a live element/attribute.
 */

import { must } from './helpers/must.js';
import { stubHelpFetch } from './helpers/helpBundles.js';
import { test, expect, vi, afterEach, beforeEach } from 'vitest';
import { render, screen, cleanup } from '@testing-library/svelte';
import { tick } from 'svelte';

vi.mock('../../wailsjs/go/database/Database', () => ({
    GetDatabaseVersion: vi.fn(() => Promise.resolve('<img src=x onerror=alert(1)>'))
}));

import { metaStore } from '../stores/metaStore.js';
import HelpModal from '../components/HelpModal.svelte';

beforeEach(() => stubHelpFetch(vi));

afterEach(() => {
    cleanup();
    metaStore.set({ applicationVersion: '0.35.0' });
});

test('malicious databaseVersion/applicationVersion render as inert text in the About tab', async () => {
    metaStore.set({ applicationVersion: '<script>window.__pwned = true</script>' });

    render(HelpModal, { visible: true, onClose: () => {} });
    await tick();
    // GetDatabaseVersion() resolves asynchronously in onMount.
    await tick();
    await tick();

    // The help bundles load on demand: a spinner stands in until they land.
    await vi.waitFor(() => expect(screen.queryByTestId('help-loading')).toBeNull());

    screen.getByRole('button', { name: /about/i }).click();
    await tick();

    // No live <img> or <script> reached the DOM — the corpus's own markup
    // (the enclosing <p> tags) still rendered as real HTML, but the interpolated
    // values did not.
    expect(document.querySelector('.tab-content img')).toBeNull();
    expect(document.querySelector('.tab-content script')).toBeNull();
    expect(Reflect.get(window, '__pwned')).toBeUndefined();

    // The escaped source text is still visible to the user, just as text, not markup.
    expect(must(document.querySelector('.tab-content')).textContent).toContain('<img src=x onerror=alert(1)>');
    expect(must(document.querySelector('.tab-content')).textContent).toContain('<script>window.__pwned = true</script>');
});

test('the manual renders once the on-demand bundles have loaded', async () => {
    const { container } = render(HelpModal, { visible: true, onClose: () => {} });
    await vi.waitFor(() => expect(screen.queryByTestId('help-loading')).toBeNull());
    expect(container.ownerDocument.querySelector('.tab-content')?.textContent?.length).toBeGreaterThan(100);
});
