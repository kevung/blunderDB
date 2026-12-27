/**
 * A calibration in the theatre is shown on its mini board, with the marks the dedicated diagram
 * draws elsewhere. The draft is never touched, and the board is found again as it was, fold and
 * place, however the calibration ends.
 */

import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { get } from 'svelte/store';
import { tick } from 'svelte';

const readCheckerColor = vi.hoisted(() => vi.fn());
vi.mock('../services/checkerColor.js', () => ({ readCheckerColor }));

import VideoCalibration from '../components/VideoCalibration.svelte';
import TheatreMiniBoard from '../components/TheatreMiniBoard.svelte';
import { positionStore } from '../stores/positionStore.js';
import { quizPlayStore } from '../stores/quizPlayStore.js';
import { theatreAvailableStore, theatreStore, calibrationGuideStore, enterTheatre, exitTheatre } from '../services/transcriptionTheatre.js';
import { placeAside } from '../services/calibrationSchema.js';

const PANE = { w: 1280, h: 720 };
/** Both tables in click order (1, 6, 7, 12, 13, 18, 19, 24), the bottom player bearing off on the right. */
const CORNERS = [
    [0.9, 0.75],
    [0.53, 0.75],
    [0.47, 0.75],
    [0.1, 0.75],
    [0.2, 0.15],
    [0.475, 0.15],
    [0.525, 0.15],
    [0.8, 0.15]
];
const CHECKER = [0.56, 0.7];
const PLACE = JSON.stringify({ x: 0.7, y: 0.6, size: 'm' });
const position = {
    board: { points: Array.from({ length: 26 }, () => ({ checkers: 0, color: -1 })), bearoff: [0, 0] },
    cube: { owner: -1, value: 0 },
    dice: [3, 1],
    score: [7, 7],
    player_on_roll: 0,
    decision_type: 0
};

const video = { videoWidth: 1280, videoHeight: 720, currentTime: 10, currentSrc: 'x', seeking: false, pause: vi.fn(), style: { transform: '' } };

beforeEach(async () => {
    localStorage.clear();
    localStorage.setItem('blunderdb.theatre.board', PLACE);
    readCheckerColor.mockReset().mockResolvedValue('light');
    vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(PANE.w);
    vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(PANE.h);
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function () {
        // @ts-ignore -- the element measured
        return this.classList.contains('calib-bar') ? new DOMRect(900, 6, 374, 24) : new DOMRect(0, 0, PANE.w, PANE.h);
    });
    positionStore.set(/** @type {any} */ (position));
    theatreAvailableStore.set(true);
    await enterTheatre();
});
afterEach(async () => {
    cleanup();
    await exitTheatre();
    theatreAvailableStore.set(false);
    positionStore.set(/** @type {any} */ (null));
    vi.restoreAllMocks();
});

function open(player = 'Alice') {
    const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video), player } });
    const b = render(TheatreMiniBoard);
    return { ...r, board: b };
}
/** @param {any} r @param {number[]} f */
async function click(r, f) {
    const p = f.map((v, i) => [PANE.w, PANE.h][i] * (0.5 + (v - 0.5) / 1.1));
    const el = r.getByTestId('calibration-capture');
    await fireEvent.pointerMove(el, { clientX: p[0], clientY: p[1] });
    await fireEvent.pointerDown(el, { clientX: p[0], clientY: p[1], button: 0 });
}
const style = (/** @type {any} */ r) => must(r.getByTestId('theatre-board').getAttribute('style'));

