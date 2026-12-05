// @ts-nocheck — doublures de test : les signatures typées (Wails, stores) exigent des objets complets.
/**
 * HelpModal: every language's bundle, and a bundle that fails to load.
 */
import { test, expect, vi } from 'vitest';
import { get } from 'svelte/store';
import { stubHelpFetch } from './helpers/helpBundles.js';
import { LOCALES } from '../i18n/index.js';

vi.mock('../../wailsjs/go/main/Config.js', () => ({ SaveLanguage: vi.fn() }));

/**
 * The help opens in every language: each compressed bundle is fetched, inflated and
 * exposes its four tabs through the `help` store.
 */
test.each(LOCALES)('the %s help bundle loads and fills every tab', async (lang) => {
    vi.resetModules();
    stubHelpFetch(vi);
    const { loadHelpFor, help } = await import('../i18n/help/index.js');
    const { setLanguage } = await import('../i18n');
    await setLanguage(lang);
    await loadHelpFor(lang);
    const h = get(help);
    expect(h.failed).toBe(false);
    expect(h.ready).toBe(true);
    for (const tab of ['manual', 'shortcuts', 'commands', 'about']) {
        expect(/** @type {any} */ (h)[tab].length, `${lang}/${tab}`).toBeGreaterThan(100);
    }
});

// @ts-nocheck — doublures de test : les signatures typées (Wails, stores) exigent des objets complets.
/**
 * A help bundle that fails to load falls back on English; when English fails too the modal says so
 * instead of spinning forever. Neither rejects.
 */
test('loadHelpFor never rejects and falls back', async () => {
    vi.resetModules();
    stubHelpFetch(vi, { fail: ['de'] });
    const { loadHelpFor, help } = await import('../i18n/help/index.js');
    const { setLanguage } = await import('../i18n');
    await setLanguage('de');
    await expect(loadHelpFor('de')).resolves.toBeUndefined();
    const h = get(help);
    expect(h.ready).toBe(true);
    expect(h.failed).toBe(false);
    expect(h.manual.length).toBeGreaterThan(100);
});

test('when English cannot load either, help.failed is set', async () => {
    vi.resetModules();
    stubHelpFetch(vi, { fail: ['en'] });
    const { loadHelpFor, help } = await import('../i18n/help/index.js');
    await expect(loadHelpFor('en')).resolves.toBeUndefined();
    expect(get(help).failed).toBe(true);
    expect(get(help).ready).toBe(false);
});
