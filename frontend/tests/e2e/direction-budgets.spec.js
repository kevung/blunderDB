/**
 * Compte, sur l'application réelle, les budgets de gestes d'ux.md §4 : la
 * souris est première, la charge mentale d'un directeur occasionnel prime,
 * le coût d'entrée est bas — ce qui n'est pas mesuré dérive sans qu'il n'y
 * paraisse (un clic d'armement de plus, une confirmation « par prudence »).
 *
 * Le moteur Nicomaque est remplacé par `helpers/directionEngine.js`, qui ne
 * calcule aucun appariement : il tient ce qu'un geste doit faire bouger à
 * l'écran, pour que l'enchaînement de clics ait un sens. Ce que le moteur
 * décide est vérifié côté Go ; ce qui est tenu ici est COMBIEN de gestes le
 * directeur fait. `budget()` nomme le flux, le budget et le compte, pour
 * qu'un dépassement se lise sans ouvrir le code.
 */

import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { countGestures } from './helpers/gestureCount.js';
import { installDirectionEngine, ENTRANTS } from './helpers/directionEngine.js';

/**
 * Vérifie un budget en le nommant. Playwright rapporte le message, pas la ligne : un échec doit
 * dire « apparier à la main : 9 gestes pour un budget de 7 » et rien de plus à chercher.
 */
function budget(flow, counted, max) {
    expect(counted.total, `${flow} : ${counted.total} gestes (${counted.clicks} clics, ${counted.keys} touches) pour un budget de ${max}`).toBeLessThanOrEqual(max);
}

/** Ouvre l'onglet Tournois sur une base chargée. Le décor n'est jamais compté. */
async function openTournaments(page, opts = {}) {
    await installWailsMock(page, openLibraryMock());
    await installDirectionEngine(page, opts);
    await page.goto('/');
    await page.locator('[data-testid="tab-tournaments"]').click();
    await expect(page.locator('#tournamentPanel')).toBeVisible();
}

/** Le décor des flux de direction : un tournoi dirigé, ouvert, la page Direction devant soi. */
async function openDirection(page, opts = {}) {
    await openTournaments(page, opts);
    await page.locator('#tournamentPanel tbody tr').first().dblclick();
    await page.locator('#tournamentPanel :is([data-testid="tournament-direct"], [data-testid="tournament-direction-toggle"])').click();
    await expect(page.locator('.direction-view')).toBeVisible();
    await page.locator('[data-testid="direction-tab-direction"]').click();
    await expect(page.locator('.proposals .queue li').first()).toBeVisible();
}

const proposal = '.proposals .queue li';

/** Le bouton de confirmation de la modale thémée (confirmAction). */
const confirmButton = (page) => page.getByTestId('confirm-ok');

