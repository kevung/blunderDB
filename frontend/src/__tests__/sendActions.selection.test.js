import { describe, test, expect, vi, beforeEach } from 'vitest';

const transfer = vi.hoisted(() => ({ copyToGroup: vi.fn(), transferToGroup: vi.fn(), addToBasket: vi.fn() }));
vi.mock('../services/transferService.js', () => transfer);
vi.mock('../services/databaseService.js', () => ({ setStatusBarMessage: vi.fn() }));
vi.mock('../../wailsjs/go/database/Database.js', () => ({ AddPositionToCollection: vi.fn() }));

const { sendContext } = await import('../services/sendActions.js');
const { activeGroupId } = await import('../stores/groupActivityStore.js');

/** The « Envoyer » menu of a row: the row alone, or the multiple selection it belongs to. */
describe('the send group of a selected row', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        activeGroupId.set(1);
    });

    const selection = [
        { id: 4, label: 'A – B' },
        { id: 7, label: 'C – D' }
    ];

    test('a row of the selection sends the whole selection in one transfer, and all of it to the lot', () => {
        const send = sendContext('match', 7, 'C – D', selection);
        send.do.copyTo(2);
        expect(transfer.copyToGroup).not.toHaveBeenCalled();
        expect(transfer.transferToGroup).toHaveBeenCalledWith(2, [
            { group: 1, kind: 'match', id: 4, label: 'A – B' },
            { group: 1, kind: 'match', id: 7, label: 'C – D' }
        ]);
        send.do.addToLot();
        expect(transfer.addToBasket.mock.calls.map((c) => c[0].id)).toEqual([4, 7]);
    });

    test('a row outside the selection sends itself alone', () => {
        const send = sendContext('match', 9, 'E – F', selection);
        send.do.copyTo(2);
        expect(transfer.transferToGroup).not.toHaveBeenCalled();
        expect(transfer.copyToGroup).toHaveBeenCalledWith(2, { group: 1, kind: 'match', id: 9, label: 'E – F' });
        send.do.addToLot();
        expect(transfer.addToBasket.mock.calls.map((c) => c[0].id)).toEqual([9]);
    });
});

/** The positions selected in a collection go together, as the rows of a list do. */
describe('the send group of a selected position', () => {
    test('a position row of the selection copies the whole selection in one transfer', async () => {
        vi.clearAllMocks();
        activeGroupId.set(1);
        const { positionContext } = await import('../services/positionActions.js');
        const ctx = positionContext({
            positionId: 7,
            selection: [
                { id: 4, label: '#4' },
                { id: 7, label: '#7' }
            ]
        });
        ctx.do.copyTo(2);
        expect(transfer.transferToGroup).toHaveBeenCalledWith(2, [
            { group: 1, kind: 'position', id: 4, label: '#4' },
            { group: 1, kind: 'position', id: 7, label: '#7' }
        ]);
    }, 30000);
});
