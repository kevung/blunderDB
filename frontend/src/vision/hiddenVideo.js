/**
 * Le `<video>` à soi d'une passe de la vision : celui du lecteur de la page ne peut pas être déplacé
 * pour elle.
 */

const METADATA_TIMEOUT_MS = 15000;

/** L'adresse que `internal/gui/media.go` sert à qui enchaîne les sauts. @param {string} src */
const forSeeks = (src) => (/^http:\/\/127\.0\.0\.1:\d+\/media\/\w+$/.test(src) ? `${src}?seeks` : src);

/**
 * Le `<video>` de la passe. WebKitGTK ne peint que ce qui est dans la fenêtre et n'est pas en
 * `display: none` : il y est, transparent à la souris et invisible.
 * @param {string} src @returns {HTMLVideoElement}
 */
export function hiddenVideo(src) {
    const video = document.createElement('video');
    video.crossOrigin = 'anonymous';
    video.muted = true;
    // With `auto`, WebKitGTK copies the whole file into /var/tmp as it seeks, and the element fails once
    // that disk is full. The file is a local one, read by ranges.
    video.preload = 'metadata';
    video.tabIndex = -1;
    video.setAttribute('aria-hidden', 'true');
    video.dataset.testid = 'assist-video';
    video.style.cssText = 'position:fixed;left:0;bottom:0;width:160px;height:90px;visibility:hidden;pointer-events:none;z-index:-1';
    video.src = forSeeks(src);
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
        const failed = () => settle(() => reject(new Error(`vision: the video does not load${video.error ? ` (${video.error.code}: ${video.error.message})` : ''}`)));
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

/** Un premier élément qui ne charge pas peut n'être qu'une machine occupée. */
const OPENINGS = 2;

/**
 * Le `<video>` d'une passe, remplaçable : un seul à la fois, et aucun après un échec, une annulation ou
 * `close`.
 * @param {string} src @param {(src: string) => HTMLVideoElement} [create]
 */
export function videoSource(src, create = hiddenVideo) {
    /** @type {HTMLVideoElement | null} */
    let video = null;
    let closed = false;
    const drop = () => {
        if (video) discardVideo(video);
        video = null;
    };

    /** @param {AbortSignal} [signal] @returns {Promise<HTMLVideoElement>} */
    async function reopen(signal) {
        signal?.throwIfAborted();
        if (closed) throw new Error('vision: the video source is closed');
        drop();
        const own = (video = create(src));
        try {
            await metadata(own, signal);
            signal?.throwIfAborted();
            if (video !== own) throw new Error('vision: the video source is closed');
            return own;
        } catch (err) {
            if (video === own) drop();
            throw err;
        }
    }

    return {
        reopen,
        /** Le premier élément. @param {AbortSignal} [signal] @returns {Promise<HTMLVideoElement>} */
        async open(signal) {
            for (let n = 1; ; n++) {
                try {
                    return await reopen(signal);
                } catch (err) {
                    if (closed || signal?.aborted || n >= OPENINGS) throw err;
                }
            }
        },
        close() {
            closed = true;
            drop();
        }
    };
}
