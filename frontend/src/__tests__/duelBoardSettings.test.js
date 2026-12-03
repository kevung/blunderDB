/**
 * Les réglages du plateau d'un Duel (Réglages > Duel) : lus de la configuration de l'application,
 * jamais du formulaire du Duel ; jamais choisie, la vitesse suit la préférence du système.
 */
import { describe, test, expect, afterEach, vi } from 'vitest';
import { get } from 'svelte/store';

vi.mock('../../wailsjs/go/main/Config.js', () => ({
    GetDuelAnimation: vi.fn(() => Promise.resolve('')),
    SaveDuelAnimation: vi.fn(() => Promise.resolve()),
    GetDuelClickValidate: vi.fn(() => Promise.resolve(false)),
    SaveDuelClickValidate: vi.fn(() => Promise.resolve())
}));

import { GetDuelAnimation, SaveDuelAnimation, GetDuelClickValidate, SaveDuelClickValidate } from '../../wailsjs/go/main/Config.js';
import { duelAnimationStore, duelClickValidateStore } from '../stores/duelStore.js';
import { initDuelBoardSettings, setDuelAnimation, setDuelClickValidate } from '../services/duelBoardSettings.js';

const matchMedia = globalThis.matchMedia;
afterEach(() => {
    globalThis.matchMedia = matchMedia;
    duelAnimationStore.set('normal');
    duelClickValidateStore.set(false);
    vi.clearAllMocks();
});

describe('the Duel board settings', () => {
    test('never chosen: normal pace, and no background validation', async () => {
        duelAnimationStore.set('slow');
        await initDuelBoardSettings();
        expect(get(duelAnimationStore)).toBe('normal');
        expect(get(duelClickValidateStore)).toBe(false);
    });

    test('never chosen, the system asking for no motion: none', async () => {
        globalThis.matchMedia = /** @type {any} */ ((/** @type {string} */ q) => ({ matches: q.includes('reduce') }));
        await initDuelBoardSettings();
        expect(get(duelAnimationStore)).toBe('off');
    });

    test('a saved choice is read back, an unknown speed is not', async () => {
        vi.mocked(GetDuelAnimation).mockResolvedValueOnce('fast');
        vi.mocked(GetDuelClickValidate).mockResolvedValueOnce(true);
        await initDuelBoardSettings();
        expect(get(duelAnimationStore)).toBe('fast');
        expect(get(duelClickValidateStore)).toBe(true);
        vi.mocked(GetDuelAnimation).mockResolvedValueOnce('warp');
        await initDuelBoardSettings();
        expect(get(duelAnimationStore)).toBe('normal');
    });

    test('a change applies at once and is persisted', () => {
        setDuelAnimation('slow');
        setDuelClickValidate(true);
        expect(get(duelAnimationStore)).toBe('slow');
        expect(get(duelClickValidateStore)).toBe(true);
        expect(SaveDuelAnimation).toHaveBeenCalledWith('slow');
        expect(SaveDuelClickValidate).toHaveBeenCalledWith(true);
    });
});
