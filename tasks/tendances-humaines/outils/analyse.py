"""Questions 1-3 of the study on the cube decisions of decisions.npz.

    python3 analyse.py OUT_DIR > resultats_videau.txt

Error = the wrong action with a positive cost (err_mp > 0). Every rate is
measured on the deciding player's PR on his OTHER matches; the Crawford game
is dropped, post-Crawford is its own score class.
"""

import sys

import numpy as np
from scipy.stats import norm

out = sys.argv[1]
d = np.load(f"{out}/decisions.npz")
g = {k: d[k] for k in d.files}
rng = np.random.default_rng(20261203)

keep = (g["craw"] != 1) & np.isfinite(g["pr_other"])
g = {k: v[keep] for k, v in g.items()}
N = len(g["match"])

resp = g["resp"].astype(int)
cat = g["cat"].astype(int)
act = g["act"].astype(int)
err = g["err"]
nd, dt, dp = g["nd"], g["dt"], g["dp"]

# Decision groups. Doubler: by true category; response: take-right / pass-right.
CATS = ["ND", "DT", "DP", "TG"]
group = np.where(resp == 0, cat, np.where(np.isin(cat, [0, 1]), 4, 5))
GROUPS = ["dbl@ND (doubler trop tot)", "dbl@DT (double manque)", "dbl@DP (double manque)",
          "dbl@TG (encaisse trop tot)", "rep@prise juste (passe fautive)", "rep@passe juste (prise fautive)"]
wrong_dbl = (act == 1) != np.isin(cat, [1, 2])
wrong_rsp = (act == 1) != np.isin(cat, [0, 1])
y = np.where(resp == 0, wrong_dbl, wrong_rsp) & (err > 0)

# Margin: the cost of the wrong action, in millipoints of normalised equity.
margin = np.where(resp == 0, np.abs(np.minimum(dt, dp) - nd), np.abs(dt - dp)) * 1000
MB = np.array([0, 20, 50, 100, 200, 1e9])
mb = np.digitize(margin, MB[1:-1])
MB_LAB = ["<20", "20-50", "50-100", "100-200", ">=200"]

PRB = np.array([4.0, 5.5, 7.5, 10.0])
prb = np.digitize(g["pr_other"], PRB)
PR_LAB = ["PR<4", "4-5.5", "5.5-7.5", "7.5-10", ">=10"]

# Score class: away pair bucketed, post-Crawford apart.
def abk(a):
    return np.select([a <= 5, a <= 7], [a, 6], 8)

ame, aop = g["away_me"].astype(int), g["away_opp"].astype(int)
pc = g["craw"] == 2
sc = np.where(pc, np.where(aop <= 1, 100, 101), abk(ame) * 10 + abk(aop))
def sc_lab(v):
    if v == 100:
        return "PC trailer"
    if v == 101:
        return "PC autre"
    f = lambda x: {6: "6-7", 8: "8+"}.get(x, str(x))
    return f"{f(v // 10)}a-{f(v % 10)}a"

# Position class from the derived plan of play (gnubg's rules).
gt = g["gtype"].astype(int)
POS = {2: "race", 3: "bearin", 7: "blitz", 8: "prime", 9: "holding", 10: "holding",
       4: "back/ace/crunch", 5: "back/ace/crunch", 6: "back/ace/crunch", 11: "contact"}
pos_lab = np.array([POS.get(x, "autre") for x in gt])
_, pcl = np.unique(pos_lab, return_inverse=True)
POS_NAMES = list(np.unique(pos_lab))


def key(*arrs):
    k = np.zeros(N, dtype=np.int64)
    for a in arrs:
        a = a.astype(np.int64)
        k = k * 1000 + a
    return k


def rates(k, train, alpha=0.0, prior=None):
    """Smoothed rate per key, fitted on train, returned for every row."""
    u, inv = np.unique(k, return_inverse=True)
    n = np.bincount(inv, weights=train.astype(float), minlength=len(u))
    s = np.bincount(inv, weights=(y & train).astype(float), minlength=len(u))
    if prior is None:
        p = (s + 0.5) / (n + 1.0)
        return p[inv]
    pr = np.bincount(inv, weights=prior * train, minlength=len(u)) / np.maximum(n, 1)
    pr = np.where(n > 0, pr, np.nan)
    p = (s + alpha * pr) / (n + alpha)
    out_ = p[inv]
    return np.where(np.isfinite(out_), out_, prior)


