/**
 * Le verdict de videau stocké par un moteur, dans la langue du lecteur : les écritures d'XG, de
 * GNUbg, de BGBlitz et des moteurs locaux désignent les quatre mêmes décisions.
 */
import { describe, test, expect } from 'vitest';
import { get } from 'svelte/store';
import { cubeVerdictText } from '../utils/cubeDecision.js';
import { setLanguage, t } from '../i18n';

describe('cubeVerdictText', () => {
    test.each([
        ['No Double', 'Pas de double'],
        ['No double, take', 'Pas de double'],
        ['No Redouble', 'Pas de double'],
        ['Double, Take', 'Double, prend'],
        ['Double/Take', 'Double, prend'],
        ['Double, Pass', 'Double, passe'],
        ['Too good to double, pass', 'Trop bon pour doubler'],
        ['Double, Beaver', 'Double, Beaver'],
        ['', '']
    ])('%s', async (stored, said) => {
        await setLanguage('fr');
        expect(cubeVerdictText(stored, get(t))).toBe(said);
    });
});
