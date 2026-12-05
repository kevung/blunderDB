/**
 * direction-search.spec.js — la recherche rapide de la Direction.
 *
 * Le parcours réel, du `/` à la fiche. directionSearch.test.js tient la résolution de chaque
 * sorte d'entrée vers directionJumpStore et la garde du champ de saisie ; directionView.test.js
 * tient son application dans la vue (onglet Joueurs filtré, table focalisée sans ou avec fiche).
 */

import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { installDirectionEngine, S2_HALL } from './helpers/directionEngine.js';

const palette = '[data-testid="command-palette"]';

async function openDirection(page) {
    await installWailsMock(page, openLibraryMock());
    await installDirectionEngine(page, S2_HALL);
    await page.goto('/');
    await page.locator('[data-testid="tab-tournaments"]').click();
    await page.locator('#tournamentPanel tbody tr').first().dblclick();
    await page.locator('#tournamentPanel :is([data-testid="tournament-direct"], [data-testid="tournament-direction-toggle"])').click();
    await page.locator('[data-testid="direction-tab-direction"]').click();
    await expect(page.locator('[data-testid="direction-table-1"]')).toBeVisible();
}

test('/ ouvre la recherche, un nom mène à la fiche de sa table', async ({ page }) => {
    await openDirection(page);
    await page.keyboard.press('/');
    await expect(page.locator(palette)).toBeVisible();
    // La portée est la salle : aucune commande dans la liste.
    await expect(page.locator(`${palette} .kind-command`)).toHaveCount(0);

    await page.locator(`${palette} input`).fill('Joueur 03');
    await expect(page.locator(`${palette} [role="option"]`).first()).toContainText('Joueur 03');
    await page.keyboard.press('Enter');

    await expect(page.locator(palette)).toHaveCount(0);
    await expect(page.locator('[data-testid="direction-result-card"]')).toBeVisible();
    await expect(page.locator('[data-testid="direction-result-card"]')).toContainText('Joueur 03');
});
