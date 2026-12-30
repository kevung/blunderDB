/* Banc de l'étude PureTD (#1151) : décisions de l'amont C sur les items du
 * banc Go (ptd.txt), une ligne JSON par item. Outil d'étude, hors production.
 * usage: ptd_banc NET.bin PLIES ROOT_THRESH THREADS NAME < ptd.txt > out.jsonl */
#define _GNU_SOURCE
#include <math.h>
#include <pthread.h>
#include <stdatomic.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include "puretd.h"

typedef struct { int id, d1, d2, owner, value, jacoby, p[26]; } item;
static item *items; static int nitems;
static char **outs;
static const char *net, *name; static int plies; static float thresh;
static atomic_int next_i;

static double now(void) { struct timespec t; clock_gettime(CLOCK_MONOTONIC, &t); return t.tv_sec + 1e-9 * t.tv_nsec; }

static void board_of(const item *it, BoardState *s) {
    memset(s, 0, sizeof *s);
    int on[2] = {0, 0};
    for (int i = 1; i <= 24; i++) { s->points[i - 1] = it->p[i]; on[it->p[i] > 0 ? 0 : 1] += abs(it->p[i]); }
    s->bar[WHITE] = it->p[25]; s->bar[BLACK] = -it->p[0];
    s->off[WHITE] = 15 - on[0] - s->bar[WHITE]; s->off[BLACK] = 15 - on[1] - s->bar[BLACK];
    s->turn = WHITE;
}

static void hop(char *b, size_t n, int v, int src) {
    if (v == BAR_SENTINEL) snprintf(b, n, "bar");
    else if (v == OFF_SENTINEL) snprintf(b, n, "off");
    else snprintf(b, n, "%d", v + 1);
    (void)src;
}

static void *work(void *arg) {
    (void)arg;
    char err[256];
    bgc_engine *e = bgc_open_ex(net, err, sizeof err);
    if (!e) { fprintf(stderr, "%s\n", err); exit(1); }
    if (thresh > 0) { bgc_search o = {thresh}; bgc_set_search(e, &o); }
    int cubeful = bgc_kind(e) == BGC_KIND_CUBEFUL;
    for (;;) {
        int i = atomic_fetch_add(&next_i, 1);
        if (i >= nitems) break;
        const item *it = &items[i];
        BoardState s; board_of(it, &s);
        bgc_cube cube = {it->owner, 1, it->jacoby};
        char *o = malloc(512); o[0] = 0;
        double t0 = now();
        if (it->d1 > 0) {
            Play pl; BoardState rs; float v = NAN;
            int k = bgc_best_move(e, &s, it->d1, it->d2, cubeful ? &cube : NULL, plies, &rs, &pl, &v);
            double dt = now() - t0;
            char mv[128] = "", a[8], b[8];
            for (int h = 0; k >= 0 && h < pl.num_moves; h++) {
                hop(a, sizeof a, pl.moves[h].src, 1); hop(b, sizeof b, pl.moves[h].dst, 0);
                size_t l = strlen(mv); snprintf(mv + l, sizeof mv - l, "%s%s/%s", h ? " " : "", a, b);
            }
            char all[3000] = "";
            if (getenv("PTD_ALLSCORES") && k >= 0) {
                /* every candidate's score at the same plies: numeric comparisons only, never timed */
                float sc[MAX_PLAYS]; static __thread BoardState st[MAX_PLAYS];
                int n = bgc_score_moves(e, &s, it->d1, it->d2, cubeful ? &cube : NULL, plies, sc, st);
                size_t l = snprintf(all, sizeof all, ",\"eqs\":[");
                for (int j = 0; j < n && l < sizeof all - 24; j++)
                    l += snprintf(all + l, sizeof all - l, "%s%.9g", j ? "," : "", isnan(sc[j]) ? -99.0 : sc[j]);
                snprintf(all + l, sizeof all - l, "]");
            }
            o = realloc(o, 4096);
            snprintf(o, 4096, "{\"id\":%d,\"engine\":\"%s\",\"move\":\"%s\",\"nd\":%.9g,\"sec\":%.9f%s%s}",
                     it->id, name, mv, isnan(v) ? 0.0 : v, dt, k < 0 ? ",\"err\":\"pass\"" : "", all);
        } else if (cubeful) {
            bgc_cube_eval ce;
            int r = bgc_offer_double(e, &s, &cube, plies, &ce);
            double dt = now() - t0;
            if (r < 0 || isnan(ce.v_no_double))
                snprintf(o, 512, "{\"id\":%d,\"engine\":\"%s\",\"sec\":%.9f,\"err\":\"no cube access\"}", it->id, name, dt);
            else
                snprintf(o, 512, "{\"id\":%d,\"engine\":\"%s\",\"nd\":%.9g,\"dt\":%.9g,\"dp\":1,\"sec\":%.9f}",
                         it->id, name, ce.v_no_double, ce.v_double_take, dt);
        } else {
            float pr[5], eq;
            bgc_value_prob5(e, &s, pr, &eq);
            double dt = now() - t0;
            snprintf(o, 512, "{\"id\":%d,\"engine\":\"%s\",\"cl\":%.9g,\"sec\":%.9f,\"err\":\"cubeless\"}", it->id, name, eq, dt);
        }
        outs[i] = o;
    }
    bgc_close(e);
    return NULL;
}

int main(int argc, char **argv) {
    if (argc < 6) { fprintf(stderr, "usage\n"); return 2; }
    net = argv[1]; plies = atoi(argv[2]); thresh = atof(argv[3]); int nt = atoi(argv[4]); name = argv[5];
    int cap = 1024; items = malloc(cap * sizeof *items);
    item it;
    while (scanf("%d %d %d %d %d %d", &it.id, &it.d1, &it.d2, &it.owner, &it.value, &it.jacoby) == 6) {
        for (int k = 0; k < 26; k++) if (scanf("%d", &it.p[k]) != 1) return 3;
        if (nitems == cap) items = realloc(items, (cap *= 2) * sizeof *items);
        items[nitems++] = it;
    }
    outs = calloc(nitems, sizeof *outs);
    pthread_t th[64];
    double t0 = now();
    for (int t = 0; t < nt; t++) pthread_create(&th[t], NULL, work, NULL);
    for (int t = 0; t < nt; t++) pthread_join(th[t], NULL);
    double wall = now() - t0;
    for (int i = 0; i < nitems; i++) puts(outs[i]);
    fprintf(stderr, "%s plies=%d thresh=%g threads=%d: %d items in %.3fs\n", name, plies, thresh, nt, nitems, wall);
    return 0;
}