def logloss(p, yy):
    p = np.clip(p, 1e-6, 1 - 1e-6)
    return -(yy * np.log(p) + (1 - yy) * np.log(1 - p))


print(f"# décisions retenues : {N} (PR hors match connu, hors partie Crawford)")
print(f"# joueurs distincts tranchés : bornes PR {PRB.tolist()}")
for gi, gn in enumerate(GROUPS):
    m = group == gi
    print(f"{gn:34s} n={m.sum():8d}  erreurs={y[m].mean():.3f}")

# ---------------------------------------------------------------- Q1
print("\n## Q1 prévisibilité (moitié test, découpe par match)")
train = (g["match"].astype(np.int64) * 2654435761 % 1000) < 500
test = ~train
models = {}
models["M00 groupe"] = rates(key(group), train)
models["M0 groupe x marge"] = rates(key(group, mb), train)
models["M1 + PR"] = rates(key(group, mb, prb), train)
p1 = models["M1 + PR"]
models["M2 + score"] = rates(key(group, mb, prb, sc), train, 100, p1)
models["M3 + classe"] = rates(key(group, mb, prb, pcl), train, 100, p1)
p_sc = models["M2 + score"]
models["M4 + score + classe"] = rates(key(group, mb, prb, sc, pcl), train, 100, p_sc)

ll = {k: logloss(v, y) for k, v in models.items()}
mid = g["match"].astype(np.int64)
um, minv = np.unique(mid[test], return_inverse=True)


def boot_delta(a, b, B=400):
    da = np.bincount(minv, weights=(a - b)[test], minlength=len(um))
    cnt = np.bincount(minv, minlength=len(um))
    est = da.sum() / cnt.sum()
    bs = []
    for _ in range(B):
        idx = rng.integers(0, len(um), len(um))
        bs.append(da[idx].sum() / cnt[idx].sum())
    lo, hi = np.percentile(bs, [2.5, 97.5])
    return est, lo, hi


base = ll["M0 groupe x marge"]
for k, v in ll.items():
    est, lo, hi = boot_delta(base, v)
    print(f"{k:24s} logloss={v[test].mean():.5f}  gain vs M0 = {1000*est:+.3f} mnats [{1000*lo:+.3f}, {1000*hi:+.3f}]")

# Per-group view of the PR effect: error rate by PR band, margin 20-100.
print("\n### taux d'erreur par tranche PR (marge 20-100 mp), IC 95 % Wilson")


def wilson(s, n, z=1.96):
    if n == 0:
        return np.nan, np.nan, np.nan
    p = s / n
    den = 1 + z * z / n
    c = (p + z * z / (2 * n)) / den
    h = z * np.sqrt(p * (1 - p) / n + z * z / (4 * n * n)) / den
    return p, c - h, c + h


for gi, gn in enumerate(GROUPS):
    row = []
    for b in range(5):
        m = (group == gi) & (prb == b) & np.isin(mb, [1, 2])
        p, lo, hi = wilson(y[m].sum(), m.sum())
        row.append(f"{100*p:5.1f} [{100*lo:4.1f}-{100*hi:4.1f}] n={m.sum()}")
    print(f"{gn:34s} " + " | ".join(row))

# ---------------------------------------------------------------- Q2
print("\n## Q2 cases significatives (groupe x PR x score x classe ; attendu = M1 ajusté sur tout)")
p_all = rates(key(group, mb, prb), np.ones(N, bool))


def cell_tests(mask, MIN_N=200, MIN_E=10):
    k = key(group, prb, sc, pcl)
    u, inv = np.unique(k[mask], return_inverse=True)
    n = np.bincount(inv, minlength=len(u))
    O = np.bincount(inv, weights=y[mask].astype(float), minlength=len(u))
    E = np.bincount(inv, weights=p_all[mask], minlength=len(u))
    V = np.bincount(inv, weights=(p_all * (1 - p_all))[mask], minlength=len(u))
    ok = (n >= MIN_N) & (E >= MIN_E)
    z = (O - E) / np.sqrt(np.maximum(V, 1e-9))
    pv = 2 * norm.sf(np.abs(z))
    return u[ok], n[ok], O[ok], E[ok], V[ok], z[ok], pv[ok]


def bh(pv, q=0.05):
    m = len(pv)
    o = np.argsort(pv)
    thr = q * np.arange(1, m + 1) / m
    passed = pv[o] <= thr
    kmax = np.max(np.where(passed)[0]) + 1 if passed.any() else 0
    sig = np.zeros(m, bool)
    sig[o[:kmax]] = True
    return sig


