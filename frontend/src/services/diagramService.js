import Two from 'two.js';
import { get } from 'svelte/store';
import { translate } from '../i18n';
import { boardMetrics } from '../utils/boardGeometry.js';
import { layerOf, drawStaticScene, drawDynamicScene, drawFrame } from '../utils/boardScene.js';
import { defaultBoardConfig, applyPalette } from '../utils/boardConfig.js';
import { boardColorsStore } from '../stores/boardColorsStore.js';
import { BOARD_BACKGROUND, BOARD_PAGE_INK } from './boardSnapshot.js';

// Dessiner une position quelconque hors écran (diagrammes du rapport) : une
// seconde surface two.js exécute les mêmes fonctions de scène, donc le même
// rendu, palette comprise. Le nœud SVG n'est jamais attaché au document, pour
// ne rien faire clignoter.

/** La taille d'un diagramme de rapport. Assez grand pour être lisible
 *  imprimé, assez petit pour que dix tiennent dans un document. */
export const DIAGRAM_WIDTH = 520;
export const DIAGRAM_HEIGHT = 380;

/**
 * Rend une position en un document SVG autonome.
 *
 * @param {Record<string, any>} position La position au format du store (board, cube, dés…).
 * @param {{width?: number, height?: number, showPipcount?: boolean, moves?: import('../utils/boardGeometry.js').StepMove[], arrowTone?: import('../utils/boardScene.js').ArrowTone, flip?: boolean, orientation?: 'left' | 'right', diceUsed?: (boolean|number)[] | null, onScreen?: boolean}} [opts]
 *   `moves` : les flèches, en points affichés ; `flip` : la numérotation, par défaut celle du camp au trait ;
 *   `onScreen` : un plateau posé dans l'interface, qui suit le thème (encre, flèches, pas de fond de page) ;
 *   sans lui, une page claire autonome, ce que veulent les rapports et les exports ;
 *   `orientation` : le côté des plateaux de sortie ; `diceUsed` : les dés grisés d'un coup en cours.
 * @returns {string} Le SVG sérialisé, fond compris.
 */
export function renderPositionSVG(
    position,
    {
        width = DIAGRAM_WIDTH,
        height = DIAGRAM_HEIGHT,
        showPipcount = true,
        moves = [],
        arrowTone = 'candidate',
        flip = position?.player_on_roll === 1,
        orientation = 'right',
        diceUsed = null,
        onScreen = false
    } = {}
) {
    const cfg = applyPalette(defaultBoardConfig(), get(boardColorsStore));
    cfg.orientation = orientation;
    if (!onScreen) cfg.pageInk = BOARD_PAGE_INK;
    const geom = boardMetrics(width, height, cfg.widthFactor);

    const two = new Two({ type: Two.Types.svg, width, height });

    const staticLayer = two.makeGroup();
    const dynamicLayer = two.makeGroup();
    const frameLayer = two.makeGroup();

    drawStaticScene(layerOf(two, staticLayer), geom, cfg, flip);
    drawDynamicScene(layerOf(two, dynamicLayer), geom, cfg, /** @type {import('../utils/boardGeometry.js').BoardPosition} */ (position), {
        text: (key, params) => translate(`board.scene.${key}`, params),
        offeredCube: false,
        showPipcount,
        arrows: { moves, tone: arrowTone },
        diceUsed
    });
    drawFrame(layerOf(two, frameLayer), geom, cfg);
    two.update();

    const svg = /** @type {SVGSVGElement} */ (two.renderer.domElement);
    svg.setAttribute('xmlns', 'http://www.w3.org/2000/svg');
    svg.setAttribute('width', String(width));
    svg.setAttribute('height', String(height));
    // Le viewBox rend le diagramme redimensionnable : la planche-contact
    // le montre en vignette, et sans lui un SVG réduit se ROGNE au lieu
    // de rétrécir. À sa taille nominale, il ne change rien.
    svg.setAttribute('viewBox', `0 0 ${width} ${height}`);

    // Le fond dans le document, pour la même raison qu'à l'export d'image : un
    // SVG lu ailleurs n'a pas de fond à lui prêter.
    const background = document.createElementNS('http://www.w3.org/2000/svg', 'rect');
    background.setAttribute('x', '0');
    background.setAttribute('y', '0');
    background.setAttribute('width', String(width));
    background.setAttribute('height', String(height));
    background.setAttribute('fill', BOARD_BACKGROUND);
    if (!onScreen) svg.insertBefore(background, svg.firstChild);

    const serialised = new XMLSerializer().serializeToString(svg);
    // two.js garde la surface vivante ; on la relâche pour qu'un rapport de
    // dix diagrammes ne laisse pas dix scènes derrière lui.
    two.clear();
    return serialised;
}
