/** vision.hiddenVideo.test.js — le `<video>` d'une passe : arrêtée pendant qu'il charge, elle rend la main aussitôt. */

import { test, expect } from 'vitest';
import { metadata } from '../vision/hiddenVideo.js';

test('stopped while the video loads, or before, it rejects at once with the reason', async () => {
    const video = document.createElement('video');
    const control = new AbortController();
    const waiting = metadata(video, control.signal);
    control.abort(new Error('off'));
    await expect(waiting).rejects.toThrow('off');
    await expect(metadata(video, control.signal)).rejects.toThrow('off');
});

test('loaded, or refused, it says so', async () => {
    const video = document.createElement('video');
    const loaded = metadata(video);
    video.dispatchEvent(new Event('loadedmetadata'));
    await expect(loaded).resolves.toBeUndefined();
    const refused = metadata(video);
    video.dispatchEvent(new Event('error'));
    await expect(refused).rejects.toThrow('does not load');
});
