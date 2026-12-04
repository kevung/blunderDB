#!/usr/bin/env python3
"""Parametres du banc (joueurs, longueurs, tournois, plateaux) lus sur la base, tenant 1."""
import json, subprocess, random, sys, urllib.request
URL, OUT = sys.argv[1], sys.argv[2]
T = 1
def q(s):
    o = subprocess.run(["docker", "exec", "bmab-banc", "psql", "-U", "admin", "-d", "bmab_full", "-AtF", "\t", "-c", s], capture_output=True, text=True, check=True).stdout
    return [l.split("\t") for l in o.splitlines() if l]
P = {}
names = f"""WITH p AS (SELECT player1_name n FROM match WHERE tenant_id={T} UNION ALL SELECT player2_name FROM match WHERE tenant_id={T}),
 c AS (SELECT n, count(*) c FROM p WHERE n<>'' AND n !~ '["''\\\\*%_]' GROUP BY 1)"""
P["joueurs_r"] = [r[0] for r in q(names + " SELECT n FROM c WHERE c BETWEEN 2 AND 4 ORDER BY md5(n) LIMIT 60")]
P["joueurs_m"] = [r[0] for r in q(names + " SELECT n FROM c WHERE c BETWEEN 20 AND 60 ORDER BY md5(n) LIMIT 60")]
P["joueurs_f"] = [r[0] for r in q(names + " SELECT n FROM c ORDER BY c DESC LIMIT 60")]
tn = f"""WITH c AS (SELECT t.name n, count(m.id) c FROM tournament t JOIN match m ON m.tournament_id=t.id AND m.tenant_id=t.tenant_id
 WHERE t.tenant_id={T} AND t.name<>'' AND t.name !~ '["''\\\\*%_]' GROUP BY 1)"""
P["tournois_r"] = [r[0] for r in q(tn + " SELECT n FROM c WHERE c<=2 ORDER BY md5(n) LIMIT 60")]
P["tournois_m"] = [r[0] for r in q(tn + " SELECT n FROM c WHERE c BETWEEN 8 AND 30 ORDER BY md5(n) LIMIT 60")]
P["tournois_f"] = [r[0] for r in q(tn + " SELECT n FROM c ORDER BY c DESC LIMIT 60")]
ml = q(f"SELECT match_length, count(*) FROM match WHERE tenant_id={T} AND match_length>0 GROUP BY 1 ORDER BY 2 DESC")
P["longueurs_f"] = [int(r[0]) for r in ml[:3]]
P["longueurs_m"] = [int(r[0]) for r in ml[3:8]]
P["longueurs_r"] = [int(r[0]) for r in ml[8:]] or [int(ml[-1][0])]
y = q(f"SELECT extract(year from min(match_date))::int, extract(year from max(match_date))::int FROM match WHERE tenant_id={T} AND match_date > '2000-01-01'")[0]
P["annees"] = [int(y[0]), int(y[1])]
n = int(q(f"SELECT count(*) FROM position WHERE tenant_id={T}")[0][0])
rnd = random.Random(7)
pl = []
for _ in range(60):
    body = json.dumps({"limit": 1, "offset": rnd.randrange(n)}).encode()
    req = urllib.request.Request(URL + "/v1/positions.list", body, {"Content-Type": "application/json", "X-Tenant-ID": str(T)})
    d = urllib.request.urlopen(req, timeout=120).read().decode()
    for line in d.splitlines():
        line = line.strip()
        if not line:
            continue
        j = json.loads(line)
        items = j if isinstance(j, list) else (j.get("positions") or [j])
        for p in items:
            if isinstance(p, dict) and "board" in p:
                pl.append(p["board"])
P["plateaux"] = pl
json.dump(P, open(OUT, "w"))
print(json.dumps({k: len(v) for k, v in P.items()}))