def decode(kv):
    pcl_ = kv % 1000
    kv //= 1000
    sc_ = kv % 1000
    kv //= 1000
    prb_ = kv % 1000
    gi = kv // 1000
    return GROUPS[gi], PR_LAB[prb_], sc_lab(sc_), POS_NAMES[pcl_]


u, n, O, E, V, z, pv = cell_tests(np.ones(N, bool))
sig = bh(pv)
print(f"cases testées (n>=200, attendu>=10) : {len(u)} ; significatives BH 5 % : {sig.sum()} ;"
      f" Bonferroni : {(pv < 0.05/len(u)).sum()} ; attendu sous H0 au seuil brut 5 % : {0.05*len(u):.0f}")

# Replication: discover on train, confirm on test (same direction, BH on the discovered set).
ut, nt, Ot, Et, Vt, zt, pvt = cell_tests(train)
sigt = bh(pvt)
disc = ut[sigt]
uv, nv, Ov, Ev, Vv, zv, pvv = cell_tests(test, MIN_N=100, MIN_E=5)
pos_ = {kk: i for i, kk in enumerate(uv)}
rep = 0
tested = 0
rep_p = []
for kk, zz in zip(disc, zt[sigt]):
    if kk in pos_:
        i = pos_[kk]
        tested += 1
        one = norm.sf(zv[i] * np.sign(zz))
        rep_p.append(one)
rep_p = np.array(rep_p)
rep = bh(rep_p).sum() if len(rep_p) else 0
print(f"réplication : {len(disc)} cases découvertes sur la moitié A, {tested} mesurables sur B, "
      f"{rep} confirmées (même sens, BH 5 %)")

order = np.argsort(-np.abs(z) * sig)
print("\nmeilleures cases (O/E, IC 95 %) :")
print("groupe | PR | score | classe | n | observé | attendu | O/E [IC]")
for i in order[:30]:
    if not sig[i]:
        break
    ratio = O[i] / E[i]
    h = 1.96 * np.sqrt(V[i]) / E[i]
    gn, pl, sl, cl = decode(int(u[i]))
    print(f"{gn} | {pl} | {sl} | {cl} | {n[i]} | {O[i]:.0f} | {E[i]:.1f} | {ratio:.2f} [{ratio-h:.2f}-{ratio+h:.2f}]")

# ---------------------------------------------------------------- Q3
print("\n## Q3 gain d'un double hors norme, sur les doubles réellement offerts (vue du doubleur)")
# On a response row: realised doubler equity is DT on a take, DP on a pass,
# in units of the cube before the double; the optimal action for ND and TG
# positions is not to double, worth ND.
r = (resp == 1) & np.isin(cat, [0, 3])
realised = np.where(act == 1, dt, dp)
G = (realised - nd) * 1000  # mp, >0 = the off-book double paid
cost = (nd - np.minimum(dt, dp)) * 1000  # its theoretical cost
swing = np.abs(dt - dp) * 1000
CB = np.array([0, 25, 50, 100, 1e9])
cb = np.digitize(cost, CB[1:-1])
CB_LAB = ["<25", "25-50", "50-100", ">=100"]
prb_resp = prb  # on a response row the deciding player is the responder
rows = []
for c in (0, 3):
    for b in range(5):
        for s_ in ("tous",):
            for cbi in range(4):
                m = r & (cat == c) & (prb_resp == b) & (cb == cbi)
                n_ = m.sum()
                if n_ < 200:
                    continue
                mu = G[m].mean()
                se = G[m].std(ddof=1) / np.sqrt(n_)
                perr = y[m].mean()
                rows.append((CATS[c], PR_LAB[b], CB_LAB[cbi], n_, perr, cost[m].mean(), swing[m].mean(), mu, se))
pv3 = np.array([norm.sf(x[7] / x[8]) for x in rows])
sig3 = bh(pv3)
print("catégorie | PR du répondant | coût théorique | n | P(réponse fautive) | coût moyen | écart DT-DP moyen | gain réalisé [IC 95 %] | > 0 après BH")
for x, s_ in zip(rows, sig3):
    print(f"{x[0]} | {x[1]} | {x[2]} | {x[3]} | {100*x[4]:.1f} % | {x[5]:.0f} | {x[6]:.0f} | {x[7]:+.1f} [{x[7]-1.96*x[8]:+.1f}, {x[7]+1.96*x[8]:+.1f}] | {'oui' if s_ else 'non'}")

