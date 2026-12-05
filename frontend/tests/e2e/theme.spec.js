/**
 * Le thème atteint tout ce qui se peint : la racine déclare son schéma de couleur (les contrôles
 * natifs ne savent qu'une page est sombre que par `color-scheme`), le texte hérite de l'encre du
 * thème, une modale prend sa surface, le bouton principal reste lisible et repérable, et la chrome
 * (barres, en-tête de partie, panneau Recherche) ne garde aucun fond clair littéral. Les tests
 * unitaires ne calculent pas de style : rien d'autre ne voit ces défauts.
 *
 * Les valeurs attendues sont lues dans themes.js, pas recopiées.
 */

import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { showcaseGalleryMock } from './helpers/showcase.js';
import { THEMES } from '../../src/utils/themes.js';

/** @param {string} hex `#rrggbb` → la forme que rend getComputedStyle. */
const rgb = (hex) => `rgb(${[1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)).join(', ')})`;

const colorScheme = (page) => page.evaluate(() => getComputedStyle(document.documentElement).colorScheme);

/**
 * Luminance relative WCAG d'une couleur calculée : `rgb(…)`, `rgba(…)` ou
 * `color(srgb …)` — la forme que rend un `color-mix`.
 * @param {string} css
 */
function luminance(css) {
    const nums = css.match(/-?\d+(\.\d+)?(e-?\d+)?/g).map(Number);
    const channels = css.startsWith('color(') ? nums.slice(0, 3) : nums.slice(0, 3).map((c) => c / 255);
    const [r, g, b] = channels.map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

const contrast = (a, b) => {
    const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
    return (hi + 0.05) / (lo + 0.05);
};

const paint = (locator) =>
    locator.evaluate((el) => {
        const cs = getComputedStyle(el);
        return { bg: cs.backgroundColor, ink: cs.color, border: cs.borderTopColor };
    });

async function checkPrimary(page, scheme) {
    const primary = page.locator('.modal-footer button.primary');
    const neutral = page.locator('.modal-footer button:not(.primary)');
    await page.mouse.move(0, 0);

    // Les boutons ont une transition de 0,2 s : on attend qu'elle soit finie.
    await expect.poll(async () => contrast((await paint(primary)).ink, (await paint(primary)).bg)).toBeGreaterThanOrEqual(4.5);
    const rest = await paint(primary);
    const other = await paint(neutral);
    expect(rest.bg !== other.bg || rest.border !== other.border, 'le bouton principal se confond avec le neutre').toBe(true);
    if (scheme === 'dark') expect(luminance(rest.bg), 'fond clair sous un schéma sombre').toBeLessThan(0.2);

    await primary.hover();
    await expect.poll(async () => (await paint(primary)).bg).not.toBe(rest.bg);
    await page.waitForTimeout(250);
    const hover = await paint(primary);
    expect(contrast(hover.ink, hover.bg), 'survol').toBeGreaterThanOrEqual(4.5);

    await page.mouse.down();
    await page.waitForTimeout(250);
    const pressed = await paint(primary);
    await page.mouse.up();
    expect(contrast(pressed.ink, pressed.bg), 'appui').toBeGreaterThanOrEqual(4.5);
}

for (const [theme, { scheme }] of Object.entries(THEMES)) {
    test(`le thème ${theme} : schéma ${scheme}, encre, modale et bouton principal`, async ({ page }) => {
        await installWailsMock(page, openLibraryMock({ config: { GetTheme: theme } }));
        await page.goto('/');
        await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
        await expect(page.locator('html')).toHaveAttribute('data-scheme', scheme);
        await expect.poll(() => colorScheme(page)).toBe(scheme);

        const named = theme === 'light' || theme === 'dark';
        if (named) await expect(page.locator('body')).toHaveCSS('color', rgb(THEMES[theme].ui['--color-text']));

        if (theme === 'dark') {
            // Ce que le schéma change réellement : un bouton que rien ne style prend la couleur
            // de bouton du moteur, sombre sous un schéma sombre.
            const native = await page.evaluate(() => {
                const button = document.createElement('button');
                button.textContent = 'probe';
                document.body.appendChild(button);
                const [r, g, b] = getComputedStyle(button)
                    .backgroundColor.match(/\d+(\.\d+)?/g)
                    .map(Number);
                button.remove();
                return (0.2126 * r + 0.7152 * g + 0.0722 * b) / 255;
            });
            expect(native).toBeLessThan(0.5);
        }

        await page.locator('button[aria-label="Go To Position"]').click();
        const box = page.locator('.modal-box');
        await expect(box).toBeVisible();
        if (named) {
            await expect(box).toHaveCSS('background-color', rgb(THEMES[theme].ui['--color-surface']));
            await expect(box).toHaveCSS('color', rgb(THEMES[theme].ui['--color-text']));
        }
        await checkPrimary(page, scheme);
    });
}

for (const preference of ['light', 'dark']) {
    test(`le thème système suit un bureau ${preference}, et son changement en cours de session`, async ({ page }) => {
        await page.emulateMedia({ colorScheme: preference });
        await installWailsMock(page, openLibraryMock({ config: { GetTheme: 'system' } }));
        await page.goto('/');
        await expect(page.locator('html')).toHaveAttribute('data-theme', preference);
        await expect.poll(() => colorScheme(page)).toBe(preference);

        const other = preference === 'light' ? 'dark' : 'light';
        await page.emulateMedia({ colorScheme: other });
        await expect(page.locator('html')).toHaveAttribute('data-theme', other);
        await expect.poll(() => colorScheme(page)).toBe(other);

        // Le bouton principal suit le schéma que le bureau impose à cet instant.
        await page.locator('button[aria-label="Go To Position"]').click();
        await expect(page.locator('.modal-box')).toBeVisible();
        await checkPrimary(page, other);
    });
}

for (const theme of ['light', 'dark']) {
    test(`barres, en-tête de partie et libellés de recherche prennent les jetons du thème ${theme}`, async ({ page }) => {
        test.setTimeout(30000);
        const mock = showcaseGalleryMock();
        await installWailsMock(page, { ...mock, config: { ...(mock.config || {}), GetTheme: theme } });
        await page.goto('/');
        await expect(page.locator('html')).toHaveAttribute('data-theme', theme);

        const ui = THEMES[theme].ui;
        const surface = rgb(ui['--color-surface']);
        const surfaceAlt = rgb(ui['--color-surface-alt']);
        const text = rgb(ui['--color-text']);
        const muted = rgb(ui['--color-text-muted']);

        // Barre d'état.
        const statusBar = page.getByTestId('status-bar');
        await expect(statusBar).toContainText('30 / 30');
        await expect(statusBar).toHaveCSS('background-color', surfaceAlt);
        await expect(page.getByTestId('status-bar-message')).toHaveCSS('color', muted);

        // Barre d'outils : ses boutons sont des <button>, qui n'héritent pas l'encre.
        const toolbar = page.getByTestId('toolbar');
        await expect(toolbar).toHaveCSS('background-color', surfaceAlt);
        await expect(toolbar.locator('button').first()).toHaveCSS('color', text);

        // En-tête de partie.
        const infoBar = page.getByTestId('match-info-bar');
        await expect(infoBar).toBeVisible();
        await expect(infoBar).toHaveCSS('background-color', surfaceAlt);
        await expect(infoBar).toHaveCSS('color', muted);
        const names = infoBar.locator('.name');
        await expect(names.first()).toBeVisible();
        for (const name of await names.all()) await expect(name).toHaveCSS('color', text);

        // Barre d'onglets du panneau inférieur.
        const tabBar = page.locator('.tab-bar');
        await expect(tabBar).toHaveCSS('background-color', surfaceAlt);
        const searchTab = page.getByTestId('tab-search');
        await expect(searchTab).not.toHaveClass(/active/);
        await expect(searchTab).toHaveCSS('color', muted);

        // Panneau Recherche et ses libellés.
        await searchTab.click();
        await expect(searchTab).toHaveClass(/active/);
        await expect(searchTab).toHaveCSS('background-color', surface);
        const searchPanel = page.locator('.search-panel');
        await expect(searchPanel).toBeVisible();
        await expect(searchPanel).toHaveCSS('background-color', surface);
        const labels = searchPanel.locator('.filter-label');
        await expect(labels.first()).toBeVisible();
        await expect(labels.first()).toHaveCSS('color', text);
        await expect(searchPanel.locator('.group-header').first()).toHaveCSS('color', muted);
    });
}