describe('a calibration in the theatre', () => {
    test('the mini board shows the opening position and the clicks, the diagram is not there', async () => {
        const r = open();
        const changes = vi.fn();
        const stop = positionStore.subscribe(changes);
        const plays = vi.fn();
        const stopPlays = quizPlayStore.subscribe(plays);
        // two.js numbers its nodes anew at each drawing.
        const drawn = () => r.getByTestId('theatre-board').innerHTML.replace(/two-\d+/g, '');
        const before = drawn();
        const place = style(r);

        await fireEvent.click(r.getByTestId('calibration-start'));
        expect(r.queryByTestId('calibration-schema')).toBeNull();
        const marks = () => r.getByTestId('theatre-board-calibration').dataset;
        for (const [i, p] of CORNERS.entries()) {
            expect(marks().next).toBe(String([1, 6, 7, 12, 13, 18, 19, 24][i]));
            expect(r.queryAllByTestId('calibration-schema-done')).toHaveLength(i);
            await click(r, p);
        }
        expect(marks()).toMatchObject({ next: '', home: 'right' });
        // Any of them, on any point: one put forward per point that holds some, the corners gone.
        expect(r.getByTestId('calibration-schema-checker').childNodes.length).toBeGreaterThanOrEqual(8);
        expect(r.queryAllByTestId('calibration-schema-done')).toHaveLength(0);
        await click(r, CHECKER);

        expect(r.queryByTestId('theatre-board-calibration')).toBeNull();
        expect(drawn()).toBe(before);
        expect(style(r)).toBe(place);
        expect(localStorage.getItem('blunderdb.theatre.board')).toBe(PLACE);
        // The draft's own position and play never heard of it.
        expect(changes).toHaveBeenCalledTimes(1);
        expect(plays).toHaveBeenCalledTimes(1);
        stop();
        stopPlays();
    });

    test.each(['finished', 'cancelled', 'escaped'])('folded, it opens for the clicks and folds again: %s', async (end) => {
        const r = open();
        await fireEvent.click(r.getByTestId('theatre-board-hide'));
        const tab = r.getByTestId('theatre-board-show').getAttribute('style');
        await fireEvent.click(r.getByTestId('calibration-start'));
        expect(r.getByTestId('theatre-board-calibration')).toBeTruthy();
        await click(r, CORNERS[0]);
        if (end === 'finished') for (const p of [...CORNERS.slice(1), CHECKER]) await click(r, p);
        else if (end === 'cancelled') await fireEvent.click(r.getByTestId('calibration-cancel'));
        else await fireEvent.keyDown(window, { key: 'Escape' });
        expect(r.queryByTestId('theatre-board')).toBeNull();
        expect(r.getByTestId('theatre-board-show').getAttribute('style')).toBe(tab);
        // Escape ended the calibration, not the theatre.
        expect(get(theatreStore)).toBe(true);
        await fireEvent.click(r.getByTestId('theatre-board-show'));
        expect(r.getByTestId('theatre-board-hide')).toBeTruthy();
    });

    test('it steps out of the way of the pointer, then back', async () => {
        const r = open();
        await fireEvent.click(r.getByTestId('calibration-start'));
        await click(r, CORNERS[0]);
        const left = () => parseInt(r.getByTestId('theatre-board').style.left);
        // Its place, 896 to 1236, is over the corner just clicked.
        expect(left()).toBeLessThan(400);
        await click(r, CORNERS[1]);
        await click(r, CORNERS[2]);
        await click(r, CORNERS[3]);
        expect(left()).toBe(896);
    });

    test('the theatre left in the middle, the diagram takes over and the clicks are kept', async () => {
        const r = open();
        await fireEvent.click(r.getByTestId('calibration-start'));
        await click(r, CORNERS[0]);
        await exitTheatre();
        await tick();
        expect(get(calibrationGuideStore)).toBeNull();
        expect(r.getByTestId('calibration-schema').dataset.next).toBe('6');
    });

    test('the pane resized, the board is placed anew without the mouse', async () => {
        /** @type {(() => void)[]} */
        const observers = [];
        vi.stubGlobal(
            'ResizeObserver',
            class {
                /** @param {() => void} f */
                constructor(f) {
                    observers.push(f);
                }
                observe() {}
                disconnect() {}
            }
        );
        try {
            const r = open();
            await fireEvent.click(r.getByTestId('calibration-start'));
            await click(r, CORNERS[0]);
            vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1000);
            vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 1000, PANE.h));
            for (const f of observers) f();
            await tick();
            expect(must(get(calibrationGuideStore)).pane.w).toBe(1000);
            // What the mouse pointed at is no longer there.
            expect(must(get(calibrationGuideStore)).pointer).toBeNull();
        } finally {
            vi.unstubAllGlobals();
        }
    });

    test('unmounted in the middle, the calibration gives the board back', async () => {
        const r = open();
        await fireEvent.click(r.getByTestId('calibration-start'));
        r.unmount();
        await tick();
        expect(document.querySelector('[data-testid="theatre-board-calibration"]')).toBeNull();
        expect(document.querySelector('[data-testid="theatre-board-hide"]')).not.toBeNull();
    });
});

