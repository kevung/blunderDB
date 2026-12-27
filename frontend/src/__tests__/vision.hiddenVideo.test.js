/** vision.hiddenVideo.test.js — le `<video>` d'une passe : arrêtée pendant qu'il charge, elle rend la main aussitôt. */

import { afterEach, test, expect, vi } from 'vitest';
import { hiddenVideo, metadata, videoSource } from '../vision/hiddenVideo.js';

test('stopped while the video loads, or before, it rejects at once with the reason', async () => {
    const video = document.createElement('video');
    const control = new AbortController();
    const waiting = metadata(video, control.signal);
    control.abort(new Error('off'));
    await expect(waiting).rejects.toThrow('off');
    await expect(metadata(video, control.signal)).rejects.toThrow('off');
});

// The local media server paces what it sends to a reader that seeks; no other address is touched.
test.each([
    ['http://127.0.0.1:42463/media/9316ac', 'http://127.0.0.1:42463/media/9316ac?seeks'],
    ['https://example.org/media/v.mp4?sig=1', 'https://example.org/media/v.mp4?sig=1']
])('%s is asked for as %s', (src, asked) => {
    const video = hiddenVideo(src);
    expect(video.src).toBe(asked);
    video.remove();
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

/** A source whose elements load when told to, and what is left of them in the page. */
function source() {
    vi.spyOn(HTMLMediaElement.prototype, 'load').mockImplementation(() => {});
    const create = vi.fn(hiddenVideo);
    const inPage = () => [...document.querySelectorAll('video')];
    const tell = (/** @type {string} */ type) => inPage().at(-1)?.dispatchEvent(new Event(type));
    return { own: videoSource('v.mp4', create), create, inPage, tell };
}
afterEach(() => vi.restoreAllMocks());

test('another element takes the place of the first, and closed, none is left', async () => {
    const { own, inPage, tell } = source();
    const opened = own.open();
    tell('loadedmetadata');
    const first = await opened;
    // WebKitGTK copies the whole file to /var/tmp for an element that may preload it.
    expect(first.preload).toBe('metadata');
    const again = own.reopen();
    tell('loadedmetadata');
    const second = await again;
    expect(second).not.toBe(first);
    expect(inPage()).toEqual([second]);
    own.close();
    expect(inPage()).toEqual([]);
    await expect(own.reopen()).rejects.toThrow('closed');
    expect(inPage()).toEqual([]);
});

test('a first element that does not load gets a second chance, not a third', async () => {
    const { own, create, inPage, tell } = source();
    const opened = own.open();
    tell('error');
    await vi.waitFor(() => expect(create).toHaveBeenCalledTimes(2));
    tell('error');
    await expect(opened).rejects.toThrow('does not load');
    expect(create).toHaveBeenCalledTimes(2);
    expect(inPage()).toEqual([]);
});

test.each(['aborted', 'closed'])('%s while an element loads, none is left', async (how) => {
    const { own, create, inPage, tell } = source();
    const control = new AbortController();
    const opened = own.open(control.signal);
    if (how === 'aborted') control.abort(new Error('off'));
    else {
        const loading = inPage()[0];
        own.close();
        loading.dispatchEvent(new Event('loadedmetadata'));
    }
    await expect(opened).rejects.toThrow(how === 'aborted' ? 'off' : 'closed');
    tell('loadedmetadata');
    expect(create).toHaveBeenCalledTimes(1);
    expect(inPage()).toEqual([]);
});
