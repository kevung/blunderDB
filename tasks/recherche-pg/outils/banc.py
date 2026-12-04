#!/usr/bin/env python3
"""Banc de recherche blunderDB serve : genere les requetes du banc BMAB de gammonGo (bmab-filtres.py, meme graine
par cas) et mesure search.find (limit 25, offset 0) en direct sur le demon. Sortie JSON par cas : n, p50, p95, p99, erreurs."""
import json, random, sys, time, urllib.request, hashlib, argparse
def empty_pos():
    return {"board": {"points": [{"checkers": 0, "color": 0} for _ in range(26)], "bearoff": [0, 0]}, "cube": {"owner": -1, "value": 0}}


def gen(name, i, rnd, P):
    """Rend (fragment de filtres, fragment de position, classe)."""
    k = "rmf"[i % 3]
    pick = lambda key: P[key + "_" + k][(i // 3) % len(P[key + "_" + k])]
    if name == "joueur":
        return {"playerFilter": 'pl"%s"' % pick("joueurs")}, {}, k
    if name == "adversaire":
        return {"opponentFilter": 'op"%s"' % pick("joueurs")}, {}, k
    if name == "tournoi":
        return {"tournamentNameFilter": 'tn"%s"' % pick("tournois")}, {}, k
    if name == "periode":
        lo, hi = 2012, P["annees"][1]
        if k == "r":
            y, m = rnd.randint(lo, hi), rnd.randint(1, 12)
            return {"matchDateFilter": "md:%d-%02d..%d-%02d" % (y, m, y, m)}, {}, k
        if k == "m":
            y, m = rnd.randint(lo, hi - 1), rnd.randint(1, 12)
            return {"matchDateFilter": "md:%d-%02d..%d-%02d" % (y, m, y + 1, m)}, {}, k
        y = rnd.randint(lo, hi - 5)
        return {"matchDateFilter": "md:%d-%02d..%d-%02d" % (y, rnd.randint(1, 12), min(hi, y + rnd.randint(5, 12)), rnd.randint(1, 12))}, {}, k
    if name == "longueur":
        return {"matchLengthFilter": "ml:%d" % pick("longueurs")}, {}, k
    if name in ("score", "score_adverse"):
        key, p = ("awayFilter", "aw") if name == "score" else ("opponentAwayFilter", "AW")
        v = {"r": "%s:%d" % (p, rnd.randint(12, 21)), "m": "%s:%d" % (p, rnd.randint(2, 7)), "f": rnd.choice(["%s>%d" % (p, rnd.randint(1, 3)), "%s<%d" % (p, rnd.randint(6, 12))])}[k]
        return {key: v}, {}, k
    if name == "structure":
        b = rnd.choice(P["plateaux"])
        pts = [j for j, p in enumerate(b["points"]) if p["checkers"] >= 2 and p["color"] == 0 and 1 <= j <= 24]
        rnd.shuffle(pts)
        pts = pts[:{"r": 4, "m": 3, "f": 2}[k]] or [6]
        pos = empty_pos()
        for j in pts:
            pos["board"]["points"][j] = {"checkers": 2, "color": 0}
        return {}, {"board": pos["board"]}, k
    if name == "exact":
        return {}, {"board": P["plateaux"][i % len(P["plateaux"])]}, "-"
    if name == "pips":
        v = {"r": "p>%d" % rnd.randint(80, 140), "m": (lambda a: "p%d,%d" % (a, a + rnd.randint(2, 6)))(rnd.randint(-40, 40)), "f": rnd.choice(["p>%d" % rnd.randint(-30, 5), "p<%d" % rnd.randint(0, 30)])}[k]
        return {"pipCountFilter": v}, {}, k
    if name == "cube":
        o, v = rnd.choice({"r": [(0, 3), (1, 3), (0, 4), (1, 4), (-1, 2)], "m": [(0, 2), (1, 2), (-1, 1)], "f": [(-1, 0), (0, 1), (1, 1)]}[k])
        return {"includeCube": True}, {"cube": {"owner": o, "value": v}}, k
    if name == "decision":
        if k == "r":
            return {"decisionTypeFilter": True, "cubeResponseFilter": "takepass"}, {"decision_type": 1}, k
        if k == "m":
            return {"decisionTypeFilter": True, "cubeResponseFilter": rnd.choice(["", "double"])}, {"decision_type": 1}, k
        return {"decisionTypeFilter": True}, {"decision_type": 0}, k
    if name == "erreur":
        v = {"r": rnd.randint(300, 800), "m": rnd.randint(80, 200), "f": rnd.randint(5, 40)}[k]
        return {"moveErrorFilter": "E>%d" % v}, {}, k
    if name == "phase":
        return {"gamePhaseFilter": {"r": rnd.choice(["bearoff", "race"]), "m": "opening", "f": "middlegame"}[k]}, {}, k
    if name == "type_partie":
        return {"gameTypeFilter": rnd.choice(["race", "backgame", "blitz", "primevprime", "holding", "contact"])}, {}, "m"
    if name == "des":
        a, b = rnd.randint(1, 6), rnd.randint(1, 6)
        return {"diceRollFilter": True, "diceRollMode": "both"}, {"dice": [a, b]}, "r" if a == b else "m"
    if name == "gain":
        v = {"r": "w>%d" % rnd.randint(95, 99), "m": (lambda a: "w%d,%d" % (a, a + rnd.randint(2, 5)))(rnd.randint(30, 80)), "f": "w>%d" % rnd.randint(20, 50)}[k]
        return {"winRateFilter": v}, {}, k
    if name == "gammon":
        return {"gammonRateFilter": {"r": "g>%d" % rnd.randint(60, 90), "m": "g>%d" % rnd.randint(25, 40), "f": "g>%d" % rnd.randint(2, 10)}[k]}, {}, k
    if name == "crawford":
        return {"crawfordFilter": ["game", "post", "game"][i % 3]}, {}, "m"
    if name == "sans_contact":
        return {"noContactFilter": True}, {}, "m"
    if name == "equite":
        return {"equityFilter": {"r": "e>%.1f" % rnd.uniform(1.5, 2.5), "m": "e>%.2f" % rnd.uniform(0.5, 0.9), "f": "e>%.2f" % rnd.uniform(-0.5, 0.2)}[k]}, {}, k
    if name == "pr_joueur":
        return {"playerPRFilter": {"r": "pr<%.1f" % rnd.uniform(1.5, 3), "m": "pr%.1f,%.1f" % ((lambda a: (a, a + 1))(rnd.uniform(4, 8))), "f": "pr>%.1f" % rnd.uniform(2, 5)}[k]}, {}, k
    if name == "arriere":
        n = {"r": rnd.randint(5, 8), "m": rnd.randint(3, 4), "f": rnd.randint(0, 2)}[k]
        return {"player1BackCheckerFilter": "k%d,%d" % (n, n)}, {}, k
    if name == "sortis":
        n = {"r": rnd.randint(10, 14), "m": rnd.randint(1, 9), "f": 0}[k]
        return {"player1CheckerOffFilter": "o%d,%d" % (n, n)}, {}, k
    if name == "zone":
        n = {"r": rnd.randint(13, 15), "m": rnd.randint(9, 12), "f": rnd.randint(5, 8)}[k]
        return {"player1CheckerInZoneFilter": "z%d,%d" % (n, n)}, {}, k
    if name == "pip_absolu":
        return {"player1AbsolutePipCountFilter": {"r": "P<%d" % rnd.randint(10, 30), "m": (lambda a: "P%d,%d" % (a, a + 5))(rnd.randint(60, 150)), "f": "P>%d" % rnd.randint(60, 110)}[k]}, {}, k
    if name == "blot":
        return {"player1OutfieldBlotFilter": "bo%d" % {"r": 3, "m": 2, "f": 1}[k]}, {}, k
    if name == "marge":
        return {"marginFilter": {"r": "mg<%d" % rnd.randint(2, 8), "m": "mg<%d" % rnd.randint(20, 40), "f": "mg>%d" % rnd.randint(5, 30)}[k]}, {}, k
    if name == "rencontres":
        return {"encounterFilter": {"r": "n>%d" % rnd.randint(20, 200), "m": "n>%d" % rnd.randint(3, 10), "f": "n>1"}[k]}, {}, k
    if name == "coup":
        return {"movePatternFilter": 'm"%s"' % P["coups"][i % len(P["coups"])]}, {}, "m"
    if name == "date_analyse":
        return {"dateFilter": rnd.choice(["T>2026/11/12", "T<2026/11/13", "T>2020/01/01"])}, {}, "f"
    sys.exit("filtre inconnu " + name)


_gen = gen


def build(case, n, P):
    rnd = random.Random(sum(map(ord, "+".join(case))) + 13 * len(case))
    perms = [list(range(n)) for _ in case]
    for p in perms[1:]:
        rnd.shuffle(p)
    out = []
    for i in range(n):
        f, pos, cl = {}, empty_pos(), ""
        use_pos = False
        for name, p in zip(case, perms):
            ff, pp, k = gen(name, p[i], rnd, P)
            f.update(ff)
            if pp:
                pos.update(pp)
                use_pos = True
            cl += k
        if use_pos:
            f["filter"] = pos
        out.append((f, cl))
    return out




def gen2(name, i, rnd, P):
    k = "rmf"[i % 3]
    if name == "blotv":
        return {"player1OutfieldBlotFilter": {"r": "bo>%d" % rnd.randint(4, 5), "m": "bo>%d" % rnd.randint(2, 3), "f": "bo>0"}[k]}, {}, k
    return _gen(name, i, rnd, P)


def build2(case, n, P):
    g = globals()
    old = g["gen"]
    g["gen"] = gen2
    try:
        return build(case, n, P)
    finally:
        g["gen"] = old


def pct(v, q):
    v = sorted(v)
    return round(v[min(len(v) - 1, int(q * len(v)))], 1) if v else None


def post(url, tenant, body, timeout):
    req = urllib.request.Request(url + "/v1/search.find", json.dumps(body).encode(), {"Content-Type": "application/json", "X-Tenant-ID": tenant})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return r.status, r.read()


def ids_of(d):
    out = []
    for line in d.decode().splitlines():
        line = line.strip()
        if not line:
            continue
        try:
            j = json.loads(line)
        except Exception:
            continue
        items = j if isinstance(j, list) else (j.get("positions") or j.get("results") or [j])
        for p in items:
            if isinstance(p, dict) and "id" in p:
                out.append(p["id"])
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--url", default="http://127.0.0.1:18080")
    ap.add_argument("--tenant", default="1")
    ap.add_argument("--params", required=True)
    ap.add_argument("--cases", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--n", type=int, default=102)
    ap.add_argument("--cap", type=float, default=600)
    ap.add_argument("--timeout", type=float, default=20)
    ap.add_argument("--label", default="")
    a = ap.parse_args()
    P = json.load(open(a.params))
    res_all = {}
    for case in a.cases.split(","):
        reqs = build2(tuple(case.split("+")), a.n, P)
        res, t0 = [], time.time()
        for i, (f, cl) in enumerate(reqs):
            if time.time() - t0 > a.cap and len(res) >= 6:
                break
            t = time.time()
            try:
                st, d = post(a.url, a.tenant, {"filters": f, "limit": 25, "offset": 0}, a.timeout)
                err = ""
            except urllib.error.HTTPError as e:
                st, d, err = e.code, b"", e.read().decode(errors="replace")[:300]
            except Exception as e:
                st, d, err = 0, b"", repr(e)[:300]
            ms = (time.time() - t) * 1000
            ids = ids_of(d) if st == 200 else []
            res.append({"i": i, "ms": round(ms, 1), "st": st, "n": len(ids), "cl": cl, "h": hashlib.sha1(json.dumps(ids).encode()).hexdigest()[:12], "err": err, "f": f if st != 200 or ms > 250 else None})
        ms = [r["ms"] for r in res]
        by = {}
        for r in res:
            by.setdefault(r["cl"], []).append(r["ms"])
        out = {"n": len(res), "p50": pct(ms, .5), "p95": pct(ms, .95), "p99": pct(ms, .99), "max": max(ms), "erreurs": sum(1 for r in res if r["st"] != 200),
               "classes": {c: [len(v), pct(v, .5), pct(v, .95)] for c, v in sorted(by.items())}, "charge": open("/proc/loadavg").read().split()[0], "reqs": res}
        res_all[case] = out
        print("%-22s n=%3d p50=%7s p95=%7s max=%7s err=%d" % (case, out["n"], out["p50"], out["p95"], round(out["max"]), out["erreurs"]), flush=True)
        json.dump({"label": a.label, "cases": res_all}, open(a.out, "w"))


main()
