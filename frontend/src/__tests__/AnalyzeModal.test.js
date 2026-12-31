/**
 * Le lancement d'une analyse : la portée reçue, le moteur préréglé, le compte qui ouvre ses
 * positions, la durée tirée du débit mesuré, et ce que le moteur reçoit.
 */
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent, waitFor } from '@testing-library/svelte';
import { get } from 'svelte/store';

const mocks = vi.hoisted(() => ({
    AnalysisScopeIDs: vi.fn(),
    CancelAnalysisScope: vi.fn(() => Promise.resolve()),
    StartAnalysis: vi.fn(() => Promise.resolve(4)),
    SaveAnalysisEngine: vi.fn(() => Promise.resolve()),
    GetAnalysisRates: vi.fn(() => Promise.resolve(/** @type {Record<string, number>} */ ({}))),
    AnalysisNatures: vi.fn((ids) => Promise.resolve(/** @type {Record<string, number>} */ ({ contact: ids.length }))),
    IsReadOnly: vi.fn(() => Promise.resolve(false)),
    openPositionIDs: vi.fn()
}));
vi.mock('../../wailsjs/go/gui/App.js', async (original) => ({
    .../** @type {object} */ (await original()),
    AnalysisScopeIDs: mocks.AnalysisScopeIDs,
    CancelAnalysisScope: mocks.CancelAnalysisScope,
    StartAnalysis: mocks.StartAnalysis,
    AnalysisNatures: mocks.AnalysisNatures,
    RolloutPresets: () => Promise.resolve(['fast', 'standard'].map((name) => ({ name, settings: { max_games: name === 'fast' ? 324 : 1296 } }))),
    AnalysisEngines: () =>
        Promise.resolve([
            { name: 'Grebe', levels: [{ name: 'Quick' }, { name: 'Smart' }] },
            { name: 'Other', levels: [{ name: 'Quick' }] }
        ])
}));
vi.mock('../../wailsjs/go/main/Config.js', async (original) => ({
    .../** @type {object} */ (await original()),
    GetAnalysisSettings: () => Promise.resolve({ engine: 'Grebe', level: 'Smart', candidates: 5, unchosen: true }),
    SaveAnalysisEngine: mocks.SaveAnalysisEngine,
    GetAnalysisRates: mocks.GetAnalysisRates
}));
vi.mock('../../wailsjs/go/database/Database.js', async (original) => ({ .../** @type {object} */ (await original()), IsReadOnly: mocks.IsReadOnly }));
vi.mock('../services/positionLoader.js', () => ({ openPositionIDs: mocks.openPositionIDs }));

import AnalyzeModal from '../components/AnalyzeModal.svelte';
import { analysisOfferStore, offerMatches, offerBrowsed, offerPositions, roughDuration, secondsFor } from '../services/analysisLauncher.js';
import { confirmModalStore } from '../services/confirmService.js';
import { answerConfirm } from './confirmHelper.js';
import { searchEmptyStore } from '../stores/searchParamsStore.js';
import { statusBarModeStore, statusBarTextStore } from '../stores/uiStore.js';
import { matchContextStore } from '../stores/positionStore.js';
import '../services/modeMachine.js';
import { databasePathStore } from '../stores/databaseStore.js';

/** @param {number[]} missing @param {number[]} [beside] those only another source analysed */
const counts = (missing, beside = []) => mocks.AnalysisScopeIDs.mockImplementation((r) => Promise.resolve(r.scope.cover === 'other' ? [...missing, ...beside] : missing));

beforeEach(() => {
    vi.clearAllMocks();
    counts([3, 5, 8]);
    mocks.GetAnalysisRates.mockResolvedValue({});
    mocks.IsReadOnly.mockResolvedValue(false);
    databasePathStore.set('/tmp/a.db');
    analysisOfferStore.set(null);
});
afterEach(cleanup);