# Score refinement of the ND early double, on the cheapest cost band, PR >= 7.5.
print("\n### double précoce (ND, coût < 50 mp) par score, répondant PR >= 7.5 et PR < 5.5")
for lab, sel in (("PR>=7.5", prb >= 3), ("PR<5.5", prb <= 1)):
    rr = []
    for s_ in np.unique(sc[r]):
        m = r & (cat == 0) & sel & (cost < 50) & (sc == s_)
        if m.sum() < 150:
            continue
        mu = G[m].mean()
        se = G[m].std(ddof=1) / np.sqrt(m.sum())
        rr.append((sc_lab(s_), m.sum(), y[m].mean(), mu, se))
    pvs = np.array([norm.sf(x[3] / x[4]) for x in rr])
    ss = bh(pvs) if len(rr) else []
    for x, s2 in zip(rr, ss):
        print(f"{lab} | {x[0]} | n={x[1]} | passe fautive {100*x[2]:.1f} % | gain {x[3]:+.1f} [{x[3]-1.96*x[4]:+.1f}, {x[3]+1.96*x[4]:+.1f}] | {'oui' if s2 else 'non'}")

# Exposure: how often an off-book double costing under 25 mp arises, per
# player and per match, and what it is worth against each responder band, in
# mp and in PR points (PR = 0.5 x mp per counted decision of the seat).
dbl_rows = resp == 0
nm = len(np.unique(g["match"]))
opp_nd = (dbl_rows & (cat == 0) & (cost < 25)).sum() / (2 * nm)
opp_tg = (dbl_rows & (cat == 3) & (cost < 25)).sum() / (2 * nm)
import csv as _csv
with open(f"{out}/pr_seat.csv") as _f:
    _n = [int(x["n_chk"]) + int(x["n_cube"]) for x in _csv.DictReader(_f)]
dec_per_seat = float(np.mean(_n))
print(f"\nexposition : positions ND close à coût < 25 mp par joueur et par match : {opp_nd:.2f} ;"
      f" TG à coût < 25 mp : {opp_tg:.2f} ; décisions comptées par siège : {dec_per_seat:.1f}")
for b in range(5):
    gn_ = G[r & (cat == 0) & (prb == b) & (cost < 25)].mean()
    gt_ = G[r & (cat == 3) & (prb == b) & (cost < 25)].mean()
    tot_ = opp_nd * gn_ + opp_tg * gt_
    print(f"  répondant {PR_LAB[b]} : ND<25 {gn_:+.1f} x {opp_nd:.2f} + TG<25 {gt_:+.1f} x {opp_tg:.2f}"
          f" = {tot_:+.1f} mp/match = {0.5*tot_/dec_per_seat:+.2f} point de PR")

# Replication of the Q3 cells: the same table on each half of the matches.
print("\n### réplication Q3 (moitiés A/B par match) : gain [IC] sur chaque moitié")
for c in (0, 3):
    for b in range(5):
        for cbi in range(3):
            parts = []
            for half in (train, test):
                m = r & (cat == c) & (prb == b) & (cb == cbi) & half
                if m.sum() < 100:
                    parts.append("n<100")
                    continue
                mu = G[m].mean()
                se = G[m].std(ddof=1) / np.sqrt(m.sum())
                parts.append(f"{mu:+.1f} [{mu-1.96*se:+.1f}, {mu+1.96*se:+.1f}]")
            print(f"{CATS[c]} | {PR_LAB[b]} | {CB_LAB[cbi]} | A {parts[0]} | B {parts[1]}")


# The window an Eval panel could show: the responder's error rate as a
# function of the take margin |DT-DP| and his PR, so that an off-book double
# pays when its cost is below P(error) x margin. Compared between the doubling
# categories with the same margin, to check the rate is a property of the
# response, not of the double.
print("\n## fenêtre : P(réponse fautive) par marge de prise |DT-DP| x PR ; seuil de rentabilité = P x marge (mp)")
TM = np.array([0, 50, 100, 200, 400, 1e9])
TM_LAB = ["<50", "50-100", "100-200", "200-400", ">=400"]
tmb = np.digitize(swing, TM[1:-1])
for lab, cats in (("prise juste, passe fautive [ND+DT]", (0, 1)), ("passe juste, prise fautive [DP+TG]", (2, 3))):
    print(f"### {lab}")
    for b in range(5):
        cells_ = []
        for t in range(5):
            m = (resp == 1) & np.isin(cat, cats) & (prb == b) & (tmb == t)
            p, lo, hi = wilson(y[m].sum(), m.sum())
            be = p * swing[m].mean() if m.sum() else np.nan
            cells_.append(f"{TM_LAB[t]}: {100*p:.1f} % [{100*lo:.1f}-{100*hi:.1f}] n={m.sum()} seuil={be:.0f}")
        print(f"{PR_LAB[b]} | " + " | ".join(cells_))
