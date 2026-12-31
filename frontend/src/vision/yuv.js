/**
 * Une image décodée (`VideoFrame`) en RGBA, à la taille des passes, sans la gestion des couleurs du
 * navigateur : `drawImage` d'une `VideoFrame` sous WebKitGTK décale la luminance de quelques niveaux
 * par rapport à celle du `<video>`, sur laquelle les réseaux et leurs seuils ont été réglés.
 *
 * Aucune importation : le Worker du flux le charge tel quel.
 */

/**
 * Les coefficients de studio BT.601 à trois décimales de `glcolorconvert` (GStreamer), pour toute
 * vidéo : le `<video>` de WebKitGTK passe par lui, y compris pour une vidéo marquée BT.709, et c'est
 * ce qu'il montre que les réseaux lisent. Plus près de ses images que les coefficients exacts.
 */
const STUDIO = { y: 1.164, rv: 1.596, gu: 0.391, gv: 0.813, bu: 2.018 };

/**
 * La conversion : la luminance par table, la chroma par coefficients.
 * @param {boolean} fullRange
 */
function tables(fullRange) {
    const y = new Float32Array(256);
    if (fullRange) {
        for (let i = 0; i < 256; i++) y[i] = i;
        return { y, rv: 1.402, gu: 0.344136, gv: 0.714136, bu: 1.772 };
    }
    for (let i = 0; i < 256; i++) y[i] = (i - 16) * STUDIO.y;
    return { y, rv: STUDIO.rv, gu: STUDIO.gu, gv: STUDIO.gv, bu: STUDIO.bu };
}

/**
 * Les deux lignes (ou colonnes) de chroma qui entourent chaque ligne de l'image, et le poids de la
 * seconde : la chroma est au centre de chaque carré de quatre pixels, interpolée linéairement comme
 * le fait le rendu du `<video>`.
 * @param {number} n taille de l'image sur cet axe
 */
function chromaTaps(n) {
    const half = (n + 1) >> 1;
    const near = new Int32Array(n);
    const far = new Int32Array(n);
    for (let i = 0; i < n; i++) {
        const c = i >> 1;
        near[i] = c;
        far[i] = Math.min(half - 1, Math.max(0, i & 1 ? c + 1 : c - 1));
    }
    return { near, far };
}

/**
 * RGBA de plans 4:2:0 (I420 : U et V séparés ; NV12 : entrelacés), à la taille du codage.
 * @param {Uint8Array} src
 * @param {{ offset: number, stride: number }[]} layout
 * @param {'I420' | 'NV12'} format
 * @param {number} width
 * @param {number} height
 * @param {ReturnType<typeof tables>} t
 * @param {Uint8ClampedArray} out
 */
function toRgba(src, layout, format, width, height, t, out) {
    const [yp, up, vp] = layout;
    const nv12 = format === 'NV12';
    const step = nv12 ? 2 : 1;
    // In NV12, V follows U in the same plane.
    const vo = nv12 ? 1 : 0;
    const rows = chromaTaps(height);
    const cols = chromaTaps(width);
    const u = new Float32Array(width);
    const v = new Float32Array(width);
    for (let row = 0; row < height; row++) {
        const a = up.offset + rows.near[row] * up.stride;
        const b = up.offset + rows.far[row] * up.stride;
        const aV = nv12 ? a : vp.offset + rows.near[row] * vp.stride;
        const bV = nv12 ? b : vp.offset + rows.far[row] * vp.stride;
        for (let col = 0; col < width; col++) {
            const n = cols.near[col] * step;
            const f = cols.far[col] * step;
            u[col] = 0.5625 * src[a + n] + 0.1875 * (src[a + f] + src[b + n]) + 0.0625 * src[b + f];
            v[col] = 0.5625 * src[aV + n + vo] + 0.1875 * (src[aV + f + vo] + src[bV + n + vo]) + 0.0625 * src[bV + f + vo];
        }
        const yRow = yp.offset + row * yp.stride;
        let o = row * width * 4;
        for (let col = 0; col < width; col++, o += 4) {
            const Y = t.y[src[yRow + col]];
            const U = u[col] - 128;
            const V = v[col] - 128;
            out[o] = Y + t.rv * V;
            out[o + 1] = Y - t.gu * U - t.gv * V;
            out[o + 2] = Y + t.bu * U;
            out[o + 3] = 255;
        }
    }
}

/**
 * Le convertisseur des images d'une vidéo, à la taille `width × height`.
 * @param {number} width @param {number} height
 * @returns {(frame: VideoFrame) => Promise<ImageData>} rejette pour un format qu'il ne sait pas lire
 */
export function frameConverter(width, height) {
    /** @type {ReturnType<typeof tables> | null} */
    let t = null;
    /** @type {{ canvas: OffscreenCanvas, ctx: OffscreenCanvasRenderingContext2D, out: OffscreenCanvasRenderingContext2D } | null} */
    let scaler = null;
    return async (frame) => {
        const format = frame.format;
        if (format !== 'I420' && format !== 'NV12') throw new Error(`vision: frames in ${format} are not read`);
        const rect = frame.visibleRect ?? undefined;
        const w = rect?.width ?? frame.displayWidth;
        const h = rect?.height ?? frame.displayHeight;
        const buffer = new Uint8Array(frame.allocationSize({ rect }));
        const layout = await frame.copyTo(buffer, { rect });
        t ??= tables(frame.colorSpace?.fullRange === true);
        const full = new ImageData(w, h);
        toRgba(buffer, layout, format, w, h, t, full.data);
        if (w === width && h === height) return full;
        // Scaled as the `<video>` is: converted at its own size, then drawn smaller.
        if (!scaler || scaler.canvas.width !== w || scaler.canvas.height !== h) {
            const canvas = new OffscreenCanvas(w, h);
            const ctx = canvas.getContext('2d');
            const out = new OffscreenCanvas(width, height).getContext('2d', { willReadFrequently: true });
            if (!ctx || !out) throw new Error('vision: no 2d context');
            out.imageSmoothingEnabled = true;
            out.imageSmoothingQuality = 'high';
            scaler = { canvas, ctx, out };
        }
        scaler.ctx.putImageData(full, 0, 0);
        scaler.out.clearRect(0, 0, width, height);
        scaler.out.drawImage(scaler.canvas, 0, 0, width, height);
        return scaler.out.getImageData(0, 0, width, height);
    };
}