describe('the ninth click', () => {
    /** @param {any} r */
    async function calibrate(r) {
        await fireEvent.click(r.getByTestId('calibration-start'));
        for (const p of CORNERS) await click(r, p);
    }

    test('names the player, then shows beside the name the colour read', async () => {
        const r = open();
        await calibrate(r);
        expect(r.getByTestId('calibration-step').textContent).toContain('A checker of Alice');
        await click(r, CHECKER);
        const color = await r.findByTestId('calibration-color');
        expect(color.dataset.color).toBe('light');
        expect(color.textContent).toContain('Alice');
        expect(readCheckerColor).toHaveBeenCalledTimes(1);
        expect(readCheckerColor.mock.calls[0][0]).toMatchObject({ src: 'x', player1: { ms: 10000 } });
    });

    test('without a name, player 1; no checker found there is said', async () => {
        readCheckerColor.mockResolvedValue(null);
        const r = open('');
        await calibrate(r);
        expect(r.getByTestId('calibration-step').textContent).toContain('A checker of player 1');
        await click(r, CHECKER);
        expect((await r.findByTestId('calibration-color')).dataset.color).toBe('none');
    });

    test('a reading that fails is said, and tried again with the ghosts', async () => {
        readCheckerColor.mockRejectedValueOnce(new Error('no worker'));
        const r = open();
        await calibrate(r);
        await click(r, CHECKER);
        expect((await r.findByTestId('calibration-color')).dataset.color).toBe('failed');
        await fireEvent.click(r.getByTestId('calibration-ghosts'));
        await fireEvent.click(r.getByTestId('calibration-ghosts'));
        await vi.waitFor(() => expect(r.getByTestId('calibration-color').dataset.color).toBe('light'));
    });

    test('a calibration deleted before the answer shows no colour', async () => {
        /** @type {(c: string) => void} */
        let answer = () => {};
        readCheckerColor.mockReturnValue(new Promise((resolve) => (answer = resolve)));
        const r = open();
        await calibrate(r);
        await click(r, CHECKER);
        await fireEvent.click(r.getByTestId('calibration-delete'));
        expect(readCheckerColor.mock.calls[0][0].signal.aborted).toBe(true);
        answer('dark');
        await tick();
        expect(r.queryByTestId('calibration-color')).toBeNull();
    });
});