print("### même marge, catégorie du double différente (tous PR) : ND contre DT, TG contre DP")
for t in range(5):
    parts = []
    for c in range(4):
        m = (resp == 1) & (cat == c) & (tmb == t)
        p, lo, hi = wilson(y[m].sum(), m.sum())
        parts.append(f"{CATS[c]} {100*p:.1f} % [{100*lo:.1f}-{100*hi:.1f}] n={m.sum()}")
    print(f"{TM_LAB[t]} | " + " | ".join(parts))

# ================================================================ contre-expertise
pid = g["pid"].astype(np.int64)
print("\n## Joueurs par tranche de PR (décideurs distincts)")
for b in range(5):
    m = prb == b
    print(f"{PR_LAB[b]} : {len(np.unique(pid[m]))} joueurs, {m.sum()} décisions")

# 1. The level gradient with a checker-only PR, which counts no cube error.
prc = g["pr_other_chk"]
okc = np.isfinite(prc)
prbc = np.digitize(np.where(okc, prc, 0), PRB)
print("\n## Gradient du niveau avec un PR PIONS seul (hors match), marge 20-100 mp")
for b in range(5):
    m = okc & (prbc == b)
    print(f"{PR_LAB[b]} pions : {len(np.unique(pid[m]))} joueurs")
for gi, gn in enumerate(GROUPS):
    row = []
    for b in range(5):
        m = okc & (group == gi) & (prbc == b) & np.isin(mb, [1, 2])
        p, lo, hi = wilson(y[m].sum(), m.sum())
        row.append(f"{100*p:5.1f} [{100*lo:4.1f}-{100*hi:4.1f}] n={m.sum()}")
    print(f"{gn:34s} " + " | ".join(row))

# 2. Doubling windows: a run of consecutive D/T or D/P decisions of one player
# in one game at one cube value counts once. Rates: the first position of the
# window missed, and the whole window missed (never doubled inside it).
print("\n## Doubles manqués par fenêtre (suite de positions D/T ou D/P consécutives, même partie, même videau)")
idx = np.where(resp == 0)[0]
o = np.lexsort((g["move"][idx], g["cube"][idx], g["player"][idx], g["game"][idx]))
idx = idx[o]
win_first, win_all, win_prb, win_prbc, win_ok, win_len, win_pid = [], [], [], [], [], [], []
i = 0
L = len(idx)
while i < L:
    a = idx[i]
    if cat[a] not in (1, 2):
        i += 1
        continue
    j = i
    while (j + 1 < L and cat[idx[j + 1]] in (1, 2)
           and g["game"][idx[j + 1]] == g["game"][a] and g["player"][idx[j + 1]] == g["player"][a]
           and g["cube"][idx[j + 1]] == g["cube"][a]):
        j += 1
    run = idx[i:j + 1]
    win_first.append(act[a] == 0)
    win_all.append(not act[run].any())
    win_prb.append(prb[a])
    win_prbc.append(prbc[a])
    win_ok.append(okc[a])
    win_len.append(len(run))
    win_pid.append(pid[a])
    i = j + 1
wf, wa, wp, wpc, wo, wl = map(np.asarray, (win_first, win_all, win_prb, win_prbc, win_ok, win_len))
print(f"fenêtres : {len(wf)} ; positions D/T+D/P : {wl.sum()} ; longueur moyenne {wl.mean():.2f}")
for lab, band, okm in (("PR total", wp, np.ones(len(wf), bool)), ("PR pions", wpc, wo)):
    row1, row2 = [], []
    for b in range(5):
        m = okm & (band == b)
        p1, l1, h1 = wilson(wf[m].sum(), m.sum())
        p2, l2, h2 = wilson(wa[m].sum(), m.sum())
        row1.append(f"{100*p1:.1f} [{100*l1:.1f}-{100*h1:.1f}]")
        row2.append(f"{100*p2:.1f} [{100*l2:.1f}-{100*h2:.1f}] n={m.sum()}")
    print(f"{lab} | 1re position manquée | " + " | ".join(row1))
    print(f"{lab} | fenêtre entière manquée | " + " | ".join(row2))

