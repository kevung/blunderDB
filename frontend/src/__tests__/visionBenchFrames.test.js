import { describe, test, expect, vi, afterEach } from 'vitest';

const gui = vi.hoisted(() => ({ SaveBoardImageDialog: vi.fn(), SaveBoardSVG: vi.fn(), SaveBoardPNG: vi.fn() }));
vi.mock('../../wailsjs/go/gui/App.js', () => gui);

import { exportBenchFrames } from '../vision/benchFrames.js';
import { frameSize, frameTimes, seekTime } from '../vision/frameCapture.js';
import { folderOf, saveBenchFrames } from '../services/visionBenchExport.js';
import { fakeBenchVideo, recordingCanvas } from './fixtures/vision/benchVideo.js';

afterEach(() => vi.clearAllMocks());

describe('webview frames for the fidelity bench', () => {
    test('the size is ffmpeg scale=-2:480, the width rounded to even as ffmpeg does', () => {
        expect(frameSize(1280, 720)).toEqual({ width: 854, height: 480 });
        expect(frameSize(640, 480)).toEqual({ width: 640, height: 480 });
        expect(frameSize(1920, 1080)).toEqual({ width: 854, height: 480 });
        expect(() => frameSize(0, 0)).toThrow();
    });

    // The portrait match of the campaign is a 480x640 video, read as it is.
    test('a portrait video has its 480 pixels in width', () => {
        expect(frameSize(480, 640)).toEqual({ width: 480, height: 640 });
        expect(frameSize(720, 1280)).toEqual({ width: 480, height: 854 });
    });

    test('the instants are those of extract.py: every 250 ms before the end', () => {
        expect(frameTimes(1)).toEqual([0, 250, 500, 750]);
        expect(frameTimes(1.2)).toEqual([0, 250, 500, 750, 1000]);
        expect(frameTimes(3064.5)).toHaveLength(12258);
        expect(frameTimes(0)).toEqual([]);
    });

    test('the seek lands just under half an 8 fps slot after the instant, as the fps filter picks', () => {
        expect(seekTime(1000)).toBeCloseTo(1.062, 9);
        expect(seekTime(1000, 0)).toBe(1);
    });

    test('each instant is sought, drawn at bench size with fine smoothing, written once, in order', async () => {
        const video = fakeBenchVideo({ width: 1280, height: 720, duration: 1, currentTime: 0.4 });
        const canvas = recordingCanvas();
        /** @type {[number, string][]} */
        const written = [];
        const done = await exportBenchFrames({ video, times: [0, 250, 500], write: (ms, png) => void written.push([ms, png]), createCanvas: canvas.create });
        expect(done).toEqual({ written: 3, endMs: null });
        expect(written.map(([ms]) => ms)).toEqual([0, 250, 500]);
        expect(written[1][1]).toBe('PNG@0.312');
        expect(video.seeks).toEqual([0.062, 0.312, 0.562, 0.4]);
        expect(canvas.size).toEqual({ width: 854, height: 480 });
        expect(canvas.ctx.imageSmoothingQuality).toBe('high');
        expect(canvas.ctx.drawImage).toHaveBeenLastCalledWith(video, 0, 0, 854, 480);
        expect(video.paused).toBe(true);
    });

    test('an abort stops between two frames and still restores the instant', async () => {
        const video = fakeBenchVideo({ width: 640, height: 480, duration: 10, currentTime: 2 });
        const ac = new AbortController();
        const write = vi.fn(() => ac.abort());
        const done = await exportBenchFrames({ video, times: [0, 250, 500], write, signal: ac.signal, createCanvas: recordingCanvas().create });
        expect(done).toEqual({ written: 1, endMs: null });
        expect(video.currentTime).toBe(2);
    });

    test('the pictures ending before the sound end the export; a black one is written like the others', async () => {
        const video = fakeBenchVideo({ width: 640, height: 480, duration: 1.2, look: (t) => (t > 0.7 ? 'unpainted' : t < 0.1 ? 'black' : 'ok') });
        const write = vi.fn();
        expect(await exportBenchFrames({ video, times: frameTimes(1.2), write, createCanvas: recordingCanvas().create })).toEqual({ written: 3, endMs: 750 });
        expect(write.mock.calls.map(([ms]) => ms)).toEqual([0, 250, 500]);
    }, 20000);

    test('a failed seek rejects instead of writing a stale frame', async () => {
        const video = fakeBenchVideo({ width: 640, height: 480, duration: 10, failAt: 0.312 });
        const write = vi.fn();
        await expect(exportBenchFrames({ video, times: [0, 250], write, createCanvas: recordingCanvas().create })).rejects.toThrow(/seek/);
        expect(write).toHaveBeenCalledTimes(1);
    });

    test('the app writes <ms>.png beside the named file, then the parameters in that file', async () => {
        gui.SaveBoardImageDialog.mockResolvedValue('/bench/w297/frames.json');
        const video = fakeBenchVideo({ width: 1280, height: 720, duration: 0.6 });
        const dir = await saveBenchFrames(video, { createCanvas: recordingCanvas().create });
        expect(dir).toBe('/bench/w297/');
        expect(gui.SaveBoardPNG.mock.calls.map(([p]) => p)).toEqual(['/bench/w297/0.png', '/bench/w297/250.png', '/bench/w297/500.png']);
        const [path, text] = gui.SaveBoardSVG.mock.calls[0];
        expect(path).toBe('/bench/w297/frames.json');
        expect(JSON.parse(text)).toEqual({ source: 'file:///v.mp4', videoWidth: 1280, videoHeight: 720, phaseMs: 62, frames: 3, endMs: null });
    });

    test('nothing is read when the dialog is cancelled', async () => {
        gui.SaveBoardImageDialog.mockResolvedValue('');
        const video = fakeBenchVideo({ width: 640, height: 480, duration: 1 });
        expect(await saveBenchFrames(video)).toBeNull();
        expect(video.seeks).toEqual([]);
        expect(gui.SaveBoardPNG).not.toHaveBeenCalled();
    });

    test('folderOf keeps the trailing separator, on Windows paths too', () => {
        expect(folderOf('/a/b/c.json')).toBe('/a/b/');
        expect(folderOf('C:\\a\\c.json')).toBe('C:\\a\\');
        expect(folderOf('c.json')).toBe('');
    });
});
