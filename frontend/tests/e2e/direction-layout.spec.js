/**
 * Mise en page de la vue Direction : pleine largeur de la zone, un défilement par onglet dont la
 * position survit au changement d'onglet, cibles d'au moins 40 px pour les onglets.
 *
 * Cibles et visibilité aux échelles réelles : toute commande cliquable mesure au moins 24 px de
 * haut, et rien ne masque le centre de « Lancer » (zoom 150 %, 911×512), des cases de table, ni
 * d'« Enregistrer » des Réglages (1920×1080). La sonde est `elementFromPoint` au centre de la
 * cible : un bouton masqué par le dock ou par un champ y rend un autre élément, là où un clic
 * Playwright ferait défiler jusqu'à lui.
 */
import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { installDirectionEngine, S2_HALL } from './helpers/directionEngine.js';

async function openDirection(page) {
    await page.setViewportSize({ width: 1024, height: 768 });
    await installWailsMock(page, openLibraryMock({ config: { GetPanelPosition: 'bottom' } }));
    await installDirectionEngine(page);
    await page.goto('/');
    await page.locator('[data-testid="tab-tournaments"]').click();
    await page.locator('#tournamentPanel tbody tr').first().dblclick();
    await page.locator('#tournamentPanel :is([data-testid="tournament-direct"], [data-testid="tournament-direction-toggle"])').click();
    await expect(page.locator('.direction-view')).toBeVisible();
}

test('la vue prend toute la largeur de la zone, quel que soit l’onglet', async ({ page }) => {
    await openDirection(page);
    const widths = [];
    for (const id of ['settings', 'direction', 'players']) {
        await page.locator(`[data-testid="direction-tab-${id}"]`).click();
        widths.push(await page.locator('.direction-view').evaluate((e) => Math.round(e.getBoundingClientRect().width)));
    }
    expect(new Set(widths).size).toBe(1);
    const area = await page.locator('.scrollable-content').evaluate((e) => Math.round(e.getBoundingClientRect().width));
    expect(widths[0]).toBe(area);
});

test('la position de défilement d’un onglet est gardée quand on le quitte', async ({ page }) => {
    await openDirection(page);
    await page.locator('[data-testid="direction-tab-settings"]').click();
    const pane = page.locator('[data-testid="direction-pane-settings"]');
    await pane.evaluate((e) => (e.scrollTop = 120));
    await page.locator('[data-testid="direction-tab-players"]').click();
    await page.locator('[data-testid="direction-tab-settings"]').click();
    await expect.poll(() => pane.evaluate((e) => e.scrollTop)).toBe(120);
});

test('les onglets sont des cibles d’au moins 40 px', async ({ page }) => {
    await openDirection(page);
    const h = await page.locator('[data-testid="direction-tab-settings"]').evaluate((e) => e.getBoundingClientRect().height);
    expect(h).toBeGreaterThanOrEqual(40);
});

test('PageDown fait défiler l’onglet actif, et la position revient après un détour', async ({ page }) => {
    await openDirection(page);
    await page.locator('[data-testid="direction-tab-players"]').click();
    await page.locator('[data-testid="direction-tab-settings"]').click();
    const pane = page.locator('[data-testid="direction-pane-settings"]');
    await expect(pane).toBeFocused();
    await page.keyboard.press('PageDown');
    await expect.poll(() => pane.evaluate((e) => e.scrollTop)).toBeGreaterThan(0);
    // Le défilement du clavier est animé : on attend qu'il se soit arrêté.
    let y = -1;
    await expect
        .poll(async () => {
            const now = await pane.evaluate((e) => e.scrollTop);
            const settled = now === y;
            y = now;
            return settled;
        })
        .toBe(true);
    await page.locator('[data-testid="direction-tab-players"]').click();
    await page.locator('[data-testid="direction-tab-settings"]').click();
    await expect.poll(() => pane.evaluate((e) => e.scrollTop)).toBe(y);
});

test('un onglet quitté garde son état (section repliée)', async ({ page }) => {
    await openDirection(page);
    await page.locator('[data-testid="direction-tab-settings"]').click();
    const sec = page.locator('.direction-view details.sec').first();
    await sec.locator('summary').click();
    await expect(sec).not.toHaveAttribute('open', '');
    await page.locator('[data-testid="direction-tab-players"]').click();
    await page.locator('[data-testid="direction-tab-settings"]').click();
    await expect(sec).not.toHaveAttribute('open', '');
});

test('la page murale est accessible depuis l’en-tête', async ({ page }) => {
    await openDirection(page);
    await expect(page.locator('[data-testid="direction-open-page"]')).toBeVisible();
});

const DOCK = { GetPanelPosition: 'bottom' };
const MIN = 24;

async function open(page, viewport, engine = S2_HALL) {
    await page.setViewportSize(viewport);
    await installWailsMock(page, openLibraryMock({ config: DOCK }));
    await installDirectionEngine(page, engine);
    await page.goto('/');
    await page.locator('[data-testid="tab-tournaments"]').click();
    await expect(page.locator('#tournamentPanel')).toBeVisible();
    await page.locator('#tournamentPanel tbody tr').first().dblclick();
}

async function size(locator) {
    return locator.evaluate((el) => {
        const r = el.getBoundingClientRect();
        return { w: Math.round(r.width), h: Math.round(r.height) };
    });
}

/** Ce que l'utilisateur toucherait au centre de la cible, telle que la page la pose (sans défilement
 * tiers : un conteneur `overflow: hidden` ne se défile pas à la main). */
