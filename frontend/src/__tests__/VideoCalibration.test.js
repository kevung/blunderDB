/**
 * VideoCalibration.test.js
 *
 * Nine gestures calibrate the board, eight corners and a checker; the calibration is named, kept per draft, drawn as ghost
 * checkers, and the lost view is signalled. Mounted for real: the clicks go through the
 * pointer path, the persistence through localStorage.
 */

import { must } from './helpers/must.js';
import { describe, test, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, cleanup, fireEvent } from '@testing-library/svelte';
import { loadCalibrations, saveCalibrations, pictureRect, pointerToPicture, pointerOnPicture, loupeSource, freeName, overlayInFrame, calibrateTables } from '../services/videoCalibration.js';
import { tick } from 'svelte';
import { calibrateBoard } from '../vision/geometry/index.js';
import { SCHEMA, clickedHomeOnRight, placeSchema, schemaScale } from '../services/calibrationSchema.js';
import { closeOnEscape } from '../services/escapeService.js';
import { boardOrientationStore } from '../stores/boardOrientationStore.js';
import VideoCalibration from '../components/VideoCalibration.svelte';

// The pane is 400x200 and its centre (200, 100) on screen. A video turned by 90 or 270 degrees
// is as wide as the pane is high, so the element is 200x400 then.
const PANE = { w: 400, h: 200 };
const layout = { box: { w: 400, h: 200 }, media: { w: 400, h: 200 }, rotation: 0 };
const video = { videoWidth: 400, videoHeight: 200, currentTime: 61.25, seeking: false, pause: vi.fn(), style: { transform: '' } };
/** Fractions of the picture: a plausible board, both tables in click order (1, 6, 7, 12, 13, 18, 19, 24). */
const CORNERS = [
    [0.1, 0.75],
    [0.47, 0.75],
    [0.53, 0.75],
    [0.9, 0.75],
    [0.8, 0.15],
    [0.525, 0.15],
    [0.475, 0.15],
    [0.2, 0.15]
];
/** The field's four corners among them. */
const FIELD = [0, 3, 4, 7].map((i) => CORNERS[i]);
/** A checker on the bottom player's 6-point. */
const CHECKER = [0.44, 0.7];

beforeEach(() => {
    localStorage.clear();
    layout.box = { w: 400, h: 200 };
    layout.media = { w: 400, h: 200 };
    layout.rotation = 0;
    video.videoWidth = 400;
    video.videoHeight = 200;
    vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockImplementation(() => layout.box.w);
    vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockImplementation(() => layout.box.h);
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue(
        /** @type {DOMRect} */ ({ left: 0, top: 0, width: PANE.w, height: PANE.h, right: PANE.w, bottom: PANE.h, x: 0, y: 0, toJSON() {} })
    );
});
afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
});

/**
 * Where a fraction of the picture lies on screen: the picture inside its element
 * (object-fit: contain), the element turned clockwise about the pane's centre.
 * Written the other way round from the component, so a sign or a unit error shows.
 * @param {number[]} f
 */
function onScreen(f) {
    const { box, media, rotation } = layout;
    const s = Math.min(box.w / media.w, box.h / media.h);
    const w = media.w * s;
    const h = media.h * s;
    const lx = (box.w - w) / 2 + f[0] * w - box.w / 2;
    const ly = (box.h - h) / 2 + f[1] * h - box.h / 2;
    const a = (rotation * Math.PI) / 180;
    return [PANE.w / 2 + lx * Math.cos(a) - ly * Math.sin(a), PANE.h / 2 + lx * Math.sin(a) + ly * Math.cos(a)];
}

/** The same while a corner is captured: the picture is drawn back to leave a margin around it. @param {number[]} f */
const onCapture = (f) => onScreen(f).map((v, i) => [PANE.w / 2, PANE.h / 2][i] + (v - [PANE.w / 2, PANE.h / 2][i]) / 1.1);

/** @param {HTMLElement | null} el @param {number[]} p screen position */
async function click(el, p) {
    el = must(el);
    await fireEvent.pointerMove(el, { clientX: p[0], clientY: p[1] });
    await fireEvent.pointerDown(el, { clientX: p[0], clientY: p[1], button: 0 });
}

/** @param {any} r @param {number[][]} [corners] @param {number[]} [checker] */
async function calibrate(r, corners = CORNERS, checker = CHECKER) {
    await fireEvent.click(r.getByTestId('calibration-start'));
    for (const p of [...corners, checker]) await click(r.getByTestId('calibration-capture'), onCapture(p));
}

