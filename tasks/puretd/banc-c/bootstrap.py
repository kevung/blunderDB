# Pertes par décision contre un juge (lignes « PI fichier kind money id perte » de
# `PERITEM=1 banc score`), moyennes et différences appariées avec IC bootstrap 95 %.
# usage: python3 -I bootstrap.py pi.txt BASE_FICHIER
import random, sys, collections
L = collections.defaultdict(dict)
for line in open(sys.argv[1]):
    if not line.startswith("PI "): continue
    _, f, kind, money, i, loss = line.split()
    L[(f, kind)][int(i)] = float(loss) * 1000
base = sys.argv[2]
rng = random.Random(20261231)
def boot(v, n=4000):
    m = [sum(v[rng.randrange(len(v))] for _ in v) / len(v) for _ in range(n)]
    m.sort(); return m[int(.025 * n)], m[int(.975 * n)]
for kind in ("checker", "cube"):
    files = sorted({f for f, k in L if k == kind})
    common = set.intersection(*(set(L[(f, kind)]) for f in files))
    ids = sorted(common)
    print(f"\n== {kind} : {len(ids)} décisions communes ; perte en millièmes, IC 95 % ; différence appariée avec {base}")
    for f in files:
        v = [L[(f, kind)][i] for i in ids]
        lo, hi = boot(v)
        d = [L[(f, kind)][i] - L[(base, kind)][i] for i in ids]
        dlo, dhi = boot(d)
        big = sum(x >= 50 for x in v)
        sig = "significatif" if dlo > 0 or dhi < 0 else "non significatif"
        print(f"{f:28s} {sum(v)/len(v):6.2f} [{lo:5.2f}, {hi:5.2f}]  ≥50 : {big:3d}  Δ {sum(d)/len(d):+6.2f} [{dlo:+5.2f}, {dhi:+5.2f}] {sig}")
