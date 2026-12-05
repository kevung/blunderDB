/**
 * L'ordre des onglets, réconcilié avec l'ordre enregistré (`GetTabOrder`). Un
 * onglet nouveau s'insère auprès de son voisin de gauche par défaut, pas à la
 * fin : sa place fait partie de sa conception (ADR-0040 règle 1).
 */

/**
 * Anciens identifiants d'onglet encore présents dans un état enregistré, et
 * leur nom actuel (`epc` → `eval` ; la mesure EPC garde son nom).
 */
const LEGACY_TAB_IDS = /** @type {Readonly<Record<string, string>>} */ (Object.freeze({ epc: 'eval' }));

/**
 * L'identifiant d'onglet actuel d'un identifiant relu depuis un état
 * enregistré ; tout autre valeur revient telle quelle.
 * @param {string} id
 * @returns {string}
 */
export function normalizeTabId(id) {
    return typeof id === 'string' && Object.hasOwn(LEGACY_TAB_IDS, id) ? LEGACY_TAB_IDS[id] : id;
}

/**
 * L'ordre par défaut livré avant le déplacement de Référence et d'Autres bases : un ordre
 * enregistré qui n'en est qu'un extrait, dans le même ordre, n'est pas un choix de
 * l'utilisateur mais l'écho d'un défaut qu'il n'a jamais touché.
 */
const SUPERSEDED_DEFAULT_ORDER = Object.freeze([
    'matches',
    'tournaments',
    'collections',
    'search',
    'analysis',
    'comments',
    'eval',
    'training',
    'anki',
    'duel',
    'elsewhere',
    'stats',
    'transcription',
    'reference',
    'metadata'
]);

/** @param {string[]} ids */
function echoesSupersededDefault(ids) {
    let at = -1;
    for (const id of ids) {
        const next = SUPERSEDED_DEFAULT_ORDER.indexOf(id, at + 1);
        if (next === -1) return false;
        at = next;
    }
    return ids.includes('elsewhere');
}

/**
 * @template {{id: string}} T
 * @param {readonly T[]} defaults la liste canonique, dans son ordre de conception
 * @param {unknown} order les identifiants enregistrés, dans l'ordre choisi
 * @returns {T[]}
 */
export function applyTabOrder(defaults, order) {
    if (!Array.isArray(order) || order.length === 0) return [...defaults];
    if (echoesSupersededDefault(order.map(normalizeTabId))) return [...defaults];
    const byId = new Map(defaults.map((tab) => [tab.id, tab]));
    /** @type {T[]} */
    const ordered = [];
    for (const id of order) {
        const tab = byId.get(normalizeTabId(id));
        if (tab) ordered.push(tab);
    }
    defaults.forEach((tab, index) => {
        if (ordered.some((t) => t.id === tab.id)) return;
        // Après le plus proche voisin de gauche encore présent ; à la fin s'il
        // n'en reste aucun (l'utilisateur a tout réarrangé devant lui).
        let at = ordered.length;
        for (let i = index - 1; i >= 0; i--) {
            const position = ordered.findIndex((t) => t.id === defaults[i]?.id);
            if (position !== -1) {
                at = position + 1;
                break;
            }
        }
        ordered.splice(at, 0, tab);
    });
    return ordered;
}