describe('VideoCalibration', () => {
    test('nine gestures make a named calibration, drawn as ghosts and kept for the draft', async () => {
        const seen = vi.fn();
        const r = render(VideoCalibration, { props: { calibrationKey: 7, video: /** @type {any} */ (video), oncalibration: seen } });
        expect(r.getByTestId('video-calibration').dataset.state).toBe('none');
        await fireEvent.click(r.getByTestId('calibration-start'));
        expect(r.getByTestId('calibration-step').textContent).toContain('1/9');
        await click(r.getByTestId('calibration-capture'), onCapture(CORNERS[0]));
        expect(r.getByTestId('calibration-step').textContent).toContain('2/9');
        expect(r.getByTestId('calibration-loupe')).toBeTruthy();
        for (const p of CORNERS.slice(1)) await click(r.getByTestId('calibration-capture'), onCapture(p));
        // eight corners are not enough: the assistant must know whose checkers are whose
        expect(r.getByTestId('calibration-step').textContent).toContain('9/9');
        expect(loadCalibrations(7).items).toHaveLength(0);
        await click(r.getByTestId('calibration-capture'), onCapture(CHECKER));

        expect(r.getByTestId('video-calibration').dataset.state).toBe('ready');
        // the fit is judged at once on the ghosts: the opening position, 15 checkers a side
        expect(r.getAllByTestId('calibration-ghost')).toHaveLength(30);
        await fireEvent.click(r.getByTestId('calibration-ghosts'));
        expect(r.queryAllByTestId('calibration-ghost')).toHaveLength(0);
        const saved = loadCalibrations(7);
        expect(saved.items).toHaveLength(1);
        expect(saved.items[0].modelToImage).toHaveLength(9);
        expect(saved.items[0].clicks).toEqual(FIELD);
        expect(saved.items[0].corners).toEqual(CORNERS);
        expect(saved.items[0].player1).toEqual({ at: CHECKER, ms: 61250 });
        expect(seen).toHaveBeenLastCalledWith(expect.objectContaining({ name: saved.active, corners: CORNERS, player1: { at: CHECKER, ms: 61250 } }));
        // another draft sees nothing
        expect(loadCalibrations(8).items).toHaveLength(0);
    });

    test('the calibration is read back when the pane opens again; a second one is named apart', async () => {
        const first = render(VideoCalibration, { props: { calibrationKey: 3, video: /** @type {any} */ (video) } });
        await calibrate(first);
        cleanup();
        const seen = vi.fn();
        const again = render(VideoCalibration, { props: { calibrationKey: 3, video: /** @type {any} */ (video), oncalibration: seen } });
        expect(again.getByTestId('video-calibration').dataset.state).toBe('ready');
        expect(seen).toHaveBeenLastCalledWith(expect.objectContaining({ corners: CORNERS, player1: { at: CHECKER, ms: 61250 } }));
        await calibrate(again);
        const saved = loadCalibrations(3);
        expect(saved.items.map((c) => c.name)).toHaveLength(2);
        expect(new Set(saved.items.map((c) => c.name)).size).toBe(2);
        await fireEvent.input(again.getByTestId('calibration-name'), { target: { value: 'Table 2' } });
        await fireEvent.change(again.getByTestId('calibration-name'), { target: { value: 'Table 2' } });
        expect(loadCalibrations(3).active).toBe('Table 2');
        await fireEvent.click(again.getByTestId('calibration-delete'));
        expect(loadCalibrations(3).items).toHaveLength(1);
    });

    test('the ghosts of a new calibration leave when the video plays; asked for, they stay', async () => {
        const media = Object.assign(new EventTarget(), video);
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (media) } });
        await calibrate(r);
        expect(r.getAllByTestId('calibration-ghost')).toHaveLength(30);
        media.dispatchEvent(new Event('play'));
        await tick();
        expect(r.queryAllByTestId('calibration-ghost')).toHaveLength(0);
        await fireEvent.click(r.getByTestId('calibration-ghosts'));
        media.dispatchEvent(new Event('play'));
        await tick();
        expect(r.getAllByTestId('calibration-ghost')).toHaveLength(30);
    });

    test('Escape cancels a capture; undo takes the last click back; degenerate clicks fail', async () => {
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
        await fireEvent.click(r.getByTestId('calibration-start'));
        await click(r.getByTestId('calibration-capture'), onCapture(CORNERS[0]));
        await fireEvent.click(r.getByTestId('calibration-undo'));
        expect(r.getByTestId('calibration-step').textContent).toContain('1/9');
        await fireEvent.keyDown(window, { key: 'Escape' });
        expect(r.getByTestId('video-calibration').dataset.state).toBe('none');

        await fireEvent.click(r.getByTestId('calibration-start'));
        for (let i = 0; i < 8; i++) await click(r.getByTestId('calibration-capture'), [200, 100]);
        expect(r.getByTestId('calibration-failed').textContent).toBe('Calibration failed');
        // The clicks stay: the wrong one is seen, and taken back.
        expect(r.getAllByTestId('calibration-click')).toHaveLength(8);
        expect(r.getByTestId('calibration-step').textContent).toContain('Go back');
        await click(r.getByTestId('calibration-capture'), onCapture(CORNERS[0]));
        expect(r.getAllByTestId('calibration-click')).toHaveLength(8);
        expect(loadCalibrations(1).items).toHaveLength(0);
    });

    test('two corners swapped: undo as far as them, then the capture goes to its end', async () => {
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
        const [c1, c6, c7, c12, c13, c18, c19, c24] = CORNERS;
        await fireEvent.click(r.getByTestId('calibration-start'));
        for (const p of [c1, c6, c7, c12, c13, c19, c18, c24]) await click(r.getByTestId('calibration-capture'), onCapture(p));
        expect(r.getByTestId('calibration-failed')).toBeTruthy();
        for (let i = 0; i < 3; i++) await fireEvent.click(r.getByTestId('calibration-undo'));
        expect(r.queryByTestId('calibration-failed')).toBeNull();
        expect(r.getByTestId('calibration-step').textContent).toContain('6/9');
        for (const p of [c18, c19, c24, CHECKER]) await click(r.getByTestId('calibration-capture'), onCapture(p));
        expect(loadCalibrations(1).items[0].corners).toEqual(CORNERS);
    });

    test('the capture holds one frame: the video is paused before the first corner', async () => {
        video.pause.mockClear();
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
        expect(video.pause).not.toHaveBeenCalled();
        await fireEvent.click(r.getByTestId('calibration-start'));
        expect(video.pause).toHaveBeenCalledTimes(1);
    });

    test.each([1, 7, 8])('the video moves after %i clicks: it comes back to their frame, the corners kept', async (placed) => {
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
        await fireEvent.click(r.getByTestId('calibration-start'));
        const all = [...CORNERS, CHECKER];
        for (const p of all.slice(0, placed)) await click(r.getByTestId('calibration-capture'), onCapture(p));
        video.currentTime += 0.04;
        try {
            await click(r.getByTestId('calibration-capture'), onCapture(all[placed]));
            expect(r.getByTestId('calibration-failed').textContent).toContain('The video moved');
            expect(video.currentTime).toBe(61.25);
            expect(r.getByTestId('calibration-step').textContent).toContain(`${placed + 1}/9`);
            for (const p of all.slice(placed)) await click(r.getByTestId('calibration-capture'), onCapture(p));
            expect(loadCalibrations(1).items[0]).toMatchObject({ corners: CORNERS, player1: { ms: 61250 } });
        } finally {
            video.currentTime = 61.25;
        }
    });

    test.each([
        ['one frame at 30 a second', 1 / 30, '2/9'],
        ['a hair', 0.004, '3/9']
    ])('a second click comes %s later', async (_shift, seconds, step) => {
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
        await fireEvent.click(r.getByTestId('calibration-start'));
        await click(r.getByTestId('calibration-capture'), onCapture(CORNERS[0]));
        video.currentTime += seconds;
        try {
            await click(r.getByTestId('calibration-capture'), onCapture(CORNERS[1]));
            expect(r.getByTestId('calibration-step').textContent).toContain(step);
            expect(!!r.queryByTestId('calibration-failed')).toBe(step === '2/9');
        } finally {
            video.currentTime = 61.25;
        }
    });

    test('while the video seeks, the step says so and no corner is taken, until the picture is there', async () => {
        const media = Object.assign(new EventTarget(), video);
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (media) } });
        const seek = async (/** @type {boolean} */ on) => {
            media.seeking = on;
            media.dispatchEvent(new Event(on ? 'seeking' : 'seeked'));
            await tick();
        };
        await fireEvent.click(r.getByTestId('calibration-start'));
        expect(r.getByTestId('calibration-step').textContent).not.toContain('⏳');
        await seek(true);
        await click(r.getByTestId('calibration-capture'), onCapture(CORNERS[0]));
        expect(r.getByTestId('calibration-step').textContent).toContain('⏳ 1/9');
        await seek(false);
        expect(r.getByTestId('calibration-step').textContent).not.toContain('⏳');
        await click(r.getByTestId('calibration-capture'), onCapture(CORNERS[0]));
        expect(r.getByTestId('calibration-step').textContent).toContain('2/9');
    });

    test('the first corner is the one that counts: the video may be moved before it, and after it is undone', async () => {
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
        await fireEvent.click(r.getByTestId('calibration-start'));
        await click(r.getByTestId('calibration-capture'), onCapture(CORNERS[0]));
        await fireEvent.click(r.getByTestId('calibration-undo'));
        video.currentTime = 80;
        try {
            for (const p of [...CORNERS, CHECKER]) await click(r.getByTestId('calibration-capture'), onCapture(p));
            expect(loadCalibrations(1).items[0].player1?.ms).toBe(80000);
        } finally {
            video.currentTime = 61.25;
        }
    });

    test('a corner the camera cut is clicked beyond the picture, kept as it was and read back', async () => {
        const cut = CORNERS.map((c, i) => (i === 0 ? [-0.031, c[1]] : i === 4 ? [c[0], -0.031] : c));
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
        await fireEvent.click(r.getByTestId('calibration-start'));
        expect(video.style.transform).toMatch(/^scale\(0\.909/);
        await fireEvent.click(r.getByTestId('calibration-cancel'));
        expect(video.style.transform).toBe('');
        await calibrate(r, cut);
        expect(video.style.transform).toBe('');
        const { corners, clicks } = loadCalibrations(1).items[0];
        expect(must(corners)[0][0]).toBeCloseTo(-0.031, 5);
        expect(must(corners)[4][1]).toBeCloseTo(-0.031, 5);
        expect(clicks[0]).toEqual(must(corners)[0]);
    });

    test('a checker beyond the picture is refused, even on a table that reaches there', async () => {
        const cut = CORNERS.map((c, i) => (i === 0 || i === 7 ? [-0.04, c[1]] : c));
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
        await calibrate(r, cut, [-0.02, 0.6]);
        expect(r.getByTestId('calibration-failed')).toBeTruthy();
        expect(r.getByTestId('calibration-step').textContent).toContain('9/9');
    });

    test('corners of the bar clicked the wrong way round are refused', async () => {
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
        const [c1, c6, c7, c12, c13, c18, c19, c24] = CORNERS;
        await calibrate(r, [c1, c7, c6, c12, c13, c19, c18, c24]);
        expect(loadCalibrations(1).items).toHaveLength(0);
    });

    test('a checker off the points is refused and clicked again, the corners kept', async () => {
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
        await calibrate(r, CORNERS, [0.5, 0.5]);
        expect(r.getByTestId('calibration-failed')).toBeTruthy();
        expect(r.getByTestId('calibration-step').textContent).toContain('9/9');
        await click(r.getByTestId('calibration-capture'), onCapture(CHECKER));
        expect(r.queryByTestId('calibration-failed')).toBeNull();
        expect(loadCalibrations(1).items).toHaveLength(1);
    });

    test('a lost view is signalled and offers the recalibration', async () => {
        const r = render(VideoCalibration, { props: { calibrationKey: 2, video: /** @type {any} */ (video), viewLost: true } });
        expect(r.queryByTestId('calibration-lost')).toBeNull();
        await calibrate(r);
        expect(r.getByTestId('calibration-lost')).toBeTruthy();
        expect(r.getByTestId('calibration-start').classList.contains('alert')).toBe(true);
    });

    test('without a draft nothing is kept', async () => {
        const r = render(VideoCalibration, { props: { calibrationKey: null, video: /** @type {any} */ (video) } });
        await calibrate(r);
        expect(r.getByTestId('video-calibration').dataset.state).toBe('ready');
        expect(localStorage.getItem('blunderdb.transcription.videoCalibrations.null')).toBeNull();
    });
});

