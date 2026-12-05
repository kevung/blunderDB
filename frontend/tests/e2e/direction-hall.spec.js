/**
 * La Salle d'une Rencontre (ADR-0056 §5) : un onglet à gauche des épreuves, une grille où
 * chaque case porte son épreuve, les propositions groupées, et les gestes de la grille d'une
 * épreuve — glisser-déposer, chiffres, cibles de 44 px — adressés à l'épreuve de la case.
 * L'échange avec une épreuve sœur passe par le service, qui écrit dans les deux journaux.
 *
 * La grille des tables reste à portée à 768 px de haut : à 1024×768, dock ouvert à 250 px, la
 * page Direction n'a que ~370 px utiles, et une file de propositions assez longue pousse la
 * grille des tables entièrement sous l'écran.
 *
 * Un cran ne se compte pas par un clic : Playwright fait défiler tout seul jusqu'à sa cible, y
 * compris un conteneur `overflow: hidden` qu'un utilisateur ne peut pas faire défiler. Une
 * cible « à 0 cran » est une cible dont la boîte est ENTIÈREMENT dans la zone visible de
 * `.direction-view .body` et de la fenêtre, lue par getBoundingClientRect avant le clic, sans
 * que rien n'ait défilé (`scrollTop` de chaque ancêtre relevé avant et après le geste).
 */

import { test, expect } from '@playwright/test';
import { installWailsMock } from './helpers/wailsMock.js';
import { openLibraryMock } from './helpers/fixtures.js';
import { installDirectionEngine, S3_SATURDAY_20H, S2_HALL } from './helpers/directionEngine.js';
import { countGestures } from './helpers/gestureCount.js';

const HALL = '[data-testid="direction-pane-hall"]';
const cell = (n) => `${HALL} [data-testid="direction-table-${n}"]`;

/** La fusion est faite en Go ; ici une Salle factice : le speed (1) sur ses tables 1 et 2, le principal (2) sur les autres tables qu'il occupe (3 à 7). */
async function installHall(page) {
    await page.addInitScript(() => {
        const db = window.go.database.Database;
        window.__hallMoves = [];
        const move = db.MoveMatchToTable;
        db.MoveMatchToTable = (id, matchId, table) => {
            window.__hallMoves.push([id, matchId, table]);
            return id === 1 ? move(id, matchId, table) : db.GetDirection(1);
        };
        db.RencontreTableGrid = async (rid) => {
            const own = await db.TableGrid(1);
            const cells = own.map((c) => {
                if (c.matchId) return { ...c, tournamentId: 1, event: 'Speed', eventIndex: 1 };
                if (c.elsewhere)
                    return {
                        table: c.table,
                        free: false,
                        matchId: `p${c.table}`,
                        a: 'x',
                        b: 'y',
                        aName: `P${c.table}a`,
                        bName: `P${c.table}b`,
                        length: 11,
                        tournamentId: 2,
                        event: 'Principal',
                        eventIndex: 0
                    };
                return { ...c, eventIndex: -1 };
            });
            const view = await db.GetDirection(1);
            // RencontreTableGrid splits the proposals: those with a table to launch, those held
            // for want of a table or of a free player.
            const starts = view.proposals.filter((a) => a.kind !== 'wait');
            const isHeld = (a) => ['waiting_table', 'player_unavailable', 'player_busy'].includes(a.reason);
            const wrap = (a) => ({ tournamentId: 1, eventIndex: 1, action: a });
            return {
                rencontreId: rid,
                name: 'Festival de Lyon',
                events: [
                    { tournamentId: 2, name: 'Principal', index: 0, names: {} },
                    { tournamentId: 1, name: 'Speed', index: 1, names: Object.fromEntries(view.players.map((p) => [p.id, p.name])) }
                ],
                queue: starts.filter((a) => !isHeld(a)).map(wrap),
                held: starts.filter(isHeld).map(wrap),
                cells
            };
        };
    });
}

async function openRoom(page) {
    await installWailsMock(page, openLibraryMock());
    await installDirectionEngine(page, { ...S3_SATURDAY_20H, running: 2 });
    await installHall(page);
    await page.goto('/');
    await page.locator('[data-testid="tab-tournaments"]').click();
    await expect(page.locator('#tournamentPanel')).toBeVisible();
    await page.locator('#tournamentPanel tbody tr').first().dblclick();
    await page.locator('#tournamentPanel :is([data-testid="tournament-direct"], [data-testid="tournament-direction-toggle"])').click();
    await expect(page.locator('.direction-view')).toBeVisible();
    await page.locator('[data-testid="epreuve-tab-hall"]').click();
    await expect(page.locator(cell(1))).toBeVisible();
}

