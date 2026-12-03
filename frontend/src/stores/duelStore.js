import { writable, derived } from 'svelte/store';

// L'onglet Duel (ADR-0072). L'état vit ici car TabbedPanel démonte le panneau à chaque
// changement d'onglet, et la barre d'état montre score et horloges onglet replié.

/**
 * Le Duel ouvert, tel que l'Arbitre le rend (`database.DuelState` : `state`, `sheet`), ou `null`.
 * @type {import('svelte/store').Writable<any>}
 */
export const duelStore = writable(null);

/** Les Duels en suspens (`duel.Summary[]`). */
export const duelListStore = writable(/** @type {any[]} */ ([]));

/** L'heure des horloges, en ms : un battement tant qu'un Duel est ouvert. */
export const duelNowStore = writable(Date.now());

/** Le Bot rejoue ses coups au plateau : rien ne se joue pendant l'animation. */
export const duelAnimatingStore = writable(false);

/**
 * Le Duel tient-il le plateau ? Vrai d'un Duel ouvert et non terminé : la bibliothèque ne se
 * parcourt plus, ni l'édition ni Eval ne s'ouvrent, et le moteur se tait (ADR-0072 règle 9).
 * @type {import('svelte/store').Readable<boolean>}
 */
export const duelHoldsBoardStore = derived(duelStore, ($duel) => !!$duel?.state && !$duel.state.ended);

/**
 * Les onglets qu'un Duel laisse ouvrir : le sien, et les tables de référence, qui ne tiennent
 * pas le plateau et ne disent rien de la position (ADR-0072 règle 9).
 * @param {string} tab
 */
export const tabOpensDuringDuel = (tab) => tab === 'duel' || tab === 'reference';

/** L'onglet Duel est replié (Ctrl+H) : horloges et score restent dans la barre d'état. */
export const duelFoldedStore = writable(false);

/**
 * Le coup du Bot en vol (`duelFlight.js`, `Frame`) : le damier sous les pions qui volent, et
 * ceux-ci. `null` hors du rejeu.
 * @type {import('svelte/store').Writable<import('../services/duelFlight.js').Frame | null>}
 */
export const duelFlightStore = writable(null);

/**
 * La Trace du dernier coup du Bot : ses points de départ et d'arrivée (indices du modèle),
 * jusqu'au premier geste du joueur. `null` sans Trace.
 * @type {import('svelte/store').Writable<{ from: number[], to: number[] } | null>}
 */
export const duelTraceStore = writable(null);

// Un Duel qui ne tient plus le plateau rend l'onglet déplié au suivant, et n'y laisse aucune Trace.
duelHoldsBoardStore.subscribe((holds) => {
    if (holds) return;
    duelFoldedStore.set(false);
    duelTraceStore.set(null);
});

/**
 * Ce que le plateau ajoute au tour du joueur, hors de l'Arbitre et du coup : la confirmation
 * affichée sur le plateau (`prompt` : `'double'`). L'ordre des dés est celui du coup
 * (`quizPlayStore`, `swapped`). Remis à zéro à chaque décision rendue par l'Arbitre.
 * @type {import('svelte/store').Writable<{ prompt: string|null }>}
 */
export const duelBoardStore = writable({ prompt: null });