describe('the diagram and the marks on the picture', () => {
    /** A board seen from the other side of the bar: the bottom player bears off on the right. */
    const RIGHT = CORNERS.map(([x, y]) => [1 - x, y]);

    test('the corner expected, those done, the way round the first two tell, then the checker', async () => {
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
        expect(r.queryByTestId('calibration-schema')).toBeNull();
        await fireEvent.click(r.getByTestId('calibration-start'));
        const schema = () => r.getByTestId('calibration-schema').dataset;
        expect(schema()).toMatchObject({ next: '1', home: 'right' });
        await fireEvent.click(r.getByTestId('calibration-flip'));
        expect(schema().home).toBe('left');
        await fireEvent.click(r.getByTestId('calibration-flip'));
        for (const [i, p] of CORNERS.entries()) {
            expect(schema().next).toBe(String([1, 6, 7, 12, 13, 18, 19, 24][i]));
            expect(r.queryAllByTestId('calibration-schema-done')).toHaveLength(i);
            await click(r.getByTestId('calibration-capture'), onCapture(p));
            expect(schema().home).toBe(i === 0 ? 'right' : 'left');
        }
        // The board has told: nothing left to flip.
        expect(r.queryByTestId('calibration-flip')).toBeNull();
        expect(r.getByTestId('calibration-schema-checker')).toBeTruthy();
        await click(r.getByTestId('calibration-capture'), onCapture(CHECKER));
        expect(r.queryByTestId('calibration-schema')).toBeNull();
    });

    test('the diagram is drawn the way round of the boards on screen, until turned here or told by the corners', async () => {
        boardOrientationStore.set('left');
        try {
            const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
            const home = () => r.getByTestId('calibration-schema').dataset.home;
            await fireEvent.click(r.getByTestId('calibration-start'));
            expect(home()).toBe('left');
            boardOrientationStore.set('right');
            await tick();
            expect(home()).toBe('right');
            await fireEvent.click(r.getByTestId('calibration-flip'));
            expect(home()).toBe('left');
            // What was turned for one capture is not kept for the next.
            await fireEvent.click(r.getByTestId('calibration-cancel'));
            await fireEvent.click(r.getByTestId('calibration-start'));
            expect(home()).toBe('right');
            // The boards say left, the board in the video right: the corners have the last word.
            boardOrientationStore.set('left');
            await tick();
            for (const p of RIGHT.slice(0, 2)) await click(r.getByTestId('calibration-capture'), onCapture(p));
            expect(home()).toBe('right');
        } finally {
            boardOrientationStore.set('right');
        }
    });

    test('the clicks are numbered as the points and joined in order, closed once round', async () => {
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
        await fireEvent.click(r.getByTestId('calibration-start'));
        for (const p of CORNERS.slice(0, 3)) await click(r.getByTestId('calibration-capture'), onCapture(p));
        expect(r.getAllByTestId('calibration-number').map((n) => n.textContent)).toEqual(['1', '6', '7']);
        const walk = () => must(r.getByTestId('calibration-walk').getAttribute('points')).split(' ');
        expect(walk()).toHaveLength(3);
        for (const p of CORNERS.slice(3)) await click(r.getByTestId('calibration-capture'), onCapture(p));
        expect(walk()).toHaveLength(9);
        expect(walk()[8]).toBe(walk()[0]);
    });

    test.each([0, 90, 180, 270])('a picture turned by %i: the bottom player’s home is where the screen shows it', (rotation) => {
        // The corners as the screen shows them, brought back into the unturned picture.
        const back = (/** @type {number[]} */ [x, y]) => (rotation === 90 ? [y, 1 - x] : rotation === 180 ? [1 - x, 1 - y] : rotation === 270 ? [1 - y, x] : [x, y]);
        const pic = { w: 320, h: 200 };
        for (const n of [2, 4, 8]) {
            expect(clickedHomeOnRight(CORNERS.slice(0, n).map(back), pic, rotation)).toBe(false);
            expect(clickedHomeOnRight(RIGHT.slice(0, n).map(back), pic, rotation)).toBe(true);
        }
        expect(clickedHomeOnRight(RIGHT.slice(0, 1).map(back), pic, rotation)).toBeNull();
    });

    test('a board lying on its side tells only once whole', () => {
        const side = RIGHT.map(([x, y]) => [y, 1 - x]);
        expect(clickedHomeOnRight(side.slice(0, 4), { w: 200, h: 200 }, 0)).toBeNull();
        expect(clickedHomeOnRight(side, { w: 200, h: 200 }, 0)).toBe(true);
    });

    test.each([
        [400, 225],
        [480, 240],
        [640, 360],
        [300, 500],
        [1280, 720]
    ])('in a pane of %i×%i it is never under the pointer nor over the loupe', (w, h) => {
        const k = schemaScale(w, h);
        const size = { w: SCHEMA.w * k, h: SCHEMA.h * k };
        /** @type {{ x: number, y: number } | null} */
        let at = null;
        for (let y = 5; y < h; y += 10)
            for (let x = 5; x < w; x += 10) {
                const left = x > 160 || y > 160;
                const loupe = { x: left ? 8 : w - 132, y: 36, w: 124, h: 124 };
                at = placeSchema({ w, h }, size, [{ x, y }], loupe, { top: 36, bottom: 8 }, at);
                const where = `${x},${y}`;
                expect(x > at.x && x < at.x + size.w && y > at.y && y < at.y + size.h, `pointer ${where}`).toBe(false);
                expect(at.x < loupe.x + loupe.w && loupe.x < at.x + size.w && at.y < loupe.y + loupe.h && loupe.y < at.y + size.h, `loupe ${where}`).toBe(false);
            }
    });
});