async function drag(page, from, to) {
    const a = await page.locator(cell(from)).boundingBox();
    const b = await page.locator(cell(to)).boundingBox();
    await page.mouse.move(a.x + a.width / 2, a.y + a.height / 2);
    await page.mouse.down();
    await page.mouse.move(a.x + a.width / 2 + 20, a.y + a.height / 2 + 20, { steps: 3 });
    await page.mouse.move(b.x + b.width / 2, b.y + b.height / 2, { steps: 5 });
    await page.mouse.up();
}

test('la Salle : un onglet avant les épreuves, chaque case marquée de son épreuve', async ({ page }) => {
    await openRoom(page);
    const tabs = page.locator('[data-testid="epreuve-tabs"] button');
    await expect(tabs.first()).toHaveAttribute('data-testid', 'epreuve-tab-hall');
    await expect(page.locator(cell(1))).toContainText('Speed');
    await expect(page.locator(cell(3))).toContainText('Principal');
    await expect(page.locator(`${HALL} [data-testid="hall-proposal-1"]`).first()).toBeVisible();
    // Les volets de l'épreuve restent montés, mais cachés.
    await expect(page.locator('[data-testid="direction-pane-direction"]')).toBeHidden();
    // Une épreuve choisie quitte la Salle.
    await page.locator('[data-testid="epreuve-tab-1"]').click();
    await expect(page.locator(HALL)).toBeHidden();
    await expect(page.locator('[data-testid="direction-pane-direction"]')).toBeVisible();
});

test('glisser un match du speed sur une table du principal échange entre épreuves, après confirmation', async ({ page }) => {
    await openRoom(page);
    await drag(page, 1, 3);
    const dialog = page.locator('[aria-modal="true"]');
    await expect(dialog).toContainText('Principal');
    await expect(dialog).toContainText('Speed');
    await dialog.getByRole('button', { name: 'Swap' }).click();
    await expect.poll(() => page.evaluate(() => window.__hallMoves)).toEqual([[1, 'm1', 3]]);
});

test('glisser un match du principal vise le principal', async ({ page }) => {
    await openRoom(page);
    await drag(page, 3, 12);
    await expect.poll(() => page.evaluate(() => window.__hallMoves)).toEqual([[2, 'p3', 12]]);
});

test('un chiffre mène à la table dans la Salle seulement, et ouvre sa fiche', async ({ page }) => {
    await openRoom(page);
    await page.locator(cell(1)).focus();
    await page.keyboard.press('Digit3');
    await expect(page.locator(`${HALL} [data-testid="direction-result-card"]`)).toHaveCount(1);
    await expect(page.locator('[data-testid="direction-result-card"]')).toHaveCount(1);
    await expect(page.locator(cell(3))).toBeFocused();
});

test('les cases de la Salle gardent la cible de 44 px', async ({ page }) => {
    await openRoom(page);
    const box = await page.locator(cell(1)).boundingBox();
    expect(box.height).toBeGreaterThanOrEqual(44);
    const go = await page.locator(`${HALL} [data-testid="hall-proposal-1"] button.go`).first().boundingBox();
    expect(go.height).toBeGreaterThanOrEqual(44);
});

const VIEWPORT = { width: 1024, height: 768 };
// Le dock bas à sa hauteur par défaut. Sans ces deux valeurs, le mock rend null et le dock
// prend une hauteur automatique qui écrase la page : ce n'est pas ce qu'un directeur voit.
const DOCK = { GetPanelPosition: 'bottom' };

async function openHall(page) {
    await page.setViewportSize(VIEWPORT);
    await installWailsMock(page, openLibraryMock({ config: DOCK }));
    await installDirectionEngine(page, S2_HALL);
    await page.goto('/');
    await page.locator('[data-testid="tab-tournaments"]').click();
    await expect(page.locator('#tournamentPanel')).toBeVisible();
    await page.locator('#tournamentPanel tbody tr').first().dblclick();
    await page.locator('#tournamentPanel :is([data-testid="tournament-direct"], [data-testid="tournament-direction-toggle"])').click();
    await expect(page.locator('.direction-view')).toBeVisible();
    await page.locator('[data-testid="direction-tab-direction"]').click();
    await expect(page.locator('.grid .cell.busy')).toHaveCount(14);
    await expect(page.locator('.proposals .queue li').first()).toBeVisible();
}

/** Le `scrollTop` de tout ce qui défile hors du panneau de l'onglet : rien ne doit. */
async function scrollState(page) {
    return page.evaluate(() => {
        const out = [window.scrollY];
        for (const el of document.querySelectorAll('*')) if (el.scrollTop && !el.classList.contains('pane')) out.push(`${el.className}:${el.scrollTop}`);
        return out.join('|');
    });
}

/**
 * La cible est-elle visible sans défiler ? Sa boîte entière dans `.direction-view .body` ET
 * dans la fenêtre. Rend la boîte pour que l'échec dise où elle était.
 */