async function coveredBy(locator, scroll = false) {
    return locator.evaluate((el, scroll) => {
        if (scroll) el.scrollIntoView({ block: 'nearest' });
        const r = el.getBoundingClientRect();
        const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
        return { ok: !!hit && (hit === el || el.contains(hit)), hit: hit ? `${hit.tagName}.${hit.className}` : null, inView: r.top >= 0 && r.bottom <= window.innerHeight };
    }, scroll);
}

test('panneau Tournoi : « ← » et « Diriger » mesurent au moins 24 px de haut', async ({ page }) => {
    await open(page, { width: 1920, height: 1080 });
    for (const sel of ['#tournamentPanel [data-testid="panel-back"]', '#tournamentPanel :is([data-testid="tournament-direct"], [data-testid="tournament-direction-toggle"])']) {
        const s = await size(page.locator(sel).first());
        expect(s.h, `${sel} : ${s.w}×${s.h}`).toBeGreaterThanOrEqual(MIN);
        expect(s.w, `${sel} : ${s.w}×${s.h}`).toBeGreaterThanOrEqual(MIN);
    }
    await page.locator('#tournamentPanel :is([data-testid="tournament-direct"], [data-testid="tournament-direction-toggle"])').click();
    const open_ = await size(page.locator('[data-testid="tournament-direction-toggle"]'));
    expect(open_.h, `« Ouvrir la direction » : ${open_.w}×${open_.h}`).toBeGreaterThanOrEqual(MIN);
});

test('Historique : « Corriger » mesure au moins 24 px de haut', async ({ page }) => {
    await open(page, { width: 1920, height: 1080 });
    await page.locator('#tournamentPanel :is([data-testid="tournament-direct"], [data-testid="tournament-direction-toggle"])').click();
    await expect(page.locator('.direction-view')).toBeVisible();
    await page.locator('[data-testid="direction-tab-direction"]').click();
    await page.locator('[data-testid="direction-table-14"]').click();
    await page.locator('[data-testid="direction-result-winner-a"]').click();
    await expect(page.locator('[data-testid="direction-last"]')).toBeVisible();
    await page.locator('[data-testid="direction-tab-history"]').click();
    const correct = page.locator('[data-testid="direction-history-correct"]').first();
    await expect(correct).toBeVisible();
    const s = await size(correct);
    expect(s.h, `« Corriger » : ${s.w}×${s.h}`).toBeGreaterThanOrEqual(MIN);
});

test('zoom 150 % (911×512) : « Lancer » et les cases de table ne sont masqués par rien', async ({ page }) => {
    await open(page, { width: 911, height: 512 });
    await page.locator('#tournamentPanel :is([data-testid="tournament-direct"], [data-testid="tournament-direction-toggle"])').click();
    await expect(page.locator('.direction-view')).toBeVisible();
    await page.locator('[data-testid="direction-tab-direction"]').click();
    await expect(page.locator('.proposals .queue li').first()).toBeVisible();
    const go = page.locator('.proposals .queue li .go').first();
    // Le seul défilement permis est celui du panneau de l'onglet, comme à la main.
    await go.evaluate((el) => {
        const pane = document.querySelector('.direction-view .pane:not([hidden])');
        pane.scrollTop += el.getBoundingClientRect().top - pane.getBoundingClientRect().top - 8;
    });
    const g = await coveredBy(go);
    expect(g.ok, `« Lancer » masqué par ${g.hit}`).toBe(true);
    expect(g.inView, '« Lancer » hors de la fenêtre').toBe(true);
    const cell = page.locator('[data-testid="direction-table-1"]');
    await cell.evaluate((el) => {
        const pane = document.querySelector('.direction-view .pane:not([hidden])');
        pane.scrollTop += el.getBoundingClientRect().top - pane.getBoundingClientRect().top - 8;
    });
    const c = await coveredBy(cell);
    expect(c.ok, `case de table masquée par ${c.hit}`).toBe(true);
    expect(c.inView, 'case de table hors de la fenêtre').toBe(true);
    // Un lancement va au bout.
    await go.click();
    await expect(page.locator('.grid .cell.busy').first()).toBeVisible();
});

test('1920×1080 : « Enregistrer » des Réglages n’est masqué par aucun champ', async ({ page }) => {
    await open(page, { width: 1920, height: 1080 });
    await page.locator('#tournamentPanel :is([data-testid="tournament-direct"], [data-testid="tournament-direction-toggle"])').click();
    await expect(page.locator('.direction-view')).toBeVisible();
    await page.locator('[data-testid="direction-tab-settings"]').click();
    const apply = page.locator('[data-testid="direction-settings-apply"]');
    await expect(apply).toBeVisible();
    const a = await coveredBy(apply);
    expect(a.ok, `« Enregistrer » masqué par ${a.hit}`).toBe(true);
});

test('tournoi non dirigé : « Diriger » mesure au moins 24 px de haut', async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    await installWailsMock(page, openLibraryMock({ config: DOCK }));
    await installDirectionEngine(page, { ...S2_HALL, directed: false });
    await page.goto('/');
    await page.locator('[data-testid="tab-tournaments"]').click();
    await page.locator('#tournamentPanel').getByTestId('panel-new').click();
    await page.locator('#tournamentPanel .add-input.name').fill('Open de Lyon');
    await page.keyboard.press('Enter');
    await page.locator('#tournamentPanel tbody tr').first().dblclick();
    const s = await size(page.locator('[data-testid="tournament-direct"]'));
    expect(s.h, `« Diriger » : ${s.w}×${s.h}`).toBeGreaterThanOrEqual(MIN);
});