describe('the overlay zone', () => {
    // Fractions exact in binary, so the expected rectangle is written in the literal.
    const ZONE = [
        [0.25, 0.5],
        [0.75, 0.75]
    ];
    /** @param {any} r @param {number[][]} [corners] */
    async function trace(r, corners = ZONE) {
        await fireEvent.click(r.getByTestId('calibration-overlay'));
        for (const p of corners) await click(r.getByTestId('calibration-capture'), onScreen(p));
    }

    test('two clicks trace the zone on the active calibration; it is kept, drawn and handed to the caller', async () => {
        const seen = vi.fn();
        const r = render(VideoCalibration, { props: { calibrationKey: 11, video: /** @type {any} */ (video), oncalibration: seen } });
        await calibrate(r);
        expect(r.queryByTestId('calibration-overlay-zone')).toBeNull();
        await fireEvent.click(r.getByTestId('calibration-overlay'));
        expect(r.getByTestId('calibration-overlay-step').textContent).toContain('1/2');
        await click(r.getByTestId('calibration-capture'), onScreen(ZONE[0]));
        expect(r.getByTestId('calibration-overlay-step').textContent).toContain('2/2');
        await click(r.getByTestId('calibration-capture'), onScreen(ZONE[1]));

        expect(r.getByTestId('video-calibration').dataset.state).toBe('ready');
        expect(loadCalibrations(11).items[0].overlay).toEqual({ x: 0.25, y: 0.5, w: 0.5, h: 0.25 });
        expect(seen).toHaveBeenLastCalledWith(expect.objectContaining({ overlay: { x: 0.25, y: 0.5, w: 0.5, h: 0.25 } }));
        const zone = r.getByTestId('calibration-overlay-zone');
        expect([zone.getAttribute('x'), zone.getAttribute('y'), zone.getAttribute('width'), zone.getAttribute('height')]).toEqual(['100', '100', '200', '50']);
    });

    test('the corners may be given in any order', async () => {
        const r = render(VideoCalibration, { props: { calibrationKey: 12, video: /** @type {any} */ (video) } });
        await calibrate(r);
        await trace(r, [ZONE[1], ZONE[0]]);
        expect(loadCalibrations(12).items[0].overlay).toEqual({ x: 0.25, y: 0.5, w: 0.5, h: 0.25 });
    });

    test('forgetting the zone removes it and the caller no longer receives one', async () => {
        const seen = vi.fn();
        const r = render(VideoCalibration, { props: { calibrationKey: 13, video: /** @type {any} */ (video), oncalibration: seen } });
        await calibrate(r);
        await trace(r);
        await fireEvent.click(r.getByTestId('calibration-overlay-clear'));
        expect(loadCalibrations(13).items[0].overlay).toBeUndefined();
        expect(seen.mock.lastCall?.[0]).not.toHaveProperty('overlay');
        expect(r.queryByTestId('calibration-overlay-clear')).toBeNull();
    });

    test('Escape drops a half-traced zone; a zone under the hash grid is refused', async () => {
        const r = render(VideoCalibration, { props: { calibrationKey: 14, video: /** @type {any} */ (video) } });
        await calibrate(r);
        await fireEvent.click(r.getByTestId('calibration-overlay'));
        await click(r.getByTestId('calibration-capture'), onScreen(ZONE[0]));
        await fireEvent.keyDown(window, { key: 'Escape' });
        expect(r.getByTestId('video-calibration').dataset.state).toBe('ready');
        expect(loadCalibrations(14).items[0].overlay).toBeUndefined();

        // 3×3 px of a 400×200 picture is 2×3 px of the 320×180 frame
        await trace(r, [
            [0.5, 0.5],
            [0.5075, 0.515]
        ]);
        expect(r.getByTestId('overlay-too-small')).toBeTruthy();
        expect(loadCalibrations(14).items[0].overlay).toBeUndefined();
    });

    test('a zone belongs to its calibration: a new one starts without', async () => {
        const r = render(VideoCalibration, { props: { calibrationKey: 15, video: /** @type {any} */ (video) } });
        await calibrate(r);
        await trace(r);
        await calibrate(r);
        const [first, second] = loadCalibrations(15).items;
        expect(first.overlay).toBeDefined();
        expect(second.overlay).toBeUndefined();
    });

    test('a stored zone outside the picture or empty is dropped on reading', () => {
        const base = loadCalibrations(0);
        expect(base.items).toHaveLength(0);
        const cal = { name: 'a', clicks: /** @type {[number, number][]} */ (FIELD.map((c) => [c[0], c[1]])), modelToImage: [1, 0, 0, 0, 1, 0, 0, 0, 1] };
        const read = (/** @type {any} */ overlay) => {
            localStorage.clear();
            saveCalibrations(5, { items: [{ ...cal, ...(overlay ? { overlay } : {}) }], active: 'a' });
            return loadCalibrations(5).items[0]?.overlay;
        };
        expect(read({ x: 0.5, y: 0.5, w: 0.5, h: 0.5 })).toEqual({ x: 0.5, y: 0.5, w: 0.5, h: 0.5 });
        expect(read({ x: 0.5, y: 0.5, w: 0.6, h: 0.1 })).toBeUndefined();
        expect(read({ x: 0.5, y: 0.5, w: 0.1, h: 0.6 })).toBeUndefined();
        expect(read({ x: -0.1, y: 0.1, w: 0.1, h: 0.1 })).toBeUndefined();
        expect(read({ x: 0.1, y: 0.1, w: 0, h: 0.1 })).toBeUndefined();
        expect(read({ x: 0.1, y: 0.1, w: 0.1, h: 0 })).toBeUndefined();
        expect(read({ x: 0.1, y: 0.1, w: 'a', h: 0.1 })).toBeUndefined();
    });

    test('whole pixels of the reduced frame, outer ones included, and nothing under 9×8', () => {
        expect(overlayInFrame({ x: 0.25, y: 0.5, w: 0.5, h: 0.25 }, 320, 180)).toEqual({ x: 80, y: 90, w: 160, h: 45 });
        // 100.5 → 100, 157.5 → 158
        expect(overlayInFrame({ x: 100.5 / 320, y: 0.5, w: 49.75 / 320, h: 67.5 / 180 }, 320, 180)).toEqual({ x: 100, y: 90, w: 51, h: 68 });
        expect(overlayInFrame({ x: 0.5, y: 0.5, w: 9 / 320, h: 8 / 180 }, 320, 180)).toMatchObject({ w: 9, h: 8 });
        expect(overlayInFrame({ x: 0.5, y: 0.5, w: 8 / 320, h: 8 / 180 }, 320, 180)).toBeNull();
        expect(overlayInFrame({ x: 0.5, y: 0.5, w: 9 / 320, h: 7 / 180 }, 320, 180)).toBeNull();
        expect(overlayInFrame(undefined, 320, 180)).toBeNull();
    });
});