test.describe('ux.md §4 — les budgets de gestes du directeur', () => {
    // « confirmer une proposition | 1 clic ». Le bouton est sur la ligne : pas de sélection
    // préalable, pas de confirmation après.
    test('confirmer une proposition tient en un clic', async ({ page }) => {
        await openDirection(page);
        const before = await page.locator(proposal).count();

        const counted = await countGestures(page, async (g) => {
            await g.click(page.locator(`${proposal} .go`).first());
            await expect(page.locator(proposal)).toHaveCount(before - 1);
        });
        budget('confirmer une proposition', counted, 1);
    });

    // « tout lancer, quel que soit le nombre | 2 clics ». Le second clic est la confirmation,
    // et elle est là exprès : c'est le seul geste de la page qui agit sur plusieurs matchs.
    test('tout lancer tient en deux clics quel que soit le nombre', async ({ page }) => {
        await openDirection(page);
        expect(await page.locator(proposal).count()).toBeGreaterThan(1);

        const counted = await countGestures(page, async (g) => {
            await g.click(page.locator('.proposals .all'));
            await g.click(page.locator('.proposals .confirm .primary'));
            await expect(page.locator('.grid .cell.busy').first()).toBeVisible();
        });
        budget('tout lancer', counted, 2);
    });

    // « résultat sans score | 2 clics » : la case de la table, puis le nom du vainqueur. Le
    // score est libre, et ne rien en dire ne coûte rien.
    test('un résultat sans score tient en deux clics', async ({ page }) => {
        await openDirection(page);
        await page.locator('.proposals .all').click();
        await page.locator('.proposals .confirm .primary').click();
        await expect(page.locator('.grid .cell.busy').first()).toBeVisible();
        const busyBefore = await page.locator('.grid .cell.busy').count();

        const counted = await countGestures(page, async (g) => {
            await g.click(page.locator('.grid .cell.busy').first());
            await g.click(page.locator('.card .winner').first());
            await expect(page.locator('.grid .cell.busy')).toHaveCount(busyBefore - 1);
        });
        budget('résultat sans score', counted, 2);
    });

    // « corriger une erreur de saisie vue aussitôt | 2 clics ». La dernière décision reste sous
    // les yeux : corriger ne demande pas d'aller la chercher.
    test('corriger la dernière saisie tient en deux clics', async ({ page }) => {
        await openDirection(page);
        await page.locator('.proposals .all').click();
        await page.locator('.proposals .confirm .primary').click();
        await page.locator('.grid .cell.busy').first().click();
        await page.locator('.card .winner').first().click();
        await expect(page.locator('.last')).toBeVisible();
        const wrong = await page.locator('.last .what').textContent();

        const counted = await countGestures(page, async (g) => {
            await g.click(page.locator('.last button').first());
            await g.click(page.locator('.correct .winner').nth(1));
            await expect(page.locator('.last .what')).not.toHaveText(wrong);
        });
        budget('corriger la dernière saisie', counted, 2);
    });

    // « corriger un résultat ancien | 4-5 gestes ». Le match est fini, il n'est plus
    // sur la grille : c'est depuis sa ligne de l'Historique qu'on le reprend, sur place. Le
    // premier des deux résultats est celui qu'on corrige — la dernière décision, elle, a déjà
    // son propre chemin en deux clics.
    test('corriger un résultat ancien depuis l’Historique tient dans son budget', async ({ page }) => {
        await openDirection(page);
        await page.locator('.proposals .all').click();
        await page.locator('.proposals .confirm .primary').click();
        for (let i = 0; i < 2; i++) {
            const busy = await page.locator('.grid .cell.busy').count();
            await page.locator('.grid .cell.busy').first().click();
            await page.locator('.card .winner').first().click();
            await expect(page.locator('.grid .cell.busy')).toHaveCount(busy - 1);
        }
        await page.locator('[data-testid="direction-tab-standings"]').click();
        await expect(page.locator('.standings tbody tr').first()).toContainText(ENTRANTS[0].name);

        const counted = await countGestures(page, async (g) => {
            await g.click(page.locator('[data-testid="direction-tab-history"]'));
            await g.click(page.locator('.history li').first().locator('[data-testid="direction-history-correct"]'));
            await g.click(page.locator('[data-testid="direction-history-winner-b"]'));
            await g.click(page.locator('[data-testid="direction-tab-standings"]'));
            await expect(page.locator('.standings tbody tr').first()).toContainText(ENTRANTS[1].name);
        });
        budget('corriger un résultat ancien', counted, 5);
    });

    // « déclarer une table hors service | ≤ 4 gestes hors saisie, à 14 tables ». Le
    // plateau de la table 7 casse en plein tournoi : Réglages, le numéro, Enregistrer, et la
    // liste de ce qui va changer le dit avant de confirmer. Baisser le nombre de tables aurait
    // retiré la 14, pas la 7.
    test('déclarer une table hors service tient dans son budget', async ({ page }) => {
        await openDirection(page, { tables: 14 });
        await page.locator('.proposals .all').click();
        await page.locator('.proposals .confirm .primary').click();
        await expect(page.locator('.grid .cell.busy').first()).toBeVisible();

        const counted = await countGestures(page, async (g) => {
            await g.click(page.locator('[data-testid="direction-tab-settings"]'));
            const field = page.locator('[data-testid="direction-settings-unavailable"]');
            await g.click(field);
            await field.fill('7'); // saisie du numéro : hors budget
            await g.click(page.locator('[data-testid="direction-settings-apply"]'));
            await expect(page.locator('[data-testid="direction-settings-changes"]')).toContainText(/hors service|out of service/i);
            await g.click(page.locator('[data-testid="direction-settings-confirm"]'));
            await expect(page.locator('[data-testid="direction-settings-changes"]')).toHaveCount(0);
        });
        budget('déclarer une table hors service', counted, 4);

        await page.locator('[data-testid="direction-tab-direction"]').click();
        await expect(page.locator('[data-testid="direction-table-7"]')).toContainText(/indisponible|out of service/i);
        await expect(page.locator('[data-testid="direction-table-14"]')).toBeVisible();
    });

    // « clore le tournoi » : avec des matchs en cours, la confirmation est sur place, en
    // deux clics, et dit combien ; sans match en cours, un clic. « Rouvrir » se confirme de la
    // même façon. Aucun dialogue natif : Playwright en échouerait.
    test('clore avec des matchs en cours tient en deux clics, sans dialogue natif', async ({ page }) => {
        page.on('dialog', (d) => {
            throw new Error(`dialogue natif inattendu : ${d.message()}`);
        });
        await openDirection(page);
        await page.locator('.proposals .all').click();
        await page.locator('.proposals .confirm .primary').click();
        await expect(page.locator('.grid .cell.busy').first()).toBeVisible();

        const counted = await countGestures(page, async (g) => {
            await g.click(page.locator('[data-testid="direction-tab-standings"]'));
            await g.click(page.locator('[data-testid="direction-standings-close"]'));
            await expect(page.locator('[data-testid="direction-standings-confirm"]')).toContainText('2');
            await g.click(page.locator('[data-testid="direction-standings-confirm-go"]'));
            await expect(page.locator('[data-testid="direction-standings-reopen"]')).toBeVisible();
        });
        // L'onglet n'est pas le geste mesuré : clore, c'est deux clics une fois dans le Classement.
        budget('clore avec des matchs en cours', { ...counted, total: counted.total - 1 }, 2);

        const reopened = await countGestures(page, async (g) => {
            await g.click(page.locator('[data-testid="direction-standings-reopen"]'));
            await g.click(page.locator('[data-testid="direction-standings-confirm-go"]'));
            await expect(page.locator('[data-testid="direction-standings-close"]')).toBeVisible();
        });
        budget('rouvrir le tournoi', reopened, 2);
    });

    test('clore sans match en cours tient en un clic', async ({ page }) => {
        page.on('dialog', (d) => {
            throw new Error(`dialogue natif inattendu : ${d.message()}`);
        });
        await openDirection(page);
        await page.locator('[data-testid="direction-tab-standings"]').click();

        const counted = await countGestures(page, async (g) => {
            await g.click(page.locator('[data-testid="direction-standings-close"]'));
            await expect(page.locator('[data-testid="direction-standings-reopen"]')).toBeVisible();
        });
        budget('clore sans match en cours', counted, 1);
    });

    // « apparier à la main | ≤ 7 clics ». Un `select` natif se déplie puis se choisit : deux
    // gestes pour l'utilisateur, un seul appel pour le pilote (`selectOption` n'émet rien). Le
    // second geste de chaque liste est donc ajouté à la main, sans quoi le budget serait tenu
    // par une commodité de Playwright.
    test('apparier à la main tient dans son budget', async ({ page }) => {
        await openDirection(page);
        const runningBefore = await page.locator('.grid .cell.busy').count();

        const counted = await countGestures(page, async (g) => {
            await g.click(page.locator('.manual .link'));
            const selects = page.locator('.manual select');
            await g.click(selects.nth(0));
            await selects.nth(0).selectOption(ENTRANTS[0].id);
            await g.click(selects.nth(1));
            await selects.nth(1).selectOption(ENTRANTS[1].id);
            await g.click(page.locator('.manual .primary'));
            await expect(page.locator('.grid .cell.busy')).toHaveCount(runningBefore + 1);
        });
        const withPicks = { ...counted, total: counted.total + 2 };
        budget('apparier à la main', withPicks, 7);
    });

    // « retirer un joueur | ≤ 6 clics ». Le bouton est nommé, pas compté : sa place dans la
    // cellule dépend de l'état du joueur (un joueur libre porte aussi « Absenter »).
    test('retirer un joueur tient dans son budget', async ({ page }) => {
        await openDirection(page);

        const counted = await countGestures(page, async (g) => {
            await g.click(page.locator('[data-testid="direction-tab-players"]'));
            await g.click(page.locator('.players tbody tr').first().locator('[data-testid="direction-player-withdraw-now"]'));
            // Le retrait se confirme dans la modale thémée : un clic de plus, compté.
            await g.click(confirmButton(page));
            await expect(page.locator('.players tbody tr').first()).toContainText(/retiré|withdrawn/i);
        });
        budget('retirer un joueur', counted, 6);
    });

    // « réinscrire un retiré | 1 clic ». Le retour est un geste nommé, sur la ligne du
    // retiré : corriger sa fiche ne le réinscrit plus en silence.
    test('réinscrire un retiré tient en un clic', async ({ page }) => {
        await openDirection(page);
        await page.locator('[data-testid="direction-tab-players"]').click();
        const row = page.locator('.players tbody tr').first();
        await row.locator('[data-testid="direction-player-withdraw-now"]').click();
        await confirmButton(page).click();
        await expect(row).toContainText(/retiré|withdrawn/i);

        const counted = await countGestures(page, async (g) => {
            await g.click(row.locator('[data-testid="direction-player-reinstate"]'));
            await expect(row).not.toContainText(/retiré|withdrawn/i);
        });
        budget('réinscrire un retiré', counted, 1);
    });

    // « inscrire un retardataire | ≤ 5 clics », hors saisie du nom : le formulaire d'inscription
    // est en haut de l'onglet Joueurs, toujours prêt.
    test('inscrire un retardataire tient dans son budget', async ({ page }) => {
        await openDirection(page);
        const before = ENTRANTS.length;

        const counted = await countGestures(page, async (g) => {
            await g.click(page.locator('[data-testid="direction-tab-players"]'));
            const name = page.locator('.players .entry input').first();
            await g.click(name);
            await name.fill('Yanis Ferrand'); // saisie du nom : hors budget
            await g.click(page.locator('.players .entry button[type="submit"]'));
            await expect(page.locator('.players tbody tr')).toHaveCount(before + 1);
        });
        budget('inscrire un retardataire', counted, 5);
    });

    // Le même budget, mais pour le VRAI retardataire : celui qui arrive après le tirage, quand
    // une place d'exemption est encore libre. L'interface dit où il entre AVANT de valider, et
    // cela ne coûte pas un geste de plus — la destination est écrite à côté du champ.
    test('un retardataire prend une place libre sans geste de plus', async ({ page }) => {
        await openDirection(page);
        const before = ENTRANTS.length;

        const counted = await countGestures(page, async (g) => {
            await g.click(page.locator('[data-testid="direction-tab-players"]'));
            // La destination est lisible avant toute saisie.
            await expect(page.locator('.players .entry .slot')).toBeVisible();
            const name = page.locator('.players .entry input').first();
            await g.click(name);
            await name.fill('Yanis Ferrand');
            await g.click(page.locator('.players .entry button[type="submit"]'));
            await expect(page.locator('.players tbody tr')).toHaveCount(before + 1);
        });
        budget('inscrire un retardataire sur une place libre', counted, 5);
        // La place a été prise : il n'en reste aucune, et le choix disparaît plutôt que de
        // proposer une liste vide.
        await expect(page.locator('.players .entry .slot')).toHaveCount(0);
    });

    // « reprendre les inscrits d'un tournoi précédent | ≤ 4 clics pour vingt joueurs ». Le
    // nombre d'inscrits ne change rien au compte, et c'est tout l'intérêt : retaper trente noms
    // tous les mois est le premier abandon possible du logiciel.
    test('reprendre les inscrits du mois dernier tient dans son budget', async ({ page }) => {
        await openDirection(page);

        const counted = await countGestures(page, async (g) => {
            await g.click(page.locator('[data-testid="direction-tab-players"]'));
            await g.click(page.locator('.directory .head'));
            await g.click(page.locator('.directory .sources li button').first());
            await expect(page.locator('.players tbody tr')).toHaveCount(ENTRANTS.length * 2);
        });
        budget('reprendre les inscrits d’un tournoi précédent', counted, 4);
    });

    // « de "nouveau tournoi" à la première ronde lancée | ≤ 8 clics hors saisie des noms ».
    // C'est LE coût d'entrée, mesuré de bout en bout depuis rien : pas de tournoi, pas de
    // direction, pas d'inscrit.
    test('le coût d’entrée, de rien à la première ronde lancée', async ({ page }) => {
        // Le plus long parcours de la suite : dix gestes et autant d'allers-retours au faux
        // backend. Le délai par défaut du projet (10 s) est juste pour lui sur une machine
        // chargée, et un budget qui rougit parce que le processeur était pris ne dit rien.
        test.setTimeout(30000);
        await openTournaments(page, { directed: false });

        const counted = await countGestures(page, async (g) => {
            // Créer le tournoi. Le nom se tape (hors budget) ; Entrée le crée.
            await page.locator('#tournamentPanel').getByTestId('panel-new').click();
            const add = page.locator('#tournamentPanel .add-input.name');
            await g.click(add);
            await add.fill('Open de Lyon');
            await g.press('Enter');
            await expect(page.locator('#tournamentPanel tbody tr')).toHaveCount(1);

            // Ouvrir le tournoi, le diriger : la ligne créée a le focus, Entrée l'ouvre.
            const created = page.locator('#tournamentPanel tbody tr').first();
            await expect(created).toBeFocused();
            await g.press('Enter');
            await g.click(page.locator('#tournamentPanel :is([data-testid="tournament-direct"], [data-testid="tournament-direction-toggle"])'));
            await expect(page.locator('.direction-view')).toBeVisible();

            // Inscrire les entrants. Chaque nom se tape et se valide à Entrée : c'est la
            // saisie des noms, que le budget met hors compte.
            await g.click(page.locator('[data-testid="direction-tab-players"]'));
            const name = page.locator('.players .entry input').first();
            for (const p of ENTRANTS) {
                await name.fill(p.name);
                await page.locator('.players .entry button[type="submit"]').dispatchEvent('click');
            }
            await expect(page.locator('.players tbody tr')).toHaveCount(ENTRANTS.length);

            // Lancer la première ronde.
            await g.click(page.locator('[data-testid="direction-tab-direction"]'));
            await g.click(page.locator('.proposals .all'));
            await g.click(page.locator('.proposals .confirm .primary'));
            await expect(page.locator('.grid .cell.busy').first()).toBeVisible();
        });
        budget('de « nouveau tournoi » à la première ronde', counted, 8);
    });

    // Le même coût d'entrée, mais AVEC l'annuaire : plus un seul nom à taper. C'est la mesure
    // qui compte pour un directeur de club, celui qui dirige les mêmes trente personnes tous
    // les mois.
    test('le coût d’entrée avec l’annuaire, sans taper un seul nom', async ({ page }) => {
        test.setTimeout(30000);
        await openTournaments(page, { directed: false });

        const counted = await countGestures(page, async (g) => {
            await page.locator('#tournamentPanel').getByTestId('panel-new').click();
            const add = page.locator('#tournamentPanel .add-input.name');
            await g.click(add);
            await add.fill('Open de Lyon, avril');
            await g.press('Enter');
            await expect(page.locator('#tournamentPanel tbody tr').first()).toBeFocused();
            await g.press('Enter');
            await g.click(page.locator('#tournamentPanel :is([data-testid="tournament-direct"], [data-testid="tournament-direction-toggle"])'));

            await g.click(page.locator('[data-testid="direction-tab-players"]'));
            await g.click(page.locator('.directory .head'));
            await g.click(page.locator('.directory .sources li button').first());
            await expect(page.locator('.players tbody tr')).toHaveCount(ENTRANTS.length);

            await g.click(page.locator('[data-testid="direction-tab-direction"]'));
            await g.click(page.locator('.proposals .all'));
            await g.click(page.locator('.proposals .confirm .primary'));
            await expect(page.locator('.grid .cell.busy').first()).toBeVisible();
        });
        budget('coût d’entrée avec l’annuaire', counted, 10);
    });
});
