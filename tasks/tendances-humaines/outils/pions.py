"""Question 4: checker-play error of the player to move, by PR band and plan of play.

    python3 pions.py OUT_DIR > resultats_pions.txt

chk_class.csv aggregates, per match x seat x phase x game_type, the unforced
scored checker decisions (count, summed error in mp, count >= 50 mp). The
seat's PR is measured on the player's other matches, as for the cube study.
Standard errors are cluster (seat) ratio-estimator errors.
"""

import csv
import sys
from collections import defaultdict

import numpy as np
from scipy.stats import norm

out = sys.argv[1]


def nm(s):
    return " ".join((s or "").lower().split())


names = {}
with open(f"{out}/matches.csv", newline="") as f:
    for r in csv.DictReader(f):
        m = int(r["match_id"])
        names[(m, 1)] = nm(r["p1"])
        names[(m, -1)] = nm(r["p2"])
seat, tot = {}, defaultdict(lambda: [0, 0])
with open(f"{out}/pr_seat.csv") as f:
    for r in csv.DictReader(f):
        k = (int(r["match_id"]), int(r["player"]))
        n = int(r["n_chk"]) + int(r["n_cube"])
        e = int(r["e_chk"]) + int(r["e_cube"])
        seat[k] = (n, e)
        tot[names[k]][0] += n
        tot[names[k]][1] += e


def pr_other(k):
    N, E = tot[names[k]]
    n, e = seat.get(k, (0, 0))
    return 0.5 * (E - e) / (N - n) if N - n >= 1000 else np.nan


PRB = [4.0, 5.5, 7.5, 10.0]
PR_LAB = ["PR<4", "4-5.5", "5.5-7.5", "7.5-10", ">=10"]
CLS = {2: "race", 3: "bearin", 7: "blitz", 8: "prime", 9: "holding", 10: "holding",
       4: "back/ace/crunch", 5: "back/ace/crunch", 6: "back/ace/crunch", 11: "contact"}

# cell -> per-seat (n, e, n50) so the cluster variance can be formed.
cells = defaultdict(lambda: defaultdict(lambda: np.zeros(3)))
with open(f"{out}/chk_class.csv") as f:
    for r in csv.DictReader(f):
        k = (int(r["match_id"]), int(r["player"]))
        pr = pr_other(k)
        if not np.isfinite(pr):
            continue
        b = int(np.digitize(pr, PRB))
        c = CLS.get(int(r["gtype"]), None)
        if c is None:
            continue
        v = np.array([int(r["n"]), int(r["e"] or 0), int(r["n50"] or 0)], float)
        cells[(b, c)][k] += v
        cells[(b, "*")][k] += v


def ratio(seats, j):
    a = np.array(list(seats.values()))
    n, x = a[:, 0], a[:, j]
    rr = x.sum() / n.sum()
    se = np.sqrt(((x - rr * n) ** 2).sum()) / n.sum()
    return rr, se, n.sum()


classes = sorted({c for (_, c) in cells if c != "*"})
print("## Q4 erreur moyenne aux pions (mp/décision) et taux >= 50 mp, par tranche PR x plan de jeu")
print("tranche | classe | décisions | mp/décision [IC 95 %] | % >= 50 mp | rapport à la tranche")
rows = []
for b in range(5):
    rb, sb, _ = ratio(cells[(b, "*")], 1)
    for c in classes:
        if (b, c) not in cells:
            continue
        r_, s_, n_ = ratio(cells[(b, c)], 1)
        r50, _, _ = ratio(cells[(b, c)], 2)
        z = (r_ - rb) / np.sqrt(s_ ** 2 + sb ** 2)
        rows.append((b, c, n_, r_, s_, r50, r_ / rb, 2 * norm.sf(abs(z))))
        print(f"{PR_LAB[b]} | {c} | {int(n_)} | {r_:.1f} [{r_-1.96*s_:.1f}-{r_+1.96*s_:.1f}] | {100*r50:.1f} | {r_/rb:.2f}")
    print(f"{PR_LAB[b]} | (toutes) | {int(ratio(cells[(b, '*')], 1)[2])} | {rb:.1f} [{rb-1.96*sb:.1f}-{rb+1.96*sb:.1f}] | | 1.00")

pv = np.array([x[7] for x in rows])
o = np.argsort(pv)
thr = 0.05 * np.arange(1, len(pv) + 1) / len(pv)
ok = pv[o] <= thr
kmax = (np.max(np.where(ok)[0]) + 1) if ok.any() else 0
print(f"\ncases tranche x classe : {len(pv)} ; écart à la moyenne de la tranche significatif (BH 5 %) : {kmax}")

# Where does a weaker player lose most against a stronger one? Ratio of the
# error per decision of the >=10 band to the <4 band, per class.
print("\n## écart de niveau par classe : mp/décision des PR>=10 moins celle des PR<4")
for c in classes:
    if (0, c) in cells and (4, c) in cells:
        a, sa, _ = ratio(cells[(4, c)], 1)
        b_, sb_, _ = ratio(cells[(0, c)], 1)
        dlt = a - b_
        se = np.sqrt(sa ** 2 + sb_ ** 2)
        print(f"{c} | PR>=10 {a:.1f} | PR<4 {b_:.1f} | écart {dlt:.1f} [{dlt-1.96*se:.1f}-{dlt+1.96*se:.1f}] | rapport {a/b_:.2f}")
