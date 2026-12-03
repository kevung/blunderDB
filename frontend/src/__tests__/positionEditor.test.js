/**
 * positionEditor.test.js — le plateau éditable autonome : l'XGID lu n'est pas une correction,
 * un clic en est une, et les comptes de pions suivent.
 */
import { describe, test, expect, vi, afterEach } from 'vitest';
import { render, cleanup, fireEvent, waitFor } from '@testing-library/svelte';

const points = Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 }));
points[1] = { checkers: 2, color: 0 };
points[6] = { checkers: 13, color: 0 };
points[24] = { checkers: 15, color: 1 };
const position = { board: { points, bearoff: [0, 0] }, cube: { owner: -1, value: 0 }, dice: [3, 1], score: [5, 5], player_on_roll: 0, decision_type: 0, has_jacoby: 0, has_beaver: 0 };

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    ParsePositionText: vi.fn(async () => ({ position: structuredClone(position) }))
}));

import PositionEditor from '../components/PositionEditor.svelte';

afterEach(cleanup);

describe('PositionEditor', () => {
    test('counts each side, emits nothing on load, emits the corrected XGID on a click', async () => {
        const onchange = vi.fn();
        const { getByTestId } = render(PositionEditor, { xgid: 'XGID=given', orientation: 'right', onchange });
        await waitFor(() => expect(getByTestId('position-editor-count-0').textContent).toContain('15'));
        expect(getByTestId('position-editor-count-1').textContent).toContain('15');
        expect(onchange).not.toHaveBeenCalled();

        // Le premier pion du point 1 (en bas à droite, orientation 'right') dans le dessin 360 × 263.
        const surface = getByTestId('position-editor-surface');
        await fireEvent.mouseDown(surface, { clientX: 305, clientY: 235, button: 0 });
        await fireEvent.mouseUp(surface, { clientX: 305, clientY: 235, button: 0 });

        await waitFor(() => expect(onchange).toHaveBeenCalledTimes(1));
        const [xgid, counts] = onchange.mock.calls[0];
        expect(xgid).toMatch(/^-A----M/);
        expect(counts).toEqual({ onBoard: [14, 15], off: [1, 0] });
        expect(getByTestId('position-editor-count-0').textContent).toContain('14');
    });

    test('the last XGID field (max cube) comes out as it went in', async () => {
        const onchange = vi.fn();
        const { getByTestId } = render(PositionEditor, { xgid: 'XGID=-b----E-C---eE---c-e----B-:0:0:1:31:5:5:0:9:10', orientation: 'right', onchange });
        await waitFor(() => expect(getByTestId('position-editor-count-0').textContent).toContain('15'));
        const surface = getByTestId('position-editor-surface');
        await fireEvent.mouseDown(surface, { clientX: 305, clientY: 235, button: 0 });
        await fireEvent.mouseUp(surface, { clientX: 305, clientY: 235, button: 0 });
        await waitFor(() => expect(onchange).toHaveBeenCalledTimes(1));
        expect(onchange.mock.calls[0][0]).toMatch(/:10$/);
    });

    test('a click lands on the right point when the board is scaled by CSS', async () => {
        const onchange = vi.fn();
        const { getByTestId } = render(PositionEditor, { xgid: 'XGID=given', orientation: 'right', onchange });
        await waitFor(() => expect(getByTestId('position-editor-count-0').textContent).toContain('15'));
        const surface = getByTestId('position-editor-surface');
        // Le dessin 360 x 263 est affiché à 720 x 526 : la boite du SVG est deux fois plus grande.
        surface.getBoundingClientRect = () => ({ left: 100, top: 50, width: 720, height: 526, right: 820, bottom: 576, x: 100, y: 50, toJSON() {} });
        await fireEvent.mouseDown(surface, { clientX: 100 + 610, clientY: 50 + 470, button: 0 });
        await fireEvent.mouseUp(surface, { clientX: 100 + 610, clientY: 50 + 470, button: 0 });
        await waitFor(() => expect(onchange).toHaveBeenCalledTimes(1));
    });

    test('a point can be filled on a full side: the count goes over 15 until a checker is removed', async () => {
        const onchange = vi.fn();
        const { getByTestId } = render(PositionEditor, { xgid: 'XGID=given', orientation: 'right', onchange });
        await waitFor(() => expect(getByTestId('position-editor-count-0').textContent).toContain('15'));
        const surface = getByTestId('position-editor-surface');
        // Le point 3 (vide), bas du damier, pour le joueur 0 : le clic gauche y pose un pion.
        await fireEvent.mouseDown(surface, { clientX: 220, clientY: 235, button: 0 });
        await fireEvent.mouseUp(surface, { clientX: 220, clientY: 235, button: 0 });
        await waitFor(() => expect(onchange).toHaveBeenCalledTimes(1));
        expect(onchange.mock.calls[0][1].onBoard[0]).toBe(16);
    });
});