# 3. Player-clustered inference. A player contributes many decisions, so the
# independent-decision variance understates the error: the cell test uses the
# cluster variance sum_p (O_p - E_p)^2, and replication splits the halves by
# player instead of by match.
print("\n## Q2 avec variance par joueur et moitiés coupées par joueur")
phalf = (pid * 2654435761 % 1000) < 500


def cell_tests_cl(mask, MIN_N=200, MIN_E=10):
    k = key(group, prb, sc, pcl)
    kk = k[mask]
    u, inv = np.unique(kk, return_inverse=True)
    n = np.bincount(inv, minlength=len(u))
    O = np.bincount(inv, weights=y[mask].astype(float), minlength=len(u))
    E = np.bincount(inv, weights=p_all[mask], minlength=len(u))
    # per (cell, player) residual sums
    cp = inv.astype(np.int64) * (pid.max() + 1) + pid[mask]
    uc, ic = np.unique(cp, return_inverse=True)
    res = np.bincount(ic, weights=(y[mask] - p_all[mask]), minlength=len(uc))
    cell_of = uc // (pid.max() + 1)
    V = np.bincount(cell_of, weights=res ** 2, minlength=len(u))
    npl = np.bincount(cell_of, minlength=len(u))
    ok = (n >= MIN_N) & (E >= MIN_E) & (npl >= 20)
    z = (O - E) / np.sqrt(np.maximum(V, 1e-9))
    pv = 2 * norm.sf(np.abs(z))
    return u[ok], n[ok], O[ok], E[ok], npl[ok], z[ok], pv[ok]


u, n, O, E, npl, z, pv = cell_tests_cl(np.ones(N, bool))
sig = bh(pv)
print(f"cases testées (n>=200, attendu>=10, >=20 joueurs) : {len(u)} ; BH 5 % : {sig.sum()} ;"
      f" Bonferroni : {(pv < 0.05/len(u)).sum()}")
ut, nt, Ot, Et, nplt, zt, pvt = cell_tests_cl(phalf)
sigt = bh(pvt)
uv, nv, Ov, Ev, nplv, zv, pvv = cell_tests_cl(~phalf, MIN_N=100, MIN_E=5)
pos_ = {kk: i for i, kk in enumerate(uv)}
rep_p = np.array([norm.sf(zv[pos_[kk]] * np.sign(zz)) for kk, zz in zip(ut[sigt], zt[sigt]) if kk in pos_])
print(f"réplication par joueurs : {sigt.sum()} cases découvertes sur les joueurs A, {len(rep_p)} mesurables sur"
      f" les joueurs B, {bh(rep_p).sum() if len(rep_p) else 0} confirmées (même sens, BH 5 %)")

print("\n## Q3 avec IC par joueur (répondant) et moitiés coupées par joueur")
print("catégorie | PR répondant | coût | n | répondants | gain [IC joueur 95 %] | > 0 BH | moitié A | moitié B")
rows_cl = []
for c in (0, 3):
    for b in range(5):
        for cbi in range(4):
            m = r & (cat == c) & (prb == b) & (cb == cbi)
            if m.sum() < 200:
                continue
            mu = G[m].mean()
            up, ip = np.unique(pid[m], return_inverse=True)
            sres = np.bincount(ip, weights=G[m] - mu)
            se = np.sqrt((sres ** 2).sum()) / m.sum()
            halves = []
            for h in (phalf, ~phalf):
                mh = m & h
                if mh.sum() < 100:
                    halves.append("n<100")
                    continue
                muh = G[mh].mean()
                uh, ih = np.unique(pid[mh], return_inverse=True)
                seh = np.sqrt((np.bincount(ih, weights=G[mh] - muh) ** 2).sum()) / mh.sum()
                halves.append(f"{muh:+.1f} [{muh-1.96*seh:+.1f}, {muh+1.96*seh:+.1f}]")
            rows_cl.append((CATS[c], PR_LAB[b], CB_LAB[cbi], m.sum(), len(up), mu, se, halves))
pvc = np.array([norm.sf(x[5] / x[6]) for x in rows_cl])
sigc = bh(pvc)
for x, s_ in zip(rows_cl, sigc):
    print(f"{x[0]} | {x[1]} | {x[2]} | {x[3]} | {x[4]} | {x[5]:+.1f} [{x[5]-1.96*x[6]:+.1f}, {x[5]+1.96*x[6]:+.1f}]"
          f" | {'oui' if s_ else 'non'} | {x[7][0]} | {x[7][1]}")