describe('where the mini board goes', () => {
    const pane = { x: 0, y: 32, w: 1280, h: 688 };
    const size = { w: 340, h: 264 };
    const corner = { x: 924, y: 392, ...size };
    const guide = { done: 3, homeRight: true, pointer: null, loupe: null, bar: null };

    test('it stays unless it hides the corner expected, the pointer, the loupe or the bar', () => {
        expect(placeAside(pane, corner, guide)).toBeNull();
        for (const [why, over] of Object.entries({
            corner: { done: 0 },
            pointer: { pointer: { x: 1000, y: 500 } },
            loupe: { loupe: { x: 1100, y: 600, w: 124, h: 124 } },
            bar: { bar: { x: 900, y: 640, w: 370, h: 24 } }
        }))
            expect(placeAside(pane, corner, { ...guide, ...over }), why).not.toBeNull();
        // Bearing off on the left, corner 1 is on the other side.
        expect(placeAside(pane, corner, { ...guide, done: 0, homeRight: false })).toBeNull();
    });

    // The card at its three sizes, in a window of 1280 by 720 and in one of 1920 by 1080.
    const cases = [
        [1280, 688, 240, 186],
        [1280, 688, 340, 264],
        [1280, 688, 460, 357],
        [1920, 1048, 340, 264],
        [1920, 1048, 460, 357]
    ].flatMap((c) => [true, false].map((homeRight) => [...c, homeRight]));

    test.each(cases)('a pane of %i×%i, a board of %i×%i, bearing off on the right: %s', (w, h, bw, bh, homeRight) => {
        const area = { x: 0, y: 32, w: Number(w), h: Number(h) };
        const card = { w: Number(bw), h: Number(bh) };
        /** @param {any} at @param {any} p */
        const over = (at, p) => p.x >= at.x && p.x <= at.x + card.w && p.y >= at.y && p.y <= at.y + card.h;
        const xs = [8, (area.w - card.w) / 2, area.w - card.w - 8];
        const ys = [area.y + 36, area.y + (area.h - card.h) / 2, area.y + area.h - card.h - 36];
        const homes = xs.flatMap((x) => ys.map((y) => ({ x, y, ...card })));
        /** @type {string[]} */
        const covered = [];
        for (let done = 0; done <= 8; done++) {
            const u = [0.85, 0.5, 0.5, 0.15, 0.15, 0.5, 0.5, 0.85][done];
            const corner = done === 8 ? null : { x: area.w * (homeRight ? u : 1 - u), y: area.y + area.h * (done < 4 ? 0.85 : 0.15) };
            const pointers = [null, corner, ...[0.05, 0.25, 0.5, 0.75, 0.95].flatMap((x) => [0.05, 0.25, 0.5, 0.75, 0.95].map((y) => ({ x: x * area.w, y: area.y + y * area.h })))];
            for (const pointer of pointers) {
                const left = pointer && (pointer.x > 160 || pointer.y > 160 + area.y);
                const loupe = pointer && { x: left ? 8 : area.w - 132, y: area.y + 36, w: 124, h: 124 };
                const bad = (/** @type {any} */ at) =>
                    [pointer, corner].some((p) => p && over(at, p)) || (loupe && at.x < loupe.x + loupe.w && loupe.x < at.x + card.w && at.y < loupe.y + loupe.h && loupe.y < at.y + card.h);
                if (!homes.some((at) => !bad(at))) continue;
                for (const home of homes) {
                    const at = placeAside(area, home, { done, homeRight: !!homeRight, pointer, loupe, bar: null }) ?? home;
                    if (bad(at)) covered.push(`${done} home ${home.x},${home.y} pointer ${pointer?.x},${pointer?.y} -> ${at.x},${at.y}`);
                }
            }
        }
        expect(covered.slice(0, 5)).toEqual([]);
    });

    test('a pointer trembling at the limit does not make it jump back and forth', () => {
        const area = { x: 0, y: 0, w: 1280, h: 688 };
        const home = { x: 8, y: 420, w: 340, h: 264 };
        /** @type {any} */
        let at = null;
        let jumps = 0;
        const move = (/** @type {number} */ x) => {
            const next = placeAside(area, home, { ...guide, done: 4, pointer: { x, y: 500 } }, at);
            if (!!next !== !!at) jumps++;
            at = next;
        };
        for (let i = 0; i < 10; i++) [397, 395].forEach(move);
        expect(jumps).toBe(1);
        move(500);
        expect(at).toBeNull();
    });

    test('a pane that changes size takes it back to an edge', () => {
        const small = { x: 0, y: 32, w: 800, h: 500 };
        const at = placeAside(small, { x: 452, y: 200, ...size }, { ...guide, done: 0 }, { x: 1200, y: 600 });
        expect(at).not.toBeNull();
        expect(must(at).x + size.w).toBeLessThanOrEqual(small.w);
        expect(must(at).y + size.h).toBeLessThanOrEqual(small.y + small.h);
    });
});
