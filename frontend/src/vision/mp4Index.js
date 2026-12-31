/**
 * L'index de la piste vidéo H.264 d'un fichier MP4 / MOV, lu par plages : où est chaque image dans le
 * fichier, quand elle s'affiche, et lesquelles se décodent seules. De quoi donner la vidéo à un
 * `VideoDecoder` sans la confier au lecteur du navigateur. Tout autre conteneur ou codec est refusé
 * (`null`) : l'appelant garde alors le `<video>`.
 *
 * Aucune importation : le Worker du flux le charge tel quel.
 */

/** Taille des en-têtes de boîte lus pour descendre le fichier. */
const HEADER = 16;
/** Boîtes de premier niveau parcourues avant de renoncer à trouver `moov`. */
const TOP_BOXES = 64;
/** Au-delà, `moov` n'est pas celui d'une vidéo de match : refusé plutôt que chargé en mémoire. */
const MAX_MOOV = 256 << 20;

/**
 * @typedef {(start: number, end: number) => Promise<{ bytes: Uint8Array, size: number }>} ReadRange
 *   les octets `start` à `end` compris, et la taille du fichier
 *
 * @typedef {object} VideoIndex
 * @property {string} codec chaîne WebCodecs (`avc1.PPCCLL`)
 * @property {Uint8Array} description la boîte `avcC`
 * @property {number} width
 * @property {number} height
 * @property {Float64Array} offset position de chaque image dans le fichier, dans l'ordre de décodage
 * @property {Uint32Array} size
 * @property {Float64Array} us instant d'affichage (µs), sur l'horloge de `<video>.currentTime`
 * @property {Uint8Array} key 1 pour une image qui se décode seule
 */

/** @param {Uint8Array} b @param {number} at */
const fourcc = (b, at) => String.fromCharCode(b[at], b[at + 1], b[at + 2], b[at + 3]);

/**
 * `moov`, lu en entier.
 * @param {ReadRange} read @returns {Promise<Uint8Array | null>}
 */
async function readMoov(read) {
    let at = 0;
    let fileSize = Infinity;
    for (let n = 0; n < TOP_BOXES && at + 8 <= fileSize; n++) {
        const { bytes, size: total } = await read(at, at + HEADER - 1);
        fileSize = total;
        if (bytes.length < 8) return null;
        const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
        let size = view.getUint32(0);
        if (size === 1) size = Number(view.getBigUint64(8));
        else if (size === 0) size = fileSize - at;
        if (size < 8) return null;
        if (fourcc(bytes, 4) === 'moov') {
            if (size > MAX_MOOV) return null;
            return (await read(at, at + size - 1)).bytes;
        }
        at += size;
    }
    return null;
}

/**
 * @param {ReadRange} read
 * @returns {Promise<VideoIndex | null>}
 */
export async function readVideoIndex(read) {
    const moov = await readMoov(read);
    return moov && parseMoov(moov);
}

/**
 * @param {Uint8Array} moov la boîte entière, en-tête compris
 * @returns {VideoIndex | null}
 */
