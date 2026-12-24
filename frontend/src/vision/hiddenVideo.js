/**
 * Le `<video>` à soi d'une passe de la vision : celui du lecteur de la page ne peut pas être déplacé
 * pour elle.
 */

const METADATA_TIMEOUT_MS = 15000;

/**
 * Le `<video>` de la passe. WebKitGTK ne peint que ce qui est dans la fenêtre et n'est pas en
 * `display: none` : il y est, transparent à la souris et invisible.
 * @param {string} src @returns {HTMLVideoElement}
 */
export function hiddenVideo(src) {
    const video = document.createElement('video');
    video.crossOrigin = 'anonymous';
    video.muted = true;
    video.preload = 'auto';
    video.tabIndex = -1;
    video.setAttribute('aria-hidden', 'true');
    video.dataset.testid = 'assist-video';
    video.style.cssText = 'position:fixed;left:0;bottom:0;width:160px;height:90px;visibility:hidden;pointer-events:none;z-index:-1';
    video.src = src;
    document.body.appendChild(video);
    return video;
}

/** @param {HTMLVideoElement} video @param {AbortSignal} [signal] rejette dès qu'il s'arrête @returns {Promise<void>} */
export function metadata(video, signal) {
    if (video.videoWidth > 0) return Promise.resolve();
    return new Promise((resolve, reject) => {
        const settle = (/** @type {() => void} */ then) => {
            clearTimeout(timer);
            video.removeEventListener('loadedmetadata', loaded);
            video.removeEventListener('error', failed);
            signal?.removeEventListener('abort', stopped);
            then();
        };
        const loaded = () => settle(resolve);
        const failed = () => settle(() => reject(new Error('vision: the video does not load')));
        const stopped = () => settle(() => reject(signal?.reason));
        const timer = setTimeout(failed, METADATA_TIMEOUT_MS);
        video.addEventListener('loadedmetadata', loaded);
        video.addEventListener('error', failed);
        signal?.addEventListener('abort', stopped);
        if (signal?.aborted) stopped();
    });
}

/** @param {HTMLVideoElement} video */
export function discardVideo(video) {
    video.removeAttribute('src');
    video.load();
    video.remove();
}
