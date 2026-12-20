import { beforeAll, describe, expect, it } from 'vitest';
import { prepareRegistration, registerFrame } from '../vision/geometry/index.js';
import { buildPyramid, trackPoints } from '../vision/geometry/opticalFlow.js';
import { toLuma } from '../vision/pixels.js';
import { FIXTURE, TABLES, calibrationPicture, cornerGap, height, movedPicture, sha, width } from './fixtures/vision/camera.js';

describe('registration against the campaign chain', () => {
    /** @type {ReturnType<typeof calibrationPicture>} */ let calibration;
    /** @type {ReturnType<typeof calibrationPicture>} */ let moved;
    /** @type {ReturnType<typeof prepareRegistration>} */ let reference;
    beforeAll(() => {
        calibration = calibrationPicture();
        moved = movedPicture(calibration);
        reference = prepareRegistration(calibration, TABLES);
    });

    it('works on the pictures the reference was computed on', () => {
        expect([sha(calibration), sha(moved)]).toEqual([FIXTURE.reference, FIXTURE.image]);
    });

    it('takes the same corners, strongest first', () => {
        expect(reference.corners).toEqual(FIXTURE.coins);
    });

    it('follows each corner to the same place', () => {
        const found = trackPoints(reference.pyramid, buildPyramid(toLuma(moved)), FIXTURE.coins);
        FIXTURE.suivis.forEach((/** @type {number[] | null} */ want, /** @type {number} */ i) => {
            if (want) expect(Math.hypot((found[i]?.[0] ?? NaN) - want[0], (found[i]?.[1] ?? NaN) - want[1])).toBeLessThan(0.01);
        });
    });

    it('gives the same homography, the camera movement and not that of the hand', () => {
        const { homography, points, inliers } = registerFrame(reference, moved);
        if (!homography) throw new Error('the board is in the frame');
        expect(cornerGap(homography, FIXTURE.homographie)).toBeLessThan(0.01);
        expect(cornerGap(homography, FIXTURE.mouvement)).toBeLessThan(0.2);
        expect(Math.abs(points - FIXTURE.points)).toBeLessThanOrEqual(3);
        expect(Math.abs(inliers - FIXTURE.accord)).toBeLessThanOrEqual(3);
        expect(inliers).toBeLessThan(points);
    });

    it('gives the same homography again', () => {
        expect(registerFrame(reference, moved)).toEqual(registerFrame(reference, moved));
    });

    it('says the board is not there rather than that the camera did not move', () => {
        const black = { width, height, data: new Uint8ClampedArray(width * height * 4) };
        expect(registerFrame(reference, black)).toEqual({ homography: null, points: 0, inliers: 0 });
        // Texture of its own: a few corners land somewhere, and no ten of them agree.
        const other = { width, height, data: Uint8ClampedArray.from(black.data, (_, i) => ((((i >> 2) * 7919) % 65521) * 48271) % 251) };
        const lost = registerFrame(reference, other);
        expect(lost.homography).toBeNull();
        expect(lost.inliers).toBeLessThan(10);
    });

    it.each([
        [1.2, true],
        [1.45, false]
    ])('board %f times as wide: accepted %s', (zoom, accepted) => {
        const [w, h] = [320, 240];
        const scene = (/** @type {number} */ z) => {
            const data = new Uint8ClampedArray(w * h * 4);
            for (let i = 0; i < data.length; i++) {
                const p = i >> 2;
                const [x, y] = [((p % w) - w / 2) / z, (Math.floor(p / w) - h / 2) / z];
                data[i] = 128 + 50 * Math.sin(x / 7 + 2 * Math.sin(y / 19)) + 50 * Math.sin(y / 8 + 2 * Math.sin(x / 23));
            }
            return { width: w, height: h, data };
        };
        /** @type {(x0: number, x1: number) => [number, number][]} */
        const table = (x0, x1) => [
            [x0, 70],
            [x1, 70],
            [x1, 170],
            [x0, 170]
        ];
        const { homography, inliers } = registerFrame(prepareRegistration(scene(1), { left: table(100, 155), right: table(165, 220) }), scene(zoom));
        expect(inliers).toBeGreaterThan(30);
        expect(homography !== null).toBe(accepted);
    });

    it('refuses a homography that fewer than ten corners agree on', () => {
        const [w, h] = [320, 240];
        // Sixteen dots, each gone its own way: every corner is followed, no movement explains them.
        const dots = (/** @type {number} */ reach) => {
            const data = new Uint8ClampedArray(w * h * 4).fill(60);
            for (let k = 0; k < 16; k++) {
                const [a, b] = [95 + (k % 4) * 42 + reach * Math.sin(k * 5), 60 + (k >> 2) * 40 + reach * Math.cos(k * k * 3)];
                for (let y = Math.floor(b - 9); y < b + 9; y++)
                    for (let x = Math.floor(a - 9); x < a + 9; x++) data.fill(60 + 180 * Math.exp(-((x - a) ** 2 + (y - b) ** 2) / 8), (y * w + x) * 4, (y * w + x) * 4 + 4);
            }
            return { width: w, height: h, data };
        };
        /** @type {(x0: number, x1: number) => [number, number][]} */
        const table = (x0, x1) => [
            [x0, 50],
            [x1, 50],
            [x1, 190],
            [x0, 190]
        ];
        const { homography, points, inliers } = registerFrame(prepareRegistration(dots(0), { left: table(85, 155), right: table(165, 235) }), dots(10));
        expect(points).toBeGreaterThanOrEqual(10);
        expect(inliers).toBeGreaterThanOrEqual(4);
        expect(inliers).toBeLessThan(10);
        expect(homography).toBeNull();
    });

    it('refuses a frame of another size', () => {
        expect(() => registerFrame(reference, { width: height, height: width, data: moved.data })).toThrow(RangeError);
    });
});
