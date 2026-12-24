/**
 * EngineComparison.test.js — la comparaison inter-moteurs (#269, fiche I.13).
 *
 * Ce qui est vérifié : la bande ne s'affiche pas quand il n'y a rien à
 * comparer, elle nomme le désaccord quand il existe, et — le point qui compte
 * — le « meilleur coup » de chaque moteur est lu dans SA liste, et non dans la
 * liste fusionnée.
 */

import { describe, test, expect, afterEach } from 'vitest';
import { render, screen, cleanup } from '@testing-library/svelte';

import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { domain } from '../../wailsjs/go/models.js';
import { analysisRecord } from '../stores/analysisStore.js';
import EngineComparison from '../components/EngineComparison.svelte';

afterEach(cleanup);

describe('la comparaison inter-moteurs', () => {
    test("ne s'affiche pas avec un seul moteur", () => {
        const { container } = render(EngineComparison, {
            props: {
                kind: 'cube',
                analysis: { doublingCubeAnalysis: { analysisEngine: 'XG', bestCubeAction: 'Double, Take' } }
            }
        });
        expect(container.querySelector('.engine-comparison')).toBeNull();
    });

    test('nomme le désaccord sur le videau, dans la langue du lecteur', () => {
        render(EngineComparison, {
            props: {
                kind: 'cube',
                analysis: {
                    allCubeAnalyses: [
                        { analysisEngine: 'XG', analysisDepth: '4-ply', bestCubeAction: 'Double, Take' },
                        { analysisEngine: 'gammonNet', analysisDepth: '2-ply', bestCubeAction: 'No Double' }
                    ]
                }
            }
        });
        expect(screen.getByText('The engines disagree:')).toBeTruthy();
        expect(screen.getByText('Double, take')).toBeTruthy();
        expect(screen.getByText('No double')).toBeTruthy();
    });

    test("dit l'accord sans le crier", () => {
        render(EngineComparison, {
            props: {
                kind: 'cube',
                analysis: {
                    allCubeAnalyses: [
                        { analysisEngine: 'XG', bestCubeAction: 'No Double' },
                        { analysisEngine: 'GNUbg', bestCubeAction: 'No Double' }
                    ]
                }
            }
        });
        expect(screen.getByText('The engines agree:')).toBeTruthy();
    });

    // La forme que rend le store Go, écrite par TestTwoEngineAnalysisFixture : la liste
    // principale y est celle du premier moteur ; l'autre ne se lit que dans ses sources.
    test('deux moteurs qui préfèrent le même coup sont d’accord', () => {
        const saved = JSON.parse(readFileSync(resolve(__dirname, '../../../testdata/two_engine_analysis.json'), 'utf8'));
        const { container } = render(EngineComparison, { props: { kind: 'checker', analysis: analysisRecord(domain.PositionAnalysis.createFrom(saved)) } });
        expect(screen.getByText('The engines agree:')).toBeTruthy();
        expect([...container.querySelectorAll('.engine-answer')].map((e) => e.textContent)).toEqual(['24/23 13/9', '24/23 13/9']);
    });

    const sources = (/** @type {[string, string, [string, number][]][]} */ ...list) => ({
        allCheckerAnalyses: list.map(([analysisEngine, analysisDepth, moves]) => ({
            analysisEngine,
            analysisDepth,
            moves: moves.map(([move, equity]) => ({ move, equity, analysisEngine, analysisDepth }))
        }))
    });

    test('nomme le désaccord sur le coup, chacun avec le meilleur de sa source la plus profonde', () => {
        const analysis = sources(
            ['XG', '4-ply', [['13/7 8/7', 0.21]]],
            ['XG', '1-ply', [['24/18 13/12', 0.4]]],
            [
                'gammonNet',
                '2-ply',
                [
                    ['24/18 13/12', 0.19],
                    ['13/7 8/7', 0.11]
                ]
            ]
        );
        const { container } = render(EngineComparison, { props: { kind: 'checker', analysis } });
        expect(screen.getByText('The engines disagree:')).toBeTruthy();
        expect([...container.querySelectorAll('.engine-answer')].map((e) => e.textContent)).toEqual(['13/7 8/7', '24/18 13/12']);
    });

    test('un même coup écrit autrement n’est pas un désaccord', () => {
        render(EngineComparison, { props: { kind: 'checker', analysis: sources(['XG', '4-ply', [['8/7* 13/7', 0.2]]], ['gammonNet', '2-ply', [['13/7 8/7', 0.2]]]) } });
        expect(screen.getByText('The engines agree:')).toBeTruthy();
    });
});
