/**
 * documentSheetCell.test.js — une cellule de la planche dont le diagramme n'a pas d'original
 * (police de plateau) montre le plateau redessiné, pas un cadre vide.
 */
import { describe, test, expect, vi, afterEach } from 'vitest';
import { render, cleanup, waitFor } from '@testing-library/svelte';

const image = vi.fn();
vi.mock('../services/documentImportService.js', () => ({
    diagramImage: (/** @type {any[]} */ ...a) => image(...a),
    positionOfXGID: vi.fn(async () => ({}))
}));
vi.mock('../services/diagramService.js', () => ({ renderPositionSVG: () => '<svg data-x="1"></svg>' }));
import DocumentSheetCell from '../components/DocumentSheetCell.svelte';

const entry = { rank: 1, page: 1, reference: 'p. 1, Problem 1', position: 'XGID=x', state: /** @type {const} */ ('sure'), verified: false, fields: [] };

describe('DocumentSheetCell', () => {
    afterEach(() => cleanup());

    test('without an original, the redrawn board stands in', async () => {
        image.mockResolvedValue('');
        const { findByTestId } = render(DocumentSheetCell, { entry, stateLabel: 'sure', onclick: () => {} });
        expect(await findByTestId('document-sheet-redrawn')).toBeTruthy();
    });

    test('with an original, it is the one shown', async () => {
        image.mockResolvedValue('data:image/png;base64,AAAA');
        const { container, queryByTestId } = render(DocumentSheetCell, { entry, stateLabel: 'sure', onclick: () => {} });
        await waitFor(() => expect(container.querySelector('img')).toBeTruthy());
        expect(queryByTestId('document-sheet-redrawn')).toBeNull();
    });
});
