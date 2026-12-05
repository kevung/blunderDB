/**
 * Jacoby and Beaver change the value of the verdict, so their badges sit next to it: one per flag
 * set, Jacoby first, and none for a rule the schema does not store.
 */

import { describe, test, expect, afterEach } from 'vitest';
import { render, cleanup } from '@testing-library/svelte';
import CubeVerdictTable from '../components/CubeVerdictTable.svelte';
import { cubeDecision } from '../utils/cubeDecision.js';

const money = { cubeless: 0.4, no_double: 0.55, double_take: 0.71, double_pass: 1.0, verdict: 'double_take' };

describe('CubeVerdictTable — Jacoby/Beaver badges', () => {
    afterEach(cleanup);

    test.each([
        [{}, []],
        [{ jacoby: true }, ['Jacoby']],
        [{ beaver: true }, ['Beaver']],
        [{ jacoby: true, beaver: true }, ['Jacoby', 'Beaver']]
    ])('%o shows %o', (flags, expected) => {
        const { container } = render(CubeVerdictTable, {
            props: { decision: cubeDecision({ isRace: true, race: { money } }), showInfo: false, ...flags }
        });
        expect([...container.querySelectorAll('.rule-badge')].map((el) => el.textContent)).toEqual(expected);
        if (expected.length === 0) expect(container.querySelector('.cube-rules')).toBeNull();
    });
});
