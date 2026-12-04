#!/usr/bin/env python3
"""Rejoue des requetes du banc : rejoue.py --params P --case structure+gain --i 25,14 [--fois 3].
Affiche ms, nombre et empreinte des ids (memes que banc.py)."""
import argparse, hashlib, json, sys, time, os
src = open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "banc.py")).read().rsplit("\nmain()", 1)[0]
g = {"__name__": "banc"}
exec(src, g)
ap = argparse.ArgumentParser()
ap.add_argument("--url", default="http://127.0.0.1:18080")
ap.add_argument("--params", required=True)
ap.add_argument("--case", required=True)
ap.add_argument("--i", required=True)
ap.add_argument("--fois", type=int, default=1)
ap.add_argument("--n", type=int, default=102)
ap.add_argument("--montre", action="store_true")
a = ap.parse_args()
P = json.load(open(a.params))
reqs = g["build2"](tuple(a.case.split("+")), a.n, P)
for i in map(int, a.i.split(",")):
    f, cl = reqs[i]
    if a.montre:
        print(json.dumps(f))
    for _ in range(a.fois):
        t = time.time()
        st, d = g["post"](a.url, "1", {"filters": f, "limit": 25, "offset": 0}, 600)
        ids = g["ids_of"](d)
        print(i, cl, round((time.time() - t) * 1000), len(ids), hashlib.sha1(json.dumps(ids).encode()).hexdigest()[:12], flush=True)
