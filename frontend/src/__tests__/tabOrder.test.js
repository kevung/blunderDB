/**
 * Un onglet livré après coup doit apparaître à SA place, y compris pour un
 * utilisateur dont l'ordre est déjà enregistré — et sans écraser son choix.
 * C'est la couture entre la liste canonique du code et la liste persistée.
 */
import { describe, test, expect } from 'vitest';
import { applyTabOrder, normalizeTabId } from '../services/tabOrder.js';

const DEFAULTS = [{ id: 'a' }, { id: 'b' }, { id: 'c' }, { id: 'd' }];

describe('applyTabOrder', () => {
    test('sans ordre enregistré, la liste canonique', () => {
        expect(applyTabOrder(DEFAULTS, null).map((t) => t.id)).toEqual(['a', 'b', 'c', 'd']);
        expect(applyTabOrder(DEFAULTS, []).map((t) => t.id)).toEqual(['a', 'b', 'c', 'd']);
    });

    test('respecte l’ordre choisi', () => {
        expect(applyTabOrder(DEFAULTS, ['d', 'c', 'b', 'a']).map((t) => t.id)).toEqual(['d', 'c', 'b', 'a']);
    });

    test('un onglet neuf s’insère après son voisin de gauche, pas à la fin', () => {
        expect(applyTabOrder(DEFAULTS, ['a', 'b', 'd']).map((t) => t.id)).toEqual(['a', 'b', 'c', 'd']);
    });

    test('et il suit ce voisin là où l’utilisateur l’a déplacé', () => {
        expect(applyTabOrder(DEFAULTS, ['d', 'b', 'a']).map((t) => t.id)).toEqual(['d', 'b', 'c', 'a']);
    });

    test('sans aucun voisin de gauche présent, il va à la fin plutôt que de disparaître', () => {
        expect(applyTabOrder(DEFAULTS, ['d']).map((t) => t.id)).toEqual(['d', 'a', 'b', 'c']);
    });

    test('un identifiant enregistré qui n’existe plus est ignoré', () => {
        expect(applyTabOrder(DEFAULTS, ['a', 'disparu', 'b', 'c', 'd']).map((t) => t.id)).toEqual(['a', 'b', 'c', 'd']);
    });
});

// #401 : l'onglet Eval s'appelait `epc`. Un ordre enregistré avant le
// renommage garde la place qu'on lui avait donnée, sous son nom actuel.
describe('normalizeTabId', () => {
    test('`epc` enregistré rouvre `eval`', () => {
        expect(normalizeTabId('epc')).toBe('eval');
    });

    test('tout autre identifiant revient tel quel', () => {
        expect(normalizeTabId('eval')).toBe('eval');
        expect(normalizeTabId('stats')).toBe('stats');
        expect(/** @type {(id?: string) => string | undefined} */ (normalizeTabId)(undefined)).toBe(undefined);
    });

    test('un ordre enregistré avec `epc` place Eval là où il était', () => {
        const defaults = [{ id: 'matches' }, { id: 'eval' }, { id: 'training' }, { id: 'stats' }];
        expect(applyTabOrder(defaults, ['stats', 'epc', 'matches', 'training']).map((t) => t.id)).toEqual(['stats', 'eval', 'matches', 'training']);
    });
});

describe('Autres bases laissée à son ancienne place', () => {
    const IDS = ['matches', 'tournaments', 'collections', 'search', 'analysis', 'comments', 'eval', 'reference', 'training', 'anki', 'duel', 'elsewhere', 'stats', 'transcription', 'metadata'];
    const DEFAULTS = IDS.map((id) => ({ id }));
    const run = (/** @type {string[]} */ order) => applyTabOrder(DEFAULTS, order).map((t) => t.id);
    test('est déplacée seule après Transcription, le reste intact', () => {
        const expected = IDS.filter((id) => id !== 'elsewhere');
        expected.splice(expected.indexOf('transcription') + 1, 0, 'elsewhere');
        expect(run(IDS)).toEqual(expected);
    });
    test('ne se redéclenche pas une fois déplacée', () => {
        const once = run(IDS);
        expect(run(once)).toEqual(once);
    });
    test('une place choisie ailleurs est gardée', () => {
        const mine = ['elsewhere', ...IDS.filter((id) => id !== 'elsewhere')];
        expect(run(mine)).toEqual(mine);
    });
});

describe('ordre par défaut du catalogue', () => {
    test('Référence entre Eval et Entraînement, Autres bases entre Transcription et Métadonnées', async () => {
        const { TABS } = await import('../services/tabCatalog.js');
        const ids = TABS.map((t) => t.id);
        expect(ids.indexOf('reference')).toBe(ids.indexOf('eval') + 1);
        expect(ids.indexOf('training')).toBe(ids.indexOf('reference') + 1);
        expect(ids.indexOf('elsewhere')).toBe(ids.indexOf('transcription') + 1);
        expect(ids.indexOf('metadata')).toBe(ids.indexOf('elsewhere') + 1);
    });
});
