#!/usr/bin/env node
// Images de la webview pour le banc de fidélité, sans l'application : une page minimale charge
// `frontend/src/vision/benchFrames.js` (le module que le bouton de banc de l'application appelle)
// dans un navigateur piloté par Playwright, lit la vidéo par `<video>` → canvas aux instants de
// `extract.py`, et écrit `<sortie>/<ms>.png`. Le serveur local sert la vidéo avec Range : sans
// lui, un `<video>` ne sait pas chercher.
//
//   node tools/vision/bench-frames.mjs <vidéo> <sortie> [--browser chromium|webkit]
//        [--exe /usr/bin/chromium] [--phase 62] [--from ms] [--to ms] [--skip-dir dossier] [--serve]
//
// Les images déjà écrites (`<ms>.png` ou `<ms>.jpg`, dans la sortie ou dans `--skip-dir`) sont
// sautées : une coupure se reprend.
// Le Chromium de Playwright ne lit pas le H.264 ; `--exe` désigne un Chromium qui le lit.
import { createServer } from 'node:http';
import { createReadStream, existsSync, mkdirSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import { dirname, extname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createRequire } from 'node:module';

const HERE = dirname(fileURLToPath(import.meta.url));
const FRONTEND = resolve(HERE, '../../frontend');
const require = createRequire(join(FRONTEND, 'package.json'));
const { chromium, webkit } = require('playwright');

const args = process.argv.slice(2);
const opt = (name, def) => {
    const i = args.indexOf(`--${name}`);
    return i < 0 ? def : args.splice(i, 2)[1];
};
const browserName = opt('browser', 'chromium');
const exe = opt('exe', undefined);
const phaseMs = Number(opt('phase', '62'));
const from = Number(opt('from', '0'));
const to = Number(opt('to', 'Infinity'));
const skipDir = opt('skip-dir', undefined);
const serveOnly = args.includes('--serve') && args.splice(args.indexOf('--serve'), 1);
const [video, out] = args;
if (!video || !out) {
    console.error('usage: bench-frames.mjs <video> <out> [--browser chromium|webkit] [--exe path] [--phase ms] [--from ms] [--to ms]');
    process.exit(2);
}
mkdirSync(out, { recursive: true });

const MIME = { '.mp4': 'video/mp4', '.mov': 'video/quicktime', '.webm': 'video/webm', '.mkv': 'video/x-matroska' };
const PAGE = `<!doctype html><meta charset="utf-8"><video id="v" muted preload="auto" src="/video"></video>
<script type="module">
import { exportBenchFrames } from '/vision/benchFrames.js';
import { frameTimes } from '/vision/frameCapture.js';
window.bench = { exportBenchFrames, frameTimes };
window.ready = new Promise((ok, ko) => {
    const v = document.getElementById('v');
    v.addEventListener('loadeddata', () => ok({ duration: v.duration, width: v.videoWidth, height: v.videoHeight }), { once: true });
    v.addEventListener('error', () => ko(new Error('video error ' + (v.error && v.error.code))), { once: true });
});
</script>`;

const server = createServer((req, res) => {
    if (req.url === '/') return res.writeHead(200, { 'content-type': 'text/html' }).end(PAGE);
    if (/^\/vision\/\w+\.js$/.test(req.url)) return res.writeHead(200, { 'content-type': 'text/javascript' }).end(readFileSync(join(FRONTEND, 'src', req.url)));
    if (req.url !== '/video') return res.writeHead(404).end();
    const size = statSync(video).size;
    const type = MIME[extname(video).toLowerCase()] ?? 'application/octet-stream';
    const m = /bytes=(\d*)-(\d*)/.exec(req.headers.range ?? '');
    if (!m) return createReadStream(video).pipe(res.writeHead(200, { 'content-type': type, 'content-length': size, 'accept-ranges': 'bytes' }));
    const start = m[1] ? Number(m[1]) : size - Number(m[2]);
    const end = m[1] && m[2] ? Math.min(Number(m[2]), size - 1) : size - 1;
    res.writeHead(206, { 'content-type': type, 'content-length': end - start + 1, 'content-range': `bytes ${start}-${end}/${size}`, 'accept-ranges': 'bytes' });
    createReadStream(video, { start, end }).pipe(res);
});
await new Promise((ok) => server.listen(0, '127.0.0.1', ok));
const port = /** @type {import('node:net').AddressInfo} */ (server.address()).port;
// --serve : la page et la vidéo seulement, pour un autre navigateur (WebKitGTK) qui les lit lui-même.
if (serveOnly) {
    console.log(`http://127.0.0.1:${port}/`);
    await new Promise(() => {});
}

const browser = await (browserName === 'webkit' ? webkit : chromium).launch({ executablePath: exe, args: browserName === 'chromium' ? ['--autoplay-policy=no-user-gesture-required'] : [] });
const page = await browser.newPage();
await page.exposeFunction('writeFrame', (ms, png) => writeFileSync(join(out, `${ms}.png`), Buffer.from(png, 'base64')));
await page.goto(`http://127.0.0.1:${port}/`);
const meta = await page.evaluate(() => window.ready);
const all = await page.evaluate((d) => window.bench.frameTimes(d), meta.duration);
const times = all.filter((ms) => ms >= from && ms <= to && !existsSync(join(out, `${ms}.png`)) && !existsSync(join(out, `${ms}.jpg`)) && !(skipDir && existsSync(join(skipDir, `${ms}.jpg`))));
console.log(JSON.stringify({ browser: browserName, version: browser.version(), ...meta, phaseMs, frames: all.length, todo: times.length }));
const t0 = Date.now();
for (let i = 0; i < times.length; i += 200) {
    const chunk = times.slice(i, i + 200);
    await page.evaluate(
        ({ chunk, phaseMs }) => window.bench.exportBenchFrames({ video: document.getElementById('v'), times: chunk, phaseMs, write: (ms, png) => window.writeFrame(ms, png) }),
        { chunk, phaseMs }
    );
    console.log(`${Math.min(i + 200, times.length)}/${times.length} ${((Date.now() - t0) / 1000).toFixed(0)} s`);
}
writeFileSync(join(out, 'frames.json'), JSON.stringify({ source: resolve(video), browser: browserName, version: browser.version(), ...meta, phaseMs, frames: all.length }, null, 2));
await browser.close();
server.close();
