#!/usr/bin/env node
// Fidélité de la passe des dés contre la chaîne Python : la passe de l'application
// (`frontend/src/vision/dicePass.js`), ses Workers et ses poids, sur les images de référence
// décodées par OpenCV ; son cache est comparé à celui de la campagne.
//
//   node tools/vision/dice-bench.mjs <dossier d'images> <référence.json> [--workers 4] [--to ms]
//        [--out cache.json] [--python chemin]
//   node tools/vision/dice-bench.mjs --cache cache.json <référence.json>
//
// `référence.json` : une trace (`pkg/blunderdb/assist/testdata/f0/N297.trace.json`) ou l'objet
// `{ rayon, ms, P, lp }` que `vision-proto/export/chaine_des.py json` tire d'un cache `.npz`.
import { spawn } from 'node:child_process';
import { readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { isMainThread, parentPort, Worker } from 'node:worker_threads';

const FRONTEND = resolve(dirname(fileURLToPath(import.meta.url)), '../../frontend');
const source = (path) => import(join(FRONTEND, 'src/vision', path));

if (!isMainThread) {
    const { createDiceWorkerCore } = await source('diceWorkerCore.js');
    const { createModelLoader } = await source('nets/models.js');
    const weights = async (kind, version) => new Uint8Array(readFileSync(join(FRONTEND, `public/vision/${kind}.v${version}.safetensors`))).buffer;
    const core = createDiceWorkerCore({ post: (m) => parentPort.postMessage(m), loader: createModelLoader([weights]) });
    parentPort.on('message', (m) => void core.handle(m));
}

async function main() {
    const args = process.argv.slice(2);
    const opt = (name, def) => {
        const i = args.indexOf(`--${name}`);
        return i < 0 ? def : args.splice(i, 2)[1];
    };
    const workers = Number(opt('workers', '4'));
    const to = Number(opt('to', 'Infinity'));
    const out = opt('out');
    const cache = opt('cache');
    const python = opt('python', join(homedir(), 'src/vision-proto/.venv/bin/python'));
    if (args.length !== (cache ? 1 : 2)) {
        console.error('usage: dice-bench.mjs <images> <reference.json> | --cache <cache.json> <reference.json>');
        process.exit(2);
    }
    const reference = JSON.parse(readFileSync(args.at(-1), 'utf8'));
    const got = cache ? decode(JSON.parse(readFileSync(cache, 'utf8'))) : await run(args[0], { workers, to, python });
    if (out) writeFileSync(out, JSON.stringify(encode(got)));
    compare(got, decode(reference.des ?? reference));
}

/** Les images de référence, servies à la demande par OpenCV. */
function referenceImages(python, dir) {
    const server = spawn(python, ['-I', join(homedir(), 'src/vision-proto/export/images.py'), 'sert', dir], { stdio: ['pipe', 'pipe', 'inherit'] });
    let chunks = [];
    let length = 0;
    let wake = () => {};
    server.stdout.on('data', (b) => (chunks.push(b), (length += b.length), wake()));
    server.on('exit', (code) => code && process.exit(code));
    const take = async (n) => {
        while (length < n) await new Promise((r) => (wake = r));
        const all = Buffer.concat(chunks);
        chunks = [all.subarray(n)];
        length = all.length - n;
        return all.subarray(0, n);
    };
    return {
        width: 854,
        height: 480,
        phaseMs: 62,
        async grab(ms) {
            server.stdin.write(`${ms}\n`);
            const head = await take(8);
            const [width, height] = [head.readInt32LE(0), head.readInt32LE(4)];
            return { width, height, data: new Uint8ClampedArray(await take(width * height * 4)) };
        },
        close: () => server.stdin.end()
    };
}

function memoryStore(head) {
    const rows = new Map();
    return {
        head: async () => head,
        putHead: async (h) => void (head = h),
        instants: async () => [...rows.keys()],
        put: async (readings) => readings.forEach((r) => rows.set(r.ms, r)),
        readings: async () => [...rows.values()].sort((a, b) => a.ms - b.ms),
        clear: async () => rows.clear(),
        close() {}
    };
}

function createWorker() {
    const thread = new Worker(fileURLToPath(import.meta.url));
    const worker = { postMessage: (m, transfer) => thread.postMessage(m, transfer), terminate: () => thread.terminate(), onmessage: null, onerror: null };
    thread.on('message', (data) => worker.onmessage({ data }));
    thread.on('error', (err) => worker.onerror(err));
    return worker;
}

async function run(dir, { workers, to, python }) {
    const { runDicePass } = await source('dicePass.js');
    const all = readdirSync(dir).map((f) => parseInt(f)).sort((a, b) => a - b);
    const images = referenceImages(python, dir);
    const started = Date.now();
    let stage = '';
    const store = memoryStore();
    // The scale and the background come from the whole video; `--to` only shortens the last stage.
    if (to < Infinity) store.instants = async () => all.filter((ms) => ms > to);
    const result = await runDicePass({
        capture: images,
        times: all,
        store,
        workers,
        createWorker,
        onProgress: (p) => {
            if (p.stage !== stage || p.done === p.total || p.done % 1000 === 0) console.log(`${((Date.now() - started) / 1000).toFixed(0)} s ${p.stage} ${p.done}/${p.total}`);
            stage = p.stage;
        }
    });
    images.close();
    return { radius: result.radius, ms: result.ms, P: result.peaks, lp: result.logp };
}

const TYPES = { float32: Float32Array, int32: Int32Array };
const array = (a) => new TYPES[a.dtype](new Uint8Array(Buffer.from(a.b64, 'base64')).buffer);
const decode = (d) => ({ radius: typeof d.rayon === 'number' ? d.rayon : array(d.rayon)[0], ms: array(d.ms), P: array(d.P), lp: array(d.lp) });
const pack = (a, dtype) => ({ dtype, b64: Buffer.from(a.buffer, a.byteOffset, a.byteLength).toString('base64') });
const encode = (d) => ({ rayon: d.radius, ms: pack(d.ms, 'int32'), P: pack(d.P, 'float32'), lp: pack(d.lp, 'float32') });

/** Pics et lectures, rang par rang : position, hauteur, argmax, écart de log-probabilité. */
function compare(got, want) {
    const row = new Map(Array.from(want.ms, (ms, i) => [ms, i]));
    const argmax = (a, s) => [1, 2, 3, 4, 5, 6].reduce((b, k) => (a[s + k] > a[s + b] ? k : b), 0);
    const groups = { 'tous les pics': () => true, 'hauteur ≥ 0,01': (h) => h >= 0.01, 'hauteur ≥ 0,5': (h) => h >= 0.5 };
    console.log(`rayon ${got.radius}, référence ${want.radius}`);
    for (const [name, keep] of Object.entries(groups)) {
        let n = 0;
        let moved = 0;
        let changed = 0;
        let over = 0;
        let worst = 0;
        let place = 0;
        let height = 0;
        Array.from(got.ms).forEach((ms, i) => {
            const j = row.get(ms);
            if (j === undefined) return;
            for (let k = 0; k < 8; k++) {
                const [p, q, l, m] = [(i * 8 + k) * 3, (j * 8 + k) * 3, (i * 8 + k) * 7, (j * 8 + k) * 7];
                if (!keep(want.P[q + 2])) continue;
                n++;
                const d = Math.max(Math.abs(got.P[p] - want.P[q]), Math.abs(got.P[p + 1] - want.P[q + 1]));
                if (d > 1) {
                    moved++;
                    continue;
                }
                place = Math.max(place, d);
                height = Math.max(height, Math.abs(got.P[p + 2] - want.P[q + 2]));
                let delta = 0;
                for (let c = 0; c < 7; c++) delta = Math.max(delta, Math.abs(got.lp[l + c] - want.lp[m + c]));
                worst = Math.max(worst, delta);
                if (delta > 1e-3) over++;
                if (argmax(got.lp, l) !== argmax(want.lp, m)) changed++;
            }
        });
        console.log(
            `${name} : ${n} ; ailleurs (> 1 px) ${moved} ; argmax différents ${changed} ; |Δ log-prob| > 1e-3 : ${over}, max ${worst.toExponential(2)} ; écart de position max ${place.toExponential(2)} px, de hauteur ${height.toExponential(2)}`
        );
    }
}

if (isMainThread) await main();