/** @param {string} points */
function centroid(points) {
    const q = points.split(' ').map((v) => v.split(',').map(Number));
    return [q.reduce((a, b) => a + b[0], 0) / q.length, q.reduce((a, b) => a + b[1], 0) / q.length];
}

// The interface's zoom: the rect and the pointer are in window pixels, the layout sizes are not.
describe('under the interface zoom', () => {
    const ZOOM = 1.3;

    test.each([0, 90, 180, 270])('turned by %i degrees, the pointer, the loupe and the click name the same point', async (rotation) => {
        layout.rotation = rotation;
        if (rotation % 180) layout.box = { w: 200, h: 400 };
        vi.mocked(HTMLElement.prototype.getBoundingClientRect).mockReturnValue(
            /** @type {DOMRect} */ ({ left: 0, top: 0, width: PANE.w * ZOOM, height: PANE.h * ZOOM, right: PANE.w * ZOOM, bottom: PANE.h * ZOOM, x: 0, y: 0, toJSON() {} })
        );
        const drawImage = vi.fn();
        const context = { save() {}, restore() {}, clearRect() {}, translate() {}, rotate() {}, drawImage };
        vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(/** @type {any} */ (context));
        const zoomed = (/** @type {number[]} */ f) => onCapture(f).map((v) => v * ZOOM);
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video), rotation } });
        await fireEvent.click(r.getByTestId('calibration-start'));
        const all = [...CORNERS, CHECKER];
        for (const p of all.slice(0, -1)) await click(r.getByTestId('calibration-capture'), zoomed(p));
        await fireEvent.pointerMove(must(r.getByTestId('calibration-capture')), { clientX: zoomed(CHECKER)[0], clientY: zoomed(CHECKER)[1] });
        await tick();
        // The loupe's source window is centred on the point under the pointer.
        const [, sx, sy, sw, sh] = must(drawImage.mock.lastCall);
        expect(sx + sw / 2).toBeCloseTo(CHECKER[0] * video.videoWidth, 2);
        expect(sy + sh / 2).toBeCloseTo(CHECKER[1] * video.videoHeight, 2);
        // The square drawn round the pointer is the loupe's field, centred on the same point.
        const field = r.getByTestId('calibration-loupe-field');
        const [fx, fy, fw] = ['x', 'y', 'width'].map((a) => Number(field.getAttribute(a)));
        const pic = pictureRect(layout.box.w, layout.box.h, video.videoWidth, video.videoHeight, 1 / 1.1);
        expect((fx + fw / 2) / pic.w).toBeCloseTo(CHECKER[0], 5);
        expect((fy + fw / 2) / pic.h).toBeCloseTo(CHECKER[1], 5);
        expect(sw).toBeCloseTo((fw * video.videoWidth) / pic.w, 5);
        await click(r.getByTestId('calibration-capture'), zoomed(CHECKER));
        const [saved] = loadCalibrations(1).items;
        must(saved.corners).forEach((c, i) => c.forEach((v, j) => expect(v).toBeCloseTo(CORNERS[i][j], 5)));
        must(saved.player1).at.forEach((v, j) => expect(v).toBeCloseTo(CHECKER[j], 5));
    });

    test('the loupe keeps its side while the pointer is, in layout pixels, within reach of it', async () => {
        vi.mocked(HTMLElement.prototype.getBoundingClientRect).mockReturnValue(
            /** @type {DOMRect} */ ({ left: 0, top: 0, width: PANE.w * ZOOM, height: PANE.h * ZOOM, right: PANE.w * ZOOM, bottom: PANE.h * ZOOM, x: 0, y: 0, toJSON() {} })
        );
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
        await fireEvent.click(r.getByTestId('calibration-start'));
        await fireEvent.pointerMove(must(r.getByTestId('calibration-capture')), { clientX: 150 * ZOOM, clientY: 150 * ZOOM });
        expect(r.getByTestId('calibration-loupe').classList.contains('right')).toBe(true);
    });
});

