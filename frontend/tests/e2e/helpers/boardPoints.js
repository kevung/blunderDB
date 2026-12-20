/** Où cliquer sur le plateau principal, joueur 1 au trait et en bas. */

/**
 * Le centre du dé de gauche, en pixels de la page : le clic qui valide le coup achevé.
 *
 * @param {import('@playwright/test').Page} page
 */
export async function dieAt(page) {
    return page.evaluate(async () => {
        const { boardMetrics } = await import('/src/utils/boardGeometry.js');
        const { sideLayout } = await import('/src/utils/boardScene.js');
        const { defaultBoardConfig } = await import('/src/utils/boardConfig.js');
        const host = /** @type {HTMLElement} */ (document.getElementById('backgammon-board'));
        const drawing = /** @type {Element} */ (host.firstElementChild);
        const width = Number(drawing.getAttribute('width'));
        const height = Number(drawing.getAttribute('height'));
        const rect = host.getBoundingClientRect();
        const cfg = defaultBoardConfig();
        const side = sideLayout(boardMetrics(width, height, cfg.widthFactor), cfg, 0);
        return { x: rect.left + (side.diceX * rect.width) / width, y: rect.top + (side.diceY * rect.height) / height };
    });
}

/**
 * Le centre du premier pion du point `point` du modèle, en pixels de la page.
 * Les coordonnées sortent des fonctions mêmes qui dessinent le plateau et qui
 * lisent le clic (boardMetrics, stackSlotCenter) ; le joueur 1 est au trait et
 * en bas, donc aucun miroir.
 *
 * @param {import('@playwright/test').Page} page
 * @param {number} point
 */
export async function pointAt(page, point) {
    return page.evaluate(async (p) => {
        const { boardMetrics } = await import('/src/utils/boardGeometry.js');
        const { stackSlotCenter } = await import('/src/utils/boardScene.js');
        const { defaultBoardConfig } = await import('/src/utils/boardConfig.js');
        const host = /** @type {HTMLElement} */ (document.getElementById('backgammon-board'));
        const drawing = /** @type {Element} */ (host.firstElementChild);
        const width = Number(drawing.getAttribute('width'));
        const height = Number(drawing.getAttribute('height'));
        const rect = host.getBoundingClientRect();
        const cfg = defaultBoardConfig();
        const { x, y } = stackSlotCenter(boardMetrics(width, height, cfg.widthFactor), cfg, p, 0);
        return { x: rect.left + (x * rect.width) / width, y: rect.top + (y * rect.height) / height };
    }, point);
}