export function parseMoov(moov) {
    const view = new DataView(moov.buffer, moov.byteOffset, moov.byteLength);
    /** @typedef {[string, number, number]} Box type, début du contenu, fin */
    /** @param {number} from @param {number} to @returns {Box[]} */
    const children = (from, to) => {
        /** @type {Box[]} */
        const out = [];
        while (from + 8 <= to) {
            let size = view.getUint32(from);
            let header = 8;
            if (size === 1) {
                size = Number(view.getBigUint64(from + 8));
                header = 16;
            } else if (size === 0) size = to - from;
            if (size < header || from + size > to) break;
            out.push([fourcc(moov, from + 4), from + header, from + size]);
            from += size;
        }
        return out;
    };
    /** @param {Box | undefined} box @param {...string} path @returns {Box | undefined} */
    const find = (box, ...path) => path.reduce((/** @type {Box | undefined} */ b, type) => b && children(b[1], b[2]).find((c) => c[0] === type), box);
    const u32 = (/** @type {number} */ at) => view.getUint32(at);

    /** @type {Box} */
    const root = ['moov', 8, moov.length];
    const mvhd = find(root, 'mvhd');
    const movieScale = mvhd ? u32(mvhd[1] + (moov[mvhd[1]] === 1 ? 20 : 12)) : 0;
    for (const trak of children(root[1], root[2]).filter((b) => b[0] === 'trak')) {
        const hdlr = find(trak, 'mdia', 'hdlr');
        if (!hdlr || fourcc(moov, hdlr[1] + 8) !== 'vide') continue;
        const mdhd = find(trak, 'mdia', 'mdhd');
        const stbl = find(trak, 'mdia', 'minf', 'stbl');
        if (!mdhd || !stbl) return null;
        const timescale = u32(mdhd[1] + (moov[mdhd[1]] === 1 ? 20 : 12));
        const table = (/** @type {string} */ type) => find(stbl, type);

        const stsd = table('stsd');
        if (!stsd || u32(stsd[1] + 4) !== 1) return null;
        const entry = children(stsd[1] + 8, stsd[2])[0];
        if (!entry || (entry[0] !== 'avc1' && entry[0] !== 'avc3')) return null;
        const width = view.getUint16(entry[1] + 24);
        const height = view.getUint16(entry[1] + 26);
        const avcC = children(entry[1] + 78, entry[2]).find((b) => b[0] === 'avcC');
        if (!avcC) return null;
        const description = moov.slice(avcC[1], avcC[2]);
        const hex = (/** @type {number} */ x) => x.toString(16).padStart(2, '0');
        const codec = `avc1.${hex(description[1])}${hex(description[2])}${hex(description[3])}`;

        const stsz = table('stsz');
        const stco = table('stco');
        const co64 = table('co64');
        const stsc = table('stsc');
        const stts = table('stts');
        if (!stsz || !(stco || co64) || !stsc || !stts) return null;
        const fixed = u32(stsz[1] + 4);
        const count = u32(stsz[1] + 8);
        const size = new Uint32Array(count);
        for (let i = 0; i < count; i++) size[i] = fixed || u32(stsz[1] + 12 + 4 * i);

        const offset = new Float64Array(count);
        const chunks = stco ? u32(stco[1] + 4) : u32(/** @type {Box} */ (co64)[1] + 4);
        const chunkOffset = (/** @type {number} */ c) => (stco ? u32(stco[1] + 8 + 4 * c) : Number(view.getBigUint64(/** @type {Box} */ (co64)[1] + 8 + 8 * c)));
        const runs = u32(stsc[1] + 4);
        for (let c = 0, run = 0, i = 0; c < chunks && i < count; c++) {
            while (run + 1 < runs && u32(stsc[1] + 8 + 12 * (run + 1)) <= c + 1) run++;
            let at = chunkOffset(c);
            for (let k = u32(stsc[1] + 8 + 12 * run + 4); k > 0 && i < count; k--, i++) {
                offset[i] = at;
                at += size[i];
            }
        }

        const pts = new Float64Array(count);
        let t = 0;
        for (let e = 0, i = 0, n = u32(stts[1] + 4); e < n; e++) {
            const delta = u32(stts[1] + 12 + 8 * e);
            for (let c = u32(stts[1] + 8 + 8 * e); c > 0 && i < count; c--, i++) {
                pts[i] = t;
                t += delta;
            }
        }
        const ctts = table('ctts');
        if (ctts) {
            for (let e = 0, i = 0, n = u32(ctts[1] + 4); e < n; e++) {
                const shift = view.getInt32(ctts[1] + 12 + 8 * e);
                for (let c = u32(ctts[1] + 8 + 8 * e); c > 0 && i < count; c--, i++) pts[i] += shift;
            }
        }

        const key = new Uint8Array(count);
        const stss = table('stss');
        if (stss) for (let e = 0, n = u32(stss[1] + 4); e < n; e++) key[u32(stss[1] + 8 + 4 * e) - 1] = 1;
        else key.fill(1);

        // The edit list sets where the media starts on the presentation clock: empty edits delay
        // it, the first real one skips its first `media_time` units.
        let delayUs = 0;
        let skip = 0;
        const elst = find(trak, 'edts', 'elst');
        if (elst) {
            const v1 = moov[elst[1]] === 1;
            const step = v1 ? 20 : 12;
            for (let e = 0, n = u32(elst[1] + 4); e < n; e++) {
                const at = elst[1] + 8 + step * e;
                const duration = v1 ? Number(view.getBigUint64(at)) : u32(at);
                const mediaTime = v1 ? Number(view.getBigInt64(at + 8)) : view.getInt32(at + 4);
                if (mediaTime >= 0) {
                    skip = mediaTime;
                    break;
                }
                if (movieScale > 0) delayUs += (duration * 1e6) / movieScale;
            }
        }
        const us = new Float64Array(count);
        for (let i = 0; i < count; i++) us[i] = Math.round(((pts[i] - skip) * 1e6) / timescale + delayUs);
        return { codec, description, width, height, offset, size, us, key };
    }
    return null;
}
