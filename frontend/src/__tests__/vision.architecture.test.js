import { describe, expect, it } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const ROOT = join(__dirname, '..', 'vision');

/** @param {string} dir @returns {string[]} */
function files(dir) {
    return readdirSync(dir).flatMap((name) => {
        const p = join(dir, name);
        return statSync(p).isDirectory() ? files(p) : [p];
    });
}

describe('vision architecture (ADR-0108)', () => {
    // Vision runs in plain JS in the webview: no inference runtime enters the bundle.
    it('package.json names none of onnxruntime-web, @tensorflow/*, opencv*', () => {
        const pkg = JSON.parse(readFileSync(join(__dirname, '..', '..', 'package.json'), 'utf8'));
        const names = Object.keys({ ...pkg.dependencies, ...pkg.devDependencies, ...pkg.optionalDependencies, ...pkg.peerDependencies });
        expect(names.filter((n) => n === 'onnxruntime-web' || n.startsWith('@tensorflow/') || /^(@[^/]+\/)?opencv/i.test(n))).toEqual([]);
    });

    // Vision reads pixels and knows nothing of Svelte; the panel knows nothing of pixels. The two
    // meet only through the event contract of vision/contract.js.
    it('src/vision has no svelte import nor .svelte file', () => {
        const all = files(ROOT);
        expect(all.length).toBeGreaterThan(0);
        const offenders = all.filter((p) => {
            if (p.endsWith('.svelte')) return true;
            const src = readFileSync(p, 'utf8');
            return /(?:from\s+|import\s*\(\s*|import\s+)['"](?:svelte(?:\/[^'"]*)?|[^'"]*\.svelte)['"]/.test(src);
        });
        expect(offenders.map((p) => relative(ROOT, p))).toEqual([]);
    });
});
