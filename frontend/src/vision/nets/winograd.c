// Convolution 3x3 de pas 1 par Winograd F(4x4, 3x3), en WebAssembly SIMD, sommes en float32.
// Même découpage que winogradConv de layers.js : tuiles par lots de TB, 36 produits matriciels par lot,
// une dilatation d vaut d x d grilles entrelacées. Source de winograd.wasm.js : `make vision-wasm`.
#include <wasm_simd128.h>

#define EXPORT __attribute__((visibility("default")))
#define TB 24
#define ACC(s, x, w) s = wasm_f32x4_add(s, wasm_f32x4_mul(x, w))

typedef float f4 __attribute__((vector_size(16)));

// out[r][o] = sum_i a[r][i] * w[o][i], les poids par panneaux de huit sorties (o % 8 contigus).
static void multiply(const float *a, int rows, int n, const float *w, int outs, float *out) {
    for (int o = 0; o < outs; o += 8) {
        const float *W = w + (long)o * n;
        int r = 0;
        for (; r + 3 < rows; r += 4) {
            const float *p = a + (long)r * n, *q = W;
            v128_t z = wasm_f32x4_splat(0), s0 = z, s1 = z, s2 = z, s3 = z, s4 = z, s5 = z, s6 = z, s7 = z;
            for (int i = 0; i < n; i++, q += 8) {
                v128_t u = wasm_v128_load(q), v = wasm_v128_load(q + 4), x;
                x = wasm_v128_load32_splat(p + i); ACC(s0, x, u); ACC(s1, x, v);
                x = wasm_v128_load32_splat(p + n + i); ACC(s2, x, u); ACC(s3, x, v);
                x = wasm_v128_load32_splat(p + 2 * n + i); ACC(s4, x, u); ACC(s5, x, v);
                x = wasm_v128_load32_splat(p + 3 * n + i); ACC(s6, x, u); ACC(s7, x, v);
            }
            float *d = out + (long)r * outs + o;
            wasm_v128_store(d, s0); wasm_v128_store(d + 4, s1); d += outs;
            wasm_v128_store(d, s2); wasm_v128_store(d + 4, s3); d += outs;
            wasm_v128_store(d, s4); wasm_v128_store(d + 4, s5); d += outs;
            wasm_v128_store(d, s6); wasm_v128_store(d + 4, s7);
        }
        for (; r < rows; r++) {
            const float *p = a + (long)r * n, *q = W;
            v128_t s0 = wasm_f32x4_splat(0), s1 = s0;
            for (int i = 0; i < n; i++, q += 8) {
                v128_t x = wasm_v128_load32_splat(p + i);
                ACC(s0, x, wasm_v128_load(q)); ACC(s1, x, wasm_v128_load(q + 4));
            }
            float *d = out + (long)r * outs + o;
            wasm_v128_store(d, s0); wasm_v128_store(d + 4, s1);
        }
    }
}

// Transformées d'une ligne de six valeurs, pour quatre tuiles à la fois (une par voie).
static inline void forward(f4 *t, int s) {
    f4 a = t[0], b = t[s], c = t[2 * s], d = t[3 * s], e = t[4 * s], f = t[5 * s];
    f4 m = e - 4 * c, n = d - 4 * b, u = e - c, v = 2 * (d - b);
    t[0] = 4 * a - 5 * c + e; t[s] = m + n; t[2 * s] = m - n; t[3 * s] = u + v; t[4 * s] = u - v; t[5 * s] = 4 * b - 5 * d + f;
}

static inline void inverse(f4 *t, int s) {
    f4 a = t[0], b = t[s], c = t[2 * s], d = t[3 * s], e = t[4 * s];
    f4 m = b + c, n = b - c, u = d + e, v = d - e, last = n + 8 * v + t[5 * s];
    t[0] = a + m + u; t[s] = n + 2 * v; t[2 * s] = m + 4 * u; t[3 * s] = last;
}

struct conv {
    const float *data;
    int H, W, in, outs, wide, dil;
    const float *w, *bias;
    float *tiles, *sums, *out;
};