describe('AnalyzeModal', () => {
    test('le choix par défaut part tel quel, sur les positions sans analyse', async () => {
        const { getByTestId, queryByTestId } = render(AnalyzeModal);
        offerMatches([4], 'Ann – Bob');
        await waitFor(() => expect(getByTestId('analyze-count').textContent).toBe('3'));
        expect(getByTestId('analyze-object').textContent).toBe('Ann – Bob');
        expect(queryByTestId('analyze-time')).toBeNull();
        await fireEvent.click(getByTestId('analyze-go'));
        await waitFor(() => expect(get(analysisOfferStore)).toBeNull());
        expect(mocks.StartAnalysis).toHaveBeenCalledWith(
            expect.objectContaining({ scope: { matches: [4], cover: 'missing' }, label: 'Ann – Bob', settings: { engine: 'Grebe', level: 'Smart', candidates: 0, unchosen: true } })
        );
        expect(mocks.SaveAnalysisEngine).not.toHaveBeenCalled();
    });

    test('un autre moteur et les autres sources recomptent, et le choix est retenu', async () => {
        mocks.GetAnalysisRates.mockResolvedValue({ contact: 0.05 });
        const { getByTestId } = render(AnalyzeModal);
        offerPositions([3, 5, 8, 9], 's E>100');
        await waitFor(() => expect(getByTestId('analyze-count').textContent).toBe('3'));
        await fireEvent.change(getByTestId('analyze-engine'), { target: { value: 'Other|Quick' } });
        await fireEvent.click(getByTestId('analyze-others'));
        await waitFor(() => expect(mocks.AnalysisScopeIDs).toHaveBeenLastCalledWith(expect.objectContaining({ scope: { positions: [3, 5, 8, 9], cover: 'other' } })));
        await waitFor(() => expect(getByTestId('analyze-time').textContent).toContain('1'));
        await fireEvent.click(getByTestId('analyze-go'));
        await waitFor(() => expect(mocks.StartAnalysis).toHaveBeenCalled());
        expect(mocks.SaveAnalysisEngine).toHaveBeenCalledWith('Other', 'Quick');
        expect(mocks.StartAnalysis).toHaveBeenCalledWith(expect.objectContaining({ settings: expect.objectContaining({ engine: 'Other', level: 'Quick', unchosen: false }) }));
    });

    test('un rollout compte celles qui ne le portent pas, et ne devient pas le moteur des analyses', async () => {
        const { getByTestId, queryByTestId } = render(AnalyzeModal);
        offerMatches([4], 'Ann – Bob');
        await waitFor(() => expect(getByTestId('analyze-count').textContent).toBe('3'));
        mocks.AnalysisScopeIDs.mockImplementation((r) => Promise.resolve(r.rollout === 'fast' ? [3, 5, 8, 9] : []));
        await fireEvent.change(getByTestId('analyze-engine'), { target: { value: '||fast' } });
        await waitFor(() => expect(getByTestId('analyze-count').textContent).toBe('4'));
        expect(queryByTestId('analyze-others')).toBeNull();
        expect(mocks.GetAnalysisRates).toHaveBeenLastCalledWith('Grebe', 'rollout-fast');
        // Asked first, its duration unknown or not; a no leaves the dialog as it was.
        await fireEvent.click(getByTestId('analyze-go'));
        await waitFor(() => expect(get(confirmModalStore)?.message).toBe('Roll out 4 positions, at most 324 games each? This can take hours; cancelling keeps what is done.'));
        await answerConfirm(false);
        await waitFor(() => expect(/** @type {HTMLButtonElement} */ (getByTestId('analyze-go')).disabled).toBe(false));
        expect(mocks.StartAnalysis).not.toHaveBeenCalled();
        await fireEvent.click(getByTestId('analyze-go'));
        await waitFor(() => expect(get(confirmModalStore)).not.toBeNull());
        await answerConfirm(true);
        await waitFor(() => expect(mocks.StartAnalysis).toHaveBeenCalledWith(expect.objectContaining({ rollout: 'fast', settings: expect.objectContaining({ engine: 'Grebe', level: 'Smart' }) })));
        expect(mocks.SaveAnalysisEngine).not.toHaveBeenCalled();
    });

    test('le compte ouvre les positions', async () => {
        const { getByTestId } = render(AnalyzeModal);
        offerMatches([4], '');
        await waitFor(() => expect(getByTestId('analyze-count').tagName).toBe('BUTTON'));
        await fireEvent.click(getByTestId('analyze-count'));
        expect(mocks.openPositionIDs).toHaveBeenCalledWith([3, 5, 8], expect.objectContaining({ comeBack: true }));
        expect(get(analysisOfferStore)).toBeNull();
    });

    test('rien à analyser, ou une bibliothèque en lecture seule : rien ne se lance', async () => {
        counts([]);
        const { getByTestId } = render(AnalyzeModal);
        offerMatches([4], '');
        await waitFor(() => expect(getByTestId('analyze-count').textContent).toBe('0'));
        expect(/** @type {HTMLButtonElement} */ (getByTestId('analyze-go')).disabled).toBe(true);
        analysisOfferStore.set(null);
        mocks.IsReadOnly.mockResolvedValue(true);
        counts([3]);
        offerMatches([5], '');
        await waitFor(() => expect(getByTestId('analyze-count').textContent).toBe('1'));
        expect(/** @type {HTMLButtonElement} */ (getByTestId('analyze-go')).disabled).toBe(true);
    });

    test("tout est analysé par une autre source : la fenêtre le dit, et propose l'autre avis", async () => {
        counts([], [3, 5]);
        const { getByTestId } = render(AnalyzeModal);
        offerMatches([4], 'Ann – Bob');
        await waitFor(() => expect(getByTestId('analyze-beside').textContent).toBe('2'));
        expect(getByTestId('analyze-count').textContent).toBe('0');
        const go = /** @type {HTMLButtonElement} */ (getByTestId('analyze-go'));
        await waitFor(() => expect(go.disabled).toBe(false));
        expect(/** @type {HTMLInputElement} */ (getByTestId('analyze-others')).checked).toBe(true);
        await fireEvent.click(getByTestId('analyze-beside'));
        expect(mocks.openPositionIDs).toHaveBeenCalledWith([3, 5], expect.objectContaining({ comeBack: true }));
    });

    test('Analyser a le focus, Entrée lance ; tenue depuis la commande, elle ne lance rien', async () => {
        const { getByTestId } = render(AnalyzeModal);
        offerMatches([4], '');
        await waitFor(() => expect(document.activeElement).toBe(getByTestId('analyze-go')));
        const go = getByTestId('analyze-go');
        expect(await fireEvent.keyDown(go, { key: 'Enter', repeat: true })).toBe(false);
        const others = getByTestId('analyze-others');
        others.focus();
        await fireEvent.keyDown(others, { key: 'Enter', repeat: true });
        expect(mocks.StartAnalysis).not.toHaveBeenCalled();
        await fireEvent.keyDown(others, { key: 'Enter' });
        await waitFor(() => expect(mocks.StartAnalysis).toHaveBeenCalledOnce());
    });

    test('changer de niveau, ou cocher les autres, ne relit pas la portée ; fermer arrête la lecture', async () => {
        const { getByTestId } = render(AnalyzeModal);
        offerMatches([4], '');
        await waitFor(() => expect(getByTestId('analyze-beside').textContent).toBe('0'));
        const reads = mocks.AnalysisScopeIDs.mock.calls.length;
        expect(reads).toBe(2);
        await fireEvent.change(getByTestId('analyze-engine'), { target: { value: 'Grebe|Quick' } });
        await fireEvent.click(getByTestId('analyze-others'));
        expect(mocks.AnalysisScopeIDs).toHaveBeenCalledTimes(reads);
        await fireEvent.change(getByTestId('analyze-engine'), { target: { value: 'Other|Quick' } });
        await waitFor(() => expect(mocks.AnalysisScopeIDs).toHaveBeenCalledTimes(reads + 1));
        mocks.CancelAnalysisScope.mockClear();
        analysisOfferStore.set(null);
        await waitFor(() => expect(mocks.CancelAnalysisScope).toHaveBeenCalled());
    });

    test('la bibliothèque entière ne lit les autres sources que demandées', async () => {
        const { getByTestId, queryByTestId } = render(AnalyzeModal);
        analysisOfferStore.set({ reach: {}, label: 'Bibliothèque' });
        await waitFor(() => expect(getByTestId('analyze-count').textContent).toBe('3'));
        expect(mocks.AnalysisScopeIDs).toHaveBeenCalledOnce();
        expect(queryByTestId('analyze-beside')).toBeNull();
    });

    test('une liste vide ne devient pas toute la bibliothèque', () => {
        offerPositions([], 'x');
        expect(get(analysisOfferStore)).toBeNull();
    });
});