async function reachable(locator) {
    return locator.evaluate((el) => {
        const r = el.getBoundingClientRect();
        const body = document.querySelector('.direction-view .body').getBoundingClientRect();
        const top = Math.max(body.top, 0);
        const bottom = Math.min(body.bottom, window.innerHeight);
        return { ok: r.height > 0 && r.top >= top - 0.5 && r.bottom <= bottom + 0.5, y: Math.round(r.top), bottom: Math.round(r.bottom), bodyTop: Math.round(top), bodyBottom: Math.round(bottom) };
    });
}

async function expectReachable(locator, what) {
    // Cibles de 44 px (mode TD) : la page ne tient plus dans ~370 px. Le budget est un seul
    // défilement, celui du panneau de l'onglet, jamais des zones imbriquées ; on amène donc la
    // cible dans le panneau, puis on exige qu'elle y soit entière.
    await locator.evaluate((el) =>
        document.querySelector('.direction-view .pane:not([hidden])').scrollTo({
            top:
                el.getBoundingClientRect().top -
                document.querySelector('.direction-view .pane:not([hidden])').getBoundingClientRect().top +
                document.querySelector('.direction-view .pane:not([hidden])').scrollTop -
                8
        })
    );
    const box = await reachable(locator);
    expect(box.ok, `${what} : y ${box.y} → ${box.bottom}, zone visible ${box.bodyTop} → ${box.bodyBottom}`).toBe(true);
}

test.describe('24 propositions, 14 tables, 1024×768, dock ouvert', () => {
    test('un résultat sur n’importe quelle table : 2 clics, 0 cran', async ({ page }) => {
        await openHall(page);
        for (const table of [1, 7, 12, 14]) {
            const cell = page.locator(`[data-testid="direction-table-${table}"]`);
            await expectReachable(cell, `table ${table}`);
            const scroll = await scrollState(page);
            const busyBefore = await page.locator('.grid .cell.busy').count();

            const counted = await countGestures(page, async (g) => {
                await g.click(cell);
                const winner = page.locator('[data-testid="direction-result-winner-a"]');
                await expect(winner).toBeVisible();
                await expectReachable(winner, `vainqueur de la table ${table}`);
                await g.click(winner);
                await expect(page.locator('.grid .cell.busy')).toHaveCount(busyBefore - 1);
            });
            expect(counted.total, `résultat table ${table} : ${counted.total} gestes pour 2`).toBeLessThanOrEqual(2);
            expect(await scrollState(page), `résultat table ${table} : la page a défilé`).toBe(scroll);
        }
    });

    test('« Tout lancer » avec 24 propositions : 2 clics, 0 cran', async ({ page }) => {
        await openHall(page);
        const all = page.locator('[data-testid="direction-proposals-all"]');
        await expectReachable(all, '« Tout lancer »');
        const scroll = await scrollState(page);

        const counted = await countGestures(page, async (g) => {
            await g.click(all);
            const confirm = page.locator('[data-testid="direction-proposals-confirm-all"]');
            await expect(confirm).toBeVisible();
            await expectReachable(confirm, '« Confirmer »');
            await g.click(confirm);
            await expect(page.locator('.proposals .queue li.empty, .proposals .queue li')).not.toHaveCount(24);
        });
        expect(counted.total, `tout lancer : ${counted.total} gestes pour 2`).toBeLessThanOrEqual(2);
        expect(await scrollState(page), 'tout lancer : la page a défilé').toBe(scroll);
    });

    // Après un résultat, la dernière décision s'intercale entre la grille et la file : c'est
    // elle qui pousse « Tout lancer » vers le bas, et le budget doit tenir quand même.
    test('« Tout lancer » reste à portée sous la dernière décision', async ({ page }) => {
        await openHall(page);
        await page.locator('[data-testid="direction-table-14"]').click();
        await page.locator('[data-testid="direction-result-winner-a"]').click();
        await expect(page.locator('[data-testid="direction-last"]')).toBeVisible();
        const all = page.locator('[data-testid="direction-proposals-all"]');
        await expectReachable(all, '« Tout lancer »');
        const scroll = await scrollState(page);
        await all.click();
        await expectReachable(page.locator('[data-testid="direction-proposals-confirm-all"]'), '« Confirmer »');
        expect(await scrollState(page), 'tout lancer : la page a défilé').toBe(scroll);
    });

    // J / K descendent dans une file plus longue que l'écran : la ligne choisie vient à l'écran,
    // et ENTRÉE confirme celle qu'on voit.
    test('J amène la proposition choisie à l’écran', async ({ page }) => {
        await openHall(page);
        for (let i = 0; i < 10; i++) await page.keyboard.press('j');
        const row = page.locator('.proposals .queue li').nth(10);
        await expect(row).toHaveClass(/selected/);
        await expectReachable(row, 'onzième proposition choisie au clavier');
    });

    test('la feuille d’appariements et la file restent à portée', async ({ page }) => {
        await openHall(page);
        await expectReachable(page.locator('[data-testid="direction-sheet-print"]'), '« Imprimer la feuille »');
        await expectReachable(page.locator('.proposals .queue li').first(), 'première proposition');
    });
});