describe('VideoCalibration geometry', () => {
    /** @type {[string, number, [number, number], [number, number]][]} */
    const CASES = [
        ['upright', 0, [400, 200], [400, 200]],
        ['letterboxed', 0, [400, 200], [200, 200]],
        ['turned 90', 90, [200, 400], [400, 200]],
        ['turned 180', 180, [400, 200], [400, 200]],
        ['turned 270', 270, [200, 400], [400, 200]],
        ['turned 90, letterboxed', 90, [200, 400], [100, 300]]
    ];
    test.each(CASES)('%s: the clicks land on the picture fractions that were aimed at', async (_name, rotation, box, media) => {
        layout.rotation = rotation;
        layout.box = { w: box[0], h: box[1] };
        layout.media = { w: media[0], h: media[1] };
        video.videoWidth = media[0];
        video.videoHeight = media[1];
        const r = render(VideoCalibration, { props: { calibrationKey: 9, video: /** @type {any} */ (video), rotation } });
        await calibrate(r);
        const saved = loadCalibrations(9).items[0];
        must(saved.corners).forEach((c, i) => {
            expect(c[0]).toBeCloseTo(CORNERS[i][0], 5);
            expect(c[1]).toBeCloseTo(CORNERS[i][1], 5);
        });
    });

    test('a click outside the picture is ignored', async () => {
        layout.media = { w: 200, h: 200 };
        video.videoWidth = 200;
        video.videoHeight = 200;
        const r = render(VideoCalibration, { props: { calibrationKey: 9, video: /** @type {any} */ (video) } });
        await fireEvent.click(r.getByTestId('calibration-start'));
        await click(r.getByTestId('calibration-capture'), [50, 100]);
        expect(r.getByTestId('calibration-step').textContent).toContain('1/9');
    });

    test('the homography handed over maps the model corners to the clicks', async () => {
        const seen = vi.fn();
        const r = render(VideoCalibration, { props: { calibrationKey: 4, video: /** @type {any} */ (video), oncalibration: seen } });
        await calibrate(r);
        const c = must(seen.mock.calls.at(-1))[0];
        // model corners (0,0), (13,0), (13,13), (0,13): 1-point, 12-point, 13-point, 24-point
        const model = [
            [0, 0],
            [13, 0],
            [13, 13],
            [0, 13]
        ];
        model.forEach((m, i) => {
            const w = c.modelToImage[6] * m[0] + c.modelToImage[7] * m[1] + c.modelToImage[8];
            expect((c.modelToImage[0] * m[0] + c.modelToImage[1] * m[1] + c.modelToImage[2]) / w).toBeCloseTo(FIELD[i][0], 5);
            expect((c.modelToImage[3] * m[0] + c.modelToImage[4] * m[1] + c.modelToImage[5]) / w).toBeCloseTo(FIELD[i][1], 5);
        });
        const id = c.imageToModel;
        const w0 = id[6] * FIELD[2][0] + id[7] * FIELD[2][1] + id[8];
        expect((id[0] * FIELD[2][0] + id[1] * FIELD[2][1] + id[2]) / w0).toBeCloseTo(13, 4);
    });

    test('the ghosts are the opening position, where the board says they are', async () => {
        // an upright rectangle: the model-to-picture map is then a plain scale and shift
        const x = (/** @type {number} */ u) => 0.1 + (u * 0.8) / 13;
        const near = [0, 6, 7, 13].map((u) => [x(u), 0.75]);
        const far = [13, 7, 6, 0].map((u) => [x(u), 0.15]);
        const r = render(VideoCalibration, { props: { calibrationKey: 5, video: /** @type {any} */ (video) } });
        await calibrate(r, [...near, ...far]);
        const ghosts = r.getAllByTestId('calibration-ghost');
        expect(ghosts.filter((g) => g.dataset.side === 'near')).toHaveLength(15);
        expect(ghosts.filter((g) => g.dataset.side === 'far')).toHaveLength(15);
        // pixels of the 400x200 picture: u in 0..13 -> x 40..360, v in 0..13 -> y 150..30
        const px = (/** @type {number} */ u, /** @type {number} */ v) => /** @type {[number, number]} */ ([40 + (u * 320) / 13, 150 - (v * 120) / 13]);
        const at = (/** @type {[number, number]} */ p) => ghosts.filter((g) => Math.hypot(...centroid(must(g.getAttribute('points'))).map((c, i) => c - p[i])) < 0.6);
        // the bottom player's lone 24-point checkers: the first against the near... far edge
        expect(at(px(0.5, 12.5)).map((g) => g.dataset.side)).toEqual(['near']);
        // his 6-point stack of five rises from the near edge, the 1-point's two checkers are the opponent's
        expect(at(px(5.5, 0.5)).map((g) => g.dataset.side)).toEqual(['near']);
        expect(at(px(5.5, 4.5))).toHaveLength(1);
        expect(at(px(0.5, 1.5)).map((g) => g.dataset.side)).toEqual(['far']);
        expect(at(px(0.5, 2.5))).toHaveLength(0);
        // the outer half is carried by its own corners: the opponent's stack on the 12-point
        expect(at(px(12.5, 0.5)).map((g) => g.dataset.side)).toEqual(['far']);
        // the same mirrored left to right holds no checker: the picture tells the orientation
        expect(at(px(7.5, 0.5))).toHaveLength(0);
    });

    test('a calibration of four clicks still draws its ghosts, without the tables the assistant needs', async () => {
        const clicks = /** @type {[number, number][]} */ (FIELD.map(([x, y]) => [x, y]));
        const board = calibrateBoard(clicks);
        if (!board.ok) throw new Error('fixture: a plausible board calibrates');
        saveCalibrations(5, { items: [{ name: 'old', clicks, modelToImage: board.modelToImage }], active: 'old' });
        const seen = vi.fn();
        const r = render(VideoCalibration, { props: { calibrationKey: 5, video: /** @type {any} */ (video), oncalibration: seen } });
        await fireEvent.click(r.getByTestId('calibration-ghosts'));
        expect(r.getAllByTestId('calibration-ghost')).toHaveLength(30);
        expect(must(seen.mock.lastCall)[0]).not.toHaveProperty('corners');
    });

    test('a misplaced corner of the bar moves the ghosts of its table only', async () => {
        const r = render(VideoCalibration, { props: { calibrationKey: 5, video: /** @type {any} */ (video) } });
        await calibrate(r);
        const first = r.getAllByTestId('calibration-ghost').map((g) => centroid(must(g.getAttribute('points'))));
        const moved = CORNERS.map((c, i) => (i === 1 ? [c[0] - 0.05, c[1]] : c));
        await calibrate(r, moved, [0.15, 0.7]);
        const second = r.getAllByTestId('calibration-ghost').map((g) => centroid(must(g.getAttribute('points'))));
        const shifted = first.map((p, i) => Math.hypot(p[0] - second[i][0], p[1] - second[i][1]) > 0.5);
        first.forEach((p, i) => p[0] > 200 && expect(shifted[i]).toBe(false));
        expect(shifted.filter(Boolean).length).toBeGreaterThan(5);
    });

    test('only the primary button places a click', async () => {
        const r = render(VideoCalibration, { props: { calibrationKey: 6, video: /** @type {any} */ (video) } });
        await fireEvent.click(r.getByTestId('calibration-start'));
        await fireEvent.pointerDown(must(r.getByTestId('calibration-capture')), { clientX: 200, clientY: 100, button: 2 });
        expect(r.getByTestId('calibration-step').textContent).toContain('1/9');
    });

    test('Escape closes the topmost overlay first, then the capture', async () => {
        const other = vi.fn();
        const r = render(VideoCalibration, { props: { calibrationKey: 1, video: /** @type {any} */ (video) } });
        await fireEvent.click(r.getByTestId('calibration-start'));
        const off = closeOnEscape(other);
        await fireEvent.keyDown(window, { key: 'Escape' });
        expect(other).toHaveBeenCalledTimes(1);
        expect(r.getByTestId('video-calibration').dataset.state).toBe('capturing');
        off();
        await fireEvent.keyDown(window, { key: 'Escape' });
        expect(r.getByTestId('video-calibration').dataset.state).toBe('none');
    });
});