test('roughDuration arrondit à une unité, deux passé une heure', () => {
    expect(roughDuration(1)).toMatch(/^5\D/);
    expect(roughDuration(58)).toMatch(/^1\D/);
    expect(roughDuration(90)).toMatch(/^1\D+30\D/);
    expect(roughDuration(125)).toMatch(/^2\D+$/);
    expect(roughDuration(12 * 60)).toMatch(/^12\D/);
    expect(roughDuration(80 * 60)).toMatch(/^1\D+20\D/);
});

describe('secondsFor', () => {
    const at = { engine: 'Grebe', level: 'Smart' };
    const ids = Array.from({ length: 1000 }, (_, i) => i + 1);

    test('chaque nature à sa vitesse, sur un échantillon de la liste', async () => {
        mocks.GetAnalysisRates.mockResolvedValue({ contact: 10, race: 1 });
        mocks.AnalysisNatures.mockResolvedValueOnce({ contact: 250, race: 250 });
        expect(await secondsFor(ids, at)).toBeCloseTo(500 / 10 + 500 / 1);
        expect(mocks.AnalysisNatures.mock.calls[0][0]).toHaveLength(500);
    });

    test('rien quand l’essentiel est d’une nature jamais mesurée', async () => {
        mocks.GetAnalysisRates.mockResolvedValue({ contact: 10 });
        mocks.AnalysisNatures.mockResolvedValueOnce({ contact: 100, race: 400 });
        expect(await secondsFor(ids, at)).toBeNull();
    });
});

test('une recherche sans résultat ne propose aucune portée', async () => {
    searchEmptyStore.set(true);
    await offerBrowsed();
    expect(get(analysisOfferStore)).toBeNull();
    expect(get(statusBarTextStore)).toMatchObject({ i18nKey: 'status.noMatchingPositions' });
    searchEmptyStore.set(false);
});

test('dans un match, une recherche sans résultat ne propose pas le match ; un match ouvert ensuite, si', async () => {
    const open = (/** @type {number} */ matchID) => {
        matchContextStore.set(/** @type {any} */ ({ isMatchMode: true, matchID, movePositions: [], currentIndex: 0, player1Name: 'Ann', player2Name: 'Bob' }));
        statusBarModeStore.set('MATCH');
    };
    open(4);
    searchEmptyStore.set(true);
    await offerBrowsed();
    expect(get(analysisOfferStore)).toBeNull();
    open(5);
    await offerBrowsed();
    expect(get(analysisOfferStore)?.reach).toEqual({ matches: [5] });
    statusBarModeStore.set('NORMAL');
});