// Un lot de n tuiles, coins haut gauche (ys, xs) ; n est complété au multiple de quatre par la première.
static void flush(const struct conv *c, int *ys, int *xs, int n) {
    long plane = (long)c->H * c->W;
    int dil = c->dil;
    f4 t[36];
    float *T = (float *)t;
    for (int k = n; k < ((n + 3) & ~3); k++) { ys[k] = ys[0]; xs[k] = xs[0]; }
    for (int g = 0; g < n; g += 4)
        for (int i = 0; i < c->in; i++) {
            const float *base = c->data + i * plane;
            for (int l = 0; l < 4; l++) {
                int y0 = ys[g + l] - dil, x0 = xs[g + l] - dil;
                if (y0 >= 0 && x0 >= 0 && y0 + 5 * dil < c->H && x0 + 5 * dil < c->W) {
                    for (int v = 0; v < 6; v++) {
                        const float *L = base + (long)(y0 + v * dil) * c->W + x0;
                        for (int u = 0; u < 6; u++) T[(v * 6 + u) * 4 + l] = L[u * dil];
                    }
                } else
                    for (int v = 0; v < 6; v++) {
                        int y = y0 + v * dil;
                        for (int u = 0; u < 6; u++) {
                            int x = x0 + u * dil;
                            T[(v * 6 + u) * 4 + l] = y >= 0 && y < c->H && x >= 0 && x < c->W ? base[(long)y * c->W + x] : 0;
                        }
                    }
            }
            for (int u = 0; u < 6; u++) forward(t + u, 6);
            for (int v = 0; v < 36; v += 6) forward(t + v, 1);
            for (int f = 0; f < 36; f++)
                for (int l = 0; l < 4; l++) c->tiles[((long)f * TB + g + l) * c->in + i] = T[f * 4 + l];
        }
    for (int f = 0; f < 36; f++)
        multiply(c->tiles + (long)f * TB * c->in, n, c->in, c->w + (long)f * c->wide * c->in, c->wide, c->sums + (long)f * TB * c->wide);
    for (int g = 0; g < n; g += 4)
        for (int o = 0; o < c->outs; o++) {
            f4 b = {c->bias[o], c->bias[o], c->bias[o], c->bias[o]};
            for (int f = 0; f < 36; f++)
                for (int l = 0; l < 4; l++) T[f * 4 + l] = c->sums[((long)f * TB + g + l) * c->wide + o];
            for (int u = 0; u < 6; u++) inverse(t + u, 6);
            for (int v = 0; v < 4; v++) {
                inverse(t + v * 6, 1);
                for (int u = 0; u < 4; u++) t[v * 6 + u] = wasm_f32x4_pmax(t[v * 6 + u] + b, wasm_f32x4_splat(0));
            }
            for (int l = 0; l < 4 && g + l < n; l++)
                for (int v = 0; v < 4; v++) {
                    int y = ys[g + l] + v * dil;
                    if (y >= c->H) break;
                    float *L = c->out + ((long)o * c->H + y) * c->W + xs[g + l];
                    for (int u = 0; u < 4 && xs[g + l] + u * dil < c->W; u++) L[u * dil] = T[(v * 6 + u) * 4 + l];
                }
        }
}

// data (in, H, W) -> out (outs, H, W), ReLU compris. w : les 36 spectres des poids, chacun de wide x in valeurs
// par panneaux de huit sorties (wide = outs arrondi au multiple de huit) ; tiles et sums : 36*TB*in et 36*TB*wide.
EXPORT void winograd(const float *data, int H, int W, int in, int outs, int dil, const float *w, const float *bias,
                     float *tiles, float *sums, float *out) {
    struct conv c = {data, H, W, in, outs, (outs + 7) & ~7, dil, w, bias, tiles, sums, out};
    int ys[TB + 3], xs[TB + 3], n = 0, step = 4 * dil;
    for (int dy = 0; dy < dil; dy++)
        for (int dx = 0; dx < dil; dx++)
            for (int y = dy; y < H; y += step)
                for (int x = dx; x < W; x += step) {
                    ys[n] = y; xs[n] = x;
                    if (++n == TB) { flush(&c, ys, xs, n); n = 0; }
                }
    if (n > 0) flush(&c, ys, xs, n);
}