describe('videoCalibration service', () => {
    test('a corrupt record reads as empty', () => {
        localStorage.setItem('blunderdb.transcription.videoCalibrations.5', '{"items":[{"name":"x","clicks":[[2,0]]}]}');
        expect(loadCalibrations(5)).toEqual({ items: [], active: null });
        localStorage.setItem('blunderdb.transcription.videoCalibrations.5', 'not json');
        expect(loadCalibrations(5).items).toEqual([]);
    });

    test('a record with corners that are no board, or no checker, loses them and keeps the rest', () => {
        const board = must(calibrateTables(/** @type {[number, number][]} */ (CORNERS)));
        const good = { name: 'a', ...board, player1: { at: /** @type {[number, number]} */ (CHECKER), ms: 0 } };
        const read = (/** @type {any} */ c) => {
            saveCalibrations(5, { items: [c], active: 'a' });
            return loadCalibrations(5).items[0];
        };
        expect(read(good)).toEqual(good);
        const bare = { name: 'a', clicks: board.clicks, modelToImage: board.modelToImage };
        expect(read({ ...good, corners: CORNERS.slice(1) })).toEqual(bare);
        expect(read({ ...good, corners: CORNERS.map(() => [0.5, 0.5]) })).toEqual(bare);
        expect(read({ ...good, player1: { at: [2, 0], ms: 0 } })).toEqual(bare);
        expect(read({ ...good, player1: { at: CHECKER, ms: 'now' } })).toEqual(bare);
    });

    test('the picture rect and the pointer follow the rotation', () => {
        const pic = pictureRect(400, 200, 200, 200);
        expect(pic).toEqual({ x: 100, y: 0, w: 200, h: 200 });
        expect(pointerToPicture(0, 0, 0, pic, 400, 200)).toEqual([0.5, 0.5]);
        expect(pointerToPicture(-150, 0, 0, pic, 400, 200)).toBeNull();
        // Turned 90 degrees clockwise, the picture's top is on the screen's right.
        const p = pointerToPicture(50, 0, 90, pictureRect(200, 200, 200, 200), 200, 200);
        expect(p?.[0]).toBeCloseTo(0.5);
        expect(p?.[1]).toBeCloseTo(0.25);
    });

    // The chain from a pointer event to the picture, as WebKitGTK and Chromium give it under the
    // interface's CSS zoom: event and bounding rect in window pixels, offsetWidth in layout pixels.
    // The device pixel ratio enters neither. Written from the screen side: where a point of the
    // video is drawn, then read back.
    describe.each([1, 1.25, 1.5, 2])('zoom %f', (zoom) => {
        test.each([
            [640, 480, 500, 240], // bars left and right
            [640, 480, 400, 400], // bars above and below
            [1280, 720, 500, 240],
            [1280, 720, 400, 400]
        ])('video %i×%i in a %i×%i pane: the loupe is centred where the click lands', (mw, mh, bw, bh) => {
            for (const scale of [1, 1 / 1.1]) {
                const pic = pictureRect(bw, bh, mw, mh, scale);
                const rect = { left: 37 * zoom, top: 52 * zoom, width: bw * zoom, height: bh * zoom };
                for (const [vx, vy] of [
                    [0, 0],
                    [mw / 4, mh / 4],
                    [mw - 1, mh / 2]
                ]) {
                    const clientX = rect.left + (pic.x + (vx / mw) * pic.w) * zoom;
                    const clientY = rect.top + (pic.y + (vy / mh) * pic.h) * zoom;
                    const p = must(pointerOnPicture(clientX, clientY, rect, bw, bh, 0, mw, mh, scale));
                    expect(p.k).toBeCloseTo(zoom, 9);
                    expect(p.fx * mw).toBeCloseTo(vx, 3);
                    expect(p.fy * mh).toBeCloseTo(vy, 3);
                    const src = must(loupeSource(p.fx, p.fy, pic, mw, mh, 24));
                    expect(src.sx + src.sw / 2).toBeCloseTo(vx, 3);
                    expect(src.sy + src.sh / 2).toBeCloseTo(vy, 3);
                    // A square on screen: as many layout pixels across as down.
                    expect((src.sw * pic.w) / mw).toBeCloseTo((src.sh * pic.h) / mh, 9);
                }
                // Outside the picture, in the bars, nothing is placed.
                const bar = pic.x > 1 ? [rect.left + (pic.x / 2) * zoom, rect.top + (bh / 2) * zoom] : [rect.left + (bw / 2) * zoom, rect.top + (pic.y / 2) * zoom];
                if (pic.x > 1 || pic.y > 1) expect(pointerOnPicture(bar[0], bar[1], rect, bw, bh, 0, mw, mh, scale)).toBeNull();
            }
        });
    });

    test('the loupe magnifies the screen, not the video: its field is the same on screen at any definition', () => {
        for (const [mw, mh] of [
            [640, 480],
            [1920, 1080]
        ]) {
            const pic = pictureRect(500, 240, mw, mh);
            const src = must(loupeSource(0.5, 0.5, pic, mw, mh, 24));
            expect((src.sw * pic.w) / mw).toBeCloseTo(24, 9);
        }
        expect(loupeSource(0.5, 0.5, { w: 0, h: 0 }, 640, 480, 24)).toBeNull();
        expect(loupeSource(0.5, 0.5, { w: 400, h: 300 }, 0, 0, 24)).toBeNull();
    });

    test('turned, the rect bounds the turned element and the zoom is still read off it', () => {
        // An element 200×400 turned by 90 degrees shows 400×200; zoomed 1.5, 600×300 on screen.
        const rect = { left: 10, top: 20, width: 600, height: 300 };
        const p = must(pointerOnPicture(10 + 300, 20 + 150, rect, 200, 400, 90, 200, 400));
        expect(p.k).toBeCloseTo(1.5, 9);
        expect(p.fx).toBeCloseTo(0.5, 6);
        expect(p.fy).toBeCloseTo(0.5, 6);
    });

    test('free names', () => {
        expect(freeName([{ name: 'A', clicks: [], modelToImage: [] }], 'A')).toBe('A 2');
    });
});
