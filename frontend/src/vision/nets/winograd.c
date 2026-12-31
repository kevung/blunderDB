// Convolution 3x3 de pas 1 par Winograd F(4x4, 3x3), en WebAssembly SIMD, en float64 comme winogradConv de
// layers.js et dans le même ordre d'opérations : les sorties sont celles du JS au bit près, donc les décisions aussi.
// Même découpage que winogradConv de layers.js : tuiles par lots de TB, 36 produits matriciels par lot,
// une dilatation d vaut d x d grilles entrelacées. Source de winograd.wasm.js : `make vision-wasm`.
#include <wasm_simd128.h>

#define EXPORT __attribute__((visibility("default")))
#define TB 24
#define ACC(s, x, w) s = wasm_f64x2_add(s, wasm_f64x2_mul(x, w))

typedef double d4 __attribute__((vector_size(32)));

// out[r][o] = sum_i a[r][i] * w[o][i], les poids par panneaux de huit sorties (o % 8 contigus). Une voie
// par sortie, sommée dans l'ordre des entrées : les mêmes opérations que multiply de layers.js.
static void multiply(const double *a, int rows, int n, const double *w, int outs, double *out) {
    for (int o = 0; o < outs; o += 8) {
        const double *W = w + (long)o * n;
        int r = 0;
        for (; r + 1 < rows; r += 2) {
            const double *p = a + (long)r * n, *q = W;
            v128_t z = wasm_f64x2_splat(0), s0 = z, s1 = z, s2 = z, s3 = z, t0 = z, t1 = z, t2 = z, t3 = z;
            for (int i = 0; i < n; i++, q += 8) {
                v128_t w0 = wasm_v128_load(q), w1 = wasm_v128_load(q + 2), w2 = wasm_v128_load(q + 4), w3 = wasm_v128_load(q + 6);
                v128_t x = wasm_v128_load64_splat(p + i), y = wasm_v128_load64_splat(p + n + i);
                ACC(s0, x, w0); ACC(s1, x, w1); ACC(s2, x, w2); ACC(s3, x, w3);
                ACC(t0, y, w0); ACC(t1, y, w1); ACC(t2, y, w2); ACC(t3, y, w3);
            }
            double *d = out + (long)r * outs + o;
            wasm_v128_store(d, s0); wasm_v128_store(d + 2, s1); wasm_v128_store(d + 4, s2); wasm_v128_store(d + 6, s3);
            d += outs;
            wasm_v128_store(d, t0); wasm_v128_store(d + 2, t1); wasm_v128_store(d + 4, t2); wasm_v128_store(d + 6, t3);
        }
        for (; r < rows; r++) {
            const double *p = a + (long)r * n, *q = W;
            v128_t z = wasm_f64x2_splat(0), s0 = z, s1 = z, s2 = z, s3 = z;
            for (int i = 0; i < n; i++, q += 8) {
                v128_t x = wasm_v128_load64_splat(p + i);
                ACC(s0, x, wasm_v128_load(q)); ACC(s1, x, wasm_v128_load(q + 2));
                ACC(s2, x, wasm_v128_load(q + 4)); ACC(s3, x, wasm_v128_load(q + 6));
            }
            double *d = out + (long)r * outs + o;
            wasm_v128_store(d, s0); wasm_v128_store(d + 2, s1); wasm_v128_store(d + 4, s2); wasm_v128_store(d + 6, s3);
        }
    }
}

// Transformées d'une ligne de six valeurs, pour quatre tuiles à la fois (une par voie).
// Comme le JS : z < 0 ? 0 : z, voie par voie.
static inline d4 pmax(d4 z) {
    d4 r;
    for (int l = 0; l < 4; l++) r[l] = z[l] < 0 ? 0 : z[l];
    return r;
}

static inline void forward(d4 *t, int s) {
    d4 a = t[0], b = t[s], c = t[2 * s], d = t[3 * s], e = t[4 * s], f = t[5 * s];
    d4 m = e - 4 * c, n = d - 4 * b, u = e - c, v = 2 * (d - b);
    t[0] = 4 * a - 5 * c + e; t[s] = m + n; t[2 * s] = m - n; t[3 * s] = u + v; t[4 * s] = u - v; t[5 * s] = 4 * b - 5 * d + f;
}

static inline void inverse(d4 *t, int s) {
    d4 a = t[0], b = t[s], c = t[2 * s], d = t[3 * s], e = t[4 * s];
    d4 m = b + c, n = b - c, u = d + e, v = d - e, last = n + 8 * v + t[5 * s];
    t[0] = a + m + u; t[s] = n + 2 * v; t[2 * s] = m + 4 * u; t[3 * s] = last;
}

struct conv {
    const float *data;
    int H, W, in, outs, wide, dil;
    const double *w;
    const float *bias;
    double *tiles, *sums;
    float *out;
};

// Un lot de n tuiles, coins haut gauche (ys, xs) ; n est complété au multiple de quatre par la première.
static void flush(const struct conv *c, int *ys, int *xs, int n) {
    long plane = (long)c->H * c->W;
    int dil = c->dil;
    d4 t[36];
    double *T = (double *)t;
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
            double bo = c->bias[o];
            d4 b = {bo, bo, bo, bo};
            for (int f = 0; f < 36; f++)
                for (int l = 0; l < 4; l++) T[f * 4 + l] = c->sums[((long)f * TB + g + l) * c->wide + o];
            for (int u = 0; u < 6; u++) inverse(t + u, 6);
            for (int v = 0; v < 4; v++) {
                inverse(t + v * 6, 1);
                for (int u = 0; u < 4; u++) t[v * 6 + u] = pmax(t[v * 6 + u] + b);
            }
            for (int l = 0; l < 4 && g + l < n; l++)
                for (int v = 0; v < 4; v++) {
                    int y = ys[g + l] + v * dil;
                    if (y >= c->H) break;
                    float *L = c->out + ((long)o * c->H + y) * c->W + xs[g + l];
                    for (int u = 0; u < 4 && xs[g + l] + u * dil < c->W; u++) L[u * dil] = (float)T[(v * 6 + u) * 4 + l];
                }
        }
}

// data (in, H, W) -> out (outs, H, W), ReLU compris. w : les 36 spectres des poids, chacun de wide x in valeurs
// par panneaux de huit sorties (wide = outs arrondi au multiple de huit) ; tiles et sums : 36*TB*in et 36*TB*wide.
EXPORT void winograd(const float *data, int H, int W, int in, int outs, int dil, const double *w, const float *bias,
                     double *tiles, double *sums, float *out) {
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
