// The file side of the « Autres bases » panel (ADR-0125): `CTRL-MAJ-I` / `:idb` and `CTRL-MAJ-S` /
// `:edb` bring the panel on screen, then merge a file into the base (De : Fichier…) or open the
// export dialog pre-filled with the exchange bar's choice (Vers : Fichier…).
import { get } from 'svelte/store';
import { showTab } from './tabToggles.js';
import { importDatabase } from './importService.js';
import { exportDatabase } from './exportService.js';
import { exchangeWhatStore, exchangeWithoutStore } from '../stores/transferBasketStore.js';

/** Merges a file into the base on screen, the panel shown behind its dialog. */
export function mergeFromFile() {
    showTab('elsewhere');
    return importDatabase();
}

/**
 * Exports to a file what the exchange bar chose: the whole base for « Tout », else the list, with
 * the families it leaves behind.
 * @param {string[]} [without] the families left behind, the bar's own by default
 */
export function exportToFile(without = get(exchangeWithoutStore) ?? []) {
    showTab('elsewhere');
    return exportDatabase({ whole: get(exchangeWhatStore) === 'all', without });
}
