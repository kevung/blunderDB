/**
 * documentImport.live.test.js — la vérification pendant la lecture : chaque Relevé livré
 * remplace le précédent en gardant les décisions prises sur lui, et le Relevé final les reprend.
 */
import { describe, test, expect, beforeEach, vi } from 'vitest';
import { get } from 'svelte/store';

/** @type {Record<string, (p: any) => void>} */
const handlers = {};
/** @type {Set<string>} */
const decided = new Set();

/** @param {string} releve */
const sheetOf = (releve) => [{ rank: 1, page: 3, reference: 'p. 3', position: 'p1', state: 'to-verify', verified: decided.has(releve), fields: [], provisional: true }];
/** @param {number} pages */
const liveReleve = (pages) => JSON.stringify({ document: { partial: { pages, of: 10, live: true, provisional: ['figures', 'context'] }, defaults: { context: 'c', confirmed: false } }, entries: [] });

vi.mock('../../wailsjs/go/database/Database.js', () => ({
    DocumentSheet: vi.fn(async (/** @type {string} */ r) => sheetOf(r)),
    SetDocumentVerdicts: vi.fn(async (/** @type {string} */ _p, /** @type {string} */ r) => {
        const out = r.replace('"live":true', '"live":true,"v":1');
        decided.add(out);
        return out;
    }),
    ConfirmDocumentReleve: vi.fn(async (/** @type {string} */ r) => r),
    CarryDocumentVerdicts: vi.fn(async (/** @type {string} */ _p, /** @type {string} */ r) => {
        decided.add(r);
        return { releve: r, carried: { entries: 1, lost: [], defaults: false, direction: false, defaultsChanged: false, directionChanged: false } };
    })
}));
vi.mock('../../wailsjs/runtime/runtime.js', () => ({
    EventsOn: vi.fn((/** @type {string} */ name, /** @type {(p: any) => void} */ f) => {
        handlers[name] = f;
        return () => delete handlers[name];
    })
}));

const Database = await import('../../wailsjs/go/database/Database.js');
const { followLive, receiveLive, setLiveVerdicts, carryLive } = await import('../services/documentLiveService.js');
const { documentImportStore, initialDocumentImport } = await import('../stores/documentImportStore.js');

describe('vérifier pendant la lecture', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        decided.clear();
        documentImportStore.set(initialDocumentImport());
    });

    test('un Relevé livré arrive dans le store, ses entrées provisoires et son contexte proposé', async () => {
        const off = followLive();
        handlers['document-analyze:live'](liveReleve(4));
        await receiveLive(liveReleve(5));
        const live = get(documentImportStore).live;
        expect(live?.pages).toBe(5);
        expect(live?.of).toBe(10);
        expect(live?.provisional).toEqual(['figures', 'context']);
        expect(live?.defaults?.context).toBe('c');
        expect(live?.sheet[0].provisional).toBe(true);
        expect(Database.CarryDocumentVerdicts).not.toHaveBeenCalled();
        off();
        expect(handlers['document-analyze:live']).toBeUndefined();
    });

    test('un verdict posé pendant la lecture suit les livraisons puis le Relevé final', async () => {
        followLive();
        await receiveLive(liveReleve(4));
        await setLiveVerdicts([{ rank: 1, verdict: 'verified' }]);
        expect(Database.SetDocumentVerdicts).toHaveBeenCalledWith('', liveReleve(4), [{ rank: 1, verdict: 'verified' }]);
        const held = /** @type {any} */ (get(documentImportStore).live).releve;
        await receiveLive(liveReleve(8));
        expect(Database.CarryDocumentVerdicts).toHaveBeenLastCalledWith('', liveReleve(8), held);
        const final = await carryLive('{"final":1}');
        expect(final).toBe('{"final":1}');
        expect(Database.CarryDocumentVerdicts).toHaveBeenLastCalledWith('', '{"final":1}', liveReleve(8));
        const s = get(documentImportStore);
        expect(s.live).toBeNull();
        expect(s.carried?.entries).toBe(1);
    });

    test('sans décision, le Relevé final passe tel quel', async () => {
        followLive();
        await receiveLive(liveReleve(4));
        expect(await carryLive('{"final":1}')).toBe('{"final":1}');
        expect(Database.CarryDocumentVerdicts).not.toHaveBeenCalled();
        expect(get(documentImportStore).live).toBeNull();
    });

    test('un report refusé pendant la lecture garde la planche et ses décisions, et le dit', async () => {
        followLive();
        await receiveLive(liveReleve(4));
        await setLiveVerdicts([{ rank: 1, verdict: 'verified' }]);
        const held = /** @type {any} */ (get(documentImportStore).live).releve;
        vi.mocked(Database.CarryDocumentVerdicts).mockResolvedValueOnce(/** @type {any} */ ({ releve: liveReleve(8), carried: {}, warning: 'boom' }));
        await receiveLive(liveReleve(8));
        const s = get(documentImportStore);
        expect(s.live?.releve).toBe(held);
        expect(s.liveWarning).toContain('boom');
        await receiveLive(liveReleve(9));
        expect(get(documentImportStore).liveWarning).toBeNull();
    });

    test('un report qui échoue à la fin rend le Relevé final et le dit ; les entrées relues sont comptées', async () => {
        followLive();
        await receiveLive(liveReleve(4));
        await setLiveVerdicts([{ rank: 1, verdict: 'verified' }]);
        vi.mocked(Database.CarryDocumentVerdicts).mockRejectedValueOnce(new Error('boom'));
        expect(await carryLive('{"final":1}')).toBe('{"final":1}');
        expect(get(documentImportStore).carried?.warning).toBe('boom');

        await receiveLive(liveReleve(4));
        await setLiveVerdicts([{ rank: 1, verdict: 'verified' }]);
        vi.mocked(Database.CarryDocumentVerdicts).mockResolvedValueOnce(
            /** @type {any} */ ({ releve: '{"final":2}', carried: { entries: 1, reread: 2, lost: [], defaults: false, direction: false, defaultsChanged: false, directionChanged: false } })
        );
        expect(await carryLive('{"final":2}')).toBe('{"final":2}');
        const c = get(documentImportStore).carried;
        expect(c?.reread).toBe(2);
        expect(c?.warning).toBe('');
    });
});
